package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func clearServerTestEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"DOCFLOW_BACKUP_DIRECTORY",
		"DOCFLOW_SETTINGS_KEY_FILE",
		"DOCFLOW_BACKUP_MAX_BYTES",
		"POSTGRES_CONTAINER",
		"POSTGRES_USER",
		"POSTGRES_DB",
		"POSTGRES_SSLMODE",
		"POSTGRES_PASSWORD",
		"POSTGRES_PASSWORD_FILE",
		"SEQ_URL",
		"SEQ_READ_KEY_FILE",
		"DOCFLOW_SERVER_LISTEN_ADDRESS",
		"POSTGRES_PORT",
		"DOCFLOW_OUTBOX_POLLING_INTERVAL_SECONDS",
		"DOCFLOW_OUTBOX_BATCH_SIZE",
		"DOCFLOW_OUTBOX_STALE_CLAIM_TIMEOUT_SECONDS",
		"DOCFLOW_OUTBOX_CONSUMER_TIMEOUT_SECONDS",
		"DOCFLOW_OUTBOX_PROCESSED_RETENTION_DAYS",
		"DOCFLOW_OUTBOX_CLEANUP_INTERVAL_MINUTES",
		"DOCFLOW_AUTH_SESSION_TTL_HOURS",
		"SEQ_ENABLED",
	} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
}

func TestLoadServerFromEnvironment(t *testing.T) {
	clearServerTestEnvironment(t)
	t.Setenv("POSTGRES_CONTAINER", "postgres")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_USER", "docflow")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	t.Setenv("POSTGRES_DB", "docflow")
	t.Setenv("POSTGRES_SSLMODE", "require")
	t.Setenv("SEQ_URL", "http://seq:80")
	t.Setenv("SEQ_READ_KEY_FILE", "/run/secrets/seq_read_key")
	t.Setenv("SEQ_ENABLED", "true")
	t.Setenv("DOCFLOW_OUTBOX_BATCH_SIZE", "50")

	cfg, err := LoadServer()
	require.NoError(t, err)
	require.Equal(t, "postgres", cfg.Database.Host)
	require.Equal(t, 5432, cfg.Database.Port)
	require.Equal(t, "docflow", cfg.Database.User)
	require.True(t, cfg.Seq.Enabled)
	require.Equal(t, "/run/secrets/seq_read_key", cfg.Seq.ReadKeyFile)
	require.Equal(t, 50, cfg.Outbox.BatchSize)
	require.Equal(t, 12, cfg.Server.SessionTTLHours)
}

func TestLoadServerRejectsInvalidEnvironmentValue(t *testing.T) {
	clearServerTestEnvironment(t)
	t.Setenv("POSTGRES_PORT", "not-a-port")

	_, err := LoadServer()
	require.ErrorContains(t, err, "POSTGRES_PORT must be an integer")
}

func TestPostgresRuntimeSecretFile(t *testing.T) {
	clearServerTestEnvironment(t)
	path := t.TempDir() + "/password"
	require.NoError(t, os.WriteFile(path, []byte(" literal $() ' password \r\n"), 0600))
	t.Setenv("POSTGRES_PASSWORD_FILE", path)
	t.Setenv("POSTGRES_PASSWORD", "")
	cfg, err := LoadServer()
	require.NoError(t, err)
	require.Equal(t, " literal $() ' password ", cfg.Database.Password)
	t.Setenv("POSTGRES_PASSWORD", "conflict")
	_, err = LoadServer()
	require.ErrorContains(t, err, "set only one of POSTGRES_PASSWORD and POSTGRES_PASSWORD_FILE")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_PASSWORD_FILE", path+"-absent")
	_, err = LoadServer()
	require.ErrorContains(t, err, "POSTGRES_PASSWORD_FILE")
}

func TestLoadServerBackupConfiguration(t *testing.T) {
	clearServerTestEnvironment(t)
	t.Setenv("DOCFLOW_BACKUP_DIRECTORY", "/server-backup")
	t.Setenv("DOCFLOW_SETTINGS_KEY_FILE", "/run/secrets/settings-key")
	t.Setenv("DOCFLOW_BACKUP_MAX_BYTES", "1073741824")
	cfg, err := LoadServer()
	require.NoError(t, err)
	require.Equal(t, "/server-backup", cfg.Backup.Directory)
	require.Equal(t, "/run/secrets/settings-key", cfg.Backup.KeyFile)
	require.EqualValues(t, 1073741824, cfg.Backup.MaxBytes)
	t.Setenv("DOCFLOW_BACKUP_MAX_BYTES", "0")
	_, err = LoadServer()
	require.ErrorContains(t, err, "DOCFLOW_BACKUP_MAX_BYTES")
}
