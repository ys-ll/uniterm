package main

import (
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/ai/mcp"
)

func TestShouldSurfaceApprovalOSNotification(t *testing.T) {
	cases := []struct {
		name          string
		windowPresent bool
		focused       bool
		minimised     bool
		want          bool
	}{
		{"visible and focused shows in-app only", true, true, false, false},
		{"unfocused window needs OS surface", true, false, false, true},
		{"minimised window needs OS surface", true, false, true, true},
		{"minimised but focused flag still surfaces", true, true, true, true},
		{"missing window surfaces OS", false, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldSurfaceApprovalOSNotification(tc.windowPresent, tc.focused, tc.minimised)
			if got != tc.want {
				t.Fatalf("shouldSurfaceApprovalOSNotification(%v,%v,%v) = %v, want %v",
					tc.windowPresent, tc.focused, tc.minimised, got, tc.want)
			}
		})
	}
}

func TestMCPApprovalSnapshotLifecycle(t *testing.T) {
	a := &App{}
	if got := a.GetPendingMCPApprovals(); got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty snapshot on fresh app, got %#v", got)
	}

	ch1 := make(chan mcpApprovalVerdict, 1)
	ch2 := make(chan mcpApprovalVerdict, 1)
	p1 := a.registerMCPApproval(mcp.ApprovalRequest{
		ID: "req-1", Kind: "connect", Client: "agent-a", Connection: "conn-1",
		CreatedAt: 1000, Cacheable: false,
	}, ch1)
	a.registerMCPApproval(mcp.ApprovalRequest{
		ID: "req-2", Kind: "exec", Client: "agent-b", Connection: "conn-2",
		Command: "ls", CreatedAt: 2000, Cacheable: true,
	}, ch2)

	if p1.TimeoutMs != int64(mcp.DefaultApprovalTimeout/time.Millisecond) || p1.TimeoutMs <= 0 {
		t.Fatalf("unexpected timeoutMs in payload: %d", p1.TimeoutMs)
	}
	snap := a.GetPendingMCPApprovals()
	if len(snap) != 2 {
		t.Fatalf("expected 2 pending approvals, got %d", len(snap))
	}

	// Resolving req-1 through its channel + completeMCPApproval removes only req-1.
	ch1 <- mcpApprovalVerdict{Approved: true, Always: true}
	<-ch1
	a.completeMCPApproval("req-1")
	snap = a.GetPendingMCPApprovals()
	if len(snap) != 1 || snap[0].ID != "req-2" || snap[0].Command != "ls" {
		t.Fatalf("expected only req-2 remaining, got %+v", snap)
	}

	// Timing out req-2 removes it without touching mcpTopmostHeld when no topmost was taken.
	a.completeMCPApproval("req-2")
	if got := a.GetPendingMCPApprovals(); len(got) != 0 {
		t.Fatalf("expected empty snapshot after completion, got %+v", got)
	}
	if a.mcpTopmostHeld {
		t.Fatal("mcpTopmostHeld must remain false when no topmost hold was taken")
	}
}
