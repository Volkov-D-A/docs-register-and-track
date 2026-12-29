package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type fakeDocumentCommandAPI struct {
	operation string
	kind      string
	request   any
}

func (f *fakeDocumentCommandAPI) Register(kind string, request any) (any, error) {
	f.operation, f.kind, f.request = "register", kind, request
	return map[string]string{"id": "created"}, nil
}
func (f *fakeDocumentCommandAPI) Update(kind string, request any) (any, error) {
	f.operation, f.kind, f.request = "update", kind, request
	return map[string]string{"id": "updated"}, nil
}
func (f *fakeDocumentCommandAPI) CreateAdminDraft(kind string, request dto.AdminDraftCreateRequest) (any, error) {
	f.operation, f.kind, f.request = "draft", kind, request
	return map[string]string{"id": "draft"}, nil
}

func TestDocumentCommandsRequireSessionAndIdempotencyKey(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, nil)
	commands := &fakeDocumentCommandAPI{}
	api.documentCommands = func(*models.User) documentCommandAPI { return commands }

	unauthorized := httptest.NewRecorder()
	api.Handler().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/v1/documents/incoming_letter", strings.NewReader(`{}`)))
	assert.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	missingKeyRequest := httptest.NewRequest(http.MethodPost, "/api/v1/documents/incoming_letter", strings.NewReader(`{}`))
	missingKeyRequest.Header.Set("Authorization", "Bearer "+token)
	missingKeyResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(missingKeyResponse, missingKeyRequest)
	assert.Equal(t, http.StatusBadRequest, missingKeyResponse.Code)

	key := "5d53cc58-9437-43e4-ad12-503ced0ef22d"
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/documents/outgoing_letter/document-id", strings.NewReader(`{"content":"changed","editVersion":7,"editToken":"5d53cc58-9437-43e4-ad12-503ced0ef22d"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", key)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Equal(t, "update", commands.operation)
	assert.Equal(t, "outgoing_letter", commands.kind)
	body := commands.request.(map[string]any)
	assert.Equal(t, "document-id", body["id"])
	assert.Equal(t, key, body["idempotencyKey"])
	assert.Equal(t, "changed", body["content"])
	assert.EqualValues(t, 7, body["editVersion"])

	register := httptest.NewRequest(http.MethodPost, "/api/v1/documents/incoming_letter", strings.NewReader(`{"content":"new","idempotencyKey":"body-key"}`))
	register.Header.Set("Authorization", "Bearer "+token)
	register.Header.Set("Idempotency-Key", key)
	created := httptest.NewRecorder()
	api.Handler().ServeHTTP(created, register)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	assert.Equal(t, "register", commands.operation)
	assert.Equal(t, "incoming_letter", commands.kind)
	assert.Equal(t, map[string]any{"content": "new", "idempotencyKey": key}, commands.request)
}

func TestDocumentCommandsRejectNonObjectBodies(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, nil)
	commandLookups := 0
	api.documentCommands = func(*models.User) documentCommandAPI {
		commandLookups++
		return &fakeDocumentCommandAPI{}
	}
	handler := api.Handler()
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/documents/incoming_letter"},
		{http.MethodPatch, "/api/v1/documents/incoming_letter/document-id"},
	} {
		for _, invalid := range []struct{ name, body string }{
			{"null", "null"},
			{"array", "[]"},
			{"string", `"text"`},
			{"number", "1"},
			{"boolean", "true"},
			{"empty", ""},
			{"multiple values", "{} null"},
		} {
			t.Run(route.method+"/"+invalid.name, func(t *testing.T) {
				request := httptest.NewRequest(route.method, route.path, strings.NewReader(invalid.body))
				request.Header.Set("Authorization", "Bearer "+token)
				request.Header.Set("Idempotency-Key", "5d53cc58-9437-43e4-ad12-503ced0ef22d")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
				require.Contains(t, response.Body.String(), `"code":"invalid_request"`)
				require.Zero(t, commandLookups)
			})
		}
	}
}

func TestRequestDocumentPrincipalChecksSystemPermission(t *testing.T) {
	principal := requestDocumentPrincipal{user: &models.User{IsActive: true, SystemPermissions: []string{models.SystemPermissionAdmin}}}
	require.NoError(t, principal.RequireSystemPermission(models.SystemPermissionAdmin))
	require.ErrorIs(t, principal.RequireSystemPermission(models.SystemPermissionReferences), models.ErrForbidden)
}
