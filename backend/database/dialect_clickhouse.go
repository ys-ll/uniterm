package database

import (
	"context"
	"fmt"
	"strings"
)

// clickHouseDialect assembles SQL for ClickHouse (and ClickHouse-dialect
// JDBC plugins). Double-quoted identifiers, "?" placeholders, LIMIT/OFFSET
// paging, "db.table" qualification from the tree encoding.
type clickHouseDialect struct{}

var clickHouseDialectInstance clickHouseDialect = clickHouseDialect{}

func init() { dialects["clickhouse"] = clickHouseDialectInstance }

func (d clickHouseDialect) Name() string { return "clickhouse" }

func (d clickHouseDialect) PingQuery() string { return "SELECT 1" }

func (d clickHouseDialect) Placeholder(index int) string {
	return "?"
}

// PrepareConn points the session at dbName before each execution. ClickHouse
// resolves bare table/view names against the connection's default database,
// so browsing an object from any other database without this produces
// "Unknown table expression identifier" (code 60). Same approach as MySQL.
func (d clickHouseDialect) PrepareConn(db execer, dbName string) error {
	if dbName == "" {
		return nil
	}
	q, err := SafePgIdent(dbName)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(context.Background(), "USE "+q)
	return err
}

func (d clickHouseDialect) Quote(name string) string {
	q, _ := SafePgIdent(name)
	return q
}

func (d clickHouseDialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

func (d clickHouseDialect) QualifiedTable(dbName, tableName string) string {
	return d.QualifyTable(tableName)
}

func (d clickHouseDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifyTable(tableName), limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", d.QualifyTable(tableName), limit)
}

func (d clickHouseDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifyTable(tableName), limit, offset)
}

// DefaultTableQueryWithList is DefaultTableQuery with an explicit SELECT
// list; an empty list keeps SELECT *. Used by the AggregateStateRewriter
// path (aggregate-state columns cannot be decoded as-is).
func (d clickHouseDialect) DefaultTableQueryWithList(dbName, tableName, selectList string, limit, offset int) string {
	columns := "*"
	if selectList != "" {
		columns = selectList
	}
	if offset > 0 {
		return fmt.Sprintf("SELECT %s FROM %s LIMIT %d OFFSET %d", columns, d.QualifyTable(tableName), limit, offset)
	}
	return fmt.Sprintf("SELECT %s FROM %s LIMIT %d", columns, d.QualifyTable(tableName), limit)
}

func (d clickHouseDialect) PagedTableQueryWithList(dbName, tableName, selectList string, limit, offset int) string {
	columns := "*"
	if selectList != "" {
		columns = selectList
	}
	return fmt.Sprintf("SELECT %s FROM %s LIMIT %d OFFSET %d", columns, d.QualifyTable(tableName), limit, offset)
}

func (d clickHouseDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// ClickHouse has no all-defaults insert form
		return "", nil, fmt.Errorf("no column values provided for INSERT")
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
	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		d.QualifyTable(tableName), strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return q, args, nil
}

// BuildUpdate assembles an ALTER TABLE ... UPDATE mutation (asynchronous on
// older ClickHouse setups; errors surface as-is).
func (d clickHouseDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	var args []any
	setParts := make([]string, 0, len(set))
	for _, c := range sortedKeys(set) {
		if set[c] == nil {
			setParts = append(setParts, d.Quote(c)+" = NULL")
		} else {
			setParts = append(setParts, d.Quote(c)+" = ?")
			args = append(args, set[c])
		}
	}
	whereParts, whereArgs := d.whereClause(where)
	args = append(args, whereArgs...)
	q := fmt.Sprintf("ALTER TABLE %s UPDATE %s WHERE %s",
		d.QualifyTable(tableName), strings.Join(setParts, ", "), strings.Join(whereParts, " AND "))
	return q, args, nil
}

// BuildDelete assembles an ALTER TABLE ... DELETE mutation.
func (d clickHouseDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
	whereParts, args := d.whereClause(where)
	q := fmt.Sprintf("ALTER TABLE %s DELETE WHERE %s", d.QualifyTable(tableName), strings.Join(whereParts, " AND "))
	return q, args, nil
}

func (d clickHouseDialect) whereClause(where map[string]any) ([]string, []any) {
	var parts []string
	var args []any
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			parts = append(parts, d.Quote(c)+" IS NULL")
		} else {
			parts = append(parts, d.Quote(c)+" = ?")
			args = append(args, where[c])
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "1")
	}
	return parts, args
}

func (d clickHouseDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":  false,
		"supportsOnUpdate":       false,
		"supportsCollation":      false,
		"supportsComment":        true,
		"supportsPrimaryKey":     false,
		"supportsModifyColumn":   true,
		"supportsSchemas":        false,
		"supportsCreateDatabase": true,
		"supportsDump":           false,
		"columnTypes":            clickHouseTypes,
		"intTypes":               clickHouseIntTypes,
		"treeModel":              TreeModelPinned,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

func (d clickHouseDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return []string{"CREATE DATABASE " + d.Quote(dbName)}, nil
}

func (d clickHouseDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return []string{"DROP DATABASE " + d.Quote(dbName)}, nil
}

// BuildCreateTable creates a minimal MergeTree table; ClickHouse requires an
// engine, and a tuple() sort key keeps the stub neutral.
func (d clickHouseDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id UInt32) ENGINE = MergeTree ORDER BY tuple()",
		d.QualifyTable(tableName))
}

// BuildCopyTable clones structure and data via CREATE TABLE ... AS SELECT
// with the MergeTree engine the clone needs.
func (d clickHouseDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf(
		"CREATE TABLE %s ENGINE = MergeTree ORDER BY tuple() AS SELECT * FROM %s",
		d.QualifyTable(newTableName), d.QualifyTable(tableName))}
}

func (d clickHouseDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifyTable(tableName)
}

func (d clickHouseDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifyTable(viewName)
}

func (d clickHouseDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifyTable(tableName)
}

// BuildAddColumn adds a column. Nullability lives inside the ClickHouse type
// (Nullable(T)), so the nullable flag only suppresses NOT NULL.
func (d clickHouseDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	var parts []string
	parts = append(parts, d.Quote(col.Name), col.Type)
	if !col.Nullable {
		parts = append(parts, "NOT NULL")
	}
	if col.DefaultType == "value" {
		def, err := SafeDefaultLiteral(col.DefaultVal)
		if err != nil {
			return nil, err
		}
		parts = append(parts, "DEFAULT "+def)
	}
	return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s",
		d.QualifyTable(tableName), strings.Join(parts, " "))}, nil
}

func (d clickHouseDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	stmt := fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s",
		d.QualifyTable(tableName), d.Quote(col.Name), col.Type)
	if col.DefaultType == "value" {
		def, err := SafeDefaultLiteral(col.DefaultVal)
		if err != nil {
			return nil, err
		}
		stmt += " DEFAULT " + def
	}
	return []string{stmt}, nil
}

func (d clickHouseDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QualifyTable(tableName), d.Quote(colName))}, nil
}

// Index DDL is disabled via capabilities; these stay as explicit errors.
func (d clickHouseDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	return "", fmt.Errorf("index management is not supported for this database type")
}

func (d clickHouseDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	return "", fmt.Errorf("index management is not supported for this database type")
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d clickHouseDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

var clickHouseTypes = []string{
	"UInt8", "UInt16", "UInt32", "UInt64",
	"Int8", "Int16", "Int32", "Int64",
	"Float32", "Float64",
	"Decimal(10,2)",
	"Bool",
	"String", "FixedString(16)", "LowCardinality(String)",
	"UUID",
	"Date", "Date32", "DateTime", "DateTime64(3)",
	"Enum8('a' = 1)", "Enum16('a' = 1)",
}

var clickHouseIntTypes = []string{
	"UInt8", "UInt16", "UInt32", "UInt64", "Int8", "Int16", "Int32", "Int64",
}

// ── Dump text assembly ─────────────────────────────────────────────────────
// ClickHouse export is unsupported (capabilities declare "supportsDump":
// false and the dump facade refuses before reaching these methods); the
// methods exist to satisfy the Dialect interface.

func (d clickHouseDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifyTable(tableName)
}

func (d clickHouseDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	return "", nil
}

func (d clickHouseDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return nil, nil, nil
}

func (d clickHouseDialect) BuildDumpValue(colType string, v any) string {
	return genericDumpValue(v)
}
