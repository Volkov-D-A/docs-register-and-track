package server

import (
	"context"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	services "github.com/Volkov-D-A/docs-register-and-track/internal/server/services"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDeadlineStatisticsAndReportsScopeIntegration(t *testing.T) {
	f := newDeadlineFixture(t)
	ctx := context.Background()
	wrapped := database.Wrap(f.db)
	_, err := f.db.Exec(`UPDATE documents SET registration_date='2026-09-15' WHERE id=$1`, f.docs[0])
	require.NoError(t, err)
	for _, executed := range []string{"2026-10-01", "2026-10-31"} {
		req := f.request()
		req.ExecutorID = f.external
		req.CoExecutorIDs = []string{f.users[0].String()}
		c, err := f.service(0).Create(ctx, req)
		require.NoError(t, err)
		_, err = f.db.Exec(`UPDATE document_deadline_controls SET created_at='2026-10-01T20:30:00Z' WHERE id=$1`, c.ID)
		require.NoError(t, err)
		_, err = f.service(0).Complete(ctx, c.ID, models.CompleteDeadlineRequest{Version: c.Version, ExecutedOn: executed})
		require.NoError(t, err)
	}
	_, err = f.db.Exec(`INSERT INTO document_deadline_controls(id,document_id,created_by,executor_id,subject,due_date,created_at,status,executed_on,completed_at,completed_by)
		VALUES($1,$2,$3,$4,'Hidden','2026-10-10','2026-10-01T20:30:00Z','completed','2026-11-13','2026-11-13T08:00:00Z',$3)`, uuid.New(), f.docs[3], f.users[0], f.users[4])
	require.NoError(t, err)
	stats := repository.NewStatisticsRepository(wrapped).ForUser(f.users[0])
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0)
	monthly, err := stats.GetDeadlineMonthlyOverview(start, end)
	require.NoError(t, err)
	require.Equal(t, 2, monthly[9].Total)
	require.Equal(t, 1, monthly[9].Overdue)
	executor, err := stats.GetDeadlineMonthlyByExecutor(start, end)
	require.NoError(t, err)
	require.Len(t, executor, 1)
	require.Equal(t, "Внешний исполнитель", executor[0].CategoryName)
	states, err := stats.GetDeadlineStatusCounts()
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, "completed", states[0].Key)
	require.Equal(t, 2, states[0].Count)
	report, err := stats.GetDeadlineReport(start, end, true, f.external)
	require.NoError(t, err)
	require.Len(t, report, 1)
	require.Equal(t, 1, report[0].Count)
	empty := repository.NewStatisticsRepository(wrapped).ForUser(f.users[3])
	total, err := empty.GetDocumentTotalByYear(start, end)
	require.NoError(t, err)
	require.Zero(t, total)
	people, err := empty.GetExecutorOptions()
	require.NoError(t, err)
	require.Empty(t, people)
	dept := uuid.New()
	_, err = f.db.Exec(`INSERT INTO departments(id,name) VALUES($1,'Reports')`, dept)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE users SET department_id=$1 WHERE id=$2`, dept, f.users[0])
	require.NoError(t, err)
	reports := services.NewReportingService(repository.NewReportingRepository(wrapped).ForDepartment(dept))
	for _, template := range []string{"department_load", "execution_time", "overdue_rate"} {
		result, err := reports.Run(ctx, models.ReportRequest{Template: template, StartDate: "2026-10-01", EndDate: "2026-10-31", PeriodBasis: "executed_on"})
		require.NoError(t, err)
		require.Equal(t, 2, result.Summary.Count)
		if template == "overdue_rate" {
			require.Equal(t, 1, result.Summary.Overdue)
			require.Equal(t, float64(50), result.Summary.Metric)
		}
	}
	inside, err := reports.Run(ctx, models.ReportRequest{Template: "department_load", StartDate: "2026-10-02", EndDate: "2026-10-30", PeriodBasis: "executed_on"})
	require.NoError(t, err)
	require.Zero(t, inside.Summary.Count)
	require.Empty(t, inside.Rows)
	for _, basis := range []string{"registration_date", "due_date", "executed_on"} {
		result, err := reports.Run(ctx, models.ReportRequest{Template: "department_load", StartDate: "2026-09-01", EndDate: "2026-09-30", PeriodBasis: basis})
		require.NoError(t, err)
		if basis == "registration_date" {
			require.Equal(t, 2, result.Summary.Count)
		} else {
			require.Zero(t, result.Summary.Count)
		}
	}
	_, err = f.db.Exec(`INSERT INTO organizations(id,name) VALUES($1,'Visible organization')`, uuid.New())
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO document_correspondent_registrations(document_id,registration_number,registration_date,correspondent_org_id,position) SELECT $1,'A','2026-09-15',id,1 FROM organizations WHERE name='Visible organization'`, f.docs[0])
	require.NoError(t, err)
	result, err := reports.Run(ctx, models.ReportRequest{Template: "organizations", StartDate: "2026-10-01", EndDate: "2026-10-31", PeriodBasis: "due_date"})
	require.NoError(t, err)
	require.Equal(t, 1, result.Summary.UniqueDocuments)
	require.Equal(t, 1, result.Summary.Incoming)
	hiddenOrg := uuid.New()
	_, err = f.db.Exec(`INSERT INTO organizations(id,name) VALUES($1,'Linked organization')`, hiddenOrg)
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO outgoing_document_details(document_id,sender_signatory,sender_executor,recipient_org_id,addressee)
		VALUES($1,NULL,NULL,$2,NULL)`, f.docs[3], hiddenOrg)
	require.NoError(t, err)
	filteredRequest := models.ReportRequest{
		Template: "organizations", StartDate: "2026-09-01", EndDate: "2026-10-31",
		OrganizationID: hiddenOrg.String(),
	}
	checkScope := func(t *testing.T, linked bool) {
		t.Helper()
		wantKinds := []models.StatisticsSeriesPoint{{Month: 9, CategoryKey: "incoming_letter", Value: 1}}
		wantRegistrars := []models.StatisticsSeriesPoint{{Month: 9, CategoryKey: f.users[0].String(), CategoryName: "Test User", Value: 1}}
		wantRating := []models.StatisticsReportRow{{Key: f.external, Name: "Внешний исполнитель", Count: 1}}
		wantExecutors := []models.StatisticsOption{{Value: f.external, Label: "Внешний исполнитель"}}
		wantDocuments := []models.StatisticsReportRow{{Key: f.incomingNomenclature.String(), Name: "deadline-in - Incoming (2026)", Count: 1}}
		if linked {
			wantKinds = append(wantKinds, models.StatisticsSeriesPoint{Month: 10, CategoryKey: "outgoing_letter", Value: 1})
			wantRegistrars = append(wantRegistrars, models.StatisticsSeriesPoint{Month: 10, CategoryKey: f.users[0].String(), CategoryName: "Test User", Value: 1})
			wantRating = append(wantRating, models.StatisticsReportRow{Key: f.users[4].String(), Name: "Test User", Count: 1})

			wantDocuments = append(wantDocuments, models.StatisticsReportRow{Key: f.outgoingNomenclature.String(), Name: "deadline-out - Outgoing (2026)", Count: 1})
		}
		total, err := stats.GetDocumentTotalByYear(start, end)
		require.NoError(t, err)
		require.Equal(t, len(wantKinds), total)
		kinds, err := stats.GetMonthlyDocumentCountsByKind(start, end)
		require.NoError(t, err)
		require.Equal(t, wantKinds, kinds)
		registrars, err := stats.GetMonthlyDocumentCountsByRegistrar(start, end)
		require.NoError(t, err)
		require.Equal(t, wantRegistrars, registrars)
		documents, err := stats.GetDocumentReport(start, end, "nomenclature", "", "", "")
		require.NoError(t, err)
		require.Equal(t, wantDocuments, documents)
		rating, err := stats.GetDeadlineOverdueRating(start, end)
		require.NoError(t, err)
		require.ElementsMatch(t, wantRating, rating)
		filters, err := reports.FilterOptions()
		require.NoError(t, err)
		require.ElementsMatch(t, wantExecutors, filters.Executors)

		unfilteredRequest := filteredRequest
		unfilteredRequest.OrganizationID = ""
		unfiltered, err := reports.Run(ctx, unfilteredRequest)
		require.NoError(t, err)
		require.Equal(t, len(wantKinds), unfiltered.Summary.UniqueDocuments)
		require.Equal(t, 1, unfiltered.Summary.Incoming)
		require.Equal(t, len(wantKinds)-1, unfiltered.Summary.Outgoing)

		filtered, err := reports.Run(ctx, filteredRequest)
		linkedOption := models.StatisticsOption{Value: filteredRequest.OrganizationID, Label: "Linked organization"}
		if linked {
			require.NoError(t, err)
			require.Contains(t, filters.Organizations, linkedOption)
			for _, template := range []string{"department_load", "execution_time", "overdue_rate", "organizations"} {
				foreign, err := reports.Run(ctx, models.ReportRequest{Template: template, PeriodBasis: "executed_on", StartDate: "2026-11-13", EndDate: "2026-11-13"})
				require.NoError(t, err)
				require.Empty(t, foreign.Rows, template)
				require.Zero(t, foreign.Summary.UniqueDocuments, template)
			}
			require.Equal(t, 1, filtered.Summary.UniqueDocuments)
			require.Equal(t, 1, filtered.Summary.Outgoing)
			require.Len(t, filtered.Rows, 1)
			require.Equal(t, linkedOption.Value, filtered.Rows[0].Key)
			require.Equal(t, linkedOption.Label, filtered.Rows[0].Name)
			require.Equal(t, 1, filtered.Rows[0].Outgoing)
		} else {
			require.NotContains(t, filters.Organizations, linkedOption)
			require.EqualError(t, err, "VALIDATION_ERROR: недоступное значение фильтра")
			require.Nil(t, filtered)
		}
	}
	t.Run("before linking", func(t *testing.T) { checkScope(t, false) })
	_, err = f.db.Exec(`INSERT INTO document_links(source_document_id,target_document_id,link_type,created_by) VALUES($1,$2,'related',$3)`, f.docs[0], f.docs[3], f.users[0])
	require.NoError(t, err)
	t.Run("while linked", func(t *testing.T) { checkScope(t, true) })
	_, err = f.db.Exec(`DELETE FROM document_links WHERE source_document_id=$1 AND target_document_id=$2`, f.docs[0], f.docs[3])
	require.NoError(t, err)
	t.Run("after unlinking", func(t *testing.T) { checkScope(t, false) })
	options, err := services.NewReportingService(repository.NewReportingRepository(wrapped).ForDepartment(uuid.New())).FilterOptions()
	require.NoError(t, err)
	require.Empty(t, options.Executors)
	require.Empty(t, options.Users)
	require.Empty(t, options.Organizations)
	require.Empty(t, options.Nomenclature)
}

func TestDepartmentStatisticsDocumentsAndControlsIntegration(t *testing.T) {
	f := newDeadlineFixture(t)
	dept := uuid.New()
	_, err := f.db.Exec(`INSERT INTO departments(id,name) VALUES($1,'Statistics department')`, dept)
	require.NoError(t, err)
	_, err = f.db.Exec(`UPDATE users SET department_id=$1 WHERE id IN ($2,$3)`, dept, f.users[2], f.users[3])
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO document_deadline_controls(id, document_id, created_by, executor_id, co_executor_ids, subject, due_date)
 VALUES(gen_random_uuid(),$1,$2,$3,ARRAY[$4::uuid],'both','2026-10-10'),
 (gen_random_uuid(),$1,$2,$2,ARRAY[$3::uuid],'coexecutor only','2026-10-10'),
 (gen_random_uuid(),$1,$2,$2,'{}','outside department','2026-10-10')`, f.docs[0], f.users[0], f.users[2], f.users[3])
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO document_links(source_document_id,target_document_id,link_type,created_by) VALUES($1,$2,'related',$4),($3,$2,'related',$4)`, f.docs[0], f.docs[1], f.docs[2], f.users[0])
	require.NoError(t, err)
	reports := services.NewReportingService(repository.NewReportingRepository(database.Wrap(f.db)).ForDepartment(dept))
	result, err := reports.Run(context.Background(), models.ReportRequest{Template: "department_load", PeriodBasis: "due_date", StartDate: "2026-10-01", EndDate: "2026-10-31"})
	require.NoError(t, err)
	require.Equal(t, 2, result.Summary.Count)
	require.Equal(t, 1, result.Summary.UniqueDocuments)
	repo := repository.NewStatisticsRepository(database.Wrap(f.db)).ForDepartment(dept)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	total, err := repo.GetDocumentTotalByYear(start, start.AddDate(1, 0, 0))
	require.NoError(t, err)
	require.Equal(t, 3, total)
	// Either department grant independently includes the fourth, unlinked document.
	_, err = f.db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES('outgoing_letter','department',$1,'register')`, dept.String())
	require.NoError(t, err)
	total, err = repo.GetDocumentTotalByYear(start, start.AddDate(1, 0, 0))
	require.NoError(t, err)
	require.Equal(t, len(f.docs), total)
	_, err = f.db.Exec(`DELETE FROM document_permissions WHERE subject_type='department' AND subject_key=$1`, dept.String())
	require.NoError(t, err)
	_, err = f.db.Exec(`INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, dept, f.outgoingNomenclature)
	require.NoError(t, err)
	total, err = repo.GetDocumentTotalByYear(start, start.AddDate(1, 0, 0))
	require.NoError(t, err)
	require.Equal(t, len(f.docs), total)
	states, err := repo.GetDeadlineStatusCounts()
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, 2, states[0].Count)
}
