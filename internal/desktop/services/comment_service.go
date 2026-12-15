package services

import (
	"context"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

type CommentService struct{ server serverclient.CommentClient }

func NewCommentService(client serverclient.CommentClient) *CommentService {
	return &CommentService{server: client}
}

func (s *CommentService) List(documentID string) ([]dto.DocumentComment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.server.ListComments(ctx, documentID)
}
func (s *CommentService) Add(documentID, text string) (*dto.DocumentComment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.server.AddComment(ctx, documentID, text)
}
