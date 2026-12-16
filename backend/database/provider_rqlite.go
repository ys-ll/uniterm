package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	_ "github.com/rqlite/gorqlite/stdlib"
)

type rqliteProvider struct{}

func init() {
	Register("rqlite", &rqliteProvider{})
}

func (p *rqliteProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	addr := host
	if port > 0 {
		addr = fmt.Sprintf("%s:%d", host, port)
	}
	u := &url.URL{Scheme: "http", Host: addr}
	if user != "" || password != "" {
		u.User = url.UserPassword(user, password)
	}
	if len(extraParams) > 0 {
		q := u.Query()
		for k, v := range extraParams {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func (p *rqliteProvider) Dialect() Dialect {
	// same SQL-generation family as sqlite (sqlite_master / PRAGMA)
	return sqliteDialectInstance
}

func (p *rqliteProvider) DriverName() string {
	return "rqlite"
}

// ── Schema discovery ──

func (p *rqliteProvider) GetDatabases(db *sql.DB) ([]string, error) {
	return []string{"main"}, nil
}

func (p *rqliteProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	results, err := queryStrings(db, "SELECT name, type FROM sqlite_master WHERE type IN ('table', 'view')")
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		name := row["name"]
		if name == "sqlite_sequence" {
			continue
		}
		tp := strings.ToLower(row["type"])
		infos = append(infos, TableInfo{Name: name, Type: tp})
	}
	return infos, nil
}

func (p *rqliteProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	base := `FROM sqlite_master WHERE type IN ('table', 'view') AND name != 'sqlite_sequence'`
	if query != "" {
		base += ` AND name LIKE ?`
	}
	var countArgs []any
	if query != "" {
		countArgs = append(countArgs, "%"+query+"%")
	}
	countRows, err := queryStrings(db, "SELECT COUNT(*) AS n "+base, countArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("count tables: %w", err)
	}
	total := 0
	if len(countRows) > 0 {
		total, _ = strconv.Atoi(countRows[0]["n"])
	}
	pageArgs := []any{}
	if query != "" {
		pageArgs = append(pageArgs, "%"+query+"%")
	}
	pageArgs = append(pageArgs, limit, offset)
	results, err := queryStrings(db,
		"SELECT name, type "+base+" ORDER BY name LIMIT ? OFFSET ?", pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("get tables page: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := strings.ToLower(row["type"])
		infos = append(infos, TableInfo{Name: row["name"], Type: tp})
	}
	return infos, total, nil
}

func (p *rqliteProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	q := p.Dialect().Quote
	colRows, err := queryStrings(db, fmt.Sprintf("PRAGMA table_info(%s)", q(tableName)))
	if err != nil {
		return nil, fmt.Errorf("get columns: %w", err)
	}

	columns := make([]ColumnInfo, 0, len(colRows))
	for _, row := range colRows {
		nullable := row["notnull"] == "0"
		isPrimary := row["pk"] != "" && row["pk"] != "0"
		defVal := row["dflt_value"]
		defaultType := "none"
		if defVal == "" && nullable {
			defaultType = "null"
			defVal = "NULL"
		} else if defVal == "NULL" {
			defaultType = "null"
		} else if defVal != "" {
			defaultType = "value"
		}
		columns = append(columns, ColumnInfo{
			Name:        row["name"],
			Type:        row["type"],
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
			IsPrimary:   isPrimary,
		})
	}

	// Detect AUTOINCREMENT by checking sqlite_sequence
	seqRows, err := queryStrings(db, "SELECT name FROM sqlite_sequence WHERE name = ?", tableName)
	if err == nil && len(seqRows) > 0 {
		for i := range columns {
			if columns[i].IsPrimary && strings.Contains(strings.ToUpper(columns[i].Type), "INT") {
				columns[i].DefaultType = "auto"
			}
		}
	}

	idxRows, err := queryStrings(db, fmt.Sprintf("PRAGMA index_list(%s)", q(tableName)))
	if err != nil {
		return nil, fmt.Errorf("get indexes: %w", err)
	}

	indexes := make([]IndexInfo, 0)
	for _, idx := range idxRows {
		info := IndexInfo{
			Name:   idx["name"],
			Unique: idx["unique"] == "1",
		}
		colRows, err := queryStrings(db, fmt.Sprintf("PRAGMA index_info(%s)", q(idx["name"])))
		if err == nil {
			for _, c := range colRows {
				info.Columns = append(info.Columns, c["name"])
			}
		}
		indexes = append(indexes, info)
	}

	return &SchemaResult{Columns: columns, Indexes: indexes}, nil
}

// QualifyTable matches Quote: tables never arrive schema-qualified in this
// dialect (the schema-grouped tree encoding is SQL Server-specific).

// GetSchemas: this dialect has no inner-schema concept (or, for Oracle,
// the tree node itself is the schema), so the tree stays single-level.
func (p *rqliteProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	return nil, nil
}

// ── DDL hooks ──

// ReplayTableCopy implements the scriptTableCopier hook: rqlite has no
// native clone statement, so the DumpTable output (structure + INSERTs) is
// replayed with the destination name substituted for the source.
func (p *rqliteProvider) ReplayTableCopy(db *sql.DB, dbName, tableName, newTableName string) error {
	dump, err := DumpTable(p, db, dbName, tableName, DumpOptions{Structure: true, Data: true})
	if err != nil {
		return err
	}
	stmts := SplitScript(dump)
	ctx := context.Background()
	for _, st := range stmts {
		// Skip the DROP guard emitted by DumpTable — the destination must be
		// created fresh or fail loudly if it already exists.
		if strings.HasPrefix(strings.ToUpper(st.SQL), "DROP ") {
			continue
		}
		// The CREATE and INSERT statements reference the source table name;
		// rename the first occurrence (CREATE "...name") and the INSERT target.
		sqlStr := renameLeadingTableRef(st.SQL, tableName, newTableName)
		if _, err := db.ExecContext(ctx, sqlStr); err != nil {
			return err
		}
	}
	return nil
}

// renameLeadingTableRef rewrites the quoted source table name that follows
// the leading CREATE TABLE / INSERT INTO keyword of a dump statement.
func renameLeadingTableRef(stmt, oldName, newName string) string {
	q := strings.Index(stmt, `"`)
	if q >= 0 {
		quotedOld := `"` + oldName + `"`
		if strings.Contains(stmt, quotedOld) {
			return strings.Replace(stmt, quotedOld, `"`+newName+`"`, 1)
		}
	}
	return stmt
}
