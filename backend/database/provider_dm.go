package database

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	// Pure-Go database/sql driver for DM8 (registers as "dm"). Third-party
	// reimplementation of the DM wire protocol, pinned to our GitHub mirror.
	// Imported non-blank for the *dm.DmClob scan fallback in DumpTable.
	dm "github.com/ys-ll/dm"
)

type dmProvider struct{}

func init() {
	Register("dm", &dmProvider{})
}

// dmSystemSchemas lists the DM-maintained schemas that hold no user tables,
// kept out of the schema tree (mirrors the Oracle provider's systemSchemas).
var dmSystemSchemas = []string{"SYS", "SYSSSO", "SYSAUDITOR", "CTISYS", "OUTLN"}

func (p *dmProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	if port <= 0 {
		port = 5236
	}
	u := &url.URL{
		Scheme: "dm",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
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

func (p *dmProvider) Dialect() Dialect {
	return dmDialectInstance
}

func (p *dmProvider) DriverName() string {
	return "dm"
}

// PrepareExec switches the session schema so unqualified table names in user
// SQL resolve against the selected tree node. DM stores one database per
// instance (Oracle-like); the tree's database level is the schema/user.

// ── Row-level CRUD ──

// ── Capabilities ──

// ── Schema discovery ──

func (p *dmProvider) GetDatabases(db *sql.DB) ([]string, error) {
	results, err := queryStrings(db, "SELECT USER AS SCHEMA_NAME FROM DUAL")
	if err != nil {
		return nil, err
	}
	current := ""
	if len(results) > 0 {
		current = results[0]["SCHEMA_NAME"]
	}

	excluded := "'" + strings.Join(dmSystemSchemas, `', '`) + "'"
	owners, err := queryStrings(db, fmt.Sprintf(`SELECT DISTINCT owner FROM all_objects
		WHERE object_type IN ('TABLE', 'VIEW')
		  AND owner NOT IN (%s)
		ORDER BY owner`, excluded))
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}

	// Keep the current schema first: resolveSchema falls back to the first
	// entry and the tree panel pins it to the top.
	schemas := make([]string, 0, len(owners)+1)
	if current != "" {
		schemas = append(schemas, current)
	}
	for _, row := range owners {
		if o := row["OWNER"]; o != "" && !strings.EqualFold(o, current) {
			schemas = append(schemas, o)
		}
	}
	return schemas, nil
}

// GetSchemas: DM has no inner-schema concept (the tree node itself is the
// schema), so the tree stays single-level.
func (p *dmProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	return nil, nil
}

func (p *dmProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	owner, err := p.resolveSchema(db, dbName)
	if err != nil {
		return nil, err
	}
	results, err := queryStrings(db, `
		SELECT o.object_name, o.object_type, NVL(c.comments, '') AS comments
		FROM all_objects o
		LEFT JOIN all_tab_comments c
		  ON c.owner = o.owner AND c.table_name = o.object_name
		WHERE o.owner = ?
		  AND o.object_type IN ('TABLE', 'VIEW')
		  AND o.object_name NOT LIKE 'BIN$%'
		  AND o.object_name NOT LIKE '##%'
		ORDER BY o.object_name`, strings.ToUpper(owner))
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}
	return dmTableInfos(results), nil
}

// GetTablePage returns one sorted page of tables plus the total count. A
// non-empty query filters by name case-insensitively (LIKE %q%); paging uses
// DM's MySQL-style LIMIT/OFFSET.
func (p *dmProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	owner, err := p.resolveSchema(db, dbName)
	if err != nil {
		return nil, 0, err
	}
	owner = strings.ToUpper(owner)

	where := `o.owner = ? AND o.object_type IN ('TABLE', 'VIEW') AND o.object_name NOT LIKE 'BIN$%' AND o.object_name NOT LIKE '##%'`
	countArgs := []any{owner}
	pageArgs := []any{owner}
	if query != "" {
		where += ` AND UPPER(o.object_name) LIKE ?`
		pattern := "%" + strings.ToUpper(query) + "%"
		countArgs = append(countArgs, pattern)
		pageArgs = append(pageArgs, pattern)
	}

	countRows, err := queryStrings(db, `
		SELECT COUNT(*) AS n
		FROM all_objects o
		WHERE `+where, countArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("count tables: %w", err)
	}
	total := 0
	if len(countRows) > 0 {
		total, _ = strconv.Atoi(countRows[0]["N"])
	}

	results, err := queryStrings(db, fmt.Sprintf(`
		SELECT o.object_name, o.object_type, NVL(c.comments, '') AS comments
		FROM all_objects o
		LEFT JOIN all_tab_comments c
		  ON c.owner = o.owner AND c.table_name = o.object_name
		WHERE %s
		ORDER BY o.object_name
		LIMIT %d OFFSET %d`, where, offset+limit, offset), pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("get tables page: %w", err)
	}
	return dmTableInfos(results), total, nil
}

func dmTableInfos(results []map[string]string) []TableInfo {
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["OBJECT_TYPE"] == "VIEW" {
			tp = "view"
		}
		infos = append(infos, TableInfo{
			Name:    row["OBJECT_NAME"],
			Type:    tp,
			Comment: row["COMMENTS"],
		})
	}
	return infos
}

func (p *dmProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	owner, err := p.resolveSchema(db, dbName)
	if err != nil {
		return nil, err
	}
	owner = strings.ToUpper(owner)
	table := strings.ToUpper(tableName)

	colRows, err := queryStrings(db, `
		SELECT c.column_name, c.data_type, c.data_length, c.data_precision, c.data_scale, c.nullable, c.data_default,
		       NVL(cc.comments, '') AS comments
		FROM all_tab_columns c
		LEFT JOIN all_col_comments cc
		  ON cc.owner = c.owner AND cc.table_name = c.table_name AND cc.column_name = c.column_name
		WHERE c.owner = ? AND c.table_name = ?
		ORDER BY c.column_id`, owner, table)
	if err != nil {
		return nil, fmt.Errorf("get columns: %w", err)
	}

	pkCols, err := dmPrimaryColumns(db, owner, table)
	if err != nil {
		return nil, fmt.Errorf("get primary keys: %w", err)
	}

	columns := make([]ColumnInfo, 0, len(colRows))
	for _, row := range colRows {
		nullable := row["NULLABLE"] == "Y"
		defVal := strings.TrimSpace(row["DATA_DEFAULT"])
		defaultType := "none"
		if defVal == "" && nullable {
			defaultType = "null"
			defVal = "NULL"
		} else if strings.EqualFold(defVal, "NULL") {
			defaultType = "null"
		} else if defVal != "" {
			defaultType = "value"
		}
		columns = append(columns, ColumnInfo{
			Name:        row["COLUMN_NAME"],
			Type:        oracleColumnType(row),
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
			IsPrimary:   pkCols[row["COLUMN_NAME"]],
			Comment:     row["COMMENTS"],
		})
	}

	indexes, err := dmIndexes(db, owner, table)
	if err != nil {
		return nil, fmt.Errorf("get indexes: %w", err)
	}

	return &SchemaResult{Columns: columns, Indexes: indexes}, nil
}

func dmPrimaryColumns(db *sql.DB, owner, tableName string) (map[string]bool, error) {
	rows, err := queryStrings(db, `
		SELECT cols.column_name
		FROM all_constraints cons
		JOIN all_cons_columns cols
		  ON cols.owner = cons.owner
		 AND cols.constraint_name = cons.constraint_name
		 AND cols.table_name = cons.table_name
		WHERE cons.owner = ?
		  AND cons.table_name = ?
		  AND cons.constraint_type = 'P'`, owner, tableName)
	if err != nil {
		return nil, err
	}
	cols := make(map[string]bool, len(rows))
	for _, row := range rows {
		cols[row["COLUMN_NAME"]] = true
	}
	return cols, nil
}

func dmIndexes(db *sql.DB, owner, tableName string) ([]IndexInfo, error) {
	rows, err := queryStrings(db, `
		SELECT NVL(cons.constraint_name, idx.index_name) AS index_name,
		       idx.uniqueness,
		       col.column_name,
		       CASE WHEN cons.constraint_type = 'P' THEN 'Y' ELSE 'N' END AS is_primary
		FROM all_indexes idx
		JOIN all_ind_columns col
		  ON col.index_owner = idx.owner
		 AND col.index_name = idx.index_name
		 AND col.table_owner = idx.table_owner
		 AND col.table_name = idx.table_name
		LEFT JOIN all_constraints cons
		  ON cons.owner = idx.table_owner
		 AND cons.table_name = idx.table_name
		 AND cons.index_owner = idx.owner
		 AND cons.index_name = idx.index_name
		 AND cons.constraint_type = 'P'
		WHERE idx.table_owner = ?
		  AND idx.table_name = ?
		ORDER BY index_name, col.column_position`, owner, tableName)
	if err != nil {
		return nil, err
	}

	idxMap := make(map[string]*IndexInfo)
	var idxOrder []string
	for _, row := range rows {
		name := row["INDEX_NAME"]
		if _, ok := idxMap[name]; !ok {
			idxMap[name] = &IndexInfo{
				Name:      name,
				Columns:   []string{},
				Unique:    row["UNIQUENESS"] == "UNIQUE",
				IsPrimary: row["IS_PRIMARY"] == "Y",
			}
			idxOrder = append(idxOrder, name)
		}
		idxMap[name].Columns = append(idxMap[name].Columns, row["COLUMN_NAME"])
	}

	indexes := make([]IndexInfo, 0, len(idxOrder))
	for _, name := range idxOrder {
		indexes = append(indexes, *idxMap[name])
	}
	return indexes, nil
}

func (p *dmProvider) resolveSchema(db *sql.DB, dbName string) (string, error) {
	if dbName != "" {
		return dbName, nil
	}
	dbs, err := p.GetDatabases(db)
	if err != nil {
		return "", err
	}
	if len(dbs) == 0 {
		return "", nil
	}
	return dbs[0], nil
}

// ── SQL builders ──

// (moved to dialect_dm.go — DDL assembly lives on the dialect layer)

// dmClobText reads a driver-returned *dm.DmClob into a plain string; ok is
// false when v is not a CLOB (or cannot be read).
func dmClobText(v any) (string, bool) {
	clob, ok := v.(*dm.DmClob)
	if !ok {
		return "", false
	}
	s, err := clob.ReadString(1, 64<<20)
	if err != nil {
		return "", false
	}
	return s, true
}
