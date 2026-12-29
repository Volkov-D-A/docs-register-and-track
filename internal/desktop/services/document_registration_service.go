package services

import (
	"errors"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/operations"
	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

// DocumentRegistrationService exposes document commands through the HTTP API.
type DocumentRegistrationService struct {
	client    serverclient.DocumentCommandClient
	lifecycle *operations.Lifecycle
}

func NewDocumentRegistrationService(client serverclient.DocumentCommandClient, lifecycle *operations.Lifecycle) *DocumentRegistrationService {
	return &DocumentRegistrationService{client: client, lifecycle: lifecycle}
}

// Register делегирует регистрацию документа обработчику по kindCode.
func (s *DocumentRegistrationService) Register(kindCode string, req any) (any, error) {
	ctx, release := s.lifecycle.OperationContext()
	defer release()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.client == nil {
		return nil, errors.New("docflow-server document command client is not configured")
	}
	kind := models.DocumentKind(kindCode)
	normalizedReq, err := dto.NormalizeDocumentRegisterRequest(kind, req)
	if err != nil {
		return nil, err
	}
	return s.client.RegisterDocument(ctx, kindCode, normalizedReq)
}

// Update делегирует обновление документа обработчику по kindCode.
func (s *DocumentRegistrationService) Update(kindCode string, req any) (any, error) {
	ctx, release := s.lifecycle.OperationContext()
	defer release()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.client == nil {
		return nil, errors.New("docflow-server document command client is not configured")
	}
	kind := models.DocumentKind(kindCode)
	normalizedReq, err := dto.NormalizeDocumentUpdateRequest(kind, req)
	if err != nil {
		return nil, err
	}
	return s.client.UpdateDocument(ctx, kindCode, normalizedReq)
}

// CreateAdminDraft создает административный черновик с зарезервированным номером.
func (s *DocumentRegistrationService) CreateAdminDraft(kindCode string, req dto.AdminDraftCreateRequest) (any, error) {
	ctx, release := s.lifecycle.OperationContext()
	defer release()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.client == nil {
		return nil, errors.New("docflow-server document command client is not configured")
	}
	return s.client.CreateAdminDocumentDraft(ctx, kindCode, req)
}

func (s *DocumentRegistrationService) DocumentEdit(req dto.DocumentEditRequest) (dto.DocumentEditResult, error) {
	ctx, release := s.lifecycle.OperationContext()
	defer release()
	if s.client == nil {
		return dto.DocumentEditResult{}, errors.New("docflow-server document command client is not configured")
	}
	return s.client.DocumentEdit(ctx, req)
}
