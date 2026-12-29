package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func (r *DocumentRepository) EditStatuses(ctx context.Context, ids []uuid.UUID) ([]dto.DocumentEditStatus, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT e.document_id, concat_ws(' ',u.last_name,u.first_name,NULLIF(u.patronymic,'')),
 e.started_at, (extract(epoch from e.expires_at-statement_timestamp())*1000)::bigint
 FROM document_edits e JOIN users u ON u.id=e.user_id
 WHERE e.document_id=ANY($1) AND e.expires_at>statement_timestamp()`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statuses := []dto.DocumentEditStatus{}
	for rows.Next() {
		var s dto.DocumentEditStatus
		var start time.Time
		if err := rows.Scan(&s.ID, &s.Owner, &start, &s.RemainingMS); err != nil {
			return nil, err
		}
		s.StartedAt = start.Format(time.RFC3339)
		statuses = append(statuses, s)
	}
	return statuses, rows.Err()
}

func (r *DocumentRepository) AcquireEdit(ctx context.Context, id, user uuid.UUID, key string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Serialize quota checks across all sessions of this user.
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE`, user); err != nil {
		return 0, err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM document_edits WHERE user_id=$1 AND expires_at>statement_timestamp()`, user).Scan(&count); err != nil {
		return 0, err
	}
	if count >= 10 {
		return 0, models.NewConflict("Одновременно можно редактировать до 10 документов")
	}
	// Serialize acquisition with saving so the version always belongs to this lease.
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT edit_version FROM documents WHERE id=$1 FOR UPDATE`, id).Scan(&version); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO document_edits(document_id,user_id,session_key) VALUES($1,$2,$3)
 ON CONFLICT(document_id) DO UPDATE SET user_id=$2,session_key=$3,started_at=DEFAULT,expires_at=DEFAULT
 WHERE document_edits.expires_at<=clock_timestamp()`, id, user, key)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, models.NewConflict("Документ уже редактируется")
	}
	return version, tx.Commit()
}

func (r *DocumentRepository) RenewEdit(ctx context.Context, id, user uuid.UUID, key string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE document_edits
 SET expires_at=LEAST(clock_timestamp()+interval '60 seconds', started_at+interval '8 hours')
 WHERE document_id=$1 AND user_id=$2 AND session_key=$3 AND expires_at>clock_timestamp()
 AND started_at+interval '8 hours'>clock_timestamp()`, id, user, key)
	return requireEdit(result, err)
}

func (r *DocumentRepository) ReleaseEdit(ctx context.Context, id, user uuid.UUID, key string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM document_edits WHERE document_id=$1 AND user_id=$2 AND session_key=$3`, id, user, key)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

func requireEdit(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return models.NewConflict("Блокировка утрачена или документ изменён. Скопируйте изменения и откройте форму заново.")
	}
	return nil
}

// Both writes roll back on validation, detail or outbox failures.
func consumeDocumentEdit(tx *sql.Tx, id, user uuid.UUID, kind models.DocumentKind, key string, version int64) error {
	if err := requireEdit(tx.Exec(`UPDATE documents SET edit_version=edit_version+1
 WHERE id=$1 AND kind=$2 AND edit_version=$3`, id, kind, version)); err != nil {
		return err
	}
	return requireEdit(tx.Exec(`DELETE FROM document_edits WHERE document_id=$1 AND user_id=$2
 AND session_key=$3 AND expires_at>clock_timestamp()`, id, user, key))
}
