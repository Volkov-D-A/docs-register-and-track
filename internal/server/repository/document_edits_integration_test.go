package repository

import (
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDocumentEditConcurrencyIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	first, id := seedIntegrationDocument(t, db)
	second := insertIntegrationUser(t, db, "second_editor")
	repo := NewDocumentRepository(database.Wrap(db))
	ctx := t.Context()
	start := make(chan struct{})
	type outcome struct {
		user uuid.UUID
		err  error
	}
	results := make(chan outcome, 2)
	for _, user := range []uuid.UUID{first, second} {
		go func() {
			<-start
			_, err := repo.AcquireEdit(ctx, id, user, user.String())
			results <- outcome{user, err}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	require.NoError(t, winner.err)
	require.Error(t, loser.err)
	released, err := repo.ReleaseEdit(ctx, id, loser.user, winner.user.String())
	require.NoError(t, err)
	require.False(t, released)
	require.NoError(t, repo.RenewEdit(ctx, id, winner.user, winner.user.String()))
	execSQL(t, db, `UPDATE document_edits SET expires_at=now() WHERE document_id=$1`, id)
	require.Error(t, repo.RenewEdit(ctx, id, winner.user, winner.user.String()))
	locks, err := repo.EditStatuses(ctx, []uuid.UUID{id})
	require.NoError(t, err)
	require.Empty(t, locks)
	version, err := repo.AcquireEdit(ctx, id, loser.user, "new")
	require.NoError(t, err)
	require.EqualValues(t, 1, version)
	released, err = repo.ReleaseEdit(ctx, id, winner.user, winner.user.String())
	require.NoError(t, err)
	require.False(t, released)
	require.NoError(t, repo.RenewEdit(ctx, id, loser.user, "new"))
	released, err = repo.ReleaseEdit(ctx, id, loser.user, "new")
	require.NoError(t, err)
	require.True(t, released)
	_, err = repo.AcquireEdit(ctx, id, winner.user, "again")
	require.NoError(t, err)
}
