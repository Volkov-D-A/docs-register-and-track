package serverclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCommentClientPagesAndRetryKey(t *testing.T) {
	id, key := uuid.NewString(), uuid.NewString()
	client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/api/v1/documents/"+id+"/comments", r.URL.Path)
		require.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
		if r.Method == http.MethodPost {
			require.Equal(t, key, r.Header.Get("Idempotency-Key"))
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"text":"текст"}`, string(data))
			return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader(`{"id":"saved"}`))}, nil
		}
		page := dto.DocumentCommentPage{}
		switch r.URL.Query().Get("cursor") {
		case "":
			page.NextCursor = "next"
		case "next":
		default:
			t.Fatal("unexpected cursor")
		}
		for range 30 {
			page.Items = append(page.Items, dto.DocumentComment{ID: uuid.NewString(), Text: strings.Repeat("<", 4000)})
		}
		data, err := json.Marshal(page)
		require.NoError(t, err)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})
	ctx := context.Background()
	first, err := client.ListComments(ctx, id, "")
	require.NoError(t, err)
	require.Len(t, first.Items, 30)
	require.Equal(t, "next", first.NextCursor)
	last, err := client.ListComments(ctx, id, first.NextCursor)
	require.NoError(t, err)
	require.Len(t, last.Items, 30)
	require.Empty(t, last.NextCursor)
	saved, err := client.AddComment(ctx, id, "текст", key)
	require.NoError(t, err)
	require.Equal(t, "saved", saved.ID)
}
