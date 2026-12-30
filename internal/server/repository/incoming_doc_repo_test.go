package repository

import (
	"database/sql"
	"regexp"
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

func TestIncomingDocumentRepository_GetByID(t *testing.T) {
	// Получение входящего документа по его ID с подгрузкой всех связей
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewIncomingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	now := time.Now()

	expectedQuery := incomingDocSelectBase + " WHERE d.id = $1"

	t.Run("success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"id", "nomenclature_id", "nomenclature_name",
			"registration_number", "registration_date",
			"document_type",
			"content", "pages_count", "attachment_pages_count",
			"sender_signatory", "signatory_organization",
			"created_by_name",
			"created_at", "updated_at",
		}).AddRow(
			docID, uuid.New(), "01-01 — Дело 1",
			"ВХ-123", now,
			models.DocumentTypeLetter,
			"Содержание документа", 5, 2,
			"Иванов И.И.", "Орг 1",
			"Создатель",
			now, now,
		)

		mock.ExpectQuery(regexp.QuoteMeta(expectedQuery)).WithArgs(docID).WillReturnRows(rows)
		mock.ExpectQuery(`SELECT cr\.id, cr\.document_id, cr\.registration_number, cr\.registration_date`).WithArgs(docID).WillReturnRows(sqlmock.NewRows([]string{
			"id", "document_id", "registration_number", "registration_date", "correspondent_org_id", "name", "position",
		}).AddRow(uuid.New(), docID, "ИСХ-123", now, uuid.New(), "Орг 1", 1))
		mock.ExpectQuery(`SELECT resolution, resolution_author, resolution_executors`).WithArgs(docID).WillReturnRows(sqlmock.NewRows([]string{
			"resolution", "resolution_author", "resolution_executors",
		}).AddRow("В работу", "Директор", "Петров П.П."))

		doc, err := repo.GetByID(docID)
		require.NoError(t, err)
		require.NotNil(t, doc)
		assert.Equal(t, docID, doc.ID)
		assert.Equal(t, "ВХ-123", doc.IncomingNumber)
		assert.Equal(t, "Содержание документа", doc.Content)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		mock.ExpectQuery(regexp.QuoteMeta(expectedQuery)).WithArgs(docID).WillReturnError(sql.ErrNoRows)

		doc, err := repo.GetByID(docID)
		require.NoError(t, err)
		require.Nil(t, doc)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestReplaceResolution(t *testing.T) {
	t.Run("delete error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		docID := uuid.New()
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM document_resolutions`).
			WithArgs(docID).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		tx, err := db.Begin()
		require.NoError(t, err)
		err = replaceResolution(tx, docID, nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to clear document resolutions")
		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("insert error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		docID := uuid.New()
		resolution := "Рассмотреть"
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM document_resolutions`).
			WithArgs(docID).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO document_resolutions`).
			WithArgs(docID, &resolution, nil, nil, 1).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		tx, err := db.Begin()
		require.NoError(t, err)
		err = replaceResolution(tx, docID, &resolution, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to save document resolution")
		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIncomingDocumentRepository_Create(t *testing.T) {
	// Регистрация нового входящего документа в БД
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewIncomingDocumentRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(repo.db))
	docID := uuid.New()
	now := time.Now()

	req := models.CreateIncomingDocRequest{CommandHash: "repository-fixture-hash",
		NomenclatureID: uuid.New(),
		IdempotencyKey: uuid.New(),
		CreatedBy:      uuid.New(),
		IncomingNumber: "ВХ-001",
		IncomingDate:   now,
		DocumentTypeID: models.DocumentTypeLetter,
		Content:        "Текст",
		Correspondents: []models.DocumentCorrespondentRegistration{{
			RegistrationNumber: "ИСХ-001",
			RegistrationDate:   now,
			CorrespondentOrgID: uuid.New(),
			Position:           1,
		}},
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
	mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
		WithArgs(req.NomenclatureID).
		WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
			AddRow("01-01", "/", "manual_only", 1, "{"+string(models.DocumentKindIncomingLetter)+"}", true))
	mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
		models.DocumentKindIncomingLetter, req.NomenclatureID, req.IncomingNumber, req.IncomingDate, req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.CreatedBy,
	).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(docID))
	mock.ExpectExec(`DELETE FROM document_correspondent_registrations`).WithArgs(docID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO document_correspondent_registrations`).WithArgs(
		docID, req.Correspondents[0].RegistrationNumber, req.Correspondents[0].RegistrationDate, req.Correspondents[0].CorrespondentOrgID, req.Correspondents[0].Position,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO incoming_document_details`).WithArgs(
		docID,
		req.SenderSignatory, nil,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`DELETE FROM document_resolutions`).WithArgs(docID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(models.OutboxEventJournal, "incoming:"+docID.String()+":create:journal", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	expectDocumentCommandCompletion(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash, docID)
	mock.ExpectCommit()

	// После Create идет вызов GetByID
	expectedQuery := incomingDocSelectBase + " WHERE d.id = $1"
	rows := sqlmock.NewRows([]string{
		"id", "nomenclature_id", "nomenclature_name",
		"registration_number", "registration_date",
		"document_type",
		"content", "pages_count", "attachment_pages_count",
		"sender_signatory", "signatory_organization",
		"created_by_name",
		"created_at", "updated_at",
	}).AddRow(
		docID, uuid.New(), "01-01", "ВХ-001", now,
		models.DocumentTypeLetter, "Текст", 0, 0, "",
		"", "", now, now,
	)

	mock.ExpectQuery(regexp.QuoteMeta(expectedQuery)).WithArgs(docID).WillReturnRows(rows)
	mock.ExpectQuery(`SELECT cr\.id, cr\.document_id, cr\.registration_number, cr\.registration_date`).WithArgs(docID).WillReturnRows(sqlmock.NewRows([]string{
		"id", "document_id", "registration_number", "registration_date", "correspondent_org_id", "name", "position",
	}).AddRow(uuid.New(), docID, "ИСХ-001", now, req.Correspondents[0].CorrespondentOrgID, "Орг 1", 1))
	mock.ExpectQuery(`SELECT resolution, resolution_author, resolution_executors`).WithArgs(docID).WillReturnError(sql.ErrNoRows)

	doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")
	require.NoError(t, err)
	require.NotNil(t, doc)
	assert.Equal(t, docID, doc.ID)
	assert.Equal(t, "ВХ-001", doc.IncomingNumber)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIncomingDocumentRepository_CreateValidationErrors(t *testing.T) {
	t.Run("invalid document type", func(t *testing.T) {
		db, _, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewIncomingDocumentRepository(database.Wrap(db))

		doc, err := repo.CreateWithJournal(models.CreateIncomingDocRequest{CommandHash: "repository-fixture-hash", DocumentTypeID: "unknown"}, "CREATE", "Created %s")
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "неверный тип документа")
	})

	t.Run("missing idempotency key", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewIncomingDocumentRepository(database.Wrap(db))
		mock.ExpectBegin()
		mock.ExpectRollback()

		doc, err := repo.CreateWithJournal(models.CreateIncomingDocRequest{CommandHash: "repository-fixture-hash",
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

func TestIncomingDocumentRepository_CreateRootInsertErrors(t *testing.T) {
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

			repo := NewIncomingDocumentRepository(database.Wrap(db))
			req := models.CreateIncomingDocRequest{CommandHash: "repository-fixture-hash",
				NomenclatureID: uuid.New(),
				IdempotencyKey: uuid.New(),
				CreatedBy:      uuid.New(),
				IncomingNumber: "ВХ-002",
				IncomingDate:   time.Now(),
				DocumentTypeID: models.DocumentTypeLetter,
				Content:        "Текст",
			}

			mock.ExpectBegin()
			expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
			mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
				WithArgs(req.NomenclatureID).
				WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
					AddRow("01-01", "/", "manual_only", 1, "{"+string(models.DocumentKindIncomingLetter)+"}", true))
			mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
				models.DocumentKindIncomingLetter,
				req.NomenclatureID,

				req.IncomingNumber,
				req.IncomingDate,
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

func TestIncomingDocumentRepository_CreateDetailsInsertError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewIncomingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	req := models.CreateIncomingDocRequest{CommandHash: "repository-fixture-hash",
		NomenclatureID: uuid.New(),
		IdempotencyKey: uuid.New(),
		CreatedBy:      uuid.New(),
		IncomingNumber: "ВХ-003",
		IncomingDate:   time.Now(),
		DocumentTypeID: models.DocumentTypeLetter,
		Content:        "Текст",
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.CreatedBy, "documents.register:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
	mock.ExpectQuery(`SELECT index, separator, numbering_mode, next_number, kind_codes, is_active\s+FROM nomenclature\s+WHERE id = \$1\s+FOR UPDATE`).
		WithArgs(req.NomenclatureID).
		WillReturnRows(sqlmock.NewRows([]string{"index", "separator", "numbering_mode", "next_number", "kind_codes", "is_active"}).
			AddRow("01-01", "/", "manual_only", 1, "{"+string(models.DocumentKindIncomingLetter)+"}", true))
	mock.ExpectQuery(`INSERT INTO documents`).WithArgs(
		models.DocumentKindIncomingLetter,
		req.NomenclatureID,

		req.IncomingNumber,
		req.IncomingDate,
		req.DocumentTypeID,
		req.Content,
		req.PagesCount,
		req.AttachmentPagesCount,
		req.CreatedBy,
	).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(docID))
	mock.ExpectExec(`DELETE FROM document_correspondent_registrations`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO incoming_document_details`).WithArgs(
		docID,

		req.SenderSignatory, nil,
	).WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()

	doc, err := repo.CreateWithJournal(req, "CREATE", "Created %s")

	require.Error(t, err)
	assert.Nil(t, doc)
	assert.Contains(t, err.Error(), "failed to create incoming document details")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIncomingDocumentRepository_GetList(t *testing.T) {
	// Получение списка входящих документов с фильтрацией (по номенклатуре) и пагинацией
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewIncomingDocumentRepository(database.Wrap(db))
	now := time.Now()

	t.Run("success with filters", func(t *testing.T) {
		docID := uuid.New()
		docID2 := uuid.New()
		filter := models.DocumentFilter{
			NomenclatureIDs: []string{uuid.New().String()},

			PageSize: 10,
		}

		// Data query
		rows := sqlmock.NewRows([]string{
			"id", "nomenclature_id", "nomenclature_name",
			"registration_number", "registration_date",
			"document_type",
			"content", "pages_count", "attachment_pages_count",
			"sender_signatory", "signatory_organization",
			"created_by_name",
			"created_at", "updated_at",
		}).AddRow(
			docID, uuid.New(), "01-01", "ВХ-001", now,
			models.DocumentTypeLetter, "Текст", 0, 0, "",
			"", "", now, now,
		).AddRow(
			docID2, uuid.New(), "01-02", "ВХ-002", now,
			models.DocumentTypeLetter, "Текст 2", 1, 0, "",
			"", "", now, now,
		)
		mock.ExpectQuery(regexp.QuoteMeta(incomingDocSelectBase)).WillReturnRows(rows)
		mock.ExpectQuery(`SELECT cr\.id, cr\.document_id, cr\.registration_number, cr\.registration_date`).WithArgs(sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{
			"id", "document_id", "registration_number", "registration_date", "correspondent_org_id", "name", "position",
		}).AddRow(uuid.New(), docID, "ИСХ-001", now, uuid.New(), "Орг 1", 1))
		mock.ExpectQuery(`SELECT document_id, resolution, resolution_author, resolution_executors`).WithArgs(sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{
			"document_id", "resolution", "resolution_author", "resolution_executors",
		}))

		res, err := repo.GetList(filter)
		require.NoError(t, err)
		require.NotNil(t, res)

		assert.Len(t, res.Items, 2)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("data database error", func(t *testing.T) {
		filter := models.DocumentFilter{}

		mock.ExpectQuery(regexp.QuoteMeta(incomingDocSelectBase)).WillReturnError(sql.ErrConnDone)

		res, err := repo.GetList(filter)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to get incoming documents")
		assert.Nil(t, res)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with broad filters and pagination limits", func(t *testing.T) {
		filter := models.DocumentFilter{
			AccessScope: &models.DocumentAccessScope{
				UserID: uuid.New().String(),
			},
			NomenclatureIDs:  []string{uuid.New().String(), uuid.New().String()},
			DocumentTypeID:   string(models.DocumentTypeContract),
			OrgID:            uuid.New().String(),
			DateFrom:         "2026-01-01",
			DateTo:           "2026-12-31",
			Search:           "важно",
			IncomingNumber:   "ВХ",
			OutgoingNumber:   "ИСХ",
			SenderName:       "Ромашка",
			OutgoingDateFrom: "2025-01-01",
			OutgoingDateTo:   "2025-12-31",
			NoResolution:     true,

			PageSize: 500,
		}

		mock.ExpectQuery(regexp.QuoteMeta(incomingDocSelectBase)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "nomenclature_id", "nomenclature_name",
				"registration_number", "registration_date",
				"document_type",
				"content", "pages_count", "attachment_pages_count",
				"sender_signatory", "signatory_organization",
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

	t.Run("success with single nomenclature and resolution filter", func(t *testing.T) {
		filter := models.DocumentFilter{
			NomenclatureIDs: []string{uuid.New().String()},
			Resolution:      "исполнить",
		}

		mock.ExpectQuery(regexp.QuoteMeta(incomingDocSelectBase)).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "nomenclature_id", "nomenclature_name",
				"registration_number", "registration_date",
				"document_type",
				"content", "pages_count", "attachment_pages_count",
				"sender_signatory", "signatory_organization",
				"created_by_name",
				"created_at", "updated_at",
			}))

		res, err := repo.GetList(filter)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Empty(t, res.Items)
		assert.Equal(t, 20, res.PageSize)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestIncomingDocumentRepository_Update(t *testing.T) {
	// Редактирование карточки входящего документа
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewIncomingDocumentRepository(database.Wrap(db))
	docID := uuid.New()
	now := time.Now()

	req := models.UpdateIncomingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
		ID:             docID,
		DocumentTypeID: models.DocumentTypeLetter,
		Content:        "Обновленное содержание",
		Correspondents: []models.DocumentCorrespondentRegistration{{
			RegistrationNumber: "ИСХ-001",
			RegistrationDate:   now,
			CorrespondentOrgID: uuid.New(),
			Position:           1,
		}},
	}

	mock.ExpectBegin()
	expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
	expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindIncomingLetter)
	mock.ExpectExec(`UPDATE documents SET`).WithArgs(
		req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.ID, models.DocumentKindIncomingLetter,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`DELETE FROM document_correspondent_registrations`).WithArgs(docID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO document_correspondent_registrations`).WithArgs(
		docID, req.Correspondents[0].RegistrationNumber, req.Correspondents[0].RegistrationDate, req.Correspondents[0].CorrespondentOrgID, req.Correspondents[0].Position,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE incoming_document_details SET`).WithArgs(
		req.SenderSignatory,
		req.ID, nil,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`DELETE FROM document_resolutions`).WithArgs(docID).WillReturnResult(sqlmock.NewResult(0, 1))
	expectDocumentCommandCompletion(mock, req.ActorID, "documents.update:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash, docID)
	mock.ExpectCommit()

	// После Update идет вызов GetByID
	expectedQuery := incomingDocSelectBase + " WHERE d.id = $1"
	rows := sqlmock.NewRows([]string{
		"id", "nomenclature_id", "nomenclature_name",
		"registration_number", "registration_date",
		"document_type",
		"content", "pages_count", "attachment_pages_count",
		"sender_signatory", "signatory_organization",
		"created_by_name",
		"created_at", "updated_at",
	}).AddRow(
		docID, uuid.New(), "01-01", "ВХ-001", now,
		models.DocumentTypeLetter, "Обновленное содержание", 0, 0, "",
		"", "", now, now,
	)

	mock.ExpectQuery(regexp.QuoteMeta(expectedQuery)).WithArgs(docID).WillReturnRows(rows)
	mock.ExpectQuery(`SELECT cr\.id, cr\.document_id, cr\.registration_number, cr\.registration_date`).WithArgs(docID).WillReturnRows(sqlmock.NewRows([]string{
		"id", "document_id", "registration_number", "registration_date", "correspondent_org_id", "name", "position",
	}).AddRow(uuid.New(), docID, "ИСХ-001", now, req.Correspondents[0].CorrespondentOrgID, "Орг 1", 1))
	mock.ExpectQuery(`SELECT resolution, resolution_author, resolution_executors`).WithArgs(docID).WillReturnError(sql.ErrNoRows)

	doc, err := repo.UpdateWithOutbox(req, nil)
	require.NoError(t, err)
	require.NotNil(t, doc)
	assert.Equal(t, docID, doc.ID)
	assert.Equal(t, "Обновленное содержание", doc.Content)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIncomingDocumentRepository_UpdateErrors(t *testing.T) {
	t.Run("invalid document type", func(t *testing.T) {
		db, _, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewIncomingDocumentRepository(database.Wrap(db))

		doc, err := repo.UpdateWithOutbox(models.UpdateIncomingDocRequest{CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(), DocumentTypeID: "unknown"}, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "неверный тип документа")
	})

	t.Run("begin transaction error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewIncomingDocumentRepository(database.Wrap(db))
		mock.ExpectBegin().WillReturnError(sql.ErrConnDone)

		doc, err := repo.UpdateWithOutbox(models.UpdateIncomingDocRequest{CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(), DocumentTypeID: models.DocumentTypeLetter}, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "failed to begin transaction")
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("root update error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewIncomingDocumentRepository(database.Wrap(db))
		req := models.UpdateIncomingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
			ID:             uuid.New(),
			DocumentTypeID: models.DocumentTypeLetter,
			Content:        "Текст",
		}

		mock.ExpectBegin()
		expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
		expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindIncomingLetter)
		mock.ExpectExec(`UPDATE documents SET`).
			WithArgs(req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.ID, models.DocumentKindIncomingLetter).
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

		repo := NewIncomingDocumentRepository(database.Wrap(db))
		req := models.UpdateIncomingDocRequest{EditKey: "fixture-session-key", EditVersion: 7, CommandHash: "repository-fixture-hash", ActorID: uuid.New(), IdempotencyKey: uuid.New(),
			ID:             uuid.New(),
			DocumentTypeID: models.DocumentTypeLetter,
			Content:        "Текст",
		}

		mock.ExpectBegin()
		expectDocumentCommandReservation(mock, req.ActorID, "documents.update:"+string(models.DocumentKindIncomingLetter), req.IdempotencyKey, req.CommandHash)
		expectDocumentEdit(mock, req.ID, req.ActorID, models.DocumentKindIncomingLetter)
		mock.ExpectExec(`UPDATE documents SET`).
			WithArgs(req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.ID, models.DocumentKindIncomingLetter).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM document_correspondent_registrations`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE incoming_document_details SET`).
			WithArgs(req.SenderSignatory, req.ID, nil).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		doc, err := repo.UpdateWithOutbox(req, nil)
		require.Error(t, err)
		assert.Nil(t, doc)
		assert.Contains(t, err.Error(), "failed to update incoming document details")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
