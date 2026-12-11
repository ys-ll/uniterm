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
)

// JDBC plugin support: databases that ship only a JDBC driver become usable
// through the jdbcbridge child process. Each configured plugin registers one
// database type ("jdbc_<id>"); its dialect preset delegates browsing/quoting/
// DDL to a family provider running plain SQL through *sql.DB.

// JDBCPluginConfig is one configured plugin (persisted in
// jdbc_plugins.json). Disabled by default; only enabled plugins register a
// database type and appear in the connection form.
type JDBCPluginConfig struct {
	DBType        string `json:"dbType"`      // "jdbc_<id>", the registered type key
	Name          string `json:"name"`        // display name
	Jar           string `json:"jar"`         // absolute path of the driver jar
	DriverClass   string `json:"driverClass"` // required (UI prefills from the jar's SPI)
	URLTemplate   string `json:"urlTemplate"` // with {host}/{port}/{db}/{user}/{password}
	Dialect       string `json:"dialect"`     // one of KnownJDBCDialects
	DefaultPort   int    `json:"defaultPort,omitempty"`
	InitSQL       string `json:"initSql,omitempty"`       // executed on every new connection (e.g. YashanDB COMPAT_VECTOR)
	DefaultParams string `json:"defaultParams,omitempty"` // "k=v&k2=v2" JDBC properties preset by the plugin
	Enabled       bool   `json:"enabled"`
}

// Dialect presets are derived from the provider registry itself: every
// provider declares its Dialect() family (rqlite → sqlite, tidb → mysql,
// …), so the JDBC plugin's dialect dropdown and validation follow the same
// table the native connections register into — one source of truth, no
// hand-maintained name list.

// knownJDBCDialectNames collects the distinct dialect families across all
// registered providers (JDBC plugin dbTypes excluded), sorted for stable
// UI/validation ordering.
func knownJDBCDialectNames() []string {
	seen := map[string]bool{}
	var out []string
	for dbType := range providers {
		if IsJDBCPluginType(dbType) {
			continue
		}
		d := providers[dbType].Dialect().Name()
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

func isKnownJDBCDialect(name string) bool {
	for _, d := range knownJDBCDialectNames() {
		if d == name {
			return true
		}
	}
	return false
}

// familyProviderInstance resolves a dialect family to one of the family
// providers that implement it (deterministic: lowest dbType wins); unknown
// families fall back to the SQLite provider.
func familyProviderInstance(name string) Provider {
	var best string
	for dbType, pr := range providers {
		if IsJDBCPluginType(dbType) || pr.Dialect().Name() != name {
			continue
		}
		if best == "" || dbType < best {
			best = dbType
		}
	}
	if best != "" {
		return providers[best]
	}
	return &sqliteProvider{}
}

// dialectProviderInstance resolves a dialect family to its SQL-assembly
// object (via the family provider).
func dialectProviderInstance(name string) Dialect {
	return familyProviderInstance(name).Dialect()
}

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
	if !isKnownJDBCDialect(def.Dialect) {
		return fmt.Errorf("unknown jdbc dialect: %s", def.Dialect)
	}
	family := familyProviderInstance(def.Dialect)
	jdbcMu.Lock()
	defer jdbcMu.Unlock()
	Register(def.DBType, &jdbcProvider{
		Provider: family,
		dialect:  family.Dialect(),
		def:      def,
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
	if !isKnownJDBCDialect(def.Dialect) {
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

// jdbcProvider adapts one plugin: dialect methods are promoted from the
// embedded family provider, DSN/DriverName come from the plugin definition.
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
	jdbcDialectsMu.Lock()
	entry, ok := jdbcDialects[db]
	jdbcDialectsMu.Unlock()
	if ok {
		def, _ := lookupJDBCPluginConfig(dbType)
		if entry.session == nil {
			entry.session = jdbcbridge.NewMetaSession(entry.cfg, entry.dial)
			entry.cache = &jdbcBrowseCache{}
			jdbcDialects[db] = entry
		}
		family := familyProviderInstance(entry.dialect)
		return &jdbcProvider{
			// family provider handles DDL execution/dumps; browsing (the five
			// Get* methods) is overridden on jdbcProvider via JDBC metadata,
			// SQL assembly rides the dialect object
			Provider: family,
			dialect:  family.Dialect(),
			def:      def,
			session:  entry.session,
			cache:    entry.cache,
		}, nil
	}
	return NewProvider(dbType)
}

// SetupJDBC points the bridge at the app data dir (extracts the embedded
// jar; the plugin jar directory lives next to the executable).
func SetupJDBC(dataDir string) {
	jdbcbridge.SetDataDir(dataDir)
}

// JDBCPluginJarDir returns the executable-side plugin jar directory.
func JDBCPluginJarDir() string {
	return jdbcbridge.PluginJarDir()
}

// JDBCEnsurePluginJarDir creates (if needed) and returns the plugin jar dir.
func JDBCEnsurePluginJarDir() (string, error) {
	return jdbcbridge.EnsurePluginJarDir()
}

// JDBCDetectJava reports the Java runtime for the plugin-management UI.
func JDBCDetectJava() jdbcbridge.JavaEnv {
	return jdbcbridge.DetectJava()
}

// JDBCListPluginJars scans plugins/jdbc for driver jars.
func JDBCListPluginJars() []jdbcbridge.DriverJar {
	return jdbcbridge.ListPluginJars()
}

// JDBCShutdown terminates the shared bridge JVM (app shutdown hook).
func JDBCShutdown() {
	jdbcbridge.Shutdown()
}
