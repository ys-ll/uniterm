package mcp

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func batchConnectTestEnv(approve func(req ApprovalRequest) (bool, error)) (Env, *int, *atomic.Int32, *atomic.Int32) {
	approvals := 0
	var connectCalls atomic.Int32
	var tempCalls atomic.Int32
	env := Env{
		ListConnections: func() []ConnectionSummary {
			return []ConnectionSummary{
				{ID: "conn-a", Name: "web-prod", Type: "ssh", Host: "1.2.3.4", Port: 22, User: "root"},
				{ID: "conn-bad", Name: "broken", Type: "ssh", Host: "1.2.3.5", Port: 22, User: "root"},
			}
		},
		Connect: func(connectionID string) (string, error) {
			connectCalls.Add(1)
			if connectionID == "conn-bad" {
				return "", fmt.Errorf("dial tcp 1.2.3.5:22: connection refused")
			}
			return "sess-" + connectionID, nil
		},
		ConnectTemporary: func(params TempConnectParams) (string, error) {
			tempCalls.Add(1)
			return "sess-temp-" + params.Host, nil
		},
		Approve: func(req ApprovalRequest) (bool, error) {
			approvals++
			return approve(req)
		},
		Policy: func() Policy { return PolicyConfirmWrite },
	}
	return env, &approvals, &connectCalls, &tempCalls
}

func batchConnectCtx() context.Context {
	return context.WithValue(context.Background(), tokenScopeContextKey{}, "full")
}

func TestMCPBatchConnectOneApprovalAndFailureIsolation(t *testing.T) {
	env, approvals, connectCalls, tempCalls := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		return false, nil
	})
	srv := NewServer(env)
	ctx := batchConnectCtx()

	_, out, err := srv.toolConnect(ctx, nil, connectIn{
		Connections: []connectTargetIn{
			{ConnectionID: "conn-a"},
			{ConnectionID: "conn-bad"},
			{Host: "10.0.2.5", Port: 2222, User: "deploy", Name: "jump"},
		},
	})
	if err != nil {
		t.Fatalf("batch connect failed: %v", err)
	}
	if *approvals != 1 {
		t.Fatalf("expected exactly 1 approval for the whole batch, got %d", *approvals)
	}
	if len(out.Sessions) != 3 {
		t.Fatalf("expected 3 results, got %d: %+v", len(out.Sessions), out.Sessions)
	}
	// Results stay in request order with failure isolation.
	r0, r1, r2 := out.Sessions[0], out.Sessions[1], out.Sessions[2]
	if r0.Status != "created" || r0.SessionID != "sess-conn-a" || r0.ConnectionID != "conn-a" {
		t.Fatalf("unexpected first result: %+v", r0)
	}
	if r1.Status != "failed" || r1.SessionID != "" || !strings.Contains(r1.Error, "connection refused") {
		t.Fatalf("unexpected failed result: %+v", r1)
	}
	if r2.Status != "created" || r2.SessionID != "sess-temp-10.0.2.5" || r2.Host != "10.0.2.5" || r2.Name != "jump" {
		t.Fatalf("unexpected temporary result: %+v", r2)
	}
	if connectCalls.Load() != 2 || tempCalls.Load() != 1 {
		t.Fatalf("unexpected dial counts: connect=%d temp=%d", connectCalls.Load(), tempCalls.Load())
	}
}

func TestMCPBatchConnectApprovalCarriesTargetCards(t *testing.T) {
	var got ApprovalRequest
	env, _, _, _ := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		got = req
		return false, nil
	})
	srv := NewServer(env)

	if _, _, err := srv.toolConnect(batchConnectCtx(), nil, connectIn{
		Connections: []connectTargetIn{
			{ConnectionID: "conn-a"},
			{Host: "10.0.2.5"},
		},
	}); err != nil {
		t.Fatalf("batch connect failed: %v", err)
	}
	if len(got.Targets) != 2 {
		t.Fatalf("expected 2 target cards on the approval, got %d", len(got.Targets))
	}
	if got.Targets[0].Name != "web-prod" || got.Targets[0].Host != "1.2.3.4" {
		t.Fatalf("unexpected saved target card: %+v", got.Targets[0])
	}
	if got.Targets[1].Host != "10.0.2.5" {
		t.Fatalf("unexpected temporary target card: %+v", got.Targets[1])
	}
}

func TestMCPBatchConnectSingleTemporaryCard(t *testing.T) {
	var got ApprovalRequest
	env, _, _, _ := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		got = req
		return false, nil
	})
	_, _, err := NewServer(env).toolConnect(batchConnectCtx(), nil, connectIn{
		Connections: []connectTargetIn{{Host: "example.org", Port: 2222, User: "deploy", Name: "jump", IdentityID: "private-id"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The dialog reads Target for batches of one and Targets for larger batches.
	want := ApprovalTarget{Type: "ssh", Host: "example.org", Port: 2222, User: "deploy", Name: "jump"}
	if got.Target == nil || *got.Target != want || len(got.Targets) != 1 || got.Targets[0] != want {
		t.Fatalf("unexpected single batch card: %+v / %+v", got.Target, got.Targets)
	}
}

func TestMCPBatchConnectDenialBlocksAllDials(t *testing.T) {
	env, approvals, connectCalls, tempCalls := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		return false, fmt.Errorf("denied by user: not today")
	})
	srv := NewServer(env)

	_, _, err := srv.toolConnect(batchConnectCtx(), nil, connectIn{
		Connections: []connectTargetIn{
			{ConnectionID: "conn-a"},
			{ConnectionID: "conn-bad"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "user did not approve") {
		t.Fatalf("expected denial error, got %v", err)
	}
	if *approvals != 1 || connectCalls.Load() != 0 || tempCalls.Load() != 0 {
		t.Fatalf("denial must block every dial: approvals=%d connect=%d temp=%d", *approvals, connectCalls.Load(), tempCalls.Load())
	}
}

func TestMCPBatchConnectBypassSkipsApproval(t *testing.T) {
	env, approvals, _, _ := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		t.Fatal("approval must not be requested under bypass policy")
		return false, nil
	})
	env.Policy = func() Policy { return PolicyBypass }
	srv := NewServer(env)

	_, out, err := srv.toolConnect(batchConnectCtx(), nil, connectIn{
		Connections: []connectTargetIn{{ConnectionID: "conn-a"}},
	})
	if err != nil {
		t.Fatalf("bypass batch connect failed: %v", err)
	}
	if *approvals != 0 || len(out.Sessions) != 1 || out.Sessions[0].Status != "created" {
		t.Fatalf("unexpected bypass result: approvals=%d out=%+v", *approvals, out.Sessions)
	}
}

func TestMCPBatchConnectValidation(t *testing.T) {
	env, _, connectCalls, tempCalls := batchConnectTestEnv(func(req ApprovalRequest) (bool, error) {
		return false, nil
	})
	srv := NewServer(env)
	ctx := batchConnectCtx()

	cases := []struct {
		name string
		in   connectIn
	}{
		{"combined single-target fields", connectIn{Connections: []connectTargetIn{{ConnectionID: "conn-a"}}, ConnectionID: "conn-b"}},
		{"entry with both fields", connectIn{Connections: []connectTargetIn{{ConnectionID: "conn-a", Host: "h"}}}},
		{"entry with neither field", connectIn{Connections: []connectTargetIn{{}}}},
		{"over the batch limit", connectIn{Connections: make([]connectTargetIn, mcpBatchConnectMax+1)}},
	}
	for _, tc := range cases {
		if _, _, err := srv.toolConnect(ctx, nil, tc.in); err == nil {
			t.Fatalf("%s: expected validation error", tc.name)
		}
	}
	if connectCalls.Load() != 0 || tempCalls.Load() != 0 {
		t.Fatalf("validation failures must not dial: connect=%d temp=%d", connectCalls.Load(), tempCalls.Load())
	}
}

func TestMCPBatchConnectForeground(t *testing.T) {
	var approvals int
	var cards []ApprovalTarget
	var openCalls atomic.Int32
	var tempCalls atomic.Int32
	srv := NewServer(Env{
		ListConnections: func() []ConnectionSummary {
			return []ConnectionSummary{{ID: "term-a", Name: "core", Type: "ssh", Host: "1.2.3.4", Port: 22, User: "root"}}
		},
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "sess-term-a", Status: "connected"}, {ID: "sess-temp", Status: "connecting"}}
		},
		OpenTerminal: func(connectionID, terminalType, shellPath string) (string, error) {
			openCalls.Add(1)
			if connectionID == "term-bad" {
				return "", fmt.Errorf("dial tcp: timed out")
			}
			return "sess-" + connectionID, nil
		},
		ConnectTemporary: func(params TempConnectParams) (string, error) {
			tempCalls.Add(1)
			if params.Type != "telnet" {
				return "", fmt.Errorf("unexpected temp type %q", params.Type)
			}
			return "sess-temp", nil
		},
		Approve: func(req ApprovalRequest) (bool, error) {
			approvals++
			cards = req.Targets
			return false, nil
		},
		Policy: func() Policy { return PolicyConfirmWrite },
	})

	_, out, err := srv.toolConnectTerminal(batchConnectCtx(), nil, connectTerminalIn{
		Connections: []connectTerminalTargetIn{
			{ConnectionID: "term-a"},
			{ConnectionID: "term-bad"},
			{Type: "telnet", Host: "10.0.2.6", Port: 23},
		},
	})
	if err != nil {
		t.Fatalf("foreground batch connect failed: %v", err)
	}
	if len(cards) != 3 || cards[0].Name != "core" || cards[1].Name != "term-bad" || cards[2].Host != "10.0.2.6" || cards[2].Type != "telnet" || cards[2].Port != 23 {
		t.Fatalf("unexpected approval cards: %+v", cards)
	}
	if approvals != 1 {
		t.Fatalf("expected 1 approval for the foreground batch, got %d", approvals)
	}
	if len(out.Sessions) != 3 || out.Sessions[0].Status != "connected" || out.Sessions[1].Status != "failed" || out.Sessions[2].Status != "created" {
		t.Fatalf("unexpected foreground results: %+v", out.Sessions)
	}
	if openCalls.Load() != 2 || tempCalls.Load() != 1 {
		t.Fatalf("unexpected dial counts: open=%d temp=%d", openCalls.Load(), tempCalls.Load())
	}

	// Ad hoc local/wsl terminals stay single-target in a batch.
	if _, _, err := srv.toolConnectTerminal(batchConnectCtx(), nil, connectTerminalIn{
		Connections: []connectTerminalTargetIn{{Type: "local"}},
	}); err == nil {
		t.Fatal("expected error for temporary local terminal inside a batch")
	}
}

func TestMCPBatchConnectDialConcurrencyBounded(t *testing.T) {
	var cur, max int32
	srv := NewServer(Env{
		Connect: func(connectionID string) (string, error) {
			c := atomic.AddInt32(&cur, 1)
			for {
				m := atomic.LoadInt32(&max)
				if c <= m || atomic.CompareAndSwapInt32(&max, m, c) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			atomic.AddInt32(&cur, -1)
			return "sess-" + connectionID, nil
		},
		Approve: func(req ApprovalRequest) (bool, error) { return false, nil },
		Policy:  func() Policy { return PolicyConfirmWrite },
	})

	entries := make([]connectTargetIn, 2*mcpBatchConnectDialLimit)
	for i := range entries {
		entries[i] = connectTargetIn{ConnectionID: fmt.Sprintf("conn-%d", i)}
	}
	_, out, err := srv.toolConnect(batchConnectCtx(), nil, connectIn{Connections: entries})
	if err != nil {
		t.Fatalf("batch connect failed: %v", err)
	}
	for i, r := range out.Sessions {
		if r.Status != "created" {
			t.Fatalf("target %d unexpectedly failed: %+v", i, r)
		}
	}
	if got := atomic.LoadInt32(&max); got > mcpBatchConnectDialLimit {
		t.Fatalf("dial concurrency %d exceeded the limit %d", got, mcpBatchConnectDialLimit)
	}
}
