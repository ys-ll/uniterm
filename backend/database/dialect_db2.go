package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// db2Dialect assembles SQL for IBM Db2 (LUW primarily; JDBC-plugin families).
// Double-quoted identifiers, "?" placeholders, FETCH FIRST paging, and
// SYSIBM.SYSDUMMY1 liveness — Db2 has no FROM-less SELECT and no LIMIT
// clause on most platforms.
//
// Offset paging uses "OFFSET n ROWS FETCH FIRST m ROWS ONLY", which Db2 LUW
// 11.1+ / Db2 z/OS 12+ / IBM i 7.3+ accept. Older LUW releases only take
// FETCH FIRST (no offset) — those would need a ROW_NUMBER() wrap, not added
// until a real user needs it.
type db2Dialect struct{}

var db2DialectInstance db2Dialect = db2Dialect{}

func init() { dialects["db2"] = db2DialectInstance }

func (d db2Dialect) Name() string { return "db2" }

// PingQuery is the canonical Db2 liveness probe: one row from the standard
// SYSDUMMY1 system table ("SELECT 1" alone is a syntax error — Db2 always
// requires a FROM clause).
func (d db2Dialect) PingQuery() string { return "SELECT 1 FROM SYSIBM.SYSDUMMY1" }

func (d db2Dialect) Placeholder(index int) string {
	return "?"
}

// PrepareConn is a no-op: every statement the dialect builds qualifies its
// table with the tree node's schema, so no session-wide CURRENT SCHEMA
// switch is needed.
func (d db2Dialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d db2Dialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// QualifyTable accepts either a bare name or the schema-tree's pre-qualified
// "schema.table" form and quotes accordingly.
func (d db2Dialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

// QualifiedTable: the tree's database level IS the Db2 schema (JCC reports a
// null catalog and rejects catalog filters — verified against the container),
// so dbName is a bare schema name; qualify the table with it like the oracle
// family does. A pre-qualified tableName ("schema.table") wins over dbName,
// and a composite "db.schema" dbName still resolves to its schema part.
func (d db2Dialect) QualifiedTable(dbName, tableName string) string {
	if schema, table := splitQualifiedName(tableName); schema != "" {
		return d.Quote(schema) + "." + d.Quote(table)
	}
	if _, schema := splitQualifiedName(dbName); schema != "" {
		return d.Quote(schema) + "." + d.Quote(tableName)
	}
	if dbName != "" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d db2Dialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s OFFSET %d ROWS FETCH FIRST %d ROWS ONLY", q, offset, limit)
	}
	return fmt.Sprintf("SELECT * FROM %s FETCH FIRST %d ROWS ONLY", q, limit)
}

func (d db2Dialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s OFFSET %d ROWS FETCH FIRST %d ROWS ONLY",
		d.QualifiedTable(dbName, tableName), offset, limit)
}

func (d db2Dialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// Db2 has no "DEFAULT VALUES" insert form and the all-defaults row
		// needs a column list for VALUES (DEFAULT, …) — the caller must name
		// at least one column.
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
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		t, strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return sql, args, nil
}

func (d db2Dialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("UPDATE %s SET %s", d.QualifiedTable(dbName, tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d db2Dialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("DELETE FROM %s", d.QualifiedTable(dbName, tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d db2Dialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      true, // identity columns
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"autoIncrementForcesNotNull": false,
		"columnTypes":                db2ColumnTypes,
		"intTypes":                   db2IntTypes,
		"supportsSchemas":            true,
		// The login user's schema is the implicit default; JDBC reports no
		// fixed name, so the tree/editor falls back to their behavior.
		"defaultSchema": "",
		"treeModel":     TreeModelSchema,
		"systemNamespaces": []string{
			"NULLID", "SQLJ",
			"SYSCAT", "SYSFUN", "SYSIBM", "SYSIBMADM",
			"SYSIBMTS", "SYSINST", "SYSODBC", "SYSPROC",
			"SYSPUBLIC", "SYSSTAT", "SYSTOOLS",
			"SYSIBMINTERNAL",
		},
	}
}

var db2ColumnTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT",
	"DECIMAL(10,2)", "DECFLOAT", "REAL", "DOUBLE",
	"CHAR(10)", "VARCHAR(255)", "GRAPHIC(10)", "VARGRAPHIC(255)",
	"CLOB", "BLOB", "BINARY(16)", "VARBINARY(255)",
	"DATE", "TIME", "TIMESTAMP", "TIMESTAMP(12)",
	"BOOLEAN", "XML",
}

var db2IntTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT",
}

// ── DDL text assembly ─────────────────────────────────────────────────────
// There is no native Db2 family provider — the JDBC provider executes exactly
// these statements over the JDBC connection.

// BuildCreateDatabase: Db2 (LUW) has no SQL CREATE DATABASE — instance-level
// databases are CLP commands. In the tree, namespaces are schemas, so the
// node name resolves to CREATE SCHEMA (the catalog itself always exists).
// The provider owns the existence pre-check (SYSCAT.SCHEMATA).
func (d db2Dialect) BuildCreateDatabase(dbName string) ([]string, error) {
	_, schema := splitDbNode(dbName)
	if schema == "" {
		schema = dbName
	}
	return []string{"CREATE SCHEMA " + d.Quote(schema)}, nil
}

// BuildDropDatabase mirrors BuildCreateDatabase: the Db2 analog of dropping
// a tree "database" is its schema. RESTRICT refuses to drop a non-empty one.
func (d db2Dialect) BuildDropDatabase(dbName string) ([]string, error) {
	_, schema := splitDbNode(dbName)
	if schema == "" {
		schema = dbName
	}
	return []string{"DROP SCHEMA " + d.Quote(schema) + " RESTRICT"}, nil
}

func (d db2Dialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INTEGER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY)",
		d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable clones structure and data: Db2's CTAS needs the AS (...)
// WITH DATA form (plain "AS SELECT" is rejected).
// BuildCopyTable clones structure and data: Db2's CTAS needs the AS (...)
// WITH DATA form (plain "AS SELECT" is rejected).
func (d db2Dialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS (SELECT * FROM %s) WITH DATA",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d db2Dialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d db2Dialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d db2Dialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

// BuildAddColumn adds the column nullable (bare ADD COLUMN — Db2 form). A
// NOT NULL request follows with SET NOT NULL: SQL0193N forbids adding a NOT
// NULL column without a real DEFAULT, even on an empty table (verified in
// the container), so the two-step form is the only legal one.
func (d db2Dialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s",
		d.QualifiedTable(dbName, tableName), d.Quote(col.Name), col.Type)
	switch col.DefaultType {
	case "value":
		if col.DefaultVal != "" {
			def, err := SafeDefaultLiteral(col.DefaultVal)
			if err != nil {
				return nil, err
			}
			stmt += " DEFAULT " + def
		} else {
			stmt += " DEFAULT ''"
		}
	case "null":
		// Db2 columns are implicitly nullable with a NULL default — the
		// explicit DEFAULT NULL clause adds nothing; skip it.
	}
	stmts := []string{stmt}
	if !col.Nullable {
		stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL",
			d.QualifiedTable(dbName, tableName), d.Quote(col.Name)))
		// SET NOT NULL leaves the table reorg-pending (SQL0668N reason 7
		// blocks all further access) — clear it right away.
		stmts = append(stmts, d.reorgStmt(dbName, tableName))
	}
	return stmts, nil
}

// BuildModifyColumn uses Db2's ALTER COLUMN verbs (SET DATA TYPE / SET|DROP
// NOT NULL / SET|DROP DEFAULT), one statement per aspect like the postgres
// family. SET/DROP NOT NULL needs Db2 LUW 11.1+. The DROP DEFAULT aspect is
// only legal on a column that actually carries a default (SQL0190N otherwise),
// so the column's current default is read from SYSCAT.COLUMNS first.
func (d db2Dialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	t := d.QualifiedTable(dbName, tableName)
	q := d.Quote

	var stmts []string
	stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DATA TYPE %s", t, q(col.Name), col.Type))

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
		// "none": drop the existing default only when one actually exists —
		// Db2 rejects DROP DEFAULT on a default-less column (SQL0190N).
		if d.columnHasDefault(db, dbName, tableName, col.Name) {
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", t, q(col.Name)))
		}
	}

	// A SET DATA TYPE / SET|DROP NOT NULL change leaves the table reorg-pending
	// (SQL0668N reason 7 blocks all further access) — clear it right away.
	stmts = append(stmts, d.reorgStmt(dbName, tableName))

	if col.Comment != "" {
		stmts = append(stmts, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'",
			t, q(col.Name), strings.ReplaceAll(col.Comment, "'", "''")))
	}

	return stmts, nil
}

// reorgStmt clears the reorg-pending state Db2 puts a table into after
// SET DATA TYPE / SET|DROP NOT NULL (SQL0668N reason 7 blocks all further
// access until the table is reorganized). ADMIN_CMD runs the REORG TABLE
// utility through plain SQL.
func (d db2Dialect) reorgStmt(dbName, tableName string) string {
	return fmt.Sprintf("CALL SYSPROC.ADMIN_CMD('REORG TABLE %s')",
		d.QualifiedTable(dbName, tableName))
}

// columnHasDefault reports whether the column carries a default, read from
// SYSCAT.COLUMNS (DEFAULT is NULL there when none). Names are uppercased —
// Db2 folds unquoted identifiers to uppercase.
func (d db2Dialect) columnHasDefault(db execer, dbName, tableName, colName string) bool {
	if db == nil {
		return false
	}
	schema, table := splitQualifiedName(tableName)
	if table == "" {
		table = tableName
	}
	if schema == "" {
		if _, s := splitQualifiedName(dbName); s != "" {
			schema = s
		} else {
			schema = dbName
		}
	}
	var def sql.NullString
	rows, err := db.QueryContext(context.Background(), `SELECT DEFAULT FROM SYSCAT.COLUMNS
		WHERE TABSCHEMA = ? AND TABNAME = ? AND COLNAME = ?`,
		strings.ToUpper(schema), strings.ToUpper(table), strings.ToUpper(colName))
	if err != nil {
		return false
	}
	defer rows.Close()
	if !rows.Next() {
		return false
	}
	_ = rows.Scan(&def)
	return def.Valid
}

func (d db2Dialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s",
		d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d db2Dialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	t := d.QualifiedTable(dbName, tableName)
	cols := make([]string, len(idx.Columns))
	for i, c := range idx.Columns {
		cols[i] = d.Quote(c)
	}
	if idx.IsPrimary {
		return fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)", t, strings.Join(cols, ", ")), nil
	}
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	return fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", unique, d.Quote(idx.Name), t, strings.Join(cols, ", ")), nil
}

// BuildDropIndex drops the PK by table verb; secondary indexes drop by name.
func (d db2Dialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", d.QualifiedTable(dbName, tableName)), nil
	}
	return "DROP INDEX " + d.Quote(idxName), nil
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d db2Dialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: the schema is the tree's database level, carried by
// QualifiedTable.
func (d db2Dialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifiedTable(dbName, tableName)
}

// BuildDumpStructure returns no DDL: Db2 has no single-statement CREATE
// export (db2look is a shell tool), so the dump carries data only.
func (d db2Dialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	return "", nil
}

// BuildDumpColumns reads the column list from SYSCAT.COLUMNS; TABSCHEMA is
// the tree node name (the schema-as-db tree encoding).
func (d db2Dialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	rows, err := db.QueryContext(context.Background(), `
		SELECT COLNAME, TYPENAME FROM SYSCAT.COLUMNS
		WHERE TABSCHEMA = ? AND TABNAME = ? ORDER BY COLNO`,
		strings.ToUpper(dbName), strings.ToUpper(tableName))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var cols, colTypes []string
	for rows.Next() {
		var name, ty string
		if err := rows.Scan(&name, &ty); err != nil {
			return nil, nil, err
		}
		cols = append(cols, name)
		colTypes = append(colTypes, ty)
	}
	return cols, colTypes, rows.Err()
}

// BuildDumpValue uses the generic SQL literal rendering.
func (d db2Dialect) BuildDumpValue(colType string, v any) string {
	return genericDumpValue(v)
}
