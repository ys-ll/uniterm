package mcp

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
			command: fmt.Sprintf("cmd-%d", i), risk: RiskRead, policy: PolicyConfirmAll,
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

	key := approvalCacheKey{client: "agent-x", scope: "cfg:web-01", command: "uptime", risk: RiskRead, policy: PolicyConfirmAll}
	srv.approvalCacheRemember(key)
	// Force expiry by rewriting the stored timestamp.
	srv.mu.Lock()
	srv.approvalCache[key] = time.Now().Add(-time.Second)
	srv.mu.Unlock()
	if srv.approvalCacheLookup(key) {
		t.Fatal("expired entry must not hit")
	}
}
