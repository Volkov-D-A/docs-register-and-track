package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/shared/releaseassets"
)

func TestVersionCommand(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	require.NoError(t, run([]string{"version"}, &stdout, &stderr))
	version, err := releaseassets.CurrentVersion()
	require.NoError(t, err)
	require.Equal(t, version+"\n", stdout.String())
	require.Empty(t, stderr.String())
}

func TestVersionCommandRejectsArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	require.EqualError(t, run([]string{"version", "extra"}, &stdout, &stderr), "version command does not accept arguments")
	require.Empty(t, stdout.String())
	require.Empty(t, stderr.String())
}

func TestCheckConfigCommand(t *testing.T) {
	for _, name := range []string{
		"POSTGRES_PASSWORD_FILE", "DOCFLOW_BACKUP_MAX_BYTES", "DOCFLOW_SERVER_LISTEN_ADDRESS",
		"DOCFLOW_AUTH_SESSION_TTL_HOURS", "DOCFLOW_OUTBOX_POLLING_INTERVAL_SECONDS",
		"DOCFLOW_OUTBOX_STALE_CLAIM_TIMEOUT_SECONDS", "DOCFLOW_OUTBOX_CONSUMER_TIMEOUT_SECONDS",
		"DOCFLOW_OUTBOX_PROCESSED_RETENTION_DAYS", "DOCFLOW_OUTBOX_CLEANUP_INTERVAL_MINUTES",
	} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	t.Setenv("POSTGRES_CONTAINER", "postgres")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_USER", "docflow")
	t.Setenv("POSTGRES_PASSWORD", "test")
	t.Setenv("POSTGRES_DB", "docflow")
	t.Setenv("POSTGRES_SSLMODE", "require")
	t.Setenv("SEQ_ENABLED", "false")
	t.Setenv("DOCFLOW_OUTBOX_BATCH_SIZE", "75")
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	require.NoError(t, run([]string{"check-config"}, &stdout, &stderr))
	require.Equal(t, "configuration is valid\n", stdout.String())
	require.Empty(t, stderr.String())
}

func TestServerCommandsRejectConfigFlag(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := run([]string{"check-config", "-config", "server.json"}, &stdout, &stderr)
	require.ErrorContains(t, err, "does not accept arguments")
}

func TestUnknownCommand(t *testing.T) {
	for _, command := range []string{"unknown", "recovery", "restore"} {
		t.Run(command, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			err := run([]string{command}, &stdout, &stderr)
			require.ErrorContains(t, err, "unknown command")
			require.Contains(t, stderr.String(), "Usage:")
		})
	}
}
