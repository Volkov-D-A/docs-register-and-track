package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func (api *managementAPI) documentComments(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeUserError(w, models.NewBadRequest("Некорректный идентификатор документа"))
		return
	}
	user := authenticatedFromContext(r.Context()).User
	access := api.commentAccess(user)
	if r.Method == http.MethodPost {
		if err := access.RequireDocumentAction(id, string(models.DocumentActionRegister)); err != nil {
			writeUserError(w, err)
			return
		}
		var req dto.AddDocumentCommentRequest
		if err := decodeJSON(r, &req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
			return
		}
		body := strings.TrimSpace(req.Text)
		if body == "" || strings.ContainsRune(body, 0) || utf8.RuneCountInString(body) > 4000 {
			writeUserError(w, models.NewBadRequest("Введите комментарий длиной от 1 до 4000 символов"))
			return
		}
		comment, err := api.comments.Add(r.Context(), id, user.ID, body)
		if err != nil {
			writeUserError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, comment)
		return
	}
	if err := access.RequireReadAnyType(id); err != nil {
		writeUserError(w, err)
		return
	}
	comments, err := api.comments.List(r.Context(), id)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comments)
}
