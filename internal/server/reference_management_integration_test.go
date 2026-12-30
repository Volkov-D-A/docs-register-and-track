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

func TestReferenceAPIPersistsMutationsWithAuditOutboxIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	outbox := repository.NewOutboxRepository(db)
	users := repository.NewUserRepository(db)
	users.SetOutbox(outbox)
	references := repository.NewReferenceRepository(db)
	references.SetOutbox(outbox)
	sessions := repository.NewServerSessionRepository(db)
	hash, err := security.HashPassword("ReferencePassw0rd!")
	require.NoError(t, err)
	userID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'reference-manager', $2, 'Reference', 'Manager', TRUE, TRUE, FALSE)`, userID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES
		($1, $2, TRUE), ($1, $3, TRUE)`, userID, models.SystemPermissionAdmin, models.SystemPermissionReferences)
	require.NoError(t, err)

	api := &managementAPI{
		cfg:       &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}},
		authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: sessions,
		references: references,
	}
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"reference-manager","password":"ReferencePassw0rd!"}`))
	loginResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResult, login)
	require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
	var loginBody struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&loginBody))
	token := loginBody.AccessToken

	resolve := func(path, name string) string {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"name":"`+name+`"}`))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var item struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.NewDecoder(response.Body).Decode(&item))
		return item.ID
	}
	type referenceItem struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	assertReferenceList := func(path string, want ...referenceItem) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		require.NotContains(t, response.Body.String(), "createdAt")
		var items []referenceItem
		require.NoError(t, json.NewDecoder(response.Body).Decode(&items))
		require.ElementsMatch(t, want, items)
	}
	requestNoContent := func(method, path, body string) {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	}

	organizationID := resolve("/api/v1/references/organizations/resolve", "Source Organization")
	require.Equal(t, organizationID, resolve("/api/v1/references/organizations/resolve", "Source Organization"))
	targetID := resolve("/api/v1/references/organizations/resolve", "Target Organization")
	source := referenceItem{organizationID, "Source Organization"}
	target := referenceItem{targetID, "Target Organization"}
	assertReferenceList("/api/v1/references/organizations", source, target)
	assertReferenceList("/api/v1/references/organizations?query=Source", source)
	requestNoContent(http.MethodPatch, "/api/v1/references/organizations/"+organizationID, `{"name":"Updated Organization"}`)
	assertReferenceList("/api/v1/references/organizations", referenceItem{organizationID, "Updated Organization"}, target)
	requestNoContent(http.MethodPost, "/api/v1/references/organizations/"+organizationID+"/merge", `{"targetId":"`+targetID+`"}`)
	requestNoContent(http.MethodDelete, "/api/v1/references/organizations/"+targetID, "")

	executor, err := references.FindOrCreateResolutionExecutor("Executor")
	require.NoError(t, err)
	existingExecutor, err := references.FindOrCreateResolutionExecutor("Executor")
	require.NoError(t, err)
	require.Equal(t, executor.ID, existingExecutor.ID)
	executorID := executor.ID.String()
	assertReferenceList("/api/v1/references/resolution-executors", referenceItem{executorID, "Executor"})
	assertReferenceList("/api/v1/references/resolution-executors?query=Exec", referenceItem{executorID, "Executor"})
	requestNoContent(http.MethodPatch, "/api/v1/references/resolution-executors/"+executorID, `{"name":"Chief Executor"}`)
	assertReferenceList("/api/v1/references/resolution-executors", referenceItem{executorID, "Chief Executor"})
	requestNoContent(http.MethodDelete, "/api/v1/references/resolution-executors/"+executorID, "")

	for _, path := range []string{
		"/api/v1/references/organizations/" + targetID,
		"/api/v1/references/resolution-executors/" + executorID,
	} {
		for _, method := range []string{http.MethodPatch, http.MethodDelete} {
			request := httptest.NewRequest(method, path, strings.NewReader(`{"name":"Missing entry"}`))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			api.Handler().ServeHTTP(response, request)
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
		}
	}

	var organizations, executors int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM organizations`).Scan(&organizations))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM resolution_executors`).Scan(&executors))
	require.Zero(t, organizations)
	require.Zero(t, executors)
	type auditEntry struct{ action, actor, kind, id, mergeTarget string }
	auditRows, err := db.Query(`SELECT payload->>'Action', payload->>'UserID',
		split_part(deduplication_key, ':', 1), split_part(deduplication_key, ':', 2),
		CASE WHEN payload->>'Action' = 'ORG_MERGE' THEN split_part(deduplication_key, ':', 4) ELSE '' END
		FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit)
	require.NoError(t, err)
	defer auditRows.Close()
	var audit []auditEntry
	for auditRows.Next() {
		var entry auditEntry
		require.NoError(t, auditRows.Scan(&entry.action, &entry.actor, &entry.kind, &entry.id, &entry.mergeTarget))
		audit = append(audit, entry)
	}
	require.NoError(t, auditRows.Err())
	actor := userID.String()
	require.ElementsMatch(t, []auditEntry{
		{"ORG_UPDATE", actor, "organization", organizationID, ""},
		{"ORG_MERGE", actor, "organization", organizationID, targetID},
		{"ORG_DELETE", actor, "organization", targetID, ""},
		{"RESEXEC_UPDATE", actor, "resolution-executor", executorID, ""},
		{"RESEXEC_DELETE", actor, "resolution-executor", executorID, ""},
	}, audit)

	const authorsPath = "/api/v1/references/people/authors"
	requestNoContent(http.MethodPost, authorsPath, `{"name":"Иванов"}`)
	var authorID string
	require.NoError(t, db.QueryRow("SELECT id FROM resolution_authors WHERE name='Иванов'").Scan(&authorID))
	assertReferenceList(authorsPath, referenceItem{authorID, "Иванов"})
	requestNoContent(http.MethodPatch, authorsPath+"/"+authorID, `{"name":"Петров"}`)
	assertReferenceList(authorsPath, referenceItem{authorID, "Петров"})
	requestNoContent(http.MethodDelete, authorsPath+"/"+authorID, "")
	assertReferenceList(authorsPath)

	first := resolve("/api/v1/references/organizations/resolve", "Concurrent merge A")
	second := resolve("/api/v1/references/organizations/resolve", "Concurrent merge B")
	type mergeResult struct {
		target   string
		response *httptest.ResponseRecorder
	}
	start := make(chan struct{})
	merges := make(chan mergeResult, 2)
	for _, pair := range [][2]string{{first, second}, {second, first}} {
		go func(source, target string) {
			<-start
			request := httptest.NewRequest(http.MethodPost, "/api/v1/references/organizations/"+source+"/merge", strings.NewReader(`{"targetId":"`+target+`"}`))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			api.Handler().ServeHTTP(response, request)
			merges <- mergeResult{target, response}
		}(pair[0], pair[1])
	}
	close(start)
	var survivor string
	codes := make([]int, 0, 2)
	for range 2 {
		result := <-merges
		codes = append(codes, result.response.Code)
		if result.response.Code == http.StatusNoContent {
			survivor = result.target
		} else {
			require.Contains(t, result.response.Body.String(), "организация не найдена")
		}
	}
	require.ElementsMatch(t, []int{http.StatusNoContent, http.StatusBadRequest}, codes)
	remaining, err := references.GetAllOrganizations()
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	require.Equal(t, survivor, remaining[0].ID.String())
	var effects int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox WHERE payload->>'Action' = 'ORG_MERGE'`).Scan(&effects))
	require.Equal(t, 2, effects)

	t.Run("contact referenced only by incoming letter", func(t *testing.T) {
		nom, doc, contact := uuid.New(), uuid.New(), uuid.New()
		_, err := db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Письма','ВХ',2026,ARRAY['incoming_letter'])`, nom)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
            VALUES($1,'incoming_letter',$2,'1','2026-01-01','Письмо','Текст',$3)`, doc, nom, userID)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO organization_contacts(id,organization_id,name) VALUES($1,$2,'Подписант')`, contact, survivor)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO incoming_document_details(document_id,signatory_org_id,sender_signatory) VALUES($1,$2,'Подписант')`, doc, survivor)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/references/people/contacts/"+contact.String(), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, req)
		require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), "используется в документе")
		assertReferenceList("/api/v1/references/people/contacts", referenceItem{contact.String(), "Подписант"})
	})

}
