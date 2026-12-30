package backup

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestDatabaseOnlyBackupRestoreIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		_, err := exec.LookPath(tool)
		require.NoError(t, err, "PostgreSQL tools are required")
	}
	pg := integrationPostgreSQL(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	user, nom, doc, main, co, control := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err := db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,password_change_required) VALUES($1,'backup-control','test','Backup','User',true,false)`, user)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'admin')`, user)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Backup','B',2026,ARRAY['incoming_letter'])`, nom)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents(id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by) VALUES($1, 'incoming_letter', $2, 'B/1', '2026-10-14', 'Письмо', 'Backup', $3)`, doc, nom, user)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO deadline_executors(id,name,institution) VALUES($1,'Основной','Учреждение'),($2,'Соисполнитель','Учреждение')`, main, co)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_deadline_controls(id,document_id,created_by,executor_id,co_executor_ids,subject,due_date) VALUES($1,$2,$3,$4,ARRAY[$5]::uuid[],'Сохранить контроль','2026-10-20')`, control, doc, user, main, co)
	require.NoError(t, err)
	service := Service{DB: db}
	require.NoError(t, service.requireDedicatedTarget(ctx))
	require.NoError(t, ValidateControlReferences(ctx, db))
	stage := t.TempDir()
	dump := filepath.Join(stage, "database.dump")
	require.NoError(t, pg.Dump(ctx, dump, 16<<20))
	digest, size, err := FileDigest(dump)
	require.NoError(t, err)
	m := Manifest{Format: ArchiveFormat, ID: uuid.NewString(), CreatedAt: time.Now().UTC(), DatabaseSHA256: digest, DatabaseSize: size}
	require.NoError(t, db.QueryRow(`SELECT version FROM schema_migrations`).Scan(&m.Schema))
	require.NoError(t, writeJSONFile(filepath.Join(stage, "manifest.json"), m))
	archive := filepath.Join(t.TempDir(), "copy.tar.gz")
	require.NoError(t, Pack(ctx, stage, archive, m))
	prepared, err := PrepareRestore(ctx, pg, archive, filepath.Join(t.TempDir(), "verified"), 16<<20, m.Schema)
	require.NoError(t, err)
	require.Equal(t, ArchiveFormat, prepared.Manifest.Format)
	// Exercise the production replacement coordinator on the disposable database.
	recovery := t.TempDir()
	service.Directory, service.PostgreSQL, service.Schema = recovery, pg, m.Schema
	op := operation{BackupOperation: models.BackupOperation{ID: uuid.NewString(), CopyID: m.ID, Kind: "restore"}}
	require.NoError(t, service.coordinateReplacement(ctx, &op, prepared, prepared, service.installReplacement, db.PingContext))
	require.Equal(t, "completed", op.State)
	var subject, executor string
	var coCount int
	require.NoError(t, db.QueryRow(`SELECT subject,executor_id::text,cardinality(co_executor_ids) FROM document_deadline_controls WHERE id=$1`, control).Scan(&subject, &executor, &coCount))
	require.Equal(t, "Сохранить контроль", subject)
	require.Equal(t, main.String(), executor)
	require.Equal(t, 1, coCount)
	_, err = os.Stat(filepath.Join(recovery, "recovery-required"))
	require.True(t, os.IsNotExist(err))
}

func TestDatabaseCredentialsWithSpecialCharactersIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	cfg := integrationPostgreSQL(t).Config

	user := "docflow_" + uuid.NewString()
	role := pq.QuoteIdentifier(user)
	password := `some space ' and \ backslash`
	_, err := db.Exec("CREATE ROLE " + role + " LOGIN PASSWORD " + pq.QuoteLiteral(password))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec("DROP ROLE " + role)
		require.NoError(t, err)
	})
	cfg.User, cfg.Password = user, password
	serverDB, err := database.Connect(cfg)
	require.NoError(t, err)
	defer serverDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	backupDB, err := (PostgreSQL{Config: cfg}).Open(ctx)
	require.NoError(t, err)
	defer backupDB.Close()

	for _, pool := range []*sql.DB{serverDB.SQLDB(), backupDB} {
		var actual string
		require.NoError(t, pool.QueryRowContext(ctx, "SELECT current_user").Scan(&actual))
		require.Equal(t, user, actual)
	}
}

func integrationPostgreSQL(t *testing.T) PostgreSQL {
	t.Helper()
	options, err := pq.NewConfig(os.Getenv("DOCFLOW_INTEGRATION_DSN"))
	require.NoError(t, err)
	return PostgreSQL{Config: config.DatabaseConfig{
		Host: options.Host, Port: int(options.Port), User: options.User, Password: options.Password,
		DBName: options.Database, SSLMode: string(options.SSLMode),
	}}
}

func TestDedicatedTargetIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	service := Service{DB: db}
	ctx := context.Background()
	require.NoError(t, service.requireDedicatedTarget(ctx))
	_, err := db.Exec("CREATE TABLE unrelated(id int)")
	require.NoError(t, err)
	require.ErrorContains(t, service.requireDedicatedTarget(ctx), "выделенную БД")
	_, err = db.Exec("DROP TABLE unrelated; CREATE FUNCTION unrelated() RETURNS int LANGUAGE sql AS 'SELECT 1'")
	require.NoError(t, err)
	require.ErrorContains(t, service.requireDedicatedTarget(ctx), "посторонние функции")
}
