package database

import (
	"testing"
)

func TestHiveSQL(t *testing.T) {
	d := hiveDialectInstance
	if d.Name() != "hive" {
		t.Errorf("Name = %q, want hive", d.Name())
	}
	if got, want := d.PingQuery(), "SELECT 1"; got != want {
		t.Errorf("PingQuery = %q, want %q", got, want)
	}
	if got, want := d.Placeholder(1), "?"; got != want {
		t.Errorf("Placeholder = %q, want ?", got)
	}
	if got, want := d.Quote("na`me"), "`na``me`"; got != want {
		t.Errorf("Quote = %q, want %q", got, want)
	}

	if got, want := d.QualifiedTable("t1db", "t"), "`t1db`.`t`"; got != want {
		t.Errorf("QualifiedTable = %q, want %q", got, want)
	}
	if got, want := d.QualifiedTable("t1db", "t1db.t"), "`t1db`.`t`"; got != want {
		t.Errorf("QualifiedTable prequalified = %q, want %q", got, want)
	}

	if got, want := d.DefaultTableQuery("t1db", "t", 10, 0),
		"SELECT * FROM `t1db`.`t` LIMIT 10"; got != want {
		t.Errorf("DefaultTableQuery = %q, want %q", got, want)
	}
	if got, want := d.DefaultTableQuery("t1db", "t", 10, 5),
		"SELECT * FROM `t1db`.`t` LIMIT 5, 10"; got != want {
		t.Errorf("DefaultTableQuery offset = %q, want %q", got, want)
	}
	if got, want := d.PagedTableQuery("t1db", "t", 10, 5),
		"SELECT * FROM `t1db`.`t` LIMIT 5, 10"; got != want {
		t.Errorf("PagedTableQuery = %q, want %q", got, want)
	}

	sql, args, err := d.BuildInsert(nil, "t1db", "t", map[string]any{"a": 1, "b": "x"})
	if err != nil {
		t.Fatalf("BuildInsert: %v", err)
	}
	if want := "INSERT INTO `t1db`.`t` (`a`, `b`) VALUES (?, ?)"; sql != want {
		t.Errorf("BuildInsert = %q, want %q", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("BuildInsert args = %v", args)
	}
	if _, _, err := d.BuildInsert(nil, "t1db", "t", map[string]any{}); err == nil {
		t.Error("BuildInsert with no values should error on hive")
	}

	sql, _, err = d.BuildUpdate(nil, "t1db", "t", map[string]any{"a": 2}, map[string]any{"b": "y"})
	if err != nil {
		t.Fatalf("BuildUpdate: %v", err)
	}
	if want := "UPDATE `t1db`.`t` SET `a` = ? WHERE `b` = ?"; sql != want {
		t.Errorf("BuildUpdate = %q, want %q", sql, want)
	}
	sql, _, err = d.BuildDelete(nil, "t1db", "t", map[string]any{"a": nil})
	if err != nil {
		t.Fatalf("BuildDelete: %v", err)
	}
	if want := "DELETE FROM `t1db`.`t` WHERE `a` IS NULL"; sql != want {
		t.Errorf("BuildDelete = %q, want %q", sql, want)
	}
}

func TestHiveDDLBuilders(t *testing.T) {
	d := hiveDialectInstance

	stmts, err := d.BuildCreateDatabase("t1db")
	if err != nil || len(stmts) != 1 || stmts[0] != "CREATE DATABASE `t1db`" {
		t.Errorf("BuildCreateDatabase = %v, err=%v", stmts, err)
	}
	stmts, err = d.BuildDropDatabase("t1db")
	if err != nil || len(stmts) != 1 || stmts[0] != "DROP DATABASE `t1db`" {
		t.Errorf("BuildDropDatabase = %v, err=%v", stmts, err)
	}
	if _, err := d.BuildDropSchema("t1db"); err == nil {
		t.Error("BuildDropSchema should error on hive")
	}

	if got, want := d.BuildCreateTable("t1db", "t"), "CREATE TABLE `t1db`.`t` (id INT)"; got != want {
		t.Errorf("BuildCreateTable = %q, want %q", got, want)
	}
	copyStmts := d.BuildCopyTable("t1db", "t", "t2")
	if len(copyStmts) != 1 || copyStmts[0] != "CREATE TABLE `t1db`.`t2` AS SELECT * FROM `t1db`.`t`" {
		t.Errorf("BuildCopyTable = %v", copyStmts)
	}
	if got, want := d.BuildDropTable("t1db", "t"), "DROP TABLE `t1db`.`t`"; got != want {
		t.Errorf("BuildDropTable = %q, want %q", got, want)
	}
	if got, want := d.BuildDropView("t1db", "v"), "DROP VIEW `t1db`.`v`"; got != want {
		t.Errorf("BuildDropView = %q, want %q", got, want)
	}
	if got, want := d.BuildTruncateTable("t1db", "t"), "TRUNCATE TABLE `t1db`.`t`"; got != want {
		t.Errorf("BuildTruncateTable = %q, want %q", got, want)
	}

	addStmts, err := d.BuildAddColumn("t1db", "t", ColumnDef{Name: "c", Type: "VARCHAR(50)", Comment: "it's"})
	if err != nil {
		t.Fatalf("BuildAddColumn: %v", err)
	}
	if len(addStmts) != 1 || addStmts[0] != "ALTER TABLE `t1db`.`t` ADD COLUMNS (`c` VARCHAR(50) COMMENT 'it''s')" {
		t.Errorf("BuildAddColumn = %v", addStmts)
	}
	modStmts, err := d.BuildModifyColumn(nil, "t1db", "t", ColumnDef{Name: "c", Type: "VARCHAR(100)"})
	if err != nil {
		t.Fatalf("BuildModifyColumn: %v", err)
	}
	if len(modStmts) != 1 || modStmts[0] != "ALTER TABLE `t1db`.`t` CHANGE COLUMN `c` `c` VARCHAR(100)" {
		t.Errorf("BuildModifyColumn = %v", modStmts)
	}
	if _, err := d.BuildDropColumn(nil, "t1db", "t", "c"); err == nil {
		t.Error("BuildDropColumn should error on hive")
	}
	if _, err := d.BuildAddIndex("t1db", "t", IndexDef{Name: "ix", Columns: []string{"a"}}); err == nil {
		t.Error("BuildAddIndex should error on hive")
	}
	if _, err := d.BuildDropIndex(nil, "t1db", "t", "ix", false, nil); err == nil {
		t.Error("BuildDropIndex should error on hive")
	}

	caps := d.GetCapabilities()
	if caps["supportsSchemas"] != false {
		t.Errorf("supportsSchemas = %v, want false", caps["supportsSchemas"])
	}
	if caps["treeModel"] != TreeModelSchema {
		t.Errorf("treeModel = %v, want %v", caps["treeModel"], TreeModelSchema)
	}
	if caps["supportsModifyColumn"] != true {
		t.Errorf("supportsModifyColumn = %v, want true", caps["supportsModifyColumn"])
	}
	namespaces, _ := caps["systemNamespaces"].([]string)
	if !containsString(namespaces, "information_schema") {
		t.Errorf("systemNamespaces = %v, want information_schema", namespaces)
	}
}
