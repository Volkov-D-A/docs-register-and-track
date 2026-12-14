package repository

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestServerSessionRepositoryLifecycle(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB.Close()
	repo := NewServerSessionRepository(database.Wrap(sqlDB))
	userID := uuid.New()
	now := time.Now().UTC()
	expiresAt := now.Add(12 * time.Hour)
	tokenHash := []byte("01234567890123456789012345678901")

	mock.ExpectQuery(`WITH verified_user AS .*password_hash.*UPDATE users.*INSERT INTO server_sessions`).
		WithArgs(userID, "verified-hash", tokenHash, expiresAt, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"greet"}).AddRow(false))
	_, err = repo.Create(userID, "verified-hash", tokenHash, expiresAt)
	require.NoError(t, err)

	mock.ExpectQuery("UPDATE server_sessions").WithArgs(tokenHash, now).WillReturnRows(
		sqlmock.NewRows([]string{"user_id"}).AddRow(userID),
	)
	active, err := repo.GetActiveByTokenHash(tokenHash, now)
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, userID, active.UserID)

	mock.ExpectExec("UPDATE server_sessions SET revoked_at").WithArgs(tokenHash, now).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.RevokeByTokenHash(tokenHash, now))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestServerSessionRepositoryActivity(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer sqlDB.Close()
	repo := NewServerSessionRepository(database.Wrap(sqlDB))
	now := time.Now().UTC()
	activeSince := now.Add(-15 * time.Minute)

	mock.ExpectQuery("SELECT COUNT\\(\\*\\), COUNT\\(DISTINCT user_id\\)").
		WithArgs(now, activeSince).
		WillReturnRows(sqlmock.NewRows([]string{"sessions", "users"}).AddRow(5, 3))

	sessions, users, err := repo.Activity(now, activeSince)
	require.NoError(t, err)
	assert.Equal(t, 5, sessions)
	assert.Equal(t, 3, users)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestServerSessionRepositoryActivityBoundariesIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	activeSince := now.Add(-15 * time.Minute)
	multiTokenUser := insertIntegrationUser(t, db, "activity-multiple-tokens")
	boundaryUser := insertIntegrationUser(t, db, "activity-boundary")
	inactiveUser := insertIntegrationUser(t, db, "activity-old")
	revokedUser := insertIntegrationUser(t, db, "activity-revoked")
	expiredUser := insertIntegrationUser(t, db, "activity-expired")
	for _, session := range []struct {
		user      uuid.UUID
		seen      time.Time
		expires   time.Time
		revokedAt *time.Time
	}{
		{multiTokenUser, now, now.Add(time.Hour), nil},
		{multiTokenUser, now.Add(-time.Minute), now.Add(time.Hour), nil},
		{boundaryUser, activeSince, now.Add(time.Hour), nil},
		{inactiveUser, activeSince.Add(-time.Second), now.Add(time.Hour), nil},
		{revokedUser, now, now.Add(time.Hour), &now},
		{expiredUser, now, now, nil},
	} {
		execSQL(t, db, `INSERT INTO server_sessions(user_id, token_hash, last_seen_at, expires_at, revoked_at)
			VALUES ($1, $2, $3, $4, $5)`, session.user, []byte(uuid.NewString()), session.seen, session.expires, session.revokedAt)
	}

	sessions, users, err := NewServerSessionRepository(database.Wrap(db)).Activity(now, activeSince)
	require.NoError(t, err)
	require.Equal(t, 4, sessions)
	require.Equal(t, 2, users)
}

func TestBirthdayGreetingIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	id := insertIntegrationUser(t, db, "birthday")
	repo := NewServerSessionRepository(database.Wrap(db))
	now := time.Now().In(models.OrganizationLocation())
	execSQL(t, db, `UPDATE users SET password_change_required=false WHERE id=$1`, id)
	login := func() (bool, error) { return repo.Create(id, "hash", []byte(uuid.NewString()), now.Add(time.Hour)) }
	greet, err := login()
	require.NoError(t, err)
	require.False(t, greet)
	execSQL(t, db, `UPDATE users SET birth_date=$2,birthday_greeted_year=$3 WHERE id=$1`, id, now.Format(time.DateOnly), now.Year()-1)
	type result struct {
		greet bool
		err   error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() { g, e := login(); results <- result{g, e} }()
	}
	a, b := <-results, <-results
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.NotEqual(t, a.greet, b.greet)
	greet, err = login()
	require.NoError(t, err)
	require.False(t, greet)
}
