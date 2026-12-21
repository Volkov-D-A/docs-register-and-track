package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

const maxReportRows = 10000

type ReportingRepository struct {
	db    *database.DB
	scope *StatisticsRepository
}

func NewReportingRepository(db *database.DB) *ReportingRepository {
	return &ReportingRepository{db: db, scope: NewStatisticsRepository(db)}
}
func (r *ReportingRepository) ForDepartment(id uuid.UUID) *ReportingRepository {
	return &ReportingRepository{db: r.db, scope: r.scope.ForDepartment(id)}
}
func (r *ReportingRepository) ForAll() *ReportingRepository {
	return &ReportingRepository{db: r.db, scope: r.scope.ForAll()}
}

func reportPeriodColumn(req models.ReportRequest) string {
	switch req.PeriodBasis {
	case "due_date":
		return "a.due_date"
	case "executed_on":
		return "a.executed_on"
	default:
		return "d.registration_date"
	}
}

// Run reads rows, filter labels and totals from the same PostgreSQL snapshot.
func (r *ReportingRepository) Run(ctx context.Context, req models.ReportRequest, start, end time.Time) (*models.ReportResult, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result := &models.ReportResult{}
	result.Filters, err = r.filterDescription(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	result.Rows, err = r.rows(ctx, tx, req, start, end)
	if err != nil {
		return nil, err
	}
	if len(result.Rows) > 0 {
		result.Summary.UniqueDocuments, err = r.uniqueDocumentCount(ctx, tx, start, end, req)
		if err != nil {
			return nil, err
		}
	}
	if req.Template == "overdue_rate" {
		result.Summary.OpenOverdue, err = r.openOverdueCount(ctx, tx, time.Now().In(models.OrganizationLocation()), req)
		if err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ReportingRepository) rows(ctx context.Context, tx *sql.Tx, req models.ReportRequest, start, end time.Time) ([]models.ReportRow, error) {
	var query string
	var args []any
	zone := req.Timezone
	if zone == "" {
		zone = models.OrganizationTimezone
	}
	switch req.Template {
	case "organizations":
		query = `WITH letters AS (
			SELECT DISTINCT d.id, cr.correspondent_org_id AS organization_id, 'incoming' AS direction
			FROM documents d JOIN document_correspondent_registrations cr ON cr.document_id = d.id
			WHERE d.kind = 'incoming_letter' AND ` + r.documentPeriodPredicate(req) + ` AND ` + r.scope.readPredicate("d") + `
				AND ($4::text IS NULL OR d.kind=$4) AND ($5::uuid IS NULL OR d.nomenclature_id=$5::uuid) AND ($6::uuid IS NULL OR d.created_by=$6::uuid)
			UNION ALL
			SELECT d.id, od.recipient_org_id, 'outgoing'
			FROM documents d JOIN outgoing_document_details od ON od.document_id = d.id
			WHERE d.kind = 'outgoing_letter' AND ` + r.documentPeriodPredicate(req) + ` AND ` + r.scope.readPredicate("d") + `
				AND ($4::text IS NULL OR d.kind=$4) AND ($5::uuid IS NULL OR d.nomenclature_id=$5::uuid) AND ($6::uuid IS NULL OR d.created_by=$6::uuid)
		)
		SELECT o.id::text, o.name,
			COUNT(DISTINCT l.id) FILTER (WHERE l.direction = 'incoming')::int,
			COUNT(DISTINCT l.id) FILTER (WHERE l.direction = 'outgoing')::int
		FROM letters l JOIN organizations o ON o.id = l.organization_id
		WHERE ($3::uuid IS NULL OR o.id = $3::uuid)
		GROUP BY o.id, o.name ORDER BY o.name`
		args = []any{start, end, nullableSQLValue(req.OrganizationID), nullableSQLValue(req.KindCode), nullableSQLValue(req.NomenclatureID), nullableSQLValue(req.UserID)}
	case "department_load":
		query = `SELECT COALESCE(dep.id::text, ''), COALESCE(dep.name, 'Без подразделения'),
			to_char(date_trunc('month', a.created_at AT TIME ZONE $4), 'YYYY-MM'), COUNT(*)::int
		` + r.controlQuery(req) + `
		GROUP BY dep.id, dep.name, date_trunc('month', a.created_at AT TIME ZONE $4)
		ORDER BY date_trunc('month', a.created_at AT TIME ZONE $4), dep.name`
		args = deadlineReportArgs(req, start, end, zone)
	case "execution_time":
		query = `SELECT COALESCE(dep.id::text, ''), COALESCE(dep.name, 'Без подразделения'),
			COUNT(*)::int,
			ROUND(AVG(a.executed_on - (a.created_at AT TIME ZONE $4)::date)::numeric, 1)::double precision
		` + r.controlQuery(req) + `
		GROUP BY dep.id, dep.name ORDER BY dep.name`
		args = deadlineReportArgs(req, start, end, zone)
	case "overdue_rate":
		query = `SELECT COALESCE(dep.id::text, ''), COALESCE(dep.name, 'Без подразделения'),
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE a.executed_on > a.due_date)::int,
			ROUND((100.0 * COUNT(*) FILTER (WHERE a.executed_on > a.due_date) / COUNT(*))::numeric, 1)::double precision
		` + r.controlQuery(req) + `
		GROUP BY dep.id, dep.name ORDER BY dep.name`
		args = deadlineReportArgs(req, start, end, zone)
	default:
		return nil, fmt.Errorf("unknown report template %q", req.Template)
	}
	query += fmt.Sprintf(" LIMIT $%d", len(args)+1)
	args = append(args, maxReportRows+1)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query report: %w", err)
	}
	defer rows.Close()
	result := make([]models.ReportRow, 0)
	for rows.Next() {
		if len(result) == maxReportRows {
			return nil, models.NewBadRequest("в отчёте больше 10 000 строк, сократите период или уточните фильтры")
		}
		var item models.ReportRow
		switch req.Template {
		case "organizations":
			err = rows.Scan(&item.Key, &item.Name, &item.Incoming, &item.Outgoing)
			item.Count = item.Incoming + item.Outgoing
		case "department_load":
			err = rows.Scan(&item.Key, &item.Name, &item.Period, &item.Count)
		case "execution_time":
			err = rows.Scan(&item.Key, &item.Name, &item.Count, &item.Metric)
		case "overdue_rate":
			err = rows.Scan(&item.Key, &item.Name, &item.Count, &item.Overdue, &item.Metric)
		}
		if err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	return result, nil
}

func (r *ReportingRepository) controlQuery(req models.ReportRequest) string {
	completed := ""
	if req.Template != "department_load" {
		completed = "a.status='completed' AND "
	}
	return `FROM document_deadline_controls a JOIN deadline_executors e ON e.id=a.executor_id LEFT JOIN users u ON u.id = e.user_id
		JOIN documents d ON d.id=a.document_id
		LEFT JOIN departments dep ON dep.id = u.department_id
		WHERE ` + completed + reportPeriodColumn(req) + ` >= $1::date AND ` + reportPeriodColumn(req) + ` <= $2::date
			AND $4::text = 'Asia/Yekaterinburg' AND ($3::uuid IS NULL OR dep.id = $3::uuid)
			AND ($5::text IS NULL OR d.kind=$5) AND ($6::uuid IS NULL OR d.nomenclature_id=$6::uuid)
			AND ($7::uuid IS NULL OR a.executor_id=$7::uuid) AND ($8::text IS NULL OR a.status=$8)
			AND ` + r.scope.deadlinePredicate()
}

func deadlineReportArgs(req models.ReportRequest, start, end time.Time, zone string) []any {
	return []any{start, end, nullableSQLValue(req.DepartmentID), zone, nullableSQLValue(req.KindCode), nullableSQLValue(req.NomenclatureID), nullableSQLValue(req.UserID), nullableSQLValue(req.Status)}
}

func (r *ReportingRepository) uniqueDocumentCount(ctx context.Context, tx *sql.Tx, start, end time.Time, req models.ReportRequest) (int, error) {
	var count int
	if req.Template != "organizations" {
		err := tx.QueryRowContext(ctx, "SELECT COUNT(DISTINCT d.id) "+r.controlQuery(req), deadlineReportArgs(req, start, end, models.OrganizationTimezone)...).Scan(&count)
		return count, err
	}
	err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT d.id) FROM documents d
		LEFT JOIN document_correspondent_registrations cr ON cr.document_id=d.id AND d.kind='incoming_letter'
		LEFT JOIN outgoing_document_details od ON od.document_id=d.id AND d.kind='outgoing_letter'
		WHERE d.kind IN ('incoming_letter','outgoing_letter') AND `+r.documentPeriodPredicate(req)+` AND `+r.scope.readPredicate("d")+`
		AND (cr.correspondent_org_id IS NOT NULL OR od.recipient_org_id IS NOT NULL)
		AND ($3::uuid IS NULL OR cr.correspondent_org_id=$3::uuid OR od.recipient_org_id=$3::uuid)
		AND ($4::text IS NULL OR d.kind=$4) AND ($5::uuid IS NULL OR d.nomenclature_id=$5::uuid)
		AND ($6::uuid IS NULL OR d.created_by=$6::uuid)`, start, end, nullableSQLValue(req.OrganizationID), nullableSQLValue(req.KindCode), nullableSQLValue(req.NomenclatureID), nullableSQLValue(req.UserID)).Scan(&count)
	return count, err
}

func (r *ReportingRepository) documentPeriodPredicate(req models.ReportRequest) string {
	if req.PeriodBasis == "due_date" || req.PeriodBasis == "executed_on" {
		return `EXISTS(SELECT 1 FROM document_deadline_controls a WHERE a.document_id=d.id AND ` + r.scope.deadlinePredicate() + ` AND ` + reportPeriodColumn(req) + ` >= $1::date AND ` + reportPeriodColumn(req) + ` <= $2::date)`
	}
	return `d.registration_date >= $1::date AND d.registration_date <= $2::date`
}
func (r *ReportingRepository) filterDescription(ctx context.Context, tx *sql.Tx, req models.ReportRequest) (string, error) {
	people := r.scope.executorOptionsSQL
	if req.Template == "organizations" {
		people = r.scope.userOptionsSQL
	}
	area := "по отделу"
	if r.scope.full {
		area = "вся организация"
	}
	parts := []string{"Область: " + area, "Основание периода: " + map[string]string{"registration_date": "дата регистрации документа", "due_date": "срок контроля", "executed_on": "фактическая дата исполнения"}[req.PeriodBasis]}
	for _, filter := range []struct {
		id, label string
		query     func() string
	}{{req.OrganizationID, "Организация", r.organizationsSQL}, {req.DepartmentID, "Подразделение", r.departmentsSQL}, {req.NomenclatureID, "Дело", r.scope.nomenclatureOptionsSQL}, {req.UserID, "Сотрудник", people}} {
		if filter.id == "" {
			continue
		}
		var label string
		err := tx.QueryRowContext(ctx, "SELECT label FROM ("+filter.query()+") AS opts(value,label) WHERE value=$1", filter.id).Scan(&label)
		if err == sql.ErrNoRows {
			return "", models.NewBadRequest("недоступное значение фильтра")
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, filter.label+": "+label)
	}
	if req.KindCode != "" {
		parts = append(parts, "Вид: "+models.DocumentKind(req.KindCode).Label())
	}
	if req.Status != "" {
		parts = append(parts, "Состояние: "+req.Status)
	}
	return strings.Join(parts, "; "), nil
}

func (r *ReportingRepository) openOverdueCount(ctx context.Context, tx *sql.Tx, asOf time.Time, req models.ReportRequest) (int, error) {
	var count int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM document_deadline_controls a JOIN documents d ON d.id=a.document_id JOIN deadline_executors e ON e.id=a.executor_id LEFT JOIN users u ON u.id=e.user_id WHERE a.status='active' AND a.due_date < $1::date AND `+r.scope.deadlinePredicate()+` AND ($2::uuid IS NULL OR u.department_id=$2::uuid) AND ($3::text IS NULL OR d.kind=$3) AND ($4::uuid IS NULL OR d.nomenclature_id=$4::uuid) AND ($5::uuid IS NULL OR a.executor_id=$5::uuid) AND ($6::text IS NULL OR a.status=$6)`, asOf.Format(time.DateOnly), nullableSQLValue(req.DepartmentID), nullableSQLValue(req.KindCode), nullableSQLValue(req.NomenclatureID), nullableSQLValue(req.UserID), nullableSQLValue(req.Status)).Scan(&count)
	return count, err
}

func (r *ReportingRepository) FilterOptions() (*models.ReportFilters, error) {
	stats := r.scope
	nomenclature, err := stats.GetNomenclatureOptions()
	if err != nil {
		return nil, err
	}
	users, err := stats.GetUserOptions()
	if err != nil {
		return nil, err
	}
	kinds := make([]models.StatisticsOption, 0)
	for _, spec := range models.AllDocumentKindSpecs() {
		kinds = append(kinds, models.StatisticsOption{Value: string(spec.Code), Label: spec.Name})
	}
	executors, err := stats.GetExecutorOptions()
	if err != nil {
		return nil, err
	}
	departments, err := r.options(r.departmentsSQL())
	if err != nil {
		return nil, err
	}
	organizations, err := r.options(r.organizationsSQL())
	if err != nil {
		return nil, err
	}
	return &models.ReportFilters{Kinds: kinds, Nomenclature: nomenclature, Users: users, Executors: executors, Departments: departments, Organizations: organizations}, nil
}

func (r *ReportingRepository) options(query string) ([]models.StatisticsOption, error) {
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOptions(rows)
}

func (r *ReportingRepository) departmentsSQL() string {
	return `SELECT DISTINCT dep.id::text,dep.name FROM departments dep JOIN users u ON u.department_id=dep.id JOIN deadline_executors e ON e.user_id=u.id JOIN document_deadline_controls a ON a.executor_id=e.id JOIN documents d ON d.id=a.document_id WHERE ` + r.scope.deadlinePredicate() + ` ORDER BY dep.name`
}

func (r *ReportingRepository) organizationsSQL() string {
	return `SELECT DISTINCT o.id::text,o.name FROM organizations o WHERE EXISTS(SELECT 1 FROM documents d LEFT JOIN document_correspondent_registrations cr ON cr.document_id=d.id LEFT JOIN outgoing_document_details od ON od.document_id=d.id WHERE (cr.correspondent_org_id=o.id OR od.recipient_org_id=o.id) AND ` + r.scope.readPredicate("d") + `) ORDER BY o.name`
}
