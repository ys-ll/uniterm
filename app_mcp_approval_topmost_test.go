package main

import "testing"

func TestReleaseMCPApprovalKeepsTopmostUntilLastPending(t *testing.T) {
	pending := map[string]chan mcpApprovalVerdict{
		"req-1": make(chan mcpApprovalVerdict, 1),
		"req-2": make(chan mcpApprovalVerdict, 1),
	}

	// First request finishes while another approval is still pending.
	if releaseMCPApproval(pending, "req-1", true) {
		t.Fatal("must not release topmost while another approval is pending")
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending approval left, got %d", len(pending))
	}

	// Last request finishes (resolved or timed out): release the hold.
	if !releaseMCPApproval(pending, "req-2", true) {
		t.Fatal("expected topmost to be released after the last approval ends")
	}
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending approvals, got %d", len(pending))
	}
}

func TestReleaseMCPApprovalWithoutHoldDoesNotToggleWindow(t *testing.T) {
	pending := map[string]chan mcpApprovalVerdict{
		"req-1": make(chan mcpApprovalVerdict, 1),
	}
	// Setting disabled: window topmost was never turned on by us.
	if releaseMCPApproval(pending, "req-1", false) {
		t.Fatal("must not call SetAlwaysOnTop(false) when no topmost hold was taken")
	}
	if len(pending) != 0 {
		t.Fatalf("approval entry was not cleaned up: %+v", pending)
	}
}
