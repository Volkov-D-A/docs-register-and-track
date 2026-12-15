package services

import (
	"encoding/json"
	"os"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func (s *SettingsService) QueryLogs(query dto.LogQuery) ([]dto.LogEntry, error) {
	if err := s.authService.RequireSystemPermission(models.SystemPermissionAdmin); err != nil {
		return nil, err
	}
	if s.settingsClient == nil {
		return nil, models.NewConflict("Клиент настроек docflow-server не настроен")
	}
	ctx, cancel := settingsContext()
	defer cancel()
	return s.settingsClient.QueryLogs(ctx, query)
}

func (s *SettingsService) ExportLogs(entries []dto.LogEntry) (string, error) {
	if err := s.authService.RequireSystemPermission(models.SystemPermissionAdmin); err != nil {
		return "", err
	}
	dir, err := defaultDownloadDir()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return writeExportFile(dir, "docflow-logs-"+time.Now().Format("20060102-150405")+".json", func(f *os.File) error {
		if err := f.Chmod(0600); err != nil {
			return err
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		return enc.Encode(entries)
	})
}
