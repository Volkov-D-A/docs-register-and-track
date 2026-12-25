package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/outbox"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func openAuthIntegrationSession(t *testing.T, handler http.Handler, login, password string) string {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, authIntegrationLoginRequest(t, login, password))
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var session loginResponse
	require.NoError(t, json.NewDecoder(res.Body).Decode(&session))
	require.NotEmpty(t, session.AccessToken)
	return session.AccessToken
}

func authIntegrationLoginRequest(t *testing.T, login, password string) *http.Request {
	t.Helper()
	body, err := json.Marshal(loginRequest{Login: login, Password: password})
	require.NoError(t, err)
	return httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
}

func authIntegrationSessionStatus(handler http.Handler, token string) int {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res.Code
}

func TestServerAuthSessionLifecycleIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	passwordHash, err := security.HashPassword("Passw0rd!")
	require.NoError(t, err)
	userID := uuid.New()
	_, err = db.Exec(`
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'session-integration', $2, 'Session', 'Integration', TRUE, TRUE, FALSE)
	`, userID, passwordHash)
	require.NoError(t, err)

	cfg := validConfig()
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: cfg})
	handler := api.Handler()
	token := openAuthIntegrationSession(t, handler, "session-integration", "Passw0rd!")
	otherToken := openAuthIntegrationSession(t, handler, "session-integration", "Passw0rd!")
	require.NotEqual(t, token, otherToken)

	var activeSessions int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM server_sessions WHERE user_id = $1 AND revoked_at IS NULL`, userID).Scan(&activeSessions))
	require.Equal(t, 2, activeSessions)

	sessions := repository.NewServerSessionRepository(db)
	tokenHash := sha256.Sum256([]byte(token))
	now := time.Now().UTC()
	active, err := sessions.GetActiveByTokenHash(tokenHash[:], now)
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, userID, active.UserID)
	var expiresAt, lastSeenAt time.Time
	require.NoError(t, db.QueryRow(`SELECT expires_at, last_seen_at FROM server_sessions WHERE token_hash=$1`, tokenHash[:]).Scan(&expiresAt, &lastSeenAt))
	assert.WithinDuration(t, now, lastSeenAt, time.Microsecond)
	expired, err := sessions.GetActiveByTokenHash(tokenHash[:], expiresAt)
	require.NoError(t, err)
	assert.Nil(t, expired, "session is invalid at its expiration boundary")
	missing, err := sessions.GetActiveByTokenHash([]byte("unknown-token"), now)
	require.NoError(t, err)
	assert.Nil(t, missing)

	logout := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logout.Header.Set("Authorization", "Bearer "+token)
	logoutResult := httptest.NewRecorder()
	handler.ServeHTTP(logoutResult, logout)
	require.Equal(t, http.StatusNoContent, logoutResult.Code)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM server_sessions WHERE user_id = $1 AND revoked_at IS NULL`, userID).Scan(&activeSessions))
	require.Equal(t, 1, activeSessions)
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, otherToken))
	require.Equal(t, http.StatusUnauthorized, authIntegrationSessionStatus(handler, token))
	revoked, err := sessions.GetActiveByTokenHash(tokenHash[:], time.Now().UTC())
	require.NoError(t, err)
	assert.Nil(t, revoked)
}

func TestServerPasswordChangeRevokesAllSessionsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	passwordHash, err := security.HashPassword("Passw0rd!")
	require.NoError(t, err)
	userID, otherID := uuid.New(), uuid.New()
	_, err = db.Exec(`
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'password-change-integration', $3, 'Password', 'Change Integration', TRUE, TRUE, FALSE),
		       ($2, 'password-change-control', $3, 'Control', 'Account', TRUE, TRUE, FALSE)
	`, userID, otherID, passwordHash)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id, permission) VALUES ($1, 'admin')`, otherID)
	require.NoError(t, err)

	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	handler := api.Handler()
	token := openAuthIntegrationSession(t, handler, "password-change-integration", "Passw0rd!")
	secondToken := openAuthIntegrationSession(t, handler, "password-change-integration", "Passw0rd!")
	controlToken := openAuthIntegrationSession(t, handler, "password-change-control", "Passw0rd!")
	require.NotEqual(t, token, secondToken)

	change := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewBufferString(`{"oldPassword":"Passw0rd!","newPassword":"NewPassw0rd!"}`))
	change.Header.Set("Authorization", "Bearer "+token)
	changeResult := httptest.NewRecorder()
	handler.ServeHTTP(changeResult, change)
	require.Equal(t, http.StatusNoContent, changeResult.Code, changeResult.Body.String())

	var activeSessions int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM server_sessions WHERE user_id = $1 AND revoked_at IS NULL`, userID).Scan(&activeSessions))
	assert.Zero(t, activeSessions)
	require.Equal(t, http.StatusUnauthorized, authIntegrationSessionStatus(handler, token))
	require.Equal(t, http.StatusUnauthorized, authIntegrationSessionStatus(handler, secondToken))
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, controlToken))

	oldLogin := httptest.NewRecorder()
	handler.ServeHTTP(oldLogin, authIntegrationLoginRequest(t, "password-change-integration", "Passw0rd!"))
	require.Equal(t, http.StatusUnauthorized, oldLogin.Code, oldLogin.Body.String())
	newToken := openAuthIntegrationSession(t, handler, "password-change-integration", "NewPassw0rd!")
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, newToken))
}

// Repeated locks must each produce an audit entry through the production HTTP path.
func TestServerRepeatedLockoutsAuditIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	hash, err := security.HashPassword("Passw0rd!")
	require.NoError(t, err)
	id := uuid.New()
	_, err = db.Exec(`INSERT INTO users(id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required) VALUES($1, 'lock-audit', $2, 'Lock', 'Audit', TRUE, TRUE, FALSE)`, id, hash)
	require.NoError(t, err)
	adminID := uuid.New()
	_, err = db.Exec(`INSERT INTO users(id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required) VALUES($1, 'lock-audit-admin', $2, 'Admin', 'User', TRUE, TRUE, FALSE)`, adminID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission,is_allowed) VALUES($1,'admin',TRUE)`, adminID)
	require.NoError(t, err)
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	for cycle := 0; cycle < 2; cycle++ {
		if cycle > 0 {
			// Fixture reactivation separates two independent account lock transitions.
			_, err = db.Exec(`UPDATE users SET is_active=TRUE,failed_login_attempts=0 WHERE id=$1`, id)
			require.NoError(t, err)
		}
		for attempt := 1; attempt <= 6; attempt++ {
			path, body := "/api/v1/auth/login", `{"login":"lock-audit","password":"wrong"}`
			if cycle > 0 {
				path, body = "/api/v1/auth/change-required-password", `{"login":"lock-audit","oldPassword":"wrong","newPassword":"NewPassw0rd!"}`
			}
			request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
			// Exercise the account counter independently of per-address throttling.
			request.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", cycle*6+attempt)
			response := httptest.NewRecorder()
			api.Handler().ServeHTTP(response, request)
			status := http.StatusUnauthorized
			if attempt >= 5 {
				status = http.StatusForbidden
			}
			require.Equal(t, status, response.Code, response.Body.String())
		}
		var active bool
		var attempts, count int
		require.NoError(t, db.QueryRow(`SELECT is_active,failed_login_attempts FROM users WHERE id=$1`, id).Scan(&active, &attempts))
		require.False(t, active)
		require.Equal(t, 6, attempts)
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE event_type=$1 AND payload->>'UserID'=$2 AND payload->>'Action'='USER_LOCKED'`, models.OutboxEventAudit, id.String()).Scan(&count))
		require.Equal(t, cycle+1, count, "only one event per lock, including after reactivation")
		worker := outbox.NewWorker(repository.NewOutboxRepository(db), nil, nil, repository.NewAdminAuditLogRepository(db))
		require.NoError(t, worker.ProcessOnce())
		require.NoError(t, db.QueryRow(`SELECT COUNT(DISTINCT id) FROM admin_audit_log WHERE action='USER_LOCKED' AND user_name='Lock Audit'`).Scan(&count))
		require.Equal(t, cycle+1, count)
	}
}

func TestLastActiveAdministratorProtectedDuringLockoutIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	const password = "Passw0rd!"
	hash, err := security.HashPassword(password)
	require.NoError(t, err)
	id := uuid.New()
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,password_change_required)
		VALUES($1,'last-admin',$2,'Last','Admin',true,false)`, id, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'admin')`, id)
	require.NoError(t, err)
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	for attempt := 1; attempt <= 6; attempt++ {
		request := authIntegrationLoginRequest(t, "last-admin", "wrong")
		request.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", attempt)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		if attempt < 5 {
			require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
		} else {
			require.Equal(t, http.StatusTooManyRequests, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), "authentication_rate_limited")
		}
	}
	var active bool
	var attempts, audits int
	require.NoError(t, db.QueryRow(`SELECT is_active,failed_login_attempts FROM users WHERE id=$1`, id).Scan(&active, &attempts))
	require.True(t, active)
	require.Equal(t, 5, attempts)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox WHERE payload->>'UserID'=$1 AND payload->>'Action'='USER_LOCK_PROTECTED'`, id.String()).Scan(&audits))
	require.Equal(t, 1, audits)
	openAuthIntegrationSession(t, api.Handler(), "last-admin", password)
	require.NoError(t, db.QueryRow(`SELECT failed_login_attempts FROM users WHERE id=$1`, id).Scan(&attempts))
	require.Zero(t, attempts)
}

func TestLoginRejectsPasswordChangedAfterVerificationIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	const login, oldPassword, newPassword = "concurrent-login", "Passw0rd!", "NewPassw0rd!"
	hash, err := security.HashPassword(oldPassword)
	require.NoError(t, err)
	id := uuid.New()
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,password_change_required)
		VALUES($1,$2,$3,'Concurrent','Login',true,false)`, id, login, hash)
	require.NoError(t, err)

	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	handler := api.Handler()
	token := openAuthIntegrationSession(t, handler, login, oldPassword)
	verified, resume := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	api.verifyPasswordHash = func(hash, password string) bool {
		valid := security.VerifyPassword(hash, password)
		if password == oldPassword && valid {
			close(verified)
			select {
			case <-resume:
			case <-ctx.Done():
				return false
			}
		}
		return valid
	}
	request := authIntegrationLoginRequest(t, login, oldPassword).WithContext(ctx)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		done <- response
	}()
	select {
	case <-verified:
	case <-ctx.Done():
		t.Fatal("login did not reach password verification")
	}

	change := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password",
		strings.NewReader(`{"oldPassword":"Passw0rd!","newPassword":"NewPassw0rd!"}`)).WithContext(ctx)
	change.Header.Set("Authorization", "Bearer "+token)
	changed := httptest.NewRecorder()
	handler.ServeHTTP(changed, change)
	require.Equal(t, http.StatusNoContent, changed.Code, changed.Body.String())
	close(resume)

	select {
	case response := <-done:
		require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), "invalid_credentials")
		require.NotContains(t, response.Body.String(), "accessToken")
	case <-ctx.Done():
		t.Fatal("login did not finish")
	}
	var sessions int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM server_sessions WHERE user_id=$1`, id).Scan(&sessions))
	require.Equal(t, 1, sessions, "only the session created before the password change may exist")
	require.Equal(t, http.StatusUnauthorized, authIntegrationSessionStatus(handler, token))
	newToken := openAuthIntegrationSession(t, handler, login, newPassword)
	require.Equal(t, http.StatusOK, authIntegrationSessionStatus(handler, newToken))
}
