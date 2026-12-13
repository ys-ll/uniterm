package database

import (
	"context"
	"fmt"
	"strings"
)

// oracleDialect assembles SQL for Oracle (and Oracle-dialect JDBC plugins
// such as YashanDB in yashan mode). Double-quoted identifiers, ":N"
// placeholders, ROWNUM wrapped paging (OFFSET/FETCH NEXT is 12c+ and fails
// with ORA-00933 on 11g). Tables stay unqualified: the login user is the
// default schema.
type oracleDialect struct{}

var oracleDialectInstance oracleDialect = oracleDialect{}

func (d oracleDialect) Name() string { return "oracle" }

func (d oracleDialect) PingQuery() string { return "SELECT 1 FROM DUAL" }

func (d oracleDialect) Placeholder(index int) string {
	// native godror/go-ora want ":N"; JDBC plugins translate to "?" in the bridge
	return fmt.Sprintf(":%d", index)
}

func (d oracleDialect) PrepareConn(db execer, dbName string) error {
	if dbName == "" {
		return nil
	}
	// dbName holds the connection's service name (e.g. FREEPDB1), which is
	// not necessarily a schema. Only switch CURRENT_SCHEMA when the name
	// really exists as a user; otherwise keep the session on the login
	// user's default schema instead of failing every query with ORA-01435.
	rows, err := db.QueryContext(context.Background(),
		"SELECT COUNT(*) FROM all_users WHERE username = :1", strings.ToUpper(dbName))
	if err != nil {
		return nil // introspection failure: keep the default schema
	}
	defer rows.Close()
	if rows.Next() {
		var n int
		if rows.Scan(&n) == nil && n == 0 {
			return nil
		}
	}
	_, err = db.ExecContext(context.Background(),
		fmt.Sprintf("ALTER SESSION SET CURRENT_SCHEMA = %s", d.Quote(dbName)))
	return err
}

func (d oracleDialect) Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (d oracleDialect) QualifyTable(name string) string {
	return d.Quote(name)
}

func (d oracleDialect) DefaultTableQuery(dbName, tableName string, limit, offset int) string {
	// ROWNUM wrapping instead of OFFSET ... FETCH NEXT: the latter is 12c+
	// syntax and fails with ORA-00933 on 11g.
	return oraclePagingWrap(fmt.Sprintf("SELECT * FROM %s", d.Quote(tableName)), offset, limit)
}

func (d oracleDialect) QualifiedTable(dbName, tableName string) string {
	if dbName != "" {
		return d.Quote(dbName) + "." + d.Quote(tableName)
	}
	return d.Quote(tableName)
}

func (d oracleDialect) PagedTableQuery(dbName, tableName string, limit, offset int) string {
	last := offset + limit
	return fmt.Sprintf("SELECT * FROM (SELECT t.*, ROWNUM rn FROM %s t WHERE ROWNUM <= %d) WHERE rn > %d", d.Quote(tableName), last, offset)
}

// rawColumns maps RAW-typed columns (16-byte → GUID display) so row edits
// bind bytes back; a lookup without a schema hint returns nil.
func (d oracleDialect) rawColumns(db execer, dbName, tableName string) map[string]bool {
	if dbName == "" {
		return nil
	}
	rows, err := db.QueryContext(context.Background(),
		`SELECT COLUMN_NAME, DATA_LENGTH FROM ALL_TAB_COLUMNS
			WHERE OWNER = :1 AND TABLE_NAME = :2 AND DATA_TYPE = 'RAW'`, dbName, tableName)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var col, length string
		if rows.Scan(&col, &length) == nil {
			out[col] = strings.TrimSpace(length) == "16"
		}
	}
	return out
}

func (d oracleDialect) applyRaw(raw map[string]bool, values map[string]any) map[string]any {
	if len(raw) == 0 || len(values) == 0 {
		return values
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		if guid, ok := raw[k]; ok && v != nil {
			v = bytesFromDisplay(v, guid)
		}
		out[k] = v
	}
	return out
}

func (d oracleDialect) BuildInsert(db execer, dbName, tableName string, values map[string]any) (string, []any, error) {
	values = d.applyRaw(d.rawColumns(db, dbName, tableName), values)
	if len(values) == 0 {
		// Oracle has no all-defaults insert form
		return "", nil, fmt.Errorf("no column values provided for INSERT")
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
		d.Quote(tableName), strings.Join(quotedCols, ", "), strings.Join(placeholders, ", "))
	return sql, args, nil
}

func (d oracleDialect) BuildUpdate(db execer, dbName, tableName string, set, where map[string]any) (string, []any, error) {
	raw := d.rawColumns(db, dbName, tableName)
	set, where = d.applyRaw(raw, set), d.applyRaw(raw, where)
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
	sql := fmt.Sprintf("UPDATE %s SET %s", d.Quote(tableName), strings.Join(setParts, ", "))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d oracleDialect) BuildDelete(db execer, dbName, tableName string, where map[string]any) (string, []any, error) {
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
	sql := fmt.Sprintf("DELETE FROM %s", d.Quote(tableName))
	if len(whereParts) > 0 {
		sql += " WHERE " + strings.Join(whereParts, " AND ")
	}
	return sql, args, nil
}

func (d oracleDialect) GetCapabilities() DBCapabilities {
	return DBCapabilities{
		"supportsAutoIncrement":      false,
		"supportsOnUpdate":           false,
		"supportsCollation":          false,
		"supportsCreateDatabase":     false,
		"autoIncrementForcesNotNull": false,
		"columnTypes":                oracleTypes,
		"intTypes":                   oracleIntTypes,
	}
}
