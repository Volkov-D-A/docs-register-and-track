package server

import (
	"context"
	"net/http"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type workspaceAPI interface {
	Registrations(models.RegistrationDeskFilter) (*models.RegistrationDeskPage, error)
	GetRecentDocuments() (*dto.WorkspaceDocuments, error)
}

type statisticsAPI interface {
	GetDocumentStatistics() (*models.DocumentStatistics, error)
	GetDocumentReport(string, string, string, string, string, string) (*models.DocumentStatisticsReport, error)
	GetDocumentFilterOptions() (*models.DocumentStatisticsFilters, error)
	GetDeadlineStatistics() (*models.DeadlineStatistics, error)
	GetDeadlineReport(string, string, bool, string) (*models.DeadlineStatisticsReport, error)
	GetDeadlineFilterOptions() (*models.DeadlineStatisticsFilters, error)
	GetSystemStatistics(ctx context.Context) (*models.SystemStatistics, error)
}

type documentStatisticsReportRequest struct {
	StartDate      string `json:"startDate"`
	EndDate        string `json:"endDate"`
	GroupBy        string `json:"groupBy"`
	KindCode       string `json:"kindCode"`
	NomenclatureID string `json:"nomenclatureId"`
	UserID         string `json:"userId"`
}
type deadlineStatisticsReportRequest struct {
	StartDate   string `json:"startDate"`
	EndDate     string `json:"endDate"`
	OnlyOverdue bool   `json:"onlyOverdue"`
	UserID      string `json:"userId"`
}

func (api *managementAPI) workspaceService(r *http.Request) workspaceAPI {
	return api.workspace(authenticatedFromContext(r.Context()).User)
}
func (api *managementAPI) statisticsService(w http.ResponseWriter, r *http.Request) statisticsAPI {
	user := authenticatedFromContext(r.Context()).User
	scope := resolveDataScope(w, r, user, models.SystemPermissionFullStatistics)
	if scope == "" {
		return nil
	}
	return api.statistics(user, scope)
}

func resolveDataScope(w http.ResponseWriter, r *http.Request, user *models.User, permission string) string {
	scope := r.URL.Query().Get("scope")
	department := user.IsDocumentParticipant && user.DepartmentID != nil
	full := contains(user.SystemPermissions, permission)
	if scope == "" {
		if department {
			scope = "department"
		} else {
			scope = "all"
		}
	}
	switch scope {
	case "department":
		if department {
			return scope
		}
	case "all":
		if full {
			return scope
		}
	default:
		writeUserError(w, models.NewBadRequest("неизвестная область данных"))
		return ""
	}
	writeUserError(w, models.ErrForbidden)
	return ""
}

func writeStatisticsResult(w http.ResponseWriter, result any, err error) {
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *managementAPI) getDocumentStatistics(w http.ResponseWriter, r *http.Request) {
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDocumentStatistics()
	writeStatisticsResult(w, result, err)
}
func (api *managementAPI) getDocumentStatisticsFilters(w http.ResponseWriter, r *http.Request) {
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDocumentFilterOptions()
	writeStatisticsResult(w, result, err)
}
func (api *managementAPI) getDeadlineStatistics(w http.ResponseWriter, r *http.Request) {
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDeadlineStatistics()
	writeStatisticsResult(w, result, err)
}
func (api *managementAPI) getDeadlineStatisticsFilters(w http.ResponseWriter, r *http.Request) {
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDeadlineFilterOptions()
	writeStatisticsResult(w, result, err)
}
func (api *managementAPI) getSystemStatistics(w http.ResponseWriter, r *http.Request) {
	result, err := api.statistics(authenticatedFromContext(r.Context()).User, "").GetSystemStatistics(r.Context())
	writeStatisticsResult(w, result, err)
}
func (api *managementAPI) getDocumentStatisticsReport(w http.ResponseWriter, r *http.Request) {
	var req documentStatisticsReportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDocumentReport(req.StartDate, req.EndDate, req.GroupBy, req.KindCode, req.NomenclatureID, req.UserID)
	writeStatisticsResult(w, result, err)
}

func (api *managementAPI) getDeadlineStatisticsReport(w http.ResponseWriter, r *http.Request) {
	var req deadlineStatisticsReportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	svc := api.statisticsService(w, r)
	if svc == nil {
		return
	}
	result, err := svc.GetDeadlineReport(req.StartDate, req.EndDate, req.OnlyOverdue, req.UserID)
	writeStatisticsResult(w, result, err)
}

func (api *managementAPI) getWorkspaceDocuments(w http.ResponseWriter, r *http.Request) {
	result, err := api.workspaceService(r).GetRecentDocuments()
	writeStatisticsResult(w, result, err)
}

func (api *managementAPI) getRegistrations(w http.ResponseWriter, r *http.Request) {
	var filter models.RegistrationDeskFilter
	if err := decodeJSON(r, &filter); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	result, err := api.workspaceService(r).Registrations(filter)
	writeStatisticsResult(w, result, err)
}
