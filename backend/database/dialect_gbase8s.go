package database

import (
	"fmt"
	"strings"
)

// gbase8sDialect assembles SQL for GBase 8s (and GBase-8s-dialect JDBC
// plugins). Double-quoted identifiers, "?" placeholders, Informix SKIP/FIRST
// paging (LIMIT/OFFSET is not universal across GBase 8s server builds), and
// "db:tbl" catalog qualification — Informix sessions cannot switch databases
// mid-connection, so every statement aimed at a tree node's database carries
// the prefix.
type gbase8sDialect struct{}

var gbase8sDialectInstance gbase8sDialect = gbase8sDialect{}

func (d gbase8sDialect) Name() string { return "gbase8s" }

func (d gbase8sDialect) PingQuery() string { return "SELECT TABID FROM SYSTABLES WHERE TABID=1" }

func (d gbase8sDialect) Placeholder(index int) string {
	return "?"
}

func (d gbase8sDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d gbase8sDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (d gbase8sDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d gbase8sDialect) QualifiedTable(dbName, tableName string) string {
	return d.qualified(dbName, tableName)
}

func (d gbase8sDialect) qualified(dbName, object string) string {
	if dbName == "" {
		return d.Quote(object)
	}
	return d.Quote(dbName) + ":" + d.Quote(object)
}

// QualifyDb exposes the Informix-style "db:tbl" prefix (provider helpers call it).
func (d gbase8sDialect) QualifyDb(dbName, object string) string {
	return d.qualified(dbName, object)
}

func (d gbase8sDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	return d.PagedTableQuery(dbName, tableName, limit, offset)
}

func (d gbase8sDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	q := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT SKIP %d FIRST %d * FROM %s", offset, limit, q)
	}
	return fmt.Sprintf("SELECT FIRST %d * FROM %s", limit, q)
}

func (d gbase8sDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	if len(values) == 0 {
		// GBase 8s has no all-defaults insert form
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

func (d gbase8sDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d gbase8sDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d gbase8sDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      true,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsCreateDatabase":     true,
		"autoIncrementForcesNotNull": true,
		"columnTypes":                gbase8sColumnTypes,
		"intTypes":                   gbase8sIntTypes,
	}
}
