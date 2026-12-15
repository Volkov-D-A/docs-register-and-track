package server

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/google/uuid"
)

func (api *managementAPI) listSections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := strconv.Atoi(q.Get("page"))
	if q.Get("page") == "" {
		page = 1
	} else if err != nil || page < 1 || page > 10000000 {
		writeUserError(w, models.NewBadRequest("Некорректная страница"))
		return
	}
	result, err := api.sections.ListSections(r.Context(), strings.TrimSpace(q.Get("search")), q.Get("department"), page)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
func (api *managementAPI) rebuildSections(w http.ResponseWriter, r *http.Request) {
	var req dto.SectionRebuild
	if err := decodeJSON(r, &req); err != nil {
		writeUserError(w, models.NewBadRequest("Некорректные параметры пересчёта"))
		return
	}
	result, err := api.sections.RebuildSections(r.Context(), authenticatedFromContext(r.Context()).User, req)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}
func (api *managementAPI) sectionJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeUserError(w, models.NewBadRequest("Некорректный идентификатор задания"))
		return
	}
	result, err := api.sections.SectionJob(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeUserError(w, models.NewNotFound("Задание не найдено"))
		return
	}
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
