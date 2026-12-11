package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// provider_jdbc_meta.go: browsing through JDBC DatabaseMetaData for ALL
// JDBC plugin dialects. DatabaseMetaData is the dialect-agnostic standard —
// same-dialect databases name their system catalogs differently (Hive has
// no information_schema, Db2 uses SYSCAT, sqlite-family engines may answer
// catalog SQL with empty result sets) — so hardcoded catalog SQL cannot
// be relied on. The dialect preset only governs SQL generation (quoting,
// CRUD/DDL/paging), which stays delegated to the embedded family provider.

// jdbcBrowseCache memoizes catalog/table lists so tab switches (which
// remount the panel and re-fetch everything) stay instant. TTL keeps DDL
// made elsewhere visible within a minute.
type jdbcBrowseCache struct {
	mu         sync.Mutex
	catalogsAt time.Time
	catalogs   []string
	tablesAt   map[string]time.Time
	tables     map[string][]TableInfo
}

const jdbcBrowseCacheTTL = 30 * time.Second

func (c *jdbcBrowseCache) getCatalogs() ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.catalogsAt) < jdbcBrowseCacheTTL {
		return c.catalogs, true
	}
	return nil, false
}

func (c *jdbcBrowseCache) putCatalogs(v []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.catalogs, c.catalogsAt = v, time.Now()
}

func (c *jdbcBrowseCache) getTables(dbName string) ([]TableInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if at, ok := c.tablesAt[dbName]; ok && time.Since(at) < jdbcBrowseCacheTTL {
		return c.tables[dbName], true
	}
	return nil, false
}

func (c *jdbcBrowseCache) putTables(dbName string, v []TableInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tables == nil {
		c.tables = map[string][]TableInfo{}
		c.tablesAt = map[string]time.Time{}
	}
	c.tables[dbName], c.tablesAt[dbName] = v, time.Now()
}

// meta runs one metadata query on the session's persistent browsing connection.
func (p *jdbcProvider) meta(kind string, params map[string]any) ([][]driver.Value, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cols, rows, err := p.session.Query(ctx, kind, params)
	if err != nil {
		return nil, nil, fmt.Errorf("jdbc metadata %s: %w", kind, err)
	}
	return rows, cols, nil
}

// metaTryCatalog resolves the tree node name into catalog/schema metadata
// filters. The node name may be:
//   - a plain catalog ("anhan" on MySQL, "main" on sqlite-family engines)
//     → catalog filter;
//   - a composite "db.schema" (schema-grouped trees, e.g. PostgreSQL) →
//     catalog + schemaPattern filters;
//   - a bare schema (oracle-family: catalog ignored, schema is the
//     namespace) → catalog attempt returns empty, retried as schemaPattern.
func (p *jdbcProvider) metaTryCatalog(kind string, dbName string, extra map[string]any) ([][]driver.Value, []string, error) {
	// A composite "db.schema" name is unambiguous (catalog + schema, no
	// fallback): legitimate empty results (e.g. SQL Server fixed-role
	// schemas with no user tables) must stay empty — falling back would
	// re-query with the composite as a bare pattern and error out.
	qualifier, schema := splitQualifiedName(dbName)
	params := map[string]any{"catalog": qualifier}
	if schema != "" {
		params["schemaPattern"] = schema
	}
	for k, v := range extra {
		params[k] = v
	}
	rows, cols, err := p.meta(kind, params)
	if err != nil || len(rows) > 0 || schema != "" || dbName == "" {
		return rows, cols, err
	}
	// bare name came back empty: oracle-family semantics — the value is a
	// SCHEMA, not a catalog
	params["schemaPattern"] = dbName
	delete(params, "catalog")
	return p.meta(kind, params)
}

// metaStrings flattens the first column of a metadata result.
func (p *jdbcProvider) metaStrings(kind string, params map[string]any) ([]string, error) {
	rows, cols, err := p.meta(kind, params)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, scanToString(r[0]))
	}
	return out, nil
}

func (p *jdbcProvider) Dialect() Dialect {
	// resolve by name through the dialect registry (sqlite fallback covers
	// unknown preset names)
	return dialectProviderInstance(p.def.Dialect)
}

func (p *jdbcProvider) GetDatabases(db *sql.DB) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// Per-family browse semantics (families disagree about catalogs):
	// - postgres: connection pinned to one database — expose only it;
	// - oracle-family: catalogs do not exist, the login user is the default
	//   schema — expose the user as the single tree root (mirrors the native
	//   provider, which shows the current schema first);
	// - catalog-based families (mysql/sqlite/sqlserver): full list.
	switch p.dialect.Name() {
	case "postgres":
		if cat := p.session.Catalog(ctx); cat != "" {
			return []string{cat}, nil
		}
	case "oracle":
		if usr := p.session.User(ctx); usr != "" {
			return []string{usr}, nil
		}
	case "clickhouse":
		// some CH JDBC versions return an empty catalog list; the connection's
		// database is the only meaningful root
		if cat := p.session.Catalog(ctx); cat != "" {
			return []string{cat}, nil
		}
	}
	if v, ok := p.cache.getCatalogs(); ok {
		return v, nil
	}
	v, err := p.metaStrings("catalogs", nil)
	if err != nil {
		return nil, err
	}
	p.cache.putCatalogs(v)
	return v, nil
}

func (p *jdbcProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	// oracle-family: the schema IS the tree's database level (GetDatabases
	// above) — no second level, mirroring the native provider.
	if p.dialect.Name() == "oracle" {
		return nil, nil
	}
	return p.metaStrings("schemas", map[string]any{"catalog": dbName})
}

// metaTables returns the table/view list of one catalog, sorted by name.
func (p *jdbcProvider) metaTables(dbName string) ([]TableInfo, error) {
	rows, cols, err := p.metaTryCatalog("tables", dbName, nil)
	if err != nil {
		return nil, err
	}
	nameCol, typeCol := -1, -1
	for i, c := range cols {
		switch strings.ToUpper(c) {
		case "TABLE_NAME":
			nameCol = i
		case "TABLE_TYPE":
			typeCol = i
		}
	}
	if nameCol < 0 {
		return nil, nil
	}
	infos := make([]TableInfo, 0, len(rows))
	for _, r := range rows {
		name := scanToString(r[nameCol])
		if name == "" {
			continue
		}
		tp := "table"
		if typeCol >= 0 && typeCol < len(r) {
			tp = strings.ToLower(scanToString(r[typeCol]))
			// JDBC: LOCAL TEMPORARY / SYSTEM TABLE / VIEW … keep table|view
			if strings.Contains(tp, "view") {
				tp = "view"
			} else {
				tp = "table"
			}
		}
		infos = append(infos, TableInfo{Name: name, Type: tp})
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name < infos[j].Name })
	return infos, nil
}

func (p *jdbcProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	if v, ok := p.cache.getTables(dbName); ok {
		return v, nil
	}
	v, err := p.metaTables(dbName)
	if err != nil {
		return nil, err
	}
	p.cache.putTables(dbName, v)
	return v, nil
}

func (p *jdbcProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	// Metadata paging is in-memory over the cached table list: table counts
	// for JDBC-only databases are modest, and meta has no LIKE+LIMIT one-shot.
	all, err := p.GetTables(db, dbName)
	if err != nil {
		return nil, 0, err
	}
	if query != "" {
		q := strings.ToLower(query)
		filtered := all[:0]
		for _, ti := range all {
			if strings.Contains(strings.ToLower(ti.Name), q) {
				filtered = append(filtered, ti)
			}
		}
		all = filtered
	}
	total := len(all)
	if offset >= total {
		return []TableInfo{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (p *jdbcProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	// columns matches via namePattern; pks/indexes take the exact "name".
	// catalog → schemaPattern resolution runs through metaTryCatalog.
	colRows, cols, err := p.metaTryCatalog("columns", dbName, map[string]any{"name": tableName, "namePattern": tableName})
	if err != nil {
		return nil, err
	}
	byName := map[string]int{}
	for i, c := range cols {
		byName[strings.ToUpper(c)] = i
	}
	get := func(r []driver.Value, key string) string {
		if i, ok := byName[key]; ok && i < len(r) {
			return scanToString(r[i])
		}
		return ""
	}
	columns := make([]ColumnInfo, 0, len(colRows))
	for _, r := range colRows {
		defVal := get(r, "COLUMN_DEF")
		defaultType := "none"
		if defVal == "" {
			defaultType = "null"
			defVal = "NULL"
		} else if strings.EqualFold(defVal, "NULL") {
			defaultType = "null"
		} else {
			defaultType = "value"
		}
		nullable := !strings.EqualFold(get(r, "IS_NULLABLE"), "NO")
		if strings.EqualFold(get(r, "IS_AUTOINCREMENT"), "YES") {
			defaultType = "auto"
		}
		columns = append(columns, ColumnInfo{
			Name:        get(r, "COLUMN_NAME"),
			Type:        get(r, "TYPE_NAME"),
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
		})
	}

	// primary keys mark IsPrimary
	pkRows, pkCols, err := p.metaTryCatalog("pks", dbName, map[string]any{"name": tableName})
	if err == nil {
		nameIdx := -1
		for i, c := range pkCols {
			if strings.EqualFold(c, "COLUMN_NAME") {
				nameIdx = i
			}
		}
		if nameIdx >= 0 {
			pkSet := map[string]bool{}
			for _, r := range pkRows {
				pkSet[scanToString(r[nameIdx])] = true
			}
			for i := range columns {
				columns[i].IsPrimary = pkSet[columns[i].Name]
			}
		}
	}

	indexes := make([]IndexInfo, 0)
	idxRows, idxCols, err := p.metaTryCatalog("indexes", dbName, map[string]any{"name": tableName})
	if err == nil {
		getIdx := func(r []driver.Value, key string) string {
			for i, c := range idxCols {
				if strings.EqualFold(c, key) && i < len(r) {
					return scanToString(r[i])
				}
			}
			return ""
		}
		byName := map[string]*IndexInfo{}
		order := []string{}
		for _, r := range idxRows {
			name := getIdx(r, "INDEX_NAME")
			if name == "" {
				continue
			}
			info, ok := byName[name]
			if !ok {
				info = &IndexInfo{Name: name, Unique: getIdx(r, "NON_UNIQUE") == "0"}
				byName[name] = info
				order = append(order, name)
			}
			info.Columns = append(info.Columns, getIdx(r, "COLUMN_NAME"))
		}
		for _, name := range order {
			indexes = append(indexes, *byName[name])
		}
	}

	return &SchemaResult{Columns: columns, Indexes: indexes}, nil
}

// DumpTable for JDBC plugins exports the DATA via a plain SELECT over the
// metadata column list — it does not depend on the family's catalog tables
// (sqlite_master/information_schema), which some JDBC drivers don't expose.
// The DDL structure section is best-effort from the family provider.
func (p *jdbcProvider) DumpTable(db *sql.DB, dbName, tableName string, opts DumpOptions) (string, error) {
	schema, err := p.GetTableSchema(db, dbName, tableName)
	if err != nil {
		return "", fmt.Errorf("dump %s: %w", tableName, err)
	}
	if len(schema.Columns) == 0 {
		return "", fmt.Errorf("dump %s: no columns", tableName)
	}
	colNames := make([]string, 0, len(schema.Columns))
	for _, c := range schema.Columns {
		colNames = append(colNames, c.Name)
	}
	qualified := p.Dialect().QualifiedTable(dbName, tableName)
	colList := make([]string, len(colNames))
	for i, c := range colNames {
		colList[i] = p.Dialect().Quote(c)
	}

	var b strings.Builder
	if opts.Structure {
		b.WriteString("--\n-- Structure for " + tableName + " (JDBC: DDL not available)\n--\n")
	}

	if opts.Data {
		b.WriteString("--\n-- Data for " + tableName + "\n--\n")
		prefix := "INSERT INTO " + qualified + " (" + strings.Join(colList, ", ") + ") VALUES "
		rows, err := db.Query("SELECT " + strings.Join(colList, ", ") + " FROM " + qualified)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		raw := make([]any, len(colNames))
		ptrs := make([]any, len(colNames))
		for i := range ptrs {
			ptrs[i] = &raw[i]
		}
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				return "", err
			}
			b.WriteString(prefix)
			b.WriteByte('(')
			for i, v := range raw {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(dumpJdbcValue(v))
			}
			b.WriteString(");\n")
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

// dumpJdbcValue renders a scanned cell as a generic SQL literal.
func dumpJdbcValue(v any) string {
	if v == nil {
		return "NULL"
	}
	switch val := v.(type) {
	case []byte:
		return "x'" + hexLower(val) + "'"
	case string:
		return quotedString(val)
	case bool:
		if val {
			return "1"
		}
		return "0"
	default:
		return scanToString(val)
	}
}
