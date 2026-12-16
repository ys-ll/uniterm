package database

import (
	"database/sql"
	"fmt"
)

// DDL facade — the composition layer between the tree panel's DDL requests
// and the dialect/provider split. Providers declare their dialect via
// Dialect() but never call it; these functions take statement text from the
// dialect, run the optional provider hooks (existence pre-checks, family
// execution quirks, cache invalidation), and execute.
//
// The hooks are discovered by type assertion so a family without the concern
// simply omits it:
//
//   - createDatabaseProber: composite "db.schema" existence pre-checks (pg,
//     sqlserver)
//   - dropDatabaseRunner: family drop semantics (sqlserver's best-effort
//     single-user takeover before DROP DATABASE)
//   - scriptTableCopier: no native clone — replay a DumpTable script with
//     the destination name substituted (sqlite, rqlite)
//   - tableSchemaCacheInvalidator: post-DDL cache drop (postgres)
type createDatabaseProber interface {
	ProbeCreateDatabase(db *sql.DB, dbName string) (dbExists bool, schemaExists bool, err error)
}

type dropDatabaseRunner interface {
	RunDropDatabase(db *sql.DB, dbName string, stmts []string) error
}

type scriptTableCopier interface {
	ReplayTableCopy(db *sql.DB, dbName, tableName, newTableName string) error
}

type tableSchemaCacheInvalidator interface {
	InvalidateTableSchema(dbName, tableName string)
}

// ── DDL: Database ──

// CreateDatabase assembles the create-database statements from the provider's
// dialect and executes them. The first statement (CREATE DATABASE) runs
// unpinned — the database it names does not exist to pin to yet — and any
// following statements (CREATE SCHEMA) run pinned, inside the new database.
// Providers implementing createDatabaseProber get the composite "db.schema"
// pre-check flow: a pre-existing database is tolerated when only its schema
// is missing, and only the schema statement is then executed (pinned).
func CreateDatabase(p Provider, db *sql.DB, dbName string) error {
	d := p.Dialect()
	stmts, err := d.BuildCreateDatabase(dbName)
	if err != nil {
		return err
	}
	if pr, ok := p.(createDatabaseProber); ok {
		dbExists, schemaExists, err := pr.ProbeCreateDatabase(db, dbName)
		if err != nil {
			return err
		}
		useDb, schema := splitDbNode(dbName)
		if dbExists {
			if schema == "" {
				return fmt.Errorf("database %s already exists", useDb)
			}
			if schemaExists {
				return fmt.Errorf("schema %s already exists", schema)
			}
			// Only the schema is missing: run just the CREATE SCHEMA
			// statement, pinned so it lands in the target database.
			return ExecDDLStmts(db, dbName, d, stmts[len(stmts)-1:], 0)
		}
	}
	return ExecDDLStmts(db, dbName, d, stmts, 1)
}

// DropDatabase assembles the drop-database statements from the provider's
// dialect. Dropping a database cannot run inside the database being dropped,
// so every statement executes unpinned unless the provider implements
// dropDatabaseRunner with family semantics (sqlserver's best-effort
// single-user takeover).
func DropDatabase(p Provider, db *sql.DB, dbName string) error {
	d := p.Dialect()
	stmts, err := d.BuildDropDatabase(dbName)
	if err != nil {
		return err
	}
	if r, ok := p.(dropDatabaseRunner); ok {
		return r.RunDropDatabase(db, dbName, stmts)
	}
	// Execute every statement unpinned on the pool.
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// DropSchema drops the schema part of a composite "db.schema" node name;
// dialects without schema management return an unsupported error.
func DropSchema(p Provider, db *sql.DB, dbName string) error {
	d := p.Dialect()
	stmt, err := d.BuildDropSchema(dbName)
	if err != nil {
		return err
	}
	useDb, _ := splitDbNode(dbName)
	return ExecViaDialect(db, useDb, d, stmt, nil)
}

// ── DDL: Table ──

// CreateTable assembles the statement from the provider's dialect and
// executes it pinned, so a new table inside a "db.schema" node lands in that
// schema rather than the login's default.
func CreateTable(p Provider, db *sql.DB, dbName, tableName string) error {
	d := p.Dialect()
	return ExecViaDialect(db, dbName, d, d.BuildCreateTable(dbName, tableName), nil)
}

func DropTable(p Provider, db *sql.DB, dbName, tableName string) error {
	d := p.Dialect()
	return ExecViaDialect(db, dbName, d, d.BuildDropTable(dbName, tableName), nil)
}

func DropView(p Provider, db *sql.DB, dbName, viewName string) error {
	d := p.Dialect()
	return ExecViaDialect(db, dbName, d, d.BuildDropView(dbName, viewName), nil)
}

func TruncateTable(p Provider, db *sql.DB, dbName, tableName string) error {
	d := p.Dialect()
	return ExecViaDialect(db, dbName, d, d.BuildTruncateTable(dbName, tableName), nil)
}

// CopyTable clones structure and data: families with a native clone run the
// dialect's statements in order; SQLite-family providers replay a dump
// script through the scriptTableCopier hook.
func CopyTable(p Provider, db *sql.DB, dbName, tableName, newTableName string) error {
	if c, ok := p.(scriptTableCopier); ok {
		return c.ReplayTableCopy(db, dbName, tableName, newTableName)
	}
	d := p.Dialect()
	return ExecDDLStmts(db, dbName, d, d.BuildCopyTable(dbName, tableName, newTableName), 0)
}

// ── DDL: Column ──

func AddColumn(p Provider, db *sql.DB, dbName, tableName string, col ColumnDef) error {
	d := p.Dialect()
	stmts, err := d.BuildAddColumn(dbName, tableName, col)
	if err != nil {
		return err
	}
	if err := ExecDDLStmts(db, dbName, d, stmts, 0); err != nil {
		return err
	}
	if h, ok := p.(tableSchemaCacheInvalidator); ok {
		h.InvalidateTableSchema(dbName, tableName)
	}
	return nil
}

// ModifyColumn assembles the modify-column statements from the provider's
// dialect (the connection is passed through for families whose assembly
// introspects the column's current state, e.g. db2 default handling) and
// executes them.
func ModifyColumn(p Provider, db *sql.DB, dbName, tableName string, col ColumnDef) error {
	d := p.Dialect()
	stmts, err := d.BuildModifyColumn(db, dbName, tableName, col)
	if err != nil {
		return err
	}
	if err := ExecDDLStmts(db, dbName, d, stmts, 0); err != nil {
		return err
	}
	if h, ok := p.(tableSchemaCacheInvalidator); ok {
		h.InvalidateTableSchema(dbName, tableName)
	}
	return nil
}

// DropColumn assembles the drop-column statements from the provider's
// dialect — sqlserver's assembly introspects the column's default
// constraints first — and executes them.
func DropColumn(p Provider, db *sql.DB, dbName, tableName, colName string) error {
	d := p.Dialect()
	stmts, err := d.BuildDropColumn(db, dbName, tableName, colName)
	if err != nil {
		return err
	}
	if err := ExecDDLStmts(db, dbName, d, stmts, 0); err != nil {
		return err
	}
	if h, ok := p.(tableSchemaCacheInvalidator); ok {
		h.InvalidateTableSchema(dbName, tableName)
	}
	return nil
}

// AddIndex assembles the add-index statement from the provider's dialect
// and executes it.
func AddIndex(p Provider, db *sql.DB, dbName, tableName string, idx IndexDef) error {
	d := p.Dialect()
	stmt, err := d.BuildAddIndex(dbName, tableName, idx)
	if err != nil {
		return err
	}
	if err := ExecViaDialect(db, dbName, d, stmt, nil); err != nil {
		return err
	}
	if h, ok := p.(tableSchemaCacheInvalidator); ok {
		h.InvalidateTableSchema(dbName, tableName)
	}
	return nil
}

// DropIndex assembles the drop-index statement from the provider's dialect
// (the connection is passed through for mysql-family assembly, which may
// introspect auto-increment columns) and executes it.
func DropIndex(p Provider, db *sql.DB, dbName, tableName, idxName string, isPrimary bool, autoIncCols []string) error {
	d := p.Dialect()
	stmt, err := d.BuildDropIndex(db, dbName, tableName, idxName, isPrimary, autoIncCols)
	if err != nil {
		return err
	}
	if err := ExecViaDialect(db, dbName, d, stmt, nil); err != nil {
		return err
	}
	if h, ok := p.(tableSchemaCacheInvalidator); ok {
		h.InvalidateTableSchema(dbName, tableName)
	}
	return nil
}
