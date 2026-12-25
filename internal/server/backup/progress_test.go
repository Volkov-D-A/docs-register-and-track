package backup

import (
	"context"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestProgressSurvivesReloadAndPreservesRetry(t *testing.T) {
	s := &Service{Directory: t.TempDir()}
	job := Job{ID: "a2b959cd-c532-4904-85d9-bf007a0d2467", State: "queued", CreatedAt: time.Now()}
	require.NoError(t, s.persist(&job))
	job.State = "transferring"
	require.NoError(t, s.persist(&job))
	require.NoError(t, s.persist(&job))
	job.State = "staged"
	job.Error = "transfer failed"
	require.NoError(t, s.persist(&job))
	job.State = "transferring"
	job.Error = ""
	require.NoError(t, s.persist(&job))
	jobs, err := s.Jobs()
	require.NoError(t, err)
	require.Len(t, jobs, 1)
	require.Equal(t, job.Stages, jobs[0].Stages)
	require.Len(t, jobs[0].Stages, 4)
	require.Equal(t, "transfer failed", jobs[0].Stages[2].Error)
	op := operation{BackupOperation: models.BackupOperation{ID: "a2b959cd-c532-4904-85d9-bf007a0d2469", CopyID: "a2b959cd-c532-4904-85d9-bf007a0d2468", Kind: "restore", State: "queued"}}
	require.NoError(t, s.persistOperation(&op))
	require.NoError(t, s.operationPhase(&op, "downloading", true))
	require.NoError(t, s.operationPhase(&op, "verifying", true))
	loaded, err := s.operation(op.ID)
	require.NoError(t, err)
	require.Equal(t, op.Stages, loaded.Stages)
	require.Len(t, loaded.Stages, 3)
}

func TestBackupAuditIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	defer db.Close()
	s := &Service{DB: db, Directory: t.TempDir()}
	job := Job{ID: "a2b959cd-c532-4904-85d9-bf007a0d2467", State: "completed", Actor: "schedule"}
	require.NoError(t, s.persist(&job))
	s.flushAudit(context.Background())
	s.flushAudit(context.Background())
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE user_name='Расписание'`).Scan(&count))
	require.Equal(t, 1, count)
	actor := "a2b959cd-c532-4904-85d9-bf007a0d2470"
	_, err := db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic) VALUES($1,'backup-actor','hash','Иванов','Иван',true)`, actor)
	require.NoError(t, err)
	userJob := Job{ID: "a2b959cd-c532-4904-85d9-bf007a0d2471", State: "completed", Actor: actor}
	require.NoError(t, s.persist(&userJob))
	s.flushAudit(context.Background())
	var name string
	require.NoError(t, db.QueryRow(`SELECT user_name FROM admin_audit_log WHERE outbox_deduplication_key=$1`, "backup:"+userJob.ID).Scan(&name))
	require.Equal(t, "Иванов Иван", name)
}

func TestAuditRecordsOnlyFinalBackupResultsIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	var expectedTotal int
	for _, kind := range []string{"", "restore", "delete"} {
		for _, state := range []string{"completed", "failed", "cancelled", "interrupted", "rolled_back", "rollback_failed", "recovery_required"} {
			t.Run(kind+"/"+state, func(t *testing.T) {
				s := &Service{DB: db, Directory: t.TempDir()}
				id := uuid.NewString()
				at := time.Now().UTC()
				stages := []models.BackupStage{{State: "queued", StartedAt: at}, {State: "verifying", StartedAt: at}}
				if kind == "" {
					job := Job{ID: id, State: state, Actor: "schedule", Stages: stages}
					require.NoError(t, s.persist(&job))
				} else {
					op := operation{BackupOperation: models.BackupOperation{ID: id, CopyID: id, Kind: kind, State: state, Stages: stages}, Actor: "schedule"}
					require.NoError(t, s.persistOperation(&op))
				}
				// A newer verification result and an in-progress backup must not be audited.
				verify := operation{BackupOperation: models.BackupOperation{ID: uuid.NewString(), CopyID: id, Kind: "verify", State: "completed", CreatedAt: at}, Actor: "schedule"}
				require.NoError(t, s.persistOperation(&verify))
				pending := Job{ID: uuid.NewString(), State: "staged", CreatedAt: at.Add(time.Second), Actor: "schedule"}
				require.NoError(t, s.persist(&pending))
				s.flushAudit(context.Background())
				s.flushAudit(context.Background())
				expectedTotal++
				var total int
				require.NoError(t, db.QueryRow(`SELECT count(*) FROM admin_audit_log`).Scan(&total))
				require.Equal(t, expectedTotal, total)
				var action, actor string
				require.NoError(t, db.QueryRow(`SELECT action, user_name FROM admin_audit_log WHERE outbox_deduplication_key=$1`, "backup:"+id).Scan(&action, &actor))
				require.Equal(t, "BACKUP", action)
				require.Equal(t, "Расписание", actor)
			})
		}
	}
}
