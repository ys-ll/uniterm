package database

import (
	"context"
	"fmt"
	"strings"
)

// sqlserverDialect assembles SQL for SQL Server (and SQL-Server-dialect
// JDBC plugins). Bracket identifiers, "@pN" placeholders, ROW_NUMBER
// wrapped paging (OFFSET/FETCH broke SQL Server 2008), schema-qualified
// tree names.
type sqlserverDialect struct{}

var sqlserverDialectInstance sqlserverDialect = sqlserverDialect{}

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
