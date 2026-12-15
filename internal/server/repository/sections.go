package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func (r *DocumentAccessRepository) SectionRevision(ctx context.Context, id uuid.UUID) (int64, error) {
	var revision int64
	err := r.db.SQLDB().QueryRowContext(ctx, "SELECT coalesce((SELECT revision FROM section_state WHERE user_id=$1),0)", id).Scan(&revision)
	return revision, err
}

func (r *DocumentAccessRepository) SectionCounts(id string) (map[string]int, bool, error) {
	var raw []byte
	var pending bool
	err := r.db.QueryRow(`SELECT coalesce((SELECT counts FROM section_state WHERE user_id=$1),'{}'),
 EXISTS(SELECT FROM section_queue WHERE user_id=$1 OR department_id=(SELECT department_id FROM users WHERE id=$1))`, id).Scan(&raw, &pending)
	if err != nil {
		return nil, false, err
	}
	var counts map[string]int
	err = json.Unmarshal(raw, &counts)
	return counts, pending, err
}

const jobSQL = `SELECT j.id,j.total,j.done,(SELECT count(*) FROM section_queue q WHERE q.job_id=j.id AND retry_at IS NOT NULL)
 FROM section_jobs j `

func (r *DocumentAccessRepository) SectionJob(ctx context.Context, id uuid.UUID) (dto.SectionJob, error) {
	var j dto.SectionJob
	err := r.db.SQLDB().QueryRowContext(ctx, jobSQL+"WHERE j.id=$1", id).Scan(&j.ID, &j.Total, &j.Done, &j.Failed)
	return j, err
}

func (r *DocumentAccessRepository) ListSections(ctx context.Context, search, department string, page int) (dto.SectionPage, error) {
	db := r.db.SQLDB()
	result := dto.SectionPage{Items: []dto.SectionRow{}, Jobs: []dto.SectionJob{}}
	const filter = ` FROM users u WHERE strpos(lower(u.full_name),lower($1))>0 AND ($2='' OR u.department_id::text=$2)`
	err := db.QueryRowContext(ctx, `SELECT (SELECT count(*)`+filter+`),
 EXISTS(SELECT FROM section_queue WHERE document_id IS NOT NULL),
 EXISTS(SELECT FROM section_queue WHERE document_id IS NOT NULL AND retry_at IS NOT NULL)`, search, department).Scan(&result.Total, &result.DocumentsPending, &result.DocumentsFailed)
	if err != nil {
		return result, err
	}
	rows, err := db.QueryContext(ctx, `SELECT u.id,u.full_name,coalesce(d.name,''),coalesce(s.counts,'{}'),s.last_full,
 EXISTS(SELECT FROM section_queue WHERE user_id=u.id OR department_id=u.department_id),
 EXISTS(SELECT FROM section_queue WHERE (user_id=u.id OR department_id=u.department_id) AND retry_at IS NOT NULL),
 ARRAY(SELECT DISTINCT kind_code FROM document_permissions p WHERE `+sectionPermission+`
 AND ((p.subject_type='user' AND p.subject_key=u.id::text) OR (p.subject_type='department' AND p.subject_key=u.department_id::text)))
 FROM (SELECT u.*`+filter+` ORDER BY full_name,id LIMIT 25 OFFSET $3) u
 LEFT JOIN departments d ON d.id=u.department_id LEFT JOIN section_state s ON s.user_id=u.id ORDER BY u.full_name,u.id`, search, department, (page-1)*25)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item dto.SectionRow
		var raw []byte
		var last sql.NullTime
		if err := rows.Scan(&item.UserID, &item.Name, &item.Department, &raw, &last, &item.Pending, &item.Failed, pq.Array(&item.Direct)); err != nil {
			return result, err
		}
		if err := json.Unmarshal(raw, &item.Counts); err != nil {
			return result, err
		}
		if last.Valid {
			item.LastFull = last.Time.Format(time.RFC3339)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	jobs, err := db.QueryContext(ctx, jobSQL+"WHERE done<total OR j.id IN (SELECT id FROM section_jobs ORDER BY created_at DESC LIMIT 5) ORDER BY created_at DESC")
	if err != nil {
		return result, err
	}
	defer jobs.Close()
	for jobs.Next() {
		var j dto.SectionJob
		if err := jobs.Scan(&j.ID, &j.Total, &j.Done, &j.Failed); err != nil {
			return result, err
		}
		result.Jobs = append(result.Jobs, j)
	}
	return result, jobs.Err()
}

func (r *DocumentAccessRepository) RebuildSections(ctx context.Context, actor *models.User, req dto.SectionRebuild) (dto.SectionJob, error) {
	var job dto.SectionJob
	modes := 0
	if req.All {
		modes++
	}
	if req.DepartmentID != "" {
		modes++
		if _, err := uuid.Parse(req.DepartmentID); err != nil {
			return job, models.NewBadRequest("Некорректный отдел")
		}
	}
	if len(req.UserIDs) > 0 {
		modes++
	}
	if modes != 1 {
		return job, models.NewBadRequest("Выберите пользователей, отдел или всех")
	}
	for _, id := range req.UserIDs {
		if _, err := uuid.Parse(id); err != nil {
			return job, models.NewBadRequest("Некорректный пользователь")
		}
	}
	tx, err := r.db.SQLDB().BeginTx(ctx, nil)
	if err != nil {
		return job, err
	}
	defer tx.Rollback()
	var ids pq.StringArray
	err = tx.QueryRowContext(ctx, `SELECT array(SELECT id FROM users WHERE $1 OR department_id::text=$2 OR id=ANY($3::uuid[]))`, req.All, req.DepartmentID, pq.Array(req.UserIDs)).Scan(&ids)
	if err != nil {
		return job, err
	}
	if len(ids) == 0 || len(req.UserIDs) > 0 && len(ids) != len(req.UserIDs) {
		return job, models.NewBadRequest("Проверьте состав выбранных пользователей")
	}
	job.ID = uuid.NewString()
	job.Total = len(ids)
	_, err = tx.ExecContext(ctx, "INSERT INTO section_jobs(id,actor,actor_name,total) VALUES($1,$2,$3,$4)", job.ID, actor.ID, actor.FullName(), job.Total)
	if err != nil {
		return job, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO section_queue(job_id,user_id) SELECT $1,unnest($2::uuid[])", job.ID, ids)
	if err != nil {
		return job, err
	}
	scope, _ := json.Marshal(req)
	_, err = tx.ExecContext(ctx, `INSERT INTO admin_audit_log(user_id,user_name,action,details) VALUES($1,$2,'sections.rebuild.started',$3)`, actor.ID, actor.FullName(), fmt.Sprintf("%s (%d) %s", job.ID, job.Total, scope))
	if err != nil {
		return job, err
	}
	return job, tx.Commit()
}
