package repository

import (
	"context"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSectionMatrixIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	ctx := context.Background()
	r := NewDocumentAccessRepository(database.Wrap(db))
	user := insertIntegrationUser(t, db, "reader")
	other := insertIntegrationUser(t, db, "other")
	actor := &models.User{ID: other, LastName: "Test", FirstName: "Admin"}
	var notified []uuid.UUID
	worker := SectionWorker{DB: db, Notify: func(ids []uuid.UUID) { notified = append(notified, ids...) }}
	run := func(q string, args ...any) { execSQL(t, db, q, args...) }
	run("INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'admin')", other)
	verify := func() {
		t.Helper()
		for i := 0; ; i++ {
			require.Less(t, i, 25)
			more, err := worker.Step(ctx)
			require.NoError(t, err)
			if !more {
				break
			}
		}
		for _, id := range []uuid.UUID{user, other} {
			counts, pending, err := r.SectionCounts(id.String())
			require.NoError(t, err)
			require.False(t, pending)
			for _, spec := range models.AllDocumentKindSpecs() {
				var want int
				require.NoError(t, db.QueryRow(visibleDocumentClosure("$1")+"select count(*) from visible join documents using(id) where kind=$2", id, spec.Code).Scan(&want))
				require.Equal(t, want, counts[string(spec.Code)], "%s %s", id, spec.Code)
			}
		}
	}
	verify()
	run("insert into document_permissions(kind_code,subject_type,subject_key,action) values('incoming_letter','user',$1,'register')", user.String())
	verify()
	doc := func(kind string) uuid.UUID {
		id := uuid.New()
		run(`insert into nomenclature(id,name,index,year,kind_code,separator,numbering_mode) values($1,$2,$2,2026,$3,'/','index_and_number')`, id, id.String(), kind)
		run(`insert into documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by) values($1,$2,$1,'1',current_date,'Письмо','test',$3)`, id, kind, user)
		return id
	}
	a, b, c := doc("incoming_letter"), doc("outgoing_letter"), doc("citizen_appeal")
	verify()
	before, err := r.SectionRevision(ctx, user)
	require.NoError(t, err)
	run("UPDATE users SET is_active=CASE WHEN failed_login_attempts+1>=5 THEN false ELSE is_active END,failed_login_attempts=failed_login_attempts+1 WHERE id=$1", user)
	run("UPDATE users SET first_name='Edited',department_id=department_id,is_active=is_active WHERE id=$1", user)
	more, err := worker.Step(ctx)
	require.NoError(t, err)
	require.False(t, more)
	run("UPDATE users SET is_active=false WHERE id=$1", user)
	verify()
	run("UPDATE users SET is_active=true WHERE id=$1", user)
	verify()
	after, err := r.SectionRevision(ctx, user)
	require.NoError(t, err)
	require.Greater(t, after, before)
	link := func(x, y uuid.UUID) {
		run("insert into document_links(source_document_id,target_document_id,link_type,created_by) values($1,$2,'related',$3)", x, y, user)
	}
	// A healthy component precedes the failing linked component.
	d := doc("incoming_letter")
	link(a, c)
	run("ALTER TABLE section_members ADD CONSTRAINT forced_batch_failure CHECK(kind<>'citizen_appeal') NOT VALID")
	more, err = worker.Step(ctx)
	require.NoError(t, err)
	require.True(t, more)
	var saved bool
	require.NoError(t, db.QueryRow("SELECT EXISTS(SELECT FROM section_members WHERE document_id=$1)", d).Scan(&saved))
	require.True(t, saved)
	_, err = worker.Step(ctx)
	require.ErrorContains(t, err, "forced_batch_failure")
	run("ALTER TABLE section_members DROP CONSTRAINT forced_batch_failure")
	run("UPDATE section_queue SET retry_at=NULL")
	verify()
	run("UPDATE section_state SET counts='{}' WHERE user_id=$1", user)
	run("DELETE FROM document_links WHERE target_document_id=$1", c)
	more, err = worker.Step(ctx)
	require.NoError(t, err)
	_, pending, err := r.SectionCounts(user.String())
	require.NoError(t, err)
	require.True(t, pending)
	worker = SectionWorker{DB: db, Notify: worker.Notify}
	verify()
	run("UPDATE documents SET kind='outgoing_letter',nomenclature_id=$2,registration_number='2' WHERE id=$1", d, b)
	verify()
	run("DELETE FROM documents WHERE id=$1", d)
	verify()
	notified = nil
	link(a, b)
	link(b, c)
	verify()
	require.Equal(t, []uuid.UUID{user}, notified)
	link(a, c)
	run("delete from document_links where source_document_id=$1 and target_document_id=$2", a, b)
	verify()
	run("delete from document_links where source_document_id=$1", a)
	verify()
	tx, err := db.Begin()
	require.NoError(t, err)
	_, err = tx.Exec("delete from document_links")
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	more, err = worker.Step(ctx)
	require.NoError(t, err)
	require.False(t, more)
	run("insert into document_deadline_controls(id,document_id,executor_id,created_by,subject,due_date) values(gen_random_uuid(),$1,$2,$3,'control',current_date)", c, other, user)
	verify()
	run("update document_deadline_controls set executor_id=$1", user)
	verify()
	run("update document_deadline_controls set co_executor_ids=ARRAY[$1::uuid]", other)
	verify()
	run("UPDATE document_deadline_controls SET status='completed',executed_on=current_date,completed_at=now(),completed_by=$1", user)
	verify()
	run("UPDATE document_deadline_controls SET status='cancelled',executed_on=NULL,completed_at=NULL,completed_by=NULL,cancellation_reason='test'")
	verify()
	run("UPDATE document_deadline_controls SET status='active',cancellation_reason=''")
	verify()
	run("delete from document_deadline_controls")
	verify()
	run("delete from document_permissions where subject_key=$1", user.String())
	verify()
	dept := uuid.New()
	run("insert into departments(id,name) values($1,'D')", dept)
	run("update users set department_id=$1 where id=$2", dept, user)
	run("insert into document_permissions(kind_code,subject_type,subject_key,action) values('incoming_letter','department',$1,'register')", dept.String())
	verify()
	run("delete from document_permissions where subject_key=$1", dept.String())
	verify()
	run("insert into department_nomenclature(department_id,nomenclature_id) values($1,$2)", dept, b)
	verify()
	_, err = r.RebuildSections(ctx, actor, dto.SectionRebuild{})
	require.Error(t, err)
	for _, req := range []dto.SectionRebuild{{UserIDs: []string{user.String()}}, {DepartmentID: dept.String()}, {UserIDs: []string{user.String(), other.String()}}, {All: true}} {
		job, err := r.RebuildSections(ctx, actor, req)
		require.NoError(t, err)
		page, err := r.ListSections(ctx, "reader", dept.String(), 1)
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		require.True(t, page.Items[0].Pending)
		verify()
		progress, err := r.SectionJob(ctx, uuid.MustParse(job.ID))
		require.NoError(t, err)
		require.Equal(t, job.Total, progress.Done)
	}
	// A transfer commits while a department grant is still uncommitted.
	grant, err := db.Begin()
	require.NoError(t, err)
	_, err = grant.Exec("insert into document_permissions(kind_code,subject_type,subject_key,action) values('incoming_letter','department',$1,'register')", dept.String())
	require.NoError(t, err)
	run("update users set department_id=$1 where id=$2", dept, other)
	verify()
	require.NoError(t, grant.Commit())
	verify()
	run("delete from documents where id=$1", b)
	verify()
	run("delete from department_nomenclature")
	verify()
}

func TestSectionRetryIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	ctx := context.Background()
	id := insertIntegrationUser(t, db, "retry")
	actor := &models.User{ID: id, LastName: "Test", FirstName: "Admin"}
	repo := NewDocumentAccessRepository(database.Wrap(db))
	worker := SectionWorker{DB: db}
	drain := func() {
		for i := 0; ; i++ {
			require.Less(t, i, 10)
			more, err := worker.Step(ctx)
			require.NoError(t, err)
			if !more {
				return
			}
		}
	}
	drain()
	req := dto.SectionRebuild{UserIDs: []string{id.String()}}
	first, err := repo.RebuildSections(ctx, actor, req)
	require.NoError(t, err)
	// A failed publication must roll back membership changes and preserve the job.
	execSQL(t, db, `UPDATE section_state SET counts='{"incoming_letter":7}' WHERE user_id=$1`, id)
	execSQL(t, db, `ALTER TABLE section_state ADD CONSTRAINT forced_failure CHECK(false) NOT VALID`)
	_, err = worker.Step(ctx)
	require.ErrorContains(t, err, "forced_failure")
	state, err := repo.SectionJob(ctx, uuid.MustParse(first.ID))
	require.NoError(t, err)
	require.Equal(t, 1, state.Failed)
	require.Zero(t, state.Done)
	counts, pending, err := repo.SectionCounts(id.String())
	require.NoError(t, err)
	require.True(t, pending)
	require.Equal(t, 7, counts["incoming_letter"])
	execSQL(t, db, "ALTER TABLE section_state DROP CONSTRAINT forced_failure")
	second, err := repo.RebuildSections(ctx, actor, req)
	require.NoError(t, err)
	var notifications int
	worker = SectionWorker{DB: db, Notify: func(ids []uuid.UUID) { notifications += len(ids) }}
	drain()
	require.Equal(t, 1, notifications)
	for _, job := range []dto.SectionJob{first, second} {
		state, err = repo.SectionJob(ctx, uuid.MustParse(job.ID))
		require.NoError(t, err)
		require.Equal(t, 1, state.Done)
		require.Zero(t, state.Failed)
	}
	counts, pending, err = repo.SectionCounts(id.String())
	require.NoError(t, err)
	require.False(t, pending)
	require.Empty(t, counts)
	var audit int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM admin_audit_log WHERE action IN ('sections.rebuild.started','sections.rebuild.completed')").Scan(&audit))
	require.Equal(t, 4, audit)
}
