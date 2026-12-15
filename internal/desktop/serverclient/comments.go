package serverclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

type CommentClient interface {
	ListComments(context.Context, string, string) (dto.DocumentCommentPage, error)
	AddComment(context.Context, string, string, string) (*dto.DocumentComment, error)
}

func commentsPath(id string) string { return "/api/v1/documents/" + url.PathEscape(id) + "/comments" }

func (c *Client) ListComments(ctx context.Context, id, cursor string) (dto.DocumentCommentPage, error) {
	var comments dto.DocumentCommentPage
	err := c.doUserRequest(ctx, http.MethodGet, commentsPath(id)+"?cursor="+url.QueryEscape(cursor), nil, http.StatusOK, &comments)
	return comments, err
}

func (c *Client) AddComment(ctx context.Context, id, text, key string) (*dto.DocumentComment, error) {
	var comment dto.DocumentComment
	if err := c.doUserRequestWithIdempotency(ctx, http.MethodPost, commentsPath(id), dto.AddDocumentCommentRequest{Text: text}, http.StatusCreated, &comment, key); err != nil {
		return nil, err
	}
	return &comment, nil
}
