package database

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

type mysqlProvider struct{}

func init() {
	Register("mysql", &mysqlProvider{})
}

func (p *mysqlProvider) DSN(host string, port int, user, password, dbName string, extraParams map[string]string) string {
	if port <= 0 {
		port = 3306
	}
	cfg := mysql.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", host, port)
	cfg.DBName = dbName
	cfg.Params = map[string]string{
		"charset":      "utf8mb4",
		"parseTime":    "true",
		"loc":          "Local",
		"timeout":      "10s",
		"readTimeout":  "10s",
		"writeTimeout": "10s",
	}
	for k, v := range extraParams {
		cfg.Params[k] = v
	}
	return cfg.FormatDSN()
}

func (p *mysqlProvider) Dialect() Dialect {
	return mysqlDialectInstance
}

func (p *mysqlProvider) DriverName() string {
	return "mysql"
}

// ── Schema discovery ──

func (p *mysqlProvider) GetDatabases(db *sql.DB) ([]string, error) {
	results, err := queryStrings(db, "SHOW DATABASES")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(results))
	for _, row := range results {
		names = append(names, row["Database"])
	}
	return names, nil
}

func (p *mysqlProvider) GetTables(db *sql.DB, dbName string) ([]TableInfo, error) {
	results, err := queryStrings(db,
		`SELECT TABLE_NAME, TABLE_TYPE, IFNULL(TABLE_COMMENT, '') AS TABLE_COMMENT
		 FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ?
		 ORDER BY TABLE_NAME`, dbName)
	if err != nil {
		return nil, fmt.Errorf("get tables: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["TABLE_TYPE"] == "VIEW" {
			tp = "view"
		}
		infos = append(infos, TableInfo{
			Name:    row["TABLE_NAME"],
			Type:    tp,
			Comment: row["TABLE_COMMENT"],
		})
	}
	return infos, nil
}

func (p *mysqlProvider) GetTablePage(db *sql.DB, dbName string, query string, offset, limit int) ([]TableInfo, int, error) {
	countSQL := `SELECT COUNT(*) AS n FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?`
	countArgs := []any{dbName}
	if query != "" {
		countSQL += ` AND TABLE_NAME LIKE ?`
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
	pageSQL := `SELECT TABLE_NAME, TABLE_TYPE, IFNULL(TABLE_COMMENT, '') AS TABLE_COMMENT
		 FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ?`
	pageArgs := []any{dbName}
	if query != "" {
		pageSQL += ` AND TABLE_NAME LIKE ?`
		pageArgs = append(pageArgs, "%"+query+"%")
	}
	pageSQL += `
		 ORDER BY TABLE_NAME
		 LIMIT ?, ?`
	pageArgs = append(pageArgs, offset, limit)
	results, err := queryStrings(db, pageSQL, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("get tables page: %w", err)
	}
	infos := make([]TableInfo, 0, len(results))
	for _, row := range results {
		tp := "table"
		if row["TABLE_TYPE"] == "VIEW" {
			tp = "view"
		}
		infos = append(infos, TableInfo{
			Name:    row["TABLE_NAME"],
			Type:    tp,
			Comment: row["TABLE_COMMENT"],
		})
	}
	return infos, total, nil
}

func (p *mysqlProvider) GetTableSchema(db *sql.DB, dbName, tableName string) (*SchemaResult, error) {
	qDb, err := SafeMyIdent(dbName)
	if err != nil {
		return nil, err
	}
	qTbl, err := SafeMyIdent(tableName)
	if err != nil {
		return nil, err
	}
	colRows, err := queryStrings(db, "SHOW FULL COLUMNS FROM "+qDb+"."+qTbl)
	if err != nil {
		return nil, fmt.Errorf("get columns: %w", err)
	}

	columns := make([]ColumnInfo, 0, len(colRows))
	for _, row := range colRows {
		nullable := strings.EqualFold(row["Null"], "YES")
		isPrimary := row["Key"] == "PRI"
		extra := strings.ToLower(row["Extra"])
		onUpdate := strings.Contains(extra, "on update")

		defVal := row["Default"]
		defaultType := "none"
		if strings.Contains(extra, "auto_increment") {
			defaultType = "auto"
		} else if defVal == "NULL" || (defVal == "" && nullable) {
			defaultType = "null"
			defVal = "NULL"
		} else if defVal != "" {
			defaultType = "value"
		}

		columns = append(columns, ColumnInfo{
			Name:        row["Field"],
			Type:        row["Type"],
			Nullable:    nullable,
			DefaultVal:  defVal,
			DefaultType: defaultType,
			IsPrimary:   isPrimary,
			Comment:     row["Comment"],
			Collation:   row["Collation"],
			OnUpdate:    onUpdate,
		})
	}

	idxRows, err := queryStrings(db, "SHOW INDEX FROM "+qDb+"."+qTbl)
	if err != nil {
		return nil, fmt.Errorf("get indexes: %w", err)
	}

	idxMap := make(map[string]*IndexInfo)
	var idxOrder []string
	for _, row := range idxRows {
		name := row["Key_name"]
		if _, ok := idxMap[name]; !ok {
			idxMap[name] = &IndexInfo{
				Name:      name,
				Columns:   []string{},
				Unique:    row["Non_unique"] == "0",
				IsPrimary: name == "PRIMARY",
			}
			idxOrder = append(idxOrder, name)
		}
		idxMap[name].Columns = append(idxMap[name].Columns, row["Column_name"])
	}

	indexes := make([]IndexInfo, 0, len(idxOrder))
	for _, name := range idxOrder {
		indexes = append(indexes, *idxMap[name])
	}

	return &SchemaResult{Columns: columns, Indexes: indexes}, nil
}

// QualifyTable matches Quote: tables never arrive schema-qualified in this
// dialect (the schema-grouped tree encoding is SQL Server-specific).

// GetSchemas: this dialect has no inner-schema concept (or, for Oracle,
// the tree node itself is the schema), so the tree stays single-level.
func (p *mysqlProvider) GetSchemas(db *sql.DB, dbName string) ([]string, error) {
	return nil, nil
}
