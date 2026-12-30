package repository

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestDocumentRegistrationIdempotencyIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	execSQL(t, sqlDB, "INSERT INTO resolution_authors(name) VALUES('Signer')")
	defer sqlDB.Close()

	db := database.Wrap(sqlDB)
	repo := NewOutgoingDocumentRepository(db)
	repo.SetOutbox(NewOutboxRepository(db))

	userID := uuid.New()
	nomID := uuid.New()
	orgID := uuid.New()

	execSQL(t, sqlDB, `
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic)
		VALUES ($1, 'regression_user', 'hash', 'Regression', 'User', TRUE)
	`, userID)
	execSQL(t, sqlDB, `
		INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode, next_number)
		VALUES ($1, 'Regression outgoing', '01-01', 2026, ARRAY['outgoing_letter'], '/', 'index_and_number', 1)
	`, nomID)
	execSQL(t, sqlDB, `
		INSERT INTO organizations (id, name)
		VALUES ($1, 'Regression Org')
	`, orgID)

	firstKey := uuid.New()
	firstReq := models.CreateOutgoingDocRequest{
		NomenclatureID:  nomID,
		IdempotencyKey:  firstKey,
		DocumentTypeID:  models.DocumentTypeLetter,
		RecipientOrgID:  orgID,
		CreatedBy:       userID,
		OutgoingDate:    time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC),
		Content:         "first",
		PagesCount:      1,
		SenderSignatory: "Signer",
		SenderExecutor:  "Executor",
		Addressee:       "Addressee",
		CommandHash:     "first-command-hash",
	}

	first, err := repo.CreateWithJournal(firstReq, "CREATE", "Created %s")
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	if first.OutgoingNumber != "01-01/1" {
		t.Fatalf("first number = %q, want 01-01/1", first.OutgoingNumber)
	}

	repeated, err := repo.CreateWithJournal(firstReq, "CREATE", "Created %s")
	if err != nil {
		t.Fatalf("repeat create: %v", err)
	}
	if repeated.ID != first.ID {
		t.Fatalf("repeat returned id %s, want %s", repeated.ID, first.ID)
	}
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id = $1`, []any{nomID}, 2)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1 AND kind = 'outgoing_letter'`, []any{userID}, 1)

	conflictingReq := firstReq
	conflictingReq.Content = "changed payload"
	conflictingReq.CommandHash = "changed-command-hash"
	if _, err := repo.CreateWithJournal(conflictingReq, "CREATE", "Created %s"); err == nil {
		t.Fatal("expected conflict when an idempotency key is reused with another payload")
	} else if appErr, ok := models.AsAppError(err); !ok || appErr.StatusCode() != 409 {
		t.Fatalf("changed payload error = %v, want conflict", err)
	}

	failingReq := firstReq
	failingReq.IdempotencyKey = uuid.New()
	failingReq.RecipientOrgID = uuid.New()
	failingReq.SenderExecutor = "Rollback"
	_, err = repo.CreateWithJournal(failingReq, "CREATE", "Created %s")
	if err == nil {
		t.Fatalf("expected failing create with invalid recipient org")
	}
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id = $1`, []any{nomID}, 2)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1 AND kind = 'outgoing_letter'`, []any{userID}, 1)

	assertScalar(t, sqlDB, "SELECT COUNT(*) FROM resolution_executors WHERE name='Rollback'", nil, 0)
	secondReq := firstReq
	secondReq.IdempotencyKey = uuid.New()
	secondReq.Content = "second"
	second, err := repo.CreateWithJournal(secondReq, "CREATE", "Created %s")
	if err != nil {
		t.Fatalf("second create: %v", err)
	}
	assertScalar(t, sqlDB, "SELECT COUNT(*) FROM resolution_executors WHERE name='Executor'", nil, 1)
	if second.OutgoingNumber != "01-01/2" {
		t.Fatalf("second number = %q, want 01-01/2", second.OutgoingNumber)
	}

	execSQL(t, sqlDB, `UPDATE nomenclature SET is_active = FALSE WHERE id = $1`, nomID)
	repeated, err = repo.CreateWithJournal(secondReq, "CREATE", "Created %s")
	if err != nil || repeated.ID != second.ID {
		t.Fatalf("replay after deactivation = %v, %v, want existing document %s", repeated, err, second.ID)
	}
	inactiveReq := secondReq
	inactiveReq.IdempotencyKey = uuid.New()
	if _, err := repo.CreateWithJournal(inactiveReq, "CREATE", "Created %s"); err == nil {
		t.Fatal("expected new registration in an inactive nomenclature to fail")
	} else if appErr, ok := models.AsAppError(err); !ok || appErr.StatusCode() != 400 {
		t.Fatalf("inactive nomenclature error = %v, want bad request", err)
	}
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id = $1`, []any{nomID}, 3)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1`, []any{userID}, 2)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM document_command_idempotency WHERE principal_id = $1 AND idempotency_key = $2`, []any{userID, inactiveReq.IdempotencyKey}, 0)
}

func TestDocumentRegistrationConcurrencyIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	integrationdb.SeedLetterStaff(t, sqlDB, "Signer", "Executor")
	defer sqlDB.Close()

	db := database.Wrap(sqlDB)
	repo := NewOutgoingDocumentRepository(db)
	repo.SetOutbox(NewOutboxRepository(db))

	userID := uuid.New()
	nomID := uuid.New()
	orgID := uuid.New()

	execSQL(t, sqlDB, `
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic)
		VALUES ($1, 'concurrent_user', 'hash', 'Concurrent', 'User', TRUE)
	`, userID)
	execSQL(t, sqlDB, `
		INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode, next_number)
		VALUES ($1, 'Concurrent letters', '02-02', 2026, ARRAY['outgoing_letter','incoming_letter'], '/', 'index_and_number', 1)
	`, nomID)
	execSQL(t, sqlDB, `
		INSERT INTO organizations (id, name)
		VALUES ($1, 'Concurrent Org')
	`, orgID)

	baseReq := models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
		NomenclatureID:  nomID,
		DocumentTypeID:  models.DocumentTypeLetter,
		RecipientOrgID:  orgID,
		CreatedBy:       userID,
		OutgoingDate:    time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC),
		PagesCount:      1,
		SenderSignatory: "Signer",
		SenderExecutor:  "Executor",
		Addressee:       "Addressee",
	}

	incoming := NewIncomingDocumentRepository(db)
	incoming.SetOutbox(NewOutboxRepository(db))
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	numbers := make(chan string, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 1 {
				doc, err := incoming.CreateWithJournal(models.CreateIncomingDocRequest{
					NomenclatureID: nomID, CreatedBy: userID, IdempotencyKey: uuid.New(), CommandHash: "incoming-hash",
					IncomingDate: baseReq.OutgoingDate, DocumentTypeID: models.DocumentTypeLetter, Content: fmt.Sprintf("incoming-%d", i), PagesCount: 1,
					Correspondents: []models.DocumentCorrespondentRegistration{{RegistrationNumber: fmt.Sprint(i), RegistrationDate: baseReq.OutgoingDate, CorrespondentOrgID: orgID, Position: 1}},
				}, "CREATE", "Created %s")
				if err != nil {
					errs <- err
					return
				}
				numbers <- doc.IncomingNumber
				return
			}
			req := baseReq
			req.IdempotencyKey = uuid.New()
			req.Content = fmt.Sprintf("different-key-%d", i)
			doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")
			if err != nil {
				errs <- err
				return
			}
			numbers <- doc.OutgoingNumber
		}(i)
	}
	wg.Wait()
	close(errs)
	close(numbers)

	for err := range errs {
		if err != nil {
			t.Fatalf("parallel create with different keys: %v", err)
		}
	}

	gotNumbers := make([]string, 0, workers)
	for number := range numbers {
		gotNumbers = append(gotNumbers, number)
	}
	sort.Strings(gotNumbers)
	wantNumbers := []string{"02-02/1", "02-02/2", "02-02/3", "02-02/4", "02-02/5", "02-02/6", "02-02/7", "02-02/8"}
	if strings.Join(gotNumbers, ",") != strings.Join(wantNumbers, ",") {
		t.Fatalf("parallel numbers = %v, want %v", gotNumbers, wantNumbers)
	}
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id = $1`, []any{nomID}, 9)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1 AND kind = 'outgoing_letter'`, []any{userID}, workers/2)

	sharedKey := uuid.New()
	sharedReq := baseReq
	sharedReq.IdempotencyKey = sharedKey
	sharedReq.Content = "shared-key"
	sharedReq.CommandHash = "shared-command-hash"

	const repeats = 6
	var repeatWG sync.WaitGroup
	repeatErrs := make(chan error, repeats)
	ids := make(chan uuid.UUID, repeats)

	for i := 0; i < repeats; i++ {
		repeatWG.Add(1)
		go func() {
			defer repeatWG.Done()
			doc, err := repo.CreateWithJournal(sharedReq, "CREATE", "Created %s")
			if err != nil {
				repeatErrs <- err
				return
			}
			ids <- doc.ID
		}()
	}
	repeatWG.Wait()
	close(repeatErrs)
	close(ids)

	for err := range repeatErrs {
		if err != nil {
			t.Fatalf("parallel create with same key: %v", err)
		}
	}

	var firstID uuid.UUID
	for id := range ids {
		if firstID == uuid.Nil {
			firstID = id
			continue
		}
		if id != firstID {
			t.Fatalf("same idempotency key returned ids %s and %s", firstID, id)
		}
	}
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id = $1`, []any{nomID}, 10)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1 AND kind = 'outgoing_letter'`, []any{userID}, workers/2+1)

	var originalIDs pq.StringArray
	require.NoError(t, sqlDB.QueryRow(`SELECT array_agg(id::text ORDER BY split_part(registration_number,'/',2)::int) FROM documents WHERE nomenclature_id=$1`, nomID).Scan(&originalIDs))
	department := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO departments(id,name) VALUES($1,'Letters')`, department)
	execSQL(t, sqlDB, `UPDATE users SET department_id=$1 WHERE id=$2`, department, userID)
	access := NewDocumentAccessRepository(db)
	var documentIDs []uuid.UUID
	for _, id := range originalIDs {
		documentIDs = append(documentIDs, uuid.MustParse(id))
	}
	before, err := access.GetReadableDocumentIDs(userID, documentIDs)
	require.NoError(t, err)
	require.Empty(t, before)
	execSQL(t, sqlDB, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, nomID)
	after, err := access.GetReadableDocumentIDs(userID, documentIDs)
	require.NoError(t, err)
	require.Len(t, after, workers+1)

	// Inserting before the first letter must move every existing number, including incoming ones.
	insert := baseReq
	insert.IdempotencyKey = uuid.New()
	insert.Content = "admin insert"
	insert.AdminNumberOverride = &models.AdminNumberOverride{Mode: models.AdminNumberModeInsertShift, Number: 1}
	draft, err := repo.CreateWithJournal(insert, "CREATE", "Created %s")
	require.NoError(t, err)
	require.Equal(t, "02-02/1", draft.OutgoingNumber)
	assertScalar(t, sqlDB, `SELECT next_number FROM nomenclature WHERE id=$1`, []any{nomID}, 11)
	assertScalar(t, sqlDB, `SELECT count(*) FROM documents d JOIN unnest($1::uuid[]) WITH ORDINALITY AS o(id,num) ON d.id=o.id
		WHERE d.registration_number='02-02/'||(o.num+1)`, []any{originalIDs}, workers+1)
}

// TestOutboxClaimConcurrencyIntegration verifies the mutual exclusion that a
// sqlmock test cannot prove: two independent workers connected to PostgreSQL
// must not receive the same outbox row.
func TestOutboxClaimConcurrencyIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	defer sqlDB.Close()

	db := database.Wrap(sqlDB)
	outbox := NewOutboxRepository(db)
	event := models.OutboxEvent{
		EventType:        models.OutboxEventJournal,
		DeduplicationKey: "integration-claim-" + uuid.NewString(),
		Payload:          `{"DocumentID":"00000000-0000-0000-0000-000000000000","UserID":"00000000-0000-0000-0000-000000000000","Action":"TEST","Details":"concurrent claim"}`,
	}
	if err := outbox.Enqueue(event); err != nil {
		t.Fatalf("enqueue event: %v", err)
	}

	start := make(chan struct{})
	results := make(chan []models.OutboxEvent, 2)
	errs := make(chan error, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			claimed, err := outbox.ClaimPending(t.Context(), 1)
			errs <- err
			results <- claimed
		}()
	}
	close(start)
	workers.Wait()
	close(errs)
	close(results)

	claimedCount := 0
	for err := range errs {
		if err != nil {
			t.Fatalf("claim pending: %v", err)
		}
	}
	for claimed := range results {
		claimedCount += len(claimed)
	}
	if claimedCount != 1 {
		t.Fatalf("total claimed events = %d, want 1", claimedCount)
	}
}

func TestJournalRetentionFKIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	defer sqlDB.Close()

	userID := uuid.New()
	journalUser := insertIntegrationUser(t, sqlDB, "retention-journal")
	auditUser := insertIntegrationUser(t, sqlDB, "retention-audit")
	// Exclude the executor references created automatically for new users.
	execSQL(t, sqlDB, `DELETE FROM deadline_executors WHERE user_id IN ($1,$2)`, journalUser, auditUser)
	nomID := uuid.New()
	docID := uuid.New()

	execSQL(t, sqlDB, `
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic)
		VALUES ($1, 'retention_user', 'hash', 'Retention', 'User', TRUE)
	`, userID)
	execSQL(t, sqlDB, `
		INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode, next_number)
		VALUES ($1, 'Retention outgoing', '03-03', 2026, ARRAY['outgoing_letter'], '/', 'index_and_number', 1)
	`, nomID)
	execSQL(t, sqlDB, `
		INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by) VALUES ($1, 'outgoing_letter', $2, '03-03/1', DATE '2026-05-28', $3, 'retention', 1, $4)`,
		docID, nomID, models.DocumentTypeLetter, userID)
	execSQL(t, sqlDB, `
		INSERT INTO outgoing_document_details (document_id, sender_signatory, sender_executor, recipient_org_id, addressee) VALUES ($1, NULL,NULL,$2,NULL)`,
		docID, insertOrganization(t, sqlDB, "Retention Org"))
	execSQL(t, sqlDB, `
		INSERT INTO document_journal (document_id, user_id, action, details)
		VALUES ($1, $2, 'CREATE', 'retention check')
	`, docID, journalUser)
	execSQL(t, sqlDB, `
		INSERT INTO admin_audit_log (user_name, action, details)
		VALUES ('Retention User', 'USER_UPDATE', 'retention check')
	`)

	checkFK := func(query, constraint string, id uuid.UUID) {
		t.Helper()
		_, err := sqlDB.Exec(query, id)
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("23001"), pgErr.Code)
		require.Equal(t, constraint, pgErr.Constraint)
	}
	checkFK(`DELETE FROM documents WHERE id=$1`, "document_journal_document_id_fkey", docID)
	checkFK(`DELETE FROM users WHERE id=$1`, "document_journal_user_id_fkey", journalUser)
	execSQL(t, sqlDB, `DELETE FROM users WHERE id=$1`, auditUser)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM document_journal WHERE document_id=$1 AND user_id=$2`, []any{docID, journalUser}, 1)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM admin_audit_log WHERE user_name='Retention User'`, nil, 1)
}

func TestDatabaseConstraintsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	defer sqlDB.Close()

	userID := uuid.New()
	nomID := uuid.New()
	orgID := uuid.New()
	docID := uuid.New()

	execSQL(t, sqlDB, `
		INSERT INTO users (id, login, password_hash, last_name, first_name, no_patronymic)
		VALUES ($1, 'constraint_user', 'hash', 'Constraint', 'User', TRUE)
	`, userID)
	execSQL(t, sqlDB, `
		INSERT INTO organizations (id, name)
		VALUES ($1, 'Constraint Org')
	`, orgID)
	execSQL(t, sqlDB, `
		INSERT INTO nomenclature (id, name, index, year, kind_codes, separator, numbering_mode, next_number)
		VALUES ($1, 'Constraint outgoing', '04-04', 2026, ARRAY['outgoing_letter'], '/', 'index_and_number', 1)
	`, nomID)
	execSQL(t, sqlDB, `
		INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by) VALUES ($1, 'outgoing_letter', $2, '04-04/1', DATE '2026-05-28', $3, 'constraint', 1, $4)`,
		docID, nomID, models.DocumentTypeLetter, userID)

	_, err := sqlDB.Exec(`
		INSERT INTO documents (kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by) VALUES ('outgoing_letter', $1, '04-04/1', DATE '2026-12-31', $2, 'duplicate number', 1, $3)`,
		nomID, models.DocumentTypeLetter, userID)
	var pgErr *pq.Error
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, pq.ErrorCode("23505"), pgErr.Code)
	require.Equal(t, "idx_documents_case_registration_number", pgErr.Constraint)

	incomingNom := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Constraint incoming','04-04-IN',2026,ARRAY['incoming_letter'])`, incomingNom)
	execSQL(t, sqlDB, `INSERT INTO documents(kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
		VALUES('incoming_letter',$1,'04-04/1','2026-05-28',$2,'another kind',$3)`, incomingNom, models.DocumentTypeLetter, userID)
	otherCase := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Other outgoing','04-04',2026,ARRAY['outgoing_letter'])`, otherCase)
	_, err = sqlDB.Exec(`INSERT INTO nomenclature(name,index,year,kind_codes) VALUES('Other outgoing','another',2026,ARRAY['outgoing_letter'])`)
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "nomenclature_name_year_outgoing_letter", pgErr.Constraint)
	for _, codes := range []pq.StringArray{{"incoming_letter", "incoming_letter"}, {"unknown"}, {}} {
		_, err = sqlDB.Exec(`INSERT INTO nomenclature(name,index,year,kind_codes) VALUES('Invalid','01',2026,$1)`, codes)
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("23514"), pgErr.Code)
	}
	execSQL(t, sqlDB, `
		INSERT INTO documents (kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, created_by) VALUES ('outgoing_letter', $1, '04-04/1', DATE '2026-05-28', $2, 'another case', 1, $3)`,
		otherCase, models.DocumentTypeLetter, userID)
	assertScalar(t, sqlDB, `SELECT COUNT(*) FROM documents WHERE created_by = $1`, []any{userID}, 3)

}

func TestValidateIntegrationDSNRequiresSafeDatabaseName(t *testing.T) {
	for _, dsn := range []string{
		"postgres://user:pass@localhost:5432/docflow_test_123?sslmode=disable",
		"host=localhost port=5432 user=user password=pass dbname=docflow_regression sslmode=disable",
	} {
		if err := integrationdb.ValidateDSN(dsn); err != nil {
			t.Fatalf("expected safe DSN %q, got error: %v", dsn, err)
		}
	}

	for _, dsn := range []string{
		"postgres://user:pass@localhost:5432/docflow?sslmode=disable",
		"host=localhost port=5432 user=user password=pass dbname=postgres sslmode=disable",
		"host=localhost port=5432 user=user password=pass sslmode=disable",
	} {
		if err := integrationdb.ValidateDSN(dsn); err == nil {
			t.Fatalf("expected unsafe DSN %q to be rejected", dsn)
		}
	}
}

func execSQL(t testing.TB, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %s: %v", strings.TrimSpace(query), err)
	}
}

func insertOrganization(t *testing.T, db *sql.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	execSQL(t, db, `
		INSERT INTO organizations (id, name)
		VALUES ($1, $2)
	`, id, name)
	return id
}

func assertScalar(t *testing.T, db *sql.DB, query string, args []any, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow(query, args...).Scan(&got); err != nil {
		t.Fatalf("query scalar %s: %v", strings.TrimSpace(query), err)
	}
	if got != want {
		t.Fatalf("scalar %s = %d, want %d", strings.TrimSpace(query), got, want)
	}
}

func TestIndependentCaseNumbersIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	wrapped := database.Wrap(db)
	repo := NewOutgoingDocumentRepository(wrapped)
	repo.SetOutbox(NewOutboxRepository(wrapped))
	user := insertIntegrationUser(t, db, "registrar")
	org := insertOrganization(t, db, "Получатель")
	cases := []uuid.UUID{uuid.New(), uuid.New()}
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes,numbering_mode)
        VALUES($1,'Переписка','',2026,ARRAY['outgoing_letter'],'number_only'),($2,'Обращения','',2026,ARRAY['outgoing_letter'],'number_only')`, cases[0], cases[1])
	execSQL(t, db, "INSERT INTO resolution_authors(name) VALUES('Автор')")
	register := func(id uuid.UUID, override *models.AdminNumberOverride) *models.OutgoingDocument {
		doc, err := repo.CreateWithJournal(models.CreateOutgoingDocRequest{
			NomenclatureID: id, IdempotencyKey: uuid.New(), CommandHash: "registration",
			CreatedBy: user, RecipientOrgID: org, OutgoingDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			DocumentTypeID: models.DocumentTypeLetter, Content: "Письмо", PagesCount: 1,
			SenderSignatory: "Автор", SenderExecutor: "Исполнитель", AdminNumberOverride: override,
		}, "CREATE", "Документ %s")
		require.NoError(t, err)
		return doc
	}
	first, other := register(cases[0], nil), register(cases[1], nil)
	require.Equal(t, "1", first.OutgoingNumber)
	require.Equal(t, "1", other.OutgoingNumber)
	inserted := register(cases[0], &models.AdminNumberOverride{Mode: models.AdminNumberModeInsertShift, Number: 1})
	require.Equal(t, "1", inserted.OutgoingNumber)
	shifted, err := repo.GetByID(first.ID)
	require.NoError(t, err)
	require.Equal(t, "2", shifted.OutgoingNumber)
	unchanged, err := repo.GetByID(other.ID)
	require.NoError(t, err)
	require.Equal(t, "1", unchanged.OutgoingNumber)
	require.Equal(t, "2", register(cases[1], nil).OutgoingNumber)
	require.Equal(t, "3", register(cases[0], nil).OutgoingNumber)
}
