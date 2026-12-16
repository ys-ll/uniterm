package main

import (
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
)

func TestMCPApprovalScopeIsolation(t *testing.T) {
	sm := session.NewSessionManager()
	a := &App{sessionManager: sm}

	// Saved profiles keep one scope across reconnects.
	first := session.NewLocalSession("saved-session-1")
	first.SetConnectionProfileID("profile-local")
	sm.Add(first)
	if got := a.mcpApprovalScope("saved-session-1"); got != "cfg:profile-local" {
		t.Fatalf("saved scope = %q, want cfg:profile-local", got)
	}
	second := session.NewLocalSession("saved-session-2")
	second.SetConnectionProfileID("profile-local")
	sm.Add(second)
	if got := a.mcpApprovalScope("saved-session-2"); got != "cfg:profile-local" {
		t.Fatalf("reconnected saved scope = %q, want cfg:profile-local", got)
	}

	// Ad-hoc terminals without a profile id must not share a scope, even
	// when their configured log identity is identical.
	adhocA := session.NewWSLSession("adhoc-a")
	adhocA.SetLogIdentity("wsl", "")
	sm.Add(adhocA)
	adhocB := session.NewWSLSession("adhoc-b")
	adhocB.SetLogIdentity("wsl", "")
	sm.Add(adhocB)
	scopeA, scopeB := a.mcpApprovalScope("adhoc-a"), a.mcpApprovalScope("adhoc-b")
	if scopeA == "" || scopeB == "" || scopeA == scopeB {
		t.Fatalf("ad-hoc scopes = %q / %q, want distinct non-empty scopes", scopeA, scopeB)
	}

	if got := a.mcpApprovalScope("missing"); got != "" {
		t.Fatalf("missing session scope = %q, want empty", got)
	}
}
