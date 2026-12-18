package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestMCPResolveTokenMissingFileAndHotReload(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir}

	// Missing mcp.json must resolve to "" without panicking.
	if name := a.mcpResolveToken(mcp.HashToken("anything")); name != "" {
		t.Fatalf("missing-file resolve = %q, want empty", name)
	}

	token, err := a.GenerateMCPToken("cache-agent")
	if err != nil {
		t.Fatal(err)
	}
	hash := mcp.HashToken(token)
	if got := a.mcpResolveToken(hash); got != "cache-agent" {
		t.Fatalf("resolve = %q, want cache-agent", got)
	}

	// A token added directly by another writer (file mtime changes) is picked
	// up on the next request without restarting.
	other, otherHash := mcp.GenerateToken()
	data, err := a.mcpReadTokens()
	if err != nil {
		t.Fatal(err)
	}
	data.Tokens = append(data.Tokens, MCPTokenRecord{Name: "external-agent", Hash: otherHash})
	buf, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.mcpTokensPath(), buf, 0600); err != nil {
		t.Fatal(err)
	}
	// Guarantee an mtime distinct from the previous write even on coarse
	// filesystems.
	bumped := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(a.mcpTokensPath(), bumped, bumped); err != nil {
		t.Fatal(err)
	}
	if got := a.mcpResolveToken(other); got != "external-agent" {
		t.Fatalf("hot-reloaded resolve = %q, want external-agent", got)
	}

	// Removing the file revokes every cached token immediately.
	if err := os.Remove(a.mcpTokensPath()); err != nil {
		t.Fatal(err)
	}
	if got := a.mcpResolveToken(hash); got != "" {
		t.Fatalf("resolve after removal = %q, want empty", got)
	}
}

func TestMCPAllowedOriginsFromSettings(t *testing.T) {
	dir := t.TempDir()
	a := &App{localStateStore: store.NewLocalStateStore(dir)}
	if err := a.localStateStore.Save(store.LocalState{MCP: &store.MCPSettings{
		AllowedOrigins: []string{"http://localhost:3000"},
	}}); err != nil {
		t.Fatal(err)
	}
	got := a.mcpAllowedOrigins()
	if len(got) != 1 || got[0] != "http://localhost:3000" {
		t.Fatalf("allowedOrigins = %+v", got)
	}
}
