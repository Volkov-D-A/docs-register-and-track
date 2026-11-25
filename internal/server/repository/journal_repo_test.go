package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJournalRepository_CreateFromOutboxTreatsDuplicateAsDelivered(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewJournalRepository(database.Wrap(db))
	req := models.CreateJournalEntryRequest{DocumentID: uuid.New(), UserID: uuid.New(), Action: "TEST", Details: "retry"}
	mock.ExpectExec(`INSERT INTO document_journal`).
		WithArgs(req.DocumentID, req.UserID, req.Action, req.Details, "journal:retry:1").
		WillReturnResult(sqlmock.NewResult(0, 0))

	require.NoError(t, repo.CreateFromOutbox(context.Background(), req, "journal:retry:1"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestJournalRepository_GetByDocumentID(t *testing.T) {
	// Получение списка записей журнала для конкретного документа
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewJournalRepository(database.Wrap(db))
	ctx := context.Background()
	docID := uuid.New()
	createdAt := time.Date(2026, 11, 20, 8, 15, 0, 0, time.UTC)
	entryID := uuid.New()

	query := `SELECT j.id, u.full_name, j.action, j.details, j.created_at
		FROM document_journal j
		JOIN users u ON j.user_id = u.id
		WHERE j.document_id = \$1
		ORDER BY j.created_at DESC`

	rows := sqlmock.NewRows([]string{
		"id", "user_name",
		"action", "details", "created_at",
	}).AddRow(
		entryID, "Иванов Иван Иванович",
		"TEST_ACTION", "Тестовое действие", createdAt,
	)

	mock.ExpectQuery(query).WithArgs(docID).WillReturnRows(rows)

	entries, err := repo.GetByDocumentID(ctx, docID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, entryID, entries[0].ID)
	assert.Equal(t, createdAt, entries[0].CreatedAt)
	assert.Equal(t, "Иванов Иван Иванович", entries[0].UserName)
	assert.Equal(t, "TEST_ACTION", entries[0].Action)
	assert.Equal(t, "Тестовое действие", entries[0].Details)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestJournalRepository_GetByDocumentID_Empty(t *testing.T) {
	// Получение пустого списка записей журнала должно возвращать пустой массив, а не nil
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewJournalRepository(database.Wrap(db))
	ctx := context.Background()
	docID := uuid.New()
	query := `SELECT j.id, u.full_name, j.action, j.details, j.created_at
		FROM document_journal j
		JOIN users u ON j.user_id = u.id
		WHERE j.document_id = \$1
		ORDER BY j.created_at DESC`

	// Возвращаем пустой результат
	rows := sqlmock.NewRows([]string{
		"id", "user_name",
		"action", "details", "created_at",
	})

	mock.ExpectQuery(query).WithArgs(docID).WillReturnRows(rows)

	entries, err := repo.GetByDocumentID(ctx, docID)
	require.NoError(t, err)
	require.NotNil(t, entries) // Должен быть пустой массив, а не nil
	require.Len(t, entries, 0)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestJournalRepository_GetByDocumentID_RejectsPartialResult(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	docID := uuid.New()
	createdAt := time.Date(2026, 11, 20, 8, 15, 0, 0, time.UTC)
	rows := sqlmock.NewRows([]string{"id", "user_name", "action", "details", "created_at"}).
		AddRow(uuid.New(), "Первый автор", "CREATE", "Первая запись", createdAt).
		AddRow(uuid.New(), "Второй автор", "UPDATE", "Вторая запись", createdAt.Add(-time.Minute)).
		RowError(1, sql.ErrConnDone)
	mock.ExpectQuery(`FROM document_journal j.*WHERE j.document_id = \$1`).WithArgs(docID).
		WillReturnRows(rows).RowsWillBeClosed()

	entries, err := NewJournalRepository(database.Wrap(db)).GetByDocumentID(context.Background(), docID)
	require.ErrorIs(t, err, sql.ErrConnDone)
	require.Nil(t, entries)
	require.NoError(t, mock.ExpectationsWereMet())
}
