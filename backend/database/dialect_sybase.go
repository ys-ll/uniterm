package database

import (
	"context"
	"fmt"
	"strings"
)

// sybaseDialect assembles SQL for SAP Adaptive Server Enterprise (Sybase ASE,
// jConnect / jTDS JDBC plugins). Double-quoted identifiers, "?" placeholders,
// TOP / START AT paging, SELECT 1 liveness, "schema"."table" qualification
// with the session pinned to the tree's database via USE.
//
// Paging uses ASE's row-limitation clauses — "SELECT TOP n * FROM t" and
// "SELECT TOP n START AT m * FROM t" (m is 1-based, ASE 16.0+). ASE has
// neither OFFSET/FETCH nor ROW_NUMBER(), so no window-wrap paging is possible.
// Index names and TRUNCATE targets use bracket delimiters: ASE does not honor
// QUOTED_IDENTIFIER for CREATE/DROP INDEX and rejects a quoted owner before a
// dotted TRUNCATE target.
type sybaseDialect struct{}

var sybaseDialectInstance sybaseDialect = sybaseDialect{}

func init() { dialects["sybase"] = sybaseDialectInstance }

func (d sybaseDialect) Name() string { return "sybase" }

func (d sybaseDialect) PingQuery() string { return "SELECT 1" }

func (d sybaseDialect) Placeholder(index int) string { return "?" }

// PrepareConn turns QUOTED_IDENTIFIER on explicitly — older ASE servers
// default it off, which would turn every double-quoted identifier into a
// string literal — then pins the session to the tree node's database.
func (d sybaseDialect) PrepareConn(db execer, dbName string) error {
	if _, err := db.ExecContext(context.Background(), "SET QUOTED_IDENTIFIER ON"); err != nil {
		return err
	}
	if dbName == "" {
		return nil
	}
	// Composite "db.schema" node names carry a schema qualifier that USE
	// cannot express; switch the database part only.
	useDb, _ := splitDbNode(dbName)
	if useDb == "" {
		return nil
	}
	_, err := db.ExecContext(context.Background(), "USE "+d.Quote(useDb))
	return err
}

func (d sybaseDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// bracketIdent delimits an identifier with brackets — ASE parses quoted
// index names literally (quotes end up in the name) and rejects quoted owners
// in TRUNCATE, while bracket delimiters work in both positions.
func bracketIdent(name string) string {
	return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
}

func (d sybaseDialect) QualifyTable(name string) string {
	schema, table := splitQualifiedName(name)
	if schema == "" {
		return d.Quote(table)
	}
	return d.Quote(schema) + "." + d.Quote(table)
}

func (d sybaseDialect) QualifiedTable(dbName, tableName string) string {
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

func (d sybaseDialect) pagedSelect(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		// START AT is 1-based
		return fmt.Sprintf("SELECT TOP %d START AT %d * FROM %s", limit, offset+1, q)
	}
	return fmt.Sprintf("SELECT TOP %d * FROM %s", limit, q)
}

func (d sybaseDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	return d.pagedSelect(dbName, tableName, limit, offset)
}

func (d sybaseDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return d.pagedSelect(dbName, tableName, limit, offset)
}

func (d sybaseDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// every column relies on its default (e.g. a lone IDENTITY PK row);
		// ASE rejects the ANSI DEFAULT VALUES form but accepts an empty list
		return fmt.Sprintf("INSERT INTO %s VALUES ()", t), nil, nil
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

func (d sybaseDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d sybaseDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d sybaseDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsOnUpdate":           false,
		"supportsCollation":          true,
		"supportsComment":            false,
		"supportsModifyColumn":       true,
		"autoIncrementForcesNotNull": true,
		"columnTypes":                sybaseTypes,
		"intTypes":                   sybaseIntTypes,
		"supportsSchemas":            true,
		"defaultSchema":              "dbo",
		"undroppableSchemas":         []string{"dbo"},
		"systemNamespaces": []string{
			"master", "model", "tempdb", "sybsystemdb", "sybsystemprocs",
			"sybsecurity", "sybsysdb", "sybpcidb",
		},
	}
}

var sybaseTypes = []string{
	"BIT", "TINYINT", "SMALLINT", "INT", "INTEGER", "BIGINT",
	"NUMERIC(10,2)", "DECIMAL(10,2)", "SMALLMONEY", "MONEY",
	"REAL", "FLOAT", "DOUBLE PRECISION",
	"CHAR(10)", "VARCHAR(255)", "NCHAR(10)", "NVARCHAR(255)",
	"UNICHAR(10)", "UNIVARCHAR(255)", "TEXT", "SYSNAME",
	"BINARY(16)", "VARBINARY(255)", "IMAGE",
	"DATE", "TIME", "DATETIME", "SMALLDATETIME", "BIGDATETIME",
}

var sybaseIntTypes = []string{
	"TINYINT", "SMALLINT", "INT", "INTEGER", "BIGINT",
}

// ── DDL text assembly ─────────────────────────────────────────────────────

// BuildCreateDatabase creates the database named by a "db" or "db.schema"
// node. ASE 15.7 has no CREATE SCHEMA DDL (schema owners are database users
// managed with sp_adduser), so every new database carries only the built-in
// dbo user: an omitted schema or "dbo" is accepted, any other schema is
// rejected before the database is created.
func (d sybaseDialect) BuildCreateDatabase(dbName string) ([]string, error) {
	useDb, schema := splitDbNode(dbName)
	if schema != "" && !strings.EqualFold(schema, "dbo") {
		return nil, fmt.Errorf("%s does not support creating schemas via SQL; create database users outside uniTerm", d.Name())
	}
	return []string{"CREATE DATABASE " + d.Quote(useDb)}, nil
}

// BuildDropDatabase drops the database part of the node name; the tree hands
// out composite "db.schema" names but a database drops by bare name.
func (d sybaseDialect) BuildDropDatabase(dbName string) ([]string, error) {
	useDb, _ := splitDbNode(dbName)
	return []string{"DROP DATABASE " + d.Quote(useDb)}, nil
}

// BuildDropSchema: ASE has no DROP SCHEMA DDL — schemas are database users
// and are dropped outside uniTerm, so the facade surfaces the refusal.
func (d sybaseDialect) BuildDropSchema(dbName string) (string, error) {
	return "", fmt.Errorf("%s does not support schema management", d.Name())
}

func (d sybaseDialect) BuildCreateTable(dbName, tableName string) string {
	return fmt.Sprintf("CREATE TABLE %s (id INT IDENTITY PRIMARY KEY)", d.QualifiedTable(dbName, tableName))
}

// BuildCopyTable clones structure and data via SELECT INTO (no indexes or
// constraints); the clone lands in the same schema node the source lives in.
func (d sybaseDialect) BuildCopyTable(dbName, tableName, newTableName string) []string {
	return []string{fmt.Sprintf("SELECT * INTO %s FROM %s",
		d.QualifiedTable(dbName, newTableName), d.QualifiedTable(dbName, tableName))}
}

func (d sybaseDialect) BuildDropTable(dbName, tableName string) string {
	return "DROP TABLE " + d.QualifiedTable(dbName, tableName)
}

func (d sybaseDialect) BuildDropView(dbName, viewName string) string {
	return "DROP VIEW " + d.QualifiedTable(dbName, viewName)
}

func (d sybaseDialect) BuildTruncateTable(dbName, tableName string) string {
	schema, table := splitQualifiedName(tableName)
	if schema == "" {
		_, schema = splitDbNode(dbName)
	}
	if schema == "" {
		return "TRUNCATE TABLE " + bracketIdent(table)
	}
	return "TRUNCATE TABLE " + bracketIdent(schema) + "." + bracketIdent(table)
}

// BuildAddColumn renders the column definition inline. ASE's ADD grammar
// orders the column constraints as [DEFAULT expr] [NULL | NOT NULL]; an
// IDENTITY column takes IDENTITY alone (it is implicitly NOT NULL and cannot
// be nullable or carry a default).
func (d sybaseDialect) BuildAddColumn(dbName, tableName string, col ColumnDef) ([]string, error) {
	parts := []string{d.Quote(col.Name), col.Type}
	if col.DefaultType == "auto" {
		parts = append(parts, "IDENTITY")
		return []string{fmt.Sprintf("ALTER TABLE %s ADD %s",
			d.QualifiedTable(dbName, tableName), strings.Join(parts, " "))}, nil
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
	if col.Nullable {
		parts = append(parts, "NULL")
	} else {
		parts = append(parts, "NOT NULL")
	}
	return []string{fmt.Sprintf("ALTER TABLE %s ADD %s",
		d.QualifiedTable(dbName, tableName), strings.Join(parts, " "))}, nil
}

// BuildModifyColumn uses ASE's ALTER TABLE ... MODIFY column verb.
func (d sybaseDialect) BuildModifyColumn(db execer, dbName, tableName string, col ColumnDef) ([]string, error) {
	null := "NOT NULL"
	if col.Nullable {
		null = "NULL"
	}
	return []string{fmt.Sprintf("ALTER TABLE %s MODIFY %s %s %s",
		d.QualifiedTable(dbName, tableName), d.Quote(col.Name), col.Type, null)}, nil
}

// BuildDropColumn uses ASE's bare DROP column verb — the COLUMN keyword is
// not part of ALTER TABLE ... DROP in Adaptive Server.
func (d sybaseDialect) BuildDropColumn(db execer, dbName, tableName, colName string) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s DROP %s",
		d.QualifiedTable(dbName, tableName), d.Quote(colName))}, nil
}

func (d sybaseDialect) BuildAddIndex(dbName, tableName string, idx IndexDef) (string, error) {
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
	return fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", unique, bracketIdent(idx.Name), t, strings.Join(cols, ", ")), nil
}

// BuildDropIndex drops the PK by its constraint name; ASE qualifies dropped
// indexes as table.index (the session is pinned by USE and the owner prefix is
// rejected as a database prefix), with bracket delimiters for both names.
func (d sybaseDialect) BuildDropIndex(db execer, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s",
			d.QualifiedTable(dbName, tableName), d.Quote(idxName)), nil
	}
	_, table := splitQualifiedName(tableName)
	return fmt.Sprintf("DROP INDEX %s.%s", bracketIdent(table), bracketIdent(idxName)), nil
}

// ── Dump text assembly ─────────────────────────────────────────────────────

func (d sybaseDialect) DumpTableRef(dbName, tableName string) string {
	return d.QualifiedTable(dbName, tableName)
}

// BuildDumpStructure returns no DDL: ASE has no SHOW CREATE TABLE and no
// catalog-stored DDL text, so the dump carries data only.
func (d sybaseDialect) BuildDumpStructure(db execer, dbName, tableName string) (string, error) {
	return "", nil
}

func (d sybaseDialect) BuildDumpColumns(db execer, dbName, tableName string) ([]string, []string, error) {
	return dumpColumnsFromEmptySelect(db, d.DumpTableRef(dbName, tableName))
}

func (d sybaseDialect) BuildDumpValue(colType string, v any) string {
	return genericDumpValue(v)
}
