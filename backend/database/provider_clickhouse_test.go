package database

import (
	"context"
	"database/sql"
	"os"
	"testing"
)

// Unit test: empty dbName keeps the bare quoted table (connection-level
// default database applies).
func TestClickHouseTableQueryBareName(t *testing.T) {
	p := &clickHouseProvider{}
	if got, want := p.DefaultTableQuery("", "t", 10, 0), `SELECT * FROM "t" LIMIT 10`; got != want {
		t.Errorf("DefaultTableQuery = %q, want %q", got, want)
	}
	if got, want := p.PagedTableQuery("", "t", 10, 20), `SELECT * FROM "t" LIMIT 10 OFFSET 20`; got != want {
		t.Errorf("PagedTableQuery = %q, want %q", got, want)
	}
}

// Live smoke test for issue #1714: with no default database in the DSN,
// opening a view from a non-default database must work because PrepareExec
// pins the session database via USE. Skipped unless CLICKHOUSE_DSN is set:
//
//	CLICKHOUSE_DSN="clickhouse://default:pass@127.0.0.1:9001/?dial_timeout=10s" \
//	  go test ./backend/database/ -run TestClickHouseLive -count=1 -v
func TestClickHouseLive(t *testing.T) {
	dsn := os.Getenv("CLICKHOUSE_DSN")
	if dsn == "" {
		t.Skip("CLICKHOUSE_DSN not set; live test skipped")
	}
	p := &clickHouseProvider{}
	db, err := sql.Open(p.DriverName(), dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}

	if _, err := db.Exec("CREATE DATABASE IF NOT EXISTS chlivedb"); err != nil {
		t.Fatalf("create database: %v", err)
	}
	defer db.Exec("DROP DATABASE chlivedb")
	if _, err := db.Exec(`CREATE TABLE chlivedb.base (id UInt32, name String) ENGINE = MergeTree ORDER BY id`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO chlivedb.base VALUES (1,'a'), (2,'b')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := db.Exec(`CREATE VIEW chlivedb.my_view AS SELECT * FROM chlivedb.base`); err != nil {
		t.Fatalf("create view: %v", err)
	}

	// The data tab path: generated browse SQL with a bare view name, executed
	// through the same conn + PrepareExec round-trip as ExecuteQuery.
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	defer conn.Close()
	if err := p.PrepareExec(conn, "chlivedb"); err != nil {
		t.Fatalf("PrepareExec: %v", err)
	}
	rows, err := conn.QueryContext(ctx, p.DefaultTableQuery("chlivedb", "my_view", 100, 0))
	if err != nil {
		t.Fatalf("bare view query after PrepareExec USE: %v", err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	rows.Close()
	if n != 2 {
		t.Errorf("view rows = %d, want 2", n)
	}
}
