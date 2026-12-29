package backup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestJobViewKeepsRetryCounterServerSide(t *testing.T) {
	job := Job{ID: uuid.NewString(), State: "staged", Attempts: 4, ArchiveSize: 1024}
	stored, err := json.Marshal(job)
	require.NoError(t, err)
	require.Contains(t, string(stored), `"attempts":4`)
	response, err := json.Marshal(job.View())
	require.NoError(t, err)
	require.NotContains(t, string(response), `"attempts"`)
	require.Contains(t, string(response), `"archiveSize":1024`)
}

func TestRunInvalidatesInterruptedSnapshotAndRetainsStagedArchive(t *testing.T) {
	directory := t.TempDir()
	service := &Service{Directory: directory}
	snapshot := Job{ID: uuid.NewString(), State: "snapshotting", CreatedAt: time.Now()}
	staged := Job{ID: uuid.NewString(), State: "staged", CreatedAt: time.Now()}
	require.NoError(t, service.persist(&snapshot))
	require.NoError(t, service.persist(&staged))
	snapshotDir := filepath.Join(directory, snapshot.ID)
	require.NoError(t, os.Mkdir(snapshotDir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(snapshotDir, "database.dump"), []byte("incomplete"), 0600))
	snapshotArchive := filepath.Join(directory, snapshot.ID+".tar.gz")
	stagedArchive := filepath.Join(directory, staged.ID+".tar.gz")
	require.NoError(t, os.WriteFile(snapshotArchive, []byte("incomplete"), 0600))
	require.NoError(t, os.WriteFile(stagedArchive, []byte("complete"), 0600))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service.Run(ctx)

	jobs, err := service.jobs()
	require.NoError(t, err)
	require.Len(t, jobs, 2)
	byID := map[string]Job{jobs[0].ID: jobs[0], jobs[1].ID: jobs[1]}
	require.Equal(t, "interrupted", byID[snapshot.ID].State)
	require.Equal(t, "staged", byID[staged.ID].State)
	require.NoDirExists(t, snapshotDir)
	require.NoFileExists(t, snapshotArchive)
	require.FileExists(t, stagedArchive)
}

type publicationFiles struct{ catalogFiles }

func (f publicationFiles) Verify(_ context.Context, name string, size int64, digest string) error {
	got, n, err := FileDigest(filepath.Join(string(f.catalogFiles), name))
	if err != nil {
		return err
	}
	if got != digest || n != size {
		return os.ErrInvalid
	}
	return nil
}

func TestPublishedBackupSurvivesJournalFailureOnLastAttempt(t *testing.T) {
	s := &Service{Directory: t.TempDir()}
	remote := publicationFiles{catalogFiles(t.TempDir())}
	job := Job{ID: uuid.NewString(), State: "verifying", CreatedAt: time.Now().UTC(), Attempts: maxBackupTransferAttempts}
	job.Target.Secret.Data = "test"
	archive := filepath.Join(s.Directory, job.ID+".tar.gz")
	target := filepath.Join(string(remote.catalogFiles), job.ID+".tar.gz")
	for _, name := range []string{archive, target} {
		require.NoError(t, os.WriteFile(name, []byte("archive"), 0600))
	}
	var err error
	job.ArchiveSHA256, job.ArchiveSize, err = FileDigest(archive)
	require.NoError(t, err)
	require.NoError(t, s.persist(&job))
	raw, err := json.Marshal(job.remoteCopy())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(string(remote.catalogFiles), markerName(job.ID)), raw, 0600))

	// Refuse the final rename while leaving the durable verifying record intact.
	broken := &Service{Directory: t.TempDir()}
	require.NoError(t, os.Mkdir(filepath.Join(broken.Directory, job.ID+".job.json"), 0700))
	require.Error(t, broken.recordPublication(&job, archive))
	require.FileExists(t, archive)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.Run(ctx)
	jobs, err := s.jobs()
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	recovered := jobs[0]
	require.Equal(t, "verifying", recovered.State)
	require.True(t, recovered.pending())
	require.NotEmpty(t, recovered.Target.Secret.Data)
	ok, err := checkPublication(t.Context(), remote, &recovered)
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, s.recordPublication(&recovered, archive))
	require.NoFileExists(t, archive)
	require.FileExists(t, target)
	jobs, err = s.jobs()
	require.NoError(t, err)
	require.Equal(t, "completed", jobs[0].State)
	require.Equal(t, maxBackupTransferAttempts, jobs[0].Attempts)
	require.Empty(t, jobs[0].Target.Secret)

	require.NoError(t, os.WriteFile(target, []byte("changed"), 0600))
	ok, err = checkPublication(t.Context(), remote, &recovered)
	require.Error(t, err)
	require.False(t, ok)
}

func TestCheckPublicationDistinguishesMissingAndConflictingMarker(t *testing.T) {
	remote := publicationFiles{catalogFiles(t.TempDir())}
	job := Job{ID: uuid.NewString(), CreatedAt: time.Now().UTC(), ArchiveSHA256: strings.Repeat("a", 64)}
	ok, err := checkPublication(t.Context(), remote, &job)
	require.NoError(t, err)
	require.False(t, ok)
	marker := job.remoteCopy()
	marker.Size++
	raw, err := json.Marshal(marker)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(string(remote.catalogFiles), markerName(job.ID)), raw, 0600))
	ok, err = checkPublication(t.Context(), remote, &job)
	require.ErrorContains(t, err, "manifest")
	require.False(t, ok)
}
