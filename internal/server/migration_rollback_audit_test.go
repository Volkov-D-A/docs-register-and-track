package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func assertRollbackAudit(t *testing.T, directory string, actor uuid.UUID, reference, outcome string) {
	t.Helper()
	file, err := os.Open(filepath.Join(directory, rollbackAuditFilename))
	require.NoError(t, err)
	defer file.Close()
	decoder := json.NewDecoder(file)
	var request, result rollbackAuditEntry
	require.NoError(t, decoder.Decode(&request))
	require.NoError(t, decoder.Decode(&result))
	require.ErrorIs(t, decoder.Decode(new(rollbackAuditEntry)), io.EOF)
	require.NotEqual(t, uuid.Nil, request.OperationID)
	require.Equal(t, "requested", request.Outcome)
	require.Equal(t, outcome, result.Outcome)
	for _, entry := range []rollbackAuditEntry{request, result} {
		require.Equal(t, request.OperationID, entry.OperationID)
		require.Equal(t, actor, entry.AdministratorID)
		require.Equal(t, reference, entry.BackupReference)
		require.False(t, entry.RecordedAt.IsZero())
	}
}

func rollbackAuditRequest() *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/migrations/rollback", strings.NewReader(
		`{"backupCompleted":true,"backupReference":"backup-42","acknowledgedDataLoss":true,"confirmation":"ОТКАТ МИГРАЦИИ"}`))
	req.SetBasicAuth("admin", "Passw0rd!")
	return req
}

func TestMigrationRollbackRequiresAuditBeforeSchemaChange(t *testing.T) {
	api, migrations, lifecycle, _ := testManagementAPI(t)
	api.cfg.Backup.Directory = filepath.Join(t.TempDir(), "missing")
	res := httptest.NewRecorder()
	api.Handler().ServeHTTP(res, rollbackAuditRequest())
	require.Equal(t, http.StatusInternalServerError, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "migration_rollback_audit_failed")
	require.Zero(t, migrations.rollbackCalls)
	require.Equal(t, []bool{false}, lifecycle.complete)
}

func TestMigrationRollbackAuditsFailedResult(t *testing.T) {
	api, migrations, _, _ := testManagementAPI(t)
	migrations.rollbackErr = errors.New("migration failed")
	res := httptest.NewRecorder()
	api.Handler().ServeHTTP(res, rollbackAuditRequest())
	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	assertRollbackAudit(t, api.cfg.Backup.Directory, api.users.(fakeAdminUsers).user.ID, "backup-42", "failed")
}

func TestMigrationRollbackAuditSurvivesBaselineIntegration(t *testing.T) {
	db := database.Wrap(integrationdb.Open(t))
	var auditTableExists bool
	require.NoError(t, db.QueryRow(`SELECT to_regclass('public.admin_audit_log') IS NOT NULL`).Scan(&auditTableExists))
	require.True(t, auditTableExists)

	hash, err := security.HashPassword("Passw0rd!")
	require.NoError(t, err)
	actor := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id,login,password_hash,last_name,first_name,no_patronymic,password_change_required)
		VALUES($1,'admin',$2,'Test','Admin',true,false)`, actor, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'admin')`, actor)
	require.NoError(t, err)

	cfg := validConfig()
	cfg.Backup.Directory = t.TempDir()
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: cfg})
	res := httptest.NewRecorder()
	api.Handler().ServeHTTP(res, rollbackAuditRequest())
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.NoError(t, db.QueryRow(`SELECT to_regclass('public.admin_audit_log') IS NOT NULL`).Scan(&auditTableExists))
	require.False(t, auditTableExists)
	assertRollbackAudit(t, cfg.Backup.Directory, actor, "backup-42", "completed")
}
