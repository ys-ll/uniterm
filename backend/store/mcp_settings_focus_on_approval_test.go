package store

import "testing"

func TestFocusOnApprovalDefaultsToEnabled(t *testing.T) {
	if !DefaultMCPSettings().IsFocusOnApproval() {
		t.Fatal("DefaultMCPSettings must enable focusOnApproval")
	}
	// Older configs unmarshalled without the field leave the pointer nil.
	var legacy MCPSettings
	if !legacy.IsFocusOnApproval() {
		t.Fatal("nil focusOnApproval must default to enabled for legacy configs")
	}
	off := false
	legacy.FocusOnApproval = &off
	if legacy.IsFocusOnApproval() {
		t.Fatal("explicit focusOnApproval=false must be respected")
	}
}

func TestFocusOnApprovalRoundTripAndLegacyLoad(t *testing.T) {
	s := NewLocalStateStore(t.TempDir())

	// Legacy record saved before focusOnApproval existed.
	if err := s.Save(LocalState{MCP: &MCPSettings{Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	state, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.MCP == nil || !state.MCP.IsFocusOnApproval() {
		t.Fatalf("legacy config lost default focusOnApproval=true: %+v", state.MCP)
	}

	// Explicit opt-out round-trips as false.
	enabled, disabled := true, false
	for _, val := range []*bool{&disabled, &enabled} {
		if err := s.Save(LocalState{MCP: &MCPSettings{Enabled: true, FocusOnApproval: val}}); err != nil {
			t.Fatal(err)
		}
		state, err = s.Load()
		if err != nil {
			t.Fatal(err)
		}
		if state.MCP == nil || state.MCP.FocusOnApproval == nil || state.MCP.IsFocusOnApproval() != *val {
			t.Fatalf("focusOnApproval=%v did not round-trip: %+v", *val, state.MCP)
		}
	}
}
