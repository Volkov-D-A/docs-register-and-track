package repository

import (
	"context"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestUserEventOutboxInsertIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	userID, documentID := seedIntegrationDocument(t, sqlDB)
	execSQL(t, sqlDB, `UPDATE documents SET registration_date = '2026-09-24' WHERE id = $1`, documentID)
	execSQL(t, sqlDB, `INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('outgoing_letter','user',$1,'register')`, userID.String())
	repo := NewUserEventRepository(database.Wrap(sqlDB))
	request := models.CreateUserEventRequest{
		RecipientUserID: userID,
		DocumentID:      documentID,
		DocumentKind:    string(models.DocumentKindOutgoingLetter),
		DocumentNumber:  "IT/1",
		EntityType:      "deadline_control",
		EventType:       "deadline_control_create",
		Title:           "Новое поручение",
		Message:         "Назначено поручение",
	}
	const key = "user-event:outbox-integration"
	for range 2 {
		if err := repo.CreateFromOutbox(context.Background(), request, key); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM user_events WHERE outbox_deduplication_key = $1`, key).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("outbox delivery created %d events, want 1", count)
	}
	listed, err := repo.GetList(userID, models.UserEventFilter{Page: 1, PageSize: 20})
	if err != nil || len(listed.Items) != 1 || listed.Items[0].DocumentID != documentID || listed.Items[0].Title != request.Title {
		t.Fatalf("visible events=%+v err=%v", listed, err)
	}

	require.Equal(t, request.DocumentKind, listed.Items[0].DocumentKind)
	require.Equal(t, request.DocumentNumber, listed.Items[0].DocumentNumber)

	if listed.Items[0].DocumentDate == nil || listed.Items[0].DocumentDate.Format("2006-01-02") != "2026-09-24" {
		t.Fatalf("document date=%v, want 2026-09-24", listed.Items[0].DocumentDate)
	}
	second := insertIntegrationUser(t, sqlDB, "user-event-second")
	execSQL(t, sqlDB, `INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('outgoing_letter','user',$1,'register')`, second.String())
	secondRequest := request
	secondRequest.RecipientUserID = second
	require.NoError(t, repo.CreateFromOutbox(context.Background(), secondRequest, key+":second"))
	checkUnread := func(recipient uuid.UUID, want int) {
		t.Helper()
		count, err := repo.CountUnread(recipient)
		require.NoError(t, err)
		require.EqualValues(t, want, count)
	}
	checkUnread(userID, 1)
	checkUnread(second, 1)
	firstRead := time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)
	require.NoError(t, repo.MarkAllRead(userID, firstRead))
	require.NoError(t, repo.MarkAllRead(userID, firstRead.Add(time.Hour)))
	checkUnread(userID, 0)
	checkUnread(second, 1)
	listed, err = repo.GetList(userID, models.UserEventFilter{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 1)
	require.NotNil(t, listed.Items[0].ReadAt)
	require.True(t, firstRead.Equal(*listed.Items[0].ReadAt))

	legacy := request
	legacy.DocumentKind, legacy.DocumentNumber = "", ""
	legacy.EventType = "deadline_series_stopped"
	require.NoError(t, repo.CreateFromOutbox(context.Background(), legacy, "legacy-series-stop"))
	// A later numbering change must not replace the snapshot on an existing event.
	execSQL(t, sqlDB, `UPDATE documents SET registration_number = 'IT/2' WHERE id = $1`, documentID)
	listed, err = repo.GetList(userID, models.UserEventFilter{})
	require.NoError(t, err)
	require.Len(t, listed.Items, 2)
	byType := map[string]models.UserEvent{}
	for _, item := range listed.Items {
		byType[item.EventType] = item
	}
	require.Equal(t, "outgoing_letter", byType["deadline_series_stopped"].DocumentKind)
	require.Equal(t, "IT/2", byType["deadline_series_stopped"].DocumentNumber)
	require.Equal(t, "IT/1", byType[request.EventType].DocumentNumber)

	var unusedColumns int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_name = 'user_events' AND column_name IN ('actor_user_id', 'entity_id', 'metadata')`).Scan(&unusedColumns); err != nil {
		t.Fatal(err)
	}
	if unusedColumns != 0 {
		t.Fatalf("fresh schema contains %d unused user_events columns", unusedColumns)
	}
}

func TestUserEventPaginationWithEqualTimestampsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	userID, documentID := seedIntegrationDocument(t, sqlDB)
	execSQL(t, sqlDB, `INSERT INTO document_permissions(kind_code,subject_type,subject_key,action)
		VALUES('outgoing_letter','user',$1,'register')`, userID.String())
	repo := NewUserEventRepository(database.Wrap(sqlDB))
	ids := []uuid.UUID{
		uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		uuid.MustParse("00000000-0000-0000-0000-000000000003"),
		uuid.MustParse("00000000-0000-0000-0000-000000000004"),
	}
	timestamp := time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
	for _, id := range ids {
		execSQL(t, sqlDB, `INSERT INTO user_events(id, recipient_user_id, document_id, document_kind, entity_type, event_type, title, message, created_at)
			VALUES ($1, $2, $3, 'outgoing_letter', 'deadline_control', 'deadline_changed', 'Test', 'Test', $4)`, id, userID, documentID, timestamp)
	}
	for page := 1; page <= 2; page++ {
		result, err := repo.GetList(userID, models.UserEventFilter{Page: page, PageSize: 2})
		require.NoError(t, err)
		require.Equal(t, len(ids), result.TotalCount)
		require.Len(t, result.Items, 2)
		for offset, event := range result.Items {
			require.Equal(t, ids[len(ids)-1-(page-1)*2-offset], event.ID)
		}
	}

	result, err := repo.GetList(userID, models.UserEventFilter{Page: 10_000, PageSize: 100})
	require.NoError(t, err)
	require.Equal(t, len(ids), result.TotalCount)
	require.NotNil(t, result.Items)
	require.Empty(t, result.Items)
}
