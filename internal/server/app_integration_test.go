package server

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestServerProcessesOutboxWithoutWailsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	cfg := validConfig()
	cfg.Server.ListenAddress = "127.0.0.1:0"
	application, err := newWithDependencies(cfg, dependencies{
		connectDatabase: func(config.DatabaseConfig) (*database.DB, error) { return db, nil },
	})
	require.NoError(t, err)
	defer application.Close()

	userID := uuid.New()
	_, err = db.Exec(`INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic, is_active)
		VALUES ($1, $2, 'integration-hash', 'Server', 'Integration', TRUE, TRUE)`, userID, "server_"+uuid.NewString())
	require.NoError(t, err)
	payload, err := json.Marshal(models.CreateAdminAuditLogRequest{
		UserID: userID, UserName: "Server Integration", Action: "SERVER_OUTBOX_INTEGRATION", Details: "processed without Wails",
	})
	require.NoError(t, err)
	require.NoError(t, repository.NewOutboxRepository(db).Enqueue(models.OutboxEvent{
		EventType: models.OutboxEventAudit, DeduplicationKey: "server-integration:" + uuid.NewString(), Payload: string(payload),
	}))

	runContext, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	defer func() {
		cancel()
		select {
		case err := <-runDone:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Error("server did not stop after context cancellation")
		}
	}()
	go func() { runDone <- application.Run(runContext) }()
	require.Eventually(t, func() bool {
		var count int
		err := db.QueryRow(`SELECT COUNT(*) FROM admin_audit_log WHERE action = 'SERVER_OUTBOX_INTEGRATION'`).Scan(&count)
		return err == nil && count == 1
	}, 5*time.Second, 25*time.Millisecond)
}
