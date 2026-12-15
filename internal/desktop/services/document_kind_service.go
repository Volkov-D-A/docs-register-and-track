package services

import (
	"context"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

// DocumentKindService предоставляет системные метаданные видов документов.
type DocumentKindService struct {
	server serverclient.CurrentAccessClient
}

func NewDocumentKindService(client serverclient.CurrentAccessClient) *DocumentKindService {
	return &DocumentKindService{server: client}
}

// GetCurrentAccessSummary возвращает текущую access-модель для навигации и UI.
func (s *DocumentKindService) GetCurrentAccessSummary() (*dto.CurrentAccessSummary, error) {
	if s.server == nil {
		return nil, errServerUserAdministrationNotConfigured
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.server.GetCurrentAccessSummary(ctx)
}

func (s *DocumentKindService) ListDocumentSections(search, department string, page int) (*dto.SectionPage, error) {
	if s.server == nil {
		return nil, errServerUserAdministrationNotConfigured
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.server.ListDocumentSections(ctx, search, department, page)
}
func (s *DocumentKindService) RebuildDocumentSections(req dto.SectionRebuild) (*dto.SectionJob, error) {
	if s.server == nil {
		return nil, errServerUserAdministrationNotConfigured
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.server.RebuildDocumentSections(ctx, req)
}
