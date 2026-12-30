package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/observability"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestWorkspaceAndStatisticsAPIEnforceServerPermissionsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	password := "StatisticsPassw0rd!"
	hash, err := security.HashPassword(password)
	require.NoError(t, err)
	adminID, readerID := uuid.New(), uuid.New()
	const adminLogin, readerLogin = "statistics-admin", "statistics-reader"
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, $2, $5, 'Statistics', 'Admin', TRUE, TRUE, FALSE),
		       ($3, $4, $5, 'Statistics', 'Reader', TRUE, TRUE, FALSE)`, adminID, adminLogin, readerID, readerLogin, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, 'admin', TRUE)`, adminID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_permissions(kind_code, subject_type, subject_key, action)
		VALUES ('incoming_letter', 'user', $1, 'register'), ('outgoing_letter', 'user', $1, 'register')`, readerID.String())
	require.NoError(t, err)

	department := uuid.New()
	_, err = db.Exec(`INSERT INTO departments(id,name) VALUES($1,'Statistics')`, department)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE users SET department_id=$1,is_document_participant=true WHERE id=$2`, department, readerID)
	require.NoError(t, err)
	year := time.Now().In(models.OrganizationLocation()).Year()
	for i, fixture := range []struct {
		kind      models.DocumentKind
		docType   string
		date      string
		registrar uuid.UUID
	}{
		{models.DocumentKindIncomingLetter, models.DocumentTypeLetter, fmt.Sprintf("%d-01-01", year), readerID},
		{models.DocumentKindIncomingLetter, models.DocumentTypeLetter, fmt.Sprintf("%d-01-31", year), adminID},
		{models.DocumentKindOutgoingLetter, models.DocumentTypeLetter, fmt.Sprintf("%d-12-31", year), adminID},
		{models.DocumentKindCitizenAppeal, models.DocumentTypeCitizenAppeal, fmt.Sprintf("%d-03-01", year), adminID},
		{models.DocumentKindIncomingLetter, models.DocumentTypeLetter, fmt.Sprintf("%d-12-31", year-1), readerID},
	} {
		nom, number := uuid.New(), fmt.Sprintf("ST/%d", i+1)
		_, err := db.Exec(`INSERT INTO nomenclature (id, name, index, year, kind_codes)
			VALUES ($1, 'Statistics fixture ' || $2, $2, $3, ARRAY[$4])`, nom, number, year, fixture.kind)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, 'Statistics fixture', $7)`, uuid.New(), fixture.kind, nom, number, fixture.date, fixture.docType, fixture.registrar)
		require.NoError(t, err)
	}

	api := newIntegrationManagementAPI(t, &App{db: db, cfg: &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}}, metrics: observability.NewRegistry(32)})
	login := func(username string) string {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"`+username+`","password":"`+password+`"}`))
		res := httptest.NewRecorder()
		api.Handler().ServeHTTP(res, req)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		var session struct {
			AccessToken string `json:"accessToken"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&session))
		require.NotEmpty(t, session.AccessToken)
		return session.AccessToken
	}
	readerToken, adminToken := login(readerLogin), login(adminLogin)

	request := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, req)
		return response
	}

	workspace := request("/api/v1/workspace/documents", readerToken)
	require.Equal(t, http.StatusOK, workspace.Code, workspace.Body.String())
	documents := request("/api/v1/statistics/documents", readerToken)
	require.Equal(t, http.StatusOK, documents.Code, documents.Body.String())
	var stats models.DocumentStatistics
	require.NoError(t, json.NewDecoder(documents.Body).Decode(&stats))
	require.Equal(t, year, stats.Year)
	require.Equal(t, 3, stats.TotalYear)
	type monthCategory struct {
		month int
		key   string
	}
	nonZero := func(points []models.StatisticsSeriesPoint) map[monthCategory]int {
		result := make(map[monthCategory]int)
		for _, point := range points {
			if point.Value != 0 {
				key := monthCategory{point.Month, point.CategoryKey}
				require.NotContains(t, result, key)
				result[key] = point.Value
			}
		}
		return result
	}
	require.Equal(t, map[monthCategory]int{{1, "incoming_letter"}: 2, {12, "outgoing_letter"}: 1}, nonZero(stats.DocumentsByKindMonthly))
	require.Equal(t, map[monthCategory]int{{1, readerID.String()}: 1, {1, adminID.String()}: 1, {12, adminID.String()}: 1}, nonZero(stats.DocumentsByRegistrarMonthly))

	require.Equal(t, http.StatusForbidden, request("/api/v1/statistics/documents?scope=all", readerToken).Code)
	require.Equal(t, http.StatusForbidden, request("/api/v1/statistics/documents", adminToken).Code)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'full_statistics')`, readerID)
	require.NoError(t, err)
	full := request("/api/v1/statistics/documents?scope=all", readerToken)
	require.Equal(t, http.StatusOK, full.Code, full.Body.String())
	require.NoError(t, json.NewDecoder(full.Body).Decode(&stats))
	require.Equal(t, 4, stats.TotalYear)
	forbidden := request("/api/v1/statistics/system", readerToken)
	require.Equal(t, http.StatusForbidden, forbidden.Code, forbidden.Body.String())
	system := request("/api/v1/statistics/system", adminToken)
	require.Equal(t, http.StatusOK, system.Code, system.Body.String())
}
