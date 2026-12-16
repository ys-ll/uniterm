package database

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// sqliteDialect is the SQL-assembly family shared by sqlite (and rqlite,
// plus SQLite-dialect JDBC plugins). Identifiers use double quotes; paging
// is LIMIT/OFFSET; placeholders are "?". Catalog qualification applies when
// the caller browses a non-main catalog ("main" stays unqualified so native
// sqlite connections keep their proven SQL shape).
type sqliteDialect struct{}

var sqliteDialectInstance sqliteDialect = sqliteDialect{}

func init() { dialects["sqlite"] = sqliteDialectInstance }

func (d sqliteDialect) Name() string { return "sqlite" }

func (d sqliteDialect) PingQuery() string { return "SELECT 1" }

func (d sqliteDialect) Placeholder(index int) string {
	return "?"
}

func (d sqliteDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d sqliteDialect) Quote(name string) string {
	q, _ := SafePgIdent(name)
	return q
}

func (d sqliteDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d sqliteDialect) QualifiedTable(dbName, tableName string) string {
	return d.qualified(dbName, tableName)
}

// qualified quotes "catalog.table" when the catalog is not the native
// "main" (rqlite-style multi-catalog engines).
func (d sqliteDialect) qualified(dbName, tableName string) string {
	if dbName != "" && dbName != "main" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d sqliteDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	t := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", t, limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", t, limit)
}

func (d sqliteDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d sqliteDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// every column relies on its default (e.g. a lone rowid PK row)
		return fmt.Sprintf("INSERT INTO %s DEFAULT VALUES", t), nil, nil
	}
	cols := sortedKeys(values)
	quotedCols := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	args := make([]any, 0, len(cols))
	for i, c := range cols {
		quotedCols[i] = d.Quote(c)
		placeholders[i] = "?"
		args = append(args, values[c])
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		t, strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return sql, args, nil
}

func (d sqliteDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(set)+len(where))
	setParts := make([]string, 0, len(set))
	for _, c := range sortedKeys(set) {
		if set[c] == nil {
			setParts = append(setParts, fmt.Sprintf("%s = NULL", d.Quote(c)))
		} else {
			setParts = append(setParts, fmt.Sprintf("%s = ?", d.Quote(c)))
			args = append(args, set[c])
		}
	}
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = ?", d.Quote(c)))
			args = append(args, where[c])
		}
	}
	sql := "UPDATE " + d.QualifiedTable(dbName, tableName) + " SET " + strings.Join(setParts, ", ")
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d sqliteDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(where))
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = ?", d.Quote(c)))
			args = append(args, where[c])
		}
	}
	sql := "DELETE FROM " + d.QualifiedTable(dbName, tableName)
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d sqliteDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INTEGER PRIMARY KEY AUTOINCREMENT)", d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable returns nil: SQLite has no native clone statement and the
// provider replays the DumpTable output (structure + INSERTs) with the
// destination name substituted for the source.
func (d sqliteDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return nil
}

func (d sqliteDialect) BuildDropTable(dbName, tableName string) string {
	return fmt.Sprintf("DROP TABLE %s", d.QualifiedTable(dbName, tableName))
}

func (d sqliteDialect) BuildDropView(dbName, viewName string) string {
	return fmt.Sprintf("DROP VIEW %s", d.QualifiedTable(dbName, viewName))
}

func (d sqliteDialect) BuildTruncateTable(dbName, tableName string) string {
	return fmt.Sprintf("DELETE FROM %s", d.QualifiedTable(dbName, tableName))
}

func (d sqliteDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("sqlite does not support CREATE DATABASE")
}

func (d sqliteDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("sqlite does not support DROP DATABASE")
}

func (d sqliteDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	if col.DefaultType == "auto" {
		return nil, fmt.Errorf("sqlite only supports AUTOINCREMENT on INTEGER PRIMARY KEY columns at table creation time; use CREATE TABLE instead")
	}
	var parts []string
	parts = append(parts, d.Quote(col.Name), col.Type)
	if col.Nullable {
		parts = append(parts, "NULL")
	} else {
		parts = append(parts, "NOT NULL")
	}
	switch col.DefaultType {
	case "null":
		parts = append(parts, "DEFAULT NULL")
	case "value":
		if col.DefaultVal != "" {
			parts = append(parts, "DEFAULT "+col.DefaultVal)
		} else {
			parts = append(parts, "DEFAULT ''")
		}
	}
	return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s",
		d.QualifiedTable(dbName, tableName), strings.Join(parts, " "))}, nil
}

func (d sqliteDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	return nil, fmt.Errorf("sqlite does not support MODIFY COLUMN; rebuild the table instead")
}

func (d sqliteDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s",
		d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d sqliteDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	if idx.IsPrimary {
		return "", fmt.Errorf("sqlite does not support adding PRIMARY KEY after table creation")
	}
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	cols := make([]string, len(idx.Columns))
	for i, c := range idx.Columns {
		cols[i] = d.Quote(c)
	}
	return fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)",
		unique, d.Quote(idx.Name), d.QualifiedTable(dbName, tableName), strings.Join(cols, ", ")), nil
}

func (d sqliteDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return "", fmt.Errorf("sqlite does not support dropping PRIMARY KEY")
	}
	return "DROP INDEX " + d.Quote(idxName), nil
}

func (d sqliteDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsOnUpdate":       false,
		"supportsCollation":      false,
		"supportsComment":        false,
		"supportsModifyColumn":   false,
		"supportsPrimaryKey":     false,
		"supportsCreateDatabase": false,
		"columnTypes":            sqliteTypes,
		"intTypes":               sqliteIntTypes,
	}
}

// sortedStringSlice is a deterministic-ordering helper shared by builders.
func sortedStringSlice(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d sqliteDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

var sqliteTypes = []string{
	"INTEGER", "INT", "BIGINT", "SMALLINT", "TINYINT",
	"REAL", "DOUBLE", "FLOAT",
	"DECIMAL", "DECIMAL(10,2)",
	"NUMERIC", "NUMERIC(10,2)",
	"CHAR", "CHAR(1)",
	"VARCHAR", "VARCHAR(255)",
	"TEXT", "BLOB",
	"DATE", "DATETIME", "TIMESTAMP", "TIME",
	"BOOLEAN", "JSON",
}

var sqliteIntTypes = []string{
	"INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT",
}

// sqliteTableKind returns "table" or "view" from sqlite_master.
func sqliteTableKind(db execer, tableName string) string {
	var t string
	err := db.QueryRowContext(context.Background(),
		"SELECT type FROM sqlite_master WHERE name=? AND name NOT LIKE 'sqlite_%' LIMIT 1", tableName).Scan(&t)
	if err == nil && t == "view" {
		return "view"
	}
	return "table"
}

// sqliteTableColumnNames returns column names via PRAGMA table_info.
func sqliteTableColumnNames(db execer, tableName, quotedTable string) ([]string, error) {
	rows, err := db.QueryContext(context.Background(), "PRAGMA table_info("+quotedTable+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}

// dumpSQLiteValue renders a scanned cell as a SQLite literal. Blobs become
// x'..' hex literals; booleans and numbers pass through; everything else is
// a quoted string.
func dumpSQLiteValue(v any) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "x'" + hexLower(val) + "'"
	case string:
		return quotedString(val)
	case bool:
		if val {
			return "1"
		}
		return "0"
	default:
		return scanToString(v)
	}
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: tables stay unqualified in the dump text (the connection is
// pinned to the database; cross-catalog names arrive pre-qualified).
func (d sqliteDialect) DumpTableRef(dbName, tableName string) string {
	return d.Quote(tableName)
}

// BuildDumpStructure replays the CREATE statement stored in sqlite_master;
// sqlite has no DROP view/table disambiguation beyond the object kind.
func (d sqliteDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	kind := sqliteTableKind(db, tableName)
	var createSQL string
	err := db.QueryRowContext(context.Background(),
		"SELECT sql FROM sqlite_master WHERE type=? AND name=? AND name NOT LIKE 'sqlite_%' LIMIT 1",
		kind, tableName).Scan(&createSQL)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	if createSQL == "" {
		return "", nil
	}
	guard := "TABLE"
	if kind == "view" {
		guard = "VIEW"
	}
	return "DROP " + guard + " IF EXISTS " + d.Quote(tableName) + ";\n" + createSQL + ";\n", nil
}

// BuildDumpColumns returns the column list via PRAGMA table_info; SQLite's
// dynamic typing needs no per-column type tokens.
func (d sqliteDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	cols, err := sqliteTableColumnNames(db, tableName, d.Quote(tableName))
	if err != nil {
		return nil, nil, err
	}
	return cols, make([]string, len(cols)), nil
}

// BuildDumpValue renders blobs as x'..' hex literals.
func (d sqliteDialect) BuildDumpValue(colType string, v any) string {
	return dumpSQLiteValue(v)
}
