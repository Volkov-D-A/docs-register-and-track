package services

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/operations"
	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type ReportingService struct {
	client    serverclient.ReportingClient
	lifecycle *operations.Lifecycle
}

func NewReportingService(client serverclient.ReportingClient, lifecycle *operations.Lifecycle) *ReportingService {
	return &ReportingService{client: client, lifecycle: lifecycle}
}

func (s *ReportingService) operationContext(timeout time.Duration) (context.Context, func()) {
	base, release := s.lifecycle.OperationContext()
	ctx, cancel := context.WithTimeout(base, timeout)
	return ctx, func() { cancel(); release() }
}

func (s *ReportingService) Run(req models.ReportRequest, scope string) (*models.ReportResult, error) {
	ctx, cancel := s.operationContext(2 * time.Minute)
	defer cancel()
	return s.client.RunReport(ctx, req, scope)
}

func (s *ReportingService) GetFilters(scope string) (*models.ReportFilters, error) {
	ctx, cancel := s.operationContext(30 * time.Second)
	defer cancel()
	return s.client.GetReportFilters(ctx, scope)
}

func (s *ReportingService) Export(req models.ReportRequest, format, scope string) (string, error) {
	ctx, cancel := s.operationContext(2 * time.Minute)
	defer cancel()
	filename, content, err := s.client.ExportReport(ctx, req, format, scope)
	if err != nil {
		return "", err
	}
	defer content.Close()
	directory, err := defaultDownloadDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", err
	}
	return writeExportFile(directory, filename, 0644, func(file *os.File) error {
		_, err := io.Copy(file, content)
		return err
	})
}
