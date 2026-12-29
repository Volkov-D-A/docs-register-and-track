package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/liveevents"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/observability"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
)

type userEventPayload struct {
	Request models.CreateUserEventRequest `json:"request"`
}

type Worker struct {
	// OnUserEvent is configured before Run and called after durable delivery.
	OnUserEvent func(string)
	// OnDocumentChanged runs only after durable journal delivery.
	OnDocumentChanged func(liveevents.Change)
	// OnAccessChanged preserves invalidation for administrative capability changes.
	OnAccessChanged   func(models.CreateAdminAuditLogRequest)
	outbox            *repository.OutboxRepository
	events            *repository.UserEventRepository
	journal           *repository.JournalRepository
	audit             *repository.AdminAuditLogRepository
	lastRequiredAudit models.RequiredAuditStats
	metrics           *observability.Registry
	now               func() time.Time
	options           Options
}

const (
	maxAttempts       = 10
	maxRetryDelay     = time.Hour
	queueAlertSize    = 100
	cleanupBatchSize  = 1000
	cleanupMaxBatches = 10
)

type Options struct {
	PollingInterval    time.Duration
	BatchSize          int
	StaleClaimTimeout  time.Duration
	ConsumerTimeout    time.Duration
	ProcessedRetention time.Duration
	CleanupInterval    time.Duration
}

func DefaultOptions() Options {
	return Options{
		PollingInterval:    5 * time.Second,
		BatchSize:          50,
		StaleClaimTimeout:  5 * time.Minute,
		ConsumerTimeout:    30 * time.Second,
		ProcessedRetention: 90 * 24 * time.Hour,
		CleanupInterval:    time.Hour,
	}
}

func (o Options) WithDefaults() Options {
	defaults := DefaultOptions()
	if o.PollingInterval == 0 {
		o.PollingInterval = defaults.PollingInterval
	}
	if o.BatchSize == 0 {
		o.BatchSize = defaults.BatchSize
	}
	if o.StaleClaimTimeout == 0 {
		o.StaleClaimTimeout = defaults.StaleClaimTimeout
	}
	if o.ConsumerTimeout == 0 {
		o.ConsumerTimeout = defaults.ConsumerTimeout
	}
	if o.ProcessedRetention == 0 {
		o.ProcessedRetention = defaults.ProcessedRetention
	}
	if o.CleanupInterval == 0 {
		o.CleanupInterval = defaults.CleanupInterval
	}
	return o
}

func (o Options) Validate() error {
	if o.PollingInterval < time.Second || o.PollingInterval > time.Minute {
		return fmt.Errorf("outbox polling interval must be between 1s and 1m")
	}
	if o.BatchSize < 1 || o.BatchSize > 1000 {
		return fmt.Errorf("outbox batch size must be between 1 and 1000")
	}
	if o.StaleClaimTimeout < time.Minute || o.StaleClaimTimeout > time.Hour {
		return fmt.Errorf("outbox stale claim timeout must be between 1m and 1h")
	}
	if o.ConsumerTimeout < time.Second || o.ConsumerTimeout > 10*time.Minute {
		return fmt.Errorf("outbox consumer timeout must be between 1s and 10m")
	}
	if o.ProcessedRetention < 24*time.Hour || o.ProcessedRetention > 365*24*time.Hour {
		return fmt.Errorf("outbox processed retention must be between 1 and 365 days")
	}
	if o.CleanupInterval < time.Minute || o.CleanupInterval > 24*time.Hour {
		return fmt.Errorf("outbox cleanup interval must be between 1m and 24h")
	}
	return nil
}

func NewWorker(outbox *repository.OutboxRepository, events *repository.UserEventRepository, journal *repository.JournalRepository, audit *repository.AdminAuditLogRepository) *Worker {
	worker, err := NewWorkerWithOptions(outbox, events, journal, audit, DefaultOptions())
	if err != nil {
		panic(err)
	}
	return worker
}

func NewWorkerWithOptions(outbox *repository.OutboxRepository, events *repository.UserEventRepository, journal *repository.JournalRepository, audit *repository.AdminAuditLogRepository, options Options) (*Worker, error) {
	options = options.WithDefaults()
	if err := options.Validate(); err != nil {
		return nil, err
	}
	if outbox == nil {
		return nil, fmt.Errorf("outbox repository is required")
	}
	return &Worker{outbox: outbox, events: events, journal: journal, audit: audit, now: time.Now, options: options}, nil
}

func (w *Worker) SetMetrics(metrics *observability.Registry) { w.metrics = metrics }

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.options.PollingInterval)
	defer ticker.Stop()
	cleanupTicker := time.NewTicker(w.options.CleanupInterval)
	defer cleanupTicker.Stop()
	cleanupDue := true
	for ctx.Err() == nil {
		if cleanupDue {
			w.cleanupProcessed(ctx)
			cleanupDue = false
		}
		// A crashed process can leave a claimed task behind. Reaping on every
		// polling iteration, rather than just at startup, also recovers claims
		// from a stalled concurrent worker.
		if err := w.outbox.ReleaseStaleClaims(ctx, time.Now().Add(-w.options.StaleClaimTimeout)); err != nil && ctx.Err() == nil {
			slog.Warn("failed to release stale outbox claims", "error", err)
		}
		if err := w.ProcessOnceContext(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("outbox processing failed", "error", err)
		}
		if ctx.Err() != nil {
			return
		}
		w.observeRequiredAudit(ctx)
		w.observeQueue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-cleanupTicker.C:
			cleanupDue = true
		}
	}
}

func (w *Worker) cleanupProcessed(ctx context.Context) {
	cutoff := w.now().Add(-w.options.ProcessedRetention)
	var total int64
	for range cleanupMaxBatches {
		deleted, err := w.outbox.DeleteProcessedBefore(ctx, cutoff, cleanupBatchSize)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("failed to clean processed outbox events", "error", err)
			}
			return
		}
		total += deleted
		if deleted < cleanupBatchSize {
			break
		}
	}
	if total > 0 {
		slog.Info("cleaned processed outbox events", "deleted", total, "retention_days", int(w.options.ProcessedRetention/(24*time.Hour)))
	}
}

func (w *Worker) observeQueue(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	stats, err := w.outbox.QueueStats(ctx)
	if err != nil {
		slog.Warn("failed to read outbox queue state", "error", err)
		return
	}
	if stats.Failed > 0 {
		slog.Error("outbox has terminal failures", "failed", stats.Failed, "pending", stats.Pending, "processing", stats.Processing)
	}
	if stats.Pending >= queueAlertSize {
		slog.Warn("outbox queue exceeds alert threshold", "pending", stats.Pending, "threshold", queueAlertSize)
	}

}

// observeRequiredAudit emits a state-change alert for effects that represent
// business and administrative audit. Keeping the previous state avoids a log
// message every polling interval while still making a restart visible.
func (w *Worker) observeRequiredAudit(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	stats, err := w.outbox.RequiredAuditStats(ctx)
	if err != nil {
		slog.Warn("failed to read required outbox audit state", "error", err)
		return
	}
	if stats == w.lastRequiredAudit {
		return
	}
	if stats.Failed > 0 {
		slog.Error("required outbox audit events have terminal failures", "pending", stats.Pending, "processing", stats.Processing, "failed", stats.Failed)
	} else if stats.Pending+stats.Processing > 0 {
		slog.Warn("required outbox audit events await delivery", "pending", stats.Pending, "processing", stats.Processing)
	}
	w.lastRequiredAudit = stats
}

func (w *Worker) ProcessOnce() error {
	return w.ProcessOnceContext(context.Background())
}

// ProcessOnceContext delivers up to BatchSize events, claiming each only
// when it is ready to run.
func (w *Worker) ProcessOnceContext(ctx context.Context) error {
	for range w.options.BatchSize {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		events, err := w.outbox.ClaimPending(ctx, 1)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			break
		}
		event := events[0]
		if err := w.process(ctx, event); err != nil {
			// Shutdown is not a consumer failure. Stale-claim recovery will retry.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			updated, markErr := w.outbox.MarkFailed(ctx, event, retryDelay(event.Attempts), maxAttempts, err.Error())
			if markErr != nil {
				return markErr
			}
			if updated && w.metrics != nil {
				w.metrics.AddCounter("outbox.retries", 1)
			}
			continue
		}
		// A durable delivery gets a short acknowledgement window even during shutdown.
		ack, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		updated, err := w.outbox.MarkProcessed(ack, event)
		cancel()
		if err != nil {
			return err
		}
		if updated && w.metrics != nil {
			w.metrics.AddCounter("outbox.processed", 1)
		}
	}
	return nil
}

func retryDelay(attempts int) time.Duration {
	if attempts < 1 {
		return time.Second
	}
	delay := time.Second * time.Duration(1<<min(attempts-1, 16))
	if delay > maxRetryDelay {
		return maxRetryDelay
	}
	return delay
}

func (w *Worker) process(parent context.Context, event models.OutboxEvent) error {
	ctx, cancel := context.WithTimeout(parent, w.options.ConsumerTimeout)
	defer cancel()

	switch event.EventType {
	case models.OutboxEventUserEvent:
		var payload userEventPayload
		if err := json.Unmarshal([]byte(event.Payload), &payload); err != nil {
			return fmt.Errorf("invalid user_event payload: %w", err)
		}
		err := w.events.CreateFromOutbox(ctx, payload.Request, event.DeduplicationKey)
		if err == nil && w.OnUserEvent != nil {
			w.OnUserEvent(payload.Request.RecipientUserID.String())
		}
		return err
	case models.OutboxEventJournal:
		var payload struct {
			models.CreateJournalEntryRequest
			// Older queued events listed readers whose access may have been revoked.
			PreviousReaderIDs []uuid.UUID
		}
		if err := json.Unmarshal([]byte(event.Payload), &payload); err != nil {
			return fmt.Errorf("invalid journal payload: %w", err)
		}
		err := w.journal.CreateFromOutbox(ctx, payload.CreateJournalEntryRequest, event.DeduplicationKey)
		if err == nil && w.OnDocumentChanged != nil {
			change := journalChange(payload.CreateJournalEntryRequest)
			if len(payload.PreviousReaderIDs) != 0 {
				change = liveevents.Change{Resource: "resync"}
			}
			w.OnDocumentChanged(change)
		}
		return err
	case models.OutboxEventAudit:
		var payload models.CreateAdminAuditLogRequest
		if err := json.Unmarshal([]byte(event.Payload), &payload); err != nil {
			return fmt.Errorf("invalid admin_audit payload: %w", err)
		}
		err := w.audit.CreateFromOutbox(ctx, payload, event.DeduplicationKey)
		if err == nil && w.OnAccessChanged != nil {
			w.OnAccessChanged(payload)
		}
		return err
	default:
		return fmt.Errorf("unsupported outbox event type %q", event.EventType)
	}
}

func journalChange(request models.CreateJournalEntryRequest) liveevents.Change {
	resource := "document"
	visibility := false
	switch {
	case strings.HasPrefix(request.Action, "DEADLINE_"):
		resource = "controls"
		visibility = request.Action == "DEADLINE_CONTROL_CREATE" || request.Action == "DEADLINE_CONTROL_UPDATE" || request.Action == "DEADLINE_CONTROL_CANCEL"
	case strings.HasPrefix(request.Action, "LINK_"):
		resource = "links"
		visibility = true
	}
	return liveevents.Change{DocumentID: request.DocumentID.String(), Resource: resource, VisibilityChanged: visibility}
}
