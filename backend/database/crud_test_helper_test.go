package database

import (
	"database/sql"
	"testing"
)

// execCRUD runs one dialect-built CRUD statement (providers no longer own
// CRUD execution; tests use the same build+exec path as the app).
func execCRUD(t *testing.T, db *sql.DB, dbName string, p Provider, build func(d Dialect) (string, []any, error)) error {
	t.Helper()
	sql, args, err := build(p.Dialect())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return ExecViaDialect(db, dbName, p.Dialect(), sql, args)
}
