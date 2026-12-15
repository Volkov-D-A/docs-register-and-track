package services

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type CommentStore interface {
	List(context.Context, uuid.UUID, string) (dto.DocumentCommentPage, error)
	Add(context.Context, uuid.UUID, uuid.UUID, string, string) (dto.DocumentComment, error)
}

type CommentService struct {
	store  CommentStore
	access *DocumentAccessService
}

func NewCommentService(store CommentStore, access *DocumentAccessService) *CommentService {
	return &CommentService{store: store, access: access}
}

func (s *CommentService) List(ctx context.Context, id uuid.UUID, cursor string) (dto.DocumentCommentPage, error) {
	if err := s.access.RequireReadAnyType(id); err != nil {
		return dto.DocumentCommentPage{}, err
	}
	return s.store.List(ctx, id, cursor)
}

func (s *CommentService) Add(ctx context.Context, id uuid.UUID, text, key string) (dto.DocumentComment, error) {
	if err := s.access.RequireDocumentAction(id, string(models.DocumentActionRegister)); err != nil {
		return dto.DocumentComment{}, err
	}
	author, err := s.access.GetCurrentReadUserID()
	if err != nil {
		return dto.DocumentComment{}, err
	}
	body := strings.TrimSpace(text)
	if body == "" || strings.ContainsRune(body, 0) || utf8.RuneCountInString(body) > 4000 {
		return dto.DocumentComment{}, models.NewBadRequest("Введите комментарий длиной от 1 до 4000 символов")
	}
	return s.store.Add(ctx, id, author, body, key)
}
