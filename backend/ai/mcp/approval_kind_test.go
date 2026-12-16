package mcp

import (
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// approvalEnv builds a server whose Approve callback captures the request.
func approvalEnv(captured *ApprovalRequest, audit *AuditEntry) Env {
	return Env{
		Sessions:     func(id string) (SSHExecutor, bool) { return nil, false },
		Commands:     func(id string) (string, SSHExecutor, bool) { return "", nil, false },
		ListSessions: func() []SessionSummary { return nil },
		ListConnections: func() []ConnectionSummary {
			return []ConnectionSummary{{
				ID: "c1", Name: "prod-db", Type: "ssh", Host: "10.0.0.5", Port: 22, User: "root",
			}}
		},
		Connect: func(id string) (string, error) { return "s-new", nil },
		OpenTerminal: func(connectionID, terminalType, shellPath string) (string, error) {
			return "s-new", nil
		},
		Approve: func(req ApprovalRequest) (bool, error) {
			*captured = req
			return false, nil
		},
		Audit: func(entry AuditEntry) {
			if audit != nil {
				*audit = entry
			}
		},
		Policy: func() Policy { return PolicyConfirmAll },
	}
}

func TestGateExecProducesExecKind(t *testing.T) {
	var captured ApprovalRequest
	var audit AuditEntry
	srv := NewServer(approvalEnv(&captured, &audit))
	req := &mcpsdk.CallToolRequest{}
	if err := srv.gateExecWithPurpose(context.Background(), req, "s1", "ls -la", RiskRead, "inspect files"); err != nil {
		t.Fatalf("gateExecWithPurpose: %v", err)
	}
	if captured.Kind != ApprovalKindExec {
		t.Fatalf("kind = %q, want %q", captured.Kind, ApprovalKindExec)
	}
	if captured.Command != "ls -la" {
		t.Fatalf("command = %q, want ls -la", captured.Command)
	}
	if captured.Purpose != "inspect files" {
		t.Fatalf("purpose = %q, want inspect files", captured.Purpose)
	}
	if captured.Risk != "read" {
		t.Fatalf("risk = %q, want read", captured.Risk)
	}
	if captured.Target != nil {
		t.Fatalf("exec request should not carry a connection target")
	}
	if audit.Kind != ApprovalKindExec || audit.Connection != "s1" {
		t.Fatalf("audit kind/connection = %q/%q, want %q/s1", audit.Kind, audit.Connection, ApprovalKindExec)
	}
}

func TestGateConnectProducesConnectKindWithTarget(t *testing.T) {
	var captured ApprovalRequest
	var audit AuditEntry
	srv := NewServer(approvalEnv(&captured, &audit))
	req := &mcpsdk.CallToolRequest{}
	if err := srv.gateConnect(context.Background(), req, "c1"); err != nil {
		t.Fatalf("gateConnect: %v", err)
	}
	if captured.Kind != ApprovalKindConnect {
		t.Fatalf("kind = %q, want %q", captured.Kind, ApprovalKindConnect)
	}
	if captured.Target == nil {
		t.Fatal("connect request should carry structured target")
	}
	if captured.Target.Name != "prod-db" || captured.Target.Host != "10.0.0.5" || captured.Target.Port != 22 || captured.Target.User != "root" {
		t.Fatalf("unexpected target: %+v", captured.Target)
	}
	if captured.Command != "" {
		t.Fatalf("connect request should have empty command, got %q", captured.Command)
	}
	if audit.Kind != ApprovalKindConnect {
		t.Fatalf("audit kind = %q, want %q", audit.Kind, ApprovalKindConnect)
	}
	if audit.Connection != "c1" {
		t.Fatalf("audit connection = %q, want c1", audit.Connection)
	}
}

func TestGateConnectLocalAndWSLTargets(t *testing.T) {
	cases := []struct {
		target   string
		wantName string
		wantType string
	}{
		{"local:", "Local terminal", "local"},
		{"local:/bin/zsh", "Local terminal", "local"},
		{"wsl:wsl://Ubuntu", "WSL · Ubuntu", "wsl"},
	}
	for _, tc := range cases {
		var captured ApprovalRequest
		srv := NewServer(approvalEnv(&captured, nil))
		req := &mcpsdk.CallToolRequest{}
		if err := srv.gateConnect(context.Background(), req, tc.target); err != nil {
			t.Fatalf("gateConnect(%q): %v", tc.target, err)
		}
		if captured.Target == nil {
			t.Fatalf("gateConnect(%q): missing structured target", tc.target)
		}
		if captured.Target.Name != tc.wantName || captured.Target.Type != tc.wantType {
			t.Fatalf("gateConnect(%q): target = %+v, want name %q type %q", tc.target, captured.Target, tc.wantName, tc.wantType)
		}
	}
}

func TestGateConnectUnknownTargetOmitsCard(t *testing.T) {
	var captured ApprovalRequest
	srv := NewServer(approvalEnv(&captured, nil))
	req := &mcpsdk.CallToolRequest{}
	if err := srv.gateConnect(context.Background(), req, "missing"); err != nil {
		t.Fatalf("gateConnect: %v", err)
	}
	if captured.Kind != ApprovalKindConnect {
		t.Fatalf("kind = %q, want %q", captured.Kind, ApprovalKindConnect)
	}
	if captured.Target != nil {
		t.Fatalf("unknown connection should omit target, got %+v", captured.Target)
	}
}
