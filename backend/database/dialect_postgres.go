package database

import (
	"fmt"
	"strings"
)

// postgresDialect assembles SQL for the PostgreSQL family (postgres,
// kingbase, opengauss, greenplum, gbase8c, cockroachdb, yugabytedb, highgo,
// cloudberry, vastbase — and PostgreSQL-dialect JDBC plugins). Double-quoted
// identifiers, "$N" placeholders, LIMIT/OFFSET paging, schema-qualified
// tree names ("schema.table" arrives pre-qualified in tableName).
type postgresDialect struct{}

var postgresDialectInstance postgresDialect = postgresDialect{}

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
	}
}
