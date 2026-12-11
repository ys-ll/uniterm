package database

import (
	"os"
	"testing"

	"github.com/ys-ll/uniterm/backend/database/jdbcbridge"
)

// End-to-end plugin test: register a plugin, build its DSN, connect through
// the bridge driver. Requires a real JDBC driver + database (same env vars as
// the jdbcbridge integration test).
func TestJDBCPluginMySQL(t *testing.T) {
	jdbcURL := os.Getenv("JDBC_TEST_URL")
	if jdbcURL == "" {
		t.Skip("JDBC_TEST_URL not set")
	}
	cfg := JDBCPluginConfig{
		DBType:      "jdbc_unitermtest",
		Name:        "MySQL via JDBC",
		Jar:         os.Getenv("JDBC_TEST_JAR"),
		DriverClass: os.Getenv("JDBC_TEST_DRIVER"),
		URLTemplate: "jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true",
		Dialect:     "mysql",
		DefaultPort: 3306,
		Enabled:     true,
	}
	jdbcbridge.SetDataDir(t.TempDir())
	// Stop the shared bridge JVM so the temp dir can be removed at test end.
	t.Cleanup(jdbcbridge.Shutdown)
	if err := RegisterJDBCPlugin(cfg); err != nil {
		t.Fatalf("register: %v", err)
	}
	t.Cleanup(func() { UnregisterJDBCPlugin(cfg.DBType) })

	if _, ok := providers[cfg.DBType]; !ok {
		t.Fatalf("provider not registered under %s", cfg.DBType)
	}

	dsn, err := BuildDSN(cfg.DBType, "127.0.0.1", "root", "123456", "jdbctest", "", 13306)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	db, err := NewDB(cfg.DBType, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
	rows, err := db.Query("SELECT id, name FROM t_demo ORDER BY id LIMIT 2")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if n != 2 {
		t.Fatalf("got %d rows, want 2", n)
	}

	// dialect dispatch: the session provider must carry mysql quoting
	p, err := NewJDBCProviderFor(cfg.DBType, db)
	if err != nil {
		t.Fatalf("provider for session: %v", err)
	}
	if got, want := p.Dialect().Quote("tbl"), "`tbl`"; got != want {
		t.Fatalf("Quote = %q, want %q (mysql dialect not dispatched)", got, want)
	}

	// dialect browsing: schema discovery runs the family's information_schema
	// queries through the bridge driver
	tables, err := p.GetTables(db, "jdbctest")
	if err != nil {
		t.Fatalf("GetTables: %v", err)
	}
	found := false
	for _, ti := range tables {
		if ti.Name == "t_demo" {
			found = true
		}
	}
	if !found {
		t.Fatalf("t_demo missing from GetTables: %v", tables)
	}
	page, total, err := p.GetTablePage(db, "jdbctest", "", 0, 10)
	if err != nil {
		t.Fatalf("GetTablePage: %v", err)
	}
	if total == 0 || len(page) == 0 {
		t.Fatalf("GetTablePage empty: total=%d page=%v", total, page)
	}
	schema, err := p.GetTableSchema(db, "jdbctest", "t_demo")
	if err != nil {
		t.Fatalf("GetTableSchema: %v", err)
	}
	if len(schema.Columns) < 4 {
		t.Fatalf("GetTableSchema columns = %d, want >= 4", len(schema.Columns))
	}
}
