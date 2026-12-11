package serverclient

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatisticsClientUsesTypedAuthenticatedEndpoints(t *testing.T) {
	requestNumber := 0
	client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
		requestNumber++
		assert.Equal(t, "department", r.URL.Query().Get("scope"))
		assert.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
		switch requestNumber {
		case 1:
			assert.Equal(t, "/api/v1/statistics/documents", r.URL.Path)
			return response(http.StatusOK, `{"year":2026,"totalYear":0,"documentsByKindMonthly":[],"documentsByRegistrarMonthly":[]}`), nil
		case 2:
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/statistics/documents/report", r.URL.Path)
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, map[string]any{
				"startDate": "2026-01-01", "endDate": "2026-09-01", "groupBy": "kind",
				"kindCode": "incoming_letter", "nomenclatureId": "nomenclature-1", "userId": "registrar-2",
			}, body)
			assert.NotContains(t, body, "accessScope")
			return response(http.StatusOK, `{"rows":[],"total":0}`), nil
		default:
			t.Fatalf("unexpected request %d", requestNumber)
			return nil, nil
		}
	})

	_, err := client.GetDocumentStatistics(context.Background(), "department")
	require.NoError(t, err)
	_, err = client.GetDocumentReport(context.Background(), "department", "2026-01-01", "2026-09-01", "kind", "incoming_letter", "nomenclature-1", "registrar-2")
	require.NoError(t, err)
	assert.Equal(t, 2, requestNumber)
}

func TestWorkspaceRecentDocumentsClientUsesFixedAuthenticatedPreview(t *testing.T) {
	client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/v1/workspace/documents", r.URL.Path)
		require.Empty(t, r.URL.RawQuery)
		return response(http.StatusOK, `{"available":true,"items":[{"id":"doc","documentKind":"incoming_letter","documentNumber":"125","documentDate":"2026-09-20T00:00:00Z","registeredAt":"2026-09-24T12:00:00Z","description":"Alpha","correspondents":["Alpha","Beta"]}]}`), nil
	})
	result, err := client.GetWorkspaceDocuments(context.Background())
	require.NoError(t, err)
	require.True(t, result.Available)
	require.Len(t, result.Items, 1)
	require.Equal(t, "2026-09-20", result.Items[0].DocumentDate.Format("2006-01-02"))
	require.Equal(t, "2026-09-24", result.Items[0].RegisteredAt.Format("2006-01-02"))
	require.Equal(t, []string{"Alpha", "Beta"}, result.Items[0].Correspondents)
}
