package server

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/observability"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/outbox"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDocumentCommandAPIAllKindsIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	hash, err := security.HashPassword("DocumentCommandPassw0rd!")
	require.NoError(t, err)
	userID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required) VALUES ($1, 'command-user', $2, 'Command', 'User', TRUE, TRUE, FALSE)`, userID, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id,permission,is_allowed) VALUES ($1,'admin',TRUE)`, userID)
	require.NoError(t, err)
	integrationdb.SeedLetterStaff(t, db, "Signer", "Executor")
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: &config.Config{Server: config.ServerConfig{SessionTTLHours: 12}}, metrics: observability.NewRegistry(32)})
	token := ""
	request := func(method, path, key string, payload any) *httptest.ResponseRecorder {
		data, err := json.Marshal(payload)
		require.NoError(t, err)
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, req)
		return response
	}
	login := request(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"login": "command-user", "password": "DocumentCommandPassw0rd!"})
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())
	var session struct {
		AccessToken string `json:"accessToken"`
	}
	require.NoError(t, json.Unmarshal(login.Body.Bytes(), &session))
	token = session.AccessToken

	acquire := func(t *testing.T, id string, payload map[string]any) {
		nonce := uuid.NewString()
		req := dto.DocumentEditRequest{Action: "acquire", IDs: []string{id}, Token: nonce}
		response := request(http.MethodPost, "/api/v1/document-edits", "", req)
		require.Equal(t, 200, response.Code, response.Body.String())
		var edit dto.DocumentEditResult
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &edit))
		payload["editToken"], payload["editVersion"] = nonce, edit.Version
		req.Action = "renew"
		require.Equal(t, 200, request(http.MethodPost, "/api/v1/document-edits", "", req).Code)
		req.Token = uuid.NewString()
		require.Equal(t, 409, request(http.MethodPost, "/api/v1/document-edits", "", req).Code)
		req.Action = "acquire"
		require.Equal(t, 409, request(http.MethodPost, "/api/v1/document-edits", "", req).Code)
		req.Action = "status"
		status := request(http.MethodPost, "/api/v1/document-edits", "", req)
		require.Contains(t, status.Body.String(), "Command User")
	}
	cases := []struct {
		kind    string
		payload map[string]any
		number  string
	}{
		{"incoming_letter", map[string]any{"incomingDate": "2026-09-09", "documentTypeId": models.DocumentTypeLetter, "content": "original", "pagesCount": 1, "correspondents": []map[string]any{{"correspondentName": "Sender", "registrationNumber": "SRC-1", "registrationDate": "2026-09-08"}}}, "incomingNumber"},
		{"outgoing_letter", map[string]any{"outgoingDate": "2026-09-09", "documentTypeId": models.DocumentTypeLetter, "content": "original", "pagesCount": 1, "recipientOrgName": "Recipient", "senderSignatory": "Signer", "senderExecutor": "Executor"}, "outgoingNumber"},
		{"citizen_appeal", map[string]any{"registrationDate": "2026-09-09", "appealDate": "2026-09-08", "content": "original", "pagesCount": 1, "applicantFullName": "Citizen", "registrationAddress": "Address", "appealType": "жалоба", "applicantCategory": "гражданин", "correspondents": []map[string]any{{"correspondentName": "Appeal sender", "registrationNumber": "APP-1", "registrationDate": "2026-09-08"}}}, "registrationNumber"},
		{"administrative_order", map[string]any{"orderDate": "2026-09-09", "title": "original", "pagesCount": 1, "executionController": "Controller", "isActive": true}, "orderNumber"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			nomID := uuid.New()
			_, err = db.Exec(`INSERT INTO nomenclature (id,name,index,year,kind_codes,separator,numbering_mode) VALUES ($1,$2::text,'CMD',2026,ARRAY[$2::text],'/','index_and_number')`, nomID, tc.kind)
			require.NoError(t, err)
			_, err = db.Exec(`INSERT INTO document_permissions (kind_code,subject_type,subject_key,action,is_allowed) SELECT $1,'user',$2,action,TRUE FROM unnest(ARRAY['register']) action`, tc.kind, userID.String())
			require.NoError(t, err)
			tc.payload["nomenclatureId"] = nomID.String()
			path := "/api/v1/documents/" + tc.kind
			if tc.kind != "administrative_order" {
				t.Run("organization rollback", func(t *testing.T) {
					rejected := maps.Clone(tc.payload)
					name := "Rolled back organization " + tc.kind
					if tc.kind == "outgoing_letter" {
						rejected["recipientOrgName"] = name
						rejected["outgoingDate"] = "invalid"
					} else {
						rejected["correspondents"] = []map[string]any{
							{"correspondentName": name, "registrationNumber": "R-1", "registrationDate": "2026-09-08"},
							{"correspondentName": name + " invalid", "registrationNumber": "R-2", "registrationDate": "invalid"},
						}
					}
					assertOrganizationCount := func(want int) {
						var count int
						require.NoError(t, db.QueryRow(`SELECT count(*) FROM organizations WHERE name = $1`, name).Scan(&count))
						require.Equal(t, want, count)
					}
					commandKey := uuid.NewString()
					invalid := request(http.MethodPost, path, commandKey, rejected)
					require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
					assertOrganizationCount(0)

					if tc.kind == "outgoing_letter" {
						rejected["outgoingDate"] = tc.payload["outgoingDate"]
					} else {
						rejected["correspondents"] = rejected["correspondents"].([]map[string]any)[:1]
					}

					// The registration journal is enqueued after saving correspondents.
					_, err := db.Exec(`ALTER TABLE event_outbox ADD CONSTRAINT integration_reject_registration_journal
						CHECK (COALESCE(payload->>'action', payload->>'Action') <> 'CREATE') NOT VALID`)
					require.NoError(t, err)
					t.Cleanup(func() {
						_, err := db.Exec(`ALTER TABLE event_outbox DROP CONSTRAINT integration_reject_registration_journal`)
						require.NoError(t, err)
					})
					failed := request(http.MethodPost, path, commandKey, rejected)
					require.Equal(t, http.StatusInternalServerError, failed.Code, failed.Body.String())
					assertOrganizationCount(0)
					var documents int
					require.NoError(t, db.QueryRow(`SELECT count(*) FROM documents WHERE nomenclature_id = $1`, nomID).Scan(&documents))
					require.Zero(t, documents)
				})
			}

			key := uuid.NewString()
			created := request(http.MethodPost, path, key, tc.payload)
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			var document map[string]any
			require.NoError(t, json.Unmarshal(created.Body.Bytes(), &document))
			require.Equal(t, "CMD/1", document[tc.number])
			switch tc.kind {
			case "outgoing_letter":
				require.Equal(t, "Recipient", document["recipientOrgName"])
			case "incoming_letter", "citizen_appeal":
				correspondents, ok := document["correspondents"].([]any)
				require.True(t, ok)
				require.Len(t, correspondents, 1)
				expected := tc.payload["correspondents"].([]map[string]any)[0]["correspondentName"]
				require.Equal(t, expected, correspondents[0].(map[string]any)["correspondentName"])
			}

			repeated := request(http.MethodPost, path, key, tc.payload)
			require.Equal(t, http.StatusCreated, repeated.Code, repeated.Body.String())
			require.JSONEq(t, created.Body.String(), repeated.Body.String())
			update := map[string]any{}
			for k, v := range tc.payload {
				if k != "nomenclatureId" && !(tc.kind == "incoming_letter" && k == "incomingDate") {
					update[k] = v
				}
			}
			if tc.kind == "citizen_appeal" {
				update["registrationNumber"] = document[tc.number]
			}
			if tc.kind == "administrative_order" {
				update["title"] = "updated"
			} else {
				update["content"] = "updated"
			}
			if tc.kind == "outgoing_letter" {
				update["outgoingDate"] = "2026-09-10"
			}
			acquire(t, document["id"].(string), update)
			stale := maps.Clone(update)
			delete(stale, "editVersion")
			require.Equal(t, 409, request(http.MethodPatch, path+"/"+document["id"].(string), uuid.NewString(), stale).Code)
			stale["editVersion"] = update["editVersion"]
			stale["editToken"] = uuid.NewString()
			require.Equal(t, 409, request(http.MethodPatch, path+"/"+document["id"].(string), uuid.NewString(), stale).Code)
			updateKey := uuid.NewString()
			id := document["id"].(string)
			patchPath := path + "/" + id
			if tc.kind == "incoming_letter" {
				first := token
				second := request(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"login": "command-user", "password": "DocumentCommandPassw0rd!"})
				require.Equal(t, 200, second.Code)
				require.NoError(t, json.Unmarshal(second.Body.Bytes(), &session))
				token = session.AccessToken
				require.NotEqual(t, first, token)
				edit := func(action string) int {
					return request(http.MethodPost, "/api/v1/document-edits", "", dto.DocumentEditRequest{Action: action, IDs: []string{id}, Token: update["editToken"].(string)}).Code
				}
				require.Equal(t, 409, edit("acquire"))
				require.Equal(t, 409, edit("renew"))
				require.Equal(t, 409, request(http.MethodPatch, patchPath, uuid.NewString(), update).Code)
				require.Equal(t, 200, edit("release"))
				token = first
				require.Equal(t, 200, edit("renew"))

				_, err = db.Exec(`ALTER TABLE event_outbox ADD CONSTRAINT reject_edit CHECK(false) NOT VALID`)
				require.NoError(t, err)
				failed := request(http.MethodPatch, patchPath, updateKey, update)
				_, err = db.Exec(`ALTER TABLE event_outbox DROP CONSTRAINT reject_edit`)
				require.NoError(t, err)
				require.Equal(t, 500, failed.Code, failed.Body.String())
				var intact bool
				require.NoError(t, db.QueryRow(`SELECT content='original' AND edit_version=$2 FROM documents WHERE id=$1`, id, update["editVersion"]).Scan(&intact))
				require.True(t, intact)
				require.Equal(t, 200, edit("renew"))
			}
			changed := request(http.MethodPatch, path+"/"+document["id"].(string), updateKey, update)
			require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
			require.Contains(t, changed.Body.String(), "updated")
			replayedUpdate := request(http.MethodPatch, path+"/"+document["id"].(string), updateKey, update)
			require.Equal(t, http.StatusOK, replayedUpdate.Code, replayedUpdate.Body.String())
			require.JSONEq(t, changed.Body.String(), replayedUpdate.Body.String())
			conflictPayload := map[string]any{}
			for key, value := range update {
				conflictPayload[key] = value
			}
			if tc.kind == "administrative_order" {
				conflictPayload["title"] = "conflicting update"
			} else {
				conflictPayload["content"] = "conflicting update"
			}
			conflict := request(http.MethodPatch, path+"/"+document["id"].(string), updateKey, conflictPayload)
			require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
			fresh := maps.Clone(conflictPayload)
			acquire(t, id, fresh)
			require.Equal(t, update["editVersion"].(int64)+1, fresh["editVersion"])
			previous := maps.Clone(fresh)
			previous["editVersion"] = update["editVersion"]
			require.Equal(t, 409, request(http.MethodPatch, patchPath, uuid.NewString(), previous).Code)
			var content string
			require.NoError(t, db.QueryRow(`SELECT content FROM documents WHERE id=$1`, id).Scan(&content))
			require.Equal(t, "updated", content)
			release := dto.DocumentEditRequest{Action: "release", IDs: []string{id}, Token: fresh["editToken"].(string)}
			require.Equal(t, 200, request(http.MethodPost, "/api/v1/document-edits", "", release).Code)
			draft := map[string]any{"nomenclatureId": nomID.String(), "registrationDate": "2026-09-09", "adminNumberOverride": map[string]any{"mode": "literal", "number": 7, "suffix": "а"}}
			draftKey := uuid.NewString()
			drafted := request(http.MethodPost, path+"/admin-drafts", draftKey, draft)
			require.Equal(t, http.StatusCreated, drafted.Code, drafted.Body.String())
			require.Contains(t, drafted.Body.String(), "CMD/7а")
			replayedDraft := request(http.MethodPost, path+"/admin-drafts", draftKey, draft)
			require.Equal(t, http.StatusCreated, replayedDraft.Code, replayedDraft.Body.String())
			require.JSONEq(t, drafted.Body.String(), replayedDraft.Body.String())
			draft["adminNumberOverride"] = map[string]any{"mode": "literal", "number": 8, "suffix": "а"}
			newDraft := request(http.MethodPost, path+"/admin-drafts", uuid.NewString(), draft)
			require.Equal(t, http.StatusCreated, newDraft.Code, newDraft.Body.String())
			require.Contains(t, newDraft.Body.String(), "CMD/8а")
			var draftEffects int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM event_outbox o
				JOIN documents d ON d.id::text = COALESCE(o.payload->>'documentId', o.payload->>'DocumentID')
				WHERE d.nomenclature_id = $1 AND COALESCE(o.payload->>'action', o.payload->>'Action') = 'ADMIN_DRAFT_CREATE'`, nomID).Scan(&draftEffects))
			require.Equal(t, 2, draftEffects)

			filterField, filterValue := "", "CMD/1"
			switch models.DocumentKind(tc.kind) {
			case models.DocumentKindIncomingLetter:
				filterField = "incomingNumber"
			case models.DocumentKindOutgoingLetter:
				filterField = "outgoingNumber"
			case models.DocumentKindCitizenAppeal:
				filterField, filterValue = "applicantName", "Citizen"
			case models.DocumentKindAdministrativeOrder:
				filterField = "orderNumber"
			}
			list := func(filter map[string]any) dto.CursorResult[dto.DocumentListItem] {
				t.Helper()
				listed := request(http.MethodPost, "/api/v1/documents/query", "", map[string]any{"kindCode": tc.kind, "filter": filter})
				require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
				var page dto.CursorResult[dto.DocumentListItem]
				require.NoError(t, json.Unmarshal(listed.Body.Bytes(), &page))
				return page
			}
			require.Len(t, list(map[string]any{"pageSize": 20}).Items, 3)
			page := list(map[string]any{"pageSize": 20, filterField: filterValue})
			require.Len(t, page.Items, 1)
			require.Equal(t, document["id"], page.Items[0].ID)
			require.Empty(t, list(map[string]any{"pageSize": 20, filterField: "never matches"}).Items)
			if tc.kind == "outgoing_letter" {
				require.Equal(t, "2026-09-10", page.Items[0].RegistrationDate.Format("2006-01-02"))
				require.Equal(t, "2026-09-10", page.Items[0].OutgoingDate.Format("2006-01-02"))
				searched := request(http.MethodPost, "/api/v1/documents/search", "", map[string]any{"query": "updated"})
				require.Equal(t, http.StatusOK, searched.Code, searched.Body.String())
				var searchResult dto.DocumentSearchResult
				require.NoError(t, json.Unmarshal(searched.Body.Bytes(), &searchResult))
				found := false
				for _, item := range searchResult.Items {
					if item.ID == document["id"] {
						found = true
						require.Equal(t, "2026-09-10", item.RegistrationDate.Format("2006-01-02"))
					}
				}
				require.True(t, found)
			}
			expectedType := models.DocumentTypeLetter
			switch models.DocumentKind(tc.kind) {
			case models.DocumentKindCitizenAppeal:
				expectedType = models.DocumentTypeCitizenAppeal
			case models.DocumentKindAdministrativeOrder:
				expectedType = models.DocumentTypeAdministrativeOrder
			}
			require.Equal(t, expectedType, page.Items[0].DocumentTypeID)
			var effects int
			require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE COALESCE(payload->>'documentId', payload->>'DocumentID')=$1 AND COALESCE(payload->>'action', payload->>'Action') IN ('CREATE','UPDATE')`, document["id"]).Scan(&effects))
			require.Equal(t, 2, effects, "registration replay must not duplicate journal effects")
			if tc.kind == "citizen_appeal" {
				t.Run("preserves registration identity", func(t *testing.T) {
					acquire(t, document["id"].(string), update)
					updatePath := path + "/" + document["id"].(string)
					for _, field := range []struct{ name, changed string }{
						{"registrationNumber", "CMD/2"},
						{"registrationDate", "2027-01-01"},
					} {
						rejected := maps.Clone(update)
						rejected[field.name] = field.changed
						rejected["content"] = "must not be saved"
						key := uuid.NewString()
						response := request(http.MethodPatch, updatePath, key, rejected)
						require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
						var commands int
						require.NoError(t, db.QueryRow(`SELECT count(*) FROM document_command_idempotency WHERE idempotency_key=$1`, key).Scan(&commands))
						require.Zero(t, commands)
					}
					var number, date, content string
					var next int
					require.NoError(t, db.QueryRow(`SELECT d.registration_number,d.registration_date::text,d.content,n.next_number
						FROM documents d JOIN nomenclature n ON n.id=d.nomenclature_id WHERE d.id=$1`, document["id"]).Scan(&number, &date, &content, &next))
					require.Equal(t, "CMD/1", number)
					require.Equal(t, "2026-09-09", date)
					require.Equal(t, "updated", content)
					require.Equal(t, 2, next)

					sameYear := maps.Clone(update)
					sameYear["registrationDate"] = "2026-09-10"
					response := request(http.MethodPatch, updatePath, uuid.NewString(), sameYear)
					require.Equal(t, http.StatusOK, response.Code, response.Body.String())
					require.Contains(t, response.Body.String(), "2026-09-10")
					following := request(http.MethodPost, path, uuid.NewString(), tc.payload)
					require.Equal(t, http.StatusCreated, following.Code, following.Body.String())
					var registered dto.CitizenAppealDocument
					require.NoError(t, json.Unmarshal(following.Body.Bytes(), &registered))
					require.Equal(t, "CMD/2", registered.RegistrationNumber)
				})
				t.Run("preserves manually assigned number", func(t *testing.T) {
					manualNom := uuid.New()
					_, err := db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes,numbering_mode)
						VALUES($1,'Manual','MAN',2026,ARRAY['citizen_appeal'],'manual_only')`, manualNom)
					require.NoError(t, err)
					payload := maps.Clone(tc.payload)
					payload["nomenclatureId"], payload["registrationNumber"] = manualNom.String(), "MANUAL-1"
					created := request(http.MethodPost, path, uuid.NewString(), payload)
					require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
					var registered dto.CitizenAppealDocument
					require.NoError(t, json.Unmarshal(created.Body.Bytes(), &registered))
					manualUpdate := maps.Clone(update)
					acquire(t, registered.ID, manualUpdate)
					manualUpdate["registrationNumber"] = "MANUAL-2"
					rejected := request(http.MethodPatch, path+"/"+registered.ID, uuid.NewString(), manualUpdate)
					require.Equal(t, http.StatusConflict, rejected.Code, rejected.Body.String())
					var number string
					require.NoError(t, db.QueryRow(`SELECT registration_number FROM documents WHERE id=$1`, registered.ID).Scan(&number))
					require.Equal(t, "MANUAL-1", number)
				})
			}
			t.Run("external change invalidates open form", func(t *testing.T) {
				form := maps.Clone(update)
				acquire(t, id, form)
				assertStale := func() {
					response := request(http.MethodPatch, patchPath, uuid.NewString(), form)
					require.Equal(t, 409, response.Code, response.Body.String())
				}
				if tc.kind == "administrative_order" {
					var source uuid.UUID
					require.NoError(t, db.QueryRow(`SELECT id FROM documents WHERE nomenclature_id=$1 AND id<>$2 LIMIT 1`, nomID, id).Scan(&source))
					links := repository.NewLinkRepository(db)
					links.SetOutbox(repository.NewOutboxRepository(db))
					link := &models.DocumentLink{ID: uuid.New(), SourceID: source, TargetID: uuid.MustParse(id), LinkType: "order_cancels"}
					require.NoError(t, links.CreateAndCancelOrderWithOutbox(t.Context(), link, nil))
					form["title"] = "stale title"
					assertStale()
					var cancelled bool
					require.NoError(t, db.QueryRow(`SELECT NOT o.is_active AND o.cancelled_at=l.created_at AND o.title='updated'
 FROM administrative_order_details o JOIN document_links l ON l.target_document_id=o.document_id WHERE l.id=$1`, link.ID).Scan(&cancelled))
					require.True(t, cancelled)
					return
				}
				name := "Recipient"
				if tc.kind != "outgoing_letter" {
					name = tc.payload["correspondents"].([]map[string]any)[0]["correspondentName"].(string)
				}
				refs := repository.NewReferenceRepository(db)
				source, err := refs.FindOrCreateOrganization(name)
				require.NoError(t, err)
				target, err := refs.FindOrCreateOrganization(name + " merged")
				require.NoError(t, err)
				require.NoError(t, refs.MergeOrganizationsWithOutbox(source.ID, target.ID, nil))
				assertStale()
				var count int
				require.NoError(t, db.QueryRow(`SELECT count(*) FROM organizations WHERE name=$1`, name).Scan(&count))
				require.Zero(t, count)
				release.Token = form["editToken"].(string)
				require.Equal(t, 200, request(http.MethodPost, "/api/v1/document-edits", "", release).Code)
				acquire(t, id, form)
				if tc.kind == "outgoing_letter" {
					form["recipientOrgName"] = target.Name
				} else {
					form["correspondents"] = []map[string]any{maps.Clone(tc.payload["correspondents"].([]map[string]any)[0])}
					form["correspondents"].([]map[string]any)[0]["correspondentName"] = target.Name
				}
				require.NoError(t, refs.UpdateOrganizationWithOutbox(target.ID, target.Name+" renamed", nil))
				assertStale()
			})
			if tc.kind == "outgoing_letter" {
				hidden := uuid.NewString()
				_, err = db.Exec(`WITH nom AS (
 INSERT INTO nomenclature(name,index,year,kind_codes,numbering_mode) VALUES ('Hidden','HID',2026,ARRAY['administrative_order'],'manual_only') RETURNING id)
 INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
 SELECT $1,'administrative_order',id,'HID/1',CURRENT_DATE,'Приказ','hidden',$2 FROM nom`, hidden, userID)
				require.NoError(t, err)
				_, err = db.Exec(`INSERT INTO document_edits(document_id,user_id,session_key) VALUES($1,$2,'hidden')`, hidden, userID)
				require.NoError(t, err)
				status := request(http.MethodPost, "/api/v1/document-edits", "", dto.DocumentEditRequest{Action: "status", IDs: []string{id, hidden}})
				require.Equal(t, 200, status.Code)
				var result dto.DocumentEditResult
				require.NoError(t, json.Unmarshal(status.Body.Bytes(), &result))
				require.Len(t, result.Locks, 1)
				require.Equal(t, id, result.Locks[0].ID)
			}
			_, err = db.Exec(`DELETE FROM document_permissions WHERE kind_code=$1 AND subject_key=$2`, tc.kind, userID.String())
			require.NoError(t, err)
			type commandState struct {
				documents                     string
				nextNumber, effects, commands int
			}
			readState := func() commandState {
				t.Helper()
				var state commandState
				require.NoError(t, db.QueryRow(`SELECT
					(SELECT jsonb_agg(to_jsonb(d) ORDER BY id)::text FROM documents d WHERE d.nomenclature_id = $1),
					next_number, (SELECT count(*) FROM event_outbox), (SELECT count(*) FROM document_command_idempotency)
					FROM nomenclature WHERE id = $1`, nomID).Scan(&state.documents, &state.nextNumber, &state.effects, &state.commands))
				return state
			}
			// A system administrator can lose registration rights while a card is open.
			// Neither admin status nor deadline control authorizes a document write.
			for _, role := range []string{"admin only", "admin with deadline control"} {
				t.Run(role, func(t *testing.T) {
					if role == "admin with deadline control" {
						_, err := db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action,is_allowed) VALUES($1,'user',$2,'control_deadlines',TRUE)`, tc.kind, userID.String())
						require.NoError(t, err)
					}
					beforeDenied := readState()
					denied := request(http.MethodPost, path, uuid.NewString(), tc.payload)
					require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
					denied = request(http.MethodPatch, path+"/"+document["id"].(string), uuid.NewString(), conflictPayload)
					require.Equal(t, http.StatusForbidden, denied.Code, denied.Body.String())
					require.Equal(t, beforeDenied, readState())
				})
			}
		})
	}
}

func TestSharedCaseShiftIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: &config.Config{}, metrics: observability.NewRegistry(32)})
	admin := &models.User{ID: uuid.New(), IsActive: true, SystemPermissions: []string{models.SystemPermissionAdmin}}
	reader := &models.User{ID: uuid.New(), IsActive: true}
	_, err := db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic)
        VALUES ($1,'admin-shift','hash','Admin','Test',true),($2,'reader-shift','hash','Reader','Test',true)`, admin.ID, reader.ID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action,is_allowed)
        VALUES ('incoming_letter','user',$1,'register',true)`, reader.ID.String())
	require.NoError(t, err)
	nom := repository.NewNomenclatureRepository(db)
	kinds := []string{"incoming_letter", "citizen_appeal", "administrative_order", "outgoing_letter"}
	shared, err := nom.CreateWithOutbox("Общее", "", 2026, kinds, "", "number_only", 1, nil)
	require.NoError(t, err)
	commands := api.documentCommands(admin)
	draft := dto.AdminDraftCreateRequest{NomenclatureID: shared.ID.String(), RegistrationDate: "2026-09-09",
		AdminNumberOverride: &dto.AdminNumberOverrideRequest{Mode: models.AdminNumberModeInsertShift}}
	for i, kind := range kinds[:3] {
		draft.IdempotencyKey = uuid.NewString()
		draft.AdminNumberOverride.Number = i + 1
		_, err = commands.CreateAdminDraft(kind, draft)
		require.NoError(t, err)
	}
	worker := outbox.NewWorker(repository.NewOutboxRepository(db), repository.NewUserEventRepository(db), repository.NewJournalRepository(db), repository.NewAdminAuditLogRepository(db))
	require.NoError(t, worker.ProcessOnce())
	var changes []liveevents.Change
	worker.OnDocumentChanged = func(change liveevents.Change) { changes = append(changes, change) }
	draft.IdempotencyKey = uuid.NewString()
	draft.AdminNumberOverride.Number = 1
	for range 2 {
		_, err = commands.CreateAdminDraft("outgoing_letter", draft)
		require.NoError(t, err)
	}
	require.NoError(t, worker.ProcessOnce())
	require.Len(t, changes, 4)
	visible, err := api.readableChanges(reader, changes)
	require.NoError(t, err)
	require.Len(t, visible, 1)
	require.Equal(t, "incoming_letter", visible[0].DocumentKind)
	var details string
	require.NoError(t, db.QueryRow(`SELECT details FROM document_journal WHERE document_id=$1 AND user_id=$2 AND action='REGISTRATION_NUMBER_SHIFT'`, visible[0].DocumentID, admin.ID).Scan(&details))
	require.Contains(t, details, "с «1» на «2»")
	var shifted int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM documents d JOIN document_journal j ON j.document_id=d.id
        WHERE d.nomenclature_id=$1 AND d.edit_version=2 AND j.action='REGISTRATION_NUMBER_SHIFT'
        AND d.registration_number = CASE d.kind WHEN 'incoming_letter' THEN '2' WHEN 'citizen_appeal' THEN '3' WHEN 'administrative_order' THEN '4' END`, shared.ID).Scan(&shifted))
	require.Equal(t, 3, shifted)

	manual, err := nom.CreateWithOutbox("Ручное", "", 2026, kinds, "", "manual_only", 1, nil)
	require.NoError(t, err)
	draft.NomenclatureID = manual.ID.String()
	draft.IdempotencyKey = uuid.NewString()
	_, err = commands.CreateAdminDraft("incoming_letter", draft)
	var invalid *models.AppError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, http.StatusBadRequest, invalid.Code)
	draft.AdminNumberOverride.Mode = models.AdminNumberModeLiteral
	draft.AdminNumberOverride.Suffix = "А"
	_, err = commands.CreateAdminDraft("incoming_letter", draft)
	require.NoError(t, err)
}
