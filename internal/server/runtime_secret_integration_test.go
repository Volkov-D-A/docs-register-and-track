package server

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestPostgresRuntimeSecretConnectsIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	dsn, err := pq.NewConfig(os.Getenv("DOCFLOW_INTEGRATION_DSN"))
	require.NoError(t, err)
	const user = "docflow_runtime_secret_test"
	const password = ` literal $() ' pass\word `
	role := pq.QuoteIdentifier(user)
	_, err = db.Exec("CREATE ROLE " + role + " LOGIN PASSWORD " + pq.QuoteLiteral(password))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec("DROP ROLE " + role)
		require.NoError(t, err)
	})
	t.Setenv("POSTGRES_CONTAINER", dsn.Host)
	t.Setenv("POSTGRES_PORT", strconv.Itoa(int(dsn.Port)))
	t.Setenv("POSTGRES_USER", user)
	t.Setenv("POSTGRES_DB", dsn.Database)
	t.Setenv("POSTGRES_SSLMODE", string(dsn.SSLMode))
	t.Setenv("POSTGRES_PASSWORD", "")
	file := filepath.Join(t.TempDir(), "password")
	require.NoError(t, os.WriteFile(file, []byte(password+"\r\n"), 0600))
	t.Setenv("POSTGRES_PASSWORD_FILE", file)
	cfg, err := config.LoadServer()
	require.NoError(t, err)

	connected, err := database.Connect(cfg.Database)
	if err != nil {
		t.Fatal("configured runtime secret could not authenticate to PostgreSQL")
	}
	defer connected.Close()
	var loggedIn string
	require.NoError(t, connected.QueryRow("SELECT current_user").Scan(&loggedIn))
	require.Equal(t, user, loggedIn)

	cfg.Database.Password = "wrong"
	unexpected, err := database.Connect(cfg.Database)
	if unexpected != nil {
		unexpected.Close()
	}
	var pgErr *pq.Error
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, pq.ErrorCode("28P01"), pgErr.Code)
}
