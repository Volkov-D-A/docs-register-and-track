package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/observability"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestAdminOperationsAPIPersistsRequeueIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	password := "AdminOperationsPassw0rd!"
	hash, err := security.HashPassword(password)
	require.NoError(t, err)
	adminID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'operations-admin', $2, 'Operations', 'Admin', TRUE, TRUE, FALSE)`, adminID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, 'admin', TRUE)`, adminID)
	require.NoError(t, err)
	auditRepo := repository.NewAdminAuditLogRepository(db)
	auditItems := []dto.AdminAuditLog{
		{UserName: "Operations Admin", Action: "AUDIT_NEW", Details: "new entry", CreatedAt: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)},
		{UserName: "Operations Admin", Action: "AUDIT_OLD", Details: "old entry", CreatedAt: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)},
	}
	for i, item := range auditItems {
		id, err := auditRepo.Create(models.CreateAdminAuditLogRequest{UserID: adminID, UserName: item.UserName, Action: item.Action, Details: item.Details})
		require.NoError(t, err)
		auditItems[i].ID = id.String()
		_, err = db.Exec(`UPDATE admin_audit_log SET created_at=$1 WHERE id=$2`, item.CreatedAt, id)
		require.NoError(t, err)
	}
	outbox := repository.NewOutboxRepository(db)
	event := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "admin-operations:" + uuid.NewString(), Payload: `{"test":true}`}
	require.NoError(t, outbox.Enqueue(event))
	claimed, err := outbox.ClaimPending(t.Context(), 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, event.DeduplicationKey, claimed[0].DeduplicationKey)
	eventID := claimed[0].ID
	updated, err := outbox.MarkFailed(t.Context(), claimed[0], time.Second, 1, "terminal integration failure")
	require.NoError(t, err)
	require.True(t, updated)

	api := newIntegrationManagementAPI(t, &App{db: db, cfg: &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}}, metrics: observability.NewRegistry(32)})
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"operations-admin","password":"`+password+`"}`))
	loginResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResponse, login)
	require.Equal(t, http.StatusOK, loginResponse.Code, loginResponse.Body.String())
	var session struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResponse.Body).Decode(&session))
	loginAudit := dto.AdminAuditLog{
		UserName: "Operations Admin", Action: "LOGIN", Details: "Вход через docflow-server",
		CreatedAt: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC),
	}
	require.NoError(t, db.QueryRow(`UPDATE admin_audit_log SET created_at=$1 WHERE user_name=$2 AND action='LOGIN' RETURNING id::text`,
		loginAudit.CreatedAt, loginAudit.UserName).Scan(&loginAudit.ID))
	auditItems = append(auditItems, loginAudit)

	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+session.AccessToken)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, req)
		return response
	}

	for i, expected := range [][]dto.AdminAuditLog{auditItems[:2], auditItems[2:]} {
		audit := request(http.MethodGet, "/api/v1/admin/audit?page="+strconv.Itoa(i+1)+"&pageSize=2")
		require.Equal(t, http.StatusOK, audit.Code, audit.Body.String())
		var page dto.AdminAuditLogPage
		require.NoError(t, json.NewDecoder(audit.Body).Decode(&page))
		for j := range page.Items {
			page.Items[j].CreatedAt = page.Items[j].CreatedAt.UTC()
		}
		require.Equal(t, dto.AdminAuditLogPage{Page: i + 1, Total: len(auditItems), Items: expected}, page)
	}
	failed := request(http.MethodGet, "/api/v1/admin/outbox/failed?limit=100")
	require.Equal(t, http.StatusOK, failed.Code, failed.Body.String())
	require.Contains(t, failed.Body.String(), eventID.String())
	var failedEvents []map[string]any
	require.NoError(t, json.Unmarshal(failed.Body.Bytes(), &failedEvents))
	require.Len(t, failedEvents, 1)
	require.Len(t, failedEvents[0], 5)
	for _, key := range []string{"attempts", "eventType", "failedAt", "id", "lastError"} {
		require.Contains(t, failedEvents[0], key)
	}
	require.Equal(t, "terminal integration failure", failedEvents[0]["lastError"])
	requeue := request(http.MethodPost, "/api/v1/admin/outbox/"+eventID.String()+"/requeue")
	require.Equal(t, http.StatusNoContent, requeue.Code, requeue.Body.String())
	var failedAt *time.Time
	require.NoError(t, db.QueryRow(`SELECT failed_at FROM event_outbox WHERE id=$1`, eventID).Scan(&failedAt))
	require.Nil(t, failedAt)
	path := "/api/v1/admin/outbox/" + eventID.String() + "/requeue"
	require.Equal(t, http.StatusConflict, request(http.MethodPost, path).Code)
	_, err = db.Exec(`UPDATE event_outbox SET processed_at=now() WHERE id=$1`, eventID)
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, request(http.MethodPost, path).Code)
	require.Equal(t, http.StatusNotFound, request(http.MethodPost, "/api/v1/admin/outbox/"+uuid.NewString()+"/requeue").Code)
}
