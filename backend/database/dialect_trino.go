package database

import (
	"context"
	"fmt"
	"strings"
)

// trinoDialect assembles SQL for the Trino family (Trino and PrestoDB — JDBC
// plugins of either). Double-quoted identifiers, "?" placeholders, LIMIT/OFFSET
// paging, SELECT 1 liveness, and three-part
// "catalog"."schema"."table" qualification: the tree's database level is the
// catalog, its inner schema level is the connector schema, and there is no
// session-wide database switch that would make bare table names portable.
// Trino has no UPDATE/DELETE guarantee across connectors and no index DDL —
// the CRUD builders emit standard SQL and the server's answer (or error)
// surfaces as-is; index DDL returns an unsupported error.
type trinoDialect struct{}

var trinoDialectInstance trinoDialect = trinoDialect{}

func init() { dialects["trino"] = trinoDialectInstance }

func (d trinoDialect) Name() string { return "trino" }

func (d trinoDialect) PingQuery() string { return "SELECT 1" }

func (d trinoDialect) Placeholder(index int) string { return "?" }

// PrepareConn is a no-op: every assembled statement carries the full
// catalog.schema qualification, so no session setting is needed.
func (d trinoDialect) PrepareConn(db execer, dbName string) error { return nil }

func (d trinoDialect) Quote(name string) string {
	q, _ := SafePgIdent(name)
	return q
}

// QualifyTable quotes a table identifier that may arrive bare or already
// qualified ("schema.table" / "catalog.schema.table").
func (d trinoDialect) QualifyTable(name string) string {
	parts := strings.Split(name, ".")
	quoted := make([]string, len(parts))
	for i, p := range parts {
		quoted[i] = d.Quote(p)
	}
	return strings.Join(quoted, ".")
}

// QualifiedTable resolves the tree node names into Trino's three-part table
// reference. Schema-grouped trees pass "catalog.schema" as dbName; a table
// name that already carries a qualifier wins.
func (d trinoDialect) QualifiedTable(dbName, tableName string) string {
	if schema, table := splitQualifiedName(tableName); schema != "" {
		if catalog, _ := splitDbNode(dbName); catalog != "" {
			return d.Quote(catalog) + "." + d.Quote(schema) + "." + d.Quote(table)
		}
		return d.QualifyTable(tableName)
	}
	catalog, schema := splitDbNode(dbName)
	if catalog != "" && schema != "" {
		return d.Quote(catalog) + "." + d.Quote(schema) + "." + d.Quote(tableName)
	}
	if catalog != "" {
		return d.Quote(catalog) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d trinoDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		// Trino places OFFSET before LIMIT (the reverse order is a syntax error).
		return fmt.Sprintf("SELECT * FROM %s OFFSET %d LIMIT %d", q, offset, limit)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", q, limit)
}

func (d trinoDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s OFFSET %d LIMIT %d",
		d.QualifiedTable(dbName, tableName), offset, limit)
}

func (d trinoDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// Trino has no all-defaults insert form
		return "", nil, fmt.Errorf("no column values provided for INSERT")
	}
	t := d.QualifiedTable(dbName, tableName)
	cols := sortedKeys(values)
	quotedCols := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	args := make([]any, 0, len(cols))
	for i, c := range cols {
		quotedCols[i] = d.Quote(c)
		placeholders[i] = d.Placeholder(i + 1)
		args = append(args, values[c])
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		t, strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return sql, args, nil
}

func (d trinoDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(set)+len(where))
	setParts := make([]string, 0, len(set))
	for _, c := range sortedKeys(set) {
		if set[c] == nil {
			setParts = append(setParts, fmt.Sprintf("%s = NULL", d.Quote(c)))
		} else {
			setParts = append(setParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(len(args)+1)))
			args = append(args, set[c])
		}
	}
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(len(args)+1)))
			args = append(args, where[c])
		}
	}
	sql := fmt.Sprintf("UPDATE %s SET %s", d.QualifiedTable(dbName, tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d trinoDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(where))
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(len(args)+1)))
			args = append(args, where[c])
		}
	}
	sql := fmt.Sprintf("DELETE FROM %s", d.QualifiedTable(dbName, tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d trinoDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      false,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsComment":            false,
		"supportsModifyColumn":       false,
		"supportsPrimaryKey":         false,
		"supportsCreateDatabase":     false, // catalogs are connector configuration, not SQL
		"autoIncrementForcesNotNull": false,
		"columnTypes":                trinoTypes,
		"intTypes":                   trinoIntTypes,
		"supportsSchemas":            true,
		"defaultSchema":              "",
		"undroppableSchemas":         []string{"information_schema"},
		"systemNamespaces":           []string{"system"},
	}
}

var trinoTypes = []string{
	"BOOLEAN",
	"TINYINT", "SMALLINT", "INTEGER", "BIGINT",
	"REAL", "DOUBLE", "DECIMAL(10,2)",
	"VARCHAR", "VARCHAR(255)", "CHAR(10)",
	"VARBINARY",
	"DATE", "TIME", "TIMESTAMP", "TIMESTAMP WITH TIME ZONE",
	"JSON", "UUID",
	"ARRAY(VARCHAR)", "MAP(VARCHAR, INTEGER)",
}

var trinoIntTypes = []string{
	"TINYINT", "SMALLINT", "INTEGER", "BIGINT",
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase creates a schema: the tree's database level is a
// catalog (not creatable via SQL), and schema nodes arrive as composite
// "catalog.schema" names.
func (d trinoDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	catalog, schema := splitDbNode(dbName)
	if schema != "" {
		return []string{"CREATE SCHEMA " + d.Quote(catalog) + "." + d.Quote(schema)}, nil
	}
	return []string{"CREATE SCHEMA " + d.Quote(catalog)}, nil
}

// BuildDropDatabase cannot drop a catalog: Trino catalogs are configured in
// the coordinator, not created or removed through SQL.
func (d trinoDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("%s cannot drop catalogs via SQL", d.Name())
}

func (d trinoDialect) BuildDropSchema(dbName string) (string, error) {
	catalog, schema := splitDbNode(dbName)
	if schema == "" {
		return "", fmt.Errorf("node %q carries no schema qualifier", dbName)
	}
	return "DROP SCHEMA " + d.Quote(catalog) + "." + d.Quote(schema), nil
}

func (d trinoDialect) BuildCreateTable(dbName, tableName string) string {
	// Connectors disagree about primary-key support, so the template column
	// carries no constraint.
	return fmt.Sprintf("CREATE TABLE %s (id INTEGER)", d.QualifiedTable(dbName, tableName))
}

func (d trinoDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d trinoDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d trinoDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d trinoDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

// BuildAddColumn adds a column: Trino's ADD COLUMN takes only the name, type
// and optional comment (no NULL/NOT NULL/DEFAULT clause).
func (d trinoDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s",
		d.QualifiedTable(dbName, tableName), d.Quote(col.Name), col.Type)
	if col.Comment != "" {
		stmt += fmt.Sprintf(" COMMENT '%s'", strings.ReplaceAll(col.Comment, "'", "''"))
	}
	return []string{stmt}, nil
}

// BuildModifyColumn is unsupported: Trino has no ALTER COLUMN TYPE statement.
func (d trinoDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	return nil, fmt.Errorf("%s does not support modifying columns", d.Name())
}

func (d trinoDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s",
		d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d trinoDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	return "", fmt.Errorf("%s does not support index management", d.Name())
}

func (d trinoDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	return "", fmt.Errorf("%s does not support index management", d.Name())
}

// ── Dump text assembly ─────────────────────────────────────────────────────

func (d trinoDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifiedTable(dbName, tableName)
}

// BuildDumpStructure exports the CREATE TABLE text from SHOW CREATE TABLE
// behind a DROP guard (Trino's connectors that support DDL all implement the
// metadata hook SHOW CREATE TABLE relies on).
func (d trinoDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	ref := d.DumpTableRef(dbName, tableName)
	rows, err := db.QueryContext(context.Background(), "SHOW CREATE TABLE "+ref)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "", nil
	}
	var lines []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", err
		}
		if s := scanToString(vals[0]); strings.TrimSpace(s) != "" {
			lines = append(lines, s)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	createSQL := strings.TrimSpace(strings.Join(lines, "\n"))
	if createSQL == "" {
		return "", nil
	}
	if !strings.HasSuffix(createSQL, ";") {
		createSQL += ";"
	}
	return "DROP TABLE IF EXISTS " + ref + ";\n" + createSQL + "\n", nil
}

func (d trinoDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return dumpColumnsFromEmptySelect(db, d.DumpTableRef(dbName, tableName))
}

func (d trinoDialect) BuildDumpValue(colType string, v any) string {
	return genericDumpValue(v)
}
