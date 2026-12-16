package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// sqlserverDialect assembles SQL for SQL Server (and SQL-Server-dialect
// JDBC plugins). Bracket identifiers, "@pN" placeholders, ROW_NUMBER
// wrapped paging (OFFSET/FETCH broke SQL Server 2008), schema-qualified
// tree names.
type sqlserverDialect struct{}

var sqlserverDialectInstance sqlserverDialect = sqlserverDialect{}

func init() { dialects["sqlserver"] = sqlserverDialectInstance }

func (d sqlserverDialect) Name() string { return "sqlserver" }

func (d sqlserverDialect) PingQuery() string { return "SELECT 1" }

func (d sqlserverDialect) Placeholder(index int) string {
	// native go-mssqldb wants "@pN"; JDBC plugins translate to "?" in the bridge
	return fmt.Sprintf("@p%d", index)
}

func (d sqlserverDialect) PrepareConn(db execer, dbName string) error {
	if dbName == "" {
		return nil
	}
	// Composite "db.schema" node names carry a schema qualifier that a USE
	// statement cannot express; switch the database part only.
	useDb, _ := splitDbNode(dbName)
	_, err := db.ExecContext(context.Background(), fmt.Sprintf("USE %s", d.Quote(useDb)))
	return err
}

func (d sqlserverDialect) Quote(name string) string {
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

func (d sqlserverDialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

func (d sqlserverDialect) QualifiedTable(dbName, tableName string) string {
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

// pagedSelect wraps the SELECT in a ROW_NUMBER() filter — OFFSET/FETCH is
// 12c-style T-SQL and fails on SQL Server 2008.
func (d sqlserverDialect) pagedSelect(table string, limit, offset int) string {
	return fmt.Sprintf(
		`SELECT * FROM (SELECT q_.*, ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS __RN__ FROM (%s) q_) __paged WHERE __RN__ > %d AND __RN__ <= %d`,
		"SELECT * FROM "+table, offset, offset+limit,
	)
}

func (d sqlserverDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	return d.pagedSelect(d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d sqlserverDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return d.pagedSelect(d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d sqlserverDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// every column relies on its default (e.g. a lone IDENTITY PK row)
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

func (d sqlserverDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d sqlserverDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d sqlserverDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsOnUpdate":           false,
		"supportsCollation":          true,
		"supportsComment":            false,
		"autoIncrementForcesNotNull": true,
		"columnTypes":                sqlserverTypes,
		"intTypes":                   sqlserverIntTypes,
		// inner-schema dialect flags consumed by the frontend
		// (no dbType checks there). undroppableSchemas drives hiding the
		// schema-delete menu item for schemas the server refuses to drop.
		"supportsSchemas":    true,
		"defaultSchema":      "dbo",
		"undroppableSchemas": []string{"dbo"},
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase returns the namespace statements for the tree node
// name: [CREATE DATABASE] plus [CREATE SCHEMA] for a "db.schema" node. The
// provider owns the existence pre-checks (sys.databases / sys.schemas) and
// runs CREATE SCHEMA on a USE-pinned connection (it must be the only
// statement in its batch).
func (d sqlserverDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	useDb, schema := splitDbNode(dbName)
	stmts := []string{"CREATE DATABASE " + d.Quote(useDb)}
	if schema != "" {
		stmts = append(stmts, "CREATE SCHEMA "+d.Quote(schema))
	}
	return stmts, nil
}

// BuildDropDatabase pairs the single-user takeover with the drop: the ALTER
// statement is best-effort (the provider's dropDatabaseRunner hook ignores
// its error) so the drop can proceed even when the database has no other
// sessions to kill. The tree hands out composite "db.schema" node names; a
// database drops by bare name.
func (d sqlserverDialect) BuildDropDatabase(dbName string) ([]string, error) {
	useDb, _ := splitDbNode(dbName)
	return []string{
		fmt.Sprintf("ALTER DATABASE %s SET SINGLE_USER WITH ROLLBACK IMMEDIATE", d.Quote(useDb)),
		"DROP DATABASE " + d.Quote(useDb),
	}, nil
}

// BuildDropSchema drops the schema part of a composite "db.schema" node name;
// the statement runs inside the database the node names (the facade pins the
// connection there).
func (d sqlserverDialect) BuildDropSchema(dbName string) (string, error) {
	_, schema := splitDbNode(dbName)
	if schema == "" {
		return "", fmt.Errorf("node %q carries no schema qualifier", dbName)
	}
	return "DROP SCHEMA " + d.Quote(schema), nil
}

func (d sqlserverDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INT IDENTITY(1,1) PRIMARY KEY)", d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable clones structure and data via SELECT INTO (no indexes or
// constraints); the clone lands in the same schema node the source lives in.
func (d sqlserverDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("SELECT * INTO %s FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d sqlserverDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d sqlserverDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d sqlserverDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

// BuildAddColumn appends the NULL/NOT NULL marker inline (T-SQL has no
// separate NULL-set verb); DefaultType "auto" renders IDENTITY(1,1).
func (d sqlserverDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	return []string{d.buildColumnSQL("ADD", d.QualifiedTable(dbName, tableName), col)}, nil
}

// BuildModifyColumn repeats the type in both statements: T-SQL's ALTER
// COLUMN always carries the full definition, so a NULL flip needs the type
// alongside it.
func (d sqlserverDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	q := d.Quote
	t := d.QualifiedTable(dbName, tableName)
	null := "NOT NULL"
	if col.Nullable {
		null = "NULL"
	}
	return []string{
		fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s", t, q(col.Name), col.Type),
		fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s %s %s", t, q(col.Name), col.Type, null),
	}, nil
}

// BuildDropColumn drops any default constraint bound to the column first —
// T-SQL refuses ALTER TABLE ... DROP COLUMN while one references the column.
// The constraint names are read from sys.default_constraints; the probe runs
// against the database the node names (USE prefix).
func (d sqlserverDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	stmts := []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QualifiedTable(dbName, tableName), d.Quote(colName))}
	if db == nil {
		return stmts, nil
	}
	useDb, _ := splitDbNode(dbName)
	rows, err := db.QueryContext(context.Background(), fmt.Sprintf("USE %s;\n%s", d.Quote(useDb), `
		SELECT dc.name
		FROM sys.default_constraints dc
		JOIN sys.columns c ON dc.parent_object_id = c.object_id AND dc.parent_column_id = c.column_id
		JOIN sys.tables t ON c.object_id = t.object_id
		WHERE t.name = @p1 AND c.name = @p2`), tableName, colName)
	if err != nil {
		return nil, fmt.Errorf("find default constraints: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		stmts = append([]string{fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s",
			d.QualifiedTable(dbName, tableName), d.Quote(name))}, stmts...)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stmts, nil
}

func (d sqlserverDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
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

// BuildDropIndex drops the PK via its constraint name; secondary indexes
// need the ON <table> tail T-SQL requires.
func (d sqlserverDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s",
			d.QualifiedTable(dbName, tableName), d.Quote(idxName)), nil
	}
	return fmt.Sprintf("DROP INDEX %s ON %s", d.Quote(idxName), d.QualifiedTable(dbName, tableName)), nil
}

// buildColumnSQL renders one ADD COLUMN clause.
func (d sqlserverDialect) buildColumnSQL(action, tableName string, col ColumnDef) string {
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
			parts = append(parts, fmt.Sprintf("DEFAULT '%s'", strings.ReplaceAll(col.DefaultVal, "'", "''")))
		} else {
			parts = append(parts, "DEFAULT ''")
		}
	case "auto":
		parts = append(parts, "IDENTITY(1,1)")
	}

	return fmt.Sprintf("ALTER TABLE %s %s %s", tableName, action, strings.Join(parts, " "))
}

// sqlserverCreateTableSQL builds a CREATE TABLE statement from INFORMATION_SCHEMA.
// schema is the TABLE_SCHEMA filter ("" = no filter, legacy flat listing).
func sqlserverCreateTableSQL(db execer, schema, tableName, quotedTable string) (string, error) {
	// go-mssqldb does not translate "?": placeholders must be @pN
	colWhere, colArgs := "WHERE TABLE_NAME = @p1", []any{tableName}
	if schema != "" {
		colWhere += " AND TABLE_SCHEMA = @p2"
		colArgs = append(colArgs, schema)
	}
	rows, err := db.QueryContext(context.Background(), `
		SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT,
		       CHARACTER_MAXIMUM_LENGTH, NUMERIC_PRECISION, NUMERIC_SCALE
		FROM INFORMATION_SCHEMA.COLUMNS
		`+colWhere+`
		ORDER BY ORDINAL_POSITION`, colArgs...)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("CREATE TABLE ")
	b.WriteString(quotedTable)
	b.WriteString(" (\n")
	first := true
	for rows.Next() {
		var name, dataType, isNullable string
		var colDefault sql.NullString
		var charMaxLen, numPrec, numScale sql.NullString
		if err := rows.Scan(&name, &dataType, &isNullable, &colDefault, &charMaxLen, &numPrec, &numScale); err != nil {
			return "", err
		}
		if !first {
			b.WriteString(",\n")
		}
		first = false
		b.WriteString("  [")
		b.WriteString(name)
		b.WriteString("] ")
		b.WriteString(sqlserverFormatType(dataType, charMaxLen.String, numPrec.String, numScale.String))
		if colDefault.Valid && colDefault.String != "" {
			b.WriteString(" DEFAULT ")
			b.WriteString(colDefault.String)
		}
		if strings.ToUpper(isNullable) == "NO" {
			b.WriteString(" NOT NULL")
		} else {
			b.WriteString(" NULL")
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	b.WriteString("\n)")
	return b.String(), nil
}

// sqlserverTableColumns returns column names and raw type tokens.
func sqlserverTableColumns(db execer, schema, tableName string) ([]string, []string, error) {
	// go-mssqldb does not translate "?": placeholders must be @pN
	colWhere, colArgs := "WHERE TABLE_NAME = @p1", []any{tableName}
	if schema != "" {
		colWhere += " AND TABLE_SCHEMA = @p2"
		colArgs = append(colArgs, schema)
	}
	rows, err := db.QueryContext(context.Background(), `
		SELECT COLUMN_NAME, DATA_TYPE
		FROM INFORMATION_SCHEMA.COLUMNS
		`+colWhere+`
		ORDER BY ORDINAL_POSITION`, colArgs...)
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
		types = append(types, strings.ToUpper(ty))
	}
	return names, types, rows.Err()
}

// dumpSqlserverValue renders a scanned cell as a T-SQL literal. Unicode text
// uses the N'..' prefix so nvarchar columns keep non-ASCII; varbinary becomes
// a bare 0x.. literal (T-SQL has no _binary keyword).
func dumpSqlserverValue(v any, typeToken string) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "0x" + hexLower(val)
	case string:
		return "N'" + strings.ReplaceAll(val, "'", "''") + "'"
	case bool:
		if val {
			return "1"
		}
		return "0"
	case time.Time:
		return "'" + val.Format("2006-01-02 15:04:05.999999") + "'"
	default:
		return scanToString(v)
	}
}

// ── Dump text assembly ─────────────────────────────────────────────────────

// DumpTableRef: the dump SELECT/INSERT qualify through QualifyTable — the
// schema arrives pre-qualified in the table name.
func (d sqlserverDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifyTable(tableName)
}

// BuildDumpStructure rebuilds the CREATE TABLE from INFORMATION_SCHEMA. The
// TABLE_SCHEMA filter is the schema (not the database) — the schema part of
// a pre-qualified table name; an empty filter covers legacy flat listings.
func (d sqlserverDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	dumpSchema, dumpTable := splitQualifiedName(tableName)
	quoted := d.QualifyTable(tableName)
	createSQL, err := sqlserverCreateTableSQL(db, dumpSchema, dumpTable, quoted)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(createSQL, ";") {
		createSQL += ";"
	}
	return "DROP TABLE IF EXISTS " + quoted + ";\n" + createSQL + "\n", nil
}

// BuildDumpColumns returns the column list with raw INFORMATION_SCHEMA type
// tokens.
func (d sqlserverDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	dumpSchema, dumpTable := splitQualifiedName(tableName)
	return sqlserverTableColumns(db, dumpSchema, dumpTable)
}

// BuildDumpValue renders Unicode text with the N'..' prefix and varbinary as
// a bare 0x.. literal (T-SQL has no _binary keyword).
func (d sqlserverDialect) BuildDumpValue(colType string, v any) string {
	return dumpSqlserverValue(v, colType)
}
