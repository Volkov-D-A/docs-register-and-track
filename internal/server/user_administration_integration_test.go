package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestUserAdministrationAPIPersistsAccessWithAuditIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	outbox := repository.NewOutboxRepository(db)
	users := repository.NewUserRepository(db)
	users.SetOutbox(outbox)
	access := repository.NewDocumentAccessRepository(db)
	access.SetOutbox(outbox)
	sessions := repository.NewServerSessionRepository(db)
	hash, err := security.HashPassword("AdminPassw0rd!")
	require.NoError(t, err)
	adminID, targetID, departmentID := uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO departments (id, name) VALUES ($1, 'Integration Department')`, departmentID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, is_document_participant, department_id, password_change_required) VALUES
		($1, 'access-admin', $3, 'Access', 'Admin', TRUE, TRUE, FALSE, NULL, FALSE),
		($2, 'access-target', $3, 'Access', 'Target', TRUE, TRUE, TRUE, $4, FALSE)`, adminID, targetID, hash, departmentID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, $2, TRUE)`, adminID, models.SystemPermissionAdmin)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id, permission, is_allowed) VALUES ($1, 'admin', TRUE)`, targetID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_permissions(kind_code, subject_type, subject_key, action, is_allowed)
		VALUES ('outgoing_letter', 'user', $1, 'register', TRUE), ('incoming_letter', 'user', $1, 'control_deadlines', FALSE)`, targetID.String())
	require.NoError(t, err)

	api := &managementAPI{
		cfg:       &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}},
		authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: sessions,
		audit: repository.NewAdminAuditLogRepository(db), userCommands: users,
		userAccess: access, departments: repository.NewDepartmentRepository(db),
	}
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"access-admin","password":"AdminPassw0rd!"}`))
	loginResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResult, login)
	require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
	var loginBody struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&loginBody))
	profileRequest := httptest.NewRequest(http.MethodPatch, "/api/v1/profile", strings.NewReader(`{"login":"access-admin-renamed","lastName":"Access","firstName":"Admin Renamed","noPatronymic":true}`))
	profileRequest.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	profileResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(profileResult, profileRequest)
	require.Equal(t, http.StatusOK, profileResult.Code, profileResult.Body.String())

	handler := api.Handler()
	targetToken := openAuthIntegrationSession(t, handler, "access-target", "AdminPassw0rd!")
	listUsers := func() int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
		req.Header.Set("Authorization", "Bearer "+targetToken)
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		return result.Code
	}
	require.Equal(t, http.StatusOK, listUsers())

	accessRequest := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+targetID.String()+"/access-profile", strings.NewReader(`{"systemPermissions":[{"permission":"references","isAllowed":true}],"permissions":[{"kindCode":"incoming_letter","action":"register","isAllowed":true}]}`))
	accessRequest.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	accessResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(accessResult, accessRequest)
	require.Equal(t, http.StatusNoContent, accessResult.Code, accessResult.Body.String())

	require.Equal(t, http.StatusForbidden, listUsers())
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, targetToken))

	var systemRules, documentRules, affected string
	var effects int
	var profileLogin string
	require.NoError(t, db.QueryRow(`SELECT login FROM users WHERE id=$1`, adminID).Scan(&profileLogin))
	require.NoError(t, db.QueryRow(`SELECT COALESCE(jsonb_agg(jsonb_build_array(permission, is_allowed)), '[]') FROM user_system_permissions WHERE user_id=$1`, targetID).Scan(&systemRules))
	require.JSONEq(t, `[["references", true]]`, systemRules)
	require.NoError(t, db.QueryRow(`SELECT COALESCE(jsonb_agg(jsonb_build_array(kind_code, action, is_allowed)), '[]')
		FROM document_permissions WHERE subject_type='user' AND subject_key=$1`, targetID.String()).Scan(&documentRules))
	require.JSONEq(t, `[["incoming_letter", "register", true]]`, documentRules)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit).Scan(&effects))
	require.Equal(t, "access-admin-renamed", profileLogin)
	require.Equal(t, 2, effects)
	require.NoError(t, db.QueryRow(`SELECT payload->'AffectedUserIDs' FROM event_outbox
		WHERE event_type=$1 AND payload->>'Action'='USER_ACCESS_UPDATE' AND payload->>'UserID'=$2`, models.OutboxEventAudit, adminID.String()).Scan(&affected))
	require.JSONEq(t, `["`+targetID.String()+`"]`, affected)
}

func TestDepartmentAPIPersistsCRUDWithAuditOutboxIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	outbox := repository.NewOutboxRepository(db)
	users := repository.NewUserRepository(db)
	users.SetOutbox(outbox)
	departments := repository.NewDepartmentRepository(db)
	departments.SetOutbox(outbox)
	sessions := repository.NewServerSessionRepository(db)
	hash, err := security.HashPassword("AdminPassw0rd!")
	require.NoError(t, err)
	adminID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'department-admin', $2, 'Department', 'Admin', TRUE, TRUE, FALSE)`, adminID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, $2, TRUE)`, adminID, models.SystemPermissionAdmin)
	require.NoError(t, err)

	api := &managementAPI{
		cfg:       &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}},
		authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: sessions,
		departments: departments,
	}
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"department-admin","password":"AdminPassw0rd!"}`))
	loginResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResult, login)
	require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
	var loginBody struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&loginBody))

	create := httptest.NewRequest(http.MethodPost, "/api/v1/departments", strings.NewReader(`{"name":"Legal","nomenclatureIds":[]}`))
	create.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	createResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(createResult, create)
	require.Equal(t, http.StatusCreated, createResult.Code, createResult.Body.String())
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.NewDecoder(createResult.Body).Decode(&created))
	departmentID := uuid.MustParse(created.ID)

	update := httptest.NewRequest(http.MethodPatch, "/api/v1/departments/"+created.ID, strings.NewReader(`{"name":"Compliance","nomenclatureIds":[]}`))
	update.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	updateResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(updateResult, update)
	require.Equal(t, http.StatusOK, updateResult.Code, updateResult.Body.String())
	var name string
	require.NoError(t, db.QueryRow(`SELECT name FROM departments WHERE id=$1`, departmentID).Scan(&name))
	require.Equal(t, "Compliance", name)

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/departments/"+created.ID, nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	deleteResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(deleteResult, deleteRequest)
	require.Equal(t, http.StatusNoContent, deleteResult.Code, deleteResult.Body.String())
	var departmentsCount, effects int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM departments WHERE id=$1`, departmentID).Scan(&departmentsCount))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit).Scan(&effects))
	require.Zero(t, departmentsCount)
	require.Equal(t, 3, effects)
}
