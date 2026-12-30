package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestReportingAggregatesIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	ctx := context.Background()
	department, user, nomenclature, firstOrg, secondOrg := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	incoming, outgoing := uuid.New(), uuid.New()
	_, err := db.Exec(`INSERT INTO departments(id,name) VALUES($1,'Reporting')`, department)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,department_id) VALUES($1,'report-user','hash','Report','User',true,$2)`, user, department)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Letters','R',2026,ARRAY['incoming_letter'])`, nomenclature)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO organizations(id,name) VALUES($1,'First'),($2,'Second')`, firstOrg, secondOrg)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents(id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by) VALUES
		($1, 'incoming_letter', $3, 'R-1', '2026-02-10', 'Письмо', 'Incoming', $4),
($2, 'outgoing_letter', $3, 'R-2', '2026-02-11', 'Письмо', 'Outgoing', $4)`, incoming, outgoing, nomenclature, user)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_correspondent_registrations(document_id,registration_number,registration_date,correspondent_org_id,position) VALUES
		($1,'C-1','2026-02-10',$2,1),($1,'C-2','2026-02-10',$3,2),($1,'C-3','2026-02-10',$2,3)`, incoming, firstOrg, secondOrg)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO outgoing_document_details(document_id, sender_signatory, sender_executor, recipient_org_id, addressee) VALUES
		($1, NULL,NULL,$2,NULL)`, outgoing, firstOrg)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_deadline_controls(id,document_id,executor_id,created_by,subject,status,due_date,created_at,executed_on,completed_at,completed_by) VALUES
 ($3,$1,$2,$2,'First','completed','2026-02-12','2026-02-10 08:00:00+00','2026-02-12','2026-02-12 08:00:00+00',$2),
 ($4,$1,$2,$2,'Second','completed','2026-02-12','2026-02-10 08:00:00+00','2026-02-13','2026-02-13 08:00:00+00',$2)`, incoming, user, uuid.New(), uuid.New())
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('incoming_letter','user',$1,'register'),('outgoing_letter','user',$1,'register')`, user.String())
	require.NoError(t, err)
	repo := NewReportingRepository(db).ForDepartment(department)
	start, end := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	orgs, err := repo.Run(ctx, models.ReportRequest{Template: "organizations"}, start, end)
	require.NoError(t, err)
	require.Len(t, orgs.Rows, 2)
	require.Equal(t, 1, orgs.Rows[0].Incoming)
	require.Equal(t, 1, orgs.Rows[0].Outgoing)
	require.Equal(t, 1, orgs.Rows[1].Incoming)
	_, err = db.Exec(`INSERT INTO documents(id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by)
		VALUES($1, 'incoming_letter', $2, 'R-3', '2026-02-12', 'Письмо', 'Without organization', $3)`, uuid.New(), nomenclature, user)
	require.NoError(t, err)
	orgs, err = repo.Run(ctx, models.ReportRequest{Template: "organizations"}, start, end)
	require.NoError(t, err)
	require.Equal(t, 2, orgs.Summary.UniqueDocuments)
	incomingOnly := models.ReportRequest{Template: "organizations", KindCode: "incoming_letter", OrganizationID: firstOrg.String(), UserID: user.String()}
	filteredOrgs, err := repo.Run(ctx, incomingOnly, start, end)
	require.NoError(t, err)
	require.Len(t, filteredOrgs.Rows, 1)
	require.Equal(t, 1, filteredOrgs.Rows[0].Incoming)
	require.Zero(t, filteredOrgs.Rows[0].Outgoing)
	require.Equal(t, 1, filteredOrgs.Summary.UniqueDocuments)
	load, err := repo.Run(ctx, models.ReportRequest{Template: "department_load"}, start, end)
	require.NoError(t, err)
	require.Len(t, load.Rows, 1)
	require.Equal(t, 2, load.Rows[0].Count)
	require.Equal(t, "2026-02", load.Rows[0].Period)
	filteredLoad, err := repo.Run(ctx, models.ReportRequest{Template: "department_load", KindCode: "incoming_letter", NomenclatureID: nomenclature.String(), UserID: user.String(), Status: "completed", DepartmentID: department.String()}, start, end)
	require.NoError(t, err)
	require.Len(t, filteredLoad.Rows, 1)
	require.Equal(t, 2, filteredLoad.Rows[0].Count)
	average, err := repo.Run(ctx, models.ReportRequest{Template: "execution_time"}, start, end)
	require.NoError(t, err)
	require.InDelta(t, 2.5, average.Rows[0].Metric, 0.01)
	overdue, err := repo.Run(ctx, models.ReportRequest{Template: "overdue_rate"}, start, end)
	require.NoError(t, err)
	require.Equal(t, 2, overdue.Rows[0].Count)
	require.Equal(t, 1, overdue.Rows[0].Overdue)
	require.InDelta(t, 50, overdue.Rows[0].Metric, 0.01)
	_, err = db.Exec(`INSERT INTO document_deadline_controls(id,document_id,executor_id,created_by,subject,status,due_date,created_at,executed_on,completed_at,completed_by) VALUES($3,$1,$2,$2,'Time zone boundary','completed','2026-03-01','2026-02-27 22:00:00+00','2026-03-01','2026-02-28 22:00:00+00',$2)`, incoming, user, uuid.New())
	require.NoError(t, err)
	march := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	localRows, err := repo.Run(ctx, models.ReportRequest{Template: "execution_time", PeriodBasis: "executed_on", Timezone: models.OrganizationTimezone}, march, march)
	require.NoError(t, err)
	require.Len(t, localRows.Rows, 1)
	require.Equal(t, 1, localRows.Rows[0].Count)
	_, err = db.Exec(`INSERT INTO document_deadline_controls(id,document_id,executor_id,created_by,subject,due_date,created_at) VALUES($3,$1,$2,$2,'Open overdue',CURRENT_DATE-2,CURRENT_TIMESTAMP-interval '3 days')`, incoming, user, uuid.New())
	require.NoError(t, err)
	open, err := repo.Run(ctx, models.ReportRequest{Template: "overdue_rate", DepartmentID: department.String()}, march.AddDate(100, 0, 0), march.AddDate(100, 0, 0))
	require.NoError(t, err)
	require.Empty(t, open.Rows)
	require.Equal(t, 1, open.Summary.OpenOverdue)

	// Hold the second filter lookup until a concurrent change commits.
	writer, err := sqlDB.Begin()
	require.NoError(t, err)
	defer writer.Rollback()
	_, err = writer.Exec("LOCK TABLE nomenclature IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	incomingOnly.NomenclatureID = nomenclature.String()
	done := make(chan error, 1)
	var snapshot *models.ReportResult
	go func() {
		result, readErr := repo.ForAll().Run(ctx, incomingOnly, start, end)
		snapshot = result
		done <- readErr
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := writer.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_locks WHERE relation='nomenclature'::regclass AND NOT granted)").Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)
	_, err = writer.Exec("UPDATE documents SET registration_date='2026-04-01' WHERE id=$1", incoming)
	require.NoError(t, err)
	require.NoError(t, writer.Commit())
	require.NoError(t, <-done)
	require.Len(t, snapshot.Rows, 1)
	require.Equal(t, 1, snapshot.Summary.UniqueDocuments)
}

func TestReportingRejectsTooManyAggregateRowsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	user := insertIntegrationUser(t, sqlDB, "report-volume")
	nom := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Volume','VOL',2026,ARRAY['outgoing_letter'])`, nom)
	execSQL(t, sqlDB, `INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('outgoing_letter','user',$1,'register')`, user.String())
	execSQL(t, sqlDB, `INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
		SELECT md5('doc-'||n)::uuid,'outgoing_letter',$1,'VOL-'||n,'2026-10-01','Письмо','Volume',$2
		FROM generate_series(1,$3) AS n`, nom, user, maxReportRows+1)
	execSQL(t, sqlDB, `INSERT INTO organizations(id,name)
		SELECT md5('org-'||n)::uuid,'Volume '||n FROM generate_series(1,$1) AS n`, maxReportRows+1)
	execSQL(t, sqlDB, `INSERT INTO outgoing_document_details(document_id,sender_signatory,sender_executor,recipient_org_id,addressee)
		SELECT md5('doc-'||n)::uuid,NULL,NULL,md5('org-'||n)::uuid,NULL
		FROM generate_series(1,$1) AS n`, maxReportRows+1)

	repo := NewReportingRepository(db).ForAll()
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	req := models.ReportRequest{Template: "organizations"}
	rows, err := repo.Run(context.Background(), req, day, day)
	require.ErrorContains(t, err, "больше 10 000 строк")
	require.Nil(t, rows)
	execSQL(t, sqlDB, `DELETE FROM documents WHERE registration_number=$1`, fmt.Sprintf("VOL-%d", maxReportRows+1))
	rows, err = repo.Run(context.Background(), req, day, day)
	require.NoError(t, err)
	require.Len(t, rows.Rows, maxReportRows)
}
