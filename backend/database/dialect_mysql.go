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
