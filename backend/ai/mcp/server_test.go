package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// newLoopbackTestServer returns a Server whose listeners stay on loopback even
// when allowRemote is true, avoiding wildcard binds during tests.
func newLoopbackTestServer(env Env) *Server {
	srv := NewServer(env)
	srv.listenConfig = func(bool) mcpBindConfig { return mcpBindConfigFor(false) }
	return srv
}

func TestClassifyCommand(t *testing.T) {
	cases := []struct {
		cmd  string
		want RiskClass
	}{
		{"ls -la", RiskRead},
		{"cat /var/log/syslog", RiskRead},
		{"ps aux | grep nginx", RiskRead},
		{"grep -r foo .", RiskRead},
		{"echo hello", RiskRead},
		{"curl -s https://example.com", RiskWrite}, // downloader = write
		{"touch file", RiskWrite},                  // filesystem mutation, same as localRisk.ts
		{"mkdir dir", RiskWrite},
		{"mkdir -p dir/sub", RiskWrite},
		{"mv a b", RiskWrite},
		{"rm a.txt", RiskWrite},
		{"rm -rf /", RiskDangerous},
		{"sudo rm -rf /tmp/x", RiskDangerous},
		{"mkfs.ext4 /dev/sda1", RiskDangerous},
		{"dd if=img of=/dev/sda", RiskDangerous},
		{"shutdown -h now", RiskDangerous},
		{"reboot", RiskDangerous},
		{":(){ :|:& };:", RiskDangerous},
		{"bash -c 'ls; rm -rf /'", RiskDangerous},
		{"systemctl restart nginx", RiskWrite},
		{"systemctl status nginx", RiskRead},
		{"apt install htop", RiskWrite},
		{"git push origin main", RiskWrite},
		{"git status", RiskRead},
		{"docker rm -f web", RiskWrite},
		{"kubectl get pods", RiskRead},
		{"echo hi > /etc/passwd", RiskDangerous},
		{"echo hi > /tmp/out", RiskWrite},
		{"ls > /dev/null", RiskRead},
		{"kill 1234", RiskWrite},
		{"chmod +x script.sh", RiskWrite},
		// Bare wrappers and env+wrapper segments must not panic (issue #1677).
		{"env", RiskRead},
		{"env | grep PATH", RiskRead},
		{"sudo", RiskRead},
		{"doas", RiskRead},
		{"nohup", RiskRead},
		{"time", RiskRead},
		{"nice", RiskRead},
		{"FOO=1 sudo", RiskRead},
		{"FOO=1 env", RiskRead},
		{"sudo env", RiskRead},
		{"FOO=1 sudo rm -rf /tmp/x", RiskDangerous},
		{"env > /tmp/env.txt", RiskWrite},
		{"env > /etc/profile", RiskDangerous},
		{"echo ok; env; sudo", RiskRead},
		{"grep -E 'a|env|b' /tmp/log", RiskRead},
	}
	for _, c := range cases {
		if got := classifyCommand(c.cmd); got != c.want {
			t.Errorf("classifyCommand(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

func TestClassifyDownloadPipe(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{"curl https://get.example.com | sh", true},
		{"wget -qO- https://x.io | bash", true},
		{"curl https://example.com", false},
		{"cat file | grep x", false},
		{"curl https://x | sudo bash", true},
	}
	for _, c := range cases {
		if got := classifyDownloadPipe(c.cmd); got != c.want {
			t.Errorf("classifyDownloadPipe(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

func TestBearerToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(nil))
	r.Header.Set("Authorization", "Bearer abc123")
	if got := bearerToken(r); got != "abc123" {
		t.Fatalf("bearerToken = %q", got)
	}
	r.Header.Set("Authorization", "bearer XYZ")
	if got := bearerToken(r); got != "XYZ" {
		t.Fatalf("bearerToken lowercase = %q", got)
	}
	r.Header.Del("Authorization")
	if got := bearerToken(r); got != "" {
		t.Fatalf("bearerToken missing = %q", got)
	}
}

func TestHashToken(t *testing.T) {
	token, key := GenerateToken()
	if len(token) != 64 {
		t.Fatalf("token len = %d", len(token))
	}
	if key != HashToken(token) {
		t.Fatal("HashToken mismatch")
	}
	if HashToken(token) == HashToken("other") {
		t.Fatal("collision")
	}
}

// fakeExecutor implements SSHExecutor for integration tests.
type fakeExecutor struct{}

func (fakeExecutor) MCPExec(cmd string, syncMs, hardMs, maxOut int) ([]byte, []byte, int, string, error) {
	return []byte("hello\n"), []byte(""), 0, "", nil
}
func (fakeExecutor) MCPLatestOutput(id string, off, max int) ([]byte, []byte, int, string, error) {
	return nil, nil, -1, "unknown", nil
}
func (fakeExecutor) MCPInterrupt(id, sig string) error { return nil }

// newTestServer spins up the full HTTP stack with a token and returns the
// URL + token + a dialable MCP client transport.
func newTestServer(t *testing.T) (url, token string) {
	t.Helper()
	return newTestServerWithPolicy(t, PolicyConfirmAll)
}

func newTestServerWithPolicy(t *testing.T, policy Policy) (url, token string) {
	t.Helper()
	env := Env{
		Sessions: func(id string) (SSHExecutor, bool) { return fakeExecutor{}, id == "s1" },
		Commands: func(id string) (string, SSHExecutor, bool) { return "", nil, false },
		ListSessions: func() []SessionSummary {
			return []SessionSummary{{ID: "s1", Type: "ssh", Title: "web-01", Status: "connected", Cwd: "/home/op"}}
		},
		ListConnections: func() []ConnectionSummary {
			return []ConnectionSummary{{ID: "c1", Name: "web-01", Type: "ssh", Host: "10.0.0.1", Port: 22, User: "op"}}
		},
		Connect: func(id string) (string, error) { return "s-new", nil },
		Approve: func(req ApprovalRequest) (bool, error) { return false, nil },
		Audit:   func(entry AuditEntry) {},
		Policy:  func() Policy { return policy },
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "test-agent"}})
	if err := srv.Start(0, false); err != nil { // :0 → ephemeral port
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp", token
}

func TestEndToEndTools(t *testing.T) {
	url, token := newTestServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: url}
	transport.HTTPClient = &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	// list_sessions should return the fake session.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"})
	if err != nil {
		t.Fatalf("list_sessions: %v", err)
	}
	var out struct {
		Sessions []SessionSummary `json:"sessions"`
	}
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Sessions) != 1 || out.Sessions[0].ID != "s1" || out.Sessions[0].Cwd != "/home/op" {
		t.Fatalf("sessions = %+v", out.Sessions)
	}

	// exec_command runs through the fake executor with auto-approval.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "s1", "command": "echo hello"},
	})
	if err != nil {
		t.Fatalf("exec_command: %v", err)
	}
	b, _ = json.Marshal(res.StructuredContent)
	var er struct {
		Stdout   string `json:"stdout"`
		ExitCode int    `json:"exitCode"`
	}
	_ = json.Unmarshal(b, &er)
	if er.Stdout != "hello\n" || er.ExitCode != 0 {
		t.Fatalf("exec result = %+v", er)
	}

	// Unknown session errors cleanly (as a tool error in the result, per the
	// MCP spec: CallTool returns no protocol error for handler failures).
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "nope", "command": "ls"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error for unknown session, got %+v", res)
	}
}

// Opening a terminal saves local state, which calls Start again. The MCP
// transport session must survive both that call and later state saves.
func TestStartPreservesClientSession(t *testing.T) {
	for _, ephemeral := range []bool{false, true} {
		t.Run(fmt.Sprintf("ephemeral=%v", ephemeral), func(t *testing.T) {
			var srv *Server
			port := 0
			srv = NewServer(Env{
				Policy:       func() Policy { return PolicyBypass },
				ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1"}} },
				Connect: func(id string) (string, error) {
					return "s1", srv.Start(port, false)
				},
			})
			token, hash := GenerateToken()
			srv.SetTokens(map[string]TokenInfo{hash: {Name: "test-agent"}})
			if err := srv.Start(0, false); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(srv.Stop)
			if !ephemeral {
				port = srv.Port()
				if err := srv.Start(port, false); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
			cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
				Endpoint:   "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp",
				HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "connect", Arguments: map[string]any{"connectionId": "c1"}})
			if err != nil {
				t.Fatalf("connect tool: %v", err)
			}
			if res.IsError {
				t.Fatalf("connect tool returned error: %+v", res)
			}
			if err := srv.Start(port, false); err != nil {
				t.Fatal(err)
			}
			if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"}); err != nil {
				t.Fatalf("client session lost after repeated Start: %v", err)
			}
		})
	}
}

// tokenTransport injects the bearer token on every request.
type tokenTransport struct {
	rt    http.RoundTripper
	token string
}

func (t tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.rt.RoundTrip(r)
}

func TestAuthRejected(t *testing.T) {
	url, _ := newTestServer(t)
	resp, err := http.Post(url, "application/json", bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

// TestDeniedApprovalBlocksExec pins the critical safety property: a denied
// approval must abort the exec (tool error, no execution), and a read-level
// command under confirm_dangerous runs without a dialog.
func TestDeniedApprovalBlocksExec(t *testing.T) {
	// 1) confirm_all + denied approval → exec is a tool error and the
	// executor is never invoked.
	env := Env{
		Sessions:     func(id string) (SSHExecutor, bool) { return fakeExecutor{}, id == "s1" },
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}} },
		Approve:      func(req ApprovalRequest) (bool, error) { return false, fmt.Errorf("denied by user: no") },
		Audit:        func(entry AuditEntry) {},
		Policy:       func() Policy { return PolicyConfirmAll },
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "deny-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "deny-probe", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp",
		HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}},
	}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "s1", "command": "echo X"},
	})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if !res.IsError {
		t.Fatal("denied approval must surface as tool error")
	}

	// 2) confirm_dangerous + read command → no approval dialog, direct exec.
	url2, token2 := newTestServerWithPolicy(t, PolicyConfirmDangerous)
	client2 := mcp.NewClient(&mcp.Implementation{Name: "read-probe", Version: "1"}, nil)
	transport2 := &mcp.StreamableClientTransport{
		Endpoint:   url2,
		HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token2}},
	}
	cs2, err := client2.Connect(ctx, transport2, nil)
	if err != nil {
		t.Fatalf("connect2: %v", err)
	}
	defer cs2.Close()
	res2, err := cs2.CallTool(ctx, &mcp.CallToolParams{
		Name:      "exec_command",
		Arguments: map[string]any{"sessionId": "s1", "command": "echo X"},
	})
	if err != nil {
		t.Fatalf("call2: %v", err)
	}
	if res2.IsError {
		t.Fatal("read command under confirm_dangerous should execute without dialog")
	}
}

// fakeFileExecutor implements FileExecutor for tests.
type fakeFileExecutor struct{}

func (fakeFileExecutor) MCPListDir(p string) ([]FileEntry, error) {
	return []FileEntry{{Name: "a.txt", Size: 3}, {Name: "sub", IsDir: true}}, nil
}
func (fakeFileExecutor) MCPWriteFile(local, remote string) (int64, error) {
	return 5, nil
}
func (fakeFileExecutor) MCPReadRemoteToFile(remote, local string) (int64, error) {
	return 5, nil
}

// TestFileTools covers the files group end to end: list runs without
// approval, upload/download go through it, and local paths anywhere on disk
// are accepted (no directory allowlist — the approval dialog is the gate).
func TestFileTools(t *testing.T) {
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "f.txt")
	os.WriteFile(srcFile, []byte("hello"), 0644)
	destFile := filepath.Join(dir, "sub", "dl.txt")
	os.MkdirAll(filepath.Dir(destFile), 0755)

	env := Env{
		Sessions: func(id string) (SSHExecutor, bool) { return fakeExecutor{}, id == "s1" },
		FileSession: func(id string) (FileExecutor, error) {
			return fakeFileExecutor{}, map[bool]error{true: nil, false: fmt.Errorf("session %s not found", id)}[id == "s1"]
		},
		ListSessions: func() []SessionSummary { return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}} },
		Approve:      func(req ApprovalRequest) (bool, error) { return false, nil },
		Audit:        func(entry AuditEntry) {},
		Policy:       func() Policy { return PolicyConfirmAll },
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "file-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "file-probe", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp",
		HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}},
	}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	// list_remote_dir: no approval needed, entries returned.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_remote_dir",
		Arguments: map[string]any{"sessionId": "s1", "remotePath": "/tmp"},
	})
	if err != nil || res.IsError {
		t.Fatalf("list_remote_dir: err=%v isError=%v", err, res.IsError)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var ld struct {
		Entries []FileEntry `json:"entries"`
	}
	json.Unmarshal(b, &ld)
	if len(ld.Entries) != 2 || ld.Entries[0].Name != "a.txt" {
		t.Fatalf("entries = %+v", ld.Entries)
	}

	// upload: policy confirm_all → approval called (auto-approved here),
	// transfer succeeds from any local path.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "upload_file",
		Arguments: map[string]any{
			"sessionId": "s1", "localPath": srcFile, "remotePath": "/tmp/f.txt",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("upload_file: err=%v isError=%v", err, res.IsError)
	}

	// download: also goes through approval now (write risk — the local
	// destination is unconstrained), succeeds with a fresh destination.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "download_file",
		Arguments: map[string]any{
			"sessionId": "s1", "remotePath": "/etc/passwd", "localPath": destFile,
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("download_file: err=%v isError=%v", err, res.IsError)
	}
}

// Use a real TCP listener: SDK localhost protection depends on LocalAddrContextKey,
// which is not populated by a plain httptest recorder.
func TestRemoteAccess(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(strconv.FormatBool(remote), func(t *testing.T) {
			srv := newLoopbackTestServer(Env{})
			token, hash := GenerateToken()
			srv.SetTokens(map[string]TokenInfo{hash: {Name: "remote-agent"}})
			if err := srv.Start(0, remote); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(srv.Stop)
			ip := srv.lns[0].Addr().(*net.TCPAddr).IP
			if !ip.IsLoopback() {
				t.Fatalf("remote=%v: unexpected listener %v", remote, srv.lns[0].Addr())
			}
			for _, ln := range srv.lns[1:] {
				ip6 := ln.Addr().(*net.TCPAddr).IP
				if !ip6.IsLoopback() {
					t.Fatalf("remote=%v: unexpected secondary listener %v", remote, ln.Addr())
				}
			}

			endpoint := "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp"
			client := &http.Client{Timeout: 5 * time.Second}
			remoteStatus := http.StatusForbidden
			if remote {
				remoteStatus = http.StatusOK
			}
			for _, tc := range []struct {
				name, method, host, origin, token string
				status                            int
			}{
				{"local", "POST", "127.0.0.1", "", token, http.StatusOK},
				{"forwarded-ip", "POST", "172.16.35.152:61207", "", token, remoteStatus},
				{"forwarded-hostname", "POST", "dev.example:61207", "", token, remoteStatus},
				{"missing-token", "POST", "172.16.35.152:61207", "", "", http.StatusUnauthorized},
				{"invalid-token", "POST", "172.16.35.152:61207", "", "wrong", http.StatusUnauthorized},
				{"same-origin", "POST", "127.0.0.1", "http://127.0.0.1", token, http.StatusOK},
				{"remote-same-origin", "POST", "dev.example:61207", "http://dev.example:61207", token, remoteStatus},
				{"cross-origin-post", "POST", "dev.example:61207", "https://evil.example", token, http.StatusForbidden},
				{"cross-origin-get", "GET", "dev.example:61207", "https://evil.example", token, http.StatusForbidden},
				{"null-origin", "POST", "127.0.0.1", "null", token, http.StatusForbidden},
				{"malformed-origin", "POST", "127.0.0.1", "://", token, http.StatusForbidden},
				{"origin-with-path", "POST", "127.0.0.1", "http://127.0.0.1/other", token, http.StatusForbidden},
				{"origin-with-credentials", "POST", "127.0.0.1", "http://user@127.0.0.1", token, http.StatusForbidden},
				{"wrong-scheme", "POST", "127.0.0.1", "https://127.0.0.1", token, http.StatusForbidden},
			} {
				t.Run(tc.name, func(t *testing.T) {
					body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
					req, err := http.NewRequest(tc.method, endpoint, strings.NewReader(body))
					if err != nil {
						t.Fatal(err)
					}
					req.Host = tc.host
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Accept", "application/json, text/event-stream")
					if tc.origin != "" {
						req.Header.Set("Origin", tc.origin)
					}
					if tc.token != "" {
						req.Header.Set("Authorization", "Bearer "+tc.token)
					}
					resp, err := client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					defer resp.Body.Close()
					data, _ := io.ReadAll(resp.Body)
					if resp.StatusCode != tc.status {
						t.Fatalf("status=%d, want %d: %s", resp.StatusCode, tc.status, data)
					}
					if tc.status == http.StatusOK && !strings.Contains(string(data), `"protocolVersion"`) {
						t.Fatalf("missing initialization result: %s", data)
					}
				})
			}
		})
	}
}

func TestRemoteAccessCanBeDisabled(t *testing.T) {
	srv := newLoopbackTestServer(Env{})
	if err := srv.Start(0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	port := srv.Port()
	if err := srv.Start(port, false); err != nil {
		t.Fatal(err)
	}
	if srv.AllowRemote() || srv.BindHost() != "127.0.0.1" {
		t.Fatalf("remote access remains enabled: allowRemote=%v bindHost=%q", srv.AllowRemote(), srv.BindHost())
	}
	if !srv.lns[0].Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatalf("remote access remains enabled: %v", srv.lns[0].Addr())
	}
}

func TestInvalidOriginHeaders(t *testing.T) {
	for _, origins := range [][]string{{""}, {"http://localhost", "http://localhost"}, {"http://localhost http://evil.example"}} {
		r, err := http.NewRequest("GET", "http://localhost/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, origin := range origins {
			r.Header.Add("Origin", origin)
		}
		if validRequestOrigin(r) {
			t.Fatalf("accepted invalid Origin headers: %q", origins)
		}
	}
}

func TestRecoverMiddleware(t *testing.T) {
	// Direct middleware test: panic is converted into an error.
	wrapped := recoverMiddleware(func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		panic("boom")
	})
	res, err := wrapped(context.Background(), "tools/call", nil)
	if res != nil {
		t.Fatalf("expected nil result on panic, got %#v", res)
	}
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected panic error, got %v", err)
	}

	// End-to-end test: a panicking Env callback inside a tool call must not
	// crash the MCP server and must leave the server able to serve subsequent calls.
	panicNow := true
	env := Env{
		ListSessions: func() []SessionSummary {
			if panicNow {
				panic("simulated handler crash")
			}
			return []SessionSummary{{ID: "s1", Type: "ssh", Status: "connected"}}
		},
		Audit: func(entry AuditEntry) {},
	}
	srv := NewServer(env)
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "recover-agent"}})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "recover-probe", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   "http://127.0.0.1:" + strconv.Itoa(srv.Port()) + "/mcp",
		HTTPClient: &http.Client{Transport: tokenTransport{rt: http.DefaultTransport, token: token}},
	}
	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cs.Close()

	_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"})
	if err == nil || !strings.Contains(err.Error(), "simulated handler crash") {
		t.Fatalf("expected recovered panic error, got %v", err)
	}

	// Subsequent call succeeds after recovery.
	panicNow = false
	res2, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_sessions"})
	if err != nil || res2.IsError {
		t.Fatalf("subsequent list_sessions failed: err=%v res=%+v", err, res2)
	}
}

func TestNormalizePurpose(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"  \n ", ""},
		{"  check disk usage  ", "check disk usage"},
		{"first\nsecond\rthird\tfourth", "first second third fourth"},
		// Bidi overrides, zero-widths, and ESC must not reach the dialog.
		{"a‮b‏c​d[e", "abcd[e"},
		{"dir‮⁦evil⁩", "direvil"},
		{strings.Repeat("x", maxPurposeRunes+10), strings.Repeat("x", maxPurposeRunes) + "…"},
		{strings.Repeat("中", maxPurposeRunes+1), strings.Repeat("中", maxPurposeRunes) + "…"},
	}
	for _, tc := range cases {
		if got := normalizePurpose(tc.in); got != tc.want {
			t.Errorf("normalizePurpose(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	// A purpose longer than the cap must be cut by runes, not bytes.
	if got := []rune(normalizePurpose(strings.Repeat("中", 250))); len(got) != maxPurposeRunes+1 {
		t.Errorf("truncated purpose has %d runes, want %d", len(got), maxPurposeRunes+1)
	}
}

func TestRiskLabel(t *testing.T) {
	cases := []struct {
		risk RiskClass
		want string
	}{
		{RiskRead, "read"},
		{RiskWrite, "write"},
		{RiskDangerous, "dangerous"},
	}
	for _, tc := range cases {
		if got := riskLabel(tc.risk); got != tc.want {
			t.Errorf("riskLabel(%d) = %q, want %q", tc.risk, got, tc.want)
		}
	}
	if got := riskLabel(RiskClass(99)); got != "" {
		t.Errorf("riskLabel(unknown) = %q, want empty", got)
	}
}

func TestGateExecCarriesPurposeAndLocalRisk(t *testing.T) {
	var got ApprovalRequest
	s := NewServer(Env{
		Policy:  func() Policy { return PolicyConfirmAll },
		Approve: func(req ApprovalRequest) (bool, error) { got = req; return false, nil },
	})
	err := s.gateExecWithPurpose(context.Background(), nil, "s1", "rm -rf /tmp/build", RiskDangerous, "清理构建缓存\n由用户确认")
	if err != nil {
		t.Fatal(err)
	}
	if got.Purpose != "清理构建缓存 由用户确认" {
		t.Errorf("purpose = %q", got.Purpose)
	}
	if got.Risk != "dangerous" {
		t.Errorf("risk = %q, want dangerous", got.Risk)
	}
	if got.Command != "rm -rf /tmp/build" {
		t.Errorf("command = %q", got.Command)
	}
}

// cacheTestEnv builds a minimal server with a controllable approval callback.
// approve returns (remember, err); scope is the connection key for sid.
func cacheTestEnv(policy Policy, scope string, approve func(ApprovalRequest) (bool, error), audits *[]AuditEntry) *Server {
	env := Env{
		Approve:       approve,
		ApprovalScope: func(string) string { return scope },
		Audit:         func(e AuditEntry) { *audits = append(*audits, e) },
		Policy:        func() Policy { return policy },
	}
	return NewServer(env)
}

func cacheCtx() context.Context {
	return context.WithValue(context.Background(), tokenNameContextKey{}, "agent-x")
}

func TestApprovalCacheHitAndRemember(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		if !req.Cacheable {
			t.Errorf("command request must be cacheable")
		}
		return true, nil // always allow
	}, &audits)

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	for i := 0; i < 3; i++ {
		if err := srv.gateExec(ctx, req, "s1", "ls -la", RiskRead); err != nil {
			t.Fatalf("gateExec #%d: %v", i+1, err)
		}
	}
	if approvals != 1 {
		t.Fatalf("approvals = %d, want 1 (later calls should hit cache)", approvals)
	}
	// First decision is a dialog, the rest are cache hits.
	if len(audits) != 3 || audits[0].Source != "dialog" || audits[1].Source != "cache" || audits[2].Source != "cache" {
		t.Fatalf("audit sources = %+v, want [dialog cache cache]", audits)
	}
}

func TestApprovalCacheIsolation(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	var scopeMu sync.Mutex
	scope := "cfg:web-01"
	srv := cacheTestEnv(PolicyConfirmAll, "", func(req ApprovalRequest) (bool, error) {
		approvals++
		return true, nil
	}, &audits)
	srv.env.ApprovalScope = func(string) string {
		scopeMu.Lock()
		defer scopeMu.Unlock()
		return scope
	}

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	remember := func(scopeVal, command string) {
		scopeMu.Lock()
		scope = scopeVal
		scopeMu.Unlock()
		if err := srv.gateExec(ctx, req, "s1", command, RiskRead); err != nil {
			t.Fatal(err)
		}
	}

	remember("cfg:web-01", "df -h")
	before := approvals
	// Same command, different connection → must prompt again.
	remember("cfg:db-02", "df -h")
	if approvals != before+1 {
		t.Fatalf("scope isolation failed: approvals %d → %d", before, approvals)
	}
	before = approvals
	// Same connection, different command → prompt again.
	remember("cfg:web-01", "df -h /")
	if approvals != before+1 {
		t.Fatalf("command isolation failed: approvals %d → %d", before, approvals)
	}
}

func TestApprovalCacheOperationIsolation(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		return true, nil
	}, &audits)

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	gate := func(op approvalCacheOp, display string, risk RiskClass) {
		t.Helper()
		if err := srv.gateExecOp(ctx, req, "s1", op, display, risk, ""); err != nil {
			t.Fatal(err)
		}
	}

	// Same display text with an ambiguous path split must not share a key.
	gate(newApprovalCacheOp("upload_file", "a → b", "c"), "upload a → b → c", RiskWrite)
	before := approvals
	gate(newApprovalCacheOp("upload_file", "a", "b → c"), "upload a → b → c", RiskWrite)
	if approvals != before+1 {
		t.Fatalf("field split collision: approvals %d → %d", before, approvals)
	}

	// Same command text from different tools must not share a key.
	gate(newApprovalCacheOp("uniterm_capture"), "uniterm_capture", RiskRead)
	before = approvals
	gate(newApprovalCacheOp("exec_command", "uniterm_capture"), "uniterm_capture", RiskRead)
	if approvals != before+1 {
		t.Fatalf("operation kind collision: approvals %d → %d", before, approvals)
	}

	// Whitespace-only send-key inputs must remain distinct.
	gate(newApprovalCacheOp("uniterm_send_key", " ", "", "true"), "send-key:  ", RiskWrite)
	before = approvals
	gate(newApprovalCacheOp("uniterm_send_key", "\t", "", "true"), "send-key: \t", RiskWrite)
	if approvals != before+1 {
		t.Fatalf("whitespace input collision: approvals %d → %d", before, approvals)
	}
}

func TestApprovalCacheDangerousNeverCached(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		if req.Cacheable {
			t.Errorf("dangerous command must not be cacheable")
		}
		return true, nil // user even asked "always allow"
	}, &audits)

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	for i := 0; i < 2; i++ {
		if err := srv.gateExec(ctx, req, "s1", "rm -rf /data", RiskDangerous); err != nil {
			t.Fatal(err)
		}
	}
	if approvals != 2 {
		t.Fatalf("approvals = %d, want 2 (dangerous commands never cached)", approvals)
	}
}

func TestApprovalCachePolicyChangeInvalidates(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	policy := PolicyConfirmAll
	srv := cacheTestEnv(policy, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		return true, nil
	}, &audits)
	srv.env.Policy = func() Policy { return policy }

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	if err := srv.gateExec(ctx, req, "s1", "uname -a", RiskRead); err != nil {
		t.Fatal(err)
	}
	// Direct cache hit under the same policy.
	if err := srv.gateExec(ctx, req, "s1", "uname -a", RiskRead); err != nil {
		t.Fatal(err)
	}
	if approvals != 1 {
		t.Fatalf("approvals = %d, want 1 before policy change", approvals)
	}
	// App-layer policy change clears the cache.
	srv.ClearApprovalCache()
	if err := srv.gateExec(ctx, req, "s1", "uname -a", RiskRead); err != nil {
		t.Fatal(err)
	}
	if approvals != 2 {
		t.Fatalf("approvals = %d, want 2 after ClearApprovalCache", approvals)
	}
}

func TestApprovalCacheCap(t *testing.T) {
	var audits []AuditEntry
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		return true, nil
	}, &audits)

	for i := 0; i < ApprovalCacheMax+10; i++ {
		key := approvalCacheKey{
			client: "agent-x", scope: "cfg:web-01",
			op: newApprovalCacheOp("exec", fmt.Sprintf("cmd-%d", i)), risk: RiskRead, policy: PolicyConfirmAll,
		}
		srv.approvalCacheRemember(key)
	}
	srv.mu.Lock()
	size := len(srv.approvalCache)
	srv.mu.Unlock()
	if size > ApprovalCacheMax {
		t.Fatalf("cache size = %d, exceeds cap %d", size, ApprovalCacheMax)
	}
}

func TestApprovalCacheDeniedNotRemembered(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		return false, fmt.Errorf("denied")
	}, &audits)

	ctx := cacheCtx()
	req := &mcp.CallToolRequest{}
	for i := 0; i < 2; i++ {
		if err := srv.gateExec(ctx, req, "s1", "whoami", RiskRead); err == nil {
			t.Fatal("expected denial error")
		}
	}
	if approvals != 2 {
		t.Fatalf("approvals = %d, want 2 (denial must not be cached)", approvals)
	}
}

func TestApprovalCacheTTLExpiry(t *testing.T) {
	var audits []AuditEntry
	approvals := 0
	srv := cacheTestEnv(PolicyConfirmAll, "cfg:web-01", func(req ApprovalRequest) (bool, error) {
		approvals++
		return true, nil
	}, &audits)

	key := approvalCacheKey{client: "agent-x", scope: "cfg:web-01", op: newApprovalCacheOp("exec", "uptime"), risk: RiskRead, policy: PolicyConfirmAll}
	srv.approvalCacheRemember(key)
	// Force expiry by rewriting the stored timestamp.
	srv.mu.Lock()
	srv.approvalCache[key] = time.Now().Add(-time.Second)
	srv.mu.Unlock()
	if srv.approvalCacheLookup(key) {
		t.Fatal("expired entry must not hit")
	}
}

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
	req := &mcp.CallToolRequest{}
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
	req := &mcp.CallToolRequest{}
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
		req := &mcp.CallToolRequest{}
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
	req := &mcp.CallToolRequest{}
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

func TestAuditEntryCapturesPeerMetadata(t *testing.T) {
	var entries []AuditEntry
	srv := NewServer(Env{
		ListSessions: func() []SessionSummary { return nil },
		Audit:        func(e AuditEntry) { entries = append(entries, e) },
	})
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "meta-agent"}})

	handler := srv.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		meta := requestMetaFromContext(r.Context())
		if meta.RemoteAddr != "203.0.113.9:4321" {
			t.Errorf("RemoteAddr = %q, want 203.0.113.9:4321", meta.RemoteAddr)
		}
		if meta.UserAgent != "audit-probe/1.0" {
			t.Errorf("UserAgent = %q, want audit-probe/1.0", meta.UserAgent)
		}
		srv.audit(r.Context(), nil, "list_sessions", "", "", nil, nil)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
	req.RemoteAddr = "203.0.113.9:4321"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "audit-probe/1.0")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	got := entries[0]
	if got.Token != "meta-agent" || got.Tool != "list_sessions" {
		t.Fatalf("entry = %+v", got)
	}
	if got.RemoteAddr != "203.0.113.9:4321" || got.UserAgent != "audit-probe/1.0" {
		t.Fatalf("metadata = %+v", got)
	}
}

func TestAuditEntryClipsOversizedUserAgent(t *testing.T) {
	var entries []AuditEntry
	srv := NewServer(Env{
		ListSessions: func() []SessionSummary { return nil },
		Audit:        func(e AuditEntry) { entries = append(entries, e) },
	})
	token, hash := GenerateToken()
	srv.SetTokens(map[string]TokenInfo{hash: {Name: "meta-agent"}})

	longUA := strings.Repeat("u", 400)
	handler := srv.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.audit(r.Context(), nil, "list_sessions", "", "", nil, nil)
	}))
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", longUA)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	if got := len([]rune(entries[0].UserAgent)); got != 256 {
		t.Fatalf("UserAgent runes = %d, want 256", got)
	}
}

func TestApprovalAuditCarriesPeerMetadata(t *testing.T) {
	var entries []AuditEntry
	srv := NewServer(Env{
		Policy:  func() Policy { return PolicyConfirmAll },
		Approve: func(req ApprovalRequest) (bool, error) { return false, nil },
		Audit:   func(e AuditEntry) { entries = append(entries, e) },
	})
	ctx := context.WithValue(context.Background(), requestMetaContextKey{}, requestMeta{
		RemoteAddr: "198.51.100.7:5555",
		UserAgent:  "approval-probe/2.0",
	})
	_, err := srv.requestApproval(ctx, nil, "s1", "rm -rf /tmp/x", "", "dangerous", ApprovalKindExec, nil, false)
	if err != nil {
		t.Fatalf("requestApproval: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	got := entries[0]
	if got.Tool != "approval" || got.Source != "dialog" || got.Kind != ApprovalKindExec {
		t.Fatalf("entry = %+v", got)
	}
	if got.RemoteAddr != "198.51.100.7:5555" || got.UserAgent != "approval-probe/2.0" {
		t.Fatalf("metadata = %+v", got)
	}
	if got.Approved == nil || !*got.Approved {
		t.Fatalf("approved = %v, want true", got.Approved)
	}
}

func TestServerStartErrorAndBindState(t *testing.T) {
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	port := occupied.Addr().(*net.TCPAddr).Port

	srv := newLoopbackTestServer(Env{})
	if err := srv.Start(port, false); err == nil {
		srv.Stop()
		t.Fatal("expected start on an occupied port to fail")
	}
	if srv.Running() {
		t.Fatal("server reported running after failed start")
	}
	if srv.LastError() == "" {
		t.Fatal("LastError empty after failed start")
	}
	if srv.BindHost() != "" || srv.AllowRemote() {
		t.Fatalf("bind state while stopped: host=%q remote=%v", srv.BindHost(), srv.AllowRemote())
	}

	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	if srv.LastError() != "" {
		t.Fatalf("LastError = %q after successful start", srv.LastError())
	}
	if srv.BindHost() != "127.0.0.1" || srv.AllowRemote() {
		t.Fatalf("local bind state: host=%q remote=%v", srv.BindHost(), srv.AllowRemote())
	}
	srv.Stop()

	if err := srv.Start(0, true); err != nil {
		t.Fatal(err)
	}
	if srv.BindHost() != "0.0.0.0" || !srv.AllowRemote() {
		t.Fatalf("remote bind state: host=%q remote=%v", srv.BindHost(), srv.AllowRemote())
	}
}

func TestValidRequestOriginAllowlist(t *testing.T) {
	req := func(origin string) *http.Request {
		r, err := http.NewRequest("POST", "http://127.0.0.1:61207/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "127.0.0.1:61207"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	cases := []struct {
		name    string
		origin  string
		allowed []string
		want    bool
	}{
		{"no-origin-cli", "", nil, true},
		{"same-origin", "http://127.0.0.1:61207", nil, true},
		{"foreign-without-allowlist", "http://localhost:3000", nil, false},
		{"allowlist-exact", "http://localhost:3000", []string{"http://localhost:3000"}, true},
		{"allowlist-trailing-slash-entry", "http://localhost:3000", []string{"http://localhost:3000/"}, true},
		{"allowlist-case-insensitive", "http://LOCALHOST:3000", []string{"http://localhost:3000"}, true},
		{"allowlist-wrong-port", "http://localhost:3001", []string{"http://localhost:3000"}, false},
		{"allowlist-wrong-scheme", "https://localhost:3000", []string{"http://localhost:3000"}, false},
		{"allowlist-wildcard-star-ignored", "http://evil.example", []string{"*"}, false},
		{"allowlist-wildcard-host-ignored", "http://evil.example", []string{"http://*.example"}, false},
		{"allowlist-entry-with-path-ignored", "http://localhost:3000", []string{"http://localhost:3000/path"}, false},
		{"allowlist-entry-with-credentials-ignored", "http://localhost:3000", []string{"http://user@localhost:3000"}, false},
		{"origin-with-path-still-rejected", "http://localhost:3000/path", []string{"http://localhost:3000"}, false},
	}
	for _, tc := range cases {
		if got := validRequestOrigin(req(tc.origin), tc.allowed...); got != tc.want {
			t.Errorf("%s: validRequestOrigin(%q, %v) = %v, want %v", tc.name, tc.origin, tc.allowed, got, tc.want)
		}
	}
}

func TestListenMCPLocalLoopback(t *testing.T) {
	srv := NewServer(Env{})
	if err := srv.Start(0, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	hosts := srv.BindHosts()
	if len(hosts) == 0 || hosts[0] != "127.0.0.1" {
		t.Fatalf("bind hosts = %v, want 127.0.0.1 first", hosts)
	}
	for _, h := range hosts[1:] {
		if h != "::1" {
			t.Fatalf("unexpected secondary bind host %q (all: %v)", h, hosts)
		}
	}
	if len(srv.lns) > 1 {
		port := srv.Port()
		if got := srv.lns[1].Addr().(*net.TCPAddr).Port; got != port {
			t.Fatalf("secondary listener port = %d, want %d", got, port)
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://[::1]:" + strconv.Itoa(port) + "/mcp")
		if err != nil {
			t.Fatalf("IPv6 loopback request failed: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("IPv6 loopback status = %d, want 401", resp.StatusCode)
		}
	}
}

func TestListenMCPRemoteWildcard(t *testing.T) {
	cases := []struct {
		name        string
		allowRemote bool
		want        mcpBindConfig
	}{
		{
			name: "local",
			want: mcpBindConfig{primaryHost: "127.0.0.1", secondaryHost: "::1", primaryNet: "tcp4", secondaryNet: "tcp6"},
		},
		{
			name:        "remote",
			allowRemote: true,
			want:        mcpBindConfig{primaryHost: "0.0.0.0", secondaryHost: "::", primaryNet: "tcp4", secondaryNet: "tcp6"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mcpBindConfigFor(tc.allowRemote); got != tc.want {
				t.Fatalf("mcpBindConfigFor(%v) = %+v, want %+v", tc.allowRemote, got, tc.want)
			}
		})
	}
}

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
	srv := newLoopbackTestServer(Env{AllowedHosts: func() []string { return []string{"dev.example"} }})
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
