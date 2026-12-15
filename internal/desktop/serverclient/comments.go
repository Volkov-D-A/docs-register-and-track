package serverclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

type CommentClient interface {
	ListComments(context.Context, string) ([]dto.DocumentComment, error)
	AddComment(context.Context, string, string) (*dto.DocumentComment, error)
}

func commentsPath(id string) string { return "/api/v1/documents/" + url.PathEscape(id) + "/comments" }

func (c *Client) ListComments(ctx context.Context, id string) ([]dto.DocumentComment, error) {
	var comments []dto.DocumentComment
	err := c.doUserRequest(ctx, http.MethodGet, commentsPath(id), nil, http.StatusOK, &comments)
	return comments, err
}

func (c *Client) AddComment(ctx context.Context, id, text string) (*dto.DocumentComment, error) {
	var comment dto.DocumentComment
	if err := c.doUserRequest(ctx, http.MethodPost, commentsPath(id), dto.AddDocumentCommentRequest{Text: text}, http.StatusCreated, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}
