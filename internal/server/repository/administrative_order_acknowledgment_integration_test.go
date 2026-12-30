package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestAdministrativeOrderAcknowledgmentRepeatedMarkerIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	firstMarker, secondMarker := uuid.New(), uuid.New()
	execSQL(t, sqlDB, `INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic) VALUES ($1, 'order-first-marker', 'hash', 'First', 'Marker', TRUE), ($2, 'order-second-marker', 'hash', 'Second', 'Marker', TRUE)`, firstMarker, secondMarker)
	nomenclatureID, documentID, personID := uuid.New(), uuid.New(), uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature (id, name, index, year, kind_codes) VALUES ($1, 'Orders', 'ACK', 2026, ARRAY['administrative_order'])`, nomenclatureID)
	execSQL(t, sqlDB, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by) VALUES ($1, 'administrative_order', $2, 'ACK/1', '2026-09-01', 'Приказ', 'Order', $3)`, documentID, nomenclatureID, firstMarker)
	execSQL(t, sqlDB, `INSERT INTO administrative_order_details (document_id, title) VALUES ($1, 'Order')`, documentID)
	execSQL(t, sqlDB, `INSERT INTO administrative_order_acknowledgment_people (id, document_id, full_name) VALUES ($1, $2, 'Person')`, personID, documentID)

	repo := NewAdministrativeOrderRepository(db)
	repo.SetOutbox(NewOutboxRepository(db))
	firstEvent := models.OutboxEvent{EventType: models.OutboxEventJournal, DeduplicationKey: "administrative-order:" + documentID.String() + ":acknowledge:" + personID.String(), Payload: `{"marker":"first"}`}
	first, err := repo.MarkAcknowledgmentPersonWithOutbox(personID, firstMarker, []models.OutboxEvent{firstEvent})
	require.NoError(t, err)
	require.NotNil(t, first)
	require.NotNil(t, first.AcknowledgedAt)
	require.NotNil(t, first.AcknowledgedBy)
	require.Equal(t, firstMarker, *first.AcknowledgedBy)

	secondEvent := firstEvent
	secondEvent.Payload = `{"marker":"second"}`
	repeated, err := repo.MarkAcknowledgmentPersonWithOutbox(personID, secondMarker, []models.OutboxEvent{secondEvent})
	require.NoError(t, err)
	require.NotNil(t, repeated)
	require.Equal(t, first.AcknowledgedAt, repeated.AcknowledgedAt)
	require.Equal(t, first.AcknowledgedBy, repeated.AcknowledgedBy)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE deduplication_key = $1`, []any{firstEvent.DeduplicationKey}, 1)

	missing, err := repo.MarkAcknowledgmentPersonWithOutbox(uuid.New(), secondMarker, []models.OutboxEvent{secondEvent})
	require.NoError(t, err)
	require.Nil(t, missing)

	// The read model omits storage order metadata, but all readers must preserve order.
	execSQL(t, sqlDB, `INSERT INTO administrative_order_acknowledgment_people (document_id, full_name, position) VALUES ($1, 'Earlier', 0)`, documentID)
	people, err := repo.GetAcknowledgmentPeople(documentID)
	require.NoError(t, err)
	require.Len(t, people, 2)
	require.Equal(t, "Earlier", people[0].FullName)
	require.Equal(t, personID, people[1].ID)
	require.Equal(t, first.AcknowledgedAt, people[1].AcknowledgedAt)
	card, err := repo.GetByID(documentID)
	require.NoError(t, err)
	require.Equal(t, people, card.AcknowledgmentPeople)
	execSQL(t, sqlDB, `INSERT INTO document_permissions (kind_code,subject_type,subject_key,action,is_allowed) VALUES ('administrative_order','user',$1,'register',true)`, firstMarker.String())
	page, err := repo.GetList(models.DocumentFilter{AccessScope: &models.DocumentAccessScope{UserID: firstMarker.String()}})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, people, page.Items[0].AcknowledgmentPeople)

	// Hold the document row so an update starts before the later duplicate is marked.
	unmarkedID, markedID := uuid.New(), uuid.New()
	execSQL(t, sqlDB, `INSERT INTO administrative_order_acknowledgment_people (id, document_id, full_name, position)
		VALUES ($1, $2, 'Duplicate', 2), ($3, $2, 'Duplicate', 3)`, unmarkedID, documentID, markedID)
	version, err := NewDocumentRepository(db).AcquireEdit(t.Context(), documentID, firstMarker, "first")
	require.NoError(t, err)
	gate, err := sqlDB.Begin()
	require.NoError(t, err)
	defer gate.Rollback()
	var lockedID uuid.UUID
	require.NoError(t, gate.QueryRow(`SELECT id FROM documents WHERE id = $1 FOR UPDATE`, documentID).Scan(&lockedID))
	update := models.UpdateAdministrativeOrderDocRequest{
		EditKey: "first", EditVersion: version, ID: documentID, ActorID: firstMarker, IdempotencyKey: uuid.New(), CommandHash: "concurrent-edit",
		OrderDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Title: "Edited order", IsActive: true,
		AcknowledgmentFullNames: []string{"Person", "Duplicate"},
	}
	edited := make(chan error, 1)
	go func() {
		_, err := repo.UpdateWithOutbox(update, nil)
		edited <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := sqlDB.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
			AND wait_event_type = 'Lock' AND query LIKE '%UPDATE documents SET%')`).Scan(&waiting)
		return err == nil && waiting
	}, 3*time.Second, 10*time.Millisecond)

	markEvent := models.OutboxEvent{EventType: models.OutboxEventJournal, DeduplicationKey: "acknowledge:" + markedID.String(), Payload: `{"marker":"second"}`}
	marked, err := repo.MarkAcknowledgmentPersonWithOutbox(markedID, secondMarker, []models.OutboxEvent{markEvent})
	require.NoError(t, err)
	require.NotNil(t, marked)
	require.NotNil(t, marked.AcknowledgedAt)
	require.NoError(t, gate.Commit())
	require.NoError(t, <-edited)

	people, err = repo.GetAcknowledgmentPeople(documentID)
	require.NoError(t, err)
	require.Len(t, people, 2)
	require.Equal(t, personID, people[0].ID)
	require.Equal(t, markedID, people[1].ID)
	require.Equal(t, marked.AcknowledgedAt, people[1].AcknowledgedAt)
	require.Equal(t, &secondMarker, people[1].AcknowledgedBy)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE deduplication_key = $1`, []any{markEvent.DeduplicationKey}, 1)

}
