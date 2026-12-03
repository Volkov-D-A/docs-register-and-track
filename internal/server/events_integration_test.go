package server

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestSessionEventsStopAfterLogoutIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	userID := uuid.New()
	const login, password = "events-integration", "Passw0rd!"
	hash, err := security.HashPassword(password)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users (
		id, login, password_hash, last_name, first_name, no_patronymic, is_active, password_change_required
	) VALUES ($1, $2, $3, 'Events', 'Integration', TRUE, TRUE, FALSE)`, userID, login, hash)
	require.NoError(t, err)

	events := &liveevents.Bus{}
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig(), events: events})
	handler := api.Handler()
	token := openAuthIntegrationSession(t, handler, login, password)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))

	stream := bufio.NewReader(response.Body)
	frame := make([]byte, len("event: resync\ndata: null\n\n"))
	_, err = io.ReadFull(stream, frame)
	require.NoError(t, err)
	require.Equal(t, "event: resync\ndata: null\n\n", string(frame))

	topic := "user:" + userID.String()
	events.Publish(topic)
	frame = make([]byte, len("event: user-events\ndata: null\n\n"))
	_, err = io.ReadFull(stream, frame)
	require.NoError(t, err)
	require.Equal(t, "event: user-events\ndata: null\n\n", string(frame))

	logout, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/auth/logout", nil)
	require.NoError(t, err)
	logout.Header.Set("Authorization", "Bearer "+token)
	result, err := server.Client().Do(logout)
	require.NoError(t, err)
	defer result.Body.Close()
	require.Equal(t, http.StatusNoContent, result.StatusCode)

	events.Publish(topic)
	_, err = stream.ReadByte()
	require.ErrorIs(t, err, io.EOF)
}
