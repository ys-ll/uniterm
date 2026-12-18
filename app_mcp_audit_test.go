package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ys-ll/uniterm/backend/ai/mcp"
)

func TestRotateMCPAuditLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, mcpAuditFileName)

	// A small log stays in place.
	if err := os.WriteFile(path, []byte("small\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rotateMCPAuditLog(path)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("small log was moved: %v", err)
	}

	// An oversized log is moved to a single backup, replacing an older one.
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(mcpAuditMaxBytes); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	backup := path + ".1"
	if err := os.WriteFile(backup, []byte("stale backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rotateMCPAuditLog(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("oversized log still at original path: %v", err)
	}
	fi, err := os.Stat(backup)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() != mcpAuditMaxBytes {
		t.Fatalf("backup size = %d, want %d", fi.Size(), mcpAuditMaxBytes)
	}
}

func TestMCPAuditAppendsJSONLines(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir}
	a.mcpAudit(mcp.AuditEntry{Tool: "list_sessions"})
	a.mcpAudit(mcp.AuditEntry{Tool: "list_connections"})

	data, err := os.ReadFile(filepath.Join(dir, mcpAuditFileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(strings.Split(strings.TrimSpace(string(data)), "\n")); got != 2 {
		t.Fatalf("audit lines = %d, want 2 (%q)", got, data)
	}
}
