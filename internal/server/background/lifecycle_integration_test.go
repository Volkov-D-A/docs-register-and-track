package background

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/outbox"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestLifecycleProcessesOutboxAfterMigrationIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	require.NoError(t, db.RollbackMigration(database.DefaultMigrationsPath))

	outboxRepo := repository.NewOutboxRepository(db)
	auditRepo := repository.NewAdminAuditLogRepository(db)
	worker := outbox.NewWorker(outboxRepo, nil, nil, auditRepo)
	lifecycle := NewLifecycle(func() (*dto.MigrationStatus, error) { return db.GetMigrationStatus(database.DefaultMigrationsPath) }, worker, nil)
	lifecycle.SetApplicationContext(context.Background())
	lifecycle.ReconcileSchema()
	require.Error(t, lifecycle.CheckReady())

	require.NoError(t, db.RunMigrations(database.DefaultMigrationsPath))
	userID := uuid.New()
	_, err := db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active)
		VALUES ($1, $2, 'integration-hash', 'Lifecycle', 'Integration', TRUE, TRUE)`, userID, "lifecycle_"+uuid.NewString())
	require.NoError(t, err)

	payload, err := json.Marshal(models.CreateAdminAuditLogRequest{
		UserID:   userID,
		UserName: "Lifecycle Integration",
		Action:   "LIFECYCLE_INTEGRATION",
		Details:  "worker started after migration without application restart",
	})
	require.NoError(t, err)
	key := "lifecycle-integration:" + uuid.NewString()
	require.NoError(t, outboxRepo.Enqueue(models.OutboxEvent{
		EventType:        models.OutboxEventAudit,
		DeduplicationKey: key,
		Payload:          string(payload),
	}))

	lifecycle.ReconcileSchema()
	require.Eventually(t, func() bool {
		var processed int
		err := db.QueryRow(`SELECT COUNT(*) FROM event_outbox WHERE deduplication_key=$1 AND processed_at IS NOT NULL`, key).Scan(&processed)
		return err == nil && processed == 1
	}, 5*time.Second, 25*time.Millisecond)

	var actor uuid.UUID
	var name, action, details string
	require.NoError(t, db.QueryRow(`SELECT user_id,user_name,action,details FROM admin_audit_log WHERE outbox_deduplication_key=$1`, key).Scan(&actor, &name, &action, &details))
	require.Equal(t, userID, actor)
	require.Equal(t, "Lifecycle Integration", name)
	require.Equal(t, "LIFECYCLE_INTEGRATION", action)
	require.Equal(t, "worker started after migration without application restart", details)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE outbox_deduplication_key=$1`, key).Scan(&count))
	require.Equal(t, 1, count)

	stopContext, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, lifecycle.Stop(stopContext))
}
