package main

import (
	"testing"

	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestMCPTokenScopePersistence(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: dir}

	readToken, err := a.GenerateMCPTokenWithScope("reader", "read")
	if err != nil {
		t.Fatal(err)
	}
	fullToken, err := a.GenerateMCPToken("writer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.GenerateMCPTokenWithScope("bad", "admin"); err == nil {
		t.Fatal("unknown scope must be rejected")
	}

	views, err := a.ListMCPTokens()
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("tokens = %+v, want 2", views)
	}
	byName := map[string]MCPTokenView{}
	for _, v := range views {
		byName[v.Name] = v
	}
	if byName["reader"].Scope != mcp.TokenScopeRead {
		t.Fatalf("reader scope = %q, want read", byName["reader"].Scope)
	}
	if byName["writer"].Scope != "" {
		t.Fatalf("writer scope = %q, want full/empty", byName["writer"].Scope)
	}

	loaded := a.mcpLoadTokens()
	if info, ok := loaded[mcp.HashToken(readToken)]; !ok || info.Name != "reader" || info.Scope != mcp.TokenScopeRead {
		t.Fatalf("loaded read token = %+v (ok=%v)", info, ok)
	}
	if info, ok := loaded[mcp.HashToken(fullToken)]; !ok || info.Name != "writer" || info.Scope != "" {
		t.Fatalf("loaded full token = %+v (ok=%v)", info, ok)
	}
	if info := a.mcpResolveTokenInfo(mcp.HashToken(readToken)); info.Name != "reader" || info.Scope != mcp.TokenScopeRead {
		t.Fatalf("resolved read token = %+v", info)
	}
	if a.mcpResolveToken(mcp.HashToken(readToken)) != "reader" {
		t.Fatalf("legacy name resolver mismatch")
	}
	if info := a.mcpResolveTokenInfo("missing"); info.Name != "" {
		t.Fatalf("missing token resolved to %+v", info)
	}

	// Regenerating the same name replaces the record including its scope.
	if _, err := a.GenerateMCPToken("reader"); err != nil {
		t.Fatal(err)
	}
	views, err = a.ListMCPTokens()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		if v.Name == "reader" && v.Scope != "" {
			t.Fatalf("rotated reader scope = %q, want full/empty", v.Scope)
		}
	}
}

func TestMCPAllowedHostsFromSettings(t *testing.T) {
	dir := t.TempDir()
	a := &App{localStateStore: store.NewLocalStateStore(dir)}
	if err := a.localStateStore.Save(store.LocalState{MCP: &store.MCPSettings{
		AllowedHosts: []string{"dev.example", "*.corp.example"},
	}}); err != nil {
		t.Fatal(err)
	}
	got := a.mcpAllowedHosts()
	if len(got) != 2 || got[0] != "dev.example" || got[1] != "*.corp.example" {
		t.Fatalf("allowedHosts = %+v", got)
	}
}
