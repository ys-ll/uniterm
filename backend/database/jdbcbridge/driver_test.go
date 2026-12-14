package jdbcbridge

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Integration test against a real JDBC driver + database. Skipped unless
// JDBC_TEST_URL is set:
//
//	JDBC_TEST_URL=jdbc:mysql://127.0.0.1:13306/jdbctest \
//	JDBC_TEST_JAR=/path/to/mysql-connector-j.jar \
//	JDBC_TEST_DRIVER=com.mysql.cj.jdbc.Driver go test -run TestJDBCBridge -v
func TestJDBCBridgeMySQL(t *testing.T) {
	jdbcURL := os.Getenv("JDBC_TEST_URL")
	if jdbcURL == "" {
		t.Skip("JDBC_TEST_URL not set")
	}
	driverClass := os.Getenv("JDBC_TEST_DRIVER")
	jar := os.Getenv("JDBC_TEST_JAR")

	SetDataDir(t.TempDir())
	// Stop the shared bridge JVM so the temp dir (with the extracted jar) can
	// be removed at test end.
	t.Cleanup(Shutdown)
	if jar != "" {
		pdir, err := EnsurePluginJarDir()
		if err != nil {
			t.Fatalf("stage test jar: %v", err)
		}
		data, err := os.ReadFile(jar)
		if err != nil {
			t.Fatalf("read test jar: %v", err)
		}
		if err := os.WriteFile(filepath.Join(pdir, "test-driver.jar"), data, 0o644); err != nil {
			t.Fatalf("stage test jar: %v", err)
		}
	}

	q := url.Values{}
	q.Set("url", jdbcURL)
	q.Set("driverClass", driverClass)
	q.Set("user", "root")
	q.Set("password", "123456")
	q.Set("props", "useSSL=false&allowPublicKeyRetrieval=true")
	q.Set("host", "127.0.0.1")
	q.Set("port", "13306")
	q.Set("dialect", "mysql")
	dsn := "uniterm://open?" + q.Encode()

	db, err := sql.Open("jdbcbridge", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}

	// query with typed values and NULLs
	rows, err := db.Query("SELECT id, name, val, ts FROM t_demo ORDER BY id LIMIT 2")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	if cols, _ := rows.Columns(); len(cols) != 4 {
		t.Fatalf("cols = %v", cols)
	}
	n := 0
	for rows.Next() {
		var id int64
		var name string
		var val sql.NullString
		var ts string
		if err := rows.Scan(&id, &name, &val, &ts); err != nil {
			t.Fatalf("scan: %v", err)
		}
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if n != 2 {
		t.Fatalf("got %d rows, want 2", n)
	}

	// parameterized exec round trip (clear leftovers from earlier runs first)
	if _, err := db.Exec("DELETE FROM t_demo WHERE name IN (?, ?)", "gogo", "txrow"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t_demo (name, val) VALUES (?, ?)", "gogo", 3.5); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var cnt int64
	if err := db.QueryRow("SELECT COUNT(*) FROM t_demo WHERE name = ?", "gogo").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("insert not visible: count=%d", cnt)
	}

	// transaction rollback
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec("INSERT INTO t_demo (name) VALUES (?)", "txrow"); err != nil {
		t.Fatalf("tx insert: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	var txCnt int64
	if err := db.QueryRow("SELECT COUNT(*) FROM t_demo WHERE name = ?", "txrow").Scan(&txCnt); err != nil {
		t.Fatalf("tx count: %v", err)
	}
	if txCnt != 0 {
		t.Fatalf("rollback failed: txrow count=%d", txCnt)
	}

	// large result streaming (force >1 chunk: 500-row threshold)
	if _, err := db.Exec("DROP TABLE IF EXISTS t_big"); err != nil {
		t.Fatalf("drop big: %v", err)
	}
	if _, err := db.Exec("CREATE TABLE t_big (id INT PRIMARY KEY, s VARCHAR(32))"); err != nil {
		t.Fatalf("create big: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t_big SELECT seq, CONCAT('v', seq) FROM (WITH RECURSIVE s(seq) AS (SELECT 1 UNION ALL SELECT seq+1 FROM s WHERE seq < 1000) SELECT seq FROM s) x"); err != nil {
		t.Fatalf("seed big: %v", err)
	}
	big, err := db.Query("SELECT id, s FROM t_big ORDER BY id")
	if err != nil {
		t.Fatalf("query big: %v", err)
	}
	defer big.Close()
	total := 0
	last := int64(0)
	for big.Next() {
		var id int64
		var s string
		if err := big.Scan(&id, &s); err != nil {
			t.Fatalf("scan big: %v", err)
		}
		if id != last+1 {
			t.Fatalf("row sequence broken at %d (last=%d)", id, last)
		}
		if s != "v"+strconv.Itoa(int(id)) {
			t.Fatalf("row content mismatch at %d: %s", id, s)
		}
		last = id
		total++
	}
	if err := big.Err(); err != nil {
		t.Fatalf("big rows: %v", err)
	}
	if total != 1000 {
		t.Fatalf("streamed %d rows, want 1000", total)
	}
	if _, err := db.Exec("DROP TABLE t_big"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}
