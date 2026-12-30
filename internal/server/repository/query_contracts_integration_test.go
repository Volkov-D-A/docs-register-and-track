package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestRequiredAuditStatsIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	execSQL(t, db, `INSERT INTO event_outbox(event_type,deduplication_key,payload,processed_at,processing_started_at,failed_at) VALUES
 ($1,'pending','{}',NULL,NULL,NULL),
 ($2,'processing','{}',NULL,now(),NULL),
 ($1,'completed','{}',now(),NULL,NULL),
 ($2,'failed','{}',NULL,NULL,now()),
 ($1,'both','{}',now(),NULL,now()),
 ($3,'other','{}',NULL,NULL,NULL)`, models.OutboxEventAudit, models.OutboxEventJournal, models.OutboxEventUserEvent)
	stats, err := NewOutboxRepository(database.Wrap(db)).RequiredAuditStats(t.Context())
	require.NoError(t, err)
	// A failure remains visible even if a historical row also has processed_at.
	require.Equal(t, models.RequiredAuditStats{Pending: 1, Processing: 1, Failed: 2}, stats)
}

func TestOutboxRetentionIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	repo := NewOutboxRepository(db)
	now := time.Date(2026, time.August, 5, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-90 * 24 * time.Hour)
	userID := insertIntegrationUser(t, sqlDB, "outbox_retention_admin")
	deliveredKey := "retention:delivered:audit"
	auditRequest := models.CreateAdminAuditLogRequest{UserID: userID, UserName: "Retention Admin", Action: "RETENTION_TEST", Details: "delivered once"}
	if err := NewAdminAuditLogRepository(db).CreateFromOutbox(context.Background(), auditRequest, deliveredKey); err != nil {
		t.Fatalf("seed delivered audit: %v", err)
	}

	for _, row := range []struct {
		key          string
		processedAt  *time.Time
		processingAt *time.Time
		failedAt     *time.Time
		payload      string
	}{
		{"retention:old:1", timePtr(cutoff.Add(-time.Second)), nil, nil, `{}`},
		{"retention:old:2", timePtr(cutoff.Add(-time.Minute)), nil, nil, `{}`},
		{deliveredKey, timePtr(cutoff.Add(-time.Hour)), nil, nil, `{"version":1}`},
		{"retention:boundary", timePtr(cutoff), nil, nil, `{}`},
		{"retention:new", timePtr(cutoff.Add(time.Second)), nil, nil, `{}`},
		{"retention:pending", nil, nil, nil, `{}`},
		{"retention:processing", nil, timePtr(now), nil, `{}`},
		{"retention:failed", nil, nil, timePtr(now), `{}`},
	} {
		execSQL(t, sqlDB, `INSERT INTO event_outbox
			(event_type, deduplication_key, payload, processed_at, processing_started_at, failed_at)
			VALUES ($1, $2, $3::jsonb, $4, $5, $6)`, models.OutboxEventAudit, row.key, row.payload, row.processedAt, row.processingAt, row.failedAt)
	}

	lockTx, err := sqlDB.Begin()
	if err != nil {
		t.Fatalf("begin concurrent cleanup lock: %v", err)
	}
	var lockedID uuid.UUID
	if err := lockTx.QueryRow(`SELECT id FROM event_outbox WHERE deduplication_key = $1 FOR UPDATE`, deliveredKey).Scan(&lockedID); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("lock expired outbox row: %v", err)
	}
	deleted, err := repo.DeleteProcessedBefore(context.Background(), cutoff, 2)
	if err != nil || deleted != 2 {
		_ = lockTx.Rollback()
		t.Fatalf("first cleanup deleted=%d err=%v", deleted, err)
	}
	if err := lockTx.Rollback(); err != nil {
		t.Fatalf("release concurrent cleanup lock: %v", err)
	}
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE processed_at < $1`, []any{cutoff}, 1)
	deleted, err = repo.DeleteProcessedBefore(context.Background(), cutoff, 2)
	if err != nil || deleted != 1 {
		t.Fatalf("second cleanup deleted=%d err=%v", deleted, err)
	}
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE processed_at = $1`, []any{cutoff}, 1)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE processed_at IS NULL`, nil, 3)

	queueStats, err := repo.QueueStats(t.Context())
	if err != nil || queueStats != (models.OutboxStats{Pending: 1, Processing: 1, Failed: 1}) {
		t.Fatalf("queue stats=%+v err=%v", queueStats, err)
	}
	stats, err := repo.Stats()
	if err != nil || stats != (models.OutboxStats{Pending: 1, Processing: 1, Failed: 1, Processed: 2}) {
		t.Fatalf("admin stats=%+v err=%v", stats, err)
	}

	err = repo.Enqueue(models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "retention:boundary", Payload: `{"changed":true}`})
	if !errors.Is(err, ErrOutboxDeduplicationConflict) {
		t.Fatalf("retained key accepted mismatched payload: %v", err)
	}
	if err := repo.Enqueue(models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: deliveredKey, Payload: `{"version":1}`}); err != nil {
		t.Fatalf("enqueue after retention: %v", err)
	}
	if err := NewAdminAuditLogRepository(db).CreateFromOutbox(context.Background(), auditRequest, deliveredKey); err != nil {
		t.Fatalf("redeliver after retention: %v", err)
	}
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM admin_audit_log WHERE outbox_deduplication_key = $1`, []any{deliveredKey}, 1)
}

func timePtr(value time.Time) *time.Time { return &value }

func TestDocumentListAccessScopeIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	owner := insertIntegrationUser(t, sqlDB, "scope_owner")
	other := insertIntegrationUser(t, sqlDB, "scope_other")
	allowedNom, deniedNom := uuid.New(), uuid.New()
	for _, item := range []struct {
		id    uuid.UUID
		index string
	}{{allowedNom, "AL"}, {deniedNom, "DN"}} {
		execSQL(t, sqlDB, `INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode) VALUES ($1, $2, $3, 2026, ARRAY['outgoing_letter'], '/', 'index_and_number')`, item.id, item.index, item.index)
	}
	department := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO departments(id,name) VALUES($1,'Scope department')`, department)
	execSQL(t, sqlDB, `UPDATE users SET department_id=$1 WHERE id=$2`, department, owner)
	execSQL(t, sqlDB, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, allowedNom)
	org := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO organizations (id, name) VALUES ($1, 'Scope organization')`, org)
	insertScopedOutgoing(t, sqlDB, allowedNom, owner, org, "AL/1", "allowed searchable")
	insertScopedOutgoing(t, sqlDB, deniedNom, other, org, "DN/1", "denied searchable")
	insertScopedOutgoing(t, sqlDB, allowedNom, owner, org, "AL/2", "unrelated")

	items, err := NewOutgoingDocumentRepository(db).GetList(models.OutgoingDocumentFilter{
		AccessScope: &models.DocumentAccessScope{UserID: owner.String()},
		Search:      "searchable", PageSize: 50,
	})
	if err != nil {
		t.Fatalf("get scoped outgoing list: %v", err)
	}
	if items.HasMore || len(items.Items) != 1 || items.Items[0].OutgoingNumber != "AL/1" {
		t.Fatalf("scope leaked or hid data: %+v", items)
	}

}

func TestLinkGraphAndOutboxLifecycleIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	user, root := seedIntegrationDocument(t, sqlDB)
	nom := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode) VALUES ($1, 'Graph', 'GR', 2026, ARRAY['outgoing_letter'], '/', 'index_and_number')`, nom)
	ids := make([]uuid.UUID, 11)
	ids[0] = root
	for i := 1; i < len(ids); i++ {
		ids[i] = uuid.New()
		execSQL(t, sqlDB, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by)
			VALUES ($1, 'outgoing_letter', $2, $3, CURRENT_DATE, $4, 'graph', 1, $5)`, ids[i], nom, fmt.Sprintf("GR/%d", i), models.DocumentTypeLetter, user)
	}
	links := NewLinkRepository(db)
	links.SetOutbox(NewOutboxRepository(db))
	want := make(map[uuid.UUID][2]uuid.UUID)
	for _, pair := range [][2]int{{0, 1}, {2, 1}, {2, 0}, {2, 3}, {3, 4}, {5, 4}, {5, 6}, {6, 7}, {7, 8}, {9, 10}} {
		edge := models.DocumentLink{ID: uuid.New(), SourceID: ids[pair[0]], TargetID: ids[pair[1]], LinkType: "related"}
		require.NoError(t, links.CreateWithOutbox(context.Background(), &edge, nil))
		if pair[0] != 9 {
			want[edge.ID] = [2]uuid.UUID{edge.SourceID, edge.TargetID}
		}
	}
	graph, err := links.GetGraph(context.Background(), root)
	require.NoError(t, err)
	require.Len(t, graph, len(want))
	for _, edge := range graph {
		require.Equal(t, want[edge.ID], [2]uuid.UUID{edge.SourceID, edge.TargetID})
		delete(want, edge.ID)
	}
	require.Empty(t, want)

	outbox := NewOutboxRepository(db)
	event := models.OutboxEvent{EventType: models.OutboxEventJournal, DeduplicationKey: "lifecycle", Payload: `{}`}
	if err := outbox.Enqueue(event); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := outbox.Enqueue(event); err != nil {
		t.Fatalf("deduplicated enqueue: %v", err)
	}
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM event_outbox WHERE deduplication_key = 'lifecycle'`, nil, 1)
	claimed, err := outbox.ClaimPending(t.Context(), 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim pending: count=%d err=%v", len(claimed), err)
	}
	firstID := claimed[0].ID
	if firstID == uuid.Nil || claimed[0].EventType != event.EventType || claimed[0].DeduplicationKey != event.DeduplicationKey || claimed[0].Payload != event.Payload || claimed[0].Attempts != 1 {
		t.Fatalf("unexpected delivery inputs: %+v", claimed[0])
	}
	if updated, err := outbox.MarkFailed(t.Context(), claimed[0], 0, 1, "terminal"); err != nil || !updated {
		t.Fatalf("mark terminal failure: %v", err)
	}
	if again, err := outbox.ClaimPending(t.Context(), 1); err != nil || len(again) != 0 {
		t.Fatalf("terminal event claim=%d err=%v", len(again), err)
	}
	if err := outbox.Requeue(claimed[0].ID); err != nil {
		t.Fatalf("requeue: %v", err)
	}
	claimed, err = outbox.ClaimPending(t.Context(), 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim requeued: count=%d err=%v", len(claimed), err)
	}
	if claimed[0].ID != firstID || claimed[0].Attempts != 1 {
		t.Fatalf("requeue must reset attempts and preserve event identity: %+v", claimed[0])
	}
	stale := claimed[0]
	if err := outbox.ReleaseStaleClaims(t.Context(), time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("release stale claim: %v", err)
	}
	claimed, err = outbox.ClaimPending(t.Context(), 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim released stale event: count=%d err=%v", len(claimed), err)
	}
	if claimed[0].ID != firstID || claimed[0].Attempts != 2 {
		t.Fatalf("reclaimed event must increment attempts: %+v", claimed[0])
	}
	if updated, err := outbox.MarkProcessed(t.Context(), stale); err != nil || updated {
		t.Fatalf("stale success modified the current claim: updated=%v err=%v", updated, err)
	}
	if updated, err := outbox.MarkFailed(t.Context(), stale, 0, 1, "stale"); err != nil || updated {
		t.Fatalf("stale failure modified the current claim: updated=%v err=%v", updated, err)
	}
	if updated, err := outbox.MarkProcessed(t.Context(), claimed[0]); err != nil || !updated {
		t.Fatalf("current claim could not finish: updated=%v err=%v", updated, err)
	}
}

func TestReferenceMergeIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	user, outgoing := seedIntegrationDocument(t, sqlDB)
	source, target, nom, incoming := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	execSQL(t, sqlDB, `INSERT INTO organizations (id, name) VALUES ($1, 'Source'), ($2, 'Target')`, source, target)
	execSQL(t, sqlDB, `UPDATE outgoing_document_details SET recipient_org_id=$1 WHERE document_id=$2`, source, outgoing)
	execSQL(t, sqlDB, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Merge','MER',2026,ARRAY['incoming_letter'])`, nom)
	execSQL(t, sqlDB, `INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
		VALUES($1,'incoming_letter',$2,'MER/1','2026-01-01','Письмо','Merge',$3)`, incoming, nom, user)
	execSQL(t, sqlDB, `INSERT INTO document_correspondent_registrations(document_id,registration_number,registration_date,correspondent_org_id,position)
		VALUES($1,'M-1','2026-01-01',$2,1)`, incoming, source)
	refs := NewReferenceRepository(db)
	refs.SetOutbox(NewOutboxRepository(db))
	checkRefs := func(want uuid.UUID) {
		t.Helper()
		var recipient, correspondent uuid.UUID
		require.NoError(t, sqlDB.QueryRow(`SELECT recipient_org_id FROM outgoing_document_details WHERE document_id=$1`, outgoing).Scan(&recipient))
		require.NoError(t, sqlDB.QueryRow(`SELECT correspondent_org_id FROM document_correspondent_registrations WHERE document_id=$1`, incoming).Scan(&correspondent))
		require.Equal(t, want, recipient)
		require.Equal(t, want, correspondent)
	}
	effect := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "merge-integration", Payload: "invalid JSON"}
	var pgErr *pq.Error
	require.ErrorAs(t, refs.MergeOrganizationsWithOutbox(source, target, []models.OutboxEvent{effect}), &pgErr)
	require.Equal(t, pq.ErrorCode("22P02"), pgErr.Code)
	checkRefs(source)
	assertScalar(t, sqlDB, `SELECT count(*) FROM organizations WHERE id=$1`, []any{source}, 1)
	assertScalar(t, sqlDB, `SELECT count(*) FROM event_outbox WHERE deduplication_key=$1`, []any{effect.DeduplicationKey}, 0)

	effect.Payload = `{"Action":"ORG_MERGE"}`
	require.NoError(t, refs.MergeOrganizationsWithOutbox(source, target, []models.OutboxEvent{effect}))
	checkRefs(target)
	assertScalar(t, sqlDB, `SELECT count(*) FROM organizations WHERE id=$1`, []any{source}, 0)
	assertScalar(t, sqlDB, `SELECT count(*) FROM event_outbox WHERE deduplication_key=$1 AND event_type=$2 AND payload=$3::jsonb`, []any{effect.DeduplicationKey, effect.EventType, effect.Payload}, 1)
}

func insertScopedOutgoing(t *testing.T, db *sql.DB, nom, creator, org uuid.UUID, number, content string) {
	t.Helper()
	id := uuid.New()
	execSQL(t, db, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by) VALUES ($1, 'outgoing_letter', $2, $3, CURRENT_DATE, $4, $5, 1, $6)`, id, nom, number, models.DocumentTypeLetter, content, creator)
	execSQL(t, db, `INSERT INTO outgoing_document_details (document_id, sender_signatory, sender_executor, recipient_org_id, addressee) VALUES ($1, NULL,NULL,$2,NULL)`, id, org)
}

func TestDocumentCursorTraversalWithEqualTimestampsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	owner := insertIntegrationUser(t, sqlDB, "cursor_owner")
	nom, org := uuid.New(), uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature (id,name,index,year,kind_codes,separator,numbering_mode) VALUES ($1,'Cursor','CU',2026,ARRAY['outgoing_letter'],'/','index_and_number')`, nom)
	execSQL(t, sqlDB, `INSERT INTO organizations(id,name) VALUES($1,'Cursor organization')`, org)
	for _, number := range []string{"CU/1", "CU/2", "CU/3"} {
		insertScopedOutgoing(t, sqlDB, nom, owner, org, number, "cursor traversal")
	}
	execSQL(t, sqlDB, `UPDATE documents SET created_at='2026-01-01T00:00:00Z' WHERE nomenclature_id=$1`, nom)
	repo := NewOutgoingDocumentRepository(database.Wrap(sqlDB))
	department := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO departments(id,name) VALUES($1,'Cursor department')`, department)
	execSQL(t, sqlDB, `UPDATE users SET department_id=$1 WHERE id=$2`, department, owner)
	execSQL(t, sqlDB, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, nom)
	filter := models.OutgoingDocumentFilter{PageSize: 1, AccessScope: &models.DocumentAccessScope{UserID: owner.String()}}
	seen := map[uuid.UUID]bool{}
	for page := 0; page < 3; page++ {
		result, err := repo.GetList(filter)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Items) != 1 || seen[result.Items[0].ID] {
			t.Fatalf("missing or repeated item: %+v", result)
		}
		seen[result.Items[0].ID] = true
		if result.HasMore != (page < 2) {
			t.Fatalf("wrong hasMore on page %d: %+v", page, result)
		}
		if result.HasMore && (result.NextCursor == "" || result.NextCursor == filter.Cursor) {
			t.Fatal("cursor did not advance")
		}
		filter.Cursor = result.NextCursor
	}
}

func TestConcurrentOrganizationResolveIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	repo := NewReferenceRepository(database.Wrap(sqlDB))
	const name = "Concurrent Organization"

	tx, err := sqlDB.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	// Allow both lookups to see an empty table and hold both INSERTs until then.
	_, err = tx.Exec(`LOCK TABLE organizations IN SHARE MODE`)
	require.NoError(t, err)
	type result struct {
		org *models.Organization
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			org, err := repo.FindOrCreateOrganization(name)
			results <- result{org, err}
		}()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.Eventually(t, func() bool {
		var waiting int
		err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM pg_locks
			WHERE relation = 'organizations'::regclass AND mode = 'RowExclusiveLock' AND NOT granted`).Scan(&waiting)
		return err == nil && waiting == 2
	}, 4*time.Second, 10*time.Millisecond)
	require.NoError(t, tx.Commit())

	first, second := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.NotEqual(t, uuid.Nil, first.org.ID)
	require.Equal(t, *first.org, *second.org)
	assertScalar(t, sqlDB, `SELECT count(*) FROM organizations WHERE name = $1`, []any{name}, 1)
}
