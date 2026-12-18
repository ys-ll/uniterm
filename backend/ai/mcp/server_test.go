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
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
			srv := NewServer(Env{})
			token, hash := GenerateToken()
			srv.SetTokens(map[string]TokenInfo{hash: {Name: "remote-agent"}})
			if err := srv.Start(0, remote); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(srv.Stop)
			ip := srv.lns[0].Addr().(*net.TCPAddr).IP
			if remote && !ip.IsUnspecified() || !remote && !ip.IsLoopback() {
				t.Fatalf("remote=%v: unexpected listener %v", remote, srv.lns[0].Addr())
			}
			for _, ln := range srv.lns[1:] {
				ip6 := ln.Addr().(*net.TCPAddr).IP
				if remote && !ip6.IsUnspecified() || !remote && !ip6.IsLoopback() {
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
	srv := NewServer(Env{})
	if err := srv.Start(0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	port := srv.Port()
	if err := srv.Start(port, false); err != nil {
		t.Fatal(err)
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
