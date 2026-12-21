package integrationdb_test

import (
	"context"
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestEmbeddedMigrationsLifecycleIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)

	status, err := db.GetMigrationStatus(database.DefaultMigrationsPath)
	if err != nil {
		t.Fatalf("read migration status: %v", err)
	}
	if !status.UpToDate || !status.Compatible || status.AvailableCount == 0 || status.LatestAvailableVersion == 0 {
		t.Fatalf("unexpected migrated status: %+v", status)
	}
	latest := status.LatestAvailableVersion
	steps := status.AvailableCount
	for step := 0; step < steps; step++ {
		if status.CurrentVersion == 8 {
			checkFullReportsRollback(t, db)
		}
		if err := db.RollbackMigration(database.DefaultMigrationsPath); err != nil {
			t.Fatalf("rollback embedded migration step %d: %v", step, err)
		}
		previousVersion := status.CurrentVersion
		status, err = db.GetMigrationStatus(database.DefaultMigrationsPath)
		if err != nil || status == nil || status.Dirty || status.UpToDate || status.CurrentVersion >= previousVersion {
			t.Fatalf("unexpected status after rollback step %d: status=%+v err=%v", step, status, err)
		}
	}
	initialized, err := db.IsApplicationSchemaInitialized(context.Background())
	if err != nil || initialized || status.CurrentVersion != 0 {
		t.Fatalf("expected empty application schema after rollback: initialized=%t status=%+v err=%v", initialized, status, err)
	}
	if err := db.RunMigrations(database.DefaultMigrationsPath); err != nil {
		t.Fatalf("reapply embedded migrations: %v", err)
	}
	status, err = db.GetMigrationStatus(database.DefaultMigrationsPath)
	if err != nil || !status.UpToDate || !status.Compatible || status.Dirty || status.CurrentVersion != latest {
		t.Fatalf("migration status after reapply: status=%+v err=%v", status, err)
	}
	initialized, err = db.IsApplicationSchemaInitialized(context.Background())
	if err != nil || !initialized {
		t.Fatalf("expected initialized application schema after reapply: initialized=%t err=%v", initialized, err)
	}
}

func TestFreshSchemaExcludesUnusedHistoryIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	version, err := database.LatestSchemaVersion()
	if err != nil || version != 7 {
		t.Fatalf("expected schema version 007, version=%d err=%v", version, err)
	}
	var remaining int
	if err := sqlDB.QueryRow(`SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND (table_name,column_name) IN (('users','created_at'),('users','updated_at'),('user_system_permissions','id'),('user_system_permissions','created_at'),('document_command_idempotency','created_at'),('document_resolutions','updated_at'),('system_settings','updated_at'),('storage_statistics','refresh_failed_at'),('assignment_recipients','viewed_at'),('organizations','created_at'),('resolution_executors','created_at'),('nomenclature','created_at'),('nomenclature','updated_at'),('departments','created_at'),('departments','updated_at'),('user_substitutions','created_by'),('user_substitutions','created_at'),('user_substitutions','updated_at'),('user_events','actor_user_id'),('user_events','entity_id'),('user_events','metadata'))`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("obsolete columns in fresh schema: count=%d err=%v", remaining, err)
	}
	if err := sqlDB.QueryRow(`SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relname IN ('deadline_controls_co_executors','deadline_series_co_executors','idx_document_command_idempotency_created_at','idx_user_system_permissions_user_id','idx_documents_kind','idx_document_resolutions_document','idx_document_links_source','idx_incoming_doc_details_number','idx_outgoing_doc_details_number','idx_administrative_order_details_number','idx_doc_corr_reg_number','idx_citizen_appeal_details_applicant','idx_administrative_order_details_deadline','backup_jobs','backup_audit','idx_user_events_entity','assignments','assignment_series','assignment_recipients','assignment_co_executors','attachments','storage_statistics','user_substitutions','report_schedules','report_runs')`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("obsolete tables or index in fresh schema: count=%d err=%v", remaining, err)
	}
}

func TestValidateDSNIntegration(t *testing.T) {
	if err := integrationdb.ValidateDSN("postgres://user:pass@localhost/docflow_test_safe?sslmode=disable"); err != nil {
		t.Fatalf("safe dsn: %v", err)
	}
	if err := integrationdb.ValidateDSN("postgres://user:pass@localhost/docflow"); err == nil {
		t.Fatal("production-looking dsn was accepted")
	}
}

func checkFullReportsRollback(t *testing.T, db *database.DB) {
	t.Helper()
	_, err := db.Exec(`WITH inserted AS (
 INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic)
 VALUES(gen_random_uuid(),'rollback-reports','hash','Rollback','Reports',true) RETURNING id)
 INSERT INTO user_system_permissions(user_id,permission) SELECT id,'admin' FROM inserted UNION ALL SELECT id,'full_reports' FROM inserted`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.RollbackMigration(database.DefaultMigrationsPath); err == nil {
		t.Fatal("rollback allowed with active full_reports grant")
	}
	status, err := db.GetMigrationStatus(database.DefaultMigrationsPath)
	if err != nil || status.CurrentVersion != 8 || status.Dirty {
		t.Fatalf("unexpected status after blocked rollback: %+v, %v", status, err)
	}
	if _, err = db.Exec(`UPDATE user_system_permissions SET is_allowed=false WHERE permission='full_reports'`); err != nil {
		t.Fatal(err)
	}
}
