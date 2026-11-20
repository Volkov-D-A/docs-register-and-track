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

	createBody := `{"login":"api-target","lastName":"API","firstName":"Target","noPatronymic":true,"isDocumentParticipant":true}`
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
	for _, field := range []string{"passwordChangedAt", "passwordChangeRequired", "createdAt", "updatedAt"} {
		require.NotContains(t, listResult.Body.String(), field)
	}
	targetID := uuid.MustParse(created.ID)
	err = sessions.Create(targetID, []byte("target-session-hash-32-bytes-long!"), time.Now().Add(time.Hour))
	require.NoError(t, err)

	update := httptest.NewRequest(http.MethodPatch, "/api/v1/users/"+created.ID, strings.NewReader(`{"login":"api-target","lastName":"API","firstName":"Target","noPatronymic":true,"isActive":false,"isDocumentParticipant":true}`))
	update.Header.Set("Authorization", "Bearer "+loginBody.AccessToken)
	updateResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(updateResult, update)
	require.Equal(t, http.StatusOK, updateResult.Code, updateResult.Body.String())

	var revokedSessions, pendingEffects int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM server_sessions WHERE user_id=$1 AND revoked_at IS NOT NULL`, targetID).Scan(&revokedSessions))
	require.Equal(t, 1, revokedSessions)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit).Scan(&pendingEffects))
	require.Equal(t, 2, pendingEffects)
}
