package services

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExportFilePreservesExistingFileAndRemovesFailedDownload(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "report.xlsx")
	require.NoError(t, os.WriteFile(original, []byte("existing"), 0600))
	payload := []byte("PK\x03\x04\x00\xff")
	path, err := writeExportFile(dir, "report.xlsx", 0644, func(file *os.File) error {
		_, err := file.Write(payload)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "report (1).xlsx"), path)
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, payload, saved)

	existing, err := os.ReadFile(original)
	require.NoError(t, err)
	require.Equal(t, "existing", string(existing))
	sentinel := errors.New("interrupted")
	_, err = writeExportFile(dir, "partial.pdf", 0644, func(file *os.File) error {
		_, err := file.WriteString("partial")
		require.NoError(t, err)
		return sentinel
	})
	require.ErrorIs(t, err, sentinel)
	_, err = os.Stat(filepath.Join(dir, "partial.pdf"))
	require.True(t, os.IsNotExist(err))
}
