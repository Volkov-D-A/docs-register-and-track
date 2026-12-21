package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestCurrentAccessSummaryMatchesIndividualPermissionChecksIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	departmentID, userID, adminID, otherID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	hash, err := security.HashPassword("AccessPassw0rd!")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO departments (id, name) VALUES ($1, 'Access Department')`, departmentID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, department_id, password_change_required) VALUES
		($1, 'access-reader', $5, 'Access', 'Reader', TRUE, $4, FALSE),
		($2, 'access-admin', $5, 'Access', 'Admin', TRUE, NULL, FALSE),
		($3, 'access-other', $5, 'Access', 'Other', TRUE, NULL, FALSE)`, userID, adminID, otherID, departmentID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES
		($1, 'references', TRUE), ($1, 'admin', FALSE), ($2, 'admin', TRUE)`, userID, adminID)
	require.NoError(t, err)
	for _, rule := range []struct {
		kind, subjectType, subjectKey, action string
		allowed                               bool
	}{
		{"incoming_letter", "department", departmentID.String(), "control_deadlines", true},
		{"incoming_letter", "user", userID.String(), "control_deadlines", false},
		{"incoming_letter", "user", userID.String(), "register", true},
		{"outgoing_letter", "user", userID.String(), "register", true},
		{"citizen_appeal", "department", departmentID.String(), "control_deadlines", false},
		{"administrative_order", "user", otherID.String(), "register", true},
	} {
		_, err = db.Exec(`INSERT INTO document_permissions (kind_code, subject_type, subject_key, action, is_allowed) VALUES ($1, $2, $3, $4, $5)`, rule.kind, rule.subjectType, rule.subjectKey, rule.action, rule.allowed)
		require.NoError(t, err)
	}
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	getSummary := func(login string) dto.CurrentAccessSummary {
		t.Helper()
		loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"`+login+`","password":"AccessPassw0rd!"}`))
		loginResult := httptest.NewRecorder()
		api.Handler().ServeHTTP(loginResult, loginRequest)
		require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
		var session struct {
			AccessToken string `json:"accessToken"`
		}
		require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&session))
		request := httptest.NewRequest(http.MethodGet, "/api/v1/access/current", nil)
		request.Header.Set("Authorization", "Bearer "+session.AccessToken)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var summary dto.CurrentAccessSummary
		require.NoError(t, json.NewDecoder(response.Body).Decode(&summary))
		return summary
	}

	readerSummary := getSummary("access-reader")
	require.Equal(t, []string{models.SystemPermissionReferences}, readerSummary.SystemPermissions)
	require.True(t, readerSummary.Sections.References)
	require.False(t, readerSummary.Sections.Statistics)
	require.False(t, readerSummary.Sections.Reports)
	access := repository.NewDocumentAccessRepository(db)
	require.Len(t, readerSummary.DocumentKinds, len(models.AllDocumentKindSpecs()))
	for i, spec := range models.AllDocumentKindSpecs() {
		kind := readerSummary.DocumentKinds[i]
		require.Equal(t, string(spec.Code), kind.Code)
		expected := make([]string, 0)
		for _, action := range spec.SupportedActions {
			allowed, err := access.HasPermission(string(spec.Code), string(action), departmentID.String(), userID.String())
			require.NoError(t, err)
			if allowed {
				expected = append(expected, string(action))
			}
		}
		require.Equal(t, expected, kind.AvailableActions)
	}
	require.Equal(t, []string{"register", "control_deadlines"}, readerSummary.DocumentKinds[0].AvailableActions)
	require.Equal(t, []string{"register"}, readerSummary.DocumentKinds[1].AvailableActions)

	adminSummary := getSummary("access-admin")
	require.Equal(t, []string{models.SystemPermissionAdmin}, adminSummary.SystemPermissions)
	require.True(t, adminSummary.Sections.Settings)
	for _, kind := range adminSummary.DocumentKinds {
		require.Empty(t, kind.AvailableActions)
	}
}

func TestSectionManagementIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	hash, err := security.HashPassword("AccessPassw0rd!")
	require.NoError(t, err)
	admin, user := uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO users (id,login,password_hash,last_name,first_name,no_patronymic,password_change_required)
 VALUES($1,'manager',$3,'A','Admin',true,false),($2,'reader',$3,'B','Reader',true,false)`, admin, user, hash)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO user_system_permissions(user_id,permission,is_allowed) VALUES($1,'admin',true)", admin)
	require.NoError(t, err)
	handler := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()}).Handler()
	manager := openAuthIntegrationSession(t, handler, "manager", "AccessPassw0rd!")
	reader := openAuthIntegrationSession(t, handler, "reader", "AccessPassw0rd!")
	request := func(token, method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/admin/document-sections"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		require.Equal(t, status, res.Code, res.Body.String())
		return res.Body.String()
	}
	request(reader, "GET", "", "", 403)
	request(reader, "POST", "/rebuilds", `{"all":true}`, 403)
	request(manager, "POST", "/rebuilds", "{}", 400)
	request(manager, "POST", "/rebuilds", `{"all":true,"userIds":["`+user.String()+`"]}`, 400)
	var job dto.SectionJob
	require.NoError(t, json.Unmarshal([]byte(request(manager, "POST", "/rebuilds", `{"userIds":["`+user.String()+`"]}`, 202)), &job))
	require.Equal(t, 1, job.Total)
	request(reader, "GET", "/rebuilds/"+job.ID, "", 403)
	request(manager, "GET", "/rebuilds/"+job.ID, "", 200)
	require.Contains(t, request(manager, "GET", "?search=Reader", "", 200), user.String())
}

func TestSectionHeartbeatIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	hash, err := security.HashPassword("AccessPassw0rd!")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO users(login,password_hash,last_name,first_name,no_patronymic,password_change_required) VALUES('reader',$1,'Test','Reader',true,false)", hash)
	require.NoError(t, err)
	api := newIntegrationManagementAPI(t, &App{db: database.Wrap(db), cfg: validConfig(), events: &liveevents.Bus{}})
	token := openAuthIntegrationSession(t, api.Handler(), "reader", "AccessPassw0rd!")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	ticks := make(chan time.Time, 1)
	w := &eventTestWriter{ResponseRecorder: httptest.NewRecorder()}
	var flushes int
	w.onFlush = func() {
		flushes++
		switch flushes {
		case 1:
			// Simulate a worker in another process with no local bus publication.
			more, err := (repository.SectionWorker{DB: db}).Step(ctx)
			require.NoError(t, err)
			require.True(t, more)
			ticks <- time.Now()
		case 2:
			require.Contains(t, w.Body.String(), "event: access-changed")
			ticks <- time.Now()
		default:
			cancel()
		}
	}
	api.streamSessionEvents(w, req, ticks)
	require.Equal(t, 3, flushes)
	require.Contains(t, w.Body.String(), "event: heartbeat")
}
