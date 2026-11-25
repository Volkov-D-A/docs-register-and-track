package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUserNameSetupAndProfileIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	users := repository.NewUserRepository(db)
	users.SetOutbox(repository.NewOutboxRepository(db))
	api := &managementAPI{cfg: &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}}, initialSetup: users, authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: repository.NewServerSessionRepository(db), audit: repository.NewAdminAuditLogRepository(db), userCommands: users}
	request := func(method, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		result := httptest.NewRecorder()
		api.Handler().ServeHTTP(result, req)
		return result
	}
	setup := request(http.MethodPost, "/api/v1/auth/setup", `{"password":"AdminPassw0rd!","lastName":" Иванов ","firstName":" Иван ","patronymic":" Иванович "}`, "")
	require.Equal(t, http.StatusNoContent, setup.Code, setup.Body.String())
	admin, err := users.GetByLogin("admin")
	require.NoError(t, err)
	require.NotNil(t, admin)
	require.Equal(t, "Иванов Иван Иванович", admin.FullName())
	require.Contains(t, admin.SystemPermissions, models.SystemPermissionAdmin)
	require.False(t, admin.NoPatronymic)
	login := request(http.MethodPost, "/api/v1/auth/login", `{"login":"admin","password":"AdminPassw0rd!"}`, "")
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())
	var session struct {
		AccessToken string   `json:"accessToken"`
		User        dto.User `json:"user"`
	}
	require.NoError(t, json.Unmarshal(login.Body.Bytes(), &session))
	require.Equal(t, "Иванович", session.User.Patronymic)
	longPart := strings.Repeat("Я", 100)
	longName := longPart + " " + longPart + " " + longPart
	for _, tc := range []struct {
		body, want string
		none       bool
	}{
		{`{"login":"admin","lastName":" де ла Крус ","firstName":" Анна-Мария ","patronymic":"must clear","noPatronymic":true}`, "де ла Крус Анна-Мария", true},
		{`{"login":"admin","lastName":"Иванов","firstName":"Иван","patronymic":" Иванович ","noPatronymic":false}`, "Иванов Иван Иванович", false},
		{`{"login":"admin","lastName":"` + longPart + `","firstName":"` + longPart + `","patronymic":"` + longPart + `"}`, longName, false},
	} {
		result := request(http.MethodPatch, "/api/v1/profile", tc.body, session.AccessToken)
		require.Equal(t, http.StatusOK, result.Code, result.Body.String())
		var updated dto.User
		require.NoError(t, json.Unmarshal(result.Body.Bytes(), &updated))
		require.Equal(t, tc.want, updated.FullName)
		require.Equal(t, tc.none, updated.NoPatronymic)
		stored, err := users.GetByID(admin.ID)
		require.NoError(t, err)
		require.Equal(t, tc.want, stored.FullName())
		require.Equal(t, updated.Patronymic, stored.Patronymic)
		var sqlName string
		require.NoError(t, db.QueryRow(`SELECT full_name FROM users WHERE id=$1`, admin.ID).Scan(&sqlName))
		require.Equal(t, stored.FullName(), sqlName)
		me := request(http.MethodGet, "/api/v1/auth/me", "", session.AccessToken)
		require.Equal(t, http.StatusOK, me.Code)
		var current dto.User
		require.NoError(t, json.Unmarshal(me.Body.Bytes(), &current))
		require.Equal(t, updated, current)
	}
	var audits int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE event_type=$1`, models.OutboxEventAudit).Scan(&audits))
	require.Equal(t, 3, audits)
	login = request(http.MethodPost, "/api/v1/auth/login", `{"login":"admin","password":"AdminPassw0rd!"}`, "")
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())
	var auditedName string
	require.NoError(t, db.QueryRow(`SELECT user_name FROM admin_audit_log WHERE action='LOGIN' ORDER BY created_at DESC LIMIT 1`).Scan(&auditedName))
	require.Equal(t, longName, auditedName)
	_, err = db.Exec(`UPDATE users SET full_name='independent copy' WHERE id=$1`, admin.ID)
	require.Error(t, err)
	_, err = db.Exec(`UPDATE users SET no_patronymic=true WHERE id=$1`, admin.ID)
	require.Error(t, err)
	_, err = db.Exec(`UPDATE users SET patronymic='' WHERE id=$1`, admin.ID)
	require.Error(t, err)
	_, err = db.Exec(`UPDATE users SET first_name='' WHERE id=$1`, admin.ID)
	require.Error(t, err)
	_, err = db.Exec(`UPDATE users SET last_name=$1 WHERE id=$2`, strings.Repeat("Я", 101), admin.ID)
	require.Error(t, err)
	otherID := uuid.New()
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic)
		VALUES ($1,'taken-login',$2,'Другой','Пользователь',TRUE)`, otherID, admin.PasswordHash)
	require.NoError(t, err)
	renamed := request(http.MethodPatch, "/api/v1/profile", `{"login":"renamed-admin","lastName":"Иванов","firstName":"Иван","noPatronymic":true}`, session.AccessToken)
	require.Equal(t, http.StatusOK, renamed.Code, renamed.Body.String())
	var renamedUser dto.User
	require.NoError(t, json.NewDecoder(renamed.Body).Decode(&renamedUser))
	require.Equal(t, "renamed-admin", renamedUser.Login)

	conflict := request(http.MethodPatch, "/api/v1/profile", `{"login":"taken-login","lastName":"Новое","firstName":"Имя","noPatronymic":true}`, session.AccessToken)
	require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
	stored, err := users.GetByID(admin.ID)
	require.NoError(t, err)
	require.Equal(t, &renamedUser, dto.MapUser(stored))
	me := request(http.MethodGet, "/api/v1/auth/me", "", session.AccessToken)
	require.Equal(t, http.StatusOK, me.Code, me.Body.String())
	var current dto.User
	require.NoError(t, json.NewDecoder(me.Body).Decode(&current))
	require.Equal(t, renamedUser, current)
	oldLogin := request(http.MethodPost, "/api/v1/auth/login", `{"login":"admin","password":"AdminPassw0rd!"}`, "")
	require.Equal(t, http.StatusUnauthorized, oldLogin.Code, oldLogin.Body.String())
	newLogin := request(http.MethodPost, "/api/v1/auth/login", `{"login":"renamed-admin","password":"AdminPassw0rd!"}`, "")
	require.Equal(t, http.StatusOK, newLogin.Code, newLogin.Body.String())

}

type concurrentSetupStore struct {
	*repository.UserRepository
	ready   chan<- struct{}
	release <-chan struct{}
}

func (s concurrentSetupStore) CreateInitialAdmin(hash string, request models.InitialSetupRequest) error {
	s.ready <- struct{}{}
	<-s.release
	return s.UserRepository.CreateInitialAdmin(hash, request)
}

func TestConcurrentInitialSetupIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	users := repository.NewUserRepository(db)
	ready, release := make(chan struct{}, 2), make(chan struct{})
	api := &managementAPI{initialSetup: concurrentSetupStore{UserRepository: users, ready: ready, release: release}}
	handler := api.Handler()
	requests := []struct{ body, name, password string }{
		{`{"password":"FirstAdmin1!","lastName":"Иванов","firstName":"Иван","noPatronymic":true}`, "Иванов Иван", "FirstAdmin1!"},
		{`{"password":"SecondAdmin2!","lastName":"Петрова","firstName":"Анна","patronymic":"Петровна"}`, "Петрова Анна Петровна", "SecondAdmin2!"},
	}
	type result struct {
		index int
		code  int
		body  string
	}
	results := make(chan result, len(requests))
	func() {
		defer close(release)
		for i, input := range requests {
			go func() {
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(input.body)))
				results <- result{i, response.Code, response.Body.String()}
			}()
		}
		// Both requests must pass the HTTP precheck before either writes to PostgreSQL.
		timeout := time.NewTimer(5 * time.Second)
		defer timeout.Stop()
		for range requests {
			select {
			case <-ready:
			case <-timeout.C:
				t.Fatal("both requests did not reach the setup transaction")
			}
		}
	}()

	var codes []int
	winner := -1
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	for range requests {
		select {
		case response := <-results:
			require.Contains(t, []int{http.StatusNoContent, http.StatusConflict}, response.code, response.body)
			codes = append(codes, response.code)
			if response.code == http.StatusNoContent {
				winner = response.index
			}
		case <-timeout.C:
			t.Fatal("setup requests did not finish")
		}
	}
	require.ElementsMatch(t, []int{http.StatusNoContent, http.StatusConflict}, codes)
	count, err := users.CountUsers()
	require.NoError(t, err)
	require.Equal(t, 1, count)
	admin, err := users.GetByLogin("admin")
	require.NoError(t, err)
	require.NotNil(t, admin)
	require.True(t, admin.IsActive)
	require.Contains(t, admin.SystemPermissions, models.SystemPermissionAdmin)
	require.Equal(t, requests[winner].name, admin.FullName())
	require.True(t, security.VerifyPassword(admin.PasswordHash, requests[winner].password))

	status := httptest.NewRecorder()
	handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/v1/auth/setup-required", nil))
	require.Equal(t, http.StatusOK, status.Code)
	require.JSONEq(t, `{"required":false}`, status.Body.String())
}
