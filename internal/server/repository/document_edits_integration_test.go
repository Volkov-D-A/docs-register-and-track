package repository

import (
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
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
	conflict, ok := models.AsAppError(loser.err)
	require.True(t, ok)
	require.Equal(t, 409, conflict.StatusCode())
	require.Equal(t, "Документ уже редактируется", conflict.Message)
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

func TestDocumentEditLimitsIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	user, id := seedIntegrationDocument(t, db)
	repo := NewDocumentRepository(database.Wrap(db))
	ctx := t.Context()
	execSQL(t, db, `WITH copies AS (
 INSERT INTO documents(kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
 SELECT kind,nomenclature_id,'extra-'||n,registration_date,document_type,content,created_by FROM documents CROSS JOIN generate_series(1,10) n WHERE id=$1 RETURNING id)
 INSERT INTO document_edits(document_id,user_id,session_key) SELECT id,$2,'extra' FROM copies`, id, user)
	_, err := repo.AcquireEdit(ctx, id, user, "one")
	conflict, ok := models.AsAppError(err)
	require.True(t, ok)
	require.Equal(t, 409, conflict.StatusCode())
	execSQL(t, db, `UPDATE document_edits SET expires_at=now() WHERE user_id=$1`, user)
	_, err = repo.AcquireEdit(ctx, id, user, "one")
	require.NoError(t, err)
	execSQL(t, db, `UPDATE document_edits SET started_at=now()-interval '7 hours 59 minutes 40 seconds' WHERE document_id=$1`, id)
	require.NoError(t, repo.RenewEdit(ctx, id, user, "one"))
	var capped bool
	require.NoError(t, db.QueryRow(`SELECT expires_at=started_at+interval '8 hours' FROM document_edits WHERE document_id=$1`, id).Scan(&capped))
	require.True(t, capped)
	execSQL(t, db, `UPDATE document_edits SET started_at=now()-interval '8 hours' WHERE document_id=$1`, id)
	err = repo.RenewEdit(ctx, id, user, "one")
	conflict, ok = models.AsAppError(err)
	require.True(t, ok)
	require.Equal(t, 409, conflict.StatusCode())
}
