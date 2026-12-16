package database

import (
	"context"
	"fmt"
	"strings"
)

// hiveDialect assembles SQL for the Hive family (Apache Hive, Spark SQL,
// Apache Impala — JDBC plugins of any of them). Backtick identifiers, "?"
// placeholders, the Hive comma-form "LIMIT offset, rows" paging, SELECT 1
// liveness, and "`db`.`table`" qualification where the database/schema name
// is the tree's namespace level. Hive-family engines have no index DDL, and
// UPDATE/DELETE only exist for transactional tables — the builders emit
// standard SQL and let the server decide.
type hiveDialect struct{}

var hiveDialectInstance hiveDialect = hiveDialect{}

func init() { dialects["hive"] = hiveDialectInstance }

func (d hiveDialect) Name() string { return "hive" }

func (d hiveDialect) PingQuery() string { return "SELECT 1" }

func (d hiveDialect) Placeholder(index int) string { return "?" }

// PrepareConn is a no-op: every assembled statement qualifies its table with
// the database name, so no session switch is needed.
func (d hiveDialect) PrepareConn(db execer, dbName string) error { return nil }

func (d hiveDialect) Quote(name string) string {
	q, _ := SafeMyIdent(name)
	return q
}

// QualifyTable accepts a bare or pre-qualified ("db.table") name.
func (d hiveDialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

// QualifiedTable qualifies the table with the tree namespace: in this family
// the tree's database level IS the schema/database name.
func (d hiveDialect) QualifiedTable(dbName, tableName string) string {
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

func (d hiveDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d, %d", q, offset, limit)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", q, limit)
}

func (d hiveDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d, %d",
		d.QualifiedTable(dbName, tableName), offset, limit)
}

func (d hiveDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// Hive has no all-defaults insert form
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

func (d hiveDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d hiveDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d hiveDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      false,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsComment":            false,
		"supportsModifyColumn":       true,
		"supportsPrimaryKey":         false,
		"supportsCreateDatabase":     true,
		"autoIncrementForcesNotNull": false,
		"columnTypes":                hiveTypes,
		"intTypes":                   hiveIntTypes,
		// The database/schema IS the tree's database level.
		"supportsSchemas": false,
		"treeModel":       TreeModelSchema,
		"systemNamespaces": []string{
			"information_schema", "sys", "_impala_builtins",
		},
	}
}

var hiveTypes = []string{
	"BOOLEAN",
	"TINYINT", "SMALLINT", "INT", "INTEGER", "BIGINT",
	"FLOAT", "DOUBLE", "DECIMAL(10,2)",
	"STRING", "VARCHAR(255)", "CHAR(10)",
	"BINARY",
	"DATE", "TIMESTAMP",
	"ARRAY<STRING>", "MAP<STRING, STRING>", "STRUCT<a: INT, b: STRING>",
}

var hiveIntTypes = []string{
	"TINYINT", "SMALLINT", "INT", "INTEGER", "BIGINT",
}

// ── DDL text assembly ─────────────────────────────────────────────────────

func (d hiveDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	return []string{"CREATE DATABASE " + d.Quote(dbName)}, nil
}

func (d hiveDialect) BuildDropDatabase(dbName string) ([]string, error) {
	return []string{"DROP DATABASE " + d.Quote(dbName)}, nil
}

// BuildDropSchema: databases are the tree's only namespace level here, so
// there is no inner schema to drop.
func (d hiveDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

func (d hiveDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INT)", d.QualifiedTable(dbName, tableName))
}

func (d hiveDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("CREATE TABLE %s AS SELECT * FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d hiveDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d hiveDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d hiveDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

// BuildAddColumn uses Hive's ADD COLUMNS (...) list, which takes only the
// column name, type and optional comment (no NULL/DEFAULT clause).
func (d hiveDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	def := d.Quote(col.Name) + " " + col.Type
	if col.Comment != "" {
		def += fmt.Sprintf(" COMMENT '%s'", strings.ReplaceAll(col.Comment, "'", "''"))
	}
	return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMNS (%s)",
		d.QualifiedTable(dbName, tableName), def)}, nil
}

// BuildModifyColumn uses CHANGE COLUMN old_name new_name type; the form
// carries the column's current name as both old and new (the dialog edits a
// column in place — a rename is expressed by the frontend's column edit too).
func (d hiveDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	def := d.Quote(col.Name) + " " + col.Type
	if col.Comment != "" {
		def += fmt.Sprintf(" COMMENT '%s'", strings.ReplaceAll(col.Comment, "'", "''"))
	}
	return []string{fmt.Sprintf("ALTER TABLE %s CHANGE COLUMN %s %s",
		d.QualifiedTable(dbName, tableName), d.Quote(col.Name), def)}, nil
}

// BuildDropColumn is unsupported: Hive's ALTER TABLE grammar has no DROP
// COLUMN clause (columns can only be appended or replaced).
func (d hiveDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return nil, fmt.Errorf("%s does not support dropping columns", d.Name())
}

func (d hiveDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
	return "", fmt.Errorf("%s does not support index management", d.Name())
}

func (d hiveDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	return "", fmt.Errorf("%s does not support index management", d.Name())
}

// ── Dump text assembly ─────────────────────────────────────────────────────

func (d hiveDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifiedTable(dbName, tableName)
}

// BuildDumpStructure exports the CREATE TABLE text from SHOW CREATE TABLE
// (supported by Hive, Spark SQL and Impala) behind a DROP guard. HiveServer2
// returns the multi-line statement with one result row per line, while
// Spark/Impala return it in a single row — joining every row with "\n"
// reconstructs the statement in both cases.
func (d hiveDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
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

// BuildDumpColumns reads column labels from an empty SELECT; HiveServer2's
// JDBC result schema qualifies columns with the table name ("tbl.col") when
// unique column names are enabled, so the table prefix is stripped before the
// labels are used as identifiers in the dump's SELECT/INSERT text.
func (d hiveDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	cols, types, err := dumpColumnsFromEmptySelect(db, d.DumpTableRef(dbName, tableName))
	if err != nil {
		return nil, nil, err
	}
	ref := d.DumpTableRef(dbName, tableName)
	base := tableName
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		base = base[i+1:]
	}
	prefixes := []string{base + ".", ref + "."}
	for i, c := range cols {
		for _, p := range prefixes {
			if strings.HasPrefix(c, p) {
				cols[i] = strings.TrimPrefix(c, p)
				break
			}
		}
	}
	return cols, types, nil
}

func (d hiveDialect) BuildDumpValue(colType string, v any) string {
	return genericDumpValue(v)
}
