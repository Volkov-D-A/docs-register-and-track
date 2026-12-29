package serverclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func TestDocumentQueryClientUsesTypedEndpoints(t *testing.T) {
	id := uuid.NewString()
	requestNumber := 0
	client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
		requestNumber++
		assert.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
		switch requestNumber {
		case 1:
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/documents/"+id, r.URL.Path)
			return response(http.StatusOK, `{"id":"`+id+`","kindCode":"incoming_letter"}`), nil
		case 2:
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/documents/query", r.URL.Path)
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "incoming_letter", body["kindCode"])
			filter := body["filter"].(map[string]any)
			assert.Equal(t, "needle", filter["search"])
			assert.NotContains(t, filter, "accessScope")
			return response(http.StatusOK, `{"items":[],"pageSize":20,"hasMore":false}`), nil
		default:
			t.Fatalf("unexpected request %d", requestNumber)
			return nil, nil
		}
	})

	card, err := client.GetDocumentCard(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, id, card.ID)
	result, err := client.ListDocuments(context.Background(), "incoming_letter", models.DocumentFilter{
		Search: "needle", PageSize: 20,
		AccessScope: &models.DocumentAccessScope{},
	})
	require.NoError(t, err)
	assert.Empty(t, result.Items)
}

func TestDocumentQueryClientValidatesInputBeforeRequest(t *testing.T) {
	requests := 0
	client := userClientWithToken(t, func(*http.Request) (*http.Response, error) {
		requests++
		return response(http.StatusInternalServerError, ""), nil
	})

	card, err := client.GetDocumentCard(context.Background(), "invalid")
	assert.Nil(t, card)
	require.Error(t, err)
	result, err := client.ListDocuments(context.Background(), " ", models.DocumentFilter{})
	assert.Nil(t, result)
	require.Error(t, err)
	assert.Zero(t, requests)
}

func TestDocumentCommandClientUsesIdempotencyHeaders(t *testing.T) {
	documentID := uuid.NewString()
	ctx := context.Background()
	nonce := uuid.NewString()
	const base = "/api/v1/documents/incoming_letter"
	for _, operation := range []struct {
		name, method, path string
		status             int
		call               func(*Client, string) (any, error)
		wantBody           func(string) string
	}{
		{"register", http.MethodPost, base, http.StatusCreated, func(client *Client, key string) (any, error) {
			return client.RegisterDocument(ctx, "incoming_letter", map[string]any{"idempotencyKey": key, "content": "register this"})
		}, func(key string) string {
			return `{"idempotencyKey":"` + key + `","content":"register this"}`
		}},
		{"update", http.MethodPatch, base + "/" + documentID, http.StatusOK, func(client *Client, key string) (any, error) {
			return client.UpdateDocument(ctx, "incoming_letter", dto.IncomingLetterUpdateRequest{ID: documentID, EditToken: nonce, EditVersion: 7, IdempotencyKey: key, Content: "updated text", PagesCount: 5})
		}, func(key string) string {
			return `{"id":"` + documentID + `","idempotencyKey":"` + key + `","editToken":"` + nonce + `","editVersion":7,"documentTypeId":"","correspondents":null,"content":"updated text",
				"pagesCount":5,"attachmentPagesCount":0,"senderSignatory":"","resolution":"","resolutionAuthor":"","resolutionExecutors":""}`
		}},
		{"draft", http.MethodPost, base + "/admin-drafts", http.StatusCreated, func(client *Client, key string) (any, error) {
			return client.CreateAdminDocumentDraft(ctx, "incoming_letter", dto.AdminDraftCreateRequest{
				NomenclatureID: documentID, IdempotencyKey: key, RegistrationDate: "2026-11-20",
				AdminNumberOverride: &dto.AdminNumberOverrideRequest{Mode: "literal", Number: 7, Suffix: "а"},
			})
		}, func(key string) string {
			return `{"nomenclatureId":"` + documentID + `","idempotencyKey":"` + key + `","registrationDate":"2026-11-20",
				"adminNumberOverride":{"mode":"literal","number":7,"suffix":"а"}}`
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			firstKey, newKey := uuid.NewString(), uuid.NewString()
			wantKeys := []string{firstKey, firstKey, newKey}
			requestNumber := 0
			client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, operation.method, r.Method)
				assert.Equal(t, operation.path, r.URL.Path)
				assert.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
				require.Less(t, requestNumber, len(wantKeys))
				key := wantKeys[requestNumber]
				assert.Equal(t, key, r.Header.Get("Idempotency-Key"))
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				assert.JSONEq(t, operation.wantBody(key), string(body))
				requestNumber++
				if requestNumber == 1 {
					return nil, io.ErrUnexpectedEOF
				}
				return response(operation.status, `{"id":"`+documentID+`"}`), nil
			})
			_, err := operation.call(client, firstKey)
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			_, err = operation.call(client, firstKey)
			require.NoError(t, err)
			_, err = operation.call(client, newKey)
			require.NoError(t, err)

			_, err = operation.call(client, "")
			require.Error(t, err)
			require.Equal(t, len(wantKeys), requestNumber)
		})
	}
}

func TestDocumentSearchClientUsesAuthenticatedTypedEndpoint(t *testing.T) {
	expected := dto.DocumentSearchRequest{Query: "ремонт Иванов", Page: 2, PageSize: 20}
	client := userClientWithToken(t, func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/documents/search", r.URL.Path)
		require.Equal(t, "Bearer session-token", r.Header.Get("Authorization"))
		var request dto.DocumentSearchRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		require.Equal(t, expected, request)
		return response(http.StatusOK, `{"items":[{"id":"found","kindCode":"incoming_letter"}],"totalCount":21,"page":2,"pageSize":20}`), nil
	})
	result, err := client.SearchDocuments(context.Background(), expected)
	require.NoError(t, err)
	require.Equal(t, "found", result.Items[0].ID)
	require.Equal(t, 21, result.TotalCount)
}
