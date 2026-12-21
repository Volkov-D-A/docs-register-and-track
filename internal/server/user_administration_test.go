package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type fakeUserAccessManagementStore struct {
	profile     *models.UserDocumentAccessProfile
	userID      string
	systemRules []models.UserSystemPermissionRule
	docRules    []models.UserDocumentPermissionRule
	effects     []models.OutboxEvent
}

func (s *fakeUserAccessManagementStore) GetAllowedActions(_, _ string) (map[string]map[string]bool, error) {
	return map[string]map[string]bool{
		string(models.DocumentKindIncomingLetter): {string(models.DocumentActionRegister): true},
	}, nil
}

func (s *fakeUserAccessManagementStore) GetUserAccessProfile(userID string) (*models.UserDocumentAccessProfile, error) {
	s.userID = userID
	return s.profile, nil
}
func (s *fakeUserAccessManagementStore) ReplaceUserAccessProfileWithOutbox(userID string, systemRules []models.UserSystemPermissionRule, docRules []models.UserDocumentPermissionRule, effects []models.OutboxEvent) error {
	s.userID, s.systemRules, s.docRules, s.effects = userID, systemRules, docRules, effects
	return nil
}

type fakeDepartmentManagementStore struct {
	items           []models.Department
	method          string
	id              uuid.UUID
	name            string
	nomenclatureIDs []string
	effects         []models.OutboxEvent
}

func (s *fakeDepartmentManagementStore) GetAll() ([]models.Department, error) { return s.items, nil }
func (s *fakeDepartmentManagementStore) CreateWithOutbox(name string, nomenclatureIDs []string, effects []models.OutboxEvent) (*models.Department, error) {
	s.method, s.name = "create", name
	s.nomenclatureIDs, s.effects = append([]string(nil), nomenclatureIDs...), append([]models.OutboxEvent(nil), effects...)
	return &models.Department{ID: uuid.New(), Name: name, NomenclatureIDs: nomenclatureIDs}, nil
}
func (s *fakeDepartmentManagementStore) UpdateWithOutbox(id uuid.UUID, name string, nomenclatureIDs []string, effects []models.OutboxEvent) (*models.Department, error) {
	s.method, s.id, s.name = "update", id, name
	s.nomenclatureIDs, s.effects = append([]string(nil), nomenclatureIDs...), append([]models.OutboxEvent(nil), effects...)
	return &models.Department{ID: id, Name: name, NomenclatureIDs: nomenclatureIDs}, nil
}
func (s *fakeDepartmentManagementStore) DeleteWithOutbox(id uuid.UUID, effects []models.OutboxEvent) error {
	s.method, s.id = "delete", id
	s.effects = append([]models.OutboxEvent(nil), effects...)
	return nil
}

func TestUserAccessAPIReplacesProfileWithAtomicAudit(t *testing.T) {
	api, users, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
	access := &fakeUserAccessManagementStore{}
	api.userAccess = access
	targetID := users.users[0].ID
	request := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+targetID.String()+"/access-profile", strings.NewReader(`{"userId":"`+uuid.NewString()+`","systemPermissions":[{"permission":"references","isAllowed":true},{"permission":"full_reports","isAllowed":true}],"permissions":[{"kindCode":"incoming_letter","action":"register","isAllowed":true}]}`))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()

	api.Handler().ServeHTTP(response, request)

	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	assert.Equal(t, targetID.String(), access.userID)
	require.Len(t, access.effects, 1)
	assert.Equal(t, models.OutboxEventAudit, access.effects[0].EventType)
}

func TestUserAccessAPIRejectsInvalidPermissionsBeforePersistence(t *testing.T) {
	for _, tc := range []struct{ kind, action string }{
		{"incoming_letter", "read"}, {"incoming_letter", "create"}, {"incoming_letter", "update"}, {"incoming_letter", "assign"}, {"incoming_letter", "upload"}, {"incoming_letter", "link"}, {"incoming_letter", "view_journal"}, {"incoming_letter", "delete"}, {"incoming_letter", "acknowledge"}, {"incoming", "read"}, {"outgoing", "read"},
	} {
		t.Run(tc.kind+"/"+tc.action, func(t *testing.T) {
			api, users, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
			access := &fakeUserAccessManagementStore{}
			api.userAccess = access
			request := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+users.users[0].ID.String()+"/access-profile", strings.NewReader(`{"permissions":[{"kindCode":"`+tc.kind+`","action":"`+tc.action+`","isAllowed":true}]}`))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			api.Handler().ServeHTTP(response, request)
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Empty(t, access.userID)
		})
	}
}

func TestDepartmentLookupAPIRequiresSessionAndReturnsTypedItems(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
	departmentID := uuid.New()
	api.departments = &fakeDepartmentManagementStore{items: []models.Department{{ID: departmentID, Name: "Legal"}}}

	unauthorized := httptest.NewRecorder()
	api.Handler().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/v1/departments", nil))
	assert.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/departments", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Contains(t, response.Body.String(), departmentID.String())
	assert.Contains(t, response.Body.String(), `"name":"Legal"`)
}

func TestDepartmentMutationAPIAllowsAdminAndPassesAuditPayload(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
	store := &fakeDepartmentManagementStore{}
	api.departments = store
	actor := api.authUsers.(*fakeAuthUsers).user.ID
	assertAudit := func(action, details string) {
		t.Helper()
		require.Len(t, store.effects, 1)
		assert.Equal(t, models.OutboxEventAudit, store.effects[0].EventType)
		var payload models.CreateAdminAuditLogRequest
		require.NoError(t, json.Unmarshal([]byte(store.effects[0].Payload), &payload))
		assert.Equal(t, models.CreateAdminAuditLogRequest{UserID: actor, UserName: "Admin User", Action: action, Details: details}, payload)
	}
	nomenclatureID := uuid.NewString()

	create := httptest.NewRequest(http.MethodPost, "/api/v1/departments", strings.NewReader(`{"name":"Legal","nomenclatureIds":["`+nomenclatureID+`"]}`))
	create.Header.Set("Authorization", "Bearer "+token)
	createResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(createResponse, create)
	require.Equal(t, http.StatusCreated, createResponse.Code, createResponse.Body.String())
	assert.Equal(t, "create", store.method)
	assert.Equal(t, "Legal", store.name)
	assert.Equal(t, []string{nomenclatureID}, store.nomenclatureIDs)
	assertAudit("DEPT_CREATE", "Создано подразделение «Legal»")

	departmentID := uuid.New()
	update := httptest.NewRequest(http.MethodPatch, "/api/v1/departments/"+departmentID.String(), strings.NewReader(`{"name":"Compliance","nomenclatureIds":[]}`))
	update.Header.Set("Authorization", "Bearer "+token)
	updateResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(updateResponse, update)
	require.Equal(t, http.StatusOK, updateResponse.Code, updateResponse.Body.String())
	assert.Equal(t, "update", store.method)
	assert.Equal(t, departmentID, store.id)
	assert.Equal(t, "Compliance", store.name)
	assertAudit("DEPT_UPDATE", "Обновлено подразделение «Compliance»")

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/departments/"+departmentID.String(), nil)
	deleteRequest.Header.Set("Authorization", "Bearer "+token)
	deleteResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(deleteResponse, deleteRequest)
	require.Equal(t, http.StatusNoContent, deleteResponse.Code, deleteResponse.Body.String())
	assert.Equal(t, "delete", store.method)
	assert.Equal(t, departmentID, store.id)
	assertAudit("DEPT_DELETE", "Удалено подразделение (ID: "+departmentID.String()+")")
}

func TestDepartmentMutationAPIRejectsNonAdmin(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, nil)
	store := &fakeDepartmentManagementStore{}
	api.departments = store
	const body = `{"name":"Legal","nomenclatureIds":[]}`
	departments := "/api/v1/departments"
	item := departments + "/" + uuid.NewString()
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, departments, body},
		{http.MethodPatch, item, body},
		{http.MethodDelete, item, ""},
	} {
		t.Run(tc.method, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			api.Handler().ServeHTTP(response, request)
			assert.Equal(t, http.StatusForbidden, response.Code)
			assert.Empty(t, store.method)
			assert.Empty(t, store.effects)
		})
	}
}

func TestCurrentAccessSummaryUsesBearerPrincipalOnServer(t *testing.T) {
	api, _, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
	api.userAccess = &fakeUserAccessManagementStore{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/access/current", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()

	api.Handler().ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Contains(t, response.Body.String(), `"settings":true`)
	assert.Contains(t, response.Body.String(), `"incoming":true`)
	assert.Contains(t, response.Body.String(), `"systemPermissions":["admin"]`)
}

func TestUserAccessRejectsRemovedSystemPermissions(t *testing.T) {
	for _, permission := range []string{"reports", "stats_documents", "stats_assignments", "stats_system"} {
		api, users, token := authenticatedUserAPI(t, []string{models.SystemPermissionAdmin})
		access := &fakeUserAccessManagementStore{}
		api.userAccess = access
		request := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+users.users[0].ID.String()+"/access-profile", strings.NewReader(`{"systemPermissions":[{"permission":"`+permission+`","isAllowed":true}]}`))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.Empty(t, access.userID)
	}
}

func (s *fakeUserAccessManagementStore) SectionCounts(string) (map[string]int, bool, error) {
	return nil, false, nil
}
