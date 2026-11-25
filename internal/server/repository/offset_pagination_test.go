package repository

import (
	"context"
	"math"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

func TestOffsetRepositoriesPageLimit(t *testing.T) {
	user := uuid.New()
	events := NewUserEventRepository(nil)
	controls := NewDeadlineControlRepository(nil, nil)
	for _, page := range []int{10_001, math.MaxInt} {
		_, eventErr := events.GetList(user, models.UserEventFilter{Page: page, PageSize: 100})
		_, controlErr := controls.ListControls(context.Background(), user, models.DeadlineControlFilter{Page: page, PageSize: 100})
		for _, err := range []error{eventErr, controlErr} {
			appErr, ok := models.AsAppError(err)
			require.True(t, ok)
			require.Equal(t, http.StatusBadRequest, appErr.StatusCode())
		}
	}
}

func TestDeadlineControlRepositoryLastAllowedPage(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	user := uuid.New()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT COUNT\(\*\).*FROM document_deadline_controls`).WithArgs(user).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`ORDER BY c.due_date,c.id LIMIT \$2 OFFSET \$3`).WithArgs(user, 100, 999900).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectCommit()

	result, err := NewDeadlineControlRepository(database.Wrap(db), nil).ListControls(context.Background(), user, models.DeadlineControlFilter{Page: 10_000, PageSize: 100})
	require.NoError(t, err)
	require.Empty(t, result.Items)
	require.Equal(t, 10_000, result.Page)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserEventRepositoryLastAllowedPage(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	user := uuid.New()
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM user_events`).WithArgs(user).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	result, err := NewUserEventRepository(database.Wrap(db)).GetList(user, models.UserEventFilter{Page: 10_000, PageSize: 100})
	require.NoError(t, err)
	require.Empty(t, result.Items)
	require.Equal(t, 1, result.TotalCount)
	require.Equal(t, 10_000, result.Page)
	require.NoError(t, mock.ExpectationsWereMet())
}
