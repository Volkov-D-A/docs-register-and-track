package services

import (
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/ports"
)

// WorkspaceService resolves capabilities and work from the same server principal.
type WorkspaceService struct {
	repo   ports.WorkspaceStore
	auth   ports.DocumentAccessPrincipal
	access *DocumentAccessService
}

func NewWorkspaceService(repo ports.WorkspaceStore, auth ports.DocumentAccessPrincipal, access *DocumentAccessService) *WorkspaceService {
	return &WorkspaceService{repo: repo, auth: auth, access: access}
}

// GetRecentDocuments is scoped to the current document visibility.
func (s *WorkspaceService) GetRecentDocuments() (*dto.WorkspaceDocuments, error) {
	if err := s.auth.RequireAuthenticated(); err != nil {
		return nil, err
	}
	if s.access == nil || s.repo == nil {
		return nil, models.ErrForbidden
	}
	result := &dto.WorkspaceDocuments{Items: []dto.WorkspaceDocument{}}
	scope, err := s.access.ResolveReadScope()
	if err != nil {
		return nil, err
	}
	// Visibility depends on the request principal, not the document kind.
	scopes := make(map[models.DocumentKind]models.DocumentAccessScope)
	for _, spec := range models.AllDocumentKindSpecs() {
		scopes[spec.Code] = *scope
	}
	result.Available = scope.UserID != ""
	if !result.Available {
		return result, nil
	}
	items, err := s.repo.RecentDocuments(scopes)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		correspondents := item.Correspondents
		if correspondents == nil {
			correspondents = []string{}
		}
		result.Items = append(result.Items, dto.WorkspaceDocument{
			ID: item.ID.String(), DocumentKind: item.DocumentKind,
			DocumentNumber: item.DocumentNumber, DocumentDate: item.DocumentDate,
			RegisteredAt: item.RegisteredAt, Description: item.Description, Correspondents: correspondents,
		})
	}
	return result, nil
}

func (s *WorkspaceService) Registrations(filter models.RegistrationDeskFilter) (*models.RegistrationDeskPage, error) {
	if filter.Page < 1 {
		return nil, models.NewBadRequest("Некорректный номер страницы")
	}
	if err := models.ValidatePageNumber(filter.Page); err != nil {
		return nil, err
	}
	scope, err := s.access.ResolveReadScope()
	if err != nil {
		return nil, err
	}
	scopes := map[models.DocumentKind]models.DocumentAccessScope{}
	for _, spec := range models.AllDocumentKindSpecs() {
		ok, err := s.access.hasPermission(spec.Code, string(models.DocumentActionRegister))
		if err != nil {
			return nil, err
		}
		if ok {
			scopes[spec.Code] = *scope
		}
	}
	if len(scopes) == 0 {
		return nil, models.ErrForbidden
	}
	return s.repo.Registrations(scopes, scope.UserID, filter)
}
