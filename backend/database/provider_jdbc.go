package database

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ys-ll/uniterm/backend/database/jdbcbridge"

	"context"
	"database/sql/driver"
	"time"
)

// JDBC plugin support: databases that ship only a JDBC driver become usable
// through the jdbcbridge child process. Each configured plugin registers one
// database type ("jdbc_<id>"); its dialect preset delegates browsing/quoting/
// DDL to a family provider running plain SQL through *sql.DB.

// JDBCPluginConfig is one configured plugin (persisted in
// jdbc_plugins.json). Every configured plugin registers a database type and
// appears in the connection form — there is no enable/disable switch
// anymore; Enabled is kept for configs written by older builds and always
// forced true on save.
type JDBCPluginConfig struct {
	DBType        string `json:"dbType"`         // "jdbc_<id>", the registered type key
	Name          string `json:"name"`           // display name
	Jar           string `json:"jar"`            // absolute path of the driver jar
	DriverClass   string `json:"driverClass"`    // required (UI prefills from the jar's SPI)
	URLTemplate   string `json:"urlTemplate"`    // with {host}/{port}/{db}/{user}/{password}
	Dialect       string `json:"dialect"`        // one of KnownJDBCDialects
	Icon          string `json:"icon,omitempty"` // brand icon key resolved by the frontend; empty falls back to the generic icon
	DefaultPort   int    `json:"defaultPort,omitempty"`
	InitSQL       string `json:"initSql,omitempty"`       // executed on every new connection (e.g. YashanDB COMPAT_VECTOR)
	DefaultParams string `json:"defaultParams,omitempty"` // "k=v&k2=v2" JDBC properties preset by the plugin
	Enabled       bool   `json:"enabled"`
}

// Dialect presets come from the independent dialect registry (dialect.go):
// DialectNames() feeds the JDBC plugin's dialect dropdown and validation —
// one source of truth shared with per-session dialect resolution.

// IsJDBCPluginType reports whether a database type belongs to a JDBC plugin.
func IsJDBCPluginType(dbType string) bool {
	return strings.HasPrefix(dbType, "jdbc_")
}

var jdbcMu sync.Mutex

// RegisterJDBCPlugin registers (or replaces) the provider for a plugin.
func RegisterJDBCPlugin(def JDBCPluginConfig) error {
	if err := ValidateJDBCPlugin(def); err != nil {
		return err
	}
	jdbcMu.Lock()
	defer jdbcMu.Unlock()
	Register(def.DBType, &jdbcProvider{
		dialect: dialects[def.Dialect],
		def:     def,
	})
	return nil
}

// ValidateJDBCPlugin checks the plugin config is complete enough to enable:
// identity fields present, jar on disk, dialect known, URL template routable
// (needs {host}/{port} for SSH tunnel/proxy forwarding), driver class set.
func ValidateJDBCPlugin(def JDBCPluginConfig) error {
	if def.Name == "" {
		return errors.New("plugin name is empty")
	}
	if def.DBType == "" || !IsJDBCPluginType(def.DBType) {
		return fmt.Errorf("plugin dbType must be jdbc_<id>, got %q", def.DBType)
	}
	if def.Jar == "" {
		return errors.New("plugin jar is not selected")
	}
	if err := jdbcbridge.CheckPluginJar(def.Jar); err != nil {
		return err
	}
	if _, ok := dialectByName(def.Dialect); !ok {
		return fmt.Errorf("unknown jdbc dialect: %s", def.Dialect)
	}
	if def.URLTemplate == "" {
		return errors.New("url template is empty")
	}
	if !strings.Contains(def.URLTemplate, "{host}") || !strings.Contains(def.URLTemplate, "{port}") {
		return errors.New("url template must contain {host} and {port} placeholders (required for SSH tunnel/proxy routing)")
	}
	if def.DriverClass == "" {
		return errors.New("driver class is empty")
	}
	return nil
}

// UnregisterJDBCPlugin removes a plugin's database type.
func UnregisterJDBCPlugin(dbType string) {
	jdbcMu.Lock()
	defer jdbcMu.Unlock()
	delete(providers, dbType)
}

// jdbcProvider adapts one plugin: browsing always goes through JDBC
// DatabaseMetaData, SQL assembly rides the dialect object (which also
// assembles DDL when it implements DDLAssembler — dialect-only presets like
// db2 have no family), and the embedded family provider remains only as the
// DDL fallback for family dialects. DSN/DriverName come from the plugin
// definition.
type jdbcProvider struct {
	Provider // family provider: DDL execution, dumps, per-family session setup
	// dialect: pure SQL assembly (quoting, paging, CRUD builders). Kept as a
	// separate object so JDBC plugins consume the dialect layer directly.
	dialect Dialect
	def     JDBCPluginConfig
	session *jdbcbridge.MetaSession // shared metadata browsing connection
	cache   *jdbcBrowseCache
}

// DSN builds the jdbcbridge DSN from the plugin's URL template. Every
// connection "extra params" key passes through to the driver as a JDBC
// connection property.
func (p *jdbcProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	u := replaceTemplate(p.def.URLTemplate,
		"{host}", host,
		"{port}", strconv.Itoa(port),
		"{db}", dbName,
		"{user}", user,
		"{password}", password,
	)
	// Every connection extra param passes through to the driver as a JDBC
	// connection property.
	props := make([]string, 0, len(extraParams))
	for _, k := range sortedStringKeys(extraParams) {
		props = append(props, k+"="+extraParams[k])
	}
	q := url.Values{}
	q.Set("url", u)
	q.Set("driverClass", p.def.DriverClass)
	q.Set("user", user)
	q.Set("password", password)
	q.Set("props", strings.Join(props, "&"))
	q.Set("host", host)
	q.Set("port", strconv.Itoa(port))
	q.Set("dialect", p.def.Dialect)
	q.Set("pingSql", p.dialect.PingQuery())
	q.Set("jar", p.def.Jar)
	q.Set("catalog", dbName)
	return "uniterm://open?" + q.Encode()
}

// DriverName names the database/sql driver for sql.Open.
func (p *jdbcProvider) DriverName() string {
	return "jdbcbridge"
}

// PrepareExec needs no per-database session setup on the JDBC path.

func replaceTemplate(s string, pairs ...string) string {
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	return s
}

// ── per-connection dialect resolution ───────────────────────────────────
// The Provider interface's db-less methods (Quote, DefaultTableQuery, …)
// cannot know which dialect a specific *sql.DB uses, so the connect path
// records the dialect per handle (registerJDBCDialect) and dbProvider
// resolves a per-session provider via NewJDBCProviderFor. Entries live for
// the app lifetime (bounded by the number of open handles; the handle itself
// is the map key so the entry is only reachable while the session is).

var (
	jdbcDialectsMu sync.Mutex
	jdbcDialects   = map[*sql.DB]jdbcDialectEntry{}
)

type jdbcDialectEntry struct {
	dialect string             // preset name governing SQL generation
	cfg     *jdbcbridge.Config // resolved connection (for metadata browsing)
	dial    jdbcbridge.DialFunc

	session *jdbcbridge.MetaSession // lazily opened, shared by all browse calls
	cache   *jdbcBrowseCache
}

// registerJDBCDialect captures the resolved connection (tunnel-rewritten
// URL, proxy dial) plus the dialect preset per handle. Browsing ALWAYS goes
// through JDBC DatabaseMetaData — it is the dialect-agnostic standard, and
// same-dialect databases name their system catalogs differently (Hive has
// no information_schema, Db2 uses SYSCAT, Informix systables…), so hardcoded
// catalog SQL cannot be relied on. The dialect preset governs SQL generation
// only (quoting, CRUD/DDL/paging).
func registerJDBCDialect(dbType string, db *sql.DB, dialect string, cfg *jdbcbridge.Config, dial jdbcbridge.DialFunc) {
	jdbcDialectsMu.Lock()
	defer jdbcDialectsMu.Unlock()
	jdbcDialects[db] = jdbcDialectEntry{dialect: dialect, cfg: cfg, dial: dial}
}

// lookupJDBCPluginConfig finds the plugin definition registered under dbType.
func lookupJDBCPluginConfig(dbType string) (JDBCPluginConfig, bool) {
	jdbcMu.Lock()
	defer jdbcMu.Unlock()
	p, ok := providers[dbType]
	if !ok {
		return JDBCPluginConfig{}, false
	}
	jp, ok := p.(*jdbcProvider)
	if !ok {
		return JDBCPluginConfig{}, false
	}
	return jp.def, true
}

// NewJDBCProviderFor returns the provider carrying the dialect recorded for
// db (used by dbProvider at the app layer). Falls back to the plugin's
// registered provider when no dialect was recorded.
func NewJDBCProviderFor(dbType string, db *sql.DB) (Provider, error) {
	// The whole lazy init (session + cache + write-back) must hold the lock:
	// the frontend fires capabilities/browse calls concurrently on first
	// connect, and two callers both seeing session==nil would write the map
	// outside it — a fatal concurrent-map-write crash (observed on first
	// YashanDB connect). NewMetaSession is a plain constructor, so nothing
	// blocking happens under the lock.
	jdbcDialectsMu.Lock()
	entry, ok := jdbcDialects[db]
	if ok && entry.session == nil {
		entry.session = jdbcbridge.NewMetaSession(entry.cfg, entry.dial)
		entry.cache = &jdbcBrowseCache{}
		jdbcDialects[db] = entry
	}
	jdbcDialectsMu.Unlock()
	if ok {
		def, _ := lookupJDBCPluginConfig(dbType)
		return &jdbcProvider{
			// browsing (the five Get* methods) runs over JDBC metadata; SQL
			// assembly rides the dialect object, DDL executes dialect text
			// over the JDBC connection
			dialect: dialects[entry.dialect],
			def:     def,
			session: entry.session,
			cache:   entry.cache,
		}, nil
	}
	return NewProvider(dbType)
}

// SetupJDBC points the bridge at the app data dir (extracts the embedded
// jar into <dataDir>/jdbc; the user driver jar dir is <dataDir>/drivers,
// migrated from the old exe-side plugins/jdbc when jars are still there).
func SetupJDBC(dataDir string) {
	jdbcbridge.SetDataDir(dataDir)
}

// JDBCPluginJarDir returns the plugin jar directory (<dataDir>/drivers).
func JDBCPluginJarDir() string {
	return jdbcbridge.PluginJarDir()
}

// JDBCRemapLegacyJarPath maps a jar path under the legacy exe-side plugin
// dir to the data-dir plugin jar location; ok=false when the path is not in
// the legacy dir.
func JDBCRemapLegacyJarPath(p string) (string, bool) {
	return jdbcbridge.RemapLegacyJarPath(p)
}

// JDBCEnsurePluginJarDir creates (if needed) and returns the plugin jar dir.
func JDBCEnsurePluginJarDir() (string, error) {
	return jdbcbridge.EnsurePluginJarDir()
}

// JDBCDetectJava reports the Java runtime for the plugin-management UI.
func JDBCDetectJava() jdbcbridge.JavaEnv {
	return jdbcbridge.DetectJava()
}

// JDBCListPluginJars scans the plugin jar directory for driver jars.
func JDBCListPluginJars() []jdbcbridge.DriverJar {
	return jdbcbridge.ListPluginJars()
}

// JDBCShutdown terminates the shared bridge JVM (app shutdown hook).
func JDBCShutdown() {
	jdbcbridge.Shutdown()
}

// JDBC metadata browsing (moved from provider_jdbc_meta.go): through JDBC
// DatabaseMetaData for ALL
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
	db, schema := splitDbNode(dbName)
	params := map[string]any{}
	if schema != "" {
		// composite "catalog.schema" node
		params["catalog"] = db
		params["schemaPattern"] = schema
	} else if db != "" {
		switch TreeModel(p.dialect) {
		case TreeModelSchema, TreeModelUser:
			// bare schema/user node (db2/hive/oracle families)
			params["schemaPattern"] = db
		default:
			// bare catalog node (mysql/sqlite/informix families)
			params["catalog"] = db
			if v, _ := p.dialect.GetCapabilities()["metadataSchemaPatternAll"].(bool); v {
				// Some drivers (Informix JDBC) return nothing for a null
				// schemaPattern while "%" matches every owner schema.
				params["schemaPattern"] = "%"
			}
		}
	}
	for k, v := range extra {
		params[k] = v
	}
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
	return p.dialect
}

func (p *jdbcProvider) GetDatabases(db *sql.DB) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// Per-dialect browse semantics (dialects disagree about catalogs), keyed
	// by the dialect's declared tree model instead of dialect names:
	// - TreeModelPinned: connection pinned to one database — expose only it;
	// - TreeModelUser:   catalogs do not exist, the login user is the default
	//   schema — expose the user as the single tree root;
	// - TreeModelSchema: the driver reports a null catalog and rejects catalog
	//   filters — the schema list IS the tree root level (db2);
	// - TreeModelCatalog: full catalog list (default).
	switch TreeModel(p.dialect) {
	case TreeModelSchema:
		if v, ok := p.cache.getCatalogs(); ok {
			return v, nil
		}
		v, err := p.metaStrings("schemas", nil)
		if err != nil {
			return nil, err
		}
		// System namespaces carry no user tables; keep the tree readable
		// (mirrors the native providers' system-schema filters).
		sys := systemNamespaceSet(p.dialect)
		filtered := make([]string, 0, len(v))
		for _, s := range v {
			if !sys[strings.ToUpper(s)] {
				filtered = append(filtered, s)
			}
		}
		sort.Strings(filtered)
		if len(filtered) == 0 {
			// Degenerate drivers: the login user's schema is the only root.
			if usr := p.session.User(ctx); usr != "" {
				filtered = []string{usr}
			}
		}
		p.cache.putCatalogs(filtered)
		return filtered, nil
	case TreeModelPinned:
		// some CH JDBC versions return an empty catalog list; the connection's
		// database is the only meaningful root
		if cat := p.session.Catalog(ctx); cat != "" {
			return []string{cat}, nil
		}
	case TreeModelUser:
		if usr := p.session.User(ctx); usr != "" {
			return []string{usr}, nil
		}
	}
	if v, ok := p.cache.getCatalogs(); ok {
		return v, nil
	}
	v, err := p.metaStrings("catalogs", nil)
	if err != nil {
		return nil, err
	}
	if sys := systemNamespaceSet(p.dialect); len(sys) > 0 {
		kept := make([]string, 0, len(v))
		for _, c := range v {
			if !sys[strings.ToUpper(c)] {
				kept = append(kept, c)
			}
		}
		v = kept
	}
	// Degenerate drivers (e.g. YashanDB mysql mode) report no catalogs at all:
	// the connection's own database is then the only meaningful tree root, and
	// its namespaces surface as schemas on the next level.
	if len(v) == 0 {
		if cat := p.session.Catalog(ctx); cat != "" {
			v = []string{cat}
		}
	}
	p.cache.putCatalogs(v)
	return v, nil
}

func (p *jdbcProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	// user/schema tree models: the schema IS the tree's database level
	// (GetDatabases above) — no second level.
	if tm := TreeModel(p.dialect); tm == TreeModelUser || tm == TreeModelSchema {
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
		// Allocate a fresh slice: `all` may be the shared cached table list
		// (GetTables returns the cache entry directly), and an in-place
		// all[:0] filter overwrites that backing array — the next unfiltered
		// call then serves a corrupted list (duplicated/shifted rows after
		// any search). Reproducible on JDBC-plugin connections.
		filtered := make([]TableInfo, 0, len(all))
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
		// Broken getColumns (e.g. YashanDB JDBC 1.7.10 fails with YAS-04323
		// for every argument combination): mysql-family servers all expose
		// information_schema.columns, query it directly.
		if p.dialect.Name() == "mysql" {
			var viaIS []ColumnInfo
			viaIS, err = p.columnsViaInformationSchema(db, dbName, tableName)
			if err != nil {
				return nil, err
			}
			return p.finishTableSchema(db, dbName, tableName, viaIS)
		}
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
		nullable := !strings.EqualFold(get(r, "IS_NULLABLE"), "NO")
		defaultType := "none"
		if defVal == "" {
			// JDBC reports COLUMN_DEF as null when the column has no default —
			// that is not the same as a DEFAULT NULL clause. Only a nullable
			// column counts as implicitly DEFAULT NULL (matches the native
			// providers); a NOT NULL column without a default must stay "none",
			// otherwise the insert-row dialog locks the value behind a NULL
			// checkbox that never renders.
			if nullable {
				defaultType = "null"
				defVal = "NULL"
			}
		} else if strings.EqualFold(defVal, "NULL") {
			defaultType = "null"
		} else {
			defaultType = "value"
		}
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

	return p.finishTableSchema(db, dbName, tableName, columns)
}

// finishTableSchema marks primary keys and collects indexes on top of an
// already-resolved column list (meta path or fallback), then wraps it in a
// SchemaResult.
func (p *jdbcProvider) finishTableSchema(db *sql.DB, dbName, tableName string, columns []ColumnInfo) (*SchemaResult, error) {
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

// columnsViaInformationSchema resolves columns through information_schema
// when a driver's getColumns is broken. It is the mysql-family fallback —
// MySQL and its compat-mode servers (YashanDB mysql mode, Doris, …) all
// expose the standard INFORMATION_SCHEMA.COLUMNS shape.
func (p *jdbcProvider) columnsViaInformationSchema(db *sql.DB, dbName, tableName string) ([]ColumnInfo, error) {
	schema := dbName
	if _, s := splitQualifiedName(dbName); s != "" {
		schema = s
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `
		SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT, EXTRA
		FROM information_schema.columns
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY ORDINAL_POSITION`, schema, tableName)
	if err != nil {
		return nil, fmt.Errorf("jdbc columns via information_schema: %w", err)
	}
	defer rows.Close()
	columns := make([]ColumnInfo, 0, 16)
	for rows.Next() {
		// COLUMN_DEFAULT is NULL (not '') for columns without a default —
		// scan nullable so those rows don't error out
		var name, dataType, nullable string
		var defVal, extra sql.NullString
		if err := rows.Scan(&name, &dataType, &nullable, &defVal, &extra); err != nil {
			return nil, err
		}
		defaultType := "none"
		isNull := strings.EqualFold(nullable, "YES")
		def := defVal.String
		if !defVal.Valid || def == "" {
			if isNull {
				defaultType = "null"
				def = "NULL"
			}
		} else if strings.EqualFold(def, "NULL") {
			defaultType = "null"
		} else {
			defaultType = "value"
		}
		if strings.Contains(strings.ToLower(extra.String), "auto_increment") {
			defaultType = "auto"
			def = ""
		}
		columns = append(columns, ColumnInfo{
			Name:        name,
			Type:        dataType,
			Nullable:    isNull,
			DefaultVal:  def,
			DefaultType: defaultType,
		})
	}
	return columns, rows.Err()
}
