package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Unit test: empty dbName keeps the bare quoted table (connection-level
// default database applies).
func TestClickHouseTableQueryBareName(t *testing.T) {
	p := &clickHouseProvider{}
	if got, want := p.Dialect().DefaultTableQuery("", "t", 10, 0), `SELECT * FROM "t" LIMIT 10`; got != want {
		t.Errorf("DefaultTableQuery = %q, want %q", got, want)
	}
	if got, want := p.Dialect().PagedTableQuery("", "t", 10, 20), `SELECT * FROM "t" LIMIT 10 OFFSET 20`; got != want {
		t.Errorf("PagedTableQuery = %q, want %q", got, want)
	}
}

// Unit test: WithList variants use the explicit SELECT list, an empty one
// falls back to SELECT *.
func TestClickHouseTableQueryWithList(t *testing.T) {
	p := &clickHouseProvider{}
	list := `"k", finalizeAggregation("c") AS "c"`
	if got, want := p.DefaultTableQueryWithList("", "t", list, 10, 0), `SELECT `+list+` FROM "t" LIMIT 10`; got != want {
		t.Errorf("DefaultTableQueryWithList = %q, want %q", got, want)
	}
	if got, want := p.PagedTableQueryWithList("", "t", list, 10, 20), `SELECT `+list+` FROM "t" LIMIT 10 OFFSET 20`; got != want {
		t.Errorf("PagedTableQueryWithList = %q, want %q", got, want)
	}
	if got, want := p.DefaultTableQueryWithList("", "t", "", 10, 0), `SELECT * FROM "t" LIMIT 10`; got != want {
		t.Errorf("DefaultTableQueryWithList empty list = %q, want %q", got, want)
	}
	if got, want := p.PagedTableQueryWithList("", "t", "", 10, 20), `SELECT * FROM "t" LIMIT 10 OFFSET 20`; got != want {
		t.Errorf("PagedTableQueryWithList empty list = %q, want %q", got, want)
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
	if err := p.Dialect().PrepareConn(conn, "chlivedb"); err != nil {
		t.Fatalf("PrepareExec: %v", err)
	}
	rows, err := conn.QueryContext(ctx, p.Dialect().DefaultTableQuery("chlivedb", "my_view", 100, 0))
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

// Live test: tables with AggregateFunction columns (aggregate states, e.g.
// the countState() targets of an AggregatingMergeTree) cannot be browsed with
// SELECT * — clickhouse-go rejects the column type. BrowseSelectList swaps in
// finalizeAggregation(col) AS col, and a failed lookup must keep SELECT *.
// Same env gate as TestClickHouseLive.
func TestClickHouseLiveAggregateBrowse(t *testing.T) {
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
	if _, err := db.Exec(`CREATE TABLE chlivedb.agg_t (k String, note String, c AggregateFunction(count)) ENGINE = AggregatingMergeTree ORDER BY k`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	defer db.Exec("DROP TABLE chlivedb.agg_t")
	if _, err := db.Exec(`INSERT INTO chlivedb.agg_t SELECT 'a', '', countState() FROM numbers(10)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO chlivedb.agg_t SELECT 'b', '', countState() FROM numbers(3)`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// The browse path: SELECT * must fail at the driver before the fix.
	if _, err := db.Query("SELECT * FROM chlivedb.agg_t LIMIT 10"); err == nil {
		t.Fatal("expected plain SELECT * to fail on AggregateFunction columns")
	}

	result, err := BrowseTable(p, db, "chlivedb", "agg_t", BrowseOptions{Limit: 10})
	if err != nil {
		t.Fatalf("BrowseTable: %v", err)
	}
	if len(result.Rows) != 2 || result.Rows[0]["k"] != "a" || fmt.Sprint(result.Rows[0]["c"]) != "10" {
		t.Fatalf("browse rows: %+v", result.Rows)
	}

	// The generated-SQL path.
	list := p.BrowseSelectList(db, "chlivedb", "agg_t")
	if list == "" || !strings.Contains(list, `finalizeAggregation("c") AS "c"`) {
		t.Fatalf("BrowseSelectList = %q", list)
	}
	query := p.DefaultTableQueryWithList("chlivedb", "agg_t", list, 100, 0)
	rows, err := db.Query(query)
	if err != nil {
		t.Fatalf("generated SQL: %v", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if n != 2 {
		t.Errorf("generated SQL rows = %d, want 2", n)
	}

	// A table without aggregate columns keeps SELECT * (empty list).
	plain := p.BrowseSelectList(db, "chlivedb", "my_view")
	if plain != "" {
		t.Errorf("BrowseSelectList on plain table = %q, want empty", plain)
	}

	// Row updates: a single row goes through the mutation path, multi-row
	// batches are refused up front (mutations cannot roll back).
	if err := UpdateRowsAtomic(p, db, "chlivedb", "agg_t", []RowUpdate{
		{Set: map[string]any{"note": "updated"}, Where: map[string]any{"k": "a"}},
	}); err != nil {
		t.Fatalf("single-row mutation: %v", err)
	}
	err = UpdateRowsAtomic(p, db, "chlivedb", "agg_t", []RowUpdate{
		{Set: map[string]any{"note": "x"}, Where: map[string]any{"k": "a"}},
		{Set: map[string]any{"note": "y"}, Where: map[string]any{"k": "b"}},
	})
	if err == nil || !strings.Contains(err.Error(), "multi-row") {
		t.Fatalf("multi-row update error = %v, want multi-row rejection", err)
	}
}
