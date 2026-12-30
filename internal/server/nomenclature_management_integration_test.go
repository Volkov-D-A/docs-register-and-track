package server

import (
	"encoding/json"
	"fmt"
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
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestNomenclatureAPIPersistsCRUDWithAuditOutboxIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	outbox := repository.NewOutboxRepository(db)
	users := repository.NewUserRepository(db)
	users.SetOutbox(outbox)
	nomenclature := repository.NewNomenclatureRepository(db)
	nomenclature.SetOutbox(outbox)
	sessions := repository.NewServerSessionRepository(db)
	hash, err := security.HashPassword("NomenclaturePassw0rd!")
	require.NoError(t, err)
	userID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required)
		VALUES ($1, 'nomenclature-admin', $2, 'Nomenclature', 'Admin', TRUE, TRUE, FALSE)`, userID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id, permission, is_allowed) VALUES ($1, $2, TRUE)`, userID, models.SystemPermissionAdmin)
	require.NoError(t, err)

	api := &managementAPI{
		cfg:       &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}},
		authUsers: users, authSettings: repository.NewSettingsRepository(db), sessions: sessions,
		nomenclature: nomenclature,
	}
	login := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"nomenclature-admin","password":"NomenclaturePassw0rd!"}`))
	loginResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(loginResult, login)
	require.Equal(t, http.StatusOK, loginResult.Code, loginResult.Body.String())
	var loginBody struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.NewDecoder(loginResult.Body).Decode(&loginBody))
	token := loginBody.AccessToken
	year := time.Now().In(models.OrganizationLocation()).Year()

	createBody := fmt.Sprintf(`{"name":"Incoming","index":"01-01","year":%d,"kindCodes":["incoming_letter","outgoing_letter"],"separator":"/","numberingMode":"index_and_number","startNumber":1}`, year)
	create := httptest.NewRequest(http.MethodPost, "/api/v1/nomenclature", strings.NewReader(createBody))
	create.Header.Set("Authorization", "Bearer "+token)
	createResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(createResult, create)
	require.Equal(t, http.StatusCreated, createResult.Code, createResult.Body.String())
	var created struct {
		ID         string `json:"id"`
		NextNumber int    `json:"nextNumber"`
	}
	require.NoError(t, json.NewDecoder(createResult.Body).Decode(&created))
	require.Equal(t, 1, created.NextNumber)

	active := httptest.NewRequest(http.MethodGet, "/api/v1/nomenclature/active?kindCode=outgoing_letter", nil)
	active.Header.Set("Authorization", "Bearer "+token)
	activeResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(activeResult, active)
	require.Equal(t, http.StatusOK, activeResult.Code, activeResult.Body.String())
	require.Contains(t, activeResult.Body.String(), created.ID)

	const nextNumber = 23
	_, err = db.Exec(`UPDATE nomenclature SET next_number = $1 WHERE id = $2`, nextNumber, created.ID)
	require.NoError(t, err)

	updateBody := fmt.Sprintf(`{"name":"Incoming updated","index":"01-02","year":%d,"kindCodes":["incoming_letter"],"separator":"-","numberingMode":"number_only","isActive":false}`, year)
	update := httptest.NewRequest(http.MethodPatch, "/api/v1/nomenclature/"+created.ID, strings.NewReader(updateBody))
	update.Header.Set("Authorization", "Bearer "+token)
	updateResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(updateResult, update)
	require.Equal(t, http.StatusOK, updateResult.Code, updateResult.Body.String())

	var updated dto.Nomenclature
	require.NoError(t, json.NewDecoder(updateResult.Body).Decode(&updated))
	expected := dto.Nomenclature{ID: created.ID, Name: "Incoming updated", Index: "01-02", Year: year, KindCodes: []string{"incoming_letter"}, Separator: "", NumberingMode: "number_only", NextNumber: nextNumber}
	require.Equal(t, expected, updated)
	persisted, err := nomenclature.GetByID(uuid.MustParse(created.ID))
	require.NoError(t, err)
	require.Equal(t, &expected, dto.MapNomenclature(persisted))

	inactive := httptest.NewRequest(http.MethodGet, "/api/v1/nomenclature/active?kindCode=incoming_letter", nil)
	inactive.Header.Set("Authorization", "Bearer "+token)
	inactiveResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(inactiveResult, inactive)
	require.Equal(t, http.StatusOK, inactiveResult.Code, inactiveResult.Body.String())
	require.JSONEq(t, "[]", inactiveResult.Body.String())

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/nomenclature/"+created.ID, nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+token)
	deleteResult := httptest.NewRecorder()
	api.Handler().ServeHTTP(deleteResult, deleteRequest)
	require.Equal(t, http.StatusNoContent, deleteResult.Code, deleteResult.Body.String())

	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		request := httptest.NewRequest(method, "/api/v1/nomenclature/"+created.ID, strings.NewReader(updateBody))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	}

	var rows, effects int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM nomenclature WHERE id=$1`, uuid.MustParse(created.ID)).Scan(&rows))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL AND event_type=$1`, models.OutboxEventAudit).Scan(&effects))
	require.Zero(t, rows)
	require.Equal(t, 3, effects)
	auditRows, err := db.Query(`SELECT payload->>'Action', payload->>'UserID', payload->>'Details', deduplication_key FROM event_outbox WHERE event_type=$1`, models.OutboxEventAudit)
	require.NoError(t, err)
	defer auditRows.Close()
	var actions []string
	for auditRows.Next() {
		var action, actor, details, key string
		require.NoError(t, auditRows.Scan(&action, &actor, &details, &key))
		require.Equal(t, userID.String(), actor)
		if action == "NOMENCLATURE_CREATE" {
			require.Contains(t, details, "Incoming")
			require.Contains(t, details, "01-01")
		} else {
			require.Contains(t, key, "nomenclature:"+created.ID+":")
		}
		actions = append(actions, action)
	}
	require.NoError(t, auditRows.Err())
	require.ElementsMatch(t, []string{"NOMENCLATURE_CREATE", "NOMENCLATURE_UPDATE", "NOMENCLATURE_DELETE"}, actions)

	used, err := nomenclature.CreateWithOutbox("Used case", "04-01", year, []string{"incoming_letter"}, "/", "index_and_number", 2, nil)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents (kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by)
		VALUES ('incoming_letter', $1, '04-01/1', $2, 'Письмо', 'Registered document', $3)`, used.ID, time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), userID)
	require.NoError(t, err)
	for _, change := range []struct {
		year int
		kind string
	}{{year + 1, "incoming_letter"}, {year, "outgoing_letter"}} {
		body := fmt.Sprintf(`{"name":"Used case","index":"04-01","year":%d,"kindCodes":[%q],"separator":"/","numberingMode":"index_and_number","isActive":true}`, change.year, change.kind)
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/nomenclature/"+used.ID.String(), strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
	}
	stillUsed, err := nomenclature.GetByID(used.ID)
	require.NoError(t, err)
	require.Equal(t, used, stillUsed)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox WHERE deduplication_key LIKE $1`, "nomenclature:"+used.ID.String()+":update:%").Scan(&effects))
	require.Zero(t, effects)

	shared := []string{"incoming_letter", "outgoing_letter"}
	_, err = nomenclature.UpdateWithOutbox(used.ID, used.Name, used.Index, year, shared, "/", "index_and_number", true, nil)
	require.NoError(t, err)
	items, err := nomenclature.GetAll(year, "outgoing_letter")
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, used.ID, items[0].ID)
	require.Equal(t, shared, items[0].KindCodes)
	require.Equal(t, 2, items[0].NextNumber)

	var conflict *models.AppError
	_, err = nomenclature.UpdateWithOutbox(used.ID, used.Name, used.Index, year, []string{"outgoing_letter"}, "/", "index_and_number", true, nil)
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, http.StatusConflict, conflict.Code)
	_, err = nomenclature.CreateWithOutbox(used.Name, "02", year, []string{"citizen_appeal", "outgoing_letter"}, "/", "index_and_number", 1, nil)
	require.ErrorAs(t, err, &conflict)
	require.Equal(t, http.StatusConflict, conflict.Code)
	_, err = nomenclature.CreateWithOutbox(used.Name, used.Index, year, []string{"citizen_appeal", "administrative_order"}, "/", "index_and_number", 1, nil)
	require.NoError(t, err)

	restored, err := nomenclature.UpdateWithOutbox(used.ID, used.Name, used.Index, year, used.KindCodes, "/", "index_and_number", true, nil)
	require.NoError(t, err)
	require.Equal(t, used, restored)
	items, err = nomenclature.GetAll(year, "outgoing_letter")
	require.NoError(t, err)
	require.Empty(t, items)
}
