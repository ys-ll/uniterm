package database

import (
	"fmt"
	"sort"
	"strings"
)

// sqliteDialect is the SQL-assembly family shared by sqlite (and rqlite,
// plus SQLite-dialect JDBC plugins). Identifiers use double quotes; paging
// is LIMIT/OFFSET; placeholders are "?". Catalog qualification applies when
// the caller browses a non-main catalog ("main" stays unqualified so native
// sqlite connections keep their proven SQL shape).
type sqliteDialect struct{}

var sqliteDialectInstance sqliteDialect = sqliteDialect{}

func (d sqliteDialect) Name() string { return "sqlite" }

func (d sqliteDialect) PingQuery() string { return "SELECT 1" }

func (d sqliteDialect) Placeholder(index int) string {
	return "?"
}

func (d sqliteDialect) PrepareConn(db execer, dbName string) error {
	return nil
}

func (d sqliteDialect) Quote(name string) string {
	q, _ := SafePgIdent(name)
	return q
}

func (d sqliteDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d sqliteDialect) QualifiedTable(dbName, tableName string) string {
	return d.qualified(dbName, tableName)
}

// qualified quotes "catalog.table" when the catalog is not the native
// "main" (rqlite-style multi-catalog engines).
func (d sqliteDialect) qualified(dbName, tableName string) string {
	if dbName != "" && dbName != "main" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d sqliteDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	t := d.QualifiedTable(dbName, tableName)
	if offset > 0 {
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", t, limit, offset)
	}
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d", t, limit)
}

func (d sqliteDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", d.QualifiedTable(dbName, tableName), limit, offset)
}

func (d sqliteDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	t := d.QualifiedTable(dbName, tableName)
	if len(values) == 0 {
		// every column relies on its default (e.g. a lone rowid PK row)
		return fmt.Sprintf("INSERT INTO %s DEFAULT VALUES", t), nil, nil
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

func (d sqliteDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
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

func (d sqliteDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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

func (d sqliteDialect) BuildCreateTable(tableName string) (string, error) {
	return fmt.Sprintf("CREATE TABLE %s (id INTEGER PRIMARY KEY AUTOINCREMENT)", d.Quote(tableName)), nil
}

func (d sqliteDialect) BuildDropTable(tableName string) string {
	return fmt.Sprintf("DROP TABLE %s", d.Quote(tableName))
}

func (d sqliteDialect) BuildDropView(viewName string) string {
	return fmt.Sprintf("DROP VIEW %s", d.Quote(viewName))
}

func (d sqliteDialect) BuildTruncateTable(tableName string) string {
	return fmt.Sprintf("DELETE FROM %s", d.Quote(tableName))
}

func (d sqliteDialect) BuildCreateDatabase(dbName string) (string, error) {
	return "", fmt.Errorf("sqlite does not support CREATE DATABASE")
}

func (d sqliteDialect) BuildDropDatabase(dbName string) (string, error) {
	return "", fmt.Errorf("sqlite does not support DROP DATABASE")
}

func (d sqliteDialect) BuildAddColumn(tableName string, col ColumnDef) (string, error) {
	if col.DefaultType == "auto" {
		return "", fmt.Errorf("sqlite only supports AUTOINCREMENT on INTEGER PRIMARY KEY columns at table creation time; use CREATE TABLE instead")
	}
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
			parts = append(parts, "DEFAULT "+col.DefaultVal)
		} else {
			parts = append(parts, "DEFAULT ''")
		}
	}
	return fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", d.Quote(tableName), strings.Join(parts, " ")), nil
}

func (d sqliteDialect) BuildModifyColumn(tableName string, col ColumnDef) (string, error) {
	return "", fmt.Errorf("sqlite does not support MODIFY COLUMN; rebuild the table instead")
}

func (d sqliteDialect) BuildDropColumn(tableName, colName string) string {
	return fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", d.Quote(tableName), d.Quote(colName))
}

func (d sqliteDialect) BuildAddIndex(tableName string, idx IndexDef) (string, error) {
	if idx.IsPrimary {
		return "", fmt.Errorf("sqlite does not support adding PRIMARY KEY after table creation")
	}
	uniqueStr := ""
	if idx.Unique {
		uniqueStr = "UNIQUE "
	}
	cols := make([]string, len(idx.Columns))
	for i, c := range idx.Columns {
		cols[i] = d.Quote(c)
	}
	return fmt.Sprintf("CREATE %sINDEX %s ON %s (%s)", uniqueStr, d.Quote(idx.Name), d.Quote(tableName), strings.Join(cols, ", ")), nil
}

func (d sqliteDialect) BuildDropIndex(tableName, idxName string, isPrimary bool, autoIncCols []string) (string, error) {
	if isPrimary {
		return "", fmt.Errorf("sqlite does not support dropping PRIMARY KEY")
	}
	return fmt.Sprintf("DROP INDEX %s", d.Quote(idxName)), nil
}

func (d sqliteDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsOnUpdate":       false,
		"supportsCollation":      false,
		"supportsComment":        false,
		"supportsModifyColumn":   false,
		"supportsPrimaryKey":     false,
		"supportsCreateDatabase": false,
		"columnTypes":            sqliteTypes,
		"intTypes":               sqliteIntTypes,
	}
}

// sortedStringSlice is a deterministic-ordering helper shared by builders.
func sortedStringSlice(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
