package database

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type TableFilter struct {
	Column string `json:"column"`
	Op     string `json:"op"` // contains, equals, startsWith, isNull, isNotNull
	Value  string `json:"value"`
}

type TableSort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

type BrowseOptions struct {
	Filters []TableFilter `json:"filters"`
	Sorts   []TableSort   `json:"sorts"`
	Limit   int           `json:"limit"`
	Offset  int           `json:"offset"`
}

type RowUpdate struct {
	Set   map[string]any `json:"set"`
	Where map[string]any `json:"where"`
}

type CSVColumnMapping struct {
	SourceIndex int    `json:"sourceIndex"`
	Target      string `json:"target"`
}

type CSVPreview struct {
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

func browseTableColumns(p Provider, db *sql.DB, dbName, tableName string) (map[string]bool, error) {
	schema, err := p.GetTableSchema(db, dbName, tableName)
	if err != nil {
		return nil, err
	}
	if schema == nil || len(schema.Columns) == 0 {
		return nil, fmt.Errorf("table %q has no discoverable columns", tableName)
	}
	cols := make(map[string]bool, len(schema.Columns))
	for _, col := range schema.Columns {
		cols[col.Name] = true
	}
	return cols, nil
}

func requireColumn(cols map[string]bool, name string) error {
	if !cols[name] {
		return fmt.Errorf("unknown column %q", name)
	}
	return nil
}

func placeholder(driver string, index int) string {
	switch driver {
	case "postgres", "pgx": // lib/pq legacy name and the pgx stdlib driver
		return fmt.Sprintf("$%d", index)
	case "sqlserver":
		return fmt.Sprintf("@p%d", index)
	case "oracle":
		return fmt.Sprintf(":%d", index)
	default:
		return "?"
	}
}

func textCast(driver, quotedColumn string) string {
	switch driver {
	case "mysql":
		return "CAST(" + quotedColumn + " AS CHAR)"
	case "clickhouse":
		return "CAST(" + quotedColumn + " AS String)"
	case "sqlserver":
		return "CAST(" + quotedColumn + " AS NVARCHAR(MAX))"
	case "oracle":
		return "CAST(" + quotedColumn + " AS VARCHAR2(4000))"
	case "dm":
		return "CAST(" + quotedColumn + " AS VARCHAR(4000))"
	case "gbase8s":
		// Informix: plain VARCHAR in a CAST needs a length and truncates at
		// it; LVARCHAR has no such cap.
		return "CAST(" + quotedColumn + " AS LVARCHAR)"
	default:
		return "CAST(" + quotedColumn + " AS TEXT)"
	}
}

// likeEscapeChar returns the LIKE escape character for a driver. ClickHouse
// supports no ESCAPE clause and always treats a backslash as the escape
// character.
func likeEscapeChar(driver string) string {
	if driver == "clickhouse" {
		return "\\"
	}
	return "!"
}

// hasEscapeClause reports whether the driver accepts an explicit ESCAPE
// suffix on LIKE.
func hasEscapeClause(driver string) bool {
	return driver != "clickhouse"
}

func likeLiteral(s, esc string) string {
	s = strings.ReplaceAll(s, esc, esc+esc)
	s = strings.ReplaceAll(s, "%", esc+"%")
	return strings.ReplaceAll(s, "_", esc+"_")
}

func buildBrowseSQL(p Provider, dbName, tableName string, cols map[string]bool, opts BrowseOptions, selectList string) (string, []any, error) {
	if opts.Limit <= 0 || opts.Limit > 1000 || opts.Offset < 0 || len(opts.Filters) > 20 || len(opts.Sorts) > 10 {
		return "", nil, errors.New("invalid browse options")
	}
	var args []any
	var predicates []string
	for _, f := range opts.Filters {
		if err := requireColumn(cols, f.Column); err != nil {
			return "", nil, err
		}
		col := p.Dialect().Quote(f.Column)
		switch f.Op {
		case "isNull":
			predicates = append(predicates, col+" IS NULL")
		case "isNotNull":
			predicates = append(predicates, col+" IS NOT NULL")
		case "equals":
			args = append(args, f.Value)
			predicates = append(predicates, col+" = "+p.Dialect().Placeholder(len(args)))
		case "contains", "startsWith":
			esc := likeEscapeChar(p.Dialect().Name())
			value := likeLiteral(f.Value, esc)
			if f.Op == "contains" {
				value = "%" + value + "%"
			} else {
				value += "%"
			}
			args = append(args, value)
			escape := ""
			if hasEscapeClause(p.Dialect().Name()) {
				escape = " ESCAPE '!'"
			}
			predicates = append(predicates, "LOWER("+textCast(p.Dialect().Name(), col)+") LIKE LOWER("+p.Dialect().Placeholder(len(args))+")"+escape)
		default:
			return "", nil, fmt.Errorf("unsupported filter operator %q", f.Op)
		}
	}
	var order []string
	seen := map[string]bool{}
	for _, s := range opts.Sorts {
		if err := requireColumn(cols, s.Column); err != nil {
			return "", nil, err
		}
		if seen[s.Column] {
			return "", nil, fmt.Errorf("duplicate sort column %q", s.Column)
		}
		seen[s.Column] = true
		direction := " ASC"
		if s.Desc {
			direction = " DESC"
		}
		order = append(order, p.Dialect().Quote(s.Column)+direction)
	}
	columns := "*"
	if selectList != "" {
		columns = selectList
	}
	query := "SELECT " + columns + " FROM " + p.Dialect().QualifiedTable(dbName, tableName)
	if len(predicates) > 0 {
		query += " WHERE " + strings.Join(predicates, " AND ")
	}
	// The SQL Server branch must not carry a top-level ORDER BY: T-SQL
	// rejects ORDER BY inside a derived table unless TOP/OFFSET is present,
	// so the row number's OVER clause carries the ordering instead.
	if len(order) > 0 && p.Dialect().Name() != "sqlserver" {
		query += " ORDER BY " + strings.Join(order, ", ")
	}
	// Fetch one extra row to determine whether a next page exists.
	limit := opts.Limit + 1
	switch p.Dialect().Name() {
	case "sqlserver":
		// ROW_NUMBER wrap instead of OFFSET/FETCH: the latter is SQL Server
		// 2012+ syntax and a SQL Server 2008 server rejects it outright, so
		// table data could not be browsed on old instances. Same
		// synthetic-column scheme as the Oracle 11g branch; stripped from
		// the result after the scan.
		over := strings.Join(order, ", ")
		if over == "" {
			over = "(SELECT NULL)"
		}
		query = sqlserverPagingWrap(query, over, opts.Offset, limit)
	case "oracle":
		// OFFSET ... FETCH NEXT requires 12c+; ROWNUM wrapping also works on
		// 11g. The synthetic row-number column is stripped after the scan.
		query = oraclePagingWrap(query, opts.Offset, limit)
	default:
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, opts.Offset)
	}
	return query, args, nil
}

// rowNumberPagingColumn is the synthetic row-number column shared by the
// SQL Server and Oracle pagination wraps; stripped from the result before
// display.
const rowNumberPagingColumn = "__RN__"

// oraclePagingWrap paginates a complete SELECT with ROWNUM. OFFSET ... FETCH
// NEXT requires Oracle 12c+, so 11g needs this wrap instead; it works on
// modern releases as well. stripRowNumberPagingColumn removes the synthetic
// column from the result.
func oraclePagingWrap(query string, offset, limit int) string {
	return fmt.Sprintf(
		`SELECT * FROM (SELECT q_.*, ROWNUM %s FROM (%s) q_ WHERE ROWNUM <= %d) WHERE %s > %d`,
		`"`+rowNumberPagingColumn+`"`, query, offset+limit, `"`+rowNumberPagingColumn+`"`, offset)
}

// sqlserverPagingWrap paginates a complete SELECT with ROW_NUMBER, the
// SQL Server 2005-compatible replacement for OFFSET/FETCH (2012+ syntax,
// rejected by SQL Server 2008 — see buildBrowseSQL's sqlserver branch).
// The synthetic row-number column is stripped from the result afterwards
// (same scheme as the Oracle 11g branch). overClause supplies the paging
// order because T-SQL does not allow ORDER BY inside a derived table
// without TOP.
func sqlserverPagingWrap(query, overClause string, offset, limit int) string {
	return fmt.Sprintf(
		`SELECT * FROM (SELECT q_.*, ROW_NUMBER() OVER (ORDER BY %s) AS %s FROM (%s) q_) __paged WHERE %s > %d AND %s <= %d`,
		overClause, rowNumberPagingColumn, query, rowNumberPagingColumn, offset, rowNumberPagingColumn, offset+limit)
}

// stripRowNumberPagingColumn removes the synthetic pagination column from a
// result grid (see buildBrowseSQL's sqlserver and oracle branches).
func stripRowNumberPagingColumn(result *QueryResult) {
	cols := make([]QueryResultColumn, 0, len(result.Columns))
	for _, c := range result.Columns {
		if !strings.EqualFold(c.Name, rowNumberPagingColumn) {
			cols = append(cols, c)
		}
	}
	result.Columns = cols
	for _, row := range result.Rows {
		delete(row, rowNumberPagingColumn)
	}
}

func BrowseTable(p Provider, db *sql.DB, dbName, tableName string, opts BrowseOptions) (*QueryResult, error) {
	// The column map is only needed to validate filter/sort columns. The default
	// browse (no filters, no sorts) does not reference it, so skip the expensive
	// GetTableSchema round-trip entirely — the frontend already loaded the schema
	// when the table was opened (§loadSchema). This avoids duplicate schema queries
	// that prolong the slow Oracle 11g load and stress the connection pool.
	var (
		cols map[string]bool
		err  error
	)
	if len(opts.Filters) > 0 || len(opts.Sorts) > 0 {
		cols, err = browseTableColumns(p, db, dbName, tableName)
		if err != nil {
			return nil, err
		}
	}
	// Aggregate-state columns (ClickHouse AggregateFunction) fail to decode in
	// a plain SELECT *; providers implementing the optional rewriter swap in an
	// explicit list that finalizes those columns. Lookup failure keeps SELECT *.
	var selectList string
	if rw, ok := p.(AggregateStateRewriter); ok {
		selectList = rw.BrowseSelectList(db, dbName, tableName)
	}
	query, args, err := buildBrowseSQL(p, dbName, tableName, cols, opts, selectList)
	if err != nil {
		return nil, err
	}
	result, err := executeQueryArgs(p, db, dbName, query, args)
	if err != nil {
		return nil, err
	}
	if p.Dialect().Name() == "oracle" || p.Dialect().Name() == "sqlserver" {
		stripRowNumberPagingColumn(result)
	}
	result.HasMore = len(result.Rows) > opts.Limit
	if result.HasMore {
		result.Rows = result.Rows[:opts.Limit]
	}
	return result, nil
}

func buildUpdateSQL(d Dialect, dbName, tableName string, cols map[string]bool, update RowUpdate) (string, []any, error) {
	if len(update.Set) == 0 || len(update.Where) == 0 {
		return "", nil, errors.New("update requires values and a primary key")
	}
	var args []any
	var assignments, predicates []string
	for _, col := range sortedKeys(update.Set) {
		if err := requireColumn(cols, col); err != nil {
			return "", nil, err
		}
		args = append(args, update.Set[col])
		assignments = append(assignments, d.Quote(col)+" = "+d.Placeholder(len(args)))
	}
	for _, col := range sortedKeys(update.Where) {
		if err := requireColumn(cols, col); err != nil {
			return "", nil, err
		}
		if update.Where[col] == nil {
			predicates = append(predicates, d.Quote(col)+" IS NULL")
		} else {
			args = append(args, update.Where[col])
			predicates = append(predicates, d.Quote(col)+" = "+d.Placeholder(len(args)))
		}
	}
	return "UPDATE " + d.QualifiedTable(dbName, tableName) + " SET " + strings.Join(assignments, ", ") + " WHERE " + strings.Join(predicates, " AND "), args, nil
}

func UpdateRowsAtomic(p Provider, db *sql.DB, dbName, tableName string, updates []RowUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	if len(updates) > 1000 {
		return errors.New("too many rows in one batch")
	}
	// ClickHouse has no transactional DML: row updates are ALTER TABLE ...
	// UPDATE mutations (asynchronous, not rollback-able), so the generic
	// UPDATE built below is rejected by the server, and a multi-row batch
	// could never be atomic. Refuse multi-row batches up front instead of
	// applying part of the batch and reporting partial success afterwards;
	// a single row update goes through the dialect path.
	d := p.Dialect()
	if p.Dialect().Name() == "clickhouse" {
		if len(updates) > 1 {
			return errors.New("clickhouse: multi-row update is not supported because mutations cannot be rolled back; save rows one at a time")
		}
		update := updates[0]
		if len(update.Set) == 0 || len(update.Where) == 0 {
			return errors.New("update requires values and a primary key")
		}
		sql, args, err := d.BuildUpdate(db, dbName, tableName, update.Set, update.Where)
		if err != nil {
			return err
		}
		return ExecViaDialect(db, dbName, d, sql, args)
	}
	cols, err := browseTableColumns(p, db, dbName, tableName)
	if err != nil {
		return err
	}
	ctx, cancel := dbCtx(db, 2*time.Minute)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := d.PrepareConn(conn, dbName); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()
	for i, update := range updates {
		query, args, err := buildUpdateSQL(d, dbName, tableName, cols, update)
		if err != nil {
			return fmt.Errorf("row %d: %w", i+1, err)
		}
		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("row %d: %w", i+1, err)
		}
		// JDBC-bridge drivers cannot be held to the rows-affected contract:
		// some report getUpdateCount() = 0 for every UPDATE, so a legit
		// single-row update would look like a missed WHERE. The transaction
		// still guards atomicity; only the precision check goes.
		if p.DriverName() != "jdbcbridge" {
			if affected, err := result.RowsAffected(); err == nil && affected != 1 {
				return fmt.Errorf("row %d: expected one matching row, got %d", i+1, affected)
			}
		}
	}
	return tx.Commit()
}

func PreviewCSV(path string) (*CSVPreview, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if len(headers) == 0 {
		return nil, errors.New("CSV has no columns")
	}
	headers[0] = strings.TrimPrefix(headers[0], "\ufeff")
	preview := &CSVPreview{Headers: headers, Rows: [][]string{}}
	for len(preview.Rows) < 20 {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		preview.Rows = append(preview.Rows, row)
	}
	return preview, nil
}

func ImportCSV(p Provider, db *sql.DB, dbName, tableName, path string, mapping []CSVColumnMapping) (int, error) {
	if len(mapping) == 0 {
		return 0, errors.New("select at least one target column")
	}
	cols, err := browseTableColumns(p, db, dbName, tableName)
	if err != nil {
		return 0, err
	}
	// Numeric-typed targets bind parsed numbers: JDBC drivers send strings as
	// VARCHAR and strict-typed servers (pg/oracle/ch) reject the implicit
	// text→number coercion. Schema types decide; parse failures stay strings.
	numTypes := map[string]bool{}
	if schema, serr := p.GetTableSchema(db, dbName, tableName); serr == nil {
		for _, c := range schema.Columns {
			t := strings.ToLower(c.Type)
			if strings.Contains(t, "int") || strings.Contains(t, "decimal") ||
				strings.Contains(t, "numeric") || strings.Contains(t, "number") ||
				strings.Contains(t, "double") || strings.Contains(t, "float") ||
				strings.Contains(t, "real") || strings.Contains(t, "money") {
				numTypes[strings.ToLower(c.Name)] = true
			}
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	headers, err := reader.Read()
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	for _, m := range mapping {
		if m.SourceIndex < 0 || m.SourceIndex >= len(headers) {
			return 0, fmt.Errorf("invalid CSV column index %d", m.SourceIndex)
		}
		if err := requireColumn(cols, m.Target); err != nil {
			return 0, err
		}
		if seen[m.Target] {
			return 0, fmt.Errorf("duplicate target column %q", m.Target)
		}
		seen[m.Target] = true
	}
	// The mapping order determines placeholder order, so keep it stable.
	sort.Slice(mapping, func(i, j int) bool { return mapping[i].SourceIndex < mapping[j].SourceIndex })
	quoted := make([]string, len(mapping))
	placeholders := make([]string, len(mapping))
	for i, m := range mapping {
		quoted[i] = p.Dialect().Quote(m.Target)
		placeholders[i] = p.Dialect().Placeholder(i + 1)
	}
	query := "INSERT INTO " + p.Dialect().QualifiedTable(dbName, tableName) + " (" + strings.Join(quoted, ", ") + ") VALUES (" + strings.Join(placeholders, ", ") + ")"
	ctx, cancel := dbCtx(db, 10*time.Minute)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if err := p.Dialect().PrepareConn(conn, dbName); err != nil {
		return 0, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	count := 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, fmt.Errorf("CSV row %d: %w", count+2, err)
		}
		args := make([]any, len(mapping))
		for i, m := range mapping {
			var bind any = row[m.SourceIndex]
			// numeric-typed targets bind parsed numbers: JDBC drivers send
			// strings as VARCHAR and strict-typed servers reject the implicit
			// text→number coercion
			if numTypes[strings.ToLower(m.Target)] && p.Dialect().Name() != "clickhouse" {
				if f, perr := strconv.ParseFloat(strings.TrimSpace(row[m.SourceIndex]), 64); perr == nil {
					bind = f
				}
			}
			args[i] = bind
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return 0, fmt.Errorf("CSV row %d: %w", count+2, err)
		}
		count++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
