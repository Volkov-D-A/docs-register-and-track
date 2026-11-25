package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/ports"
)

type deadlineSeriesEventTx struct {
	ports.DeadlineTransaction
	recipient uuid.UUID
	control   models.DocumentDeadlineControl
	events    []models.OutboxEvent
}

func (tx *deadlineSeriesEventTx) ControllerUserIDs() ([]uuid.UUID, error) {
	return []uuid.UUID{tx.recipient}, nil
}

func (tx *deadlineSeriesEventTx) GetControl(id string) (*models.DocumentDeadlineControl, error) {
	if id != tx.control.ID {
		return nil, models.NewNotFound("контроль не найден")
	}
	return &tx.control, nil
}

func (tx *deadlineSeriesEventTx) Emit(events []models.OutboxEvent) error {
	tx.events = append(tx.events, events...)
	return nil
}

func TestDeadlineSeriesAutoStopEventIncludesDocument(t *testing.T) {
	documentID := uuid.New()
	tx := &deadlineSeriesEventTx{
		recipient: uuid.New(),
		control: models.DocumentDeadlineControl{
			ID: uuid.NewString(), DocumentID: documentID.String(), DocumentKind: "incoming_letter", DocumentNumber: "ВХ-12",
		},
	}
	before := models.DocumentDeadlineSeries{ID: uuid.NewString(), DocumentID: documentID.String(), CurrentControlID: tx.control.ID, Active: true, Version: 1}
	after := before
	after.Active, after.StopReason, after.Version = false, "Исполнитель недоступен", 2

	require.NoError(t, emitDeadlineSeriesChange(tx, uuid.New(), "DEADLINE_SERIES_AUTO_STOP", &before, &after))
	require.Len(t, tx.events, 2)
	require.Equal(t, models.OutboxEventJournal, tx.events[0].EventType)
	require.Equal(t, models.OutboxEventUserEvent, tx.events[1].EventType)
	var payload struct{ Request models.CreateUserEventRequest }
	require.NoError(t, json.Unmarshal([]byte(tx.events[1].Payload), &payload))
	require.Equal(t, tx.recipient, payload.Request.RecipientUserID)
	require.Equal(t, documentID, payload.Request.DocumentID)
	require.Equal(t, "incoming_letter", payload.Request.DocumentKind)
	require.Equal(t, "ВХ-12", payload.Request.DocumentNumber)
	require.Equal(t, "deadline_series_stopped", payload.Request.EventType)
}

type deadlineCalendarStore struct {
	ports.DeadlineControlStore
	tx        *deadlineCalendarTx
	committed bool
}

func (s *deadlineCalendarStore) GetControl(_ context.Context, id string) (*models.DocumentDeadlineControl, error) {
	return s.tx.GetControl(id)
}

func (s *deadlineCalendarStore) GetSeries(context.Context, string) (*models.DocumentDeadlineSeries, error) {
	return s.tx.GetSeries("")
}

func (s *deadlineCalendarStore) WithDocument(_ context.Context, _ uuid.UUID, _ string, fn func(ports.DeadlineTransaction) error) error {
	err := fn(s.tx)
	s.committed = err == nil
	return err
}

type deadlineCalendarTx struct {
	deadlineSeriesEventTx
	series          models.DocumentDeadlineSeries
	newControlCount int
}

func (tx *deadlineCalendarTx) GetSeries(string) (*models.DocumentDeadlineSeries, error) {
	series := tx.series
	return &series, nil
}

func (tx *deadlineCalendarTx) SaveSeries(series *models.DocumentDeadlineSeries, _ bool) error {
	tx.series = *series
	return nil
}

func (tx *deadlineCalendarTx) SaveControl(control *models.DocumentDeadlineControl, create bool) error {
	if create {
		tx.newControlCount++
	}
	tx.control = *control
	return nil
}

func (*deadlineCalendarTx) EligibleExecutors([]string) (bool, error)       { return true, nil }
func (*deadlineCalendarTx) RecipientUserIDs([]string) ([]uuid.UUID, error) { return nil, nil }

type deadlineCalendarPrincipal struct {
	ports.DocumentAccessPrincipal
	id uuid.UUID
}

func (p deadlineCalendarPrincipal) RequireAuthenticated() error            { return nil }
func (p deadlineCalendarPrincipal) GetCurrentUserUUID() (uuid.UUID, error) { return p.id, nil }

func TestDeadlineSeriesCalendarBoundary(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	control := models.DocumentDeadlineControl{
		ID: uuid.NewString(), DocumentID: uuid.NewString(), DocumentKind: "incoming_letter", DocumentNumber: "ВХ-12",
		SeriesID: uuid.NewString(), PlannedDueDate: "9999-12-31", DueDate: "9999-12-31",
		Status: models.DeadlineActive, Version: 1, ExecutorID: uuid.NewString(),
	}
	rule := models.DeadlineRecurrence{IntervalUnit: "day", IntervalValue: 1, DayRule: "same_day"}
	tx := &deadlineCalendarTx{
		deadlineSeriesEventTx: deadlineSeriesEventTx{recipient: uuid.New(), control: control},
		series: models.DocumentDeadlineSeries{
			ID: control.SeriesID, DocumentID: control.DocumentID, CurrentControlID: control.ID, FirstDueDate: "9999-12-30",
			Recurrence: rule, Active: true, Version: 1, CurrentIteration: 2,
		},
	}
	store := &deadlineCalendarStore{tx: tx}
	service := NewDeadlineControlService(store, deadlineCalendarPrincipal{id: actor})
	req := models.DeadlineSeriesRequest{
		Control:    models.DeadlineControlRequest{DocumentID: control.DocumentID, ExecutorID: control.ExecutorID, Subject: "Проверка", DueDate: control.DueDate},
		Recurrence: rule,
	}
	_, err := service.CreateSeries(ctx, req)
	require.ErrorIs(t, err, models.ErrDeadlineCalendarExhausted)

	req.Version, req.Control.DueDate = 1, tx.series.FirstDueDate
	_, err = service.UpdateSeries(ctx, tx.series.ID, req)
	require.ErrorIs(t, err, models.ErrDeadlineCalendarExhausted)
	require.False(t, store.committed)
	require.Empty(t, tx.events)

	completed, err := service.Complete(ctx, control.ID, models.CompleteDeadlineRequest{Version: control.Version})
	require.NoError(t, err)
	require.True(t, store.committed)
	require.Equal(t, models.DeadlineCompleted, completed.Status)
	require.Equal(t, actor.String(), completed.CompletedBy)
	require.NotNil(t, completed.CompletedAt)
	require.False(t, tx.series.Active)
	require.Equal(t, models.ErrDeadlineCalendarExhausted.SafeMessage(), tx.series.StopReason)
	require.Equal(t, control.ID, tx.series.CurrentControlID)
	require.Zero(t, tx.newControlCount)

	var actions []string
	for _, event := range tx.events {
		if event.EventType != models.OutboxEventJournal {
			continue
		}
		var entry models.CreateJournalEntryRequest
		require.NoError(t, json.Unmarshal([]byte(event.Payload), &entry))
		actions = append(actions, entry.Action)
	}
	require.Equal(t, []string{"DEADLINE_CONTROL_COMPLETE", "DEADLINE_SERIES_AUTO_STOP"}, actions)
}
