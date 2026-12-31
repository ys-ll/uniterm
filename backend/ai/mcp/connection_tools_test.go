package mcp

import (
	"context"
	"testing"
)

func TestMCPListIdentitiesAndCreateConnection(t *testing.T) {
	var created CreateConnectionParams
	var approved []ApprovalRequest
	srv := NewServer(Env{
		ListIdentities: func() []IdentitySummary {
			return []IdentitySummary{
				{ID: "id-1", Name: "prod-root", Username: "root", AuthType: "key"},
			}
		},
		CreateConnection: func(params CreateConnectionParams) (ConnectionSummary, error) {
			created = params
			return ConnectionSummary{
				ID:         "conn-new",
				Name:       params.Name,
				Type:       params.Type,
				Host:       params.Host,
				Port:       22,
				User:       "root",
				IdentityID: params.IdentityID,
			}, nil
		},
		Approve: func(req ApprovalRequest) (bool, error) {
			approved = append(approved, req)
			return false, nil
		},
		Policy: func() Policy { return PolicyConfirmWrite },
	})

	ctx := context.WithValue(context.Background(), tokenScopeContextKey{}, "full")

	_, listOut, err := srv.toolListIdentities(ctx, nil, listIdentitiesIn{})
	if err != nil {
		t.Fatalf("toolListIdentities failed: %v", err)
	}
	if len(listOut.Identities) != 1 || listOut.Identities[0].ID != "id-1" || listOut.Identities[0].AuthType != "key" {
		t.Fatalf("unexpected identities: %+v", listOut.Identities)
	}

	_, createOut, err := srv.toolCreateConnection(ctx, nil, createConnectionIn{
		Name:       "Prod Web",
		Type:       "ssh",
		Host:       "10.0.1.10",
		IdentityID: "id-1",
	})
	if err != nil {
		t.Fatalf("toolCreateConnection failed: %v", err)
	}
	if createOut.Connection.ID != "conn-new" || created.IdentityID != "id-1" || created.Host != "10.0.1.10" {
		t.Fatalf("unexpected created connection: out=%+v params=%+v", createOut.Connection, created)
	}
	if len(approved) != 1 {
		t.Fatalf("expected 1 approval request for create_connection, got %d", len(approved))
	}
}

func TestMCPTemporaryConnectBackgroundAndForeground(t *testing.T) {
	var tempCalls []TempConnectParams
	srv := NewServer(Env{
		ConnectTemporary: func(params TempConnectParams) (string, error) {
			tempCalls = append(tempCalls, params)
			return "sess-temp-1", nil
		},
		Approve: func(req ApprovalRequest) (bool, error) { return false, nil },
		Policy:  func() Policy { return PolicyBypass },
	})

	ctx := context.WithValue(context.Background(), tokenScopeContextKey{}, "full")

	// Background mode temporary SSH
	_, bgOut, err := srv.toolConnect(ctx, nil, connectIn{
		Host:       "10.0.2.5",
		Port:       2222,
		IdentityID: "prod-key",
		Name:       "Temp SSH",
	})
	if err != nil {
		t.Fatalf("toolConnect temporary failed: %v", err)
	}
	if bgOut.SessionID != "sess-temp-1" || len(tempCalls) != 1 || tempCalls[0].Type != "ssh" || tempCalls[0].IdentityID != "prod-key" {
		t.Fatalf("unexpected background temp connect: out=%+v calls=%+v", bgOut, tempCalls)
	}

	// Reject combining connectionId and host
	if _, _, err := srv.toolConnect(ctx, nil, connectIn{ConnectionID: "c1", Host: "10.0.2.5"}); err == nil {
		t.Fatal("expected error when combining connectionId and host")
	}

	// Foreground mode temporary telnet
	_, fgOut, err := srv.toolConnectTerminal(ctx, nil, connectTerminalIn{
		Type: "telnet",
		Host: "10.0.2.6",
		Port: 23,
	})
	if err != nil {
		t.Fatalf("toolConnectTerminal temporary failed: %v", err)
	}
	if fgOut.SessionID != "sess-temp-1" || len(tempCalls) != 2 || tempCalls[1].Type != "telnet" {
		t.Fatalf("unexpected foreground temp connect: out=%+v calls=%+v", fgOut, tempCalls)
	}
}
