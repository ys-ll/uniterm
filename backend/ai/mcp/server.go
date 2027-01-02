// Package mcp exposes uniTerm as an MCP (Model Context Protocol) server so
// external AI agents (Claude Code, Codex CLI, Kimi CLI, ...) can run commands
// on the user's saved / live SSH connections without ever seeing a password
// or private key: the app holds the credentials, executes through its own
// authenticated clients, and gates every command behind an approval dialog
// surfaced in the UI.
//
// Transport: Streamable HTTP on loopback by default (remote access is opt-in), authenticated with a
// per-client bearer token (stored as SHA-256, shown once at creation).
package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ys-ll/uniterm/backend/log"
)

// DefaultPort is the MCP endpoint's listen port. Uncommon on purpose; the
// user can override it in settings.
const DefaultPort = 61207

// DefaultApprovalTimeout bounds how long a tool call waits for the user to
// answer the approval dialog. Kept under Codex's 120s tools/call limit so a
// stale approval can never fire after the client already gave up.
const DefaultApprovalTimeout = 110 * time.Second

// DefaultSyncTimeout is how long exec_command waits for completion before
// returning an async handle (commandId) the agent can poll.
const DefaultSyncTimeout = 20 * time.Second

// DefaultCommandTimeout is the hard runtime cap for one exec command.
const DefaultCommandTimeout = 5 * time.Minute

// DefaultMaxOutputBytes caps the output carried back in one tool result;
// larger output is truncated with a marker.
const DefaultMaxOutputBytes = 64 * 1024

// SessionFunc resolves a live session id to its SSH executor. Injected by the
// App layer (backend/session imports are kept out of this package's API so
// the mcp package stays testable in isolation).
type SessionFunc func(sessionID string) (SSHExecutor, bool)

// FileEntry is one remote listing row for list_remote_dir (kept free of
// session types so the mcp package stays isolated).
type FileEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	IsDir   bool   `json:"isDir"`
	ModTime int64  `json:"modTime,omitempty"`
	Mode    string `json:"mode,omitempty"`
}

// CommandFunc resolves a commandId to its owning session's executor and the
// session id. Injected by the App layer.
type CommandFunc func(commandID string) (sessionID string, exec SSHExecutor, ok bool)

// Env is everything the MCP server needs from the app. All fields are
// read-only after Start.
type Env struct {
	Sessions SessionFunc
	// Commands resolves a commandId to its owning session + executor.
	Commands CommandFunc
	// ListSessions returns live session metadata (id, type, title, status).
	ListSessions func() []SessionSummary
	// ListConnections returns saved SSH connection profiles with safe
	// metadata only — never credentials.
	ListConnections func() []ConnectionSummary
	// ListIdentities returns saved Identity Vault entries with safe metadata
	// only (id, name, username, authType) — never passwords or private keys.
	ListIdentities func() []IdentitySummary
	// CreateConnection persists a new connection profile (optionally bound to
	// an Identity Vault entry) and returns its safe summary.
	CreateConnection func(params CreateConnectionParams) (ConnectionSummary, error)
	// Connect opens a new SSH session for a saved connection id and returns
	// the session id. The approval gate runs before dialing.
	Connect func(connectionID string) (sessionID string, err error)
	// ConnectTemporary opens a transient (unsaved) remote session using
	// validated host/port/user and an optional Identity Vault reference.
	ConnectTemporary func(params TempConnectParams) (sessionID string, err error)
	// OpenTerminal opens a saved terminal profile, or an ad hoc local/WSL terminal.
	OpenTerminal func(connectionID, terminalType, shellPath string) (string, error)
	// Approve surfaces a confirmation request to the user and waits for the
	// verdict. remember is true when the user chose "always allow" (persist
	// this decision in the in-memory approval cache). err is non-nil on
	// denial, timeout or no-window.
	Approve func(req ApprovalRequest) (remember bool, err error)
	// ApprovalScope maps a session id to a stable per-connection key used to
	// isolate the approval cache. Returns empty when the session is unknown,
	// which disables caching for that call.
	ApprovalScope func(sessionID string) string
	// Audit appends one JSONL entry.
	Audit func(entry AuditEntry)
	// Policy returns the active approval policy.
	Policy func() Policy
	// ResolveToken resolves a token hash to its client name, re-reading
	// persisted tokens when the file changed (so tokens written elsewhere
	// take effect without a restart). "" = unknown token. When nil, the
	// in-memory map from SetTokens is authoritative.
	ResolveToken func(hash string) (name string)
	// ResolveTokenInfo is the scope-aware variant of ResolveToken. When nil
	// the server falls back to ResolveToken (name only) and the in-memory map.
	ResolveTokenInfo func(hash string) TokenInfo
	// AllowedHosts returns extra Host header values accepted while remote
	// access is enabled (hostnames, case-insensitive; "*.example.com" matches
	// subdomains). Loopback names and IP literals are always accepted. An
	// empty list keeps the permissive remote behaviour.
	AllowedHosts func() []string
	// AllowedOrigins lists extra browser Origin values accepted in addition
	// to same-origin requests (scheme + host, e.g. "http://localhost:3000").
	// Entries with a path or wildcard are ignored.
	AllowedOrigins func() []string
	// FileSession resolves a live session id to its companion file-transfer
	// executor (created lazily per the connection's file protocol); an
	// error when the session is gone, not SSH, or the transfer session
	// cannot be opened — the text reaches the AI caller.
	FileSession func(sessionID string) (FileExecutor, error)
	// Foreground runs a command in the live terminal PTY as an async job and
	// completes on a shell acknowledgement, never terminal silence. When nil the
	// unified uniterm_exec tool reports foreground mode unsupported; background
	// mode still works over Sessions/Commands.
	Foreground ForegroundJobs
	// ExecMode returns the user-selected execution mode: "background" (SSH
	// non-PTY exec tools) or "foreground" (live-terminal tools plus capture /
	// send-key). Read once per server Start to pick the registered toolset;
	// the user stops the endpoint before changing it in settings.
	// "" / unknown falls back to background.
	ExecMode func() string
	// Capture snapshots a live session's terminal screen (redraw-resolved,
	// like what the user sees). Used by the foreground toolset's
	// uniterm_capture; nil disables the tool.
	Capture func(sessionID string, tailLines int) (string, error)
	// SendKey types text or a control key into a live session's terminal.
	// text is typed verbatim (sendEnter appends the shell newline); control
	// is "ctrl_c" | "ctrl_d" | "enter". Used by uniterm_send_key; nil
	// disables the tool.
	SendKey func(sessionID, text, control string, sendEnter bool) error
	// Collect starts read-only output observation using the foreground job engine.
	Collect func(sessionID string, hardLimitMs int) (string, error)
	// RequireAttach, when returning true, requires external agents to call
	// uniterm_attach_session before reading or writing an interactive session.
	RequireAttach func() bool
	// OnSessionControl notifies the UI whenever a session's external agent
	// attachment or read/write access changes (including user takeover).
	OnSessionControl func(state SessionControlState)
	// CancelSessionApprovals immediately cancels any pending approval dialogs
	// belonging to sessionID (e.g. when the user clicks Takeover).
	CancelSessionApprovals func(sessionID, reason string)
}

// ForegroundJobs is the unified async-job surface for the live-PTY (foreground)
// mode. Implemented by the App layer over the foreground job registry; kept as an
// interface so the mcp package stays testable without a real session.
type ForegroundJobs interface {
	// StartForeground types command into sessionID's live terminal and returns
	// a jobId. hardLimitMs bounds this
	// wait. On timeout the command and output tap continue until real completion.
	StartForeground(sessionID, command string, hardLimitMs int) (jobID string, err error)
	// PollForeground returns output-so-far, exit code and state for a jobId.
	PollForeground(jobID string, offset, max int) (stdout, stderr []byte, exitCode int, state string, err error)
	// InterruptForeground stops a running foreground job.
	InterruptForeground(jobID, signal string) error
}

// SessionSummary is one live session row for list_sessions.
type SessionSummary struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status string `json:"status"`
	// Cwd is the last OSC-7 reported working directory, if known.
	Cwd string `json:"cwd,omitempty"`
}

// ConnectionSummary is one saved connection for list_connections. Deliberately
// free of credential fields.
type ConnectionSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	IdentityID string `json:"identityId,omitempty"`
}

// IdentitySummary is one Identity Vault entry returned by list_identities.
// Secret fields (password, private key, passphrase) are intentionally omitted.
type IdentitySummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	AuthType string `json:"authType"`
}

// TempConnectParams describes an unsaved remote connection opened by MCP.
type TempConnectParams struct {
	Type       string `json:"type"`
	Host       string `json:"host"`
	Port       int    `json:"port,omitempty"`
	User       string `json:"user,omitempty"`
	IdentityID string `json:"identityId,omitempty"`
	Name       string `json:"name,omitempty"`
}

// CreateConnectionParams describes a new saved connection created by MCP.
type CreateConnectionParams struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	User       string `json:"user,omitempty"`
	IdentityID string `json:"identityId,omitempty"`
	GroupID    string `json:"groupId,omitempty"`
	ShellPath  string `json:"shellPath,omitempty"`
}

// SSHExecutor runs one command on an authenticated SSH connection and
// returns stdout, stderr, the exit code and an async handle when the sync
// wait budget is exceeded. Implemented by session.SSHSession.
type SSHExecutor interface {
	// MCPExec runs cmd. If the command is still running after syncTimeout it
	// keeps running and commandID is set; poll with MCPLatestOutput.
	MCPExec(cmd string, syncTimeout, hardTimeout, maxOutput int) (stdout, stderr []byte, exitCode int, commandID string, err error)
	// MCPLatestOutput returns the captured output so far for a commandID.
	MCPLatestOutput(commandID string, offset int, max int) (stdout, stderr []byte, exitCode int, state string, err error)
	// MCPInterrupt kills a command started via MCPExec.
	MCPInterrupt(commandID string, signal string) error
}

// FileExecutor carries the SFTP-backed file tools. Split from SSHExecutor so
// the exec group can be implemented/tested without SFTP.
type FileExecutor interface {
	MCPListDir(remotePath string) (entries []FileEntry, err error)
	MCPWriteFile(localPath, remotePath string) (bytes int64, err error)
	MCPReadRemoteToFile(remotePath, localPath string) (bytes int64, err error)
}

// Policy is the approval policy for exec calls.
//   - "confirm_write": only risk≥write commands (default)
//   - "confirm_all": every command needs approval
//   - "confirm_dangerous": only dangerous commands
//   - "bypass": no dialogs (dangerous commands still require approval)
type Policy string

const (
	PolicyConfirmAll       Policy = "confirm_all"
	PolicyConfirmWrite     Policy = "confirm_write"
	PolicyConfirmDangerous Policy = "confirm_dangerous"
	PolicyBypass           Policy = "bypass"
)

// RiskClass is the coarse command classification used by the policy engine.
type RiskClass int

// String implements fmt.Stringer via riskLabel, so string conversions and
// %v formatting yield the stable frontend label ("read"/"write"/"dangerous")
// instead of a rune of the int value.
func (r RiskClass) String() string { return riskLabel(r) }

const (
	RiskRead RiskClass = iota
	RiskWrite
	RiskDangerous
)

// Approval request kinds. The frontend renders a distinct dialog for each:
// "connect" is a trust-establishing action, "exec" is a one-off command.
const (
	ApprovalKindConnect = "connect"
	ApprovalKindExec    = "exec"
)

// ApprovalTarget is the safe, structured detail of the connection an agent
// wants to open. It mirrors ConnectionSummary and never carries credentials.
type ApprovalTarget struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"`
}

// ApprovalRequest is one confirmation dialog.
type ApprovalRequest struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`   // ApprovalKindConnect or ApprovalKindExec
	Client     string          `json:"client"` // token name of the calling agent
	Connection string          `json:"connection"`
	Command    string          `json:"command"`
	Target     *ApprovalTarget `json:"target,omitempty"`
	// Targets carries every target of a batch connect request (one approval
	// covering all of them). Single-target requests keep using Target only.
	Targets []ApprovalTarget `json:"targets,omitempty"`
	Cwd     string           `json:"cwd,omitempty"`
	// Purpose is the agent's own explanation of why it wants to run this.
	// It is informational only — the risk class below is always computed
	// locally from the command, never from this text.
	Purpose   string `json:"purpose,omitempty"`
	Risk      string `json:"risk,omitempty"` // read | write | dangerous; empty for connect
	Timeout   int    `json:"timeout"`
	CreatedAt int64  `json:"createdAt"`
	// Cacheable tells the UI whether an "always allow" choice can be honored.
	// Dangerous commands are never cacheable, so the option is hidden.
	Cacheable bool `json:"cacheable"`
}

// AuditEntry is one JSONL line in mcp-audit.log.
type AuditEntry struct {
	Time       string `json:"time"`
	Token      string `json:"token"`
	Tool       string `json:"tool"`
	Kind       string `json:"kind,omitempty"`
	Connection string `json:"connection,omitempty"`
	Session    string `json:"session,omitempty"`
	Command    string `json:"command,omitempty"`
	ExitCode   int    `json:"exitCode,omitempty"`
	Approved   *bool  `json:"approved,omitempty"`
	// Source distinguishes a user decision from a cache hit ("cache").
	Source string `json:"source,omitempty"`
	Error  string `json:"error,omitempty"`
	// Request origin metadata (loopback peer or forwarded client address and
	// the client's User-Agent) kept for auditing remote access.
	RemoteAddr string `json:"remoteAddr,omitempty"`
	UserAgent  string `json:"userAgent,omitempty"`
}

// Server is the uniTerm MCP server: HTTP listener + SDK server + token auth.
type Server struct {
	env Env

	// Serialize listener transitions separately from state/token access.
	lifecycleMu sync.Mutex
	listenPort  int
	allowRemote bool

	mu      sync.Mutex
	tokens  map[string]TokenInfo // keyed by sha256(token)
	handler *mcp.StreamableHTTPHandler
	// lns holds every active listener: loopback locals bind 127.0.0.1 and
	// (when IPv6 is available) ::1; remote binds 0.0.0.0 and (when available) ::.
	lns     []net.Listener
	httpSrv *http.Server
	port    int
	started bool
	// listenConfig overrides the production bind hosts. Tests use it to cover
	// remote-mode behavior on loopback without opening wildcard sockets.
	listenConfig func(allowRemote bool) mcpBindConfig
	// finishedBg caches sync-completed background results for the unified
	// uniterm_exec_result poll path (keyed by bg- jobId).
	finishedBg       map[string]finishedBackground
	foregroundOutput map[string]terminalOutputOptions
	sessionControls  map[string]SessionControlState
	// lastErr holds the most recent listener start failure so the settings UI
	// can show why the endpoint is down (port in use, permission, ...).
	lastErr string

	// approvalCache remembers "always allow" decisions in memory only.
	// Keyed by client + connection scope + operation identity + risk + policy;
	// every component must match for a hit so a decision never leaks to
	// another client, another connection, another tool or a stricter policy.
	approvalCache map[approvalCacheKey]time.Time
}

// approvalCacheOp identifies an approved operation independently of the
// human-readable dialog text. kind names the tool/execution mode and args is
// an unambiguous encoding of the operation's inputs.
type approvalCacheOp struct {
	kind string
	args string
}

// approvalCacheKey is the exact identity of a remembered decision.
type approvalCacheKey struct {
	client string
	scope  string
	op     approvalCacheOp
	risk   RiskClass
	policy Policy
}

const (
	// ApprovalCacheTTL bounds how long an "always allow" decision is honored.
	ApprovalCacheTTL = 24 * time.Hour
	// ApprovalCacheMax caps the number of remembered commands per process.
	ApprovalCacheMax = 256
)

// TokenInfo is the stored form of one client token.
type TokenInfo struct {
	Name  string `json:"name"`
	Scope string `json:"scope,omitempty"`
}

// Token scopes restrict what an MCP client token may call. An empty scope
// (or "full") allows every tool; "read" allows read-only tools only.
const (
	TokenScopeFull = "full"
	TokenScopeRead = "read"
)

// NormalizeTokenScope canonicalises a scope value. ok is false for unknown
// scopes so callers can fail closed instead of silently granting full access.
func NormalizeTokenScope(scope string) (normalized string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "", TokenScopeFull:
		return "", true
	case TokenScopeRead:
		return TokenScopeRead, true
	default:
		return "", false
	}
}

// NewServer builds a server (not yet listening).
func NewServer(env Env) *Server {
	return &Server{env: env, tokens: make(map[string]TokenInfo)}
}

// Port reports the listening port (0 when not running).
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// Running reports whether the HTTP listener is up.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// LastError reports the most recent start failure, or "" when the listener
// is running or never failed to start.
func (s *Server) LastError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastErr
}

// AllowRemote reports whether the running listener accepts non-loopback
// peers (bound to all interfaces).
func (s *Server) AllowRemote() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started && s.allowRemote
}

// BindHost reports the host the listener is bound to ("127.0.0.1" or
// "0.0.0.0"), or "" while the endpoint is not running.
func (s *Server) BindHost() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return ""
	}
	if s.allowRemote {
		return "0.0.0.0"
	}
	return "127.0.0.1"
}

// SetTokens replaces the token set (called when settings change).
func (s *Server) SetTokens(tokens map[string]TokenInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens = tokens
}

// Start preserves active sessions when the listener configuration is unchanged.
// Otherwise it restarts the listener on the requested port. Remote access must be
// explicitly enabled; otherwise both the listener and SDK restrict it to localhost.
func (s *Server) Start(port int, allowRemote bool) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.mu.Lock()
	unchanged := s.started && s.listenPort == port && s.allowRemote == allowRemote
	s.mu.Unlock()
	if unchanged {
		return nil
	}
	s.stop()

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "uniterm",
		Version: "1.0.0",
	}, nil)
	srv.AddReceivingMiddleware(recoverMiddleware)
	s.registerTools(srv)

	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: allowRemote})

	bindConfig := mcpBindConfigFor(allowRemote)
	if s.listenConfig != nil {
		bindConfig = s.listenConfig(allowRemote)
	}
	lns, err := listenMCP(port, bindConfig)
	if err != nil {
		s.mu.Lock()
		s.lastErr = err.Error()
		s.mu.Unlock()
		return fmt.Errorf("mcp: listen: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", s.authMiddleware(handler))
	httpSrv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	s.mu.Lock()
	s.handler = handler
	s.lns = lns
	s.httpSrv = httpSrv
	s.port = lns[0].Addr().(*net.TCPAddr).Port
	s.listenPort = port
	s.allowRemote = allowRemote
	s.started = true
	s.lastErr = ""
	s.mu.Unlock()

	for _, ln := range lns {
		ln := ln
		go func() {
			if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Writef("mcp: serve %s: %v", ln.Addr(), err)
			}
		}()
		log.Writef("mcp: server listening on %s", ln.Addr())
	}
	return nil
}

// mcpBindConfig describes the listener set for one mode. Local mode binds IPv4
// loopback and, when the host supports IPv6, IPv6 loopback on the same port so
// `localhost` works over either family. Remote mode binds all IPv4 interfaces
// plus, when available, all IPv6 interfaces (as a separate tcp6 socket, so a
// host with net.ipv6.bindv6only=1 still serves both).
type mcpBindConfig struct {
	primaryHost   string
	secondaryHost string
	primaryNet    string
	secondaryNet  string
}

func mcpBindConfigFor(allowRemote bool) mcpBindConfig {
	if allowRemote {
		return mcpBindConfig{
			primaryHost:   "0.0.0.0",
			secondaryHost: "::",
			primaryNet:    "tcp4",
			secondaryNet:  "tcp6",
		}
	}
	return mcpBindConfig{
		primaryHost:   "127.0.0.1",
		secondaryHost: "::1",
		primaryNet:    "tcp4",
		secondaryNet:  "tcp6",
	}
}

// listenMCP binds the endpoint's listener set. IPv6 listener failures are
// non-fatal: an IPv4-only host still gets a working endpoint.
func listenMCP(port int, cfg mcpBindConfig) ([]net.Listener, error) {
	first, err := net.Listen(cfg.primaryNet, net.JoinHostPort(cfg.primaryHost, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	actualPort := first.Addr().(*net.TCPAddr).Port
	lns := []net.Listener{first}
	if second, err2 := net.Listen(cfg.secondaryNet, net.JoinHostPort(cfg.secondaryHost, strconv.Itoa(actualPort))); err2 == nil {
		lns = append(lns, second)
	}
	return lns, nil
}

// BindHosts reports the host part of every active listener (empty while
// stopped). Useful for diagnostics and tests.
func (s *Server) BindHosts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	hosts := make([]string, 0, len(s.lns))
	for _, ln := range s.lns {
		if addr, ok := ln.Addr().(*net.TCPAddr); ok {
			hosts = append(hosts, addr.IP.String())
		}
	}
	return hosts
}

// Stop tears the listeners down.
func (s *Server) Stop() {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.stop()
}

// stop requires lifecycleMu to be held.
func (s *Server) stop() {
	s.mu.Lock()
	httpSrv := s.httpSrv
	lns := s.lns
	s.httpSrv = nil
	s.lns = nil
	s.handler = nil
	s.port = 0
	s.started = false
	s.lastErr = ""
	s.mu.Unlock()
	if httpSrv != nil {
		_ = httpSrv.Close()
	}
	for _, ln := range lns {
		_ = ln.Close()
	}
}

// tokenNameContextKey carries the resolved token name from the auth
// middleware into tool handlers (the SDK passes req.Context() through).
type tokenNameContextKey struct{}

// tokenScopeContextKey carries the resolved token scope alongside the name.
type tokenScopeContextKey struct{}

// requestMeta carries connection metadata from authMiddleware to audit
// writers. RemoteAddr is the TCP peer (loopback unless a tunnel forwards the
// TCP connection, in which case it is the forwarder); UserAgent is clipped.
type requestMeta struct {
	RemoteAddr string
	UserAgent  string
}

type requestMetaContextKey struct{}

// requestMetaFromContext returns the peer metadata injected by
// authMiddleware, or the zero value for direct handler tests.
func requestMetaFromContext(ctx context.Context) requestMeta {
	if ctx == nil {
		return requestMeta{}
	}
	if meta, ok := ctx.Value(requestMetaContextKey{}).(requestMeta); ok {
		return meta
	}
	return requestMeta{}
}

// clipMeta bounds an untrusted header/value before it reaches the audit log.
func clipMeta(s string, maxRunes int) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

// recoverMiddleware turns any unexpected panic inside an MCP request handler
// into a JSON-RPC error instead of crashing the whole uniTerm process. The
// go-sdk dispatches JSON-RPC handlers on a dedicated goroutine outside
// net/http's built-in recovery, so panics here would otherwise be fatal.
func recoverMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (res mcp.Result, err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Writef("mcp: panic in %s: %v\n%s", method, r, debug.Stack())
				res = nil
				err = fmt.Errorf("internal error handling %s: %v", method, r)
			}
		}()
		return next(ctx, method, req)
	}
}

// authMiddleware rejects requests without a valid bearer token. Loopback
// binding alone is not trust: browser pages and local processes can reach
// 127.0.0.1 unauthenticated. Token resolution prefers Env.ResolveToken
// (file-backed, hot-reloaded); the in-memory map is the fallback. The
// resolved token name is stashed in the request context so tool handlers can
// label approvals/audit entries.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Validate browser origins on every method, including GET streams.
		// CLI clients and SSH forwarding normally send no Origin header.
		if !validRequestOrigin(r, s.allowedOrigins()...) {
			http.Error(w, "Forbidden: invalid Origin header", http.StatusForbidden)
			return
		}
		token := bearerToken(r)
		key := HashToken(token)
		var info TokenInfo
		if s.env.ResolveTokenInfo != nil {
			info = s.env.ResolveTokenInfo(key)
		} else if s.env.ResolveToken != nil {
			info.Name = s.env.ResolveToken(key)
		}
		if info.Name == "" {
			s.mu.Lock()
			entry, ok := s.tokens[key]
			s.mu.Unlock()
			if !ok {
				w.Header().Set("WWW-Authenticate", `Bearer realm="uniterm"`)
				http.Error(w, "invalid or missing token", http.StatusUnauthorized)
				return
			}
			info = entry
		}
		// Host allowlisting runs after authentication so unauthenticated
		// probes still get 401 (matching the previous SDK-only behaviour).
		if !validRequestHost(r, s.allowRemoteEnabled(), s.allowedHosts()) {
			http.Error(w, "Forbidden: invalid Host header", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), tokenNameContextKey{}, info.Name)
		ctx = context.WithValue(ctx, tokenScopeContextKey{}, info.Scope)
		ctx = context.WithValue(ctx, requestMetaContextKey{}, requestMeta{
			RemoteAddr: clipMeta(r.RemoteAddr, 128),
			UserAgent:  clipMeta(r.UserAgent(), 256),
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// allowedOrigins returns the configured extra Origin allowlist (nil when unset).
func (s *Server) allowedOrigins() []string {
	if s.env.AllowedOrigins == nil {
		return nil
	}
	return s.env.AllowedOrigins()
}

// allowRemoteEnabled reports whether the current listener opted into remote
// access (reads the field under the state mutex).
func (s *Server) allowRemoteEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.allowRemote
}

// allowedHosts returns the configured host allowlist (nil when unset).
func (s *Server) allowedHosts() []string {
	if s.env.AllowedHosts == nil {
		return nil
	}
	return s.env.AllowedHosts()
}

// validRequestOrigin accepts requests with no Origin header (CLI clients),
// same-origin browser requests, and origins explicitly listed in the optional
// allowlist (scheme + host exact match). Requests carrying multiple origins,
// credentials, a path/query or an unknown origin are rejected.
func validRequestOrigin(r *http.Request, allowedOrigins ...string) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 || origins[0] == "" {
		return false
	}
	origin, err := url.Parse(origins[0])
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return false
	}
	if origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if origin.Scheme == scheme && strings.EqualFold(origin.Host, r.Host) {
		return true
	}
	for _, entry := range allowedOrigins {
		if originMatchesAllowlist(origin, entry) {
			return true
		}
	}
	return false
}

// validRequestHost validates the Host header. Loopback names and IP literals
// are always accepted; hostnames require remote access enabled and, when an
// allowlist is configured, must match it (exact or "*.suffix"). An empty
// allowlist in remote mode keeps the previous permissive behaviour.
func validRequestHost(r *http.Request, allowRemote bool, allowed []string) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(host), "["), "]")
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return true
		}
		return allowRemote
	}
	if !allowRemote {
		return false
	}
	if len(allowed) == 0 {
		return true
	}
	for _, entry := range allowed {
		pattern := normalizeHostPattern(entry)
		if pattern == "" {
			continue
		}
		if pattern == host {
			return true
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := pattern[1:] // ".example.com"
			if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
				return true
			}
		}
	}
	return false
}

// normalizeHostPattern canonicalises one allowlist entry: trims whitespace,
// drops an accidental scheme/path/port, lowercases, and strips IPv6 brackets.
func normalizeHostPattern(entry string) string {
	e := strings.TrimSpace(entry)
	if e == "" {
		return ""
	}
	if strings.Contains(e, "://") {
		u, err := url.Parse(e)
		if err != nil {
			return ""
		}
		e = u.Host
	}
	if h, _, err := net.SplitHostPort(e); err == nil {
		e = h
	}
	e = strings.TrimSuffix(strings.TrimPrefix(e, "["), "]")
	e = strings.ToLower(strings.TrimSuffix(e, "."))
	return e
}

// tokenScopeFromContext returns the calling token's raw scope.
func tokenScopeFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	scope, _ := ctx.Value(tokenScopeContextKey{}).(string)
	return scope
}

// requireScope enforces the token scope at tool entry. need is "read" for
// read-only tools and "write" for anything that changes state. Unknown scopes
// fail closed.
func (s *Server) requireScope(ctx context.Context, need string) error {
	raw := tokenScopeFromContext(ctx)
	scope, ok := NormalizeTokenScope(raw)
	if !ok {
		return fmt.Errorf("token scope %q is not allowed", raw)
	}
	if scope == "" {
		return nil
	}
	if scope == TokenScopeRead && need == "read" {
		return nil
	}
	return fmt.Errorf("token scope %q does not allow this tool", scope)
}

// originMatchesAllowlist compares a parsed request Origin against one
// configured entry. Only scheme + host are significant; an entry must be a
// bare origin (no path/query/userinfo) — "*" wildcards are intentionally
// unsupported.
func originMatchesAllowlist(origin *url.URL, entry string) bool {
	entry = strings.TrimSpace(entry)
	if entry == "" || entry == "*" || strings.Contains(entry, "*") {
		return false
	}
	entry = strings.TrimSuffix(entry, "/")
	u, err := url.Parse(entry)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	return strings.EqualFold(origin.Scheme, u.Scheme) && strings.EqualFold(origin.Host, u.Host)
}

// bearerToken extracts the Authorization: Bearer value.
func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	auth := r.Header.Get("Authorization")
	if len(auth) > len(prefix) && (auth[:len(prefix)] == prefix || auth[:len(prefix)] == "bearer ") {
		return auth[len(prefix):]
	}
	return ""
}

// GenerateToken mints a new random 32-byte hex token and returns it together
// with its stored hash key.
func GenerateToken() (token, hashKey string) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	token = hex.EncodeToString(buf)
	hash := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(hash[:])
}

// HashToken derives the storage key for a plaintext token.
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// TokenEntry is one persisted token record (hash only — the plaintext is
// shown once and then forgotten).
type TokenEntry struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}
