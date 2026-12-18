package store

import "testing"

func TestMCPSettingsAllowedOriginsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewLocalStateStore(dir)
	want := []string{"http://localhost:3000", "https://web.example"}
	if err := s.Save(LocalState{MCP: &MCPSettings{AllowedOrigins: want}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.MCP == nil || len(got.MCP.AllowedOrigins) != len(want) {
		t.Fatalf("allowedOrigins = %+v", got.MCP)
	}
	for i := range want {
		if got.MCP.AllowedOrigins[i] != want[i] {
			t.Fatalf("allowedOrigins = %+v, want %+v", got.MCP.AllowedOrigins, want)
		}
	}
}
