package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
)

func TestAdminLogQuery(t *testing.T) {
	const body = `{"from":"2026-01-01T10:00:00+05:00","to":"2026-01-01T11:00:00+05:00","source":"desktop","text":"O'Reilly","level":"WARN"}`
	query := func(api *managementAPI, token, payload string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/admin/logs/query", strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, r)
		return w
	}
	user, _, token := authenticatedUserAPI(t, nil)
	require.Equal(t, 403, query(user, token, body).Code)
	admin, _, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
	require.Equal(t, 401, query(admin, "", body).Code)
	require.Equal(t, 503, query(admin, token, body).Code)
	require.Equal(t, 400, query(admin, token, strings.Replace(body, "WARN", "other", 1)).Code)
	require.Equal(t, 400, query(admin, token, strings.Replace(body, "01T11", "12T11", 1)).Code)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/events", r.URL.Path)
		assert.Equal(t, "read-key", r.Header.Get("X-Seq-ApiKey"))
		assert.Equal(t, "2026-01-01T05:00:00Z", r.URL.Query().Get("fromDateUtc"))
		assert.Equal(t, "source = 'desktop' and @Level = 'WARN' and Contains(@Message, 'O''Reilly') ci", r.URL.Query().Get("filter"))
		_, _ = w.Write([]byte(`[{"Id":"test","Level":"WARN","RenderedMessage":"test message","Exception":"password=private","Properties":[{"Name":"source","Value":"desktop"},{"Name":"hostname","Value":"host1"},{"Name":"error","Value":"Bearer private"},{"Name":"secret","Value":"private"}]}]`))
	}))
	defer srv.Close()
	path := t.TempDir() + "/key"
	require.NoError(t, os.WriteFile(path, []byte("read-key\n"), 0600))
	admin.cfg.Seq = config.SeqConfig{Enabled: true, URL: srv.URL, ReadKeyFile: path}
	w := query(admin, token, body)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "test message")
	assert.Contains(t, w.Body.String(), "host1")
	assert.Contains(t, w.Body.String(), "desktop")
	assert.NotContains(t, w.Body.String(), "private")
	assert.NotContains(t, w.Body.String(), "read-key")
	srv.Close()
	w = query(admin, token, body)
	require.Equal(t, 503, w.Code)
	assert.NotContains(t, w.Body.String(), srv.URL)
}

func TestTechnicalLogAdminUser(t *testing.T) {
	const id = "de305d54-75b4-431b-adb2-eb6b9e546014"
	q := dto.LogQuery{From: "2026-01-01T10:00:00Z", To: "2026-01-01T11:00:00Z", UserID: id}
	params, ok := logParams(q)
	require.True(t, ok)
	require.Contains(t, params.Get("filter"), "admin_user_id = '"+id+"'")
	q.UserID = "invalid"
	_, ok = logParams(q)
	require.False(t, ok)
	var event seqEvent
	require.NoError(t, json.Unmarshal([]byte(`{"Properties":[{"Name":"admin_user_id","Value":"`+id+`"}]}`), &event))
	require.Equal(t, id, event.entry().UserID)
}
