package database

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

// sortedKeys returns the sorted keys of a map; deterministic ordering makes
// generated SQL stable and easier to test.
func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// execer is the common interface for sql.DB, sql.Conn, and sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// DumpOptions controls what a DumpTable export includes.
type DumpOptions struct {
	Structure bool // include CREATE TABLE/VIEW statement
	Data      bool // include INSERT statements for rows
}

// errDumpUnsupported is returned by providers that do not implement export yet.
type errDumpUnsupported struct{ dbType string }

func (e *errDumpUnsupported) Error() string { return "export not supported for " + e.dbType }

// Provider encapsulates all database-type-specific behavior.
type Provider interface {
	// DSN generates a driver-specific connection string from connection fields.
	DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string

	// DriverName returns the Go SQL driver name to use for sql.Open.
	DriverName() string

	// Quote returns an identifier quoted for this database.
	Quote(name string) string

	// QualifyTable quotes a table identifier that may arrive
	// schema-qualified ("schema.table", the schema-grouped
	// tree). Dialects without schema-qualified tree names return Quote(name).
	QualifyTable(tableName string) string

	// Schema discovery
	GetDatabases(db *sql.DB) ([]string, error)
	// GetSchemas lists the inner schemas of a database for dialects that
	// have them (SQL Server, PostgreSQL). A nil/empty result means the tree
	// renders a single level (db → tables, or schema-as-db like Oracle).
	GetSchemas(db *sql.DB, dbName string) ([]string, error)
	GetTables(db *sql.DB, dbName string) ([]TableInfo, error)
	// GetTablePage returns one ordered page of tables [offset, offset+limit)
	// plus the total table count. A non-empty query filters by table name
	// (LIKE %q%); it is used for both arbitrary-offset jump loading and
	// full-schema search, so a schema with ~100k tables never loads all of
	// them into the frontend at once. Keep GetTables for callers that
	// genuinely need the full list.
	GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error)
	GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error)

	// DefaultTableQuery returns the default SELECT used when browsing a table.
	// offset is 0-based; limit is the page size.
	DefaultTableQuery(dbName, tableName string, limit, offset int) string

	// PagedTableQuery returns a SELECT with LIMIT/OFFSET for paginated browsing.
	PagedTableQuery(dbName, tableName string, limit, offset int) string

	// DumpTable produces SQL text for a table: its CREATE statement and/or
	// INSERT statements for all rows. Used for the "export as .sql" feature.
	DumpTable(db *sql.DB, dbName, tableName string, opts DumpOptions) (string, error)

	// Row-level CRUD helpers for the result-grid inline actions.
	InsertRow(db *sql.DB, dbName, tableName string, values map[string]any) error
	UpdateRow(db *sql.DB, dbName, tableName string, set, where map[string]any) error
	DeleteRow(db *sql.DB, dbName, tableName string, where map[string]any) error

	// DDL: Database
	CreateDatabase(db *sql.DB, dbName string) error
	DropDatabase(db *sql.DB, dbName string) error

	// DDL: Table
	CreateTable(db *sql.DB, dbName, tableName string) error
	DropTable(db *sql.DB, dbName, tableName string) error
	DropView(db *sql.DB, dbName, viewName string) error
	TruncateTable(db *sql.DB, dbName, tableName string) error

	// CopyTable creates a new table as a copy of an existing one (structure
	// plus data where the dialect supports it). Only plain tables are offered
	// this in the UI; views are not passed here.
	CopyTable(db *sql.DB, dbName, tableName, newTableName string) error

	// DDL: Column
	AddColumn(db *sql.DB, dbName, tableName string, col ColumnDef) error
	ModifyColumn(db *sql.DB, dbName, tableName string, col ColumnDef) error
	DropColumn(db *sql.DB, dbName, tableName string, colName string) error

	// DDL: Index
	AddIndex(db *sql.DB, dbName, tableName string, idx IndexDef) error
	DropIndex(db *sql.DB, dbName, tableName string, idxName string, isPrimary bool, autoIncCols []string) error

	// Capabilities
	GetCapabilities() DBCapabilities

	// PrepareExec executes any per-database setup before running user SQL.
	PrepareExec(db execer, dbName string) error
}

// AggregateStateRewriter is an optional capability for providers whose driver
// cannot decode aggregate-state columns (clickhouse-go rejects
// AggregateFunction(...)), so browsing such tables must replace SELECT * with
// an explicit list that finalizes those columns. All methods treat an empty
// or failed lookup as "keep the plain query".
type AggregateStateRewriter interface {
	// BrowseSelectList returns an explicit SELECT list for browsing, or "" to
	// keep SELECT *.
	BrowseSelectList(db *sql.DB, dbName, tableName string) string
	// DefaultTableQueryWithList is DefaultTableQuery with an explicit SELECT
	// list; an empty list behaves like DefaultTableQuery.
	DefaultTableQueryWithList(dbName, tableName, selectList string, limit, offset int) string
	// PagedTableQueryWithList is PagedTableQuery with an explicit SELECT list;
	// an empty list behaves like PagedTableQuery.
	PagedTableQueryWithList(dbName, tableName, selectList string, limit, offset int) string
}

// execPrepared executes a parameterized statement on a dedicated connection
// after running the provider's per-database setup (PrepareExec).
func execPrepared(p Provider, db *sql.DB, dbName, sql string, args []any) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := p.PrepareExec(conn, dbName); err != nil {
		return err
	}

	_, err = conn.ExecContext(ctx, sql, args...)
	return err
}

var providers = map[string]Provider{}

// Register registers a Provider for a database type. Call from init().
func Register(dbType string, p Provider) {
	providers[dbType] = p
}

// NewProvider returns the Provider for the given database type, or an error
// if the type is not supported.
func NewProvider(dbType string) (Provider, error) {
	p, ok := providers[dbType]
	if !ok {
		return nil, fmt.Errorf("unsupported database type: %s", dbType)
	}
	return p, nil
}
