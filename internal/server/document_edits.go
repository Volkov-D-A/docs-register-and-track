package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/services"
	"github.com/google/uuid"
)

// Bind each form nonce to the authenticated session without persisting bearer credentials.
func editKey(session []byte, token string) (string, error) {
	nonce, err := uuid.Parse(token)
	if err != nil || nonce == uuid.Nil {
		return "", models.NewConflict("Откройте документ заново для получения блокировки")
	}
	mac := hmac.New(sha256.New, session)
	mac.Write(nonce[:])
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func (api *managementAPI) notifyEdit(id string) {
	if api.events != nil {
		api.events.PublishChange(liveevents.Change{DocumentID: id, Resource: "edit"})
	}
}

func (api *managementAPI) documentEdit(w http.ResponseWriter, r *http.Request) {
	var req dto.DocumentEditRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	result, err := api.handleDocumentEdit(r, req)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *managementAPI) handleDocumentEdit(r *http.Request, req dto.DocumentEditRequest) (dto.DocumentEditResult, error) {
	var result dto.DocumentEditResult
	if len(req.IDs) == 0 || len(req.IDs) > 500 || req.Action != "status" && len(req.IDs) != 1 {
		return result, models.NewBadRequest("Неверное количество документов")
	}
	ids := make([]uuid.UUID, len(req.IDs))
	for i, value := range req.IDs {
		id, err := uuid.Parse(value)
		if err != nil {
			return result, models.NewBadRequest("Неверный ID документа")
		}
		ids[i] = id
	}
	ctx := r.Context()
	auth := authenticatedFromContext(ctx)
	access := services.NewDocumentAccessService(requestDocumentPrincipal{user: auth.User}, api.sections, api.documents)
	if req.Action == "status" {
		allowed, err := access.ResolveReadableDocumentIDs(ids)
		if err != nil {
			return result, err
		}
		visible := []uuid.UUID{}
		for _, id := range ids {
			if allowed[id] {
				visible = append(visible, id)
			}
		}
		result.Locks, err = api.documents.EditStatuses(ctx, visible)
		return result, err
	}
	id := ids[0]
	key, err := editKey(auth.TokenHash, req.Token)
	if err != nil {
		return result, err
	}
	if req.Action != "release" {
		if err := access.RequireDocumentAction(id, "register"); err != nil {
			return result, err
		}
	}
	switch req.Action {
	case "acquire":
		result.Version, err = api.documents.AcquireEdit(ctx, id, auth.User.ID, key)
	case "renew":
		return result, api.documents.RenewEdit(ctx, id, auth.User.ID, key)
	case "release":
		released, err := api.documents.ReleaseEdit(ctx, id, auth.User.ID, key)
		if !released || err != nil {
			return result, err
		}
	default:
		return result, models.NewBadRequest("Неизвестная операция блокировки")
	}
	if err == nil {
		api.notifyEdit(id.String())
	}
	return result, err
}
