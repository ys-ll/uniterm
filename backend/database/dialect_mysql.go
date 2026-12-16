package database

import (
	"context"
	"fmt"
	"strings"
)

// mysqlDialect assembles SQL for the MySQL family (mysql, mariadb, tidb,
// oceanbase, doris, starrocks, gbase8a, greatsql, goldendb — and MySQL
// dialect JDBC plugins). Backtick identifiers, "?" placeholders,
// LIMIT/OFFSET paging. Tables stay unqualified: the family selects the
// database at connect time (DSN / setCatalog).
type mysqlDialect struct{}

var mysqlDialectInstance mysqlDialect = mysqlDialect{}

func init() { dialects["mysql"] = mysqlDialectInstance }

// qualified prefixes the table with its catalog when the caller browses one
// ("db"."tbl" — valid for same-catalog too, so native connections that pass
// their DSN database behave identically). A composite "db.schema" node name
// (metadata-driven trees over drivers that expose schemas, e.g. YashanDB
// mysql mode) qualifies with the schema instead — the connection is already
// pinned to the database via setCatalog.
func (d mysqlDialect) qualified(dbName, tableName string) string {
	if _, schema := splitQualifiedName(dbName); schema != "" {
		return d.Quote(schema) + "." + d.Quote(tableName)
	}
	if dbName != "" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d mysqlDialect) Name() string { return "mysql" }

func (d mysqlDialect) PingQuery() string { return "SELECT 1" }

func (d mysqlDialect) Placeholder(index int) string {
	return "?"
}

func (d mysqlDialect) PrepareConn(db execer, dbName string) error {
	if dbName == "" {
		return nil
	}
	use := dbName
	if _, schema := splitQualifiedName(dbName); schema != "" {
		// composite tree node: pin the schema, not the whole "db.schema" text
		use = schema
	}
	_, err := db.ExecContext(context.Background(), "USE "+d.Quote(use))
	return err
}

func (d mysqlDialect) Quote(name string) string {
	q, _ := SafeMyIdent(name)
	return q
}

func (d mysqlDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d mysqlDialect) QualifiedTable(dbName, tableName string) string {
	return d.qualified(dbName, tableName)
}

func (d mysqlDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifiedTable(dbName, tableName), limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", d.QualifiedTable(dbName, tableName), limit)
}

func (d mysqlDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d mysqlDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// MySQL's all-defaults insert keeps the empty column/value lists
		return fmt.Sprintf("INSERT INTO %s () VALUES ()", t), nil, nil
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

func (d mysqlDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d mysqlDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d mysqlDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"columnTypes": mysqlTypes,
		"intTypes":    mysqlIntTypes,
	}
}

// ── DDL text assembly ─────────────────────────────────────────────────────
// Statements are db-qualified so any connection can execute them; the
// provider still runs them on a dedicated USE-pinned connection.

func (d mysqlDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	q, err := SafeMyIdent(dbName)
	if err != nil {
		return nil, err
	}
	return []string{"CREATE DATABASE " + q}, nil
}

func (d mysqlDialect) BuildDropDatabase(dbName string) ([]string, error) {
	q, err := SafeMyIdent(dbName)
	if err != nil {
		return nil, err
	}
	return []string{"DROP DATABASE " + q}, nil
}

func (d mysqlDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INT AUTO_INCREMENT PRIMARY KEY)", d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable clones structure via CREATE TABLE ... LIKE and bulk-copies
// rows with INSERT ... SELECT, both native server-side statements.
func (d mysqlDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	src := d.QualifiedTable(dbName, tableName)
	dst := d.QualifiedTable(dbName, newTableName)
	return []string{
		"CREATE TABLE " + dst + " LIKE " + src,
		"INSERT INTO " + dst + " SELECT * FROM " + src,
	}
}

func (d mysqlDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d mysqlDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d mysqlDialect) BuildTruncateTable(dbName, tableName string) string {
	return "TRUNCATE TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d mysqlDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	return []string{d.buildColumnSQL("ADD COLUMN", d.QualifiedTable(dbName, tableName), col)}, nil
}

func (d mysqlDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	return []string{d.buildColumnSQL("MODIFY COLUMN", d.QualifiedTable(dbName, tableName), col)}, nil
}

func (d mysqlDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d mysqlDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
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

// BuildDropIndex drops a primary key via ALTER TABLE ... DROP PRIMARY KEY.
// AUTO_INCREMENT columns must be re-declared in the same ALTER first (MySQL
// refuses to drop the PK of an auto-increment column); assembly inspects the
// column types through the connection, mirroring the CRUD builders' right to
// introspect (oracle RAW columns).
func (d mysqlDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return d.buildDropPK(db, d.QualifiedTable(dbName, tableName), autoIncCols)
	}
	return fmt.Sprintf("DROP INDEX %s ON %s", d.Quote(idxName), d.QualifiedTable(dbName, tableName)), nil
}

// buildColumnSQL renders one ADD/MODIFY COLUMN clause. AUTO_INCREMENT,
// ON UPDATE CURRENT_TIMESTAMP, COMMENT and COLLATE ride the column
// definition, matching the family's ALTER TABLE grammar.
func (d mysqlDialect) buildColumnSQL(action, tableName string, col ColumnDef) string {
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
			def := strings.ReplaceAll(col.DefaultVal, "'", "''")
			parts = append(parts, fmt.Sprintf("DEFAULT '%s'", def))
		} else {
			parts = append(parts, "DEFAULT ''")
		}
	case "auto":
		parts = append(parts, "AUTO_INCREMENT")
	}

	if col.OnUpdate {
		parts = append(parts, "ON UPDATE CURRENT_TIMESTAMP")
	}

	if col.Comment != "" {
		parts = append(parts, fmt.Sprintf("COMMENT '%s'", strings.ReplaceAll(col.Comment, "'", "''")))
	}

	if col.Collation != "" {
		parts = append(parts, "COLLATE "+col.Collation)
	}

	return fmt.Sprintf("ALTER TABLE %s %s %s", tableName, action, strings.Join(parts, " "))
}

// buildDropPK handles AUTO_INCREMENT columns that must be modified before
// dropping PK.
func (d mysqlDialect) buildDropPK(db execer, tableName string, autoIncCols []string) (string, error) {
	if len(autoIncCols) > 0 {
		rows, err := db.QueryContext(context.Background(), fmt.Sprintf("SHOW FULL COLUMNS FROM %s", tableName))
		if err != nil {
			return "", fmt.Errorf("get columns for PK drop: %w", err)
		}
		defer rows.Close()

		cols, err := rows.Columns()
		if err != nil {
			return "", fmt.Errorf("get columns for PK drop: %w", err)
		}

		colTypes := make(map[string]string)
		for rows.Next() {
			values := make([]any, len(cols))
			valuePtrs := make([]any, len(cols))
			for i := range values {
				valuePtrs[i] = &values[i]
			}
			if err := rows.Scan(valuePtrs...); err != nil {
				return "", fmt.Errorf("scan columns for PK drop: %w", err)
			}
			row := make(map[string]string, len(cols))
			for i, col := range cols {
				row[col] = scanToString(values[i])
			}
			colTypes[row["Field"]] = row["Type"]
		}
		if err := rows.Err(); err != nil {
			return "", fmt.Errorf("iterate columns for PK drop: %w", err)
		}

		var modParts []string
		for _, c := range autoIncCols {
			ct, ok := colTypes[c]
			if !ok {
				ct = "INT"
			}
			modParts = append(modParts, fmt.Sprintf("MODIFY COLUMN %s %s NOT NULL", d.Quote(c), ct))
		}
		return fmt.Sprintf("ALTER TABLE %s %s, DROP PRIMARY KEY", tableName, strings.Join(modParts, ", ")), nil
	}
	return fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", tableName), nil
}

// BuildDropSchema drops the schema part of a composite "db.schema" node
// name; this family has no schema management — the facade surfaces the
// unsupported error.
func (d mysqlDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

var mysqlTypes = []string{
	"TINYINT", "TINYINT(4)",
	"SMALLINT", "SMALLINT(6)",
	"MEDIUMINT", "MEDIUMINT(9)",
	"INT", "INT(11)",
	"INTEGER", "INTEGER(11)",
	"BIGINT", "BIGINT(20)",
	"FLOAT", "FLOAT(10,2)",
	"DOUBLE", "DOUBLE(10,2)",
	"DECIMAL", "DECIMAL(10,2)",
	"CHAR", "CHAR(1)",
	"VARCHAR", "VARCHAR(255)",
	"TINYTEXT", "TEXT", "MEDIUMTEXT", "LONGTEXT",
	"BLOB", "TINYBLOB", "MEDIUMBLOB", "LONGBLOB",
	"DATE", "DATETIME", "TIMESTAMP", "TIME", "YEAR",
	"ENUM", "SET", "JSON", "BOOLEAN", "BOOL",
}

var mysqlIntTypes = []string{
	"INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT", "MEDIUMINT",
}

var mysqlBinaryTypes = map[string]bool{
	"BLOB": true, "TINYBLOB": true, "MEDIUMBLOB": true, "LONGBLOB": true,
	"BINARY": true, "VARBINARY": true,
}

// tableKind returns "TABLE" or "VIEW" for the given name by querying
// information_schema; defaults to TABLE on error. Scoped to the schema so a
// name shared across databases resolves to the right object.
func tableKind(db execer, dbName, tableName string) string {
	var t string
	err := db.QueryRowContext(context.Background(),
		"SELECT TABLE_TYPE FROM information_schema.tables WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? LIMIT 1", dbName, tableName).Scan(&t)
	if err == nil && strings.HasPrefix(t, "VIEW") {
		return "VIEW"
	}
	return "TABLE"
}

// showCreateStatement returns the CREATE TABLE/VIEW statement (without trailing ;)
// and the object kind ("TABLE" or "VIEW").
func showCreateStatement(db execer, dbName, tableName, quotedTable string) (string, string, error) {
	kind := tableKind(db, dbName, tableName)
	row := db.QueryRowContext(context.Background(), "SHOW CREATE "+kind+" "+quotedTable)
	if kind == "VIEW" {
		var name, createSQL, charset, collation string
		if err := row.Scan(&name, &createSQL, &charset, &collation); err != nil {
			return "", kind, err
		}
		return createSQL, kind, nil
	}
	var name, createSQL string
	if err := row.Scan(&name, &createSQL); err != nil {
		return "", kind, err
	}
	return createSQL, kind, nil
}

// tableColumns returns column names and their uppercased type tokens.
// TABLE_SCHEMA is filtered because information_schema is global — without it,
// a name shared across schemas mixes in foreign columns and the SELECT below
// fails with "Unknown column".
func tableColumns(db execer, dbName, tableName, quotedTable string) ([]string, []string, error) {
	rows, err := db.QueryContext(context.Background(),
		"SELECT COLUMN_NAME, DATA_TYPE FROM information_schema.columns WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION", dbName, tableName)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var names, types []string
	for rows.Next() {
		var n, ty string
		if err := rows.Scan(&n, &ty); err != nil {
			return nil, nil, err
		}
		names = append(names, n)
		types = append(types, strings.ToUpper(ty))
	}
	return names, types, rows.Err()
}

// dumpMysqlValue renders a scanned cell value into a SQL literal. Binary-typed
// columns are emitted as _binary 0x.. literals; everything else goes through
// quoteSQLValue.
func dumpMysqlValue(v any, typeToken string) string {
	if v == nil {
		return "NULL"
	}
	if mysqlBinaryTypes[typeToken] {
		if b, ok := v.([]byte); ok {
			return quoteSQLValue(b)
		}
	}
	return quoteSQLValue(v)
}

// DumpTableRef: tables stay unqualified in the dump text — the session is
// pinned to the database by PrepareConn.
func (d mysqlDialect) DumpTableRef(dbName, tableName string) string {
	return d.Quote(tableName)
}

// BuildDumpStructure returns the DROP guard plus the SHOW CREATE text.
func (d mysqlDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	quoted := d.Quote(tableName)
	createStmt, kind, err := showCreateStatement(db, dbName, tableName, quoted)
	if err != nil {
		return "", err
	}
	return "DROP " + kind + " IF EXISTS " + quoted + ";\n" + createStmt + ";\n", nil
}

// BuildDumpColumns returns the column list with uppercased type tokens.
func (d mysqlDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return tableColumns(db, dbName, tableName, d.Quote(tableName))
}

// BuildDumpValue renders binary-typed columns as _binary 0x.. literals.
func (d mysqlDialect) BuildDumpValue(colType string, v any) string {
	return dumpMysqlValue(v, colType)
}
