package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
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
		Name:        "list_identities",
		Description: "List saved Identity Vault entries with safe metadata only (id, name, username, authType — never passwords or private keys). Use identity_id with create_connection or connect.",
	}, s.toolListIdentities)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_sessions",
		Description: sessionsDesc,
	}, s.toolListSessions)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "create_connection",
		Description: "Create and save a new connection profile in uniTerm (optionally referencing an Identity Vault entry from list_identities via identity_id). Plaintext passwords/keys are never accepted. Returns the saved connection metadata.",
	}, s.toolCreateConnection)

	// ── Exec group ──────────────────────────────────────────────────
	if s.execMode() == ModeForeground {
		mcp.AddTool(srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a visible terminal from connection_id in list_connections (SSH, local, WSL, telnet, mosh, serial or TCP), an unsaved local/WSL terminal (type=local|wsl), or a temporary remote terminal by providing host (with optional type=ssh|telnet|mosh|tcp|winrm, port, user, identity_id from list_identities, name). Returns session_id; wait for connected status in list_sessions before executing. Pass connections (array, at most " + strconv.Itoa(mcpBatchConnectMax) + ") to open several terminals in one call: one approval covers all targets and each result reports created (wait for connected in list_sessions), connected, or failed.",
		}, s.toolConnectTerminal)
	} else {
		mcp.AddTool(srv, &mcp.Tool{
			Name:        "connect",
			Description: "Open a background SSH session from a saved connectionId in list_connections, or open a temporary unsaved SSH session by providing host (with optional port, user, identityId from list_identities, name). Wait for connected status in list_sessions before executing. Pass connections (array of {connectionId} or {host, port, user, identityId, name}, at most " + strconv.Itoa(mcpBatchConnectMax) + ") to open several SSH sessions in one call: one approval covers all targets and each result reports created (wait for connected in list_sessions), connected, or failed.",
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

type listIdentitiesIn struct{}
type listIdentitiesOut struct {
	Identities []IdentitySummary `json:"identities"`
}

type createConnectionIn struct {
	Name       string `json:"name,omitempty" jsonschema:"display name for the new connection (defaults to host or type)"`
	Type       string `json:"type" jsonschema:"connection type: ssh, telnet, mosh, tcp, rdp, vnc, spice, sftp, winrm, local, or wsl"`
	Host       string `json:"host,omitempty" jsonschema:"target hostname or IP address (required for remote types)"`
	Port       int    `json:"port,omitempty" jsonschema:"target port (optional; defaults by protocol)"`
	User       string `json:"user,omitempty" jsonschema:"username (optional; overrides identity username if both are set)"`
	IdentityID string `json:"identity_id,omitempty" jsonschema:"Identity Vault id or exact name from list_identities"`
	GroupID    string `json:"group_id,omitempty" jsonschema:"optional connection group id or name"`
	ShellPath  string `json:"shell_path,omitempty" jsonschema:"shell executable or wsl://distribution for local/wsl types"`
}

type createConnectionOut struct {
	Connection ConnectionSummary `json:"connection"`
}

type connectIn struct {
	ConnectionID string `json:"connectionId,omitempty" jsonschema:"saved connection id from list_connections"`
	Host         string `json:"host,omitempty" jsonschema:"target hostname or IP for a temporary unsaved SSH connection (when connectionId is omitted)"`
	Port         int    `json:"port,omitempty" jsonschema:"SSH port for temporary connection (default 22)"`
	User         string `json:"user,omitempty" jsonschema:"SSH username for temporary connection"`
	IdentityID   string `json:"identityId,omitempty" jsonschema:"Identity Vault id or exact name from list_identities for temporary connection"`
	Name         string `json:"name,omitempty" jsonschema:"optional display label for temporary connection"`
	// Connections opens several sessions in one call (batch connect). Each
	// entry must provide connectionId (saved) or host (temporary SSH). When
	// set, the single-target fields above must be empty. One approval covers
	// the whole batch; results are reported per target with failure isolation.
	Connections []connectTargetIn `json:"connections,omitempty" jsonschema:"batch connect: open multiple SSH sessions in one call; each entry needs connectionId (saved) or host with optional port/user/identityId/name (temporary)"`
}

// connectTargetIn is one target of a batch connect call.
type connectTargetIn struct {
	ConnectionID string `json:"connectionId,omitempty" jsonschema:"saved connection id from list_connections"`
	Host         string `json:"host,omitempty" jsonschema:"target hostname or IP for a temporary unsaved SSH connection (when connectionId is omitted)"`
	Port         int    `json:"port,omitempty" jsonschema:"SSH port for temporary connection (default 22)"`
	User         string `json:"user,omitempty" jsonschema:"SSH username for temporary connection"`
	IdentityID   string `json:"identityId,omitempty" jsonschema:"Identity Vault id or exact name from list_identities for temporary connection"`
	Name         string `json:"name,omitempty" jsonschema:"optional display label for temporary connection"`
}

type connectOut struct {
	SessionID string `json:"sessionId,omitempty"`
	// Sessions carries one result per batch target, in request order, when
	// the batch form (connections) was used. Status is "created", "connected" or
	// "failed"; failed entries carry the error text and no sessionId.
	Sessions []connectSessionResult `json:"sessions,omitempty"`
}

// connectSessionResult is the per-target outcome of a batch connect.
type connectSessionResult struct {
	ConnectionID string `json:"connectionId,omitempty"`
	Host         string `json:"host,omitempty"`
	Name         string `json:"name,omitempty"`
	SessionID    string `json:"sessionId,omitempty"`
	Status       string `json:"status"`
	Error        string `json:"error,omitempty"`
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
	Type         string `json:"type,omitempty" jsonschema:"local or wsl, or remote terminal type (ssh, telnet, mosh, tcp, winrm) when host is provided"`
	ShellPath    string `json:"shell_path,omitempty" jsonschema:"local shell executable or wsl://distribution; only for local/wsl terminals without a saved profile"`
	Host         string `json:"host,omitempty" jsonschema:"target hostname or IP for a temporary unsaved remote terminal"`
	Port         int    `json:"port,omitempty" jsonschema:"target port for temporary remote terminal (optional; defaults by protocol)"`
	User         string `json:"user,omitempty" jsonschema:"username for temporary remote terminal"`
	IdentityID   string `json:"identity_id,omitempty" jsonschema:"Identity Vault id or exact name from list_identities for temporary remote terminal"`
	Name         string `json:"name,omitempty" jsonschema:"optional tab title for temporary remote terminal"`
	// Connections opens several terminals in one call (batch connect). Each
	// entry must provide connection_id (saved profile) or host (temporary
	// remote terminal, type defaults to ssh; ad hoc local/wsl terminals stay
	// single-target). One approval covers the whole batch; results are
	// reported per target with failure isolation.
	Connections []connectTerminalTargetIn `json:"connections,omitempty" jsonschema:"batch connect: open multiple terminals in one call; each entry needs connection_id (saved) or host with optional type/port/user/identity_id/name (temporary remote)"`
}

// connectTerminalTargetIn is one target of a foreground batch connect call.
type connectTerminalTargetIn struct {
	Host         string `json:"host,omitempty" jsonschema:"target hostname or IP for a temporary unsaved remote terminal"`
	ConnectionID string `json:"connection_id,omitempty" jsonschema:"saved terminal connection id from list_connections"`
	Type         string `json:"type,omitempty" jsonschema:"remote terminal type (ssh, telnet, mosh, tcp, winrm) for a temporary terminal; defaults to ssh"`
	Port         int    `json:"port,omitempty" jsonschema:"target port for temporary remote terminal (optional; defaults by protocol)"`
	User         string `json:"user,omitempty" jsonschema:"username for temporary remote terminal"`
	IdentityID   string `json:"identity_id,omitempty" jsonschema:"Identity Vault id or exact name from list_identities for temporary remote terminal"`
	Name         string `json:"name,omitempty" jsonschema:"optional tab title for temporary remote terminal"`
}

type connectTerminalOut struct {
	SessionID string `json:"session_id,omitempty"`
	// Sessions carries one result per batch target, in request order, when
	// the batch form (connections) was used.
	Sessions []connectSessionResult `json:"sessions,omitempty"`
}

func (s *Server) toolConnectTerminal(ctx context.Context, req *mcp.CallToolRequest, in connectTerminalIn) (*mcp.CallToolResult, connectTerminalOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, connectTerminalOut{}, err
	}
	if len(in.Connections) > 0 {
		if in.ConnectionID != "" || in.Type != "" || in.ShellPath != "" || in.Host != "" || in.Port != 0 || in.User != "" || in.IdentityID != "" || in.Name != "" {
			return nil, connectTerminalOut{}, fmt.Errorf("connections cannot be combined with single-target fields")
		}
		plans, err := s.planTerminalConnectBatch(in.Connections)
		if err != nil {
			return nil, connectTerminalOut{}, err
		}
		results, err := s.connectBatch(ctx, req, plans)
		if err != nil {
			return nil, connectTerminalOut{}, err
		}
		return nil, connectTerminalOut{Sessions: results}, nil
	}
	if in.ConnectionID != "" && (in.Type != "" || in.ShellPath != "" || in.Host != "" || in.Port != 0 || in.User != "" || in.IdentityID != "") {
		return nil, connectTerminalOut{}, fmt.Errorf("connection_id cannot be combined with ad hoc connection fields")
	}
	// Temporary remote terminal path (issue #1794)
	if in.ConnectionID == "" && strings.TrimSpace(in.Host) != "" {
		proto := strings.ToLower(strings.TrimSpace(in.Type))
		if proto == "" {
			proto = "ssh"
		}
		if proto == "local" || proto == "wsl" || !IsTerminalType(proto) {
			return nil, connectTerminalOut{}, fmt.Errorf("unsupported temporary remote terminal type %q", proto)
		}
		if s.env.ConnectTemporary == nil {
			return nil, connectTerminalOut{}, fmt.Errorf("temporary connection creation unavailable")
		}
		params := TempConnectParams{
			Type:       proto,
			Host:       strings.TrimSpace(in.Host),
			Port:       in.Port,
			User:       strings.TrimSpace(in.User),
			IdentityID: strings.TrimSpace(in.IdentityID),
			Name:       strings.TrimSpace(in.Name),
		}
		target := fmt.Sprintf("temp:%s://%s", proto, params.Host)
		if params.Port > 0 {
			target = fmt.Sprintf("%s:%d", target, params.Port)
		}
		if err := s.gateConnect(ctx, req, target); err != nil {
			return nil, connectTerminalOut{}, err
		}
		id, err := s.env.ConnectTemporary(params)
		s.audit(ctx, req, "connect", target, id, nil, err)
		if err != nil {
			return nil, connectTerminalOut{}, err
		}
		return nil, connectTerminalOut{SessionID: id}, nil
	}
	if in.ConnectionID == "" && in.Type != "local" && in.Type != "wsl" {
		return nil, connectTerminalOut{}, fmt.Errorf("provide connection_id, host, or type=local|wsl")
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

func (s *Server) toolListIdentities(ctx context.Context, req *mcp.CallToolRequest, _ listIdentitiesIn) (*mcp.CallToolResult, listIdentitiesOut, error) {
	if err := s.requireScope(ctx, "read"); err != nil {
		return nil, listIdentitiesOut{}, err
	}
	var ids []IdentitySummary
	if s.env.ListIdentities != nil {
		ids = s.env.ListIdentities()
	}
	if ids == nil {
		ids = []IdentitySummary{}
	}
	s.audit(ctx, req, "list_identities", "", "", nil, nil)
	return nil, listIdentitiesOut{Identities: ids}, nil
}

func (s *Server) toolCreateConnection(ctx context.Context, req *mcp.CallToolRequest, in createConnectionIn) (*mcp.CallToolResult, createConnectionOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, createConnectionOut{}, err
	}
	if s.env.CreateConnection == nil {
		return nil, createConnectionOut{}, fmt.Errorf("connection creation unavailable")
	}
	proto := strings.ToLower(strings.TrimSpace(in.Type))
	if proto == "" {
		return nil, createConnectionOut{}, fmt.Errorf("type is required")
	}
	params := CreateConnectionParams{
		Name:       strings.TrimSpace(in.Name),
		Type:       proto,
		Host:       strings.TrimSpace(in.Host),
		Port:       in.Port,
		User:       strings.TrimSpace(in.User),
		IdentityID: strings.TrimSpace(in.IdentityID),
		GroupID:    strings.TrimSpace(in.GroupID),
		ShellPath:  strings.TrimSpace(in.ShellPath),
	}
	target := fmt.Sprintf("create:%s:%s", params.Type, params.Host)
	if params.Host == "" {
		target = fmt.Sprintf("create:%s:%s", params.Type, params.Name)
	}
	if err := s.gateConnect(ctx, req, target); err != nil {
		return nil, createConnectionOut{}, err
	}
	created, err := s.env.CreateConnection(params)
	s.audit(ctx, req, "create_connection", target, created.ID, nil, err)
	if err != nil {
		return nil, createConnectionOut{}, err
	}
	return nil, createConnectionOut{Connection: created}, nil
}

func (s *Server) toolConnect(ctx context.Context, req *mcp.CallToolRequest, in connectIn) (*mcp.CallToolResult, connectOut, error) {
	if err := s.requireScope(ctx, "write"); err != nil {
		return nil, connectOut{}, err
	}
	if len(in.Connections) > 0 {
		if in.ConnectionID != "" || in.Host != "" || in.Port != 0 || in.User != "" || in.IdentityID != "" || in.Name != "" {
			return nil, connectOut{}, fmt.Errorf("connections cannot be combined with single-target fields")
		}
		plans, err := s.planSSHConnectBatch(in.Connections)
		if err != nil {
			return nil, connectOut{}, err
		}
		results, err := s.connectBatch(ctx, req, plans)
		if err != nil {
			return nil, connectOut{}, err
		}
		return nil, connectOut{Sessions: results}, nil
	}
	connID := strings.TrimSpace(in.ConnectionID)
	host := strings.TrimSpace(in.Host)
	if connID != "" && host != "" {
		return nil, connectOut{}, fmt.Errorf("connectionId cannot be combined with host")
	}
	if connID == "" && host != "" {
		if s.env.ConnectTemporary == nil {
			return nil, connectOut{}, fmt.Errorf("temporary connection creation unavailable")
		}
		params := TempConnectParams{
			Type:       "ssh",
			Host:       host,
			Port:       in.Port,
			User:       strings.TrimSpace(in.User),
			IdentityID: strings.TrimSpace(in.IdentityID),
			Name:       strings.TrimSpace(in.Name),
		}
		target := fmt.Sprintf("temp:ssh://%s", host)
		if params.Port > 0 {
			target = fmt.Sprintf("%s:%d", target, params.Port)
		}
		if err := s.gateConnect(ctx, req, target); err != nil {
			return nil, connectOut{}, err
		}
		sid, err := s.env.ConnectTemporary(params)
		s.audit(ctx, req, "connect", target, sid, nil, err)
		if err != nil {
			return nil, connectOut{}, err
		}
		return nil, connectOut{SessionID: sid}, nil
	}
	if connID == "" {
		return nil, connectOut{}, fmt.Errorf("connectionId or host is required")
	}
	if err := s.gateConnect(ctx, req, connID); err != nil {
		return nil, connectOut{}, err
	}
	sid, err := s.env.Connect(connID)
	if err != nil {
		s.audit(ctx, req, "connect", connID, "", nil, err)
		return nil, connectOut{}, err
	}
	s.audit(ctx, req, "connect", connID, sid, nil, nil)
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

// Batch connect limits: at most Max entries per call and at most DialLimit
// concurrent dials, so a large batch cannot stampede the SSH client or the
// remote hosts and stays well under the tools/call timeout budget.
const (
	mcpBatchConnectMax       = 8
	mcpBatchConnectDialLimit = 4
)

// connectPlan is one validated batch target: its approval/audit label (same
// form as the single-target path) plus the closure that opens it, already
// bound to the right env function and parameters.
type connectPlan struct {
	target    string
	temporary *ApprovalTarget
	open      func() (string, error)
}

// Build the approval card and the dial from the same temporary parameters.
func (s *Server) temporaryConnectPlan(params TempConnectParams) connectPlan {
	target := fmt.Sprintf("temp:%s://%s", params.Type, params.Host)
	if params.Port > 0 {
		target = fmt.Sprintf("%s:%d", target, params.Port)
	}
	return connectPlan{
		target: target,
		temporary: &ApprovalTarget{
			Name: params.Name, Type: params.Type, Host: params.Host,
			Port: params.Port, User: params.User,
		},
		open: func() (string, error) { return s.env.ConnectTemporary(params) },
	}
}

// planSSHConnectBatch validates the background connect tool's batch entries
// into dial plans. Saved entries open through Connect; temporary entries are
// SSH-only, mirroring the single-target path.
func (s *Server) planSSHConnectBatch(entries []connectTargetIn) ([]connectPlan, error) {
	if len(entries) > mcpBatchConnectMax {
		return nil, fmt.Errorf("at most %d connections per batch call, got %d", mcpBatchConnectMax, len(entries))
	}
	plans := make([]connectPlan, 0, len(entries))
	for i, c := range entries {
		connID := strings.TrimSpace(c.ConnectionID)
		host := strings.TrimSpace(c.Host)
		if connID != "" && host != "" {
			return nil, fmt.Errorf("connections[%d]: connectionId cannot be combined with host", i)
		}
		if connID == "" && host == "" {
			return nil, fmt.Errorf("connections[%d]: connectionId or host is required", i)
		}
		if connID != "" {
			if s.env.Connect == nil {
				return nil, fmt.Errorf("connection opening unavailable")
			}
			id := connID
			plans = append(plans, connectPlan{
				target: id,
				open:   func() (string, error) { return s.env.Connect(id) },
			})
			continue
		}
		if s.env.ConnectTemporary == nil {
			return nil, fmt.Errorf("temporary connection creation unavailable")
		}
		params := TempConnectParams{
			Type:       "ssh",
			Host:       host,
			Port:       c.Port,
			User:       strings.TrimSpace(c.User),
			IdentityID: strings.TrimSpace(c.IdentityID),
			Name:       strings.TrimSpace(c.Name),
		}
		plans = append(plans, s.temporaryConnectPlan(params))
	}
	return plans, nil
}

// planTerminalConnectBatch validates the foreground connect tool's batch
// entries into dial plans. Saved terminal profiles open through OpenTerminal
// (their type is derived from the profile); temporary entries must be remote
// terminal types — ad hoc local/WSL terminals stay single-target.
func (s *Server) planTerminalConnectBatch(entries []connectTerminalTargetIn) ([]connectPlan, error) {
	if len(entries) > mcpBatchConnectMax {
		return nil, fmt.Errorf("at most %d connections per batch call, got %d", mcpBatchConnectMax, len(entries))
	}
	plans := make([]connectPlan, 0, len(entries))
	for i, c := range entries {
		connID := strings.TrimSpace(c.ConnectionID)
		host := strings.TrimSpace(c.Host)
		if connID != "" && host != "" {
			return nil, fmt.Errorf("connections[%d]: connection_id cannot be combined with host", i)
		}
		if connID == "" && host == "" {
			return nil, fmt.Errorf("connections[%d]: connection_id or host is required", i)
		}
		if connID != "" {
			if s.env.OpenTerminal == nil {
				return nil, fmt.Errorf("terminal creation unavailable")
			}
			id := connID
			plans = append(plans, connectPlan{
				target: id,
				open:   func() (string, error) { return s.env.OpenTerminal(id, "", "") },
			})
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(c.Type))
		if proto == "" {
			proto = "ssh"
		}
		if proto == "local" || proto == "wsl" || !IsTerminalType(proto) {
			return nil, fmt.Errorf("connections[%d]: unsupported temporary remote terminal type %q", i, proto)
		}
		if s.env.ConnectTemporary == nil {
			return nil, fmt.Errorf("temporary connection creation unavailable")
		}
		params := TempConnectParams{
			Type:       proto,
			Host:       host,
			Port:       c.Port,
			User:       strings.TrimSpace(c.User),
			IdentityID: strings.TrimSpace(c.IdentityID),
			Name:       strings.TrimSpace(c.Name),
		}
		plans = append(plans, s.temporaryConnectPlan(params))
	}
	return plans, nil
}

// connectBatch gates the whole batch behind ONE approval (denial or timeout
// rejects every target — no partial approval, so a denial never leaks which
// subset would have been allowed), then dials with bounded concurrency and
// returns one result per target in request order with failure isolation: a
// failed dial never blocks the others.
func (s *Server) connectBatch(ctx context.Context, req *mcp.CallToolRequest, plans []connectPlan) ([]connectSessionResult, error) {
	if err := s.gateConnectBatch(ctx, req, plans); err != nil {
		return nil, err
	}
	results := make([]connectSessionResult, len(plans))
	sem := make(chan struct{}, mcpBatchConnectDialLimit)
	var wg sync.WaitGroup
	for i, p := range plans {
		wg.Add(1)
		go func(i int, p connectPlan) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var res connectSessionResult
			if p.temporary != nil {
				res.Name, res.Host = p.temporary.Name, p.temporary.Host
			} else {
				res.ConnectionID = p.target
			}
			sid, err := p.open()
			s.audit(ctx, req, "connect", p.target, sid, nil, err)
			if err != nil {
				res.Status = "failed"
				res.Error = err.Error()
			} else {
				res.Status = "created"
				res.SessionID = sid
			}
			results[i] = res
		}(i, p)
	}
	wg.Wait()
	// A foreground tab can be created before its terminal starts. Only report
	// connected when the same snapshot used by list_sessions confirms it.
	if s.env.ListSessions != nil {
		for _, session := range s.env.ListSessions() {
			if session.Status != "connected" || session.ID == "" {
				continue
			}
			for i := range results {
				if results[i].SessionID == session.ID {
					results[i].Status = "connected"
				}
			}
		}
	}
	return results, nil
}

// gateConnectBatch performs one approval covering every target of a batch
// connect call. The resolved, credential-free target cards ride in
// ApprovalRequest.Targets so the dialog can list them all.
func (s *Server) gateConnectBatch(ctx context.Context, req *mcp.CallToolRequest, plans []connectPlan) error {
	if s.env.Policy() == PolicyBypass {
		return nil
	}
	labels := make([]string, len(plans))
	targets := make([]ApprovalTarget, 0, len(plans))
	for i, p := range plans {
		labels[i] = p.target
		// Preserve one card per dial, even if a saved profile cannot be resolved.
		if p.temporary != nil {
			targets = append(targets, *p.temporary)
		} else if at := s.approvalTarget(p.target); at != nil {
			targets = append(targets, *at)
		} else {
			targets = append(targets, ApprovalTarget{Name: p.target})
		}
	}
	areq := ApprovalRequest{
		ID:         uuid.New().String(),
		Kind:       ApprovalKindConnect,
		Client:     s.clientLabel(ctx, req),
		Connection: strings.Join(labels, ", "),
		Targets:    targets,
		CreatedAt:  time.Now().UnixMilli(),
	}
	if len(targets) == 1 {
		areq.Target = &targets[0]
	}
	_, err := s.env.Approve(areq)
	approved := err == nil
	s.auditApproval(ctx, areq, approved)
	if err != nil {
		return fmt.Errorf("user did not approve: %v", err)
	}
	return nil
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
