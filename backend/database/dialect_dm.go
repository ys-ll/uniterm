package database

import (
	"context"
	"fmt"
	"strings"

	dm "github.com/ys-ll/dm"
)

// dmDialect assembles SQL for DM (达梦) and DM-dialect JDBC plugins.
// Double-quoted identifiers, "?" placeholders, LIMIT/OFFSET paging. Tables
// stay unqualified: DM stores one database per instance (Oracle-like) and
// the tree's database level is the schema, resolved by PrepareExec.
type dmDialect struct{}

var dmDialectInstance dmDialect = dmDialect{}

func init() { dialects["dm"] = dmDialectInstance }

func (d dmDialect) Name() string { return "dm" }

func (d dmDialect) PingQuery() string { return "SELECT 1 FROM DUAL" }

func (d dmDialect) Placeholder(index int) string {
	return "?"
}

func (d dmDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d dmDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (d dmDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d dmDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.Quote(tableName), limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", d.Quote(tableName), limit)
}

func (d dmDialect) QualifiedTable(dbName, tableName string) string {
	return d.QualifyTable(tableName)
}

func (d dmDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.Quote(tableName), limit, offset)
}

func (d dmDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// DM has no reliable all-defaults insert form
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
	stmt := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		d.Quote(tableName), strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return stmt, args, nil
}

func (d dmDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("UPDATE %s SET %s", d.Quote(tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d dmDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("DELETE FROM %s", d.Quote(tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d dmDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      true,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsCreateDatabase":     false,
		"autoIncrementForcesNotNull": true,
		"columnTypes":                dmColumnTypes,
		"intTypes":                   dmIntTypes,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase is unsupported: the tree's database level is the
// schema, created outside uniTerm (mirrors the native provider's refusal).
func (d dmDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("dm does not support CREATE DATABASE; create schemas outside uniTerm")
}

// BuildDropDatabase is unsupported, mirroring the native provider.
func (d dmDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("dm does not support DROP DATABASE; drop schemas outside uniTerm")
}

func (d dmDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INT IDENTITY(1,1) PRIMARY KEY)", d.Quote(tableName))
}

// BuildCopyTable clones structure and data via CREATE TABLE AS SELECT (no
// constraints/indexes); tables stay unqualified because the session's
// CURRENT SCHEMA pins the namespace.
func (d dmDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.Quote(newTableName), d.Quote(tableName))}
}

func (d dmDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.Quote(tableName)
}

func (d dmDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.Quote(viewName)
}

func (d dmDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.Quote(tableName)
}

func (d dmDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	stmts := []string{d.buildColumnSQL("ADD", d.Quote(tableName), col)}
	if col.Comment != "" {
		stmts = append(stmts, d.commentOnColumnSQL(d.Quote(tableName), col.Name, col.Comment))
	}
	return stmts, nil
}

func (d dmDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	t := d.Quote(tableName)
	stmts := []string{d.buildColumnSQL("MODIFY", t, col)}
	if col.Comment != "" {
		stmts = append(stmts, d.commentOnColumnSQL(t, col.Name, col.Comment))
	}
	return stmts, nil
}

func (d dmDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.Quote(tableName), d.Quote(colName))}, nil
}

func (d dmDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	t := d.Quote(tableName)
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

// BuildDropIndex drops the PK by table verb; secondary indexes drop by name.
func (d dmDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", d.Quote(tableName)), nil
	}
	return "DROP INDEX " + d.Quote(idxName), nil
}

// buildColumnSQL renders one ADD/MODIFY COLUMN clause; DM applies the NULL
// marker inline and carries the comment in a separate COMMENT statement.
func (d dmDialect) buildColumnSQL(action, tableName string, col ColumnDef) string {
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
		parts = append(parts, "DEFAULT "+oracleDefaultValue(col.DefaultVal))
	}

	return fmt.Sprintf("ALTER TABLE %s %s %s", tableName, action, strings.Join(parts, " "))
}

func (d dmDialect) commentOnColumnSQL(table, colName, comment string) string {
	return fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'",
		table, d.Quote(colName), strings.ReplaceAll(comment, "'", "''"))
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d dmDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

var dmColumnTypes = []string{
	"INT", "INTEGER", "BIGINT", "TINYINT", "SMALLINT",
	"DECIMAL(10,2)", "NUMERIC", "FLOAT", "DOUBLE", "REAL",
	"BIT", "CHAR(10)", "VARCHAR(255)", "VARCHAR2(255)", "TEXT", "CLOB", "BLOB",
	"BINARY(16)", "VARBINARY(255)",
	"DATE", "TIME", "TIMESTAMP", "DATETIME",
}

var dmIntTypes = []string{
	"INT", "INTEGER", "BIGINT", "TINYINT", "SMALLINT",
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: tables stay unqualified in the dump text — the session is
// pinned to the owner schema by PrepareConn.
func (d dmDialect) DumpTableRef(dbName, tableName string) string {
	return d.Quote(tableName)
}

// BuildDumpStructure extracts the CREATE text via DBMS_METADATA.GET_DDL for
// tables and views alike (kind resolved from all_objects).
func (d dmDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	owner := strings.ToUpper(dbName)
	table := strings.ToUpper(tableName)

	kind := oracleTableKind(db, owner, tableName)
	// GET_DDL returns a CLOB the driver surfaces as *dm.DmClob, so scan
	// into any and read the text out of whichever type comes back.
	var ddlVal any
	err := db.QueryRowContext(context.Background(),
		"SELECT DBMS_METADATA.GET_DDL(?, ?, ?) FROM DUAL",
		kind, table, owner).Scan(&ddlVal)
	if err != nil {
		return "", err
	}
	var createSQL string
	switch v := ddlVal.(type) {
	case string:
		createSQL = v
	case *dm.DmClob:
		createSQL, err = v.ReadString(1, 64<<20)
		if err != nil {
			return "", fmt.Errorf("read DDL clob: %w", err)
		}
	default:
		return "", fmt.Errorf("unexpected GET_DDL value type %T", ddlVal)
	}
	return "DROP " + kind + " IF EXISTS " + d.Quote(tableName) + ";\n" + createSQL + ";\n", nil
}

// BuildDumpColumns returns the column list with all_tab_columns type tokens.
// The owner is the tree node name (the schema-as-db tree encoding).
func (d dmDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return oracleTableColumns(db, strings.ToUpper(dbName), tableName)
}

// BuildDumpValue matches the Oracle rendering rules.
func (d dmDialect) BuildDumpValue(colType string, v any) string {
	return dumpOracleValue(v, colType)
}
