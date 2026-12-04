package importer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// selfContainedStore avoids depending on sampleStore from uniterm_test.go,
// which is kept separate so this file stands on its own.
func selfContainedStore() session.ConnectionStoreData {
	return session.ConnectionStoreData{
		Groups: []session.ConnectionGroup{{ID: "g1", Name: "prod"}},
		Connections: []session.ConnectionConfig{
			{ID: "c1", Name: "db", Type: "ssh", Host: "10.0.0.5", Port: 22, User: "root",
				AuthType: "password", Password: "hunter2"},
		},
	}
}

func sampleQuickCommands() store.QuickCommandData {
	return store.QuickCommandData{
		Version: 1,
		Groups:  []store.QuickCommandGroup{{ID: "qcg1", Name: "deploy", SortOrder: 0}},
		Commands: []store.QuickCommand{
			{ID: "qcc1", Name: "tail logs", Command: "tail -f /var/log/app.log", GroupID: "qcg1", SortOrder: 0},
			{ID: "qcc2", Command: "kubectl get pods", SortOrder: 1},
		},
	}
}

// TestUnitermQuickCommandsRoundTrip pins the .utm quick-command block: it
// travels in plaintext, survives the export/import round trip, and gets fresh
// ids so importing on another machine cannot collide with local commands.
func TestUnitermQuickCommandsRoundTrip(t *testing.T) {
	qc := sampleQuickCommands()
	b, err := ExportUnitermWithQuickCommands(selfContainedStore(), "pass123", &qc)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(string(b), "kubectl get pods") {
		t.Fatal("quick commands must be stored as plaintext in .utm")
	}
	res, err := parseUniterm(b, ParseOptions{Password: "pass123"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.QuickCommands == nil {
		t.Fatal("quick commands missing from import result")
	}
	got := res.QuickCommands
	if len(got.Groups) != 1 || len(got.Commands) != 2 {
		t.Fatalf("quick commands lost: %+v", got)
	}
	if got.Groups[0].ID == "qcg1" {
		t.Fatal("quick command group id not regenerated")
	}
	if got.Commands[0].ID == "qcc1" || got.Commands[1].ID == "qcc2" {
		t.Fatal("quick command id not regenerated")
	}
	if got.Commands[0].GroupID != got.Groups[0].ID {
		t.Fatalf("group reference not remapped: %+v", got.Commands[0])
	}
	if got.Commands[1].GroupID != "" {
		t.Fatalf("ungrouped command must keep empty groupId: %+v", got.Commands[1])
	}
	if got.Commands[0].Command != "tail -f /var/log/app.log" {
		t.Fatalf("command text lost: %q", got.Commands[0].Command)
	}
}

// TestUnitermLegacyFileHasNoQuickCommands: an export written before the field
// existed must still import cleanly, and must not fabricate a command block.
func TestUnitermLegacyFileHasNoQuickCommands(t *testing.T) {
	b, err := ExportUniterm(selfContainedStore(), "pass123")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var f utmFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.QuickCommands != nil {
		t.Fatal("legacy export must not carry a quickCommands block")
	}
	res, err := parseUniterm(b, ParseOptions{Password: "pass123"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.QuickCommands != nil {
		t.Fatal("legacy import must leave quick commands nil")
	}
}

// TestUnitermQuickCommandsNotEncrypted: the commands are intentionally
// plaintext while connection secrets stay encrypted with the export password.
func TestUnitermQuickCommandsNotEncrypted(t *testing.T) {
	data := session.ConnectionStoreData{
		Connections: []session.ConnectionConfig{
			{ID: "c1", Type: "ssh", AuthType: "password", Host: "h", Port: 22, Password: "topsecret"},
		},
	}
	qc := sampleQuickCommands()
	b, err := ExportUnitermWithQuickCommands(data, "pass123", &qc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "kubectl get pods") {
		t.Fatal("quick command text missing")
	}
	if strings.Contains(string(b), "topsecret") {
		t.Fatal("connection password must still be encrypted")
	}
}
