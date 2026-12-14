package server

import (
	"encoding/json"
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
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestUserAPIPersistsChangeOutboxAndSessionRevocationIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	users := repository.NewUserRepository(db)
	users.SetOutbox(repository.NewOutboxRepository(db))
	sessions := repository.NewServerSessionRepository(db)
	hash, err := security.HashPassword("AdminPassw0rd!")
	require.NoError(t, err)
	adminID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required) VALUES ($1, 'api-admin', $2, 'API', 'Admin', TRUE, TRUE, FALSE)`, adminID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, $2, TRUE)`, adminID, models.SystemPermissionAdmin)
	require.NoError(t, err)

	api := &managementAPI{
		cfg:       &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}},
		authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: sessions,
		audit: repository.NewAdminAuditLogRepository(db), userCommands: users,
	}
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"api-admin","password":"AdminPassw0rd!"}`))
	loginResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResult, login)
	require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
	var loginBody struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&loginBody))

	createBody := `{"birthDate":"2000-02-29","login":"api-target","lastName":"API","firstName":"Target","noPatronymic":true,"isDocumentParticipant":true}`
	create := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(createBody))
	create.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	createResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(createResult, create)
	require.Equal(t, http.StatusCreated, createResult.Code, createResult.Body.String())
	var created struct{ ID, TemporaryPassword string }
	require.NoError(t, json.NewDecoder(createResult.Body).Decode(&created))
	require.NotEmpty(t, created.TemporaryPassword)
	for _, field := range []string{"passwordChangedAt", "passwordChangeRequired", "createdAt", "updatedAt"} {
		require.NotContains(t, loginResult.Body.String(), field)
		require.NotContains(t, createResult.Body.String(), field)
	}
	duplicate := httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(createBody))
	duplicate.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	duplicateResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(duplicateResult, duplicate)
	require.Equal(t, http.StatusConflict, duplicateResult.Code, duplicateResult.Body.String())
	require.Contains(t, duplicateResult.Body.String(), "пользователь с таким логином уже существует")

	list := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	list.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	listResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(listResult, list)
	require.Equal(t, http.StatusOK, listResult.Code, listResult.Body.String())
	require.Contains(t, listResult.Body.String(), created.ID)
	require.Contains(t, listResult.Body.String(), `"birthDate":"2000-02-29"`)
	for _, field := range []string{"passwordChangedAt", "passwordChangeRequired", "createdAt", "updatedAt"} {
		require.NotContains(t, listResult.Body.String(), field)
	}
	targetID := uuid.MustParse(created.ID)
	_, err = db.Exec(`INSERT INTO server_sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)`, targetID, []byte("target-session-hash-32-bytes-long!"), time.Now().Add(time.Hour))
	require.NoError(t, err)

	update := httptest.NewRequest(http.MethodPatch, "/api/v1/users/"+created.ID, strings.NewReader(`{"birthDate":"","login":"api-target","lastName":"API","firstName":"Target","noPatronymic":true,"isActive":false,"isDocumentParticipant":true}`))
	update.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	updateResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(updateResult, update)
	require.Equal(t, http.StatusOK, updateResult.Code, updateResult.Body.String())

	var active, cleared bool
	require.NoError(t, db.QueryRow(`SELECT is_active,birth_date IS NULL FROM users WHERE id=$1`, targetID).Scan(&active, &cleared))
	require.True(t, cleared)
	require.False(t, active)

	inactiveLogin := httptest.NewRecorder()
	api.Handler().ServeHTTP(inactiveLogin, authIntegrationLoginRequest(t, "api-target", created.TemporaryPassword))
	require.Equal(t, http.StatusForbidden, inactiveLogin.Code, inactiveLogin.Body.String())
	require.Contains(t, inactiveLogin.Body.String(), `"code":"user_inactive"`)
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(api.Handler(), loginBody.AccessToken))

	var revokedSessions, pendingEffects int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM server_sessions WHERE user_id=$1 AND revoked_at IS NOT NULL`, targetID).Scan(&revokedSessions))
	require.Equal(t, 1, revokedSessions)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit).Scan(&pendingEffects))
	require.Equal(t, 2, pendingEffects)
	for _, effect := range []struct {
		action, key, details string
	}{
		{"USER_CREATE", "user:%:create", "Создан пользователь «API Target» (api-target)"},
		{"USER_UPDATE", "user:" + created.ID + ":update:%", "Обновлен пользователь «API Target»"},
	} {
		var count int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox
			WHERE payload->>'Action'=$1 AND deduplication_key LIKE $2 AND payload->>'Details'=$3 AND payload->>'UserID'=$4`,
			effect.action, effect.key, effect.details, adminID.String()).Scan(&count))
		require.Equal(t, 1, count)
	}

}

func TestUserPasswordResetPersistsAtomicallyIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	const oldPassword = "OldPassword1!"
	hash, err := security.HashPassword(oldPassword)
	require.NoError(t, err)
	admin, target := uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,is_active,password_change_required)
		VALUES ($1,'reset-admin',$3,'Reset','Admin',TRUE,TRUE,FALSE), ($2,'reset-target',$3,'Reset','Target',TRUE,TRUE,FALSE)`, admin, target, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES ($1,'admin')`, admin)
	require.NoError(t, err)
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	handler := api.Handler()
	adminToken := openAuthIntegrationSession(t, handler, "reset-admin", oldPassword)
	first := openAuthIntegrationSession(t, handler, "reset-target", oldPassword)
	second := openAuthIntegrationSession(t, handler, "reset-target", oldPassword)
	reset := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+target.String()+"/reset-password", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}

	// Force the audit INSERT to fail after the password and session writes.
	_, err = db.Exec(`ALTER TABLE event_outbox ADD CONSTRAINT integration_reject_password_reset_audit
		CHECK (payload->>'Action' <> 'USER_PASSWORD_RESET') NOT VALID`)
	require.NoError(t, err)
	failed := reset()
	require.Equal(t, http.StatusInternalServerError, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), "temporaryPassword")
	var storedHash string
	var requiresChange bool
	require.NoError(t, db.QueryRow(`SELECT password_hash, password_change_required FROM users WHERE id=$1`, target).Scan(&storedHash, &requiresChange))
	require.Equal(t, hash, storedHash)
	require.False(t, requiresChange)
	for _, token := range []string{first, second} {
		require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, token))
	}
	_, err = db.Exec(`ALTER TABLE event_outbox DROP CONSTRAINT integration_reject_password_reset_audit`)
	require.NoError(t, err)

	success := reset()
	require.Equal(t, http.StatusOK, success.Code, success.Body.String())
	var result resetPasswordResponse
	require.NoError(t, json.NewDecoder(success.Body).Decode(&result))
	require.NotEmpty(t, result.TemporaryPassword)
	for _, token := range []string{first, second} {
		require.Equal(t, http.StatusUnauthorized, authIntegrationSessionStatus(handler, token))
	}
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, adminToken))
	for _, tc := range []struct {
		password, code string
		status         int
	}{
		{oldPassword, "invalid_credentials", http.StatusUnauthorized},
		{result.TemporaryPassword, "password_change_required", http.StatusForbidden},
	} {
		login := httptest.NewRecorder()
		handler.ServeHTTP(login, authIntegrationLoginRequest(t, "reset-target", tc.password))
		require.Equal(t, tc.status, login.Code, login.Body.String())
		require.Contains(t, login.Body.String(), tc.code)
		require.NotContains(t, login.Body.String(), "accessToken")
	}
	var auditPayload string
	require.NoError(t, db.QueryRow(`SELECT payload::text FROM event_outbox WHERE deduplication_key LIKE $1`, "user:"+target.String()+":password-reset:%").Scan(&auditPayload))
	require.NotContains(t, auditPayload, result.TemporaryPassword)
}
