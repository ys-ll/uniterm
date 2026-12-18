package store

import "testing"

func TestMCPSettingsAllowedHostsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewLocalStateStore(dir)
	want := []string{"dev.example", "*.corp.example"}
	if err := s.Save(LocalState{MCP: &MCPSettings{AllowedHosts: want}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.MCP == nil || len(got.MCP.AllowedHosts) != len(want) {
		t.Fatalf("allowedHosts = %+v", got.MCP)
	}
	for i := range want {
		if got.MCP.AllowedHosts[i] != want[i] {
			t.Fatalf("allowedHosts = %+v, want %+v", got.MCP.AllowedHosts, want)
		}
	}
}
