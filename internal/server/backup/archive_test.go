package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestArchiveRoundtripRejectsCorruptionAndLimits(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "database.dump"), []byte("dump bytes"), 0600))
	digest, size, err := FileDigest(filepath.Join(dir, "database.dump"))
	require.NoError(t, err)
	m := Manifest{Format: ArchiveFormat, ID: "00000000-0000-4000-8000-000000000001", Schema: 13, CreatedAt: time.Now().UTC(), DatabaseSHA256: digest, DatabaseSize: size}
	require.NoError(t, writeJSONFile(filepath.Join(dir, "manifest.json"), m))
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	require.NoError(t, Pack(context.Background(), dir, archive, m))
	restored, err := Unpack(context.Background(), archive, filepath.Join(t.TempDir(), "restored"), 1024)
	require.NoError(t, err)
	require.Equal(t, m, restored)
	_, err = Unpack(context.Background(), archive, filepath.Join(t.TempDir(), "small"), 5)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "database.dump"), []byte("bad"), 0600))
	archive2 := filepath.Join(t.TempDir(), "bad.tar.gz")
	require.NoError(t, Pack(context.Background(), dir, archive2, m))
	_, err = Unpack(context.Background(), archive2, filepath.Join(t.TempDir(), "bad"), 1024)
	require.ErrorContains(t, err, "checksum")
}

func TestArchiveRejectsLegacyFormatAndUnknownManifestField(t *testing.T) {
	for _, tc := range []struct {
		name   string
		format int
		extra  string
		reason string
	}{
		{"legacy", 3, "", "требуется формат 4"},
		{"unknown manifest field", ArchiveFormat, `,"objects":[]`, `unknown field "objects"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dump := filepath.Join(dir, "database.dump")
			require.NoError(t, os.WriteFile(dump, []byte("dump"), 0600))
			digest, size, err := FileDigest(dump)
			require.NoError(t, err)
			m := Manifest{Format: tc.format, ID: "00000000-0000-4000-8000-000000000001", Schema: 12, CreatedAt: time.Now().UTC(), DatabaseSHA256: digest, DatabaseSize: size}
			raw, err := json.Marshal(m)
			require.NoError(t, err)
			if tc.extra != "" {
				raw = append(raw[:len(raw)-1], []byte(tc.extra+"}")...)
			}
			require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0600))
			archive := filepath.Join(t.TempDir(), "copy.tar.gz")
			require.NoError(t, Pack(context.Background(), dir, archive, m))
			_, err = Unpack(context.Background(), archive, filepath.Join(t.TempDir(), "contents"), 4096)
			require.ErrorContains(t, err, tc.reason)
		})
	}
}

func TestArchiveRejectsExtraTarMember(t *testing.T) {
	src := t.TempDir()
	dump := []byte("dump")
	require.NoError(t, os.WriteFile(filepath.Join(src, "database.dump"), dump, 0600))
	digest, size, err := FileDigest(filepath.Join(src, "database.dump"))
	require.NoError(t, err)
	manifest, err := json.Marshal(Manifest{
		Format: ArchiveFormat, ID: "00000000-0000-4000-8000-000000000001", Schema: 12,
		CreatedAt: time.Now().UTC(), DatabaseSHA256: digest, DatabaseSize: size,
	})
	require.NoError(t, err)

	archive := filepath.Join(src, "extra.tar.gz")
	file, err := os.Create(archive)
	require.NoError(t, err)
	defer file.Close()
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, member := range []struct {
		name string
		data []byte
	}{
		{"manifest.json", manifest}, {"database.dump", dump}, {"objects.bin", []byte("extra content")},
	} {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: member.name, Typeflag: tar.TypeReg, Mode: 0600, Size: int64(len(member.data))}))
		_, err := tw.Write(member.data)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, file.Close())

	_, err = Unpack(context.Background(), archive, filepath.Join(t.TempDir(), "contents"), 4096)
	require.EqualError(t, err, "invalid or oversized archive member")
}
