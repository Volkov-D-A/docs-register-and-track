package serverclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/stretchr/testify/require"
)

func TestBackupStatusUsesSeparateHeaderCapabilityWithoutReplacingSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/admin/backups/operations/job", r.URL.Path)
		require.Empty(t, r.URL.RawQuery)
		require.Equal(t, "Bearer status-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"id":"job","kind":"restore","state":"restoring"}`))
		require.NoError(t, err)
	}))
	defer server.Close()
	client, err := New(server.URL)
	require.NoError(t, err)
	client.token = "ordinary-session"
	op, err := client.GetBackupOperation(context.Background(), "job", "status-token")
	require.NoError(t, err)
	require.Equal(t, "restoring", op.State)
	require.Equal(t, "ordinary-session", client.token)
}

func TestBackupOperationEventsUseStatusCapabilityAndStopAtTerminalState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type request struct {
			path, method, authorization string
		}
		const lifetime = time.Minute
		expires := time.Now().Add(lifetime)
		var requests []request
		var events []LiveEvent
		client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
			requests = append(requests, request{r.URL.Path, r.Method, r.Header.Get("Authorization")})
			switch r.URL.Path {
			case "/api/v1/admin/backups/catalog/restore":
				return response(http.StatusAccepted, fmt.Sprintf(`{"job":{"id":"job","kind":"restore","state":"queued"},"statusToken":"status-token","expiresAt":%q}`, expires.Format(time.RFC3339Nano))), nil
			case "/api/v1/admin/backups/operations/job/events":
				result := response(http.StatusOK, "event: operation\ndata: {\"id\":\"job\",\"state\":\"completed\"}\n\n")
				result.Header.Set("Content-Type", "text/event-stream")
				return result, nil
			default:
				return response(http.StatusNotFound, ""), nil
			}
		})
		client.ConfigureEvents(t.Context(), func(event LiveEvent) { events = append(events, event) })
		started, err := client.StartBackupOperation(t.Context(), "restore", models.BackupOperationRequest{CopyID: "copy"})
		require.NoError(t, err)
		require.Equal(t, "status-token", started.StatusToken)
		synctest.Wait()
		require.Len(t, events, 1)
		event := events[0]
		require.Equal(t, "operation", event.Topic)
		require.NotNil(t, event.Operation)
		require.Equal(t, "completed", event.Operation.State)
		raw, err := json.Marshal(event)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "status-token")

		// Advance the fake clock through the full lifetime of the capability.
		time.Sleep(lifetime)
		synctest.Wait()
		require.Equal(t, "session-token", client.token)
		require.Equal(t, []request{
			{"/api/v1/admin/backups/catalog/restore", http.MethodPost, "Bearer session-token"},
			{"/api/v1/admin/backups/operations/job/events", http.MethodGet, "Bearer status-token"},
		}, requests)
		require.Len(t, events, 1)
	})
}
