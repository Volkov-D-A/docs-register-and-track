package repository

import (
	"database/sql"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutgoingDocumentRepository_GetByID(t *testing.T) {
	// Получение исходящего документа по его ID со всеми связанными справочниками
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	now := time.Now()

	expectedQuery := `SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)WHERE d.id = \$1 AND d.kind = \$2`

	t.Run("success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"id", "nomenclature_id", "nomenclature_name",
			"registration_number", "registration_date",
			"document_type",
			"content", "pages_count", "attachment_pages_count",
			"sender_signatory", "sender_executor",
			"recipient_org_id", "recipient_org_name", "addressee",
			"created_by_name",
			"created_at", "updated_at",
		}).AddRow(
			docID, uuid.New(), "01-01 — Дело 1",
			"ИСХ-123", now,
			models.DocumentTypeLetter,
			"Содержание", 5, 2,
			"Иванов И.И.", "Петров П.П.",
			uuid.New(), "Орг 2", "Сидоров С.С.",
			"Создатель",
			now, now,
		)

		mock.ExpectQuery(expectedQuery).WithArgs(docID, models.DocumentKindOutgoingLetter).WillReturnRows(rows)

		doc, err := repo.GetByID(docID)
		require.NoError(t, err)
		require.NotNil(t, doc)
		assert.Equal(t, docID, doc.ID)
		assert.Equal(t, "ИСХ-123", doc.OutgoingNumber)
		assert.Equal(t, "Содержание", doc.Content)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		mock.ExpectQuery(expectedQuery).WithArgs(docID, models.DocumentKindOutgoingLetter).WillReturnError(sql.ErrNoRows)

		doc, err := repo.GetByID(docID)
		require.NoError(t, err)
		require.Nil(t, doc)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestOutgoingDocumentRepository_Create(t *testing.T) {
	// Создание новой карточки исходящего документа
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(repo.db))
	docID := uuid.New()
	now := time.Now()

	req := models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
		NomenclatureID: uuid.New(),
		IdempotencyKey: uuid.New(),
		CreatedBy:      uuid.New(),
		OutgoingNumber: "ИСХ-001",
		OutgoingDate:   now,
		DocumentTypeID: models.DocumentTypeLetter,
		RecipientOrgID: uuid.New(),
		Content:        "Текст",
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
	mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
		WithArgs(req.NomenclatureID).
		WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
			AddRow("01-01", "/", "manual_only", 1, "{"+string(models.DocumentKindOutgoingLetter)+"}", true))
	mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
		models.DocumentKindOutgoingLetter, req.NomenclatureID, req.OutgoingNumber, req.OutgoingDate, req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.CreatedBy,
	).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(docID))
	mock.ExpectExec(`INSERT INTO outgoing_document_details`).WithArgs(
		docID,
		req.SenderSignatory, req.SenderExecutor,
		req.RecipientOrgID, req.Addressee,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(models.OutboxEventJournal, "outgoing:"+docID.String()+":create:journal", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	expectDocumentCommandCompletion(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash, docID)
	mock.ExpectCommit()

	// После Create идет вызов GetByID
	expectedQuery := `SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)WHERE d.id = \$1 AND d.kind = \$2`

	rows := sqlmock.NewRows([]string{
		"id", "nomenclature_id", "nomenclature_name",
		"registration_number", "registration_date",
		"document_type",
		"content", "pages_count", "attachment_pages_count",
		"sender_signatory", "sender_executor",
		"recipient_org_id", "recipient_org_name", "addressee",
		"created_by_name",
		"created_at", "updated_at",
	}).AddRow(
		docID, uuid.New(), "01-01", "ИСХ-001", now,
		models.DocumentTypeLetter, "Текст", 0, 0, "", "",
		req.RecipientOrgID, "", "", "", now, now,
	)

	mock.ExpectQuery(expectedQuery).WithArgs(docID, models.DocumentKindOutgoingLetter).WillReturnRows(rows)

	doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")
	require.NoError(t, err)
	require.NotNil(t, doc)
	assert.Equal(t, docID, doc.ID)
	assert.Equal(t, "ИСХ-001", doc.OutgoingNumber)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutgoingDocumentRepository_CreateValidationErrors(t *testing.T) {
	t.Run("invalid document type", func(t *testing.T) {
		db, _, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))

		doc, err := repo.CreateWithJournal(models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash", DocumentTypeID: "unknown"}, "CREATE", "Created %s")
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "неверный тип документа")
	})

	t.Run("missing idempotency key", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))
		mock.ExpectBegin()
		mock.ExpectRollback()

		doc, err := repo.CreateWithJournal(models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
			NomenclatureID: uuid.New(),
			CreatedBy:      uuid.New(),
			DocumentTypeID: models.DocumentTypeLetter,
		}, "CREATE", "Created %s")

		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "отсутствует ключ идемпотентности")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestOutgoingDocumentRepository_CreateRootInsertErrors(t *testing.T) {
	tests := []struct {
		name       string
		insertErr  error
		wantErr    string
		wantAppErr bool
	}{
		{
			name:       "registration number conflict",
			insertErr:  &pq.Error{Code: "23505", Constraint: "idx_documents_case_registration_number"},
			wantErr:    "документ с таким регистрационным номером уже существует",
			wantAppErr: true,
		},
		{
			name:      "generic root insert error",
			insertErr: sql.ErrConnDone,
			wantErr:   "failed to create document root",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			repo := NewOutgoingDocumentRepository(database.Wrap(db))
			req := models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
				NomenclatureID: uuid.New(),
				IdempotencyKey: uuid.New(),
				CreatedBy:      uuid.New(),
				OutgoingNumber: "ИСХ-002",
				OutgoingDate:   time.Now(),
				DocumentTypeID: models.DocumentTypeLetter,
				Content:        "Текст",
				RecipientOrgID: uuid.New(),
			}

			mock.ExpectBegin()
			expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
			mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
				WithArgs(req.NomenclatureID).
				WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
					AddRow("02-01", "/", "manual_only", 1, "{"+string(models.DocumentKindOutgoingLetter)+"}", true))
			mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
				models.DocumentKindOutgoingLetter,
				req.NomenclatureID,

				req.OutgoingNumber,
				req.OutgoingDate,
				req.DocumentTypeID,
				req.Content,
				req.PagesCount,
				req.AttachmentPagesCount,
				req.CreatedBy,
			).WillReturnError(tt.insertErr)
			mock.ExpectRollback()

			doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")

			require.Error(t, err)
			assert.Nil(t, doc)
			assert.Contains(t, err.Error(), tt.wantErr)
			if tt.wantAppErr {
				appErr, ok := models.AsAppError(err)
				require.True(t, ok)
				assert.Equal(t, "CONFLICT", appErr.Kind)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOutgoingDocumentRepository_CreateDetailsInsertError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	req := models.CreateOutgoingDocRequest{CommandHash: "repository-fixture-hash",
		NomenclatureID: uuid.New(),
		IdempotencyKey: uuid.New(),
		CreatedBy:      uuid.New(),
		OutgoingNumber: "ИСХ-003",
		OutgoingDate:   time.Now(),
		DocumentTypeID: models.DocumentTypeLetter,
		Content:        "Текст",
		RecipientOrgID: uuid.New(),
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
	mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
		WithArgs(req.NomenclatureID).
		WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
			AddRow("02-01", "/", "manual_only", 1, "{"+string(models.DocumentKindOutgoingLetter)+"}", true))
	mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
		models.DocumentKindOutgoingLetter,
		req.NomenclatureID,

		req.OutgoingNumber,
		req.OutgoingDate,
		req.DocumentTypeID,
		req.Content,
		req.PagesCount,
		req.AttachmentPagesCount,
		req.CreatedBy,
	).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(docID))
	mock.ExpectExec(`INSERT INTO outgoing_document_details`).WithArgs(
		docID,

		req.SenderSignatory,
		req.SenderExecutor,
		req.RecipientOrgID,
		req.Addressee,
	).WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()

	doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")

	require.Error(t, err)
	assert.Nil(t, doc)
	assert.Contains(t, err.Error(), "failed to create outgoing document details")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutgoingDocumentRepository_GetList(t *testing.T) {
	// Получение списка исходящих документов с фильтрацией (по номенклатуре) и пагинацией
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	now := time.Now()

	t.Run("success with filters", func(t *testing.T) {
		filter := models.OutgoingDocumentFilter{
			NomenclatureIDs: []string{uuid.New().String()},

			PageSize: 10,
		}

		// Data query
		rows := sqlmock.NewRows([]string{
			"id", "nomenclature_id", "nomenclature_name",
			"registration_number", "registration_date",
			"document_type",
			"content", "pages_count", "attachment_pages_count",
			"sender_signatory", "sender_executor",
			"recipient_org_id", "recipient_org_name", "addressee",
			"created_by_name",
			"created_at", "updated_at",
		}).AddRow(
			uuid.New(), uuid.New(), "01-01", "ИСХ-001", now,
			models.DocumentTypeLetter, "Текст", 0, 0, "", "",
			uuid.New(), "", "", "", now, now,
		)

		expectedSelectBase := `SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)`
		mock.ExpectQuery(expectedSelectBase).WillReturnRows(rows)

		res, err := repo.GetList(filter)
		require.NoError(t, err)
		require.NotNil(t, res)

		assert.Len(t, res.Items, 1)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("cursor pagination skips count and returns continuation", func(t *testing.T) {
		firstID, secondID := uuid.New(), uuid.New()
		rows := sqlmock.NewRows([]string{
			"id", "nomenclature_id", "nomenclature_name",
			"registration_number", "registration_date",
			"document_type", "content", "pages_count", "attachment_pages_count",
			"sender_signatory", "sender_executor",
			"recipient_org_id", "recipient_org_name", "addressee",
			"created_by_name", "created_at", "updated_at",
		}).
			AddRow(firstID, uuid.New(), "01-01", "ИСХ-002", now, models.DocumentTypeLetter, "Текст", 0, 0, "", "", uuid.New(), "", "", "", now, now).
			AddRow(secondID, uuid.New(), "01-01", "ИСХ-001", now.Add(-time.Second), models.DocumentTypeLetter, "Текст", 0, 0, "", "", uuid.New(), "", "", "", now.Add(-time.Second), now)
		mock.ExpectQuery(`SELECT(.*)FROM documents d(.*)LIMIT \$[0-9]+`).WillReturnRows(rows)

		res, err := repo.GetList(models.OutgoingDocumentFilter{PageSize: 1})
		require.NoError(t, err)
		require.Len(t, res.Items, 1)
		assert.True(t, res.HasMore)
		assert.NotEmpty(t, res.NextCursor)

		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("data database error", func(t *testing.T) {
		filter := models.OutgoingDocumentFilter{}

		mock.ExpectQuery(`SELECT`).WillReturnError(sql.ErrConnDone)

		res, err := repo.GetList(filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to get outgoing documents")
		assert.Nil(t, res)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with broad filters and pagination limits", func(t *testing.T) {
		filter := models.OutgoingDocumentFilter{
			AccessScope: &models.DocumentAccessScope{
				UserID: uuid.New().String(),
			},
			NomenclatureIDs: []string{uuid.New().String(), uuid.New().String()},
			DocumentTypeID:  string(models.DocumentTypeContract),
			OrgID:           uuid.New().String(),
			DateFrom:        "2026-01-01",
			DateTo:          "2026-12-31",
			Search:          "важно",
			OutgoingNumber:  "ИСХ",
			RecipientName:   "Ромашка",

			PageSize: 500,
		}

		mock.ExpectQuery(`SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)`).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "nomenclature_id", "nomenclature_name",
				"registration_number", "registration_date",
				"document_type",
				"content", "pages_count", "attachment_pages_count",
				"sender_signatory", "sender_executor",
				"recipient_org_id", "recipient_org_name", "addressee",
				"created_by_name",
				"created_at", "updated_at",
			}))

		res, err := repo.GetList(filter)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Empty(t, res.Items)

		assert.Equal(t, 100, res.PageSize)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with default pagination", func(t *testing.T) {

		mock.ExpectQuery(`SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)`).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "nomenclature_id", "nomenclature_name",
				"registration_number", "registration_date",
				"document_type",
				"content", "pages_count", "attachment_pages_count",
				"sender_signatory", "sender_executor",
				"recipient_org_id", "recipient_org_name", "addressee",
				"created_by_name",
				"created_at", "updated_at",
			}))

		res, err := repo.GetList(models.OutgoingDocumentFilter{})
		require.NoError(t, err)
		require.NotNil(t, res)

		assert.Equal(t, 20, res.PageSize)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestOutgoingDocumentRepository_Update(t *testing.T) {
	// Обновление данных существующего исходящего документа
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	now := time.Now()

	req := models.UpdateOutgoingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
		ID:             docID,
		DocumentTypeID: models.DocumentTypeLetter,
		RecipientOrgID: uuid.New(),
		Content:        "Обновленный текст",
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
	expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindOutgoingLetter)
	mock.ExpectExec(`UPDATE documents SET`).WithArgs(
		req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.OutgoingDate, req.ID, models.DocumentKindOutgoingLetter,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE outgoing_document_details SET`).WithArgs(
		req.SenderSignatory, req.SenderExecutor,
		req.RecipientOrgID, req.Addressee, req.ID,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	expectDocumentCommandCompletion(mock, req.ActorID, "documents.update:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash, docID)
	mock.ExpectCommit()

	// После Update идет вызов GetByID
	expectedQuery := `SELECT(.*)FROM documents d(.*)JOIN outgoing_document_details out ON out.document_id = d.id(.*)WHERE d.id = \$1 AND d.kind = \$2`
	rows := sqlmock.NewRows([]string{
		"id", "nomenclature_id", "nomenclature_name",
		"registration_number", "registration_date",
		"document_type",
		"content", "pages_count", "attachment_pages_count",
		"sender_signatory", "sender_executor",
		"recipient_org_id", "recipient_org_name", "addressee",
		"created_by_name",
		"created_at", "updated_at",
	}).AddRow(
		docID, uuid.New(), "01-01", "ИСХ-001", now,
		models.DocumentTypeLetter, "Обновленный текст", 0, 0, "", "",
		uuid.New(), "", "", "", now, now,
	)

	mock.ExpectQuery(expectedQuery).WithArgs(docID, models.DocumentKindOutgoingLetter).WillReturnRows(rows)

	doc, err := repo.UpdateWithOutbox(req, nil)
	require.NoError(t, err)
	require.NotNil(t, doc)
	assert.Equal(t, docID, doc.ID)
	assert.Equal(t, "Обновленный текст", doc.Content)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutgoingDocumentRepositoryUpdateWithOutboxRollsBackOnEnqueueFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewOutgoingDocumentRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(database.Wrap(db)))
	req := models.UpdateOutgoingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(), ID: uuid.New(), DocumentTypeID: models.DocumentTypeLetter, Content: "новый текст", RecipientOrgName: "Новый получатель"}
	event := models.OutboxEvent{EventType: models.OutboxEventJournal, DeduplicationKey: "outgoing:" + req.ID.String() + ":update", Payload: `{}`}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
	expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindOutgoingLetter)
	mock.ExpectExec(`UPDATE documents SET`).WithArgs(req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.OutgoingDate, req.ID, models.DocumentKindOutgoingLetter).WillReturnResult(sqlmock.NewResult(1, 1))
	recipientID := uuid.New()
	mock.ExpectQuery(`SELECT id, name FROM organizations WHERE name = \$1`).WithArgs(req.RecipientOrgName).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}))
	mock.ExpectQuery(`INSERT INTO organizations`).WithArgs(req.RecipientOrgName).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(recipientID))
	mock.ExpectExec(`UPDATE outgoing_document_details SET`).WithArgs(req.SenderSignatory, req.SenderExecutor, recipientID, req.Addressee, req.ID).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(event.EventType, event.DeduplicationKey, event.Payload).WillReturnError(assert.AnError)
	mock.ExpectRollback()

	_, err = repo.UpdateWithOutbox(req, []models.OutboxEvent{event})
	require.ErrorIs(t, err, assert.AnError)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutgoingDocumentRepository_UpdateErrors(t *testing.T) {
	t.Run("invalid document type", func(t *testing.T) {
		db, _, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))

		doc, err := repo.UpdateWithOutbox(models.UpdateOutgoingDocRequest{CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(), DocumentTypeID: "unknown"}, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "неверный тип документа")
	})

	t.Run("begin transaction error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))
		mock.ExpectBegin().WillReturnError(sql.ErrConnDone)

		doc, err := repo.UpdateWithOutbox(models.UpdateOutgoingDocRequest{CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(), DocumentTypeID: models.DocumentTypeLetter}, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "failed to begin transaction")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("root update error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))
		req := models.UpdateOutgoingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
			ID:             uuid.New(),
			DocumentTypeID: models.DocumentTypeLetter,
			Content:        "Текст",
		}

		mock.ExpectBegin()
		expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
		expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindOutgoingLetter)
		mock.ExpectExec(`UPDATE documents SET`).
			WithArgs(req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.OutgoingDate, req.ID, models.DocumentKindOutgoingLetter).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		doc, err := repo.UpdateWithOutbox(req, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "failed to update document root")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("details update error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewOutgoingDocumentRepository(database.Wrap(db))
		req := models.UpdateOutgoingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
			ID:             uuid.New(),
			DocumentTypeID: models.DocumentTypeLetter,
			Content:        "Текст",
			RecipientOrgID: uuid.New(),
		}

		mock.ExpectBegin()
		expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindOutgoingLetter), req.IdempotencyKey, req.CommandHash)
		expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindOutgoingLetter)
		mock.ExpectExec(`UPDATE documents SET`).
			WithArgs(req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.OutgoingDate, req.ID, models.DocumentKindOutgoingLetter).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE outgoing_document_details SET`).
			WithArgs(

				req.SenderSignatory,
				req.SenderExecutor,
				req.RecipientOrgID,
				req.Addressee,
				req.ID,
			).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		doc, err := repo.UpdateWithOutbox(req, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "failed to update outgoing document details")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
