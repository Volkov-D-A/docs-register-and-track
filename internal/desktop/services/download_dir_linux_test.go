package services

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/stretchr/testify/require"
)

func TestDefaultDownloadDirUsesXDGConfiguration(t *testing.T) {
	home, config := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	path, err := defaultDownloadDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Downloads"), path)

	require.NoError(t, os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(`XDG_DOWNLOAD_DIR="$HOME/Рабочие загрузки"`), 0600))
	path, err = defaultDownloadDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Рабочие загрузки"), path)

	require.NoError(t, os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(`XDG_DOWNLOAD_DIR="/mnt/shared/Загрузки"`), 0600))
	path, err = defaultDownloadDir()
	require.NoError(t, err)
	require.Equal(t, "/mnt/shared/Загрузки", path)
}

type downloadDirReportClient struct {
	serverclient.ReportingClient
}

func (downloadDirReportClient) ExportReport(context.Context, models.ReportRequest, string, string) (string, io.ReadCloser, error) {
	return "report.xlsx", io.NopCloser(strings.NewReader("report bytes")), nil
}

func TestReportingExportWritesToXDGDownloadDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	config := filepath.Join(home, ".config")
	require.NoError(t, os.Mkdir(config, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(`XDG_DOWNLOAD_DIR="$HOME/Shared \$ reports"`), 0600))

	service := NewReportingService(downloadDirReportClient{}, nil)
	path, err := service.Export(models.ReportRequest{}, "xlsx", "department")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Shared $ reports", "report.xlsx"), path)
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "report bytes", string(saved))
}

func TestTechnicalLogExportPrivateJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	admin, _ := setupSettingsService(t, "admin")
	rows, err := admin.QueryLogs(dto.LogQuery{})
	require.NoError(t, err)
	path, err := admin.ExportLogs(rows)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Downloads"), filepath.Dir(path))
	stat, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), stat.Mode().Perm())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var saved []dto.LogEntry
	require.NoError(t, json.Unmarshal(data, &saved))
	require.Equal(t, rows, saved)
}

func TestTechnicalLogPrivateBeforeWrite(t *testing.T) {
	_, err := writeExportFile(t.TempDir(), "logs.json", 0600, func(f *os.File) error {
		info, err := f.Stat()
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
		return nil
	})
	require.NoError(t, err)
}
