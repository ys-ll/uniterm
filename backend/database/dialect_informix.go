package database

import (
	"fmt"
	"strconv"
	"strings"
)

// informixDialect assembles SQL for the Informix family (Informix and
// GBase 8s, which is derived from it; JDBC plugins of either product use this
// dialect). Double-quoted identifiers, "?" placeholders, SKIP/FIRST paging
// (LIMIT/OFFSET is not universal across Informix server builds), and
// "db:tbl" catalog qualification — Informix sessions cannot switch databases
// mid-connection, so every statement aimed at a tree node's database carries
// the prefix.
type informixDialect struct{}

var informixDialectInstance informixDialect = informixDialect{}

func init() { dialects["informix"] = informixDialectInstance }

func (d informixDialect) Name() string { return "informix" }

func (d informixDialect) PingQuery() string { return "SELECT TABID FROM SYSTABLES WHERE TABID=1" }

func (d informixDialect) Placeholder(index int) string {
	return "?"
}

func (d informixDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d informixDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (d informixDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d informixDialect) QualifiedTable(dbName, tableName string) string {
	return d.qualified(dbName, tableName)
}

func (d informixDialect) qualified(dbName, object string) string {
	if dbName == "" {
		return d.Quote(object)
	}
	return d.Quote(dbName) + ":" + d.Quote(object)
}

// QualifyDb exposes the Informix-style "db:tbl" prefix (provider helpers call it).
func (d informixDialect) QualifyDb(dbName, object string) string {
	return d.qualified(dbName, object)
}

func (d informixDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	return d.PagedTableQuery(dbName, tableName, limit, offset)
}

func (d informixDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT SKIP %d FIRST %d * FROM %s", offset, limit, q)
	}
	return fmt.Sprintf("SELECT FIRST %d * FROM %s", limit, q)
}

func (d informixDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// Informix-family servers have no all-defaults insert form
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
		d.QualifiedTable(dbName, tableName), strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return stmt, args, nil
}

func (d informixDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d informixDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d informixDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      true,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsCreateDatabase":     true,
		"autoIncrementForcesNotNull": true,
		"columnTypes":                informixColumnTypes,
		"intTypes":                   informixIntTypes,
		"systemNamespaces":           []string{"sysmaster", "sysadmin", "sysuser", "sysutils", "sysaudit", "sys", "gbasedbt"},
		"metadataSchemaPatternAll":   true,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

func (d informixDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return []string{"CREATE DATABASE " + d.Quote(dbName) + " WITH LOG"}, nil
}

func (d informixDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return []string{"DROP DATABASE " + d.Quote(dbName)}, nil
}

func (d informixDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id SERIAL PRIMARY KEY)", d.Quote(tableName))
}

// BuildCopyTable clones structure and data via CREATE TABLE AS SELECT (no
// constraints/indexes); tables stay unqualified — Informix sessions cannot
// switch databases mid-connection, so DDL runs inside the target database.
func (d informixDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.Quote(newTableName), d.Quote(tableName))}
}

func (d informixDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.Quote(tableName)
}

func (d informixDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.Quote(viewName)
}

func (d informixDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.Quote(tableName)
}

// BuildAddColumn/BuildModifyColumn: Informix takes the column definition
// inside a parenthesized list after ADD/MODIFY.
func (d informixDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s ADD (%s)",
		d.Quote(tableName), d.columnDefSQL(col))}, nil
}

func (d informixDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s MODIFY (%s)",
		d.Quote(tableName), d.columnDefSQL(col))}, nil
}

func (d informixDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP (%s)", d.Quote(tableName), d.Quote(colName))}, nil
}

func (d informixDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	t := d.Quote(tableName)
	if idx.IsPrimary {
		cols := make([]string, len(idx.Columns))
		for i, c := range idx.Columns {
			cols[i] = d.Quote(c)
		}
		return fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT PRIMARY KEY (%s)", t, strings.Join(cols, ", ")), nil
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

// BuildDropIndex: Informix drops PKs by constraint name; secondary indexes
// drop by bare name.
func (d informixDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", d.Quote(tableName), d.Quote(idxName)), nil
	}
	return "DROP INDEX " + d.Quote(idxName), nil
}

// columnDefSQL renders one column definition for ALTER TABLE ADD/MODIFY.
// Informix takes defaults inside the parenthesized column list.
func (d informixDialect) columnDefSQL(col ColumnDef) string {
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
		parts = append(parts, "DEFAULT "+informixDefaultValue(col.DefaultVal))
	}

	return strings.Join(parts, " ")
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d informixDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

var informixColumnTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT", "INT8",
	"SERIAL", "SERIAL8", "BIGSERIAL",
	"DECIMAL(10,2)", "MONEY(16,2)", "FLOAT", "SMALLFLOAT",
	"BOOLEAN",
	"CHAR(10)", "VARCHAR(255)", "NCHAR(10)", "NVARCHAR(255)", "LVARCHAR",
	"TEXT", "BYTE",
	"DATE", "DATETIME YEAR TO SECOND", "INTERVAL DAY(3) TO SECOND",
}

var informixIntTypes = []string{
	"SMALLINT", "INTEGER", "BIGINT", "INT8",
}

// informixCreateTableSQL rebuilds a CREATE TABLE statement from the catalog
// (Informix dialects have no GET_DDL equivalent).
func (d informixDialect) informixCreateTableSQL(db execer, dbName, tableName string) (string, error) {
	colRows, err := queryStrings(db, `
		SELECT c.colno, c.colname, c.coltype, c.collength
		FROM `+d.QualifyDb(dbName, "systables")+` t
		JOIN `+d.QualifyDb(dbName, "syscolumns")+` c ON c.tabid = t.tabid
		WHERE t.tabname = ? AND t.tabid >= 100
		ORDER BY c.colno`, tableName)
	if err != nil {
		return "", err
	}
	if len(colRows) == 0 {
		return "", fmt.Errorf("table %s not found", tableName)
	}

	// Serial columns and explicit defaults come from sysdefaults; PK/serial
	// NOT NULL flags mirror GetTableSchema.
	pk, err := informixPrimaryColumns(db, dbName, tableName)
	if err != nil {
		return "", err
	}

	defRows, err := queryStrings(db, `
		SELECT d.colno, d.type, d."default", c.coltype
		FROM `+d.QualifyDb(dbName, "systables")+` t
		JOIN `+d.QualifyDb(dbName, "sysdefaults")+` d ON d.tabid = t.tabid
		JOIN `+d.QualifyDb(dbName, "syscolumns")+` c ON c.tabid = d.tabid AND c.colno = d.colno
		WHERE t.tabname = ? AND t.tabid >= 100`, tableName)
	if err != nil {
		return "", err
	}
	defaults := make(map[int]string, len(defRows))
	for _, r := range defRows {
		colno, _ := strconv.Atoi(r["COLNO"])
		coltype, _ := strconv.Atoi(r["COLTYPE"])
		if expr, ok := informixDefaultExpr(r["TYPE"], r["DEFAULT"], coltype); ok {
			defaults[colno] = expr
		}
	}

	var pkCols []string
	lines := make([]string, 0, len(colRows)+1)
	for _, row := range colRows {
		colno, _ := strconv.Atoi(row["COLNO"])
		coltype, _ := strconv.Atoi(row["COLTYPE"])
		collength, _ := strconv.Atoi(row["COLLENGTH"])
		code := informixBaseType(coltype)
		nullable := coltype == code

		tname, known := informixColTypeName(code, collength)
		if !known {
			tname = fmt.Sprintf("LVARCHAR")
		}
		line := d.Quote(row["COLNAME"]) + " " + tname
		if !nullable {
			line += " NOT NULL"
		}
		if expr, ok := defaults[colno]; ok {
			line += " DEFAULT " + expr
		}
		if pk[row["COLNAME"]] {
			pkCols = append(pkCols, row["COLNAME"])
		}
		lines = append(lines, line)
	}
	if len(pkCols) > 0 {
		quoted := make([]string, len(pkCols))
		for i, c := range pkCols {
			quoted[i] = d.Quote(c)
		}
		lines = append(lines, "PRIMARY KEY ("+strings.Join(quoted, ", ")+")")
	}

	return fmt.Sprintf("CREATE TABLE %s (\n  %s\n)", d.Quote(tableName), strings.Join(lines, ",\n  ")), nil
}

// informixDefaultExpr renders one sysdefaults row as a DEFAULT clause value.
// sysdefaults.type is the default kind ('L' literal, 'C' current, 'T' today,
// 'N' null); literal values for character columns are stored as raw text,
// while other types carry a base64-encoded binary prefix before the textual
// literal ("<base64> 42").
func informixDefaultExpr(typ, raw string, coltype int) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(typ)) {
	case "C":
		return "CURRENT", true
	case "T":
		return "TODAY", true
	case "N":
		return "NULL", true
	case "L":
		if code := informixBaseType(coltype); code == 0 || code == 12 || code == 13 || code == 15 || code == 16 || code == 40 {
			// character types store the literal text directly, padded with
			// trailing blanks/NULs to the catalog column width
			lit := strings.TrimRight(raw, " \x00")
			return "'" + strings.ReplaceAll(lit, "'", "''") + "'", true
		}
		raw = strings.TrimRight(raw, " \x00")
		if i := strings.IndexByte(raw, ' '); i >= 0 {
			raw = raw[i+1:]
		}
		if raw == "" {
			return "", false
		}
		return raw, true
	}
	return "", false
}

// dumpGbase8sValue renders one scanned value as a SQL literal.
func dumpGbase8sValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return "'" + strings.ReplaceAll(string(x), "'", "''") + "'"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case bool:
		if x {
			return "'t'"
		}
		return "'f'"
	default:
		return fmt.Sprintf("%v", x)
	}
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: Informix sessions cannot switch databases mid-connection,
// so the dump SELECT/INSERT carry db-qualified references.
func (d informixDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifyDb(dbName, tableName)
}

// BuildDumpStructure rebuilds the CREATE TABLE from the Informix catalog
// (there is no GET_DDL equivalent).
func (d informixDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	createSQL, err := d.informixCreateTableSQL(db, dbName, tableName)
	if err != nil {
		return "", err
	}
	return "DROP TABLE IF EXISTS " + d.Quote(tableName) + ";\n" + createSQL + ";\n", nil
}

// BuildDumpColumns returns the column list from the Informix catalog.
func (d informixDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	colRows, err := queryStrings(db, `
		SELECT c.colname FROM `+d.QualifyDb(dbName, "systables")+` t
		JOIN `+d.QualifyDb(dbName, "syscolumns")+` c ON c.tabid = t.tabid
		WHERE t.tabname = ? AND t.tabid >= 100
		ORDER BY c.colno`, tableName)
	if err != nil {
		return nil, nil, err
	}
	cols := make([]string, 0, len(colRows))
	for _, r := range colRows {
		cols = append(cols, r["COLNAME"])
	}
	return cols, make([]string, len(cols)), nil
}

// BuildDumpValue renders booleans as 't'/'f' per Informix convention.
func (d informixDialect) BuildDumpValue(colType string, v any) string {
	return dumpGbase8sValue(v)
}
