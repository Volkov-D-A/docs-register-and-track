package server

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type commentAPI interface {
	List(context.Context, uuid.UUID, string) (dto.DocumentCommentPage, error)
	Add(context.Context, uuid.UUID, string, string) (dto.DocumentComment, error)
}

func (api *managementAPI) documentComments(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeUserError(w, models.NewBadRequest("Некорректный идентификатор документа"))
		return
	}
	service := api.comments(authenticatedFromContext(r.Context()).User)
	if r.Method == http.MethodPost {
		var req dto.AddDocumentCommentRequest
		if err := decodeJSON(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
			return
		}
		key, err := documentIdempotencyKey(r)
		if err != nil {
			writeUserError(w, err)
			return
		}
		comment, err := service.Add(r.Context(), id, req.Text, key)
		if err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, comment)
		return
	}
	comments, err := service.List(r.Context(), id, r.URL.Query().Get("cursor"))
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comments)
}
