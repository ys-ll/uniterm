package database

import (
	"testing"
)

func TestSybaseSQL(t *testing.T) {
	d := sybaseDialectInstance
	if d.Name() != "sybase" {
		t.Errorf("Name = %q, want sybase", d.Name())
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

	if got, want := d.QualifiedTable("mydb.dbo", "t"), `"dbo"."t"`; got != want {
		t.Errorf("QualifiedTable = %q, want %q", got, want)
	}
	if got, want := d.QualifiedTable("mydb.dbo", "dbo.t"), `"dbo"."t"`; got != want {
		t.Errorf("QualifiedTable prequalified = %q, want %q", got, want)
	}
	if got, want := d.QualifiedTable("", "t"), `"t"`; got != want {
		t.Errorf("QualifiedTable bare = %q, want %q", got, want)
	}

	if got, want := d.DefaultTableQuery("mydb.dbo", "t", 10, 0),
		`SELECT TOP 10 * FROM "dbo"."t"`; got != want {
		t.Errorf("DefaultTableQuery = %q, want %q", got, want)
	}
	// START AT is 1-based: offset 5 starts at row 6.
	if got, want := d.DefaultTableQuery("mydb.dbo", "t", 10, 5),
		`SELECT TOP 10 START AT 6 * FROM "dbo"."t"`; got != want {
		t.Errorf("DefaultTableQuery offset = %q, want %q", got, want)
	}
	if got, want := d.PagedTableQuery("mydb.dbo", "t", 10, 5),
		`SELECT TOP 10 START AT 6 * FROM "dbo"."t"`; got != want {
		t.Errorf("PagedTableQuery = %q, want %q", got, want)
	}

	sql, args, err := d.BuildInsert(nil, "mydb.dbo", "t", map[string]any{})
	if err != nil || sql != `INSERT INTO "dbo"."t" VALUES ()` || len(args) != 0 {
		t.Errorf("BuildInsert defaults = %q, %v, err=%v", sql, args, err)
	}
	sql, args, err = d.BuildInsert(nil, "mydb.dbo", "t", map[string]any{"a": 1, "b": "x"})
	if err != nil {
		t.Fatalf("BuildInsert: %v", err)
	}
	if want := `INSERT INTO "dbo"."t" ("a", "b") VALUES (?, ?)`; sql != want {
		t.Errorf("BuildInsert = %q, want %q", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("BuildInsert args = %v", args)
	}

	sql, _, err = d.BuildUpdate(nil, "mydb.dbo", "t", map[string]any{"a": 2}, map[string]any{"b": "y"})
	if err != nil {
		t.Fatalf("BuildUpdate: %v", err)
	}
	if want := `UPDATE "dbo"."t" SET "a" = ? WHERE "b" = ?`; sql != want {
		t.Errorf("BuildUpdate = %q, want %q", sql, want)
	}
	sql, _, err = d.BuildDelete(nil, "mydb.dbo", "t", map[string]any{"a": nil})
	if err != nil {
		t.Fatalf("BuildDelete: %v", err)
	}
	if want := `DELETE FROM "dbo"."t" WHERE "a" IS NULL`; sql != want {
		t.Errorf("BuildDelete = %q, want %q", sql, want)
	}
}

func TestSybaseDDLBuilders(t *testing.T) {
	d := sybaseDialectInstance

	stmts, err := d.BuildCreateDatabase("mydb.dbo")
	if err != nil {
		t.Fatalf("BuildCreateDatabase dbo: %v", err)
	}
	if len(stmts) != 1 || stmts[0] != `CREATE DATABASE "mydb"` {
		t.Errorf("BuildCreateDatabase dbo = %v", stmts)
	}
	if _, err := d.BuildCreateDatabase("mydb.other"); err == nil {
		t.Error("BuildCreateDatabase non-dbo schema should error")
	}
	stmts, err = d.BuildCreateDatabase("mydb")
	if err != nil {
		t.Fatalf("BuildCreateDatabase bare: %v", err)
	}
	if len(stmts) != 1 || stmts[0] != `CREATE DATABASE "mydb"` {
		t.Errorf("BuildCreateDatabase bare = %v", stmts)
	}
	stmts, err = d.BuildDropDatabase("mydb.dbo")
	if err != nil || len(stmts) != 1 || stmts[0] != `DROP DATABASE "mydb"` {
		t.Errorf("BuildDropDatabase = %v, err=%v", stmts, err)
	}
	if _, err := d.BuildDropSchema("mydb.dbo"); err == nil {
		t.Error("BuildDropSchema should be unsupported")
	}

	if got, want := d.BuildCreateTable("mydb.dbo", "t"),
		`CREATE TABLE "dbo"."t" (id INT IDENTITY PRIMARY KEY)`; got != want {
		t.Errorf("BuildCreateTable = %q, want %q", got, want)
	}
	copyStmts := d.BuildCopyTable("mydb.dbo", "t", "t2")
	if len(copyStmts) != 1 || copyStmts[0] != `SELECT * INTO "dbo"."t2" FROM "dbo"."t"` {
		t.Errorf("BuildCopyTable = %v", copyStmts)
	}
	if got, want := d.BuildDropTable("mydb.dbo", "t"), `DROP TABLE "dbo"."t"`; got != want {
		t.Errorf("BuildDropTable = %q, want %q", got, want)
	}
	if got, want := d.BuildDropView("mydb.dbo", "v"), `DROP VIEW "dbo"."v"`; got != want {
		t.Errorf("BuildDropView = %q, want %q", got, want)
	}
	if got, want := d.BuildTruncateTable("mydb.dbo", "t"), `TRUNCATE TABLE [dbo].[t]`; got != want {
		t.Errorf("BuildTruncateTable = %q, want %q", got, want)
	}
	if got, want := d.BuildTruncateTable("", "t"), `TRUNCATE TABLE [t]`; got != want {
		t.Errorf("BuildTruncateTable no-db = %q, want %q", got, want)
	}

	addStmts, err := d.BuildAddColumn("mydb.dbo", "t", ColumnDef{
		Name: "c", Type: "VARCHAR(50)", Nullable: false, DefaultType: "value", DefaultVal: "'x'",
	})
	if err != nil {
		t.Fatalf("BuildAddColumn: %v", err)
	}
	if len(addStmts) != 1 || addStmts[0] != `ALTER TABLE "dbo"."t" ADD "c" VARCHAR(50) DEFAULT 'x' NOT NULL` {
		t.Errorf("BuildAddColumn = %v", addStmts)
	}
	nullStmts, err := d.BuildAddColumn("mydb.dbo", "t", ColumnDef{Name: "c", Type: "INT", Nullable: true, DefaultType: "null"})
	if err != nil {
		t.Fatalf("BuildAddColumn null: %v", err)
	}
	if len(nullStmts) != 1 || nullStmts[0] != `ALTER TABLE "dbo"."t" ADD "c" INT DEFAULT NULL NULL` {
		t.Errorf("BuildAddColumn null = %v", nullStmts)
	}
	autoStmts, err := d.BuildAddColumn("mydb.dbo", "t", ColumnDef{Name: "c", Type: "INT", Nullable: false, DefaultType: "auto"})
	if err != nil {
		t.Fatalf("BuildAddColumn auto: %v", err)
	}
	if len(autoStmts) != 1 || autoStmts[0] != `ALTER TABLE "dbo"."t" ADD "c" INT IDENTITY` {
		t.Errorf("BuildAddColumn auto = %v", autoStmts)
	}
	modStmts, err := d.BuildModifyColumn(nil, "mydb.dbo", "t", ColumnDef{Name: "c", Type: "VARCHAR(100)", Nullable: true})
	if err != nil {
		t.Fatalf("BuildModifyColumn: %v", err)
	}
	if len(modStmts) != 1 || modStmts[0] != `ALTER TABLE "dbo"."t" MODIFY "c" VARCHAR(100) NULL` {
		t.Errorf("BuildModifyColumn = %v", modStmts)
	}
	if got, err := d.BuildDropColumn(nil, "mydb.dbo", "t", "c"); err != nil ||
		len(got) != 1 || got[0] != `ALTER TABLE "dbo"."t" DROP "c"` {
		t.Errorf("BuildDropColumn = %v, err=%v", got, err)
	}

	ix, err := d.BuildAddIndex("mydb.dbo", "t", IndexDef{Name: "ix", Columns: []string{"a", "b"}, Unique: true})
	if err != nil {
		t.Fatalf("BuildAddIndex: %v", err)
	}
	if want := `CREATE UNIQUE INDEX [ix] ON "dbo"."t" ("a", "b")`; ix != want {
		t.Errorf("BuildAddIndex = %q, want %q", ix, want)
	}
	ix, err = d.BuildAddIndex("mydb.dbo", "t", IndexDef{Columns: []string{"a"}, IsPrimary: true})
	if err != nil {
		t.Fatalf("BuildAddIndex primary: %v", err)
	}
	if want := `ALTER TABLE "dbo"."t" ADD PRIMARY KEY ("a")`; ix != want {
		t.Errorf("BuildAddIndex primary = %q, want %q", ix, want)
	}
	if got, err := d.BuildDropIndex(nil, "mydb.dbo", "t", "ix", false, nil); err != nil ||
		got != `DROP INDEX [t].[ix]` {
		t.Errorf("BuildDropIndex = %q, err=%v", got, err)
	}
	if got, err := d.BuildDropIndex(nil, "mydb.dbo", "t", "pk", true, nil); err != nil ||
		got != `ALTER TABLE "dbo"."t" DROP CONSTRAINT "pk"` {
		t.Errorf("BuildDropIndex primary = %q, err=%v", got, err)
	}

	if got, err := d.BuildDumpStructure(nil, "mydb.dbo", "t"); err != nil || got != "" {
		t.Errorf("BuildDumpStructure = %q, err=%v, want empty", got, err)
	}

	caps := d.GetCapabilities()
	if caps["defaultSchema"] != "dbo" {
		t.Errorf("defaultSchema = %v, want dbo", caps["defaultSchema"])
	}
	if caps["supportsSchemas"] != true {
		t.Errorf("supportsSchemas = %v, want true", caps["supportsSchemas"])
	}
	namespaces, _ := caps["systemNamespaces"].([]string)
	if !containsString(namespaces, "master") || !containsString(namespaces, "tempdb") {
		t.Errorf("systemNamespaces = %v, want master and tempdb", namespaces)
	}
}
