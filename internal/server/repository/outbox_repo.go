package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

// ErrOutboxNotConfigured prevents an atomic business operation from silently
// succeeding without its required side effects.
var ErrOutboxNotConfigured = errors.New("outbox repository is not configured")

// ErrOutboxDeduplicationConflict indicates that a producer reused an
// idempotency key for a different event. Silently accepting such a collision
// would commit the business change without its required side effect.
var ErrOutboxDeduplicationConflict = errors.New("outbox deduplication key belongs to a different event")

// OutboxRepository persists side-effect requests in the same transaction as
// their business change. Delivery is implemented separately by a worker.
type OutboxRepository struct{ db *database.DB }

func NewOutboxRepository(db *database.DB) *OutboxRepository { return &OutboxRepository{db: db} }

// enqueueOutboxEffects enforces the atomic contract only when the caller has
// required effects. Operations without effects may pass nil; *WithOutbox
// methods must not silently lose requested effects.
func enqueueOutboxEffects(outbox *OutboxRepository, tx *sql.Tx, effects []models.OutboxEvent) error {
	if len(effects) == 0 {
		return nil
	}
	if outbox == nil {
		return ErrOutboxNotConfigured
	}
	for _, effect := range effects {
		if err := outbox.EnqueueTx(tx, effect); err != nil {
			return err
		}
	}
	return nil
}

// enqueueDocumentCreationJournalTx writes the journal request inside registration's transaction.
func enqueueDocumentCreationJournalTx(outbox *OutboxRepository, tx *sql.Tx, documentID, actorID uuid.UUID, key, action, detailsFormat, number string) error {
	if action == "" {
		return nil
	}
	payload := fmt.Sprintf(`{"documentId":"%s","userId":"%s","action":%q,"details":%q}`, documentID, actorID, action, fmt.Sprintf(detailsFormat, number))
	return enqueueOutboxEffects(outbox, tx, []models.OutboxEvent{{EventType: models.OutboxEventJournal, DeduplicationKey: key, Payload: payload}})
}

func (r *OutboxRepository) EnqueueTx(tx *sql.Tx, event models.OutboxEvent) error {
	if event.EventType == "" || event.DeduplicationKey == "" || event.Payload == "" {
		return fmt.Errorf("outbox event type, deduplication key and payload are required")
	}
	result, err := tx.Exec(`INSERT INTO event_outbox (event_type, deduplication_key, payload)
		VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (deduplication_key) DO UPDATE
		SET deduplication_key = EXCLUDED.deduplication_key
		WHERE event_outbox.event_type = EXCLUDED.event_type
		  AND event_outbox.payload = EXCLUDED.payload`,
		event.EventType, event.DeduplicationKey, event.Payload)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read outbox enqueue result: %w", err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("%w: %s", ErrOutboxDeduplicationConflict, event.DeduplicationKey)
	}
	return nil
}

func (r *OutboxRepository) Enqueue(event models.OutboxEvent) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := r.EnqueueTx(tx, event); err != nil {
		return err
	}
	return tx.Commit()
}

const claimOutboxQuery = `WITH due AS (
		SELECT id FROM event_outbox
		WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NULL AND available_at <= CURRENT_TIMESTAMP
		ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT $1
	)
	UPDATE event_outbox e SET processing_started_at = clock_timestamp(), attempts = attempts + 1
	FROM due WHERE e.id = due.id
	RETURNING e.id, e.event_type, e.deduplication_key, e.payload::text, e.attempts, e.processing_started_at`

// ClaimPending atomically reserves due events for one worker. SKIP LOCKED
// allows several application instances to process independent events safely.
func (r *OutboxRepository) ClaimPending(ctx context.Context, limit int) ([]models.OutboxEvent, error) {
	if limit < 1 {
		return []models.OutboxEvent{}, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, claimOutboxQuery, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]models.OutboxEvent, 0)
	for rows.Next() {
		var event models.OutboxEvent
		if err := rows.Scan(&event.ID, &event.EventType, &event.DeduplicationKey, &event.Payload, &event.Attempts, &event.ClaimedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return events, nil
}

func (r *OutboxRepository) MarkProcessed(ctx context.Context, event models.OutboxEvent) (bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE event_outbox SET processed_at = CURRENT_TIMESTAMP, processing_started_at = NULL, last_error = NULL
		WHERE id = $1 AND processing_started_at = $2 AND attempts = $3 AND processed_at IS NULL`,
		event.ID, event.ClaimedAt, event.Attempts)
	return outboxClaimUpdated(result, err)
}

// MarkFailed applies bounded exponential retry. At maxAttempts the task becomes
// terminal and is excluded from automatic claiming until Requeue is called.
func (r *OutboxRepository) MarkFailed(ctx context.Context, event models.OutboxEvent, delay time.Duration, maxAttempts int, message string) (bool, error) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	result, err := r.db.ExecContext(ctx, `UPDATE event_outbox
		SET processing_started_at = NULL, last_error = $5,
			failed_at = CASE WHEN $2 >= $3 THEN CURRENT_TIMESTAMP ELSE NULL END,
			available_at = CASE WHEN $2 >= $3 THEN available_at ELSE CURRENT_TIMESTAMP + ($4 * INTERVAL '1 second') END
		WHERE id = $1 AND processing_started_at = $6 AND attempts = $2 AND processed_at IS NULL`,
		event.ID, event.Attempts, maxAttempts, delay.Seconds(), message, event.ClaimedAt)
	return outboxClaimUpdated(result, err)
}

func outboxClaimUpdated(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	return updated == 1, err
}

// Requeue is the explicit administrative action for a terminal failure.
func (r *OutboxRepository) Requeue(id uuid.UUID) error {
	updated, err := outboxClaimUpdated(r.db.Exec(`UPDATE event_outbox
		SET processing_started_at = NULL, failed_at = NULL, last_error = NULL, attempts = 0, available_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND processed_at IS NULL AND failed_at IS NOT NULL`, id))
	if err != nil || updated {
		return err
	}
	var exists bool
	if err := r.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM event_outbox WHERE id=$1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return models.NewNotFound("задача очереди не найдена")
	}
	return models.NewConflict("задача больше не находится в состоянии окончательной ошибки")
}

func (r *OutboxRepository) Stats() (models.OutboxStats, error) {
	var stats models.OutboxStats
	err := r.db.QueryRow(`SELECT
		COUNT(*) FILTER (WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NULL),
		COUNT(*) FILTER (WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NOT NULL),
		COUNT(*) FILTER (WHERE failed_at IS NOT NULL),
		COUNT(*) FILTER (WHERE processed_at IS NOT NULL)
		FROM event_outbox`).Scan(&stats.Pending, &stats.Processing, &stats.Failed, &stats.Processed)
	return stats, err
}

// QueueStats is the hot-path operational view used by the worker. Processed
// rows are intentionally excluded so the five-second observation loop only
// scans the bounded active queue.
func (r *OutboxRepository) QueueStats(ctx context.Context) (models.OutboxStats, error) {
	var stats models.OutboxStats
	err := r.db.QueryRowContext(ctx, `SELECT
		COUNT(*) FILTER (WHERE failed_at IS NULL AND processing_started_at IS NULL),
		COUNT(*) FILTER (WHERE failed_at IS NULL AND processing_started_at IS NOT NULL),
		COUNT(*) FILTER (WHERE failed_at IS NOT NULL)
		FROM event_outbox
		WHERE processed_at IS NULL`).Scan(&stats.Pending, &stats.Processing, &stats.Failed)
	return stats, err
}

// DeleteProcessedBefore removes at most limit delivered events. SKIP LOCKED
// lets cleanup from several application instances make progress without
// waiting for one another. Events exactly on the retention boundary remain.
func (r *OutboxRepository) DeleteProcessedBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	if limit < 1 {
		return 0, nil
	}
	result, err := r.db.ExecContext(ctx, `WITH expired AS (
		SELECT id
		FROM event_outbox
		WHERE processed_at IS NOT NULL AND processed_at < $1
		ORDER BY processed_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT $2
	)
	DELETE FROM event_outbox e
	USING expired
	WHERE e.id = expired.id`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("delete processed outbox events: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read processed outbox cleanup result: %w", err)
	}
	return deleted, nil
}

func (r *OutboxRepository) RequiredAuditStats(ctx context.Context) (models.RequiredAuditStats, error) {
	var stats models.RequiredAuditStats
	err := r.db.QueryRowContext(ctx, `SELECT
		COUNT(*) FILTER (WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NULL),
		COUNT(*) FILTER (WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NOT NULL),
		COUNT(*) FILTER (WHERE failed_at IS NOT NULL)
		FROM event_outbox
		WHERE event_type IN ($1, $2)
		  AND (processed_at IS NULL OR failed_at IS NOT NULL)`, models.OutboxEventJournal, models.OutboxEventAudit).
		Scan(&stats.Pending, &stats.Processing, &stats.Failed)
	return stats, err
}

func (r *OutboxRepository) GetFailed(limit int) ([]models.FailedOutboxEvent, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.Query(`SELECT id, event_type, attempts, COALESCE(last_error, ''), failed_at
		FROM event_outbox WHERE failed_at IS NOT NULL ORDER BY failed_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]models.FailedOutboxEvent, 0)
	for rows.Next() {
		var event models.FailedOutboxEvent
		if err := rows.Scan(&event.ID, &event.EventType, &event.Attempts, &event.LastError, &event.FailedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

// ReleaseStaleClaims makes events retryable after a process crash.
func (r *OutboxRepository) ReleaseStaleClaims(ctx context.Context, before time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE event_outbox SET processing_started_at = NULL
		WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at < $1`, before)
	return err
}
