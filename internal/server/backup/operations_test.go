package backup

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func testOperation(t *testing.T) (*Service, *operation, string) {
	t.Helper()
	s := &Service{Directory: t.TempDir()}
	token := "random-status-capability"
	hash := sha256.Sum256([]byte(token))
	op := &operation{BackupOperation: models.BackupOperation{ID: uuid.NewString(), CopyID: uuid.NewString(), Kind: "restore", State: "queued", CanCancel: true}, TokenHash: hash[:], ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, s.persistOperation(op))
	return s, op, token
}

func TestStatusCapabilitySurvivesRestartAndIsScoped(t *testing.T) {
	s, op, token := testOperation(t)
	restarted := &Service{Directory: s.Directory}
	_, err := restarted.OperationStatus(op.ID, token)
	require.NoError(t, err)
	for _, value := range []string{"", "wrong"} {
		_, err = restarted.OperationStatus(op.ID, value)
		require.ErrorIs(t, err, models.ErrForbidden)
	}
	_, err = restarted.OperationStatus(uuid.NewString(), token)
	require.ErrorIs(t, err, models.ErrForbidden)
	op.ExpiresAt = time.Now().Add(-time.Second)
	require.NoError(t, s.persistOperation(op))
	_, err = restarted.OperationStatus(op.ID, token)
	require.ErrorIs(t, err, models.ErrForbidden)
	raw, err := os.ReadFile(filepath.Join(s.Directory, op.ID+".operation.json"))
	require.NoError(t, err)
	require.NotContains(t, string(raw), token)
	info, err := os.Stat(filepath.Join(s.Directory, op.ID+".operation.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestReplacementRollbackAndDurableGate(t *testing.T) {
	for _, mode := range []string{"success", "install_failure", "rollback_failure", "reload_failure"} {
		t.Run(mode, func(t *testing.T) {
			s, op, _ := testOperation(t)
			calls := []bool{}
			reloads := 0
			install := func(ctx context.Context, got *operation, _ PreparedRestore, rollback bool) error {
				require.FileExists(t, filepath.Join(s.Directory, "recovery-required"))
				require.False(t, got.CanCancel)
				require.Error(t, s.CancelOperation(got.ID))
				calls = append(calls, rollback)
				if mode == "rollback_failure" || (mode == "install_failure" && !rollback) {
					return errors.New("injected failure")
				}
				return nil
			}
			reload := func(context.Context) error {
				reloads++
				if mode == "reload_failure" && reloads == 1 {
					return errors.New("reload failed")
				}
				return nil
			}
			err := s.coordinateReplacement(context.Background(), op, PreparedRestore{}, PreparedRestore{}, install, reload)
			if mode == "success" {
				require.NoError(t, err)
				require.Equal(t, []bool{false}, calls)
				require.Equal(t, "completed", op.State)
			} else {
				require.Error(t, err)
				require.Equal(t, []bool{false, true}, calls)
			}
			if mode == "rollback_failure" {
				require.FileExists(t, filepath.Join(s.Directory, "recovery-required"))
				require.Equal(t, "rollback_failed", op.State)
			} else {
				require.NoFileExists(t, filepath.Join(s.Directory, "recovery-required"))
			}
		})
	}
}

func TestCancelBeforeReplacementNeverInstalls(t *testing.T) {
	s, op, _ := testOperation(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := s.coordinateReplacement(ctx, op, PreparedRestore{}, PreparedRestore{}, func(context.Context, *operation, PreparedRestore, bool) error {
		t.Fatal("installed cancelled restore")
		return nil
	}, func(context.Context) error { return nil })
	require.ErrorIs(t, err, context.Canceled)
	require.NoFileExists(t, filepath.Join(s.Directory, "recovery-required"))
	require.NoError(t, s.CancelOperation(op.ID))
	persisted, err := s.operation(op.ID)
	require.NoError(t, err)
	require.Equal(t, "cancelled", persisted.State)
}

func TestRestoreConfirmationBindsActionAndCopyMetadata(t *testing.T) {
	const copyID = "e31e7c5c-7eba-4ac7-a6be-2d058894084a"
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const confirmation = "restore " + copyID + " 2026-11-25T08:30:00.123Z 512 " + digest

	s, verified, _ := testOperation(t)
	verified.Kind = "verify"
	verified.State = "completed"
	verified.CopyID = copyID
	verified.Copy = RemoteCopy{
		ID: copyID, Format: ArchiveFormat, Size: 512, SHA256: digest,
		CreatedAt: time.Date(2026, time.November, 25, 13, 30, 0, 123000000, time.FixedZone("UTC+5", 5*60*60)),
	}
	require.NoError(t, s.persistOperation(verified))
	box, err := NewSecretBox(make([]byte, 32))
	require.NoError(t, err)
	s.Box = box
	s.MaxBytes = 1024
	req := models.BackupOperationRequest{CopyID: copyID, VerificationID: verified.ID, Confirmation: confirmation}
	for _, tc := range []struct{ name, original, replacement string }{
		{"action", "restore ", "rollback "},
		{"copy ID", copyID, "9c5450ba-2c10-4101-a453-71894b62d548"},
		{"creation date", "2026-11-25T08:30:00.123Z", "2026-11-24T08:30:00.123Z"},
		{"size", " 512 ", " 513 "},
		{"SHA-256", digest, "1123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
		{"incomplete", confirmation, "restore " + copyID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := req
			invalid.Confirmation = strings.Replace(confirmation, tc.original, tc.replacement, 1)
			_, err := s.StartOperation(context.Background(), "restore", invalid, "admin")
			require.ErrorContains(t, err, "подтверждение")
		})
	}
	started, err := s.StartOperation(context.Background(), "restore", req, "admin")
	require.NoError(t, err)
	require.NotEmpty(t, started.StatusToken)
	_, err = s.StartOperation(context.Background(), "restore", req, "admin")
	require.Error(t, err)
}

func TestPersistentMarkerPreventsSchedulerAndQueuedOperations(t *testing.T) {
	s, op, _ := testOperation(t)
	require.NoError(t, os.WriteFile(filepath.Join(s.Directory, "recovery-required"), []byte(op.ID), 0600))
	require.ErrorContains(t, s.Ready(), "незавершённое восстановление")
	require.True(t, s.runOperation(context.Background()))
	unchanged, err := s.operation(op.ID)
	require.NoError(t, err)
	require.Equal(t, "queued", unchanged.State)
}

func TestStagingSpaceRejectsExhaustedBudget(t *testing.T) {
	s := &Service{Directory: t.TempDir(), MaxBytes: 1024}
	require.NoError(t, os.WriteFile(filepath.Join(s.Directory, "retained-archive"), make([]byte, 600), 0600))
	require.ErrorContains(t, s.checkStagingSpace(), "недостаточно места")
}

func TestPersistedBackupChangesNotifyObservers(t *testing.T) {
	s, op, _ := testOperation(t)
	s.Events = &liveevents.Bus{}
	operations, stop := s.Events.Subscribe("operation:" + op.ID)
	defer stop()
	jobs, stopJobs := s.Events.Subscribe("backups")
	defer stopJobs()
	op.State = "completed"
	require.NoError(t, s.persistOperation(op))
	select {
	case <-operations:
	default:
		t.Fatal("missing operation event")
	}
	select {
	case <-jobs:
	default:
		t.Fatal("missing history event")
	}
	job := &Job{ID: uuid.NewString(), State: "queued"}
	require.NoError(t, s.persist(job))
	select {
	case <-jobs:
	default:
		t.Fatal("missing creation event")
	}
	s.Directory = filepath.Join(s.Directory, "missing")
	require.Error(t, s.persist(job))
	select {
	case <-jobs:
		t.Fatal("failed persistence emitted an event")
	default:
	}
}

func TestExhaustedTransferKeepsArchiveAndAllowsNewDestinationIntegration(t *testing.T) {
	ctx := context.Background()
	db := integrationdb.Open(t)
	box, err := NewSecretBox(make([]byte, 32))
	require.NoError(t, err)
	secret, err := box.Encrypt("integration-password")
	require.NoError(t, err)
	s := &Service{Directory: t.TempDir(), DB: db, Box: box, MaxBytes: 1 << 20}
	settings := DefaultSettings()
	settings.SMB = models.SMBDestination{Host: "new-backup.invalid", Share: "archive", User: "backup"}
	require.NoError(t, (SettingsRepository{db}).Save(ctx, StoredSettings{Settings: settings, Secret: secret}, ""))

	old := Job{
		ID: uuid.NewString(), State: "staged", Attempts: maxBackupTransferAttempts - 1,
		CreatedAt: time.Now(), ArchiveSHA256: "retained", ArchiveSize: 8,
		// An unreadable captured secret makes the last transfer fail before dialing.
		Target: StoredSettings{Settings: DefaultSettings()},
	}
	old.Target.Settings.SMB = models.SMBDestination{Host: "old-backup.invalid", Share: "archive", User: "backup"}
	path := filepath.Join(s.Directory, old.ID+".tar.gz")
	require.NoError(t, os.WriteFile(path, []byte("retained"), 0600))
	require.NoError(t, s.persist(&old))
	rawPath := filepath.Join(s.Directory, old.ID+".job.json")
	old.UpdatedAt = time.Now().Add(-time.Hour)
	raw, err := json.Marshal(old)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(rawPath, raw, 0600))

	s.tick(ctx)
	jobs, err := s.jobs()
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, "failed", jobs[0].State)
	require.Equal(t, maxBackupTransferAttempts, jobs[0].Attempts)
	require.NoError(t, s.noPendingWork())
	require.ErrorContains(t, s.Retry(ctx, old.ID), "SMB-направление отличается")
	started, err := s.Start(ctx, "admin", time.Time{})
	require.NoError(t, err)
	require.Equal(t, "queued", started.State)
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "retained", string(saved))
}
