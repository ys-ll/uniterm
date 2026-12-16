package database

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// oracleDialect assembles SQL for Oracle (and Oracle-dialect JDBC plugins
// such as YashanDB in yashan mode). Double-quoted identifiers, ":N"
// placeholders, ROWNUM wrapped paging (OFFSET/FETCH NEXT is 12c+ and fails
// with ORA-00933 on 11g). Tables stay unqualified: the login user is the
// default schema.
type oracleDialect struct{}

var oracleDialectInstance oracleDialect = oracleDialect{}

func init() { dialects["oracle"] = oracleDialectInstance }

func (d oracleDialect) Name() string { return "oracle" }

func (d oracleDialect) PingQuery() string { return "SELECT 1 FROM DUAL" }

func (d oracleDialect) Placeholder(index int) string {
	// native godror/go-ora want ":N"; JDBC plugins translate to "?" in the bridge
	return fmt.Sprintf(":%d", index)
}

func (d oracleDialect) PrepareConn(db execer, dbName string) error {
	if dbName == "" {
		return nil
	}
	// dbName holds the connection's service name (e.g. FREEPDB1), which is
	// not necessarily a schema. Only switch CURRENT_SCHEMA when the name
	// really exists as a user; otherwise keep the session on the login
	// user's default schema instead of failing every query with ORA-01435.
	rows, err := db.QueryContext(context.Background(),
		"SELECT COUNT(*) FROM all_users WHERE username = :1", strings.ToUpper(dbName))
	if err != nil {
		return nil // introspection failure: keep the default schema
	}
	defer rows.Close()
	if rows.Next() {
		var n int
		if rows.Scan(&n) == nil && n == 0 {
			return nil
		}
	}
	_, err = db.ExecContext(context.Background(),
		fmt.Sprintf("ALTER SESSION SET CURRENT_SCHEMA = %s", d.Quote(dbName)))
	return err
}

func (d oracleDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (d oracleDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d oracleDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	// ROWNUM wrapping instead of OFFSET ... FETCH NEXT: the latter is 12c+
	// syntax and fails with ORA-00933 on 11g.
	return oraclePagingWrap(fmt.Sprintf("SELECT * FROM %s", d.Quote(tableName)), offset, limit)
}

func (d oracleDialect) QualifiedTable(dbName, tableName string) string {
	if dbName != "" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d oracleDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	last := offset + limit
	return fmt.Sprintf("SELECT * FROM (SELECT t.*, ROWNUM rn FROM %s t WHERE ROWNUM <= %d) WHERE rn > %d", d.Quote(tableName), last, offset)
}

// rawColumns maps RAW-typed columns (16-byte → GUID display) so row edits
// bind bytes back; a lookup without a schema hint returns nil.
func (d oracleDialect) rawColumns(db execer, dbName, tableName string) map[string]bool {
	if dbName == "" {
		return nil
	}
	rows, err := db.QueryContext(context.Background(),
		`SELECT COLUMN_NAME, DATA_LENGTH FROM ALL_TAB_COLUMNS
			WHERE OWNER = :1 AND TABLE_NAME = :2 AND DATA_TYPE = 'RAW'`, dbName, tableName)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var col, length string
		if rows.Scan(&col, &length) == nil {
			out[col] = strings.TrimSpace(length) == "16"
		}
	}
	return out
}

func (d oracleDialect) applyRaw(raw map[string]bool, values map[string]any) map[string]any {
	if len(raw) == 0 || len(values) == 0 {
		return values
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		if guid, ok := raw[k]; ok && v != nil {
			v = bytesFromDisplay(v, guid)
		}
		out[k] = v
	}
	return out
}

func (d oracleDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	values = d.applyRaw(d.rawColumns(db, dbName, tableName), values)
	if len(values) == 0 {
		// Oracle has no all-defaults insert form
		return "", nil, fmt.Errorf("no column values provided for INSERT")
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
		d.Quote(tableName), strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return sql, args, nil
}

func (d oracleDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	raw := d.rawColumns(db, dbName, tableName)
	set, where = d.applyRaw(raw, set), d.applyRaw(raw, where)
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
	sql := fmt.Sprintf("UPDATE %s SET %s", d.Quote(tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d oracleDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("DELETE FROM %s", d.Quote(tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d oracleDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      false,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsCreateDatabase":     false,
		"autoIncrementForcesNotNull": false,
		"columnTypes":                oracleTypes,
		"intTypes":                   oracleIntTypes,
		"treeModel":                  TreeModelUser,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase is unsupported: namespaces are users/schemas, created
// outside uniTerm (mirrors the native provider's refusal).
func (d oracleDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("oracle does not support CREATE DATABASE; create users or schemas outside uniTerm")
}

// BuildDropDatabase is unsupported: dropping a user cascades their whole
// schema, so the refusal is explicit rather than assembled.
func (d oracleDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return nil, fmt.Errorf("oracle does not support DROP DATABASE; drop users or schemas outside uniTerm")
}

func (d oracleDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (%s NUMBER PRIMARY KEY)",
		d.QualifiedTable(dbName, tableName), d.Quote("ID"))
}

// BuildCopyTable clones structure and data via CREATE TABLE AS SELECT (no
// constraints/indexes); the source arrives schema-qualified, the clone lands
// in the resolved schema.
func (d oracleDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d oracleDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d oracleDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d oracleDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d oracleDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	stmts := []string{d.buildColumnSQL("ADD", d.QualifiedTable(dbName, tableName), col)}
	if col.Comment != "" {
		stmts = append(stmts, d.commentOnColumnSQL(d.QualifiedTable(dbName, tableName), col.Name, col.Comment))
	}
	return stmts, nil
}

func (d oracleDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	t := d.QualifiedTable(dbName, tableName)
	stmts := []string{d.buildColumnSQL("MODIFY", t, col)}
	if col.Comment != "" {
		stmts = append(stmts, d.commentOnColumnSQL(t, col.Name, col.Comment))
	}
	return stmts, nil
}

func (d oracleDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d oracleDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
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

// BuildDropIndex drops the PK by table verb; secondary indexes drop by name
// in the owning schema.
func (d oracleDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", d.QualifiedTable(dbName, tableName)), nil
	}
	idx := idxName
	if dbName != "" {
		idx = d.Quote(dbName) + "." + d.Quote(idxName)
	} else {
		idx = d.Quote(idxName)
	}
	return "DROP INDEX " + idx, nil
}

// buildColumnSQL renders one ADD/MODIFY COLUMN clause; Oracle applies the
// NULL marker inline like T-SQL.
func (d oracleDialect) buildColumnSQL(action, tableName string, col ColumnDef) string {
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

// commentOnColumnSQL is the separate COMMENT statement Oracle needs for
// column remarks.
func (d oracleDialect) commentOnColumnSQL(table, colName, comment string) string {
	return fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'",
		table, d.Quote(colName), strings.ReplaceAll(comment, "'", "''"))
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d oracleDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

// oracleTableKind returns "TABLE" or "VIEW" by querying all_objects.
func oracleTableKind(db execer, owner, tableName string) string {
	var t string
	err := db.QueryRowContext(context.Background(),
		"SELECT object_type FROM all_objects WHERE owner = :1 AND object_name = :2 AND object_type IN ('TABLE','VIEW')",
		strings.ToUpper(owner), strings.ToUpper(tableName)).Scan(&t)
	if err == nil && t == "VIEW" {
		return "VIEW"
	}
	return "TABLE"
}

// oracleTableColumns returns column names and types for a table.
func oracleTableColumns(db execer, owner, tableName string) ([]string, []string, error) {
	rows, err := db.QueryContext(context.Background(),
		`SELECT column_name, data_type || DECODE(data_length, 0, '', '(' || data_length || ')')
		 FROM all_tab_columns WHERE owner = :1 AND table_name = :2 ORDER BY column_id`,
		strings.ToUpper(owner), strings.ToUpper(tableName))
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

// dumpOracleValue renders a scanned cell as an Oracle literal. BLOBs become
// HEXTORAW('..'); timestamps use TIMESTAMP '..' for reliability against NLS.
func dumpOracleValue(v any, typeToken string) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "HEXTORAW('" + hexLower(val) + "')"
	case string:
		return quotedString(val)
	case bool:
		if val {
			return "1"
		}
		return "0"
	case time.Time:
		return "TIMESTAMP '" + val.Format("2006-01-02 15:04:05.999999") + "'"
	default:
		return scanToString(v)
	}
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: tables stay unqualified in the dump text — the session is
// pinned to the owner schema by PrepareConn.
func (d oracleDialect) DumpTableRef(dbName, tableName string) string {
	return d.Quote(tableName)
}

// BuildDumpStructure extracts the CREATE text via DBMS_METADATA.GET_DDL for
// tables and views alike (kind resolved from all_objects). GET_DDL returns a
// CLOB; LONG is raised first so the full text comes back untruncated.
func (d oracleDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	owner := strings.ToUpper(dbName)
	// DBMS_METADATA.GET_DDL returns a CLOB; raise LONG so the full text is
	// returned in the SELECT rather than truncated.
	_, _ = db.ExecContext(context.Background(), "ALTER SESSION SET LONG = 100000000")

	kind := oracleTableKind(db, owner, tableName)
	var createSQL string
	// DBMS_METADATA rejects binds directly after "(" in some parsers
	// (ORA-00911) — the identifiers come from our own metadata, so inline
	// them as quoted literals
	err := db.QueryRowContext(context.Background(),
		fmt.Sprintf("SELECT DBMS_METADATA.GET_DDL('%s', '%s', '%s') FROM DUAL",
			strings.ToUpper(kind), strings.ToUpper(tableName), owner)).Scan(&createSQL)
	if err != nil {
		return "", err
	}
	return "DROP " + kind + " IF EXISTS " + d.Quote(tableName) + ";\n" + createSQL + ";\n", nil
}

// BuildDumpColumns returns the column list with all_tab_columns type tokens.
// The owner is the tree node name (the schema-as-db tree encoding).
func (d oracleDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return oracleTableColumns(db, strings.ToUpper(dbName), tableName)
}

// BuildDumpValue renders BLOBs as HEXTORAW('..') and timestamps with the
// TIMESTAMP '..' form for reliability against NLS settings.
func (d oracleDialect) BuildDumpValue(colType string, v any) string {
	return dumpOracleValue(v, colType)
}
