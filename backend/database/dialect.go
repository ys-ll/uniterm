package database

import (
	"context"
	"database/sql"
	"sort"
	"strings"
)

// Dialect is the SQL-assembly layer, decoupled from Provider (which owns
// connections and browsing; the DDL and dump facades execute what the
// dialect assembles). One dialect serves several dbTypes (rqlite and tidb
// ride sqlite and mysql respectively); JDBC plugins pick a dialect by name.
// Builders return the statement text (and arguments) — the DDL facade
// (ddl.go) and the dump facade (dump.go) execute them. Builders may inspect
// the connection (execer) when assembly itself needs driver introspection
// (db2 default handling, mysql primary-key drops, sqlserver default
// constraints, SHOW CREATE structure extraction).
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

	// ── DDL text assembly ──
	// The tree panel's namespace/table/column/index maintenance, mirroring
	// the CRUD builders above: builders return statement text and hold no
	// connection — the DDL facade (ddl.go) executes them and the optional
	// provider hooks own the connection-touching pre-checks (existence
	// probes, schema caches, introspection for parameters the text needs).
	// Statements a dialect does not support return an error; multi-statement
	// builders return the statements in execution order.
	BuildCreateDatabase(dbName string) ([]string, error)
	BuildDropDatabase(dbName string) ([]string, error)
	// BuildDropSchema drops the schema part of a composite "db.schema" node
	// name; dialects without schema management return an error.
	BuildDropSchema(dbName string) (string, error)

	BuildCreateTable(dbName, tableName string) string
	// BuildCopyTable returns the clone statements in execution order (the
	// mysql family needs two: CREATE TABLE ... LIKE then INSERT ... SELECT).
	BuildCopyTable(dbName, tableName, newTableName string) []string
	BuildDropTable(dbName, tableName string) string
	BuildDropView(dbName, viewName string) string
	BuildTruncateTable(dbName, tableName string) string

	BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error)
	// BuildModifyColumn takes the connection because some families (db2)
	// cannot request a default drop unconditionally — the column's current
	// default decides whether the statement is legal.
	BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error)
	// BuildDropColumn takes the connection because some families (sqlserver)
	// must drop the column's default constraints first — T-SQL refuses
	// ALTER TABLE ... DROP COLUMN while one references the column.
	BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error)

	// BuildAddIndex / BuildDropIndex flag primary-key handling via
	// idx.IsPrimary / isPrimary; autoIncCols lists the AUTO_INCREMENT columns
	// that must be re-declared before a primary key can drop (mysql family).
	// Both may return an error when the dialect does not support index DDL;
	// BuildDropIndex takes the connection because mysql assembly needs the
	// auto-increment columns' types.
	BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error)
	BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error)

	// ── Dump text assembly ──
	// The dump facade (dump.go) owns the export envelope and the row
	// streaming; the dialect owns every statement and literal the dump text
	// contains. DumpTableRef is the table reference used in the dump's
	// SELECT/INSERT (families disagree on qualification: bare, schema- or
	// db-qualified). BuildDumpStructure returns the full structure section —
	// the DROP guard plus the CREATE statement, each properly terminated; an
	// empty result means the family has no DDL to export and the facade
	// silently skips the section. BuildDumpColumns returns the dump column
	// list and a same-length slice of per-column type tokens (empty tokens
	// where the family's literal rendering is type-independent).
	// Capabilities declare "supportsDump": false when a family cannot export
	// at all (clickhouse).
	DumpTableRef(dbName, tableName string) string
	BuildDumpStructure(db execer, dbName, tableName string) (string, error)
	BuildDumpColumns(db execer, dbName, tableName string) (cols []string, colTypes []string, err error)
	BuildDumpValue(colType string, v any) string
}

// Tree models declare how the object tree's namespace level maps to the
// server, carried in the "treeModel" capability so providers branch on the
// declaration instead of dialect names:
//   - TreeModelCatalog: namespaces come from the driver's catalog list
//     (mysql, sqlite, sqlserver) — the default;
//   - TreeModelSchema:  the schema IS the tree's database level (db2: JCC
//     reports a null catalog and rejects catalog filters);
//   - TreeModelUser:    the login user is the single tree root (oracle);
//   - TreeModelPinned:  the connection is pinned to one database — expose
//     only it (postgres, clickhouse).
const (
	TreeModelCatalog = "catalog"
	TreeModelSchema  = "schema"
	TreeModelUser    = "user"
	TreeModelPinned  = "pinned"
)

// TreeModel resolves a dialect's tree-model declaration; TreeModelCatalog is
// the default when undeclared.
func TreeModel(d Dialect) string {
	if v, ok := d.GetCapabilities()["treeModel"].(string); ok && v != "" {
		return v
	}
	return TreeModelCatalog
}

// SystemNamespaces returns the dialect-declared system namespaces kept out
// of the tree (schema-model dialects; mirrors the native providers' system
// schema filters).
func SystemNamespaces(d Dialect) []string {
	if v, ok := d.GetCapabilities()["systemNamespaces"].([]string); ok {
		return v
	}
	return nil
}

// systemNamespaceSet is SystemNamespaces uppercased into a lookup set.
func systemNamespaceSet(d Dialect) map[string]bool {
	out := map[string]bool{}
	for _, s := range SystemNamespaces(d) {
		out[strings.ToUpper(s)] = true
	}
	return out
}

// dialects is the dialect registry: every SQL-assembly family the app ships,
// keyed by name. Each dialect file self-registers its instance from init()
// (mirroring the provider registry). It is independent of the provider
// registry — dialect-only presets (db2 rides the JDBC provider alone, with
// no native database/sql driver) register here without a provider. JDBC
// plugin dialect presets and per-session dialect resolution both read from
// this map.
var dialects = map[string]Dialect{}

// DialectNames returns the registered dialect names, sorted for stable
// UI/validation ordering.
func DialectNames() []string {
	out := make([]string, 0, len(dialects))
	for name := range dialects {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// dialectByName resolves a dialect family to its SQL-assembly object.
func dialectByName(name string) (Dialect, bool) {
	d, ok := dialects[name]
	return d, ok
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

// ExecDDLStmts executes dialect-assembled DDL statements in order, each on a
// dedicated connection with the dialect's session setup applied. pinFrom
// skips the session pin for the first statements (e.g. CREATE DATABASE must
// run before the database it names exists to pin to).
func ExecDDLStmts(db *sql.DB, dbName string, d Dialect, stmts []string, pinFrom int) error {
	for i, s := range stmts {
		name := dbName
		if i < pinFrom {
			name = ""
		}
		if err := ExecViaDialect(db, name, d, s, nil); err != nil {
			return err
		}
	}
	return nil
}
