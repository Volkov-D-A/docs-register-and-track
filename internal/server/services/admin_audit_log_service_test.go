package services

import (
	"math"
	"net/http"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/mocks"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAdminAuditLogStore struct{}

func (s *stubAdminAuditLogStore) GetAll(limit, offset int) ([]models.AdminAuditLog, int, error) {
	return nil, 0, nil
}

func setupAdminAuditLogServiceWithRoles(t *testing.T, roles []string) *AdminAuditLogService {
	t.Helper()
	userRepo := mocks.NewUserStore(t)
	auth := newDocumentPrincipalStub(userRepo)
	auth.systemPermissions = roles

	user := &models.User{
		ID:    uuid.New(),
		Login: "multi_audit_" + uuid.New().String(),

		IsActive: true,
	}
	auth.currentUserID = user.ID
	userRepo.On("GetByID", user.ID).Return(user, nil).Maybe()

	return NewAdminAuditLogService(&stubAdminAuditLogStore{}, auth)
}

func TestAdminAuditLogService_GetAll_RequiresAdminRole(t *testing.T) {
	svc := setupAdminAuditLogServiceWithRoles(t, []string{"admin", "clerk"})

	result, err := svc.GetAll(1, 10)
	require.NoError(t, err)
	assert.NotNil(t, result)
}

func TestAdminAuditLogService_GetAll_ForbiddenWithoutAdminRole(t *testing.T) {
	svc := setupAdminAuditLogServiceWithRoles(t, []string{"clerk"})

	result, err := svc.GetAll(1, 10)
	require.Error(t, err)
	assert.Equal(t, models.ErrForbidden, err)
	assert.Nil(t, result)
}

func TestAdminAuditLogServicePageLimit(t *testing.T) {
	service := setupAdminAuditLogServiceWithRoles(t, []string{models.SystemPermissionAdmin})
	result, err := service.GetAll(10_000, 100)
	require.NoError(t, err)
	require.Equal(t, 10_000, result.Page)

	service.repo = nil
	for _, page := range []int{10_001, math.MaxInt} {
		result, err := service.GetAll(page, 100)
		require.Nil(t, result)
		appErr, ok := models.AsAppError(err)
		require.True(t, ok)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode())
	}
}
