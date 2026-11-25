package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/backup"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type eventTestWriter struct {
	*httptest.ResponseRecorder
	onFlush func()
}

func (w *eventTestWriter) Flush() { w.ResponseRecorder.Flush(); w.onFlush() }

func TestSessionEventsReleaseMaintenanceLocksAndFilterAdminTopics(t *testing.T) {
	for _, admin := range []bool{false, true} {
		t.Run(map[bool]string{false: "user", true: "admin"}[admin], func(t *testing.T) {
			user := &models.User{ID: uuid.New(), IsActive: true}
			if admin {
				user.SystemPermissions = []string{models.SystemPermissionAdmin}
			}
			hash := sha256.Sum256([]byte("secret"))
			sessions := &fakeAuthSessions{hash: hash[:], session: &models.ServerSession{UserID: user.ID}}
			api := &managementAPI{events: &liveevents.Bus{}, authUsers: &fakeAuthUsers{user: user}, sessions: sessions}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
			req.Header.Set("Authorization", "Bearer secret")
			recorder := httptest.NewRecorder()
			flushes := 0
			w := &eventTestWriter{ResponseRecorder: recorder}
			w.onFlush = func() {
				flushes++
				require.True(t, api.schemaRequests.TryLock())
				api.schemaRequests.Unlock()
				require.True(t, api.replacementRequests.TryLock())
				api.replacementRequests.Unlock()
				if flushes == 1 {
					api.events.Publish("user:" + user.ID.String())
					api.events.Publish("backups")
				} else if (!admin && strings.Contains(recorder.Body.String(), "event: user-events")) || (admin && strings.Contains(recorder.Body.String(), "event: user-events") && strings.Contains(recorder.Body.String(), "event: backups")) {
					cancel()
				}
			}
			// Prevent a regression from hanging the suite.
			timer := time.AfterFunc(time.Second, cancel)
			defer timer.Stop()
			api.Handler().ServeHTTP(w, req)
			require.Contains(t, recorder.Body.String(), "event: resync")
			require.Contains(t, recorder.Body.String(), "event: user-events")
			if admin {
				require.Contains(t, recorder.Body.String(), "event: backups")
			} else {
				require.NotContains(t, recorder.Body.String(), "event: backups")
			}
			require.NotContains(t, recorder.Body.String(), "secret")
		})
	}
}

func TestSessionEventsRejectMissingSessionAndMaintenance(t *testing.T) {
	api := &managementAPI{sessions: &fakeAuthSessions{}}
	for _, maintenance := range []bool{false, true} {
		api.replacementPending.Store(maintenance)
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))
		if maintenance {
			require.Equal(t, 503, w.Code)
		} else {
			require.Equal(t, 401, w.Code)
		}
		require.NotContains(t, w.Header().Get("Content-Type"), "text/event-stream")
	}
}

func TestOperationEventsUseOnlyScopedCapabilityDuringReplacement(t *testing.T) {
	id := uuid.NewString()
	hash := sha256.Sum256([]byte("operation-token"))
	directory := t.TempDir()
	raw, err := json.Marshal(map[string]any{
		"id": id, "copyId": uuid.NewString(), "kind": "restore", "state": "completed", "tokenHash": hash[:], "expiresAt": time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(directory, id+".operation.json"), raw, 0600))
	api := &managementAPI{backupService: &backup.Service{Directory: directory}}
	api.replacementPending.Store(true)
	api.schemaRequests.Lock()
	defer api.schemaRequests.Unlock()
	api.replacementRequests.Lock()
	defer api.replacementRequests.Unlock()
	for _, token := range []string{"operation-token", "ordinary-login-token", ""} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/backups/operations/"+id+"/events", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, req)
		if token == "operation-token" {
			require.Equal(t, 200, w.Code)
			require.Contains(t, w.Body.String(), `"state":"completed"`)
			require.NotContains(t, w.Body.String(), "tokenHash")
		} else {
			require.Equal(t, 403, w.Code)
		}
	}
}

func TestSessionEventsRevalidateSessionBeforeDelivery(t *testing.T) {
	user := &models.User{ID: uuid.New(), IsActive: true}
	hash := sha256.Sum256([]byte("session"))
	sessions := &fakeAuthSessions{hash: hash[:], session: &models.ServerSession{UserID: user.ID}}
	api := &managementAPI{events: &liveevents.Bus{}, sessions: sessions, authUsers: &fakeAuthUsers{user: user}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	req.Header.Set("Authorization", "Bearer session")
	recorder := httptest.NewRecorder()
	w := &eventTestWriter{ResponseRecorder: recorder, onFlush: func() {
		sessions.session = nil
		api.events.Publish("user:" + user.ID.String())
	}}
	api.Handler().ServeHTTP(w, req)
	require.Contains(t, recorder.Body.String(), "event: resync")
	require.NotContains(t, recorder.Body.String(), "event: user-events")
}

func TestSessionEventsDeliverOnlyReadableDocumentChanges(t *testing.T) {
	documentID := uuid.New()
	deniedID := uuid.New()
	user := &models.User{ID: uuid.New(), IsActive: true}
	hash := sha256.Sum256([]byte("secret"))
	sessions := &fakeAuthSessions{hash: hash[:], session: &models.ServerSession{UserID: user.ID}}
	api := &managementAPI{events: &liveevents.Bus{}, authUsers: &fakeAuthUsers{user: user}, sessions: sessions}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer secret")
	recorder := httptest.NewRecorder()
	api.eventAccess = func(*models.User) eventDocumentAccess {
		return eventAccessStub{readable: map[uuid.UUID]*models.Document{documentID: {ID: documentID}}}
	}
	writer := &eventTestWriter{ResponseRecorder: recorder}
	flushes := 0
	writer.onFlush = func() {
		flushes++
		if flushes == 1 {
			api.events.PublishChange(liveevents.Change{DocumentID: deniedID.String(), Resource: "controls"})
			api.events.PublishChange(liveevents.Change{DocumentID: documentID.String(), Resource: "controls"})
		} else {
			cancel()
		}
	}
	timer := time.AfterFunc(time.Second, cancel)
	defer timer.Stop()
	api.Handler().ServeHTTP(writer, req)
	require.Contains(t, recorder.Body.String(), `event: document-changed`)
	require.Contains(t, recorder.Body.String(), `"documentId":"`+documentID.String()+`"`)
	require.Contains(t, recorder.Body.String(), `"resource":"controls"`)
	require.NotContains(t, recorder.Body.String(), deniedID.String())
	require.Equal(t, 1, strings.Count(recorder.Body.String(), "event: document-changed\n"))
	require.NotContains(t, recorder.Body.String(), user.ID.String())
}

type eventAccessStub struct {
	readable map[uuid.UUID]*models.Document
	userID   uuid.UUID
	err      error
}

func (s eventAccessStub) ResolveReadableDocuments([]uuid.UUID) (map[uuid.UUID]*models.Document, error) {
	return s.readable, s.err
}
func (s eventAccessStub) GetCurrentReadUserID() (uuid.UUID, error) {
	return s.userID, nil
}

func TestDocumentChangesFilterAccessAndIncludeRevokedRecipients(t *testing.T) {
	allowed, denied, revoked, principal := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	api := &managementAPI{eventAccess: func(*models.User) eventDocumentAccess {
		return eventAccessStub{readable: map[uuid.UUID]*models.Document{allowed: {ID: allowed}}, userID: principal}
	}}
	changes := []liveevents.Change{
		{DocumentID: allowed.String(), Resource: "document"},
		{DocumentID: denied.String(), Resource: "controls"},
		{DocumentID: revoked.String(), Resource: "controls", PreviousReaders: []uuid.UUID{principal}},
	}
	visible, err := api.readableChanges(&models.User{}, changes)
	require.NoError(t, err)
	require.Equal(t, []liveevents.Change{changes[0], changes[2]}, visible)
	payload, err := json.Marshal(visible)
	require.NoError(t, err)
	require.NotContains(t, string(payload), principal.String())
}

func TestDocumentChangesCloseStreamOnReadPolicyFailure(t *testing.T) {
	user := &models.User{ID: uuid.New(), IsActive: true}
	hash := sha256.Sum256([]byte("secret"))
	sessions := &fakeAuthSessions{hash: hash[:], session: &models.ServerSession{UserID: user.ID}}
	api := &managementAPI{events: &liveevents.Bus{}, authUsers: &fakeAuthUsers{user: user}, sessions: sessions}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer secret")
	recorder := httptest.NewRecorder()
	policyCalls := 0
	api.eventAccess = func(*models.User) eventDocumentAccess {
		policyCalls++
		api.events.Publish("user:" + user.ID.String())
		return eventAccessStub{err: context.DeadlineExceeded}
	}
	writer := &eventTestWriter{ResponseRecorder: recorder, onFlush: func() {
		if policyCalls == 0 {
			api.events.PublishChange(liveevents.Change{DocumentID: uuid.NewString(), Resource: "document"})
		}
	}}
	api.Handler().ServeHTTP(writer, req)
	require.NoError(t, ctx.Err(), "handler must return before the request times out")
	require.Equal(t, 1, policyCalls)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "event: resync\ndata: null\n\n", recorder.Body.String())
}

func TestVisibilityChangesInvalidateWholeGraphWithoutDocumentMetadata(t *testing.T) {
	api := &managementAPI{eventAccess: func(*models.User) eventDocumentAccess {
		t.Fatal("visibility resync must not query or publish card data")
		return nil
	}}
	changes := []liveevents.Change{{DocumentID: uuid.NewString(), DocumentKind: "incoming_letter", Resource: "links", VisibilityChanged: true}, {DocumentID: uuid.NewString(), Resource: "controls"}}
	result, err := api.readableChanges(&models.User{}, changes)
	require.NoError(t, err)
	require.Equal(t, []liveevents.Change{{Resource: "resync"}}, result)
}
