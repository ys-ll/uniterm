package database

import (
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	_ "github.com/microsoft/go-mssqldb"
)

type sqlserverProvider struct{}

func init() {
	Register("sqlserver", &sqlserverProvider{})
}

func (p *sqlserverProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	// A named instance ("server\instance") must not go into url.URL.Host:
	// url.URL.String() escapes the backslash to %5C and the driver's
	// url.Parse then rejects the DSN. The driver instead expects the
	// instance as the URL path (sqlserver://host/instance). With an
	// instance and no explicit port, omit the port so the driver resolves
	// the instance's dynamic port via SQL Browser (a forced 1433 would
	// bypass the Browser and almost always fail).
	u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(user, password)}
	if server, instance, found := strings.Cut(host, `\`); found {
		u.Path = "/" + instance
		host = server
	} else if port <= 0 {
		port = 1433
	}
	if port > 0 {
		u.Host = fmt.Sprintf("%s:%d", host, port)
	} else {
		u.Host = host
	}
	q := u.Query()
	if dbName != "" {
		q.Set("database", dbName)
	}
	q.Set("encrypt", "disable")
	q.Set("dial timeout", "10")
	q.Set("connection timeout", "30")
	for k, v := range extraParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (p *sqlserverProvider) Dialect() Dialect {
	return sqlserverDialectInstance
}

func (p *sqlserverProvider) DriverName() string {
	return "sqlserver"
}

// splitQualifiedName splits a possibly schema-qualified identifier on its
// LAST dot: "sales.employees" → ("sales", "employees"); "employees" →
// ("", "employees"). The last-dot rule keeps database names that legally
// contain a dot intact ("my.db.sales" → ("my.db", "sales")). Identifiers
// whose base part contains a dot are out of scope for the tree encoding
// .
func splitQualifiedName(name string) (qualifier, base string) {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}

// splitDbNode splits a tree node name into database and optional schema
// qualifier. Bare database nodes ("shop") yield schema "" — this is the
// dbName-side counterpart of splitQualifiedName, where a bare name means
// "database only", not "schema-less table".
func splitDbNode(dbName string) (db, schema string) {
	db, schema = splitQualifiedName(dbName)
	if db == "" {
		db = schema
		schema = ""
	}
	return db, schema
}

// QualifyTable quotes a table identifier that may arrive schema-qualified
// ("sales.employees" from the schema-grouped tree) or bare ("employees" from
// the degraded flat listing). Dialects whose tables are never qualified keep
// the Provider-interface default of plain Quote.

func (p *sqlserverProvider) PrepareExec(db execer, dbName string) error {
	return sqlserverDialectInstance.PrepareConn(db, dbName)
}

// DefaultTableQuery and PagedTableQuery page arbitrary table rows with a
// ROW_NUMBER wrap instead of OFFSET/FETCH: the latter is SQL Server 2012+
// syntax and a SQL Server 2008 server rejects it outright. The synthetic
// __RN__ column stays visible here — unlike the DBBrowseTable path there
// is no post-scan strip, so users who run the pre-filled SQL by hand see
// it; it keeps the query self-contained and 2005+ compatible. Like the
// previous ORDER BY (SELECT NULL), rows carry no stable order, so pages
// may repeat or skip rows across queries — parity with the OFFSET
// version.
func (p *sqlserverProvider) pagedSelect(table string, limit, offset int) string {
	return fmt.Sprintf(
		`SELECT * FROM (SELECT q_.*, ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS __RN__ FROM (%s) q_) __paged WHERE __RN__ > %d AND __RN__ <= %d`,
		"SELECT * FROM "+table, offset, offset+limit,
	)
}

func (p *sqlserverProvider) qualifiedTable(tableName string) string {
	return p.Dialect().QualifyTable(tableName)
}

// ── CRUD ──
//
// InsertRow/UpdateRow/DeleteRow go through execPrepared so that:
//   - USE [dbName] and the actual statement run on the same pooled conn
//     (DB-10, AUDIT-database-10). Previously each CRUD call issued a
//     `USE [db];\n...` multi-statement batch; the driver handles it but
//     the pool could still split work across conns for the trailing USE.
//   - context propagation is consistent with the other providers.
//
// withUse is intentionally not prepended here — execPrepared already calls
// PrepareExec, which issues USE [dbName] on the pinned connection.

// ── Capabilities ──

// ── Schema discovery ──

// GetDatabases returns the bare user-database names; the tree fetches each
// database's schemas via GetSchemas and renders the second level.

func (p *sqlserverProvider) GetDatabases(db *sql.DB) ([]string, error) {
	results, err := queryStrings(db, `
		SELECT name FROM sys.databases
		WHERE name NOT IN ('master','tempdb','model','msdb')
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(results))
	for _, row := range results {
		names = append(names, row["name"])
	}
	return names, nil
}

// GetSchemas lists every user schema of a database, including schemas that
// do not own any table or view yet — a schema the user just created must
// appear in the tree before it holds a table . Fixed
// database roles (db_*) and system schemas are filtered out; dbo stays,
// matching SSMS expectations. dbName is a REAL database name (possibly
// containing dots) from GetDatabases, so it must not go through withUse —
// that splits composite NODE names from the tree.
func (p *sqlserverProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	schemaSQL := `
		SELECT s.name AS schema_name
		FROM sys.schemas s
		WHERE s.name NOT IN ('sys', 'guest', 'INFORMATION_SCHEMA')
		  AND s.name NOT LIKE 'db[_]%'
		ORDER BY s.name`
	results, err := queryStrings(db, fmt.Sprintf("USE %s;\n%s", p.Dialect().Quote(dbName), schemaSQL))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(results))
	for _, row := range results {
		names = append(names, row["schema_name"])
	}
	return names, nil
}

func (p *sqlserverProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	// A composite "db.schema" node lists only its own schema's
	// objects, and object names come back schema-qualified ("sales.orders")
	// so every downstream binding keeps working without signature changes.
	// A bare dbName (degraded node) keeps the legacy flat listing.
	base, args, _ := p.tableListBase(dbName)
	query := base + "\n\t\tORDER BY table_name"

	results, err := queryStrings(db, p.withUse(dbName, query), args...)
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["type_desc"] == "VIEW" {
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

// tableListBase builds the tables-UNION-views listing body shared by
// GetTables and GetTablePage. When dbName carries a schema qualifier
// ("db.schema"), only that schema's objects are listed and
// table_name comes back schema-qualified; a bare dbName keeps the legacy
// flat listing with unqualified names (degraded/permission-fallback nodes).
func (p *sqlserverProvider) tableListBase(dbName string) (string, []any, int) {
	_, schema := splitDbNode(dbName)
	var args []any
	// Build each UNION half from its own alias so the views half can never
	// reference the tables alias (regression: t.name leaked into the views
	// SELECT and broke every schema-filtered listing).
	half := func(from, alias, kind string) string {
		sel := alias + ".name AS table_name"
		join, where := "", "WHERE "+alias+".is_ms_shipped = 0"
		if schema != "" {
			sel = "s.name + N'.' + " + alias + ".name AS table_name"
			join = "\n\t\tJOIN sys.schemas s ON s.schema_id = " + alias + ".schema_id" +
				"\n\t\t  AND s.name = @p1"
			where += " AND s.name = @p1"
		}
		return `
		SELECT ` + sel + `, ` + kind + ` AS type_desc,
		       ISNULL(CONVERT(nvarchar(4000), ep.value), '') AS table_comment
		FROM ` + from + `
		LEFT JOIN sys.extended_properties ep
		  ON ep.major_id = ` + alias + `.object_id AND ep.minor_id = 0 AND ep.name = N'MS_Description'` + join + `
		` + where
	}
	if schema != "" {
		args = append(args, schema)
	}
	base := half("sys.tables t", "t", "'TABLE'") + `
		UNION ALL` + half("sys.views v", "v", "'VIEW'")
	return base, args, len(args) + 1
}

func (p *sqlserverProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	base, baseArgs, next := p.tableListBase(dbName)

	countArgs := append([]any{}, baseArgs...)
	countSQL := "SELECT COUNT(*) AS n FROM (" + base + ") t"
	if query != "" {
		countSQL += fmt.Sprintf(" WHERE table_name LIKE @p%d", next)
		countArgs = append(countArgs, "%"+query+"%")
	}
	countRows, err := queryStrings(db, p.withUse(dbName, countSQL), countArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("count tables: %w", err)
	}
	total := 0
	if len(countRows) > 0 {
		total, _ = strconv.Atoi(countRows[0]["n"])
	}

	// ROW_NUMBER() paging instead of OFFSET/FETCH: the latter is SQL
	// Server 2012+ syntax and a SQL Server 2008 server rejects it, leaving
	// the tree stuck on "loading all tables" on old instances.
	// ROW_NUMBER() OVER works on SQL Server 2005+ and, unlike the data-grid
	// path, the row number can be stripped here because the column list is
	// known and the rn order (ORDER BY table_name) is deterministic.
	pageInner := "SELECT table_name, type_desc, table_comment, ROW_NUMBER() OVER (ORDER BY table_name) AS __rn FROM (" + base + ") t"
	pageArgs := append([]any{}, baseArgs...)
	if query != "" {
		pageInner += fmt.Sprintf(" WHERE table_name LIKE @p%d", next)
		pageArgs = append(pageArgs, "%"+query+"%")
	}
	pageSQL := fmt.Sprintf(
		"SELECT table_name, type_desc, table_comment FROM (%s) __paged WHERE __rn BETWEEN @p%d AND @p%d",
		pageInner, len(pageArgs)+1, len(pageArgs)+2,
	)
	pageArgs = append(pageArgs, offset+1, offset+limit)
	results, err := queryStrings(db, p.withUse(dbName, pageSQL), pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("get tables page: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["type_desc"] == "VIEW" {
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

func (p *sqlserverProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	schema, table := splitQualifiedName(tableName)
	colWhere, colArgs := "WHERE TABLE_NAME = @p1", []any{table}
	if schema != "" {
		colWhere += " AND TABLE_SCHEMA = @p2"
		colArgs = append(colArgs, schema)
	}
	colRows, err := queryStrings(db, p.withUse(dbName, `
		SELECT c.COLUMN_NAME, c.DATA_TYPE, c.IS_NULLABLE, c.COLUMN_DEFAULT,
		       c.CHARACTER_MAXIMUM_LENGTH, c.NUMERIC_PRECISION, c.NUMERIC_SCALE,
		       COLUMNPROPERTY(OBJECT_ID(QUOTENAME(c.TABLE_SCHEMA) + '.' + QUOTENAME(c.TABLE_NAME)), c.COLUMN_NAME, 'IsIdentity') AS IS_IDENTITY
		FROM INFORMATION_SCHEMA.COLUMNS c
		`+colWhere+`
		ORDER BY c.ORDINAL_POSITION`), colArgs...)
	if err != nil {
		return nil, fmt.Errorf("get columns: %w", err)
	}

	pkRows, err := queryStrings(db, p.withUse(dbName, `
		SELECT kcu.COLUMN_NAME
		FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
		JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
		  ON tc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME
		  AND tc.TABLE_NAME = kcu.TABLE_NAME
		WHERE tc.CONSTRAINT_TYPE = 'PRIMARY KEY'
		  AND tc.TABLE_NAME = @p1
		  AND tc.TABLE_SCHEMA = @p2`), table, schema)
	pkCols := make(map[string]bool)
	if err == nil {
		for _, row := range pkRows {
			pkCols[row["COLUMN_NAME"]] = true
		}
	}

	columns := make([]ColumnInfo, 0, len(colRows))
	for _, row := range colRows {
		nullable := row["IS_NULLABLE"] == "YES"
		defVal := row["COLUMN_DEFAULT"]
		defaultType := "none"
		if defVal == "" {
			if nullable {
				defaultType = "null"
				defVal = "NULL"
			}
		} else {
			defVal = strings.Trim(defVal, "()")
			defaultType = "value"
		}
		// IDENTITY(1,1) columns are server-assigned: flag them "auto" so the
		// insert-row dialog excludes them (explicit values are rejected).
		if row["IS_IDENTITY"] == "1" {
			defaultType = "auto"
		}

		dataType := row["DATA_TYPE"]
		typeStr := sqlserverFormatType(dataType, row["CHARACTER_MAXIMUM_LENGTH"], row["NUMERIC_PRECISION"], row["NUMERIC_SCALE"])

		columns = append(columns, ColumnInfo{
			Name:        row["COLUMN_NAME"],
			Type:        typeStr,
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
			IsPrimary:   pkCols[row["COLUMN_NAME"]],
		})
	}

	idxWhere, idxArgs := "WHERE t.name = @p1", []any{table}
	if schema != "" {
		idxWhere += " AND s.name = @p2"
		idxArgs = append(idxArgs, schema)
	}
	idxRows, err := queryStrings(db, p.withUse(dbName, `
		SELECT i.name AS index_name, i.is_unique, i.is_primary_key, c.name AS column_name
		FROM sys.indexes i
		JOIN sys.index_columns ic ON i.object_id = ic.object_id AND i.index_id = ic.index_id
		JOIN sys.columns c ON ic.object_id = c.object_id AND ic.column_id = c.column_id
		JOIN sys.tables t ON i.object_id = t.object_id
		JOIN sys.schemas s ON s.schema_id = t.schema_id
		`+idxWhere+`
		ORDER BY i.name, ic.key_ordinal`), idxArgs...)
	if err != nil {
		return nil, fmt.Errorf("get indexes: %w", err)
	}

	idxMap := make(map[string]*IndexInfo)
	var idxOrder []string
	for _, row := range idxRows {
		name := row["index_name"]
		if _, ok := idxMap[name]; !ok {
			idxMap[name] = &IndexInfo{
				Name:      name,
				Columns:   []string{},
				Unique:    row["is_unique"] == "1" || row["is_unique"] == "true",
				IsPrimary: row["is_primary_key"] == "1" || row["is_primary_key"] == "true",
			}
			idxOrder = append(idxOrder, name)
		}
		idxMap[name].Columns = append(idxMap[name].Columns, row["column_name"])
	}

	indexes := make([]IndexInfo, 0, len(idxOrder))
	for _, name := range idxOrder {
		indexes = append(indexes, *idxMap[name])
	}

	return &SchemaResult{Columns: columns, Indexes: indexes}, nil
}

// ── Helpers ──

// withUse prepends a USE [dbName] statement to the query so that it
// always runs against the correct database, regardless of which connection
// the pool picks. This is the SQL Server equivalent of MySQL's
// SHOW FULL TABLES FROM `dbName` — both schema-discovery queries and
// parameterised CRUD use it because SQL Server's sys.* / INFORMATION_SCHEMA
// views are database-scoped.
func (p *sqlserverProvider) withUse(dbName, query string) string {
	if dbName == "" {
		return query
	}
	// Composite "db.schema" node names carry a schema
	// qualifier a USE statement cannot express — switch the database part only.
	useDb, _ := splitDbNode(dbName)
	return fmt.Sprintf("USE %s;\n%s", p.Dialect().Quote(useDb), query)
}

// (buildColumnSQL moved to dialect_sqlserver.go — DDL assembly lives on the
// dialect layer)

func sqlserverFormatType(dataType, charMaxLen, numericPrecision, numericScale string) string {
	switch strings.ToUpper(dataType) {
	case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR", "VARBINARY", "BINARY":
		if charMaxLen != "" && charMaxLen != "-1" {
			return fmt.Sprintf("%s(%s)", dataType, charMaxLen)
		} else if charMaxLen == "-1" {
			return fmt.Sprintf("%s(MAX)", dataType)
		}
	case "DECIMAL", "NUMERIC":
		if numericPrecision != "" && numericScale != "" {
			return fmt.Sprintf("%s(%s,%s)", dataType, numericPrecision, numericScale)
		} else if numericPrecision != "" {
			return fmt.Sprintf("%s(%s)", dataType, numericPrecision)
		}
	}
	return dataType
}

var sqlserverTypes = []string{
	"BIT",
	"TINYINT", "SMALLINT", "INT", "BIGINT",
	"FLOAT", "REAL", "DECIMAL(10,2)", "NUMERIC(10,2)", "MONEY", "SMALLMONEY",
	"CHAR(1)", "VARCHAR(255)", "VARCHAR(MAX)", "NVARCHAR(255)", "NVARCHAR(MAX)",
	"TEXT", "NTEXT",
	"BINARY(1)", "VARBINARY(255)", "VARBINARY(MAX)",
	"DATE", "TIME", "DATETIME", "DATETIME2", "SMALLDATETIME", "DATETIMEOFFSET",
	"UNIQUEIDENTIFIER",
}

var sqlserverIntTypes = []string{
	"TINYINT", "SMALLINT", "INT", "BIGINT",
}

// ── DDL hooks ──

// ProbeCreateDatabase implements the createDatabaseProber hook: a
// pre-existing database is tolerated when only the requested schema is
// missing; the schema probe runs inside the database the node names.
func (p *sqlserverProvider) ProbeCreateDatabase(db *sql.DB, dbName string) (bool, bool, error) {
	useDb, schema := splitDbNode(dbName)
	var dbCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sys.databases WHERE name = @p1`, useDb).Scan(&dbCount); err != nil {
		return false, false, err
	}
	if dbCount == 0 {
		return false, false, nil
	}
	if schema == "" {
		return true, false, nil
	}
	var schemaCount int
	if err := db.QueryRow(p.withUse(useDb, `SELECT COUNT(*) FROM sys.schemas WHERE name = @p1`), schema).Scan(&schemaCount); err != nil {
		return true, false, err
	}
	return true, schemaCount > 0, nil
}

// RunDropDatabase implements the dropDatabaseRunner hook: the single-user
// takeover is best-effort — its failure must not stop the drop.
func (p *sqlserverProvider) RunDropDatabase(db *sql.DB, dbName string, stmts []string) error {
	_, _ = db.Exec(stmts[0])
	_, err := db.Exec(stmts[1])
	return err
}
