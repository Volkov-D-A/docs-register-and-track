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
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/observability"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestLinkAndJournalAPIUseServerPrincipalIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	password := "LinksPassw0rd!"
	hash, err := security.HashPassword(password)
	require.NoError(t, err)
	managerID, outsiderID := uuid.New(), uuid.New()
	for _, user := range []struct {
		id    uuid.UUID
		login string
		name  string
	}{{managerID, "links-manager", "Links Manager"}, {outsiderID, "links-outsider", "Links Outsider"}} {
		_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, is_document_participant, password_change_required)
			VALUES ($1, $2, $3, $4, 'User', TRUE, TRUE, TRUE, FALSE)`, user.id, user.login, hash, user.name)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO document_permissions (kind_code, subject_type, subject_key, action, is_allowed)
		VALUES ('outgoing_letter', 'user', $1, 'register', TRUE)`, managerID.String())
	require.NoError(t, err)
	nomenclatureID, sourceOrgID, targetOrgID := uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO nomenclature (id, name, index, year, kind_code, separator, numbering_mode)
		VALUES ($1, 'Link integration', 'OUT-L', 2026, 'outgoing_letter', '/', 'index_and_number')`, nomenclatureID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO organizations (id, name) VALUES ($1, 'Source Organization'), ($2, 'Target Organization')`, sourceOrgID, targetOrgID)
	require.NoError(t, err)
	integrationdb.SeedLetterStaff(t, db, "Signer", "Executor")
	documents := repository.NewOutgoingDocumentRepository(db)
	documents.SetOutbox(repository.NewOutboxRepository(db))
	documentDate := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	createDocument := func(content string, organizationID uuid.UUID, date time.Time) *models.OutgoingDocument {
		document, createErr := documents.CreateWithJournal(models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
			NomenclatureID: nomenclatureID, IdempotencyKey: uuid.New(), DocumentTypeID: models.DocumentTypeLetter,
			RecipientOrgID: organizationID, CreatedBy: managerID, OutgoingDate: date, Content: content,
			PagesCount: 1, SenderSignatory: "Signer", SenderExecutor: "Executor", Addressee: "Addressee",
		}, "CREATE", "Created %s")
		require.NoError(t, createErr)
		return document
	}
	source := createDocument("link source", sourceOrgID, documentDate)
	target := createDocument("link target", targetOrgID, documentDate.AddDate(0, 0, 1))

	api := newIntegrationManagementAPI(t, &App{db: db, cfg: &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}}, metrics: observability.NewRegistry(32)})
	login := func(login string) string {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"`+login+`","password":"`+password+`"}`))
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var session struct {
			AccessToken string `json:"accessToken"`
		}
		require.NoError(t, json.NewDecoder(response.Body).Decode(&session))
		return session.AccessToken
	}
	requestWithToken := func(method, path, body, token string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		return response
	}

	managerToken := login("links-manager")
	createBody := `{"sourceId":"` + source.ID.String() + `","targetId":"` + target.ID.String() + `","linkType":"related"}`
	createResponse := requestWithToken(http.MethodPost, "/api/v1/document-links", createBody, managerToken)
	require.Equal(t, http.StatusCreated, createResponse.Code, createResponse.Body.String())
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.NewDecoder(createResponse.Body).Decode(&created))
	var createdBy uuid.UUID
	require.NoError(t, db.QueryRow(`SELECT created_by FROM document_links WHERE id=$1`, created.ID).Scan(&createdBy))
	require.Equal(t, managerID, createdBy)

	duplicate := requestWithToken(http.MethodPost, "/api/v1/document-links", createBody, managerToken)
	require.Equal(t, http.StatusConflict, duplicate.Code, duplicate.Body.String())
	require.Contains(t, duplicate.Body.String(), "связь между этими документами уже существует")

	linksResponse := requestWithToken(http.MethodGet, "/api/v1/documents/"+source.ID.String()+"/links", "", managerToken)
	require.Equal(t, http.StatusOK, linksResponse.Code, linksResponse.Body.String())
	require.Contains(t, linksResponse.Body.String(), created.ID)
	var sourceLinks []struct {
		ID            string `json:"id"`
		SourceSubject string `json:"sourceSubject"`
		TargetSubject string `json:"targetSubject"`
	}
	require.NoError(t, json.Unmarshal(linksResponse.Body.Bytes(), &sourceLinks))
	require.Len(t, sourceLinks, 1)
	require.Equal(t, "link source", sourceLinks[0].SourceSubject)
	require.Equal(t, "link target", sourceLinks[0].TargetSubject)
	reverseLinks := requestWithToken(http.MethodGet, "/api/v1/documents/"+target.ID.String()+"/links", "", managerToken)
	require.Equal(t, http.StatusOK, reverseLinks.Code, reverseLinks.Body.String())
	require.JSONEq(t, linksResponse.Body.String(), reverseLinks.Body.String())
	require.NotContains(t, linksResponse.Body.String(), `"createdBy"`)
	require.NotContains(t, linksResponse.Body.String(), `"createdAt"`)
	require.NotContains(t, linksResponse.Body.String(), `"targetId"`)
	graphResponse := requestWithToken(http.MethodGet, "/api/v1/documents/"+source.ID.String()+"/link-graph", "", managerToken)
	require.Equal(t, http.StatusOK, graphResponse.Code, graphResponse.Body.String())
	var graph models.GraphData
	require.NoError(t, json.Unmarshal(graphResponse.Body.Bytes(), &graph))
	require.Equal(t, []models.GraphEdge{{
		ID: created.ID, Source: source.ID.String(), Target: target.ID.String(), Label: "related",
	}}, graph.Edges)
	require.ElementsMatch(t, []models.GraphNode{
		{ID: source.ID.String(), Label: source.OutgoingNumber, KindCode: "outgoing_letter", Subject: "link source", Date: "10.09.2026", Recipient: "Source Organization"},
		{ID: target.ID.String(), Label: target.OutgoingNumber, KindCode: "outgoing_letter", Subject: "link target", Date: "11.09.2026", Recipient: "Target Organization"},
	}, graph.Nodes)

	err = repository.NewJournalRepository(db).CreateFromOutbox(context.Background(), models.CreateJournalEntryRequest{
		DocumentID: source.ID, UserID: managerID, Action: "LINK_INTEGRATION", Details: "server-owned journal",
	}, "links:integration:journal")
	require.NoError(t, err)
	journalResponse := requestWithToken(http.MethodGet, "/api/v1/documents/"+source.ID.String()+"/journal", "", managerToken)
	require.Equal(t, http.StatusOK, journalResponse.Code, journalResponse.Body.String())
	require.Contains(t, journalResponse.Body.String(), "server-owned journal")
	require.NotContains(t, journalResponse.Body.String(), `"documentId"`)
	require.Contains(t, journalResponse.Body.String(), `"userName"`)

	outsiderToken := login("links-outsider")
	outsiderResponse := requestWithToken(http.MethodGet, "/api/v1/documents/"+source.ID.String()+"/journal", "", outsiderToken)
	require.Equal(t, http.StatusForbidden, outsiderResponse.Code, outsiderResponse.Body.String())
	outsiderGraph := requestWithToken(http.MethodGet, "/api/v1/documents/"+source.ID.String()+"/link-graph", "", outsiderToken)
	require.Equal(t, http.StatusForbidden, outsiderGraph.Code, outsiderGraph.Body.String())

	t.Run("document comments", func(t *testing.T) {
		path := "/api/v1/documents/" + source.ID.String() + "/comments"
		body := `{"text":"  Проверено  "}`
		for _, invalid := range []string{"   ", strings.Repeat("я", 4001)} {
			require.Equal(t, http.StatusBadRequest, requestWithToken(http.MethodPost, path, `{"text":"`+invalid+`"}`, managerToken).Code)
		}
		added := requestWithToken(http.MethodPost, path, body, managerToken)
		require.Equal(t, http.StatusCreated, added.Code, added.Body.String())
		var comment dto.DocumentComment
		require.NoError(t, json.Unmarshal(added.Body.Bytes(), &comment))
		require.Equal(t, "Проверено", comment.Text)
		require.Contains(t, comment.Author, "Links Manager")
		require.NotEmpty(t, comment.CreatedAt)
		require.Equal(t, http.StatusForbidden, requestWithToken(http.MethodGet, path, "", outsiderToken).Code)
		require.Equal(t, http.StatusForbidden, requestWithToken(http.MethodPost, path, body, outsiderToken).Code)
		_, err := db.Exec(`INSERT INTO document_permissions (kind_code, subject_type, subject_key, action, is_allowed)
			VALUES ('outgoing_letter', 'user', $1, 'control_deadlines', TRUE)`, outsiderID.String())
		require.NoError(t, err)
		require.Equal(t, http.StatusForbidden, requestWithToken(http.MethodPost, path, body, outsiderToken).Code)
		list := requestWithToken(http.MethodGet, path, "", outsiderToken)
		require.Equal(t, http.StatusOK, list.Code, list.Body.String())
		require.JSONEq(t, "["+added.Body.String()+"]", list.Body.String())
		require.JSONEq(t, "[]", requestWithToken(http.MethodGet, "/api/v1/documents/"+target.ID.String()+"/comments", "", outsiderToken).Body.String())
	})

	deletePath := "/api/v1/document-links/" + created.ID
	for range 2 {
		response := requestWithToken(http.MethodDelete, deletePath, "", managerToken)
		require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	}
	var remaining int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM document_links WHERE id = $1`, created.ID).Scan(&remaining))
	require.Zero(t, remaining)
	for _, id := range []uuid.UUID{source.ID, target.ID} {
		var count int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox WHERE deduplication_key = $1 AND payload->>'Action' = 'LINK_DELETE' AND payload->>'DocumentID' = $2`,
			"link:"+created.ID+":LINK_DELETE:"+id.String(), id.String()).Scan(&count))
		require.Equal(t, 1, count)
	}
}
