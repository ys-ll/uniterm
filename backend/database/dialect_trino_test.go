package database

import (
	"testing"
)

func TestTrinoSQL(t *testing.T) {
	d := trinoDialectInstance
	if d.Name() != "trino" {
		t.Errorf("Name = %q, want trino", d.Name())
	}
	if got, want := d.PingQuery(), "SELECT 1"; got != want {
		t.Errorf("PingQuery = %q, want %q", got, want)
	}
	if got, want := d.Placeholder(1), "?"; got != want {
		t.Errorf("Placeholder = %q, want ?", got)
	}
	if got, want := d.Quote(`na"me`), `"na""me"`; got != want {
		t.Errorf("Quote = %q, want %q", got, want)
	}

	if got, want := d.QualifiedTable("memory.t1", "t"), `"memory"."t1"."t"`; got != want {
		t.Errorf("QualifiedTable catalog.schema = %q, want %q", got, want)
	}
	if got, want := d.QualifiedTable("memory", "t1.t"), `"memory"."t1"."t"`; got != want {
		t.Errorf("QualifiedTable prequalified table = %q, want %q", got, want)
	}
	if got, want := d.QualifiedTable("memory", "t"), `"memory"."t"`; got != want {
		t.Errorf("QualifiedTable catalog only = %q, want %q", got, want)
	}

	if got, want := d.DefaultTableQuery("memory.t1", "t", 10, 0),
		`SELECT * FROM "memory"."t1"."t" LIMIT 10`; got != want {
		t.Errorf("DefaultTableQuery = %q, want %q", got, want)
	}
	// Trino requires OFFSET before LIMIT.
	if got, want := d.DefaultTableQuery("memory.t1", "t", 10, 5),
		`SELECT * FROM "memory"."t1"."t" OFFSET 5 LIMIT 10`; got != want {
		t.Errorf("DefaultTableQuery offset = %q, want %q", got, want)
	}
	if got, want := d.PagedTableQuery("memory.t1", "t", 10, 5),
		`SELECT * FROM "memory"."t1"."t" OFFSET 5 LIMIT 10`; got != want {
		t.Errorf("PagedTableQuery = %q, want %q", got, want)
	}

	sql, args, err := d.BuildInsert(nil, "memory.t1", "t", map[string]any{"a": 1, "b": "x"})
	if err != nil {
		t.Fatalf("BuildInsert: %v", err)
	}
	if want := `INSERT INTO "memory"."t1"."t" ("a", "b") VALUES (?, ?)`; sql != want {
		t.Errorf("BuildInsert = %q, want %q", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("BuildInsert args = %v", args)
	}
	if _, _, err := d.BuildInsert(nil, "memory.t1", "t", map[string]any{}); err == nil {
		t.Error("BuildInsert with no values should error on trino")
	}

	sql, args, err = d.BuildUpdate(nil, "memory.t1", "t", map[string]any{"a": 2}, map[string]any{"b": nil})
	if err != nil {
		t.Fatalf("BuildUpdate: %v", err)
	}
	if want := `UPDATE "memory"."t1"."t" SET "a" = ? WHERE "b" IS NULL`; sql != want {
		t.Errorf("BuildUpdate = %q, want %q", sql, want)
	}
	if len(args) != 1 {
		t.Errorf("BuildUpdate args = %v", args)
	}

	sql, args, err = d.BuildDelete(nil, "memory.t1", "t", map[string]any{"b": "y"})
	if err != nil {
		t.Fatalf("BuildDelete: %v", err)
	}
	if want := `DELETE FROM "memory"."t1"."t" WHERE "b" = ?`; sql != want {
		t.Errorf("BuildDelete = %q, want %q", sql, want)
	}
	if len(args) != 1 {
		t.Errorf("BuildDelete args = %v", args)
	}
}

func TestTrinoDDLBuilders(t *testing.T) {
	d := trinoDialectInstance

	stmts, err := d.BuildCreateDatabase("memory.t1")
	if err != nil {
		t.Fatalf("BuildCreateDatabase: %v", err)
	}
	if len(stmts) != 1 || stmts[0] != `CREATE SCHEMA "memory"."t1"` {
		t.Errorf("BuildCreateDatabase composite = %v", stmts)
	}
	stmts, err = d.BuildCreateDatabase("memory")
	if err != nil {
		t.Fatalf("BuildCreateDatabase bare: %v", err)
	}
	if len(stmts) != 1 || stmts[0] != `CREATE SCHEMA "memory"` {
		t.Errorf("BuildCreateDatabase bare = %v", stmts)
	}
	if _, err := d.BuildDropDatabase("memory.t1"); err == nil {
		t.Error("BuildDropDatabase should error: catalogs are not SQL-managed")
	}
	if got, err := d.BuildDropSchema("memory.t1"); err != nil || got != `DROP SCHEMA "memory"."t1"` {
		t.Errorf("BuildDropSchema = %q, err=%v", got, err)
	}
	if _, err := d.BuildDropSchema("memory"); err == nil {
		t.Error("BuildDropSchema without schema qualifier should error")
	}

	if got, want := d.BuildCreateTable("memory.t1", "t"),
		`CREATE TABLE "memory"."t1"."t" (id INTEGER)`; got != want {
		t.Errorf("BuildCreateTable = %q, want %q", got, want)
	}
	copyStmts := d.BuildCopyTable("memory.t1", "t", "t2")
	if len(copyStmts) != 1 || copyStmts[0] != `CREATE TABLE "memory"."t1"."t2" AS SELECT * FROM "memory"."t1"."t"` {
		t.Errorf("BuildCopyTable = %v", copyStmts)
	}
	if got, want := d.BuildDropTable("memory.t1", "t"), `DROP TABLE "memory"."t1"."t"`; got != want {
		t.Errorf("BuildDropTable = %q, want %q", got, want)
	}
	if got, want := d.BuildDropView("memory.t1", "v"), `DROP VIEW "memory"."t1"."v"`; got != want {
		t.Errorf("BuildDropView = %q, want %q", got, want)
	}
	if got, want := d.BuildTruncateTable("memory.t1", "t"), `TRUNCATE TABLE "memory"."t1"."t"`; got != want {
		t.Errorf("BuildTruncateTable = %q, want %q", got, want)
	}

	addStmts, err := d.BuildAddColumn("memory.t1", "t", ColumnDef{Name: "c", Type: "VARCHAR(50)", Comment: "it's"})
	if err != nil {
		t.Fatalf("BuildAddColumn: %v", err)
	}
	if len(addStmts) != 1 || addStmts[0] != `ALTER TABLE "memory"."t1"."t" ADD COLUMN "c" VARCHAR(50) COMMENT 'it''s'` {
		t.Errorf("BuildAddColumn = %v", addStmts)
	}
	if _, err := d.BuildModifyColumn(nil, "memory.t1", "t", ColumnDef{Name: "c", Type: "VARCHAR(100)"}); err == nil {
		t.Error("BuildModifyColumn should error on trino")
	}
	if got, err := d.BuildDropColumn(nil, "memory.t1", "t", "c"); err != nil ||
		len(got) != 1 || got[0] != `ALTER TABLE "memory"."t1"."t" DROP COLUMN "c"` {
		t.Errorf("BuildDropColumn = %v, err=%v", got, err)
	}
	if _, err := d.BuildAddIndex("memory.t1", "t", IndexDef{Name: "ix", Columns: []string{"a"}}); err == nil {
		t.Error("BuildAddIndex should error on trino")
	}
	if _, err := d.BuildDropIndex(nil, "memory.t1", "t", "ix", false, nil); err == nil {
		t.Error("BuildDropIndex should error on trino")
	}

	caps := d.GetCapabilities()
	if caps["supportsSchemas"] != true {
		t.Errorf("supportsSchemas = %v, want true", caps["supportsSchemas"])
	}
	if caps["supportsCreateDatabase"] != false {
		t.Errorf("supportsCreateDatabase = %v, want false", caps["supportsCreateDatabase"])
	}
	namespaces, _ := caps["systemNamespaces"].([]string)
	if !containsString(namespaces, "system") {
		t.Errorf("systemNamespaces = %v, want system", namespaces)
	}
}
