package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	// pgx (stdlib adapter) replaces lib/pq: same database/sql surface and
	// lib/pq-compatible DSN keywords, actively maintained, and — unlike
	// lib/pq — it exposes a custom dial function needed for proxy support.
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/sync/errgroup"
)

type postgresProvider struct{}

// postgresSchemaCache memoises GetTableSchema results per "dbName.tableName".
// The schema-tree panel walks every table on every refresh; without this cache
// each browse issues 3*N serial round-trips even when nothing changed.
var postgresSchemaCache sync.Map

// invalidatePGSchemaCache drops the cached schema for one table so the next
// GetTableSchema re-reads it — every DDL below (columns, indexes, keys) must
// call this or the structure panel keeps showing the pre-DDL shape.
func invalidatePGSchemaCache(dbName, tableName string) {
	postgresSchemaCache.Delete(dbName + "." + tableName)
}

func init() {
	Register("postgres", &postgresProvider{})
}

func (p *postgresProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	if port <= 0 {
		port = 5432
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   fmt.Sprintf("%s:%d", host, port),
		Path:   "/" + dbName,
	}
	q := u.Query()
	// Default to "prefer": encrypted when the server has TLS, plaintext
	// fallback when it doesn't. Callers can override via extraParams
	// (e.g. "sslmode=require" to refuse non-TLS, "sslmode=disable" to
	// force plaintext against self-signed dev servers).
	if _, ok := extraParams["sslmode"]; !ok {
		q.Set("sslmode", "prefer")
	}
	for k, v := range extraParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (p *postgresProvider) Dialect() Dialect {
	return postgresDialectInstance
}

func (p *postgresProvider) DriverName() string {
	return "pgx"
}

// QualifyTable quotes a table identifier that may arrive schema-qualified
// ("sales.orders" from the schema-grouped tree) or bare.
// Column and index names never pass through here — they stay plain Quote.

func (p *postgresProvider) PrepareExec(db execer, dbName string) error {
	return nil
}

// ── Schema discovery ──

// GetDatabases returns only the currently connected database. A PostgreSQL
// connection is bound to a single database and cannot query tables across
// databases, so exposing the whole cluster would let users open other
// databases and see "no tables". To browse a different database, open a new
// connection with that database name.
func (p *postgresProvider) GetDatabases(db *sql.DB) ([]string, error) {
	results, err := queryStrings(db, "SELECT current_database() AS datname")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(results))
	for _, row := range results {
		if row["datname"] != "" {
			names = append(names, row["datname"])
		}
	}
	return names, nil
}

// GetSchemas lists the user namespaces of the connected database
// ). Non-empty return = the tree renders a second level (db → schema →
// tables). System namespaces are filtered; public sorts first.
func (p *postgresProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	results, err := queryStrings(db, `
		SELECT nspname AS schema_name
		FROM pg_namespace
		WHERE nspname NOT IN ('pg_catalog', 'information_schema')
		  AND nspname NOT LIKE 'pg\_%'
		ORDER BY (nspname = 'public') DESC, nspname`)
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}
	names := make([]string, 0, len(results))
	for _, row := range results {
		names = append(names, row["schema_name"])
	}
	return names, nil
}

// tableListBase builds the table listing body shared by GetTables and
// GetTablePage (PostgreSQL flavor). When dbName carries a
// schema qualifier ("db.schema"), only that schema's objects are listed and
// table_name comes back schema-qualified; a bare dbName keeps the legacy
// flat listing that excludes system namespaces.
func (p *postgresProvider) tableListBase(dbName string) (string, []any, int) {
	_, schema := splitDbNode(dbName)
	var args []any
	filter, nameExpr := ` AND n.nspname NOT IN ('pg_catalog', 'information_schema')`, "c.relname AS table_name"
	if schema != "" {
		filter = " AND n.nspname = $1"
		args = append(args, schema)
		nameExpr = "n.nspname || '.' || c.relname AS table_name"
	}
	base := `
		SELECT ` + nameExpr + `,
		       CASE WHEN c.relkind = 'v' THEN 'VIEW' ELSE 'BASE TABLE' END AS table_type,
		       COALESCE(obj_description(c.oid, 'pg_class'), '') AS table_comment
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v')` + filter
	return base, args, len(args) + 1
}

func (p *postgresProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	base, args, _ := p.tableListBase(dbName)
	return pgListTables(db, base, args)
}

// pgListTables runs a fully-built table-listing body (see tableListBase) and
// maps the rows. It is package-level so dialect subclasses that extend the
// listing filter can share the mapping — inherited methods would otherwise
// resolve tableListBase against the embedded PostgreSQL receiver, never the
// override.
func pgListTables(db *sql.DB, base string, args []any) ([]TableInfo, error) {
	results, err := queryStrings(db, base+"\n\t\tORDER BY c.relname", args...)
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["table_type"] == "VIEW" {
			tp = "view"
		}
		infos = append(infos, TableInfo{
			Name:    row["table_name"],
			Type:    tp,
			Comment: row["table_comment"],
		})
	}
	return infos, nil
}

func (p *postgresProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	base, baseArgs, next := p.tableListBase(dbName)
	return pgListTablesPage(db, base, baseArgs, next, query, offset, limit)
}

// pgListTablesPage runs one ordered page of a fully-built table-listing body
// with an optional name filter; see pgListTables for why it is package-level.
// Placeholder numbers continue after the schema arg ($1 when the node is
// "db.schema"); the driver maps $N positionally, so numbering must stay
// contiguous and unique per statement.
func pgListTablesPage(db *sql.DB, base string, baseArgs []any, next int, query string, offset, limit int) ([]TableInfo, int, error) {

	countSQL := "SELECT COUNT(*) AS n FROM (" + base + ") c"
	countArgs := append([]any{}, baseArgs...)
	if query != "" {
		countSQL += fmt.Sprintf(" WHERE table_name ILIKE $%d", next)
		countArgs = append(countArgs, "%"+query+"%")
	}
	countRows, err := queryStrings(db, countSQL, countArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("count tables: %w", err)
	}
	total := 0
	if len(countRows) > 0 {
		total, _ = strconv.Atoi(countRows[0]["n"])
	}

	pageSQL := "SELECT table_name, table_type, table_comment FROM (" + base + ") c"
	pageArgs := append([]any{}, baseArgs...)
	if query != "" {
		pageSQL += fmt.Sprintf(" WHERE table_name ILIKE $%d", next)
		pageArgs = append(pageArgs, "%"+query+"%")
		pageSQL += fmt.Sprintf(" ORDER BY table_name LIMIT $%d OFFSET $%d", next+1, next+2)
		pageArgs = append(pageArgs, limit, offset)
	} else {
		pageSQL += fmt.Sprintf(" ORDER BY table_name LIMIT $%d OFFSET $%d", next, next+1)
		pageArgs = append(pageArgs, limit, offset)
	}
	results, err := queryStrings(db, pageSQL, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("get tables page: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["table_type"] == "VIEW" {
			tp = "view"
		}
		infos = append(infos, TableInfo{
			Name:    row["table_name"],
			Type:    tp,
			Comment: row["table_comment"],
		})
	}
	return infos, total, nil
}

func (p *postgresProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	cacheKey := dbName + "." + tableName
	if cached, ok := postgresSchemaCache.Load(cacheKey); ok {
		return cached.(*SchemaResult), nil
	}

	// the tree hands out schema-qualified names ("sales.orders");
	// split and filter by namespace so same-named tables in different schemas
	// resolve correctly.
	schema, table := splitQualifiedName(tableName)
	var (
		colRows []map[string]string
		pkRows  []map[string]string
		idxRows []map[string]string
	)
	g, _ := errgroup.WithContext(context.Background())
	g.Go(func() error {
		colFilter, colArgs := "", []any{table}
		if schema != "" {
			colFilter = " AND c.table_schema = $2"
			colArgs = append(colArgs, schema)
		}
		r, err := queryStrings(db,
			`SELECT c.column_name, c.data_type, c.is_nullable, c.column_default,
			        c.is_identity, COALESCE(pgd.description, '') AS column_comment
			 FROM information_schema.columns c
			 LEFT JOIN pg_catalog.pg_statio_all_tables st
			   ON c.table_schema = st.schemaname AND c.table_name = st.relname
			 LEFT JOIN pg_catalog.pg_description pgd
			   ON pgd.objoid = st.relid AND pgd.objsubid = c.ordinal_position
			 WHERE c.table_name = $1`+colFilter+`
			 ORDER BY c.ordinal_position`,
			colArgs...,
		)
		if err != nil {
			return fmt.Errorf("get columns: %w", err)
		}
		colRows = r
		return nil
	})
	g.Go(func() error {
		pkQuery, pkArgs := "SELECT a.attname FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey) WHERE i.indrelid = $1::regclass AND i.indisprimary", []any{table}
		if schema != "" {
			pkQuery = "SELECT a.attname FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey) JOIN pg_class t ON t.oid = i.indrelid JOIN pg_namespace n ON n.oid = t.relnamespace WHERE t.relname = $1 AND n.nspname = $2 AND i.indisprimary"
			pkArgs = []any{table, schema}
		}
		r, err := queryStrings(db, pkQuery, pkArgs...)
		if err != nil {
			return nil // PKs are non-fatal like before
		}
		pkRows = r
		return nil
	})
	g.Go(func() error {
		idxQuery := "SELECT i.relname AS index_name, ix.indisunique AS is_unique, ix.indisprimary AS is_primary, a.attname AS column_name FROM pg_class t JOIN pg_index ix ON t.oid = ix.indrelid JOIN pg_class i ON i.oid = ix.indexrelid JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = ANY(ix.indkey) JOIN pg_namespace n ON n.oid = t.relnamespace WHERE t.relname = $1"
		idxArgs := []any{table}
		if schema != "" {
			idxQuery += " AND n.nspname = $2"
			idxArgs = append(idxArgs, schema)
		}
		r, err := queryStrings(db, idxQuery+" ORDER BY i.relname, a.attnum", idxArgs...)
		if err != nil {
			return fmt.Errorf("get indexes: %w", err)
		}
		idxRows = r
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	columns := make([]ColumnInfo, 0, len(colRows))
	for _, row := range colRows {
		nullable := row["is_nullable"] == "YES"
		defVal := row["column_default"]
		defaultType := "none"
		if defVal == "" && nullable {
			defaultType = "null"
			defVal = "NULL"
		} else if defVal != "" {
			defaultType = "value"
		}
		// SERIAL/IDENTITY columns are server-assigned (nextval default or
		// GENERATED AS IDENTITY): flag them "auto" so the insert-row dialog
		// excludes them — an explicit value would be rejected.
		if row["is_identity"] == "YES" || strings.HasPrefix(defVal, "nextval(") {
			defaultType = "auto"
			defVal = ""
		}
		columns = append(columns, ColumnInfo{
			Name:        row["column_name"],
			Type:        row["data_type"],
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
			IsPrimary:   false,
			Comment:     row["column_comment"],
		})
	}

	for _, row := range pkRows {
		for i := range columns {
			if columns[i].Name == row["attname"] {
				columns[i].IsPrimary = true
			}
		}
	}

	idxMap := make(map[string]*IndexInfo)
	var idxOrder []string
	for _, row := range idxRows {
		name := row["index_name"]
		if _, ok := idxMap[name]; !ok {
			idxMap[name] = &IndexInfo{
				Name:      name,
				Columns:   []string{},
				Unique:    row["is_unique"] == "t",
				IsPrimary: row["is_primary"] == "t",
			}
			idxOrder = append(idxOrder, name)
		}
		idxMap[name].Columns = append(idxMap[name].Columns, row["column_name"])
	}

	indexes := make([]IndexInfo, 0, len(idxOrder))
	for _, name := range idxOrder {
		indexes = append(indexes, *idxMap[name])
	}

	result := &SchemaResult{Columns: columns, Indexes: indexes}
	postgresSchemaCache.Store(cacheKey, result)
	return result, nil
}

// ── DDL hooks ──

// ProbeCreateDatabase implements the createDatabaseProber hook: the tree's
// new-database dialog sends composite "db.schema" names, and a pre-existing
// database is tolerated when only its schema is missing.
func (p *postgresProvider) ProbeCreateDatabase(db *sql.DB, dbName string) (bool, bool, error) {
	useDb, schema := splitDbNode(dbName)
	var dbCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pg_database WHERE datname = $1`, useDb).Scan(&dbCount); err != nil {
		return false, false, err
	}
	if dbCount == 0 {
		return false, false, nil
	}
	if schema == "" {
		return true, false, nil
	}
	var schemaCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pg_namespace WHERE nspname = $1`, schema).Scan(&schemaCount); err != nil {
		return true, false, err
	}
	return true, schemaCount > 0, nil
}

// InvalidateTableSchema implements the tableSchemaCacheInvalidator hook:
// column and index DDL drop the cached schema entry so the next
// GetTableSchema re-reads the server.
func (p *postgresProvider) InvalidateTableSchema(dbName, tableName string) {
	invalidatePGSchemaCache(dbName, tableName)
}
