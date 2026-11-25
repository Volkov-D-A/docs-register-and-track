package repository

import (
	"database/sql"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsRepository_Get(t *testing.T) {
	// Получение значения системной настройки по её ключу
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewSettingsRepository(database.Wrap(db))

	query := `SELECT key, value, description FROM system_settings WHERE key = \$1`

	t.Run("found", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"key", "value", "description"}).
			AddRow("test_key", "test_val", "desc")

		mock.ExpectQuery(query).WithArgs("test_key").WillReturnRows(rows)

		s, err := repo.Get("test_key")
		require.NoError(t, err)
		require.NotNil(t, s)
		assert.Equal(t, "test_key", s.Key)
		assert.Equal(t, "test_val", s.Value)
		assert.Equal(t, "desc", s.Description)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		mock.ExpectQuery(query).WithArgs("test_key").WillReturnError(sql.ErrNoRows)

		s, err := repo.Get("test_key")
		require.Error(t, err)
		require.Nil(t, s)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSettingsRepository_GetAll(t *testing.T) {
	for _, scenario := range []string{"ordered key-value pairs", "empty result", "second row fails"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := NewSettingsRepository(database.Wrap(db))
			rows := sqlmock.NewRows([]string{"key", "value"})
			expected := []models.SystemSetting{}
			if scenario != "empty result" {
				expected = []models.SystemSetting{{Key: "key1", Value: "val1"}, {Key: "key2", Value: "val2"}}
				rows.AddRow("key1", "val1").AddRow("key2", "val2")
			}
			if scenario == "second row fails" {
				rows.RowError(1, sql.ErrConnDone)
			}
			mock.ExpectQuery(`SELECT key, value FROM system_settings ORDER BY key`).WillReturnRows(rows).RowsWillBeClosed()

			settings, err := repo.GetAll()
			if scenario == "second row fails" {
				require.ErrorIs(t, err, sql.ErrConnDone)
				require.Nil(t, settings)
			} else {
				require.NoError(t, err)
				require.Equal(t, expected, settings)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestSettingsRepository_Update(t *testing.T) {
	// Обновление значения конкретной системной настройки
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewSettingsRepository(database.Wrap(db))

	query := `INSERT INTO system_settings \(key, value\)\s+VALUES \(\$1, \$2\)\s+ON CONFLICT \(key\) DO UPDATE\s+SET value = EXCLUDED.value`
	mock.ExpectBegin()
	mock.ExpectExec(query).WithArgs("test_key", "new_val").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err = repo.UpdateWithOutbox("test_key", "new_val", nil)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSettingsRepositoryUpdateWithOutboxRollsBackOnEnqueueFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewSettingsRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(database.Wrap(db)))
	event := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "setting:test:update", Payload: `{}`}

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO system_settings`).WithArgs("test_key", "new_val").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(event.EventType, event.DeduplicationKey, event.Payload).WillReturnError(assert.AnError)
	mock.ExpectRollback()

	require.ErrorIs(t, repo.UpdateWithOutbox("test_key", "new_val", []models.OutboxEvent{event}), assert.AnError)
	require.NoError(t, mock.ExpectationsWereMet())
}
