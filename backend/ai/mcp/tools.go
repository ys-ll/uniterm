package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerTools installs the four tool groups on the SDK server. All groups
// are always available; side effects are governed by the approval policy
// (gateExec) and every call is audited.
func (s *Server) registerTools(srv *mcp.Server) {
	connectionsDesc := "List saved SSH connection profiles with safe metadata only. Use connectionId with connect."
	sessionsDesc := "List SSH sessions. Pass sessionId to exec_command."
	if s.execMode() == ModeForeground {
		connectionsDesc = "List saved text-terminal profiles (SSH, local, WSL, telnet, mosh, serial, TCP). No credentials are returned. Use connection_id with connect. Unsaved local/WSL terminals can also be opened with connect."
		sessionsDesc = "List all text-terminal sessions, including local, WSL, SSH, telnet, mosh, serial and TCP. Use id as session_id with the foreground tools."
	}
	// ── Discovery group ─────────────────────────────────────────────
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_connections",
		Description: connectionsDesc,
	}, s.toolListConnections)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_sessions",
		Description: sessionsDesc,
	}, s.toolListSessions)

	// ── Exec group ──────────────────────────────────────────────────
	if s.execMode() == ModeForeground {
		mcp.AddTool(srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a visible terminal from connection_id in list_connections (SSH, local, WSL, telnet, mosh, serial or TCP). Without a saved profile, set type=local or wsl and optionally shell_path. Returns session_id; wait for connected status in list_sessions before executing.",
		}, s.toolConnectTerminal)
	} else {
		mcp.AddTool(srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a background SSH session from a saved connectionId in list_connections. The user can view the terminal in the MCP sessions menu. Wait for connected status in list_sessions before executing.",
		}, s.toolConnect)
	}

	if s.execMode() != ModeForeground {
		mcp.AddTool(srv, &mcp.Tool{
			Name: "exec_command",
			Description: "Run a shell command on a remote host over an existing connected uniTerm SSH session (non-interactive; separate stdout/stderr; real exit code). " +
				"Prefer this over writing into the user's terminal. Long-running commands (longer than ~20s) return a commandId you can poll with get_command_output. " +
				"Each command may require user approval in the uniTerm window. Set purpose to a short reason for the command; it is shown in the dialog for context only and does not affect approval.",
		}, s.toolExecCommand)

		mcp.AddTool(srv, &mcp.Tool{
			Name:        "get_command_output",
			Description: "Fetch output (and status) of a command started by exec_command, by commandId. Supports paging via offset. Use for long-running commands.",
		}, s.toolGetCommandOutput)

		mcp.AddTool(srv, &mcp.Tool{
			Name:        "interrupt_command",
			Description: "Send a signal (SIGINT/SIGTERM/SIGKILL) to a still-running command started via exec_command.",
		}, s.toolInterruptCommand)
	}

	// ── Files group (SFTP over the session's connection) ─────────────
	// ── Unified async-job group (uniterm_exec / result / interrupt) ──
	s.registerJobTools(srv)

	s.registerFileTools(srv)
}

// ── Inputs / outputs ────────────────────────────────────────────

type listConnectionsIn struct{}
type listConnectionsOut struct {
	Connections []ConnectionSummary `json:"connections"`
}

type listSessionsIn struct{}
type listSessionsOut struct {
	Sessions []SessionSummary `json:"sessions"`
}

type connectIn struct {
	ConnectionID string `json:"connectionId" jsonschema:"the connection id from list_connections"`
}
type connectOut struct {
	SessionID string `json:"sessionId"`
}

// IsTerminalType excludes graphical, database and file-transfer sessions.
func IsTerminalType(kind string) bool {
	switch kind {
	case "ssh", "local", "wsl", "telnet", "winrm", "mosh", "serial", "tcp":
		return true
	}
	return false
}

type connectTerminalIn struct {
	ConnectionID string `json:"connection_id,omitempty" jsonschema:"saved terminal connection id from list_connections"`
	Type         string `json:"type,omitempty" jsonschema:"local or wsl when connection_id is omitted; saved profiles select their own type"`
	ShellPath    string `json:"shell_path,omitempty" jsonschema:"local shell executable or wsl://distribution; only for terminals without a saved profile"`
}

type connectTerminalOut struct {
	SessionID string `json:"session_id"`
}

func (s *Server) toolConnectTerminal(ctx context.Context, req *mcp.CallToolRequest, in connectTerminalIn) (*mcp.CallToolResult, connectTerminalOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, connectTerminalOut{}, err
	}
	if in.ConnectionID != "" && (in.Type != "" || in.ShellPath != "") {
		return nil, connectTerminalOut{}, fmt.Errorf("connection_id cannot be combined with type or shell_path")
	}
	if in.ConnectionID == "" && in.Type != "local" && in.Type != "wsl" {
		return nil, connectTerminalOut{}, fmt.Errorf("provide connection_id, or type=local|wsl")
	}
	if in.Type == "wsl" && (!strings.HasPrefix(strings.ToLower(in.ShellPath), "wsl://") || len(in.ShellPath) <= len("wsl://")) {
		return nil, connectTerminalOut{}, fmt.Errorf("WSL requires shell_path=wsl://distribution")
	}
	if s.env.OpenTerminal == nil {
		return nil, connectTerminalOut{}, fmt.Errorf("terminal creation unavailable")
	}
	target := in.ConnectionID
	if target == "" {
		target = in.Type + ":" + in.ShellPath
	}
	if err := s.gateConnect(ctx, req, target); err != nil {
		return nil, connectTerminalOut{}, err
	}
	id, err := s.env.OpenTerminal(in.ConnectionID, in.Type, in.ShellPath)
	s.audit(ctx, req, "connect", target, id, nil, err)
	if err != nil {
		return nil, connectTerminalOut{}, err
	}
	return nil, connectTerminalOut{SessionID: id}, nil
}

type execIn struct {
	SessionID   string `json:"sessionId" jsonschema:"session id from list_sessions / connect"`
	Command     string `json:"command" jsonschema:"shell command to execute"`
	TimeoutMs   int    `json:"timeoutMs,omitempty" jsonschema:"sync wait budget in ms before going async (default 20000)"`
	HardLimitMs int    `json:"hardLimitMs,omitempty" jsonschema:"hard runtime cap in ms (default 300000)"`
	Purpose     string `json:"purpose,omitempty" jsonschema:"short reason this command is being run; shown in the approval dialog as informational text only"`
}
type execOut struct {
	CommandID string `json:"commandId,omitempty"`
	Async     bool   `json:"async,omitempty"`
	Stdout    string `json:"stdout,omitempty"`
	Stderr    string `json:"stderr,omitempty"`
	ExitCode  int    `json:"exitCode"`
	Truncated bool   `json:"truncated,omitempty"`
}

type getOutputIn struct {
	CommandID string `json:"commandId" jsonschema:"command id returned by exec_command"`
	Offset    int    `json:"offset,omitempty" jsonschema:"byte offset to resume from (default 0)"`
}
type getOutputOut struct {
	CommandID  string `json:"commandId"`
	State      string `json:"state"` // running | exited | error | session_closed
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	ExitCode   int    `json:"exitCode,omitempty"`
	NextOffset int    `json:"nextOffset"`
	Truncated  bool   `json:"truncated,omitempty"`
}

type interruptIn struct {
	CommandID string `json:"commandId" jsonschema:"command id from exec_command"`
	Signal    string `json:"signal,omitempty" jsonschema:"SIGINT (default), SIGTERM or SIGKILL"`
}
type interruptOut struct{}

// ── Handlers ─────────────────────────────────────────────────────

func (s *Server) toolListConnections(ctx context.Context, req *mcp.CallToolRequest, _ listConnectionsIn) (*mcp.CallToolResult, listConnectionsOut, error) {
	if err := s.requireScope(ctx, "read"); err != nil {
		return nil, listConnectionsOut{}, err
	}
	conns := s.env.ListConnections()
	if conns == nil {
		conns = []ConnectionSummary{}
	}
	s.audit(ctx, req, "list_connections", "", "", nil, nil)
	return nil, listConnectionsOut{Connections: conns}, nil
}

func (s *Server) toolListSessions(ctx context.Context, req *mcp.CallToolRequest, _ listSessionsIn) (*mcp.CallToolResult, listSessionsOut, error) {
	if err := s.requireScope(ctx, "read"); err != nil {
		return nil, listSessionsOut{}, err
	}
	sessions := s.env.ListSessions()
	if sessions == nil {
		sessions = []SessionSummary{}
	}
	s.audit(ctx, req, "list_sessions", "", "", nil, nil)
	return nil, listSessionsOut{Sessions: sessions}, nil
}

func (s *Server) toolConnect(ctx context.Context, req *mcp.CallToolRequest, in connectIn) (*mcp.CallToolResult, connectOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, connectOut{}, err
	}
	if strings.TrimSpace(in.ConnectionID) == "" {
		return nil, connectOut{}, fmt.Errorf("connectionId is required")
	}
	if err := s.gateConnect(ctx, req, in.ConnectionID); err != nil {
		return nil, connectOut{}, err
	}
	sid, err := s.env.Connect(in.ConnectionID)
	if err != nil {
		s.audit(ctx, req, "connect", in.ConnectionID, "", nil, err)
		return nil, connectOut{}, err
	}
	s.audit(ctx, req, "connect", in.ConnectionID, sid, nil, nil)
	return nil, connectOut{SessionID: sid}, nil
}

func (s *Server) toolExecCommand(ctx context.Context, req *mcp.CallToolRequest, in execIn) (*mcp.CallToolResult, execOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, execOut{}, err
	}
	if strings.TrimSpace(in.SessionID) == "" {
		return nil, execOut{}, fmt.Errorf("sessionId is required")
	}
	if strings.TrimSpace(in.Command) == "" {
		return nil, execOut{}, fmt.Errorf("command is required")
	}

	exec, ok := s.env.Sessions(in.SessionID)
	if !ok {
		return nil, execOut{}, fmt.Errorf("session %s not found (use list_sessions)", in.SessionID)
	}

	syncTimeout := in.TimeoutMs
	if syncTimeout <= 0 {
		syncTimeout = int(DefaultSyncTimeout / time.Millisecond)
	}
	hardTimeout := in.HardLimitMs
	if hardTimeout <= 0 {
		hardTimeout = int(DefaultCommandTimeout / time.Millisecond)
	}
	if hardTimeout < syncTimeout {
		hardTimeout = syncTimeout
	}
	maxOutput := DefaultMaxOutputBytes

	// Approval gate: every exec path (sync or async) goes through the policy
	// engine before any byte leaves the machine.
	risk := classifyCommand(in.Command)
	if classifyDownloadPipe(in.Command) {
		risk = RiskDangerous
	}
	if err := s.gateExecOp(ctx, req, in.SessionID, newApprovalCacheOp("exec_command", in.Command), in.Command, risk, in.Purpose); err != nil {
		return nil, execOut{}, err
	}

	stdout, stderr, exitCode, cmdID, err := exec.MCPExec(in.Command, syncTimeout, hardTimeout, maxOutput)
	out := execOut{ExitCode: exitCode}
	if cmdID != "" {
		out.CommandID = cmdID
		out.Async = true
	} else {
		out.Stdout = string(stdout)
		out.Stderr = string(stderr)
		out.ExitCode = exitCode
	}
	s.audit(ctx, req, "exec_command", in.SessionID, in.Command, &exitCode, err)
	return nil, out, err
}

func (s *Server) toolGetCommandOutput(ctx context.Context, req *mcp.CallToolRequest, in getOutputIn) (*mcp.CallToolResult, getOutputOut, error) {
	if err := s.requireScope(ctx, "read"); err != nil {
		return nil, getOutputOut{}, err
	}
	if strings.TrimSpace(in.CommandID) == "" {
		return nil, getOutputOut{}, fmt.Errorf("commandId is required")
	}
	// The command registry is resolved via Env.Commands (App layer owns the
	// session→command mapping).
	sid, exec, ok := s.env.Commands(in.CommandID)
	if !ok || exec == nil {
		return nil, getOutputOut{}, fmt.Errorf("command %s not found or expired", in.CommandID)
	}
	stdout, stderr, exitCode, state, err := exec.MCPLatestOutput(in.CommandID, in.Offset, DefaultMaxOutputBytes)
	out := getOutputOut{
		CommandID:  in.CommandID,
		State:      state,
		Stdout:     string(stdout),
		Stderr:     string(stderr),
		ExitCode:   exitCode,
		NextOffset: in.Offset + len(stdout),
	}
	s.audit(ctx, req, "get_command_output", sid, "", &exitCode, err)
	return nil, out, nil
}

func (s *Server) toolInterruptCommand(ctx context.Context, req *mcp.CallToolRequest, in interruptIn) (*mcp.CallToolResult, interruptOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, interruptOut{}, err
	}
	if strings.TrimSpace(in.CommandID) == "" {
		return nil, interruptOut{}, fmt.Errorf("commandId is required")
	}

	_, exec, ok := s.env.Commands(in.CommandID)
	if !ok || exec == nil {
		return nil, interruptOut{}, fmt.Errorf("command %s not found or expired", in.CommandID)
	}
	sig := in.Signal
	if sig == "" {
		sig = "SIGINT"
	}
	err := exec.MCPInterrupt(in.CommandID, sig)
	s.audit(ctx, req, "interrupt_command", "", in.CommandID, nil, err)
	return nil, interruptOut{}, err
}

// ── Approval gating ──────────────────────────────────────────────

// newApprovalCacheOp builds a structured operation identity for the approval
// cache. Fields are length-prefixed so different field splits can never
// produce the same args string.
func newApprovalCacheOp(kind string, fields ...string) approvalCacheOp {
	var b strings.Builder
	for _, field := range fields {
		b.WriteString(strconv.Itoa(len(field)))
		b.WriteByte(':')
		b.WriteString(field)
	}
	return approvalCacheOp{kind: kind, args: b.String()}
}

// approvalCacheLookup checks a remembered "always allow" decision. A hit also
// refreshes its expiry so a command in active use does not suddenly start
// prompting again.
func (s *Server) approvalCacheLookup(key approvalCacheKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.approvalCache == nil {
		return false
	}
	expires, ok := s.approvalCache[key]
	if !ok {
		return false
	}
	if time.Now().After(expires) {
		delete(s.approvalCache, key)
		return false
	}
	s.approvalCache[key] = time.Now().Add(ApprovalCacheTTL)
	return true
}

// approvalCacheRemember stores a decision only while it stays safe to reuse:
// never for dangerous commands, and only when a connection scope could be
// resolved. Oldest-expiring entries are evicted first at the cap.
func (s *Server) approvalCacheRemember(key approvalCacheKey) {
	if key.risk >= RiskDangerous || key.scope == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.approvalCache == nil {
		s.approvalCache = make(map[approvalCacheKey]time.Time)
	}
	now := time.Now()
	if len(s.approvalCache) >= ApprovalCacheMax {
		var oldestKey approvalCacheKey
		var oldest time.Time
		first := true
		for k, exp := range s.approvalCache {
			if now.After(exp) {
				oldestKey, oldest, first = k, exp, false
				break
			}
			if first || exp.Before(oldest) {
				oldestKey, oldest, first = k, exp, false
			}
		}
		if !first {
			delete(s.approvalCache, oldestKey)
		}
	}
	s.approvalCache[key] = now.Add(ApprovalCacheTTL)
}

// ClearApprovalCache drops all remembered decisions. Called when the policy
// changes so a looser decision cannot survive a switch to a stricter mode.
func (s *Server) ClearApprovalCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approvalCache = nil
}

// gateExec applies the policy matrix and, when needed, asks the user.
// Callers without an agent-supplied purpose use this wrapper; the purpose
// never affects the policy decision.
func (s *Server) gateExec(ctx context.Context, req *mcp.CallToolRequest, sessionID, command string, risk RiskClass) error {
	return s.gateExecOp(ctx, req, sessionID, newApprovalCacheOp("exec", command), command, risk, "")
}

// gateExecWithPurpose is the same gate with the optional purpose text carried
// into the dialog. Only exec tools carry a purpose; capture/send-key/file
// tools keep their descriptive command strings and no purpose.
func (s *Server) gateExecWithPurpose(ctx context.Context, req *mcp.CallToolRequest, sessionID, command string, risk RiskClass, purpose string) error {
	return s.gateExecOp(ctx, req, sessionID, newApprovalCacheOp("exec", command), command, risk, purpose)
}

// gateExecOp applies the policy matrix using op as the cache identity while
// command remains the human-readable text shown in the dialog and audit log.
func (s *Server) gateExecOp(ctx context.Context, req *mcp.CallToolRequest, sessionID string, op approvalCacheOp, command string, risk RiskClass, purpose string) error {
	policy := s.env.Policy()
	needsDialog := false
	switch policy {
	case PolicyConfirmAll:
		needsDialog = true
	case PolicyConfirmWrite:
		needsDialog = risk >= RiskWrite
	case PolicyConfirmDangerous:
		needsDialog = risk >= RiskDangerous
	case PolicyBypass:
		// Bypass all: no dialogs, not even for dangerous commands — same
		// semantics as the built-in AI panel's 全部免确认 (agent.ts returns
		// false for every risk class).
		needsDialog = false
	}
	if !needsDialog {
		return nil
	}
	key := s.approvalCacheKey(ctx, req, sessionID, op, risk, policy)
	if key != nil && s.approvalCacheLookup(*key) {
		s.auditApprovalSource(ctx, ApprovalRequest{
			Client:     s.clientLabel(ctx, req),
			Kind:       ApprovalKindExec,
			Connection: sessionID,
			Command:    command,
		}, true, "cache")
		return nil
	}

	remember, err := s.requestApproval(ctx, req, sessionID, command, purpose, riskLabel(risk), ApprovalKindExec, key, risk < RiskDangerous)
	if err != nil {
		return err
	}
	if remember && key != nil {
		s.approvalCacheRemember(*key)
	}
	return nil
}

// approvalCacheKey builds the cache identity. scope=="" disables caching.
func (s *Server) approvalCacheKey(ctx context.Context, req *mcp.CallToolRequest, sessionID string, op approvalCacheOp, risk RiskClass, policy Policy) *approvalCacheKey {
	if s.env.ApprovalScope == nil {
		return nil
	}
	scope := s.env.ApprovalScope(sessionID)
	if scope == "" {
		return nil
	}
	return &approvalCacheKey{
		client: s.clientLabel(ctx, req),
		scope:  scope,
		op:     op,
		risk:   risk,
		policy: policy,
	}
}

func (s *Server) gateConnect(ctx context.Context, req *mcp.CallToolRequest, connectionID string) error {
	// Opening a new connection normally always confirms: it dials out with
	// stored credentials. Under bypass (全部免确认) nothing prompts at all.
	// Connection approval is never cached regardless of the user's choice.
	if s.env.Policy() == PolicyBypass {
		return nil
	}
	_, err := s.requestApproval(ctx, req, connectionID, "", "", "", ApprovalKindConnect, nil, false)
	return err
}

func (s *Server) requestApproval(ctx context.Context, req *mcp.CallToolRequest, target, command, purpose, risk, kind string, key *approvalCacheKey, cacheable bool) (bool, error) {
	id := uuid.New().String()
	areq := ApprovalRequest{
		ID:         id,
		Kind:       kind,
		Client:     s.clientLabel(ctx, req),
		Connection: target,
		Command:    command,
		Purpose:    normalizePurpose(purpose),
		Risk:       risk,
		CreatedAt:  time.Now().UnixMilli(),
		Cacheable:  cacheable && key != nil,
	}
	if kind == ApprovalKindConnect {
		areq.Target = s.approvalTarget(target)
	}
	remember, err := s.env.Approve(areq)
	approved := err == nil
	s.auditApproval(ctx, areq, approved)
	if err != nil {
		return false, fmt.Errorf("user did not approve: %v", err)
	}
	return remember && areq.Cacheable, nil
}

const maxPurposeRunes = 200

// normalizePurpose bounds untrusted agent text before it reaches the UI.
// Whitespace controls (\n \r \t) are flattened to spaces, and every other
// control or format rune is dropped — the Cf set (U+200B-200F zero-widths,
// U+202A-202E bidi overrides, U+2060-206F, …) can reshape or visually
// reorder the dialog. The result is rendered as plain text and is never used
// as a safety signal — the risk class is always computed locally from the
// command.
func normalizePurpose(p string) string {
	p = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, p)
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	runes := []rune(p)
	if len(runes) > maxPurposeRunes {
		return string(runes[:maxPurposeRunes]) + "…"
	}
	return p
}

// riskLabel exposes the local classification to the frontend in stable,
// lowercase values. Empty means the request has no locally computed risk
// (connect dialogs), so the UI omits the badge.
func riskLabel(risk RiskClass) string {
	switch risk {
	case RiskRead:
		return "read"
	case RiskWrite:
		return "write"
	case RiskDangerous:
		return "dangerous"
	default:
		return ""
	}
}

// approvalTarget resolves a connection target into safe, structured details
// for the connect dialog. Saved profiles are looked up by id; synthetic
// targets produced by open_terminal for local and WSL terminals are decoded
// directly. Unknown ids simply omit the card.
func (s *Server) approvalTarget(target string) *ApprovalTarget {
	if target == "" {
		return nil
	}
	if strings.HasPrefix(target, "local:") {
		return &ApprovalTarget{Name: "Local terminal", Type: "local"}
	}
	if strings.HasPrefix(target, "wsl:") {
		distro := strings.TrimPrefix(target, "wsl:")
		distro = strings.TrimPrefix(distro, "wsl://")
		name := "WSL"
		if distro != "" {
			name = "WSL · " + distro
		}
		return &ApprovalTarget{Name: name, Type: "wsl"}
	}
	if s.env.ListConnections == nil {
		return nil
	}
	for _, c := range s.env.ListConnections() {
		if c.ID == target {
			return &ApprovalTarget{
				Name: c.Name,
				Type: c.Type,
				Host: c.Host,
				Port: c.Port,
				User: c.User,
			}
		}
	}
	return nil
}

// clientLabel names the calling agent for dialogs: the token name injected by
// the auth middleware, or the MCP clientInfo as fallback.
func (s *Server) clientLabel(ctx context.Context, req *mcp.CallToolRequest) string {
	if name, _ := ctx.Value(tokenNameContextKey{}).(string); name != "" {
		return name
	}
	if req != nil {
		if sess := req.Session; sess != nil {
			if init := sess.InitializeParams(); init != nil && init.ClientInfo != nil {
				return init.ClientInfo.Name
			}
		}
	}
	return "unknown"
}

// audit writes one entry (best effort).
func (s *Server) audit(ctx context.Context, req *mcp.CallToolRequest, tool, session, command string, exit *int, err error) {
	if s.env.Audit == nil {
		return
	}
	meta := requestMetaFromContext(ctx)
	e := AuditEntry{
		Time:       time.Now().Format(time.RFC3339),
		Token:      s.clientLabel(ctx, req),
		Tool:       tool,
		Session:    session,
		Command:    command,
		Error:      errString(err),
		RemoteAddr: meta.RemoteAddr,
		UserAgent:  meta.UserAgent,
	}
	if exit != nil {
		e.ExitCode = *exit
	}
	s.env.Audit(e)
}

func (s *Server) auditApproval(ctx context.Context, areq ApprovalRequest, approved bool) {
	s.auditApprovalSource(ctx, areq, approved, "dialog")
}

func (s *Server) auditApprovalSource(ctx context.Context, areq ApprovalRequest, approved bool, source string) {
	if s.env.Audit == nil {
		return
	}
	meta := requestMetaFromContext(ctx)
	s.env.Audit(AuditEntry{
		Time:       time.Now().Format(time.RFC3339),
		Token:      areq.Client,
		Tool:       "approval",
		Kind:       areq.Kind,
		Connection: areq.Connection,
		Command:    areq.Command,
		Approved:   &approved,
		Source:     source,
		RemoteAddr: meta.RemoteAddr,
		UserAgent:  meta.UserAgent,
	})
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
