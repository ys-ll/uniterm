package mcp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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

	srv := NewServer(Env{})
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
