package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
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

func (downloadDirReportClient) ExportReport(context.Context, models.ReportRequest, string) (string, io.ReadCloser, error) {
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
	path, err := service.Export(models.ReportRequest{}, "xlsx")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Shared $ reports", "report.xlsx"), path)
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "report bytes", string(saved))
}
