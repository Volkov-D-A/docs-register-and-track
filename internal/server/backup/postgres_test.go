package backup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestCheckDumpVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the pg_dump fixture is a POSIX executable")
	}
	for _, tc := range []struct {
		name, toolOutput string
		wantError        string
	}{
		{"matching major", "pg_dump (PostgreSQL) 18.3", ""},
		{"different major", "pg_dump (PostgreSQL) 17.9", "pg_dump major version 17 must match PostgreSQL major version 18"},
		{"invalid version", "unexpected", "invalid pg_dump version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "pg_dump"), []byte("#!/bin/sh\nprintf '%s\\n' '"+tc.toolOutput+"'\n"), 0700))
			t.Setenv("PATH", dir)
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectQuery("SHOW server_version_num").WillReturnRows(sqlmock.NewRows([]string{"server_version_num"}).AddRow(180002))

			err = CheckDumpVersion(context.Background(), db)
			if tc.wantError == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.wantError)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
