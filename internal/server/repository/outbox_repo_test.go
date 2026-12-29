package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

func TestOutboxRepositoryEnqueueTx(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	mock.ExpectBegin()
	tx, err := db.Begin()
	require.NoError(t, err)
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs("user_event", "ack:1:confirmed:2", `{"version":1}`).WillReturnResult(sqlmock.NewResult(1, 1))
	require.NoError(t, repo.EnqueueTx(tx, models.OutboxEvent{EventType: "user_event", DeduplicationKey: "ack:1:confirmed:2", Payload: `{"version":1}`}))
	mock.ExpectCommit()
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryEnqueueTxRejectsMismatchedDuplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	mock.ExpectBegin()
	tx, err := db.Begin()
	require.NoError(t, err)
	mock.ExpectExec(`INSERT INTO event_outbox`).
		WithArgs(models.OutboxEventAudit, "duplicate-key", `{"action":"new"}`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err = repo.EnqueueTx(tx, models.OutboxEvent{
		EventType:        models.OutboxEventAudit,
		DeduplicationKey: "duplicate-key",
		Payload:          `{"action":"new"}`,
	})
	require.ErrorIs(t, err, ErrOutboxDeduplicationConflict)
	require.True(t, errors.Is(err, ErrOutboxDeduplicationConflict))
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestEnqueueOutboxEffectsRequiresConfiguredOutbox(t *testing.T) {
	err := enqueueOutboxEffects(nil, nil, []models.OutboxEvent{{
		EventType:        models.OutboxEventJournal,
		DeduplicationKey: "required-effect",
		Payload:          `{}`,
	}})
	require.ErrorIs(t, err, ErrOutboxNotConfigured)
	require.NoError(t, enqueueOutboxEffects(nil, nil, nil))
}

func TestOutboxRepositoryClaimPending(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	id := uuid.New()
	mock.ExpectBegin()
	mock.ExpectQuery(`WITH due AS \(.*FOR UPDATE SKIP LOCKED.*UPDATE event_outbox`).
		WithArgs(10).
		WillReturnRows(sqlmock.NewRows([]string{"id", "event_type", "deduplication_key", "payload", "attempts", "processing_started_at"}).
			AddRow(id, models.OutboxEventUserEvent, "key", `{"request":{}}`, 1, time.Now()))
	mock.ExpectCommit()

	events, err := repo.ClaimPending(t.Context(), 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, id, events[0].ID)
	require.Equal(t, 1, events[0].Attempts)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryMarkFailedAndRequeue(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	id := uuid.New()
	claim := models.OutboxEvent{ID: id, Attempts: 10, ClaimedAt: time.Now()}
	mock.ExpectExec(`UPDATE event_outbox.*failed_at = CASE`).
		WithArgs(id, 10, 10, 3600.0, "unavailable", claim.ClaimedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	updated, err := repo.MarkFailed(t.Context(), claim, time.Hour, 10, "unavailable")
	require.NoError(t, err)
	require.True(t, updated)
	mock.ExpectExec(`UPDATE event_outbox.*failed_at = NULL`).WithArgs(id).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.Requeue(id))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	mock.ExpectQuery(`SELECT\s+COUNT\(\*\) FILTER`).
		WillReturnRows(sqlmock.NewRows([]string{"pending", "processing", "failed", "processed"}).AddRow(2, 1, 3, 4))
	stats, err := repo.Stats()
	require.NoError(t, err)
	require.Equal(t, models.OutboxStats{Pending: 2, Processing: 1, Failed: 3, Processed: 4}, stats)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryQueueStatsExcludesProcessedCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	mock.ExpectQuery(`FROM event_outbox\s+WHERE processed_at IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"pending", "processing", "failed"}).AddRow(2, 1, 3))
	stats, err := repo.QueueStats(t.Context())
	require.NoError(t, err)
	require.Equal(t, models.OutboxStats{Pending: 2, Processing: 1, Failed: 3}, stats)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryDeleteProcessedBeforeUsesBoundaryAndBatchLimit(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	cutoff := time.Date(2026, time.August, 5, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec(`WITH expired AS \(.*processed_at < \$1.*FOR UPDATE SKIP LOCKED.*LIMIT \$2.*DELETE FROM event_outbox`).
		WithArgs(cutoff, 1000).
		WillReturnResult(sqlmock.NewResult(0, 37))

	deleted, err := repo.DeleteProcessedBefore(context.Background(), cutoff, 1000)
	require.NoError(t, err)
	require.Equal(t, int64(37), deleted)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryDeleteProcessedBeforeRejectsEmptyBatch(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	deleted, err := repo.DeleteProcessedBefore(context.Background(), time.Now(), 0)
	require.NoError(t, err)
	require.Zero(t, deleted)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryRequiredAuditStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	mock.ExpectQuery(`FROM event_outbox\s+WHERE event_type IN`).
		WithArgs(models.OutboxEventJournal, models.OutboxEventAudit).
		WillReturnRows(sqlmock.NewRows([]string{"pending", "processing", "failed"}).AddRow(2, 1, 3))
	stats, err := repo.RequiredAuditStats(t.Context())
	require.NoError(t, err)
	require.Equal(t, models.RequiredAuditStats{Pending: 2, Processing: 1, Failed: 3}, stats)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepositoryGetFailed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutboxRepository(database.Wrap(db))
	id, now := uuid.New(), time.Now()
	mock.ExpectQuery(`FROM event_outbox WHERE failed_at IS NOT NULL`).WithArgs(50).
		WillReturnRows(sqlmock.NewRows([]string{"id", "event_type", "attempts", "last_error", "failed_at"}).
			AddRow(id, models.OutboxEventAudit, 10, "storage unavailable", now))
	events, err := repo.GetFailed(0)
	require.NoError(t, err)
	require.Equal(t, []models.FailedOutboxEvent{{ID: id, EventType: models.OutboxEventAudit, Attempts: 10, LastError: "storage unavailable", FailedAt: now}}, events)
	require.NoError(t, mock.ExpectationsWereMet())
}
