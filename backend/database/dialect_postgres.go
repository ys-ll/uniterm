package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// postgresDialect assembles SQL for the PostgreSQL family (postgres,
// kingbase, opengauss, greenplum, gbase8c, cockroachdb, yugabytedb, highgo,
// cloudberry, vastbase — and PostgreSQL-dialect JDBC plugins). Double-quoted
// identifiers, "$N" placeholders, LIMIT/OFFSET paging, schema-qualified
// tree names ("schema.table" arrives pre-qualified in tableName).
type postgresDialect struct{}

var postgresDialectInstance postgresDialect = postgresDialect{}

func init() { dialects["postgres"] = postgresDialectInstance }

func (d postgresDialect) Name() string { return "postgres" }

func (d postgresDialect) PingQuery() string { return "SELECT 1" }

func (d postgresDialect) Placeholder(index int) string {
	// native pgx wants "$N"; JDBC plugins translate to "?" in the bridge
	return fmt.Sprintf("$%d", index)
}

func (d postgresDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d postgresDialect) Quote(name string) string {
	q, _ := SafePgIdent(name)
	return q
}

func (d postgresDialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

func (d postgresDialect) QualifiedTable(dbName, tableName string) string {
	// Schema-grouped trees pass the schema unit name ("db.schema") as dbName.
	// The table name may arrive bare OR already pre-qualified ("schema.table",
	// the schema-tree naming) — the table's own qualification wins.
	if schema, table := splitQualifiedName(tableName); schema != "" {
		return d.Quote(schema) + "." + d.Quote(table)
	}
	if qualifier, schema := splitQualifiedName(dbName); qualifier != "" && schema != "" {
		return d.Quote(schema) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d postgresDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", q, limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", q, limit)
}

func (d postgresDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d postgresDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// every column relies on its default (e.g. a lone serial PK row)
		return fmt.Sprintf("INSERT INTO %s DEFAULT VALUES", t), nil, nil
	}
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

func (d postgresDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(set)+len(where))
	phIdx := 1
	setParts := make([]string, 0, len(set))
	for _, c := range sortedKeys(set) {
		if set[c] == nil {
			setParts = append(setParts, fmt.Sprintf("%s = NULL", d.Quote(c)))
		} else {
			setParts = append(setParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(phIdx)))
			args = append(args, set[c])
			phIdx++
		}
	}
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(phIdx)))
			args = append(args, where[c])
			phIdx++
		}
	}
	sql := fmt.Sprintf("UPDATE %s SET %s", d.QualifiedTable(dbName, tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d postgresDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
	args := make([]any, 0, len(where))
	phIdx := 1
	whereParts := make([]string, 0, len(where))
	for _, c := range sortedKeys(where) {
		if where[c] == nil {
			whereParts = append(whereParts, fmt.Sprintf("%s IS NULL", d.Quote(c)))
		} else {
			whereParts = append(whereParts, fmt.Sprintf("%s = %s", d.Quote(c), d.Placeholder(phIdx)))
			args = append(args, where[c])
			phIdx++
		}
	}
	sql := fmt.Sprintf("DELETE FROM %s", d.QualifiedTable(dbName, tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d postgresDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      false,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"autoIncrementForcesNotNull": false,
		"columnTypes":                postgresTypes,
		"intTypes":                   postgresIntTypes,
		// public is droppable in PostgreSQL, so it is NOT in
		// undroppableSchemas (unlike SQL Server's dbo).
		"supportsSchemas": true,
		"defaultSchema":   "public",
		"treeModel":       TreeModelPinned,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase returns the namespace statements for the tree node
// name: [CREATE DATABASE] plus [CREATE SCHEMA] for a "db.schema" node. The
// provider owns the existence pre-checks and picks which statements to run.
func (d postgresDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	useDb, schema := splitDbNode(dbName)
	q, err := SafePgIdent(useDb)
	if err != nil {
		return nil, err
	}
	stmts := []string{"CREATE DATABASE " + q}
	if schema != "" {
		sq, err := SafePgIdent(schema)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, "CREATE SCHEMA "+sq)
	}
	return stmts, nil
}

// BuildDropDatabase drops the database part of the node name; the tree
// hands out composite "db.schema" names but a database drops by bare name.
func (d postgresDialect) BuildDropDatabase(dbName string) ([]string, error) {
	useDb, _ := splitDbNode(dbName)
	q, err := SafePgIdent(useDb)
	if err != nil {
		return nil, err
	}
	return []string{"DROP DATABASE " + q}, nil
}

func (d postgresDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY)", d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable clones structure and data in one statement; both sides are
// schema-qualified (the source arrives qualified from the tree).
func (d postgresDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d postgresDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d postgresDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d postgresDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d postgresDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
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
			def, err := SafeDefaultLiteral(col.DefaultVal)
			if err != nil {
				return nil, err
			}
			parts = append(parts, "DEFAULT "+def)
		} else {
			parts = append(parts, "DEFAULT ''")
		}
	}

	return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s",
		d.QualifiedTable(dbName, tableName), strings.Join(parts, " "))}, nil
}

// BuildModifyColumn uses ALTER COLUMN verbs, one statement per aspect like
// the db2 dialect.
func (d postgresDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	q := d.Quote
	t := d.QualifiedTable(dbName, tableName)

	var stmts []string
	stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s", t, q(col.Name), col.Type))

	if col.Nullable {
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", t, q(col.Name)))
	} else {
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", t, q(col.Name)))
	}

	switch col.DefaultType {
	case "null":
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT NULL", t, q(col.Name)))
	case "value":
		if col.DefaultVal != "" {
			def, err := SafeDefaultLiteral(col.DefaultVal)
			if err != nil {
				return nil, err
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", t, q(col.Name), def))
		} else {
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT ''", t, q(col.Name)))
		}
	default:
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", t, q(col.Name)))
	}

	if col.Comment != "" {
		stmts = append(stmts, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'",
			t, q(col.Name), strings.ReplaceAll(col.Comment, "'", "''")))
	}

	return stmts, nil
}

func (d postgresDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d postgresDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	t := d.QualifiedTable(dbName, tableName)
	if idx.IsPrimary {
		cols := make([]string, len(idx.Columns))
		for i, c := range idx.Columns {
			cols[i] = d.Quote(c)
		}
		return fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)", t, strings.Join(cols, ", ")), nil
	}
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	cols := make([]string, len(idx.Columns))
	for i, c := range idx.Columns {
		cols[i] = d.Quote(c)
	}
	return fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", unique, d.Quote(idx.Name), t, strings.Join(cols, ", ")), nil
}

// BuildDropIndex drops the PK via its constraint (the grid passes the
// constraint/index name shown in the tree).
func (d postgresDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s",
			d.QualifiedTable(dbName, tableName), d.Quote(idxName)), nil
	}
	return "DROP INDEX " + d.Quote(idxName), nil
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; PostgreSQL refuses to drop a schema that still owns objects and
// that driver error is surfaced as-is so the user knows to empty the schema
// first.
func (d postgresDialect) BuildDropSchema(dbName string) (string, error) {
	_, schema := splitDbNode(dbName)
	if schema == "" {
		return "", fmt.Errorf("node %q carries no schema qualifier", dbName)
	}
	return "DROP SCHEMA " + d.Quote(schema), nil
}

var postgresTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT",
	"SERIAL", "BIGSERIAL", "SMALLSERIAL",
	"REAL", "DOUBLE PRECISION",
	"DECIMAL", "DECIMAL(10,2)",
	"NUMERIC", "NUMERIC(10,2)",
	"MONEY",
	"CHAR", "CHAR(1)",
	"VARCHAR", "VARCHAR(255)",
	"TEXT",
	"BYTEA",
	"DATE", "TIMESTAMP", "TIMESTAMPTZ", "TIME", "TIMETZ", "INTERVAL",
	"BOOLEAN", "JSON", "JSONB",
	"UUID", "INET", "CIDR", "MACADDR",
	"XML",
}

var postgresIntTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT", "SERIAL", "BIGSERIAL", "SMALLSERIAL",
}

// pgCurrentSchema returns the first schema on the session search_path.
func pgCurrentSchema(db execer) (string, error) {
	var s string
	err := db.QueryRowContext(context.Background(), "SELECT current_schema()").Scan(&s)
	return s, err
}

// pgCreateTableSQL builds a CREATE TABLE statement from pg_catalog, including
// column types (via format_type), defaults, NOT NULL, and table constraints
// (PK / UNIQUE / CHECK / FK) via pg_get_constraintdef.
func pgCreateTableSQL(db execer, schema, tableName, quotedTable string) (string, error) {
	rows, err := db.QueryContext(context.Background(), `
		SELECT a.attname,
		       format_type(a.atttypid, a.atttypmod),
		       a.attnotnull,
		       pg_get_expr(ad.adbin, ad.adrelid) AS default
		FROM pg_attribute a
		JOIN pg_class t ON a.attrelid = t.oid
		JOIN pg_namespace n ON t.relnamespace = n.oid
		LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
		WHERE t.relname = $1 AND n.nspname = $2
		  AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, tableName, schema)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("CREATE TABLE ")
	b.WriteString(quotedTable)
	b.WriteString(" (\n")
	colLines := []string{}
	for rows.Next() {
		var name, ty string
		var notnull bool
		var dflt sql.NullString
		if err := rows.Scan(&name, &ty, &notnull, &dflt); err != nil {
			return "", err
		}
		quotedName, _ := SafePgIdent(name)
		line := "  " + quotedName + " " + ty
		if dflt.Valid && dflt.String != "" {
			line += " DEFAULT " + dflt.String
		}
		if notnull {
			line += " NOT NULL"
		}
		colLines = append(colLines, line)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	constraints, err := pgConstraintDefs(db, schema, tableName)
	if err != nil {
		return "", err
	}
	colLines = append(colLines, constraints...)

	b.WriteString(strings.Join(colLines, ",\n"))
	b.WriteString("\n)")
	return b.String(), nil
}

// pgConstraintDefs returns table constraint clauses (PK/UNIQUE/CHECK/FK)
// via pg_get_constraintdef.
func pgConstraintDefs(db execer, schema, tableName string) ([]string, error) {
	rows, err := db.QueryContext(context.Background(), `
		SELECT pg_get_constraintdef(c.oid)
		FROM pg_constraint c
		JOIN pg_class t ON c.conrelid = t.oid
		JOIN pg_namespace n ON t.relnamespace = n.oid
		WHERE t.relname = $1 AND n.nspname = $2
		ORDER BY c.contype`, tableName, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var def sql.NullString
		if err := rows.Scan(&def); err != nil {
			return nil, err
		}
		if def.Valid && def.String != "" {
			out = append(out, "  "+def.String)
		}
	}
	return out, rows.Err()
}

// pgTableColumns returns column names and types for a table.
func pgTableColumns(db execer, schema, tableName string) ([]string, []string, error) {
	rows, err := db.QueryContext(context.Background(), `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod)
		FROM pg_attribute a
		JOIN pg_class t ON a.attrelid = t.oid
		JOIN pg_namespace n ON t.relnamespace = n.oid
		WHERE t.relname = $1 AND n.nspname = $2
		  AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, tableName, schema)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var names, types []string
	for rows.Next() {
		var name, ty string
		if err := rows.Scan(&name, &ty); err != nil {
			return nil, nil, err
		}
		names = append(names, name)
		types = append(types, ty)
	}
	return names, types, rows.Err()
}

// dumpPgValue renders a scanned cell as a PostgreSQL literal. Booleans become
// TRUE/FALSE; bytea becomes '\x..'; timestamps drop the T/Z separators.
func dumpPgValue(v any, typeToken string) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "'\\x" + hexLower(val) + "'"
	case string:
		return quotedString(val)
	case bool:
		if val {
			return "TRUE"
		}
		return "FALSE"
	case time.Time:
		return "'" + val.Format("2006-01-02 15:04:05.999999") + "'"
	default:
		return scanToString(v)
	}
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: the dump SELECT/INSERT qualify through QualifyTable — the
// schema arrives pre-qualified in the table name or resolves via
// search_path.
func (d postgresDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifyTable(tableName)
}

// pgDumpSchema resolves the schema/table pair the dump queries filter on: a
// schema-qualified table name carries its own schema; bare names resolve via
// the session search_path (public as the fallback).
func pgDumpSchema(db execer, tableName string) (string, string) {
	schema, dumpTable := splitQualifiedName(tableName)
	if schema == "" {
		schema = "public"
		if curSchema, err := pgCurrentSchema(db); err == nil && curSchema != "" {
			schema = curSchema
		}
	}
	return schema, dumpTable
}

// BuildDumpStructure rebuilds the CREATE TABLE from pg_catalog; the DROP
// guard carries CASCADE so dependent views are dropped with the table.
func (d postgresDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	schema, dumpTable := pgDumpSchema(db, tableName)
	quoted := d.QualifyTable(tableName)
	createSQL, err := pgCreateTableSQL(db, schema, dumpTable, quoted)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(createSQL, ";") {
		createSQL += ";"
	}
	return "DROP TABLE IF EXISTS " + quoted + " CASCADE;\n" + createSQL + "\n", nil
}

// BuildDumpColumns returns the column list with pg format_type tokens.
func (d postgresDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	schema, dumpTable := pgDumpSchema(db, tableName)
	return pgTableColumns(db, schema, dumpTable)
}

// BuildDumpValue renders booleans as TRUE/FALSE and bytea as '\x..'.
func (d postgresDialect) BuildDumpValue(colType string, v any) string {
	return dumpPgValue(v, colType)
}
