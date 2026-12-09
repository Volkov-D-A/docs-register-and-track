package integrationdb

import (
	"database/sql"
	"testing"
)

type fixtureExecutor interface {
	Exec(string, ...any) (sql.Result, error)
}

// SeedLetterStaff supplies the two controlled names used by outgoing letter fixtures.
func SeedLetterStaff(t testing.TB, db fixtureExecutor, author, executor string) {
	t.Helper()
	for _, row := range []struct{ query, name string }{
		{"INSERT INTO resolution_authors(name) VALUES($1) ON CONFLICT DO NOTHING", author},
		{"INSERT INTO resolution_executors(name) VALUES($1) ON CONFLICT DO NOTHING", executor},
	} {
		if _, err := db.Exec(row.query, row.name); err != nil {
			t.Fatal(err)
		}
	}
}
