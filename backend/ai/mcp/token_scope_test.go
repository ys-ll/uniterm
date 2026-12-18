package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRequireScope(t *testing.T) {
	srv := NewServer(Env{})
	ctxWith := func(scope string) context.Context {
		return context.WithValue(context.Background(), tokenScopeContextKey{}, scope)
	}
	cases := []struct {
		scope   string
		need    string
		wantErr bool
	}{
		{"", "read", false},
		{"", "write", false},
		{TokenScopeFull, "write", false},
		{TokenScopeRead, "read", false},
		{TokenScopeRead, "write", true},
		{"admin", "read", true},
		{"admin", "write", true},
	}
	for _, tc := range cases {
		err := srv.requireScope(ctxWith(tc.scope), tc.need)
		if (err != nil) != tc.wantErr {
			t.Errorf("requireScope(scope=%q, need=%q) err=%v, wantErr=%v", tc.scope, tc.need, err, tc.wantErr)
		}
	}
}

type scopeCountingExecutor struct {
	calls int
}

func (e *scopeCountingExecutor) MCPExec(cmd string, syncMs, hardMs, maxOut int) ([]byte, []byte, int, string, error) {
	e.calls++
	return []byte("ok\n"), nil, 0, "", nil
}
func (e *scopeCountingExecutor) MCPLatestOutput(id string, off, max int) ([]byte, []byte, int, string, error) {
	return nil, nil, -1, "unknown", nil
}
func (e *scopeCountingExecutor) MCPInterrupt(id, sig string) error { return nil }

func TestTokenScopeEnforcementEndToEnd(t *testing.T) {
	exec := &scopeCountingExecutor{}
	env := Env{
		Sessions:     func(id string) (SSHExecutor, bool) { return exec, id == "s1" },
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}} },
		Approve:      func(req ApprovalRequest) (bool, error) { return false, nil },
		Audit:        func(entry AuditEntry) {},
		Policy:       func() Policy { return PolicyBypass },
	}
	srv := NewServer(env)
	readToken, readHash := GenerateToken()
	fullToken, fullHash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{
		readHash: {Name: "reader", Scope: TokenScopeRead},
		fullHash: {Name: "writer", Scope: TokenScopeFull},
	})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	endpoint := "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp"
	connect := func(token string) *mcp.ClientSession {
		client := mcp.NewClient(&mcp.Implementation{Name: "scope-probe", Version: "1"}, nil)
		cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint:   endpoint,
			HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}},
		}, nil)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		return cs
	}

	readCS := connect(readToken)
	defer readCS.Close()
	res, err := readCS.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("read token list_sessions: err=%v res=%+v", err, res)
	}
	res, err = readCS.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "s1", "command": "echo hi"},
	})
	if err != nil {
		t.Fatalf("write call transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("read token exec_command must fail with a tool error, got %+v", res)
	}
	if exec.calls != 0 {
		t.Fatalf("executor invoked %d times by a read-only token", exec.calls)
	}

	fullCS := connect(fullToken)
	defer fullCS.Close()
	res, err = fullCS.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "s1", "command": "echo hi"},
	})
	if err != nil || res.IsError {
		t.Fatalf("full token exec_command: err=%v res=%+v", err, res)
	}
	if exec.calls != 1 {
		t.Fatalf("executor calls = %d, want 1", exec.calls)
	}
}

func TestValidRequestHost(t *testing.T) {
	cases := []struct {
		name        string
		host        string
		allowRemote bool
		allowed     []string
		want        bool
	}{
		{"local-loopback-v4", "127.0.0.1:61207", false, nil, true},
		{"local-loopback-name", "localhost:61207", false, nil, true},
		{"local-loopback-v6", "[::1]:61207", false, nil, true},
		{"local-remote-ip-rejected", "192.168.1.5:61207", false, nil, false},
		{"local-hostname-rejected", "dev.example:61207", false, nil, false},
		{"remote-ip-allowed", "192.168.1.5:61207", true, nil, true},
		{"remote-hostname-default-permissive", "dev.example:61207", true, nil, true},
		{"allowlist-exact", "dev.example:61207", true, []string{"dev.example"}, true},
		{"allowlist-exact-no-port", "dev.example", true, []string{"dev.example"}, true},
		{"allowlist-case-insensitive", "DEV.EXAMPLE:61207", true, []string{"Dev.Example"}, true},
		{"allowlist-wildcard-subdomain", "a.corp.example:61207", true, []string{"*.corp.example"}, true},
		{"allowlist-wildcard-apex-rejected", "corp.example:61207", true, []string{"*.corp.example"}, false},
		{"allowlist-other-host-rejected", "evil.example:61207", true, []string{"dev.example"}, false},
		{"allowlist-default-rejects-hostname", "dev.example:61207", true, []string{"other.example"}, false},
		{"allowlist-keeps-ip-and-loopback", "192.168.1.5:61207", true, []string{"dev.example"}, true},
		{"allowlist-keeps-loopback", "localhost:61207", true, []string{"dev.example"}, true},
		{"allowlist-entry-with-scheme", "dev.example:61207", true, []string{"http://dev.example:61207/path"}, true},
		{"empty-host-rejected", "", false, nil, false},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
		r.Host = tc.host
		if got := validRequestHost(r, tc.allowRemote, tc.allowed); got != tc.want {
			t.Errorf("%s: validRequestHost(%q, %v, %v) = %v, want %v", tc.name, tc.host, tc.allowRemote, tc.allowed, got, tc.want)
		}
	}
}

func TestAuthMiddlewareRejectsHostOutsideAllowlist(t *testing.T) {
	srv := NewServer(Env{AllowedHosts: func() []string { return []string{"dev.example"} }})
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "host-agent"}})
	if err := srv.Start(0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	handler := srv.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		host string
		want int
	}{
		{"dev.example:61207", http.StatusOK},
		{"other.example:61207", http.StatusForbidden},
		{"192.168.1.5:61207", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
		req.Host = tc.host
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("host %q: status = %d, want %d", tc.host, rec.Code, tc.want)
		}
	}
}
