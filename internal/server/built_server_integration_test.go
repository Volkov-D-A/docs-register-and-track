package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Invoked by the built-server persistence and backup/restore smoke scripts.
type smokeControlState struct {
	ID, DocumentID, ExecutorID, DueDate string
	Version                             int64
}

func recordSmokeControl(control models.DocumentDeadlineControl) smokeControlState {
	return smokeControlState{control.ID, control.DocumentID, control.ExecutorID, control.DueDate, control.Version}
}

func TestBuiltServerControlsIntegration(t *testing.T) {
	base := os.Getenv("DOCFLOW_INTEGRATION_SERVER_URL")
	if base == "" {
		t.Skip("set DOCFLOW_INTEGRATION_SERVER_URL for the built-server smoke")
	}
	statePath := os.Getenv("DOCFLOW_SMOKE_CONTROL_STATE")
	require.NotEmpty(t, statePath, "set DOCFLOW_SMOKE_CONTROL_STATE to a path shared by seed and verify")
	var expected smokeControlState
	dsn := os.Getenv("DOCFLOW_INTEGRATION_DSN")
	require.NoError(t, integrationdb.ValidateDSN(dsn))
	sqlDB, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer sqlDB.Close()
	db := database.Wrap(sqlDB)
	request := func(method, path string, body io.Reader, token string) *http.Response {
		req, err := http.NewRequest(method, base+path, body)
		require.NoError(t, err)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { response.Body.Close() })
		return response
	}
	login := func() string {
		response := request(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"control-user","password":"ControlPassw0rd!"}`), "")
		require.Equal(t, http.StatusOK, response.StatusCode)
		var session struct {
			AccessToken string `json:"accessToken"`
		}
		require.NoError(t, json.NewDecoder(response.Body).Decode(&session))
		return session.AccessToken
	}
	if os.Getenv("DOCFLOW_SMOKE_VERIFY") != "1" {
		hash, err := security.HashPassword("ControlPassw0rd!")
		require.NoError(t, err)
		user, nom, org := uuid.New(), uuid.New(), uuid.New()
		_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,is_document_participant,password_change_required) VALUES($1,'control-user',$2,'Control','User',true,true,false)`, user, hash)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'admin')`, user)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('outgoing_letter','user',$1,'register'),('outgoing_letter','user',$1,'control_deadlines')`, user.String())
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Outgoing','OUT',2026,ARRAY['outgoing_letter'])`, nom)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO organizations(id,name) VALUES($1,'Control Organization')`, org)
		require.NoError(t, err)
		integrationdb.SeedLetterStaff(t, db, "Signer", "Executor")
		documents := repository.NewOutgoingDocumentRepository(db)
		documents.SetOutbox(repository.NewOutboxRepository(db))
		doc, err := documents.CreateWithJournal(models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash", NomenclatureID: nom, IdempotencyKey: uuid.New(), DocumentTypeID: models.DocumentTypeLetter, RecipientOrgID: org, CreatedBy: user, OutgoingDate: time.Now().UTC(), Content: "Control persistence", PagesCount: 1, SenderSignatory: "Signer", SenderExecutor: "Executor", Addressee: "Addressee"}, "CREATE", "Created %s")
		require.NoError(t, err)
		body, err := json.Marshal(models.DeadlineControlRequest{DocumentID: doc.ID.String(), ExecutorID: user.String(), Subject: "Проверить сохранность", DueDate: "2026-10-20"})
		require.NoError(t, err)
		response := request(http.MethodPost, "/api/v1/deadline-controls", strings.NewReader(string(body)), login())
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var created models.DocumentDeadlineControl
		require.NoError(t, json.NewDecoder(response.Body).Decode(&created))
		require.NotEmpty(t, created.ID)
		require.Equal(t, doc.ID.String(), created.DocumentID)
		require.Equal(t, user.String(), created.ExecutorID)
		require.Equal(t, "2026-10-20", created.DueDate)
		require.EqualValues(t, 1, created.Version)
		expected = recordSmokeControl(created)
		raw, err := json.Marshal(expected)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(statePath, raw, 0600))
	} else {
		raw, err := os.ReadFile(statePath)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &expected))
	}
	body, err := json.Marshal(models.DeadlineControlFilter{DocumentID: expected.DocumentID})
	require.NoError(t, err)
	response := request(http.MethodPost, "/api/v1/deadline-controls/query", bytes.NewReader(body), login())
	require.Equal(t, http.StatusOK, response.StatusCode)
	var page models.DeadlineControlPage
	require.NoError(t, json.NewDecoder(response.Body).Decode(&page))
	require.Len(t, page.Items, 1)
	control := page.Items[0]
	require.Equal(t, expected, recordSmokeControl(control))
	require.Equal(t, models.DeadlineActive, control.Status)
	require.Equal(t, "Проверить сохранность", control.Subject)
	require.True(t, control.CanManage)
}
