package server

import (
	"net/http"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/services"
)

func (api *managementAPI) reportService(w http.ResponseWriter, r *http.Request) *services.ReportingService {
	user := authenticatedFromContext(r.Context()).User
	scope := resolveDataScope(w, r, user, models.SystemPermissionFullReports)
	if scope == "" {
		return nil
	}
	return api.reporting(user, scope)
}

func (api *managementAPI) runReport(w http.ResponseWriter, r *http.Request) {
	var req models.ReportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	service := api.reportService(w, r)
	if service == nil {
		return
	}
	result, err := service.Run(r.Context(), req)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *managementAPI) reportFilterOptions(w http.ResponseWriter, r *http.Request) {
	service := api.reportService(w, r)
	if service == nil {
		return
	}
	result, err := service.FilterOptions()
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
