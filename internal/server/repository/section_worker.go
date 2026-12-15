package repository

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// Only the server holding the background lease runs this consumer. Writers
// append invalidations without locking the projection or waiting for a refresh.
type SectionWorker struct {
	DB     *sql.DB
	Notify func([]uuid.UUID)
}

func (w SectionWorker) Run(ctx context.Context) {
	// Recover missing rows after a restore without invalidating existing counts.
	if _, err := w.DB.ExecContext(ctx, `INSERT INTO section_queue(user_id)
 SELECT u.id FROM users u WHERE NOT EXISTS(SELECT FROM section_state WHERE user_id=u.id)
 AND NOT EXISTS(SELECT FROM section_queue WHERE user_id=u.id)`); err != nil {
		slog.Error("check document section state", "error", err)
	}
	for ctx.Err() == nil {
		more, err := w.Step(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("document section update failed", "error", err)
		}
		if more && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Re-read the current graph rather than replaying edge deltas. Both endpoints
// are dirty after a split, so each remaining component gets its own readers.
const refreshComponents = `
WITH RECURSIVE touched(id) AS (
 SELECT unnest($1::uuid[])
 UNION
 SELECT CASE WHEN l.source_document_id=t.id THEN l.target_document_id ELSE l.source_document_id END
 FROM touched t JOIN document_links l ON t.id=l.source_document_id OR t.id=l.target_document_id
), docs AS (
 SELECT d.id,d.kind,d.nomenclature_id FROM touched t JOIN documents d ON d.id=t.id
), visible(user_id,id) AS (
 (
 SELECT u.id,d.id FROM docs d JOIN document_permissions p ON p.kind_code=d.kind
 JOIN users u ON (p.subject_type='user' AND u.id::text=p.subject_key)
 OR (p.subject_type='department' AND u.department_id::text=p.subject_key)
 WHERE u.is_active AND ` + sectionPermission + `
 UNION ALL
 SELECT u.id,d.id FROM docs d JOIN department_nomenclature n USING(nomenclature_id)
 JOIN users u ON u.department_id=n.department_id WHERE u.is_active
 UNION ALL
 SELECT u.id,c.document_id FROM docs d JOIN document_deadline_controls c ON c.document_id=d.id
 JOIN deadline_executors e ON ` + assignedExecutor + `
 JOIN users u ON u.id=e.user_id WHERE u.is_active AND ` + readableControl + `
 )
 UNION
 SELECT v.user_id,CASE WHEN l.source_document_id=v.id THEN l.target_document_id ELSE l.source_document_id END
 FROM visible v JOIN document_links l ON l.source_document_id=v.id OR l.target_document_id=v.id
), wanted AS (
 SELECT v.user_id,v.id AS document_id,d.kind FROM visible v JOIN docs d USING(id)
 JOIN section_state s ON s.user_id=v.user_id
), previous AS (
 SELECT m.* FROM section_members m JOIN touched t ON t.id=m.document_id
), removed AS (
 DELETE FROM section_members m USING previous p
 WHERE m.user_id=p.user_id AND m.document_id=p.document_id
 AND NOT EXISTS(SELECT FROM wanted w WHERE w.user_id=p.user_id AND w.document_id=p.document_id)
 RETURNING m.user_id,m.kind
), saved AS (
 INSERT INTO section_members AS m SELECT * FROM wanted
 ON CONFLICT(user_id,document_id) DO UPDATE SET kind=excluded.kind WHERE m.kind<>excluded.kind
 RETURNING user_id
), delta AS (
 SELECT user_id,kind,sum(n) AS n FROM (
 SELECT user_id,kind,1 n FROM wanted UNION ALL SELECT user_id,kind,-1 FROM previous
 ) x GROUP BY user_id,kind HAVING sum(n)<>0
), totals AS (
 SELECT d.user_id,jsonb_object_agg(d.kind,coalesce((s.counts->>d.kind)::bigint,0)+d.n) AS patch
 FROM delta d JOIN section_state s USING(user_id) GROUP BY d.user_id
), invalid AS (
 SELECT user_id FROM totals WHERE jsonb_path_exists(patch, '$.* ? (@ < 0)')
), repair AS (
 INSERT INTO section_queue(user_id) SELECT user_id FROM invalid
)
UPDATE section_state s SET counts=s.counts||t.patch,revision=s.revision+1 FROM totals t
WHERE NOT EXISTS (SELECT FROM invalid i WHERE i.user_id=t.user_id) AND s.user_id=t.user_id RETURNING s.user_id`

func (w SectionWorker) Step(ctx context.Context) (bool, error) {
	tx, err := w.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var first int64
	var user, department uuid.NullUUID
	err = tx.QueryRowContext(ctx, `SELECT id,user_id,department_id FROM section_queue WHERE retry_at IS NULL OR retry_at<=now() ORDER BY id LIMIT 1`).Scan(&first, &user, &department)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Compilation costs more than execution for small connected components.
	if _, err = tx.ExecContext(ctx, "SET LOCAL jit=off"); err != nil {
		return false, err
	}
	var audience []uuid.UUID
	if department.Valid {
		_, err = tx.ExecContext(ctx, `WITH departments AS (
 DELETE FROM section_queue WHERE department_id=$1 RETURNING department_id)
 INSERT INTO section_queue(user_id) SELECT id FROM users WHERE department_id IN (SELECT department_id FROM departments)`, department.UUID)
	} else if user.Valid {
		err = refreshUser(ctx, tx, user.UUID)
		audience = []uuid.UUID{user.UUID}
	} else {
		audience, err = refreshDocuments(ctx, tx)
	}
	if err != nil {
		tx.Rollback()
		if ctx.Err() == nil {
			_, markErr := w.DB.ExecContext(ctx, `UPDATE section_queue SET retry_at=now()+interval '30 seconds' WHERE id=$1 OR user_id=$2`, first, user)
			err = errors.Join(err, markErr)
		}
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if len(audience) > 0 && w.Notify != nil {
		w.Notify(audience)
	}
	return true, nil
}

func refreshDocuments(ctx context.Context, tx *sql.Tx) ([]uuid.UUID, error) {
	// Retry a smaller prefix in the same snapshot. Only defer the head
	// when its component fails in isolation.
	for limit := 500; ; limit /= 2 {
		if _, err := tx.ExecContext(ctx, "SAVEPOINT section_batch"); err != nil {
			return nil, err
		}
		ids, count, err := refreshBatch(ctx, tx, limit)
		if err == nil || count <= 1 || ctx.Err() != nil {
			return ids, err
		}
		if _, rollbackErr := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT section_batch"); rollbackErr != nil {
			return nil, errors.Join(err, rollbackErr)
		}
		limit = count
	}
}

func refreshBatch(ctx context.Context, tx *sql.Tx, limit int) ([]uuid.UUID, int, error) {
	var count int
	var docs pq.StringArray
	err := tx.QueryRowContext(ctx, `WITH batch AS (
 DELETE FROM section_queue WHERE id IN (SELECT id FROM section_queue WHERE document_id IS NOT NULL
 AND (retry_at IS NULL OR retry_at<=now()) ORDER BY id LIMIT $1) RETURNING document_id)
 SELECT count(*),array_agg(distinct document_id) FROM batch`, limit).Scan(&count, &docs)
	if err != nil {
		return nil, count, err
	}
	rows, err := tx.QueryContext(ctx, refreshComponents, docs)
	if err != nil {
		return nil, count, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, count, err
		}
		ids = append(ids, id)
	}
	return ids, count, rows.Err()
}

func refreshUser(ctx context.Context, tx *sql.Tx, id uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM section_members WHERE user_id=$1", id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, visibleDocumentClosure("$1")+`, inserted AS (
 INSERT INTO section_members SELECT $1,d.id,d.kind FROM visible v JOIN documents d ON d.id=v.id RETURNING kind
 ), totals AS (SELECT kind,count(*) n FROM inserted GROUP BY kind)
 INSERT INTO section_state(user_id,counts,last_full) SELECT id,coalesce((SELECT jsonb_object_agg(kind,n) FROM totals),'{}'),clock_timestamp()
 FROM users WHERE id=$1 ON CONFLICT(user_id) DO UPDATE SET counts=excluded.counts,last_full=excluded.last_full,revision=section_state.revision+1`, id)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `WITH finished AS (
 DELETE FROM section_queue WHERE user_id=$1 RETURNING job_id
 ), updated AS (
 UPDATE section_jobs SET done=done+1 WHERE id IN(SELECT job_id FROM finished)
 RETURNING id,actor,actor_name,total,done)
 INSERT INTO admin_audit_log(user_id,user_name,action,details)
 SELECT u.id,j.actor_name,'sections.rebuild.completed',j.id::text||' ('||j.total||')'
 FROM updated j LEFT JOIN users u ON u.id=j.actor WHERE j.total=j.done`, id)
	return err
}
