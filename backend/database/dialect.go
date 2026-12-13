package database

import (
	"context"
	"database/sql"
)

// Dialect is the SQL-assembly layer, decoupled from Provider (which owns
// connections, browsing, DDL execution and exports). One dialect serves
// several dbTypes (rqlite and tidb ride sqlite and mysql respectively);
// JDBC plugins pick a dialect by name. Builders return the statement text
// (and arguments) — ExecViaDialect executes them. Builders may inspect the
// connection (execer) when assembly itself needs driver introspection
// (oracle RAW columns).
type Dialect interface {
	// Name identifies the dialect family ("mysql", "sqlite", …).
	Name() string

	// Identifier quoting.
	Quote(name string) string
	QualifyTable(name string) string

	// QualifiedTable prefixes the table with the catalog (database) passed by
	// the tree node, for dialects that support cross-catalog qualification;
	// dialects pinned to the connection's database return the bare name.
	QualifiedTable(dbName, tableName string) string

	// Paged browsing SELECTs.
	DefaultTableQuery(dbName, tableName string, limit, offset int) string
	PagedTableQuery(dbName, tableName string, limit, offset int) string

	// Placeholder renders the bind placeholder for the Nth (1-based) argument.
	Placeholder(index int) string

	// PingQuery returns the minimal liveness SELECT the family accepts.
	// Oracle-family servers (Oracle, DM, YashanDB) reject a FROM-less
	// SELECT, Informix-family (GBase 8s) has no DUAL — so the cheap
	// "SELECT 1" is not universally valid.
	PingQuery() string

	// Row-level CRUD builders.
	BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error)
	BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error)
	BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error)

	// PrepareConn runs per-connection session setup before CRUD on a pinned
	// connection (mysql/clickhouse USE, oracle CURRENT_SCHEMA, sqlserver USE).
	PrepareConn(db execer, dbName string) error

	// GetCapabilities returns the family's feature flags and type lists.
	GetCapabilities() DBCapabilities
}

// ExecViaDialect runs one dialect-assembled statement on a pinned connection
// after the dialect's per-connection session setup. Shared by every caller
// that builds through Dialect and executes.
func ExecViaDialect(db *sql.DB, dbName string, d Dialect, sql string, args []any) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := d.PrepareConn(conn, dbName); err != nil {
		return err
	}
	_, err = conn.ExecContext(context.Background(), sql, args...)
	return err
}
