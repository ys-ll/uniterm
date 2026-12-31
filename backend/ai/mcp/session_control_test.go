package mcp

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSessionControl_ReadWriteSeparation(t *testing.T) {
	var sent atomic.Int32
	srv := NewServer(Env{
		ExecMode: func() string { return ModeForeground },
		Policy:   func() Policy { return PolicyBypass },
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}}
		},
		Capture: func(sessionID string, tailLines int) (string, error) {
			return "prompt$ ls", nil
		},
		SendKey: func(sessionID, text, control string, sendEnter bool) error {
			sent.Add(1)
			return nil
		},
		RequireAttach: func() bool { return true },
	})

	ctx := context.WithValue(context.Background(), tokenScopeContextKey{}, TokenScopeFull)
	ctx = context.WithValue(ctx, tokenNameContextKey{}, "claude")

	// Before attaching, capture is rejected when RequireAttach is true.
	if _, _, err := srv.toolUnitermCapture(ctx, nil, unitermCaptureIn{SessionID: "s1"}); err == nil || !strings.Contains(err.Error(), "not attached") {
		t.Fatalf("expected not-attached error, got %v", err)
	}

	// Attach read-only.
	_, attachOut, err := srv.toolUnitermAttach(ctx, nil, unitermAttachIn{SessionID: "s1", Access: SessionAccessRead})
	if err != nil {
		t.Fatalf("read attach failed: %v", err)
	}
	if !attachOut.Attached || attachOut.Access != SessionAccessRead {
		t.Fatalf("unexpected attach result: %+v", attachOut)
	}

	// Read succeeds in read-only mode.
	_, capOut, err := srv.toolUnitermCapture(ctx, nil, unitermCaptureIn{SessionID: "s1"})
	if err != nil || capOut.Screen != "prompt$ ls" {
		t.Fatalf("capture in read mode failed: out=%+v err=%v", capOut, err)
	}

	// Write is strictly rejected in read-only mode.
	if _, _, err := srv.toolUnitermSendKey(ctx, nil, unitermSendKeyIn{SessionID: "s1", Input: "whoami"}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("expected read-only error, got %v", err)
	}
	if sent.Load() != 0 {
		t.Fatalf("SendKey must not run in read-only mode, called %d times", sent.Load())
	}

	// Upgrade to write mode.
	if _, _, err := srv.toolUnitermAttach(ctx, nil, unitermAttachIn{SessionID: "s1", Access: SessionAccessWrite}); err != nil {
		t.Fatalf("write attach failed: %v", err)
	}
	if _, _, err := srv.toolUnitermSendKey(ctx, nil, unitermSendKeyIn{SessionID: "s1", Input: "whoami"}); err != nil {
		t.Fatalf("send_key after write attach failed: %v", err)
	}
	if sent.Load() != 1 {
		t.Fatalf("expected SendKey once, got %d", sent.Load())
	}

	// Detach revokes access again.
	if _, _, err := srv.toolUnitermDetach(ctx, nil, unitermDetachIn{SessionID: "s1"}); err != nil {
		t.Fatalf("detach failed: %v", err)
	}
	if _, _, err := srv.toolUnitermCapture(ctx, nil, unitermCaptureIn{SessionID: "s1"}); err == nil {
		t.Fatal("expected capture to fail after detach")
	}
}

// TestSessionControl_TakeoverInvalidatesInFlightApproval verifies that if the
// user takes over a session while an approval dialog is open, approving the
// stale dialog (even after handing control back to the same agent!) NEVER
// executes or replays the previously queued input.
func TestSessionControl_TakeoverInvalidatesInFlightApproval(t *testing.T) {
	var sent atomic.Int32
	approvalStarted := make(chan ApprovalRequest, 1)
	releaseApproval := make(chan bool, 1)
	cancelled := make(chan string, 1)

	srv := NewServer(Env{
		ExecMode: func() string { return ModeForeground },
		Policy:   func() Policy { return PolicyConfirmWrite },
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}}
		},
		Approve: func(req ApprovalRequest) (bool, error) {
			approvalStarted <- req
			// Wait for test to simulate clicking "Allow" on the stale dialog.
			<-releaseApproval
			return false, nil
		},
		CancelSessionApprovals: func(sessionID, reason string) {
			select {
			case cancelled <- sessionID + ":" + reason:
			default:
			}
		},
		SendKey: func(sessionID, text, control string, sendEnter bool) error {
			sent.Add(1)
			return nil
		},
	})

	// Grant write access to agent "tako".
	if _, err := srv.SetSessionAccess("s1", SessionAccessWrite, "tako"); err != nil {
		t.Fatalf("SetSessionAccess: %v", err)
	}

	ctx := context.WithValue(context.Background(), tokenScopeContextKey{}, TokenScopeFull)
	ctx = context.WithValue(ctx, tokenNameContextKey{}, "tako")

	// Agent submits an input that requires approval; dialog stays open.
	done := make(chan error, 1)
	go func() {
		_, _, err := srv.toolUnitermSendKey(ctx, nil, unitermSendKeyIn{
			SessionID: "s1",
			Input:     "rm -rf /tmp/test",
		})
		done <- err
	}()

	<-approvalStarted

	// User takes over while the approval dialog is still open.
	st := srv.TakeoverSession("s1")
	if st.Mode != SessionAccessNone {
		t.Fatalf("expected mode=none after takeover, got %q", st.Mode)
	}
	select {
	case c := <-cancelled:
		if !strings.HasPrefix(c, "s1:") {
			t.Fatalf("unexpected cancel notification: %q", c)
		}
	default:
		t.Fatal("expected CancelSessionApprovals to be called on takeover")
	}

	// Even if the user subsequently hands write control BACK to the SAME agent
	// before clicking "Allow" on the old dialog...
	if _, err := srv.SetSessionAccess("s1", SessionAccessWrite, "tako"); err != nil {
		t.Fatalf("re-grant SetSessionAccess: %v", err)
	}

	// ...clicking "Allow" on the stale dialog must NOT replay the old input!
	releaseApproval <- true

	err := <-done
	if err == nil || !strings.Contains(err.Error(), "invalidated") {
		t.Fatalf("expected stale approval to be invalidated, got %v", err)
	}
	if sent.Load() != 0 {
		t.Fatalf("stale input was replayed! SendKey called %d times", sent.Load())
	}
}
