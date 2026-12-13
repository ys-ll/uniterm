package database

import (
	"fmt"
	"strings"
)

// dmDialect assembles SQL for DM (达梦) and DM-dialect JDBC plugins.
// Double-quoted identifiers, "?" placeholders, LIMIT/OFFSET paging. Tables
// stay unqualified: DM stores one database per instance (Oracle-like) and
// the tree's database level is the schema, resolved by PrepareExec.
type dmDialect struct{}

var dmDialectInstance dmDialect = dmDialect{}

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
