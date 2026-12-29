package outbox

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/effects"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestTwoWorkersClaimIndependentlyIntegration(t *testing.T) {
	pool := integrationdb.Open(t)
	otherPool, err := sql.Open("postgres", os.Getenv("DOCFLOW_INTEGRATION_DSN"))
	require.NoError(t, err)
	defer otherPool.Close()
	pool.SetMaxOpenConns(1)
	otherPool.SetMaxOpenConns(1)
	firstDB, secondDB := database.Wrap(pool), database.Wrap(otherPool)
	firstQueue, secondQueue := repository.NewOutboxRepository(firstDB), repository.NewOutboxRepository(secondDB)
	actor := uuid.New()
	_, err = pool.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic)
		VALUES ($1, 'worker-actor', 'hash', 'Worker', 'Actor', TRUE)`, actor)
	require.NoError(t, err)
	for _, action := range []string{"FIRST", "SECOND"} {
		event, err := effects.NewAdminAuditOutboxEvent(action, models.CreateAdminAuditLogRequest{UserID: actor, UserName: "Worker Actor", Action: action})
		require.NoError(t, err)
		require.NoError(t, firstQueue.Enqueue(event))
	}
	_, err = pool.Exec(`UPDATE event_outbox SET created_at = CURRENT_TIMESTAMP - interval '1 minute' WHERE deduplication_key = 'FIRST'`)
	require.NoError(t, err)

	options := DefaultOptions()
	options.BatchSize = 1
	first, err := NewWorkerWithOptions(firstQueue, nil, nil, repository.NewAdminAuditLogRepository(firstDB), options)
	require.NoError(t, err)
	second, err := NewWorkerWithOptions(secondQueue, nil, nil, repository.NewAdminAuditLogRepository(secondDB), options)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	firstDelivered := make(chan string, 1)
	resume := make(chan struct{})
	first.OnAccessChanged = func(event models.CreateAdminAuditLogRequest) {
		firstDelivered <- event.Action
		select {
		case <-resume:
		case <-ctx.Done():
		}
	}
	secondDelivered := make(chan string, 2)
	resumeSecond := make(chan struct{})
	second.OnAccessChanged = func(event models.CreateAdminAuditLogRequest) {
		secondDelivered <- event.Action
		if event.Action == "FIRST" {
			select {
			case <-resumeSecond:
			case <-ctx.Done():
			}
		}
	}
	firstResult := make(chan error, 1)
	go func() { firstResult <- first.ProcessOnceContext(ctx) }()
	select {
	case action := <-firstDelivered:
		require.Equal(t, "FIRST", action)
	case err := <-firstResult:
		t.Fatalf("first worker exited before delivery: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	require.NoError(t, second.ProcessOnceContext(ctx))
	select {
	case action := <-secondDelivered:
		require.Equal(t, "SECOND", action)
	default:
		t.Fatal("second worker did not deliver its own task")
	}
	stats, err := secondQueue.Stats()
	require.NoError(t, err)
	require.EqualValues(t, 1, stats.Processing)
	require.EqualValues(t, 1, stats.Processed)

	require.NoError(t, secondQueue.ReleaseStaleClaims(t.Context(), time.Now().Add(time.Hour)))
	secondResult := make(chan error, 1)
	deliveryCtx, stopDelivery := context.WithCancel(ctx)
	defer stopDelivery()
	go func() { secondResult <- second.ProcessOnceContext(deliveryCtx) }()
	select {
	case action := <-secondDelivered:
		require.Equal(t, "FIRST", action)
	case err := <-secondResult:
		t.Fatalf("second worker exited before delivery: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(resume)
	select {
	case err := <-firstResult:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	stats, err = firstQueue.Stats()
	require.NoError(t, err)
	require.EqualValues(t, 1, stats.Processing, "the stale worker must not finish the new claim")
	require.EqualValues(t, 1, stats.Processed)
	// The consumer has committed. Shutdown must still allow acknowledgement.
	stopDelivery()
	close(resumeSecond)
	select {
	case err := <-secondResult:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	for key, attempts := range map[string]int{"FIRST": 2, "SECOND": 1} {
		var actualAttempts, auditCount int
		var processed bool
		require.NoError(t, pool.QueryRow(`SELECT attempts, processed_at IS NOT NULL FROM event_outbox WHERE deduplication_key=$1`, key).Scan(&actualAttempts, &processed))
		require.Equal(t, attempts, actualAttempts)
		require.True(t, processed)
		require.NoError(t, pool.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE outbox_deduplication_key=$1`, key).Scan(&auditCount))
		require.Equal(t, 1, auditCount)
	}
}
