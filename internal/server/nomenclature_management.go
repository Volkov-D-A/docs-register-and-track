package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type nomenclatureManagementStore interface {
	GetAll(int, string) ([]models.Nomenclature, error)
	GetActiveByKind(string, int) ([]models.Nomenclature, error)
	CreateWithOutbox(string, string, int, []string, string, string, int, []models.OutboxEvent) (*models.Nomenclature, error)
	UpdateWithOutbox(uuid.UUID, string, string, int, []string, string, string, bool, []models.OutboxEvent) (*models.Nomenclature, error)
	DeleteWithOutbox(uuid.UUID, []models.OutboxEvent) error
}

type nomenclatureCreateRequest struct {
	Name          string   `json:"name"`
	Index         string   `json:"index"`
	Year          int      `json:"year"`
	KindCodes     []string `json:"kindCodes"`
	Separator     string   `json:"separator"`
	NumberingMode string   `json:"numberingMode"`
	StartNumber   int      `json:"startNumber"`
}

type nomenclatureUpdateRequest struct {
	Name          string   `json:"name"`
	Index         string   `json:"index"`
	Year          int      `json:"year"`
	KindCodes     []string `json:"kindCodes"`
	Separator     string   `json:"separator"`
	NumberingMode string   `json:"numberingMode"`
	IsActive      bool     `json:"isActive"`
}

func (api *managementAPI) listNomenclature(w http.ResponseWriter, r *http.Request) {
	year, err := optionalQueryInt(r, "year")
	if err != nil {
		writeUserError(w, models.NewBadRequestWrapped("год должен быть целым числом", err))
		return
	}
	items, err := api.nomenclature.GetAll(year, strings.TrimSpace(r.URL.Query().Get("kindCode")))
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.MapNomenclatures(items))
}

func (api *managementAPI) listActiveNomenclature(w http.ResponseWriter, r *http.Request) {
	items, err := api.nomenclature.GetActiveByKind(strings.TrimSpace(r.URL.Query().Get("kindCode")), time.Now().In(models.OrganizationLocation()).Year())
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.MapNomenclatures(items))
}

func normalizeNomenclatureFields(mode string, index, separator *string) error {
	*index = strings.TrimSpace(*index)
	*separator = strings.TrimSpace(*separator)
	switch mode {
	case "index_and_number":
		if *index == "" || *separator == "" {
			return models.NewBadRequest("для нумерации по индексу нужны индекс и разделитель")
		}
	case "manual_only", "number_only":
		*separator = ""
	default:
		return models.NewBadRequest("неизвестный режим нумерации")
	}
	return nil
}

func nomenclatureKindLabels(codes []string) (string, error) {
	if len(codes) == 0 {
		return "", models.NewBadRequest("выберите хотя бы один вид документа")
	}
	seen := make(map[string]bool)
	labels := make([]string, 0, len(codes))
	for _, code := range codes {
		kind := models.DocumentKind(code)
		if _, ok := models.GetDocumentKindSpec(kind); !ok {
			return "", models.NewBadRequest("неизвестный вид документа")
		}
		if seen[code] {
			return "", models.NewBadRequest("вид документа указан повторно")
		}
		seen[code] = true
		labels = append(labels, kind.Label())
	}
	return strings.Join(labels, ", "), nil
}

func caseTitle(name, index string) string {
	title := fmt.Sprintf("«%s»", name)
	if index != "" {
		title += fmt.Sprintf(" (%s)", index)
	}
	return title
}

func (api *managementAPI) createNomenclature(w http.ResponseWriter, r *http.Request) {
	var req nomenclatureCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	labels, err := nomenclatureKindLabels(req.KindCodes)
	if err != nil {
		writeUserError(w, err)
		return
	}
	if err := normalizeNomenclatureFields(req.NumberingMode, &req.Index, &req.Separator); err != nil {
		writeUserError(w, err)
		return
	}
	details := fmt.Sprintf("Создано дело %s, виды: %s, год: %d", caseTitle(req.Name, req.Index), labels, req.Year)
	if req.NumberingMode == "manual_only" {
		req.StartNumber = 1
	} else if req.StartNumber < 1 {
		writeUserError(w, models.NewBadRequest("укажите положительный стартовый номер"))
		return
	} else {
		details += fmt.Sprintf(", стартовый номер: %d", req.StartNumber)
	}
	effect, err := nomenclatureAuditEffect(r, "nomenclature:"+uuid.NewString()+":create", "NOMENCLATURE_CREATE", details)
	if err != nil {
		writeUserError(w, err)
		return
	}
	item, err := api.nomenclature.CreateWithOutbox(req.Name, req.Index, req.Year, req.KindCodes, req.Separator, req.NumberingMode, req.StartNumber, []models.OutboxEvent{effect})
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, dto.MapNomenclature(item))
}

func (api *managementAPI) updateNomenclature(w http.ResponseWriter, r *http.Request) {
	id, ok := parseNomenclatureID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req nomenclatureUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	labels, err := nomenclatureKindLabels(req.KindCodes)
	if err != nil {
		writeUserError(w, err)
		return
	}
	if err := normalizeNomenclatureFields(req.NumberingMode, &req.Index, &req.Separator); err != nil {
		writeUserError(w, err)
		return
	}
	effect, err := nomenclatureAuditEffect(r, "nomenclature:"+id.String()+":update:"+uuid.NewString(), "NOMENCLATURE_UPDATE", "Обновлено дело "+caseTitle(req.Name, req.Index)+", виды: "+labels)
	if err != nil {
		writeUserError(w, err)
		return
	}
	item, err := api.nomenclature.UpdateWithOutbox(id, req.Name, req.Index, req.Year, req.KindCodes, req.Separator, req.NumberingMode, req.IsActive, []models.OutboxEvent{effect})
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.MapNomenclature(item))
}

func (api *managementAPI) deleteNomenclature(w http.ResponseWriter, r *http.Request) {
	id, ok := parseNomenclatureID(w, r.PathValue("id"))
	if !ok {
		return
	}
	effect, err := nomenclatureAuditEffect(r, "nomenclature:"+id.String()+":delete", "NOMENCLATURE_DELETE", fmt.Sprintf("Удалено дело (ID: %s)", id))
	if err != nil {
		writeUserError(w, err)
		return
	}
	if err := api.nomenclature.DeleteWithOutbox(id, []models.OutboxEvent{effect}); err != nil {
		writeUserError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func optionalQueryInt(r *http.Request, key string) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0, nil
	}
	return strconv.Atoi(raw)
}

func parseNomenclatureID(w http.ResponseWriter, raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		writeUserError(w, models.NewBadRequestWrapped("неверный ID номенклатуры", err))
		return uuid.Nil, false
	}
	return id, true
}

func nomenclatureAuditEffect(r *http.Request, key, action, details string) (models.OutboxEvent, error) {
	auth := authenticatedFromContext(r.Context())
	return userAuditEffect(auth.User, key, action, details)
}
