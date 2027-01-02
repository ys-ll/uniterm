package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// MCP server wiring: settings persistence (mcp.json), token management, the
// approval bridge (Wails events ↔ dialog component), audit logging, and the
// Env glue between backend/mcp and the session/connection stores.

// MCPTokenRecord is one persisted token (hash only).
type MCPTokenRecord struct {
	Name  string `json:"name"`
	Hash  string `json:"hash"`
	Scope string `json:"scope,omitempty"`
}

// MCPTokenView is the safe token listing returned to the settings UI.
type MCPTokenView struct {
	Name  string `json:"name"`
	Scope string `json:"scope,omitempty"`
}

// MCPTokensFile is the on-disk shape of mcp.json.
type MCPTokensFile struct {
	Tokens []MCPTokenRecord `json:"tokens"`
}

// MCPStatus reports runtime state to the frontend.
type MCPStatus struct {
	Running     bool   `json:"running"`
	Port        int    `json:"port"`
	BindHost    string `json:"bindHost,omitempty"`
	AllowRemote bool   `json:"allowRemote"`
	LastError   string `json:"lastError,omitempty"`
}

const mcpTokensFileName = "mcp.json"
const mcpAuditFileName = "mcp-audit.log"

func (a *App) mcpTokensPath() string {
	return filepath.Join(a.dataDir, mcpTokensFileName)
}

// mcpServer is lazily created once stores are ready.
func (a *App) ensureMCPServer() *mcp.Server {
	a.mcpOnce.Do(func() {
		env := mcp.Env{
			Sessions:         a.mcpSessionExec,
			Commands:         a.mcpCommandOwner,
			ListSessions:     a.mcpListSessions,
			ListConnections:  a.mcpListConnections,
			ListIdentities:   a.mcpListIdentities,
			CreateConnection: a.mcpCreateConnection,
			Connect:          a.mcpConnect,
			ConnectTemporary: a.mcpConnectTemporary,
			OpenTerminal:     a.mcpOpenTerminal,
			Approve:          a.mcpApprove,
			ApprovalScope:    a.mcpApprovalScope,
			Audit:            a.mcpAudit,
			Policy:           a.mcpPolicy,
			ResolveToken:     a.mcpResolveToken,
			ResolveTokenInfo: a.mcpResolveTokenInfo,
			AllowedHosts:     a.mcpAllowedHosts,
			AllowedOrigins:   a.mcpAllowedOrigins,
			FileSession:      a.mcpFileSession,
			Foreground:       a,
			ExecMode:         a.mcpExecMode,
			Capture:                a.CaptureScreen,
			SendKey:                a.SendKey,
			Collect:                a.StartForegroundCapture,
			OnSessionControl:       a.mcpOnSessionControl,
			CancelSessionApprovals: a.mcpCancelSessionApprovals,
		}
		a.mcpServer = mcp.NewServer(env)
	})
	return a.mcpServer
}

// StartMCP brings the MCP endpoint up per local state and installs the
// active token set. Called from initStores (auto-start) and from
// SaveLocalState when the user toggles the switch.
func (a *App) StartMCP() error {
	// Server mode: the MCP endpoint binds a worker's loopback port, which is
	// unreachable from outside the container (and collides across tenants).
	// The feature is disabled entirely; the settings entry is hidden too.
	if serverMode {
		return nil
	}
	if a.localStateStore == nil {
		return fmt.Errorf("local state store not initialized")
	}
	srv := a.ensureMCPServer()
	state, err := a.localStateStore.Load()
	if err != nil {
		return err
	}
	cfg := state.MCP
	limit := 0
	if cfg != nil {
		limit = cfg.MaxConcurrentCommands
	}
	session.SetMCPMaxConcurrentCommands(limit)
	a.jobRegistry().SetMaxConcurrent(limit)
	if cfg == nil || !cfg.Enabled {
		srv.Stop()
		return nil
	}
	srv.SetTokens(a.mcpLoadTokens())
	port := mcp.DefaultPort
	if cfg.Port > 0 {
		port = cfg.Port
	}
	return srv.Start(port, cfg.AllowRemote)
}

// EnsureMCPRunning starts the MCP endpoint immediately using the persisted
// port/allowRemote/tokens even if auto-start (cfg.Enabled) is currently false.
// Used by explicit CLI (--start-mcp) and deep-link (uniterm://mcp/start) launches.
func (a *App) EnsureMCPRunning() error {
	if serverMode {
		return nil
	}
	if a.localStateStore == nil {
		return fmt.Errorf("local state store not initialized")
	}
	srv := a.ensureMCPServer()
	state, err := a.localStateStore.Load()
	if err != nil {
		return err
	}
	cfg := state.MCP
	limit := 0
	port := mcp.DefaultPort
	allowRemote := false
	if cfg != nil {
		limit = cfg.MaxConcurrentCommands
		if cfg.Port > 0 {
			port = cfg.Port
		}
		allowRemote = cfg.AllowRemote
	}
	session.SetMCPMaxConcurrentCommands(limit)
	a.jobRegistry().SetMaxConcurrent(limit)
	srv.SetTokens(a.mcpLoadTokens())
	return srv.Start(port, allowRemote)
}

// MCPStatus_ reports endpoint state to the settings UI.
func (a *App) GetMCPStatus() MCPStatus {
	if a.mcpServer == nil {
		return MCPStatus{}
	}
	return MCPStatus{
		Running:     a.mcpServer.Running(),
		Port:        a.mcpServer.Port(),
		BindHost:    a.mcpServer.BindHost(),
		AllowRemote: a.mcpServer.AllowRemote(),
		LastError:   a.mcpServer.LastError(),
	}
}

// GenerateMCPToken creates a new named full-access token, persists its hash,
// and returns the plaintext exactly once.
func (a *App) GenerateMCPToken(name string) (string, error) {
	return a.GenerateMCPTokenWithScope(name, "")
}

// GenerateMCPTokenWithScope creates a new named token limited to scope
// ("read" = read-only tools, empty/"full" = all tools). The plaintext is
// returned once; only the hash and scope are stored.
func (a *App) GenerateMCPTokenWithScope(name, scope string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("token name is required")
	}
	normalized, ok := mcp.NormalizeTokenScope(scope)
	if !ok {
		return "", fmt.Errorf("unknown token scope %q (want read or full)", scope)
	}
	token, hash := mcp.GenerateToken()
	if err := a.mcpSaveToken(MCPTokenRecord{Name: name, Hash: hash, Scope: normalized}); err != nil {
		return "", err
	}
	return token, nil
}

// RevokeMCPToken removes one token by name.
func (a *App) RevokeMCPToken(name string) error {
	data, err := a.mcpReadTokens()
	if err != nil {
		return err
	}
	kept := data.Tokens[:0]
	for _, t := range data.Tokens {
		if t.Name != name {
			kept = append(kept, t)
		}
	}
	data.Tokens = kept
	return a.mcpWriteTokens(data)
}

// ListMCPTokens returns token names and scopes (no hashes).
func (a *App) ListMCPTokens() ([]MCPTokenView, error) {
	data, err := a.mcpReadTokens()
	if err != nil {
		return nil, err
	}
	views := make([]MCPTokenView, 0, len(data.Tokens))
	for _, t := range data.Tokens {
		views = append(views, MCPTokenView{Name: t.Name, Scope: t.Scope})
	}
	return views, nil
}

func (a *App) mcpSaveToken(rec MCPTokenRecord) error {
	data, err := a.mcpReadTokens()
	if err != nil {
		return err
	}
	// Replace a token with the same name (regenerate = rotate).
	for i, t := range data.Tokens {
		if t.Name == rec.Name {
			data.Tokens[i] = rec
			return a.mcpWriteTokens(data)
		}
	}
	data.Tokens = append(data.Tokens, rec)
	return a.mcpWriteTokens(data)
}

func (a *App) mcpReadTokens() (MCPTokensFile, error) {
	data, err := os.ReadFile(a.mcpTokensPath())
	if err != nil {
		if os.IsNotExist(err) {
			return MCPTokensFile{Tokens: []MCPTokenRecord{}}, nil
		}
		return MCPTokensFile{}, err
	}
	var f MCPTokensFile
	if err := json.Unmarshal(data, &f); err != nil {
		return MCPTokensFile{}, err
	}
	if f.Tokens == nil {
		f.Tokens = []MCPTokenRecord{}
	}
	return f, nil
}

func (a *App) mcpWriteTokens(f MCPTokensFile) error {
	buf, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.dataDir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(a.mcpTokensPath(), buf, 0600); err != nil {
		return err
	}
	// Hot-reload the live server's token set.
	if a.mcpServer != nil {
		a.mcpServer.SetTokens(a.mcpLoadTokens())
	}
	return nil
}

// mcpLoadTokens maps the persisted records into the server's live map.
func (a *App) mcpLoadTokens() map[string]mcp.TokenInfo {
	data, err := a.mcpReadTokens()
	if err != nil {
		log.Writef("mcp: read tokens: %v", err)
		return map[string]mcp.TokenInfo{}
	}
	out := make(map[string]mcp.TokenInfo, len(data.Tokens))
	for _, t := range data.Tokens {
		out[t.Hash] = mcp.TokenInfo{Name: t.Name, Scope: t.Scope}
	}
	return out
}

// mcpResolveTokenInfo resolves a token hash to its name and scope, re-reading
// mcp.json when its mtime changed (tokens generated/revoked from the UI
// hot-reload; the file is also authoritative for external writers).
// The stat and the common-case lookup happen under a shared read lock; only a
// changed file or a missing file needs the write lock. A missing file clears
// the cache instead of dereferencing a nil FileInfo.
func (a *App) mcpResolveTokenInfo(hash string) mcp.TokenInfo {
	fi, statErr := os.Stat(a.mcpTokensPath())
	if statErr == nil {
		a.mcpTokenCacheMu.RLock()
		if fi.ModTime().Equal(a.mcpTokenCacheMtime) {
			info, ok := a.mcpTokenCache[hash]
			a.mcpTokenCacheMu.RUnlock()
			if ok {
				return info
			}
			return mcp.TokenInfo{}
		}
		a.mcpTokenCacheMu.RUnlock()
	}
	a.mcpTokenCacheMu.Lock()
	defer a.mcpTokenCacheMu.Unlock()
	if statErr != nil {
		a.mcpTokenCache = map[string]mcp.TokenInfo{}
		a.mcpTokenCacheMtime = time.Time{}
		return mcp.TokenInfo{}
	}
	// Re-check under the write lock: another goroutine may have reloaded the
	// file while we waited for the lock.
	if !fi.ModTime().Equal(a.mcpTokenCacheMtime) {
		a.mcpTokenCache = a.mcpLoadTokens()
		a.mcpTokenCacheMtime = fi.ModTime()
	}
	if info, ok := a.mcpTokenCache[hash]; ok {
		return info
	}
	return mcp.TokenInfo{}
}

// mcpResolveToken backs Env.ResolveToken (name-only legacy hook).
func (a *App) mcpResolveToken(hash string) string {
	return a.mcpResolveTokenInfo(hash).Name
}

// mcpAllowedHosts backs Env.AllowedHosts: inbound Host header allowlist for
// remote mode (read per request so settings save takes effect immediately).
func (a *App) mcpAllowedHosts() []string {
	return a.mcpSettings().AllowedHosts
}

// mcpAllowedOrigins backs Env.AllowedOrigins: extra browser origins accepted
// besides same-origin requests (read per request so settings apply at once).
func (a *App) mcpAllowedOrigins() []string {
	return a.mcpSettings().AllowedOrigins
}

// ── Env glue ─────────────────────────────────────────────────────

func (a *App) mcpSessionExec(sessionID string) (mcp.SSHExecutor, bool) {
	if a.sessionManager == nil {
		return nil, false
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return nil, false
	}
	ssh, ok := s.(*session.SSHSession)
	if !ok {
		return nil, false
	}
	return ssh, true
}

func (a *App) mcpCommandOwner(commandID string) (string, mcp.SSHExecutor, bool) {
	// Commands are registered globally in the session package; resolve by
	// scanning live SSH sessions (tens at most).
	if a.sessionManager == nil {
		return "", nil, false
	}
	for _, s := range a.sessionManager.List() {
		if exec, ok := a.mcpSessionExec(s.ID); ok {
			if _, _, _, state, _ := exec.MCPLatestOutput(commandID, 0, 1); state != "unknown" {
				return s.ID, exec, true
			}
		}
	}
	return "", nil, false
}

func (a *App) mcpListSessions() []mcp.SessionSummary {
	if a.sessionManager == nil {
		return []mcp.SessionSummary{}
	}
	out := make([]mcp.SessionSummary, 0)
	mode := a.mcpExecMode()
	for _, s := range a.sessionManager.List() {
		if !mcpTerminalAllowed(mode, s.Type) {
			continue
		}
		sum := mcp.SessionSummary{
			ID:     s.ID,
			Type:   s.Type,
			Title:  s.Title,
			Status: string(s.Status),
		}
		if cwd := session.GetSessionCwd(s.ID); cwd != "" {
			sum.Cwd = cwd
		}
		out = append(out, sum)
	}
	return out
}

// ── MCP file tools: companion file-transfer session ─────────────────────
//
// The MCP layer opens a companion SFTPSession or SCPSession per the
// connection's FileTransferProto, created on the first MCP file call and cached
// per SSH session. All transfer/list/read behavior (progress events into
// the task center, pause/cancel/retry, uid/gid resolution) is the sidebar's
// own. Its channels share the terminal's authenticated SSH transport, so
// interactive logins require no second authentication. Hosts whose SSH
// server provides no SFTP subsystem (common on embedded devices) work by
// setting the connection's file protocol to SCP.

// mcpTransferOutcome is what a completed transfer tells its MCP waiter.
type mcpTransferOutcome struct {
	status string // "done" | "error" | "cancelled"
	errMsg string
}

// mcpDispatchTransferEvent feeds "complete" transfer events to registered
// MCP waiters. Installed inside the global TransferEventSink; no-op overhead
// for transfers nobody waits on.
func (a *App) mcpDispatchTransferEvent(payload map[string]any) {
	if event, _ := payload["event"].(string); event != "complete" {
		return
	}
	taskID, _ := payload["taskId"].(string)
	if taskID == "" {
		return
	}
	a.mcpTransferMu.Lock()
	ch, ok := a.mcpTransferWaiters[taskID]
	if ok {
		delete(a.mcpTransferWaiters, taskID)
	}
	a.mcpTransferMu.Unlock()
	if !ok {
		return
	}
	out := mcpTransferOutcome{status: "done"}
	if status, _ := payload["status"].(string); status == "error" || status == "cancelled" {
		out.status = status
		out.errMsg, _ = payload["error"].(string)
	}
	select {
	case ch <- out:
	default:
	}
}

// mcpRunTransfer starts a transfer and synchronously waits for its
// completion event. The waiter is registered while holding mcpTransferMu so
// a transfer that completes between start() returning and registration is
// not missed (dispatch blocks on the same mutex). Error text comes from the
// completion event, so the AI sees why a transfer failed.
func (a *App) mcpRunTransfer(start func() (string, error), timeout time.Duration) error {
	a.mcpTransferMu.Lock()
	taskID, err := start()
	if err != nil {
		a.mcpTransferMu.Unlock()
		return err
	}
	ch := make(chan mcpTransferOutcome, 1)
	a.mcpTransferWaiters[taskID] = ch
	a.mcpTransferMu.Unlock()
	defer func() {
		a.mcpTransferMu.Lock()
		delete(a.mcpTransferWaiters, taskID)
		a.mcpTransferMu.Unlock()
	}()
	select {
	case out := <-ch:
		switch out.status {
		case "error":
			if out.errMsg != "" {
				return fmt.Errorf("transfer failed: %s", out.errMsg)
			}
			return fmt.Errorf("transfer failed")
		case "cancelled":
			return fmt.Errorf("transfer cancelled (task %s)", taskID)
		}
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("transfer did not finish within %s (task %s may still be running — see the transfer task center)", timeout, taskID)
	}
}

// mcpFileSession resolves an MCP file tool call to the SSH session's
// companion file-transfer session, creating it on first use.
func (a *App) mcpFileSession(sessionID string) (mcp.FileExecutor, error) {
	if a.sessionManager == nil {
		return nil, fmt.Errorf("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}
	ssh, ok := s.(*session.SSHSession)
	if !ok {
		return nil, fmt.Errorf("session %s is not an SSH session", sessionID)
	}
	fs, err := a.mcpEnsureFileSession(ssh)
	if err != nil {
		return nil, err
	}
	fts, ok := fs.(fileTransferSession)
	if !ok {
		return nil, fmt.Errorf("transfer session %s is not a file transfer backend", fs.ID())
	}
	return fileExecutorAdapter{app: a, fs: fts}, nil
}

// mcpEnsureFileSession returns the cached companion file session for the SSH
// session, or creates one. The companion is closed when the SSH session
// disconnects; a cached-but-dead companion is replaced on the next call.
func (a *App) mcpEnsureFileSession(ssh *session.SSHSession) (session.Session, error) {
	sshSID := ssh.ID()
	a.mcpFileMu.Lock()
	fileSID, ok := a.mcpFileSessions[sshSID]
	a.mcpFileMu.Unlock()
	if ok {
		if fs, ok := a.sessionManager.Get(fileSID); ok && fs.Status() == session.StatusConnected {
			return fs, nil
		}
		// Stale entry: tear the leftover down and recreate below.
		_ = a.sessionManager.Close(fileSID)
		a.mcpFileMu.Lock()
		delete(a.mcpFileSessions, sshSID)
		a.mcpFileMu.Unlock()
	}
	if ssh.Status() != session.StatusConnected {
		return nil, fmt.Errorf("ssh session %s is not connected", sshSID)
	}
	fs, err := a.mcpCreateFileSession(ssh)
	if err != nil {
		return nil, err
	}
	createdSID := fs.ID()
	a.mcpFileMu.Lock()
	a.mcpFileSessions[sshSID] = createdSID
	a.mcpFileMu.Unlock()
	// Follow the SSH session down so the companion never outlives its
	// terminal. Only the registered generation cleans up.
	closeCompanion := func(st session.SessionStatus) {
		if st != session.StatusDisconnected && st != session.StatusError {
			return
		}
		a.mcpFileMu.Lock()
		cur, ok := a.mcpFileSessions[sshSID]
		if ok && cur == createdSID {
			delete(a.mcpFileSessions, sshSID)
		} else {
			ok = false
		}
		a.mcpFileMu.Unlock()
		if ok {
			log.Writef("[mcp-file] ssh session %s gone; closing transfer session %s", sshSID, createdSID)
			_ = a.sessionManager.Close(createdSID)
		}
	}
	ssh.AddStatusListener(closeCompanion)
	// The source may have disconnected while the file channel was opening,
	// before its listener was registered.
	if st := ssh.Status(); st != session.StatusConnected {
		closeCompanion(st)
		return nil, fmt.Errorf("ssh session %s disconnected while opening file transfer", sshSID)
	}
	return fs, nil
}

// mcpCreateFileSession creates and connects the companion file-transfer
// session (SFTP or SCP per config.FileTransferProto) on the terminal's
// authenticated transport, including any jump hosts. Connect runs
// synchronously so MCP callers get the real failure reason.
func (a *App) mcpCreateFileSession(source *session.SSHSession) (session.Session, error) {
	config := source.ConnectionConfig()
	proto := "sftp"
	if config.FileTransferProto == "scp" {
		proto = "scp"
	}
	s, err := a.sessionManager.Create(proto, config)
	if err != nil {
		return nil, fmt.Errorf("transfer session (%s): %w", proto, err)
	}
	fail := func(err error) (session.Session, error) {
		_ = a.sessionManager.Close(s.ID())
		return nil, fmt.Errorf("%s transfer session connect failed: %w", proto, err)
	}
	if setter, ok := s.(interface{ SetLogIdentity(string, string) }); ok {
		setter.SetLogIdentity(config.Name, config.Host)
	}
	// Mirror CreateSession's concurrency limit for file-transfer sessions.
	n := config.SftpMaxConcurrency
	if n <= 0 {
		n = 5
	}
	if sftp, ok := s.(*session.SFTPSession); ok {
		sftp.SetMaxConcurrency(n)
	}
	if scp, ok := s.(*session.SCPSession); ok {
		scp.SetMaxConcurrency(n)
	}
	// Status events so the session's lifecycle stays observable (task
	// center transfers already flow through the global TransferEventSink).
	s.SetOnStatusChangeCallback(func(st session.SessionStatus) {
		a.emit("session:status", map[string]interface{}{
			"id":     s.ID(),
			"status": st,
		})
	})
	if err := s.(interface {
		ConnectSSH(*session.SSHSession) error
	}).ConnectSSH(source); err != nil {
		return fail(err)
	}
	log.Writef("[mcp-file] opened %s transfer session %s for ssh session %s", proto, s.ID(), source.ID())
	return s, nil
}

// mcpTransferTimeout bounds a single MCP upload/download wait. The transfer
// keeps running in the task center when the wait expires.
const mcpTransferTimeout = 10 * time.Minute

// fileExecutorAdapter exposes a companion file session as the mcp package's
// FileExecutor, converting types and adding the synchronous wait. fs is the
// same fileTransferSession contract the frontend Sftp* bindings dispatch
// through.
type fileExecutorAdapter struct {
	app *App
	fs  fileTransferSession
}

func (a fileExecutorAdapter) MCPListDir(remotePath string) ([]mcp.FileEntry, error) {
	res, err := a.fs.ListRemote(remotePath)
	if err != nil {
		return nil, err
	}
	files := res.Files
	// Dirs first, then name — mirrors the old MCP listing order.
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		return files[i].Name < files[j].Name
	})
	if len(files) > mcp.DefaultMCPDirEntries {
		files = files[:mcp.DefaultMCPDirEntries]
	}
	out := make([]mcp.FileEntry, 0, len(files))
	for _, f := range files {
		var mtime int64
		if t, err := time.Parse(time.RFC3339, f.ModTime); err == nil {
			mtime = t.UnixMilli()
		}
		out = append(out, mcp.FileEntry{
			Name:    f.Name,
			Size:    f.Size,
			IsDir:   f.IsDir,
			ModTime: mtime,
			Mode:    f.Mode,
		})
	}
	return out, nil
}

func (a fileExecutorAdapter) MCPWriteFile(localPath, remotePath string) (int64, error) {
	if err := a.app.mcpRunTransfer(func() (string, error) {
		return a.fs.Put(localPath, remotePath, false)
	}, mcpTransferTimeout); err != nil {
		return 0, err
	}
	return localFileSize(localPath)
}

func (a fileExecutorAdapter) MCPReadRemoteToFile(remotePath, localPath string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return 0, err
	}
	if err := a.app.mcpRunTransfer(func() (string, error) {
		return a.fs.Get(remotePath, localPath, false)
	}, mcpTransferTimeout); err != nil {
		return 0, err
	}
	return localFileSize(localPath)
}

func localFileSize(path string) (int64, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func (a *App) mcpListConnections() []mcp.ConnectionSummary {
	if a.connectionStore == nil {
		return []mcp.ConnectionSummary{}
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return []mcp.ConnectionSummary{}
	}
	out := make([]mcp.ConnectionSummary, 0, len(data.Connections))
	mode := a.mcpExecMode()
	for _, c := range data.Connections {
		if !mcpTerminalAllowed(mode, c.Type) {
			continue
		}
		out = append(out, mcp.ConnectionSummary{
			ID:         c.ID,
			Name:       c.Name,
			Type:       c.Type,
			Host:       c.Host,
			Port:       c.Port,
			User:       c.User,
			IdentityID: c.IdentityId,
		})
	}
	return out
}

func (a *App) mcpListIdentities() []mcp.IdentitySummary {
	if a.identityStore == nil {
		return []mcp.IdentitySummary{}
	}
	data, err := a.identityStore.Load()
	if err != nil {
		return []mcp.IdentitySummary{}
	}
	out := make([]mcp.IdentitySummary, 0, len(data.Identities))
	for _, id := range data.Identities {
		out = append(out, mcp.IdentitySummary{
			ID:       id.ID,
			Name:     id.Name,
			Username: id.Username,
			AuthType: id.AuthType,
		})
	}
	return out
}

// resolveMCPIdentity matches an identity reference by exact ID, exact name, or
// case-insensitive name without ever leaking secret fields in error messages.
func (a *App) resolveMCPIdentity(ref string) (session.Identity, error) {
	key := strings.TrimSpace(ref)
	if key == "" {
		return session.Identity{}, fmt.Errorf("empty identity reference")
	}
	if a.identityStore == nil {
		return session.Identity{}, fmt.Errorf("identity store not initialized")
	}
	data, err := a.identityStore.Load()
	if err != nil {
		return session.Identity{}, fmt.Errorf("load identity store: %w", err)
	}
	for _, id := range data.Identities {
		if id.ID == key {
			return id, nil
		}
	}
	for _, id := range data.Identities {
		if id.Name == key {
			return id, nil
		}
	}
	for _, id := range data.Identities {
		if strings.EqualFold(id.Name, key) {
			return id, nil
		}
	}
	return session.Identity{}, fmt.Errorf("identity %q not found (use list_identities)", key)
}

func (a *App) mcpCreateConnection(params mcp.CreateConnectionParams) (mcp.ConnectionSummary, error) {
	if a.connectionStore == nil {
		return mcp.ConnectionSummary{}, fmt.Errorf("connection store not initialized")
	}
	proto := strings.ToLower(strings.TrimSpace(params.Type))
	if proto != "local" && proto != "wsl" && !isSupportedDeepLinkConnType(proto) {
		return mcp.ConnectionSummary{}, fmt.Errorf("unsupported connection type %q", params.Type)
	}
	host := strings.TrimSpace(params.Host)
	port := params.Port
	if proto != "local" && proto != "wsl" {
		if !validConsoleHost(host) {
			return mcp.ConnectionSummary{}, fmt.Errorf("invalid host %q", host)
		}
		if port == 0 {
			port = defaultPortForProtocol(proto)
		}
		if port < 1 || port > 65535 {
			return mcp.ConnectionSummary{}, fmt.Errorf("invalid port %d", port)
		}
	}
	user := sanitizeDeepLinkField(params.User, 64)
	authType := "password"
	identityID := ""
	if ref := strings.TrimSpace(params.IdentityID); ref != "" {
		id, err := a.resolveMCPIdentity(ref)
		if err != nil {
			return mcp.ConnectionSummary{}, err
		}
		authType = "identity"
		identityID = id.ID
		if user == "" {
			user = id.Username
		}
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return mcp.ConnectionSummary{}, err
	}
	var groupIDPtr *string
	if gRef := strings.TrimSpace(params.GroupID); gRef != "" {
		for _, g := range data.Groups {
			if g.ID == gRef || g.Name == gRef || strings.EqualFold(g.Name, gRef) {
				id := g.ID
				groupIDPtr = &id
				break
			}
		}
		if groupIDPtr == nil {
			return mcp.ConnectionSummary{}, fmt.Errorf("group %q not found", gRef)
		}
	}
	name := sanitizeConsoleName(params.Name)
	if name == "" {
		if host != "" {
			name = host
		} else {
			name = proto
		}
	}
	cfg := session.ConnectionConfig{
		ID:         uuid.NewString(),
		Name:       name,
		Type:       proto,
		Host:       host,
		Port:       port,
		User:       user,
		AuthType:   authType,
		IdentityId: identityID,
		GroupId:    groupIDPtr,
		ShellPath:  strings.TrimSpace(params.ShellPath),
	}
	data.Connections = append(data.Connections, cfg)
	if err := a.connectionStore.Save(data); err != nil {
		return mcp.ConnectionSummary{}, err
	}
	a.emit("store:connections:changed", data)
	return mcp.ConnectionSummary{
		ID:         cfg.ID,
		Name:       cfg.Name,
		Type:       cfg.Type,
		Host:       cfg.Host,
		Port:       cfg.Port,
		User:       cfg.User,
		IdentityID: cfg.IdentityId,
	}, nil
}

func (a *App) mcpConnectTemporary(params mcp.TempConnectParams) (string, error) {
	proto := strings.ToLower(strings.TrimSpace(params.Type))
	if proto == "" {
		proto = "ssh"
	}
	mode := a.mcpExecMode()
	if !mcpTerminalAllowed(mode, proto) {
		return "", fmt.Errorf("terminal type %s is unavailable in this execution mode", proto)
	}
	host := strings.TrimSpace(params.Host)
	if !validConsoleHost(host) {
		return "", fmt.Errorf("invalid host %q", host)
	}
	port := params.Port
	if port == 0 {
		port = defaultPortForProtocol(proto)
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid port %d", port)
	}
	user := sanitizeDeepLinkField(params.User, 64)
	authType := "password"
	identityID := ""
	if ref := strings.TrimSpace(params.IdentityID); ref != "" {
		id, err := a.resolveMCPIdentity(ref)
		if err != nil {
			return "", err
		}
		authType = "identity"
		identityID = id.ID
		if user == "" {
			user = id.Username
		}
	}
	name := sanitizeConsoleName(params.Name)
	if name == "" {
		if strings.Contains(host, ":") {
			name = fmt.Sprintf("[%s]:%d", host, port)
		} else {
			name = fmt.Sprintf("%s:%d", host, port)
		}
	}
	config := session.ConnectionConfig{
		ID:         "mcp-temp-" + uuid.NewString(),
		Name:       name,
		Type:       proto,
		Host:       host,
		Port:       port,
		User:       user,
		AuthType:   authType,
		IdentityId: identityID,
	}
	return a.mcpStartTerminalSession(proto, config)
}

func mcpTerminalAllowed(mode, kind string) bool {
	if mode == mcp.ModeForeground {
		return mcp.IsTerminalType(kind)
	}
	return kind == "ssh"
}

func (a *App) mcpConnect(connectionID string) (string, error) {
	return a.mcpOpenTerminal(connectionID, "", "")
}

const (
	// Default PTY dimensions for MCP sessions started in the backend without a
	// mounted terminal view (background mode and silent foreground tabs).
	// Seeding these before CreateSession keeps the PTY and backend capture
	// emulator on identical column counts from byte 0 until the user opens the
	// tab and xterm sends SessionResize.
	mcpDefaultCols = 120
	mcpDefaultRows = 36
)

func (a *App) mcpOpenTerminal(connectionID, terminalType, shellPath string) (string, error) {
	var config session.ConnectionConfig
	if connectionID != "" {
		if a.connectionStore == nil {
			return "", fmt.Errorf("connection store not initialized")
		}
		data, err := a.connectionStore.Load()
		if err != nil {
			return "", err
		}
		found := false
		for _, c := range data.Connections {
			if c.ID == connectionID {
				config = c
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("connection %s not found", connectionID)
		}
		terminalType = config.Type
	} else {
		if terminalType != "local" && terminalType != "wsl" {
			return "", fmt.Errorf("an unsaved terminal must have type local or wsl")
		}
		config.Type = terminalType
		config.Name = terminalType
		config.ShellPath = shellPath
	}
	mode := a.mcpExecMode()
	if !mcpTerminalAllowed(mode, terminalType) {
		return "", fmt.Errorf("terminal type %s is unavailable in this execution mode", terminalType)
	}
	return a.mcpStartTerminalSession(terminalType, config)
}

func (a *App) mcpStartTerminalSession(terminalType string, config session.ConnectionConfig) (string, error) {
	mode := a.mcpExecMode()
	// Background SSH sessions and silent foreground tabs have no mounted xterm
	// yet, so start them in the backend at an explicit default PTY size.
	// Opening/focusing the tab later resizes the same session to fit the window.
	background := mode == mcp.ModeBackground
	focus := !background && a.mcpFocusNewTab()
	startInBackend := (background || !focus) && terminalType != "tcp"
	if startInBackend && (config.InitialCols <= 0 || config.InitialRows <= 0) {
		config.InitialCols = mcpDefaultCols
		config.InitialRows = mcpDefaultRows
	}
	info, err := a.CreateSession(terminalType, config)
	if err != nil {
		return "", err
	}
	if startInBackend {
		if err := a.SessionStart(info.ID, config); err != nil {
			_ = a.CloseSession(info.ID)
			return "", err
		}
	}
	a.emit("mcp:session-created", map[string]interface{}{
		"sessionId":  info.ID,
		"type":       terminalType,
		"name":       config.Name,
		"host":       config.Host,
		"config":     config,
		"background": background,
		"focus":      focus,
		"started":    startInBackend,
	})
	return info.ID, nil
}

// ── Approval bridge ──────────────────────────────────────────────

// mcpConnectionLabel resolves the approval request's raw target — a session
// ID for the exec/file tools, a connection-profile ID for the connect tool —
// into a human-readable "tab title · host" label for the approval dialog.
// Falls back to the raw ID when neither registry knows it.
func (a *App) mcpConnectionLabel(target string) string {
	if target == "" {
		return ""
	}
	// Session target: tab title plus the host recorded at creation.
	if a.sessionManager != nil {
		if s, ok := a.sessionManager.Get(target); ok {
			title := s.Title()
			label := title
			if li, ok := s.(interface{ LogIdentity() (name, host string) }); ok {
				if _, host := li.LogIdentity(); host != "" && host != title {
					label = title + " · " + host
				}
			}
			return label
		}
	}
	// Connection-profile target (connect tool): profile name + host:port.
	if a.connectionStore != nil {
		if data, err := a.connectionStore.Load(); err == nil {
			for _, c := range data.Connections {
				if c.ID == target {
					label := c.Name
					if c.Host != "" && c.Host != c.Name {
						label = c.Name + " · " + c.Host
					}
					return label
				}
			}
		}
	}
	return target
}

// mcpApprovalScope returns a stable key identifying the saved connection a
// session belongs to, so a remembered decision survives reconnecting to the
// same profile but never leaks to another host. Empty disables caching.
func (a *App) mcpApprovalScope(sessionID string) string {
	if sessionID == "" || a.sessionManager == nil {
		return ""
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return ""
	}
	// Saved profiles (SSH, local, WSL, telnet, ...) carry a stable config id
	// that survives reconnect and identifies the connection across session
	// types.
	if pi, ok := s.(interface{ ConnectionProfileID() string }); ok {
		if id := pi.ConnectionProfileID(); id != "" {
			return "cfg:" + id
		}
	}
	if ssh, ok := s.(*session.SSHSession); ok {
		if cfg := ssh.ConnectionConfig(); cfg.ID != "" {
			return "cfg:" + cfg.ID
		}
	}
	// Ad-hoc terminals have no stable profile id; scope to the live session
	// so a remembered decision never leaks to another terminal or host.
	return "sess:" + sessionID
}

// MCPApprovalPayload is the dialog model shared by the
// mcp:approval-request event and the GetPendingMCPApprovals snapshot.
// TimeoutMs tells the frontend the authoritative approval timeout so the
// countdown can be derived from CreatedAt instead of running its own clock.
type MCPApprovalPayload struct {
	ID         string              `json:"id"`
	Kind       string              `json:"kind"`
	Client     string              `json:"client"`
	Connection string              `json:"connection"`
	Command    string              `json:"command"`
	Target     *mcp.ApprovalTarget `json:"target,omitempty"`
	// Targets lists every target of a batch connect approval; the dialog
	// renders the list when it holds more than one entry.
	Targets   []mcp.ApprovalTarget `json:"targets,omitempty"`
	Purpose   string               `json:"purpose"`
	Risk      string               `json:"risk"`
	CreatedAt int64                `json:"createdAt"`
	TimeoutMs int64                `json:"timeoutMs"`
	Cacheable bool                 `json:"cacheable"`
}

// mcpApprove emits mcp:approval-request and blocks for the verdict via
// ResolveMCPApproval (frontend dialog) or the timeout.
func (a *App) mcpApprove(req mcp.ApprovalRequest) (bool, error) {
	ch := make(chan mcpApprovalVerdict, 1)
	payload := a.registerMCPApproval(req, ch)
	defer a.completeMCPApproval(req.ID)

	a.emit("mcp:approval-request", payload)

	// Surface via OS notification + window raise only when the window is not
	// already visible and focused; otherwise the in-app dialog is on screen.
	a.notifyMCPApproval(req)

	// No-window guard: if the frontend never answers (window closed), the
	// timeout below denies and completeMCPApproval dismisses any stale dialog.
	select {
	case verdict := <-ch:
		if !verdict.Approved {
			return false, fmt.Errorf("denied by user: %s", verdict.Reason)
		}
		return verdict.Always, nil
	case <-time.After(mcp.DefaultApprovalTimeout):
		return false, fmt.Errorf("approval timed out after %s (user unavailable)", mcp.DefaultApprovalTimeout)
	}
}

// registerMCPApproval stores a pending approval (channel, session scope and
// dialog payload) atomically under mcpApprovalsMu and returns the payload.
func (a *App) registerMCPApproval(req mcp.ApprovalRequest, ch chan mcpApprovalVerdict) MCPApprovalPayload {
	payload := MCPApprovalPayload{
		ID:         req.ID,
		Kind:       req.Kind,
		Client:     req.Client,
		Connection: a.mcpConnectionLabel(req.Connection),
		Command:    req.Command,
		Target:     req.Target,
		Targets:    req.Targets,
		Purpose:    req.Purpose,
		Risk:       req.Risk,
		CreatedAt:  req.CreatedAt,
		TimeoutMs:  int64(mcp.DefaultApprovalTimeout / time.Millisecond),
		Cacheable:  req.Cacheable,
	}
	a.mcpApprovalsMu.Lock()
	defer a.mcpApprovalsMu.Unlock()
	if a.mcpApprovals == nil {
		a.mcpApprovals = make(map[string]chan mcpApprovalVerdict)
	}
	if a.mcpApprovalSessions == nil {
		a.mcpApprovalSessions = make(map[string]string)
	}
	if a.mcpApprovalPayloads == nil {
		a.mcpApprovalPayloads = make(map[string]MCPApprovalPayload)
	}
	a.mcpApprovals[req.ID] = ch
	if req.Connection != "" {
		a.mcpApprovalSessions[req.ID] = req.Connection
	}
	a.mcpApprovalPayloads[req.ID] = payload
	return payload
}

// completeMCPApproval removes a finished/timed-out approval from the pending
// maps, releases any temporary topmost hold and notifies the frontend so the
// dialog closes even when the backend timeout fired first.
func (a *App) completeMCPApproval(id string) {
	a.releaseApprovalTopmost(id)
	a.mcpApprovalsMu.Lock()
	delete(a.mcpApprovalPayloads, id)
	a.mcpApprovalsMu.Unlock()
	a.emit("mcp:approval-cancelled", map[string]interface{}{"id": id})
}

// GetPendingMCPApprovals returns every approval still awaiting a decision.
// The frontend subscribes to mcp:approval-request during setup and also pulls
// this snapshot on startup, so requests emitted before mount are never lost.
func (a *App) GetPendingMCPApprovals() []MCPApprovalPayload {
	a.mcpApprovalsMu.Lock()
	defer a.mcpApprovalsMu.Unlock()
	out := make([]MCPApprovalPayload, 0, len(a.mcpApprovalPayloads))
	for _, p := range a.mcpApprovalPayloads {
		out = append(out, p)
	}
	return out
}

// mcpApprovalVerdict is the frontend's answer.
type mcpApprovalVerdict struct {
	Approved bool
	Always   bool
	Reason   string
}

// ResolveMCPApproval is the Wails binding the frontend calls when the user
// answers the approval dialog. always is only honored for cacheable requests
// (the mcp package re-checks both cacheability and risk before remembering).
func (a *App) ResolveMCPApproval(requestID string, approved bool, always bool, reason string) error {
	a.mcpApprovalsMu.Lock()
	ch, ok := a.mcpApprovals[requestID]
	a.mcpApprovalsMu.Unlock()
	if !ok {
		return fmt.Errorf("no pending approval %s", requestID)
	}
	select {
	case ch <- mcpApprovalVerdict{Approved: approved, Always: always, Reason: reason}:
	default:
	}
	return nil
}

// ── Audit ────────────────────────────────────────────────────────

var mcpAuditMu sync.Mutex

// mcpAuditMaxBytes caps one audit log file before it is rotated to a single
// ".1" backup, so long-lived installations do not grow the file unbounded.
const mcpAuditMaxBytes = 5 << 20

// rotateMCPAuditLog moves an oversized log to path+".1", replacing any older
// backup. Callers hold mcpAuditMu.
func rotateMCPAuditLog(path string) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() < mcpAuditMaxBytes {
		return
	}
	backup := path + ".1"
	_ = os.Remove(backup)
	_ = os.Rename(path, backup)
}

func (a *App) mcpAudit(entry mcp.AuditEntry) {
	if a.dataDir == "" {
		return
	}
	mcpAuditMu.Lock()
	defer mcpAuditMu.Unlock()
	path := filepath.Join(a.dataDir, mcpAuditFileName)
	rotateMCPAuditLog(path)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	buf, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_, _ = f.Write(append(buf, '\n'))
}

// ── Local-state-backed callbacks ─────────────────────────────────

func (a *App) mcpSettings() store.MCPSettings {
	if a.localStateStore == nil {
		return store.DefaultMCPSettings()
	}
	state, err := a.localStateStore.Load()
	if err != nil {
		return store.DefaultMCPSettings()
	}
	if state.MCP == nil {
		return store.DefaultMCPSettings()
	}
	return *state.MCP
}

func (a *App) mcpPolicy() mcp.Policy {
	// Unknown or empty stored values (older configs, hand-edited settings)
	// must not silently disable approvals: fall back to the default.
	switch p := mcp.Policy(a.mcpSettings().Policy); p {
	case mcp.PolicyConfirmAll, mcp.PolicyConfirmWrite, mcp.PolicyConfirmDangerous, mcp.PolicyBypass:
		return p
	default:
		return mcp.PolicyConfirmWrite
	}
}

// mcpExecMode returns the user-configured execution mode, defaulting to
// background. Read once per MCP server Start (which re-runs after every
// SaveLocalState) to pick the registered toolset.
func (a *App) mcpExecMode() string {
	if a.mcpSettings().ExecMode == mcp.ModeForeground {
		return mcp.ModeForeground
	}
	return mcp.ModeBackground
}

// mcpFocusNewTab reports whether newly created foreground MCP terminal tabs
// should steal focus from the user's active tab. Defaults to false.
func (a *App) mcpFocusNewTab() bool {
	return a.mcpSettings().FocusNewTab
}

// ── Approval notification strings ───────────────────────────────
// MCP approval notification strings per UI language, mirroring the
// trayLabels table in main.go: the Go side can't use the frontend's i18n
// bundles, so the strings live here keyed by the settings language code;
// unknown or "system" falls back to English. The per-platform notification
// implementations (app_darwin.go / app_linux.go / app_windows.go) share
// this table.

type mcpNotifyStrings struct {
	Title       string // notification title
	BodyExec    string // body: command execution request (%s = client label)
	BodyConnect string // body: new connection request (%s = client label)
}

var mcpNotifyLabels = map[string]mcpNotifyStrings{
	"en":    {"uniTerm · MCP approval request", "%s requests to run a command — confirm in uniTerm", "%s requests a new connection — confirm in uniTerm"},
	"zh-CN": {"uniTerm · MCP 审批请求", "%s 请求执行命令,请在 uniTerm 中确认", "%s 请求建立新连接,请在 uniTerm 中确认"},
	"zh-TW": {"uniTerm · MCP 審批請求", "%s 請求執行命令,請在 uniTerm 中確認", "%s 請求建立新連線,請在 uniTerm 中確認"},
	"ja":    {"uniTerm · MCP承認リクエスト", "%s がコマンド実行を要求しています。uniTerm で確認してください", "%s が新しい接続を要求しています。uniTerm で確認してください"},
	"ko":    {"uniTerm · MCP 승인 요청", "%s이(가) 명령 실행을 요청했습니다. uniTerm에서 확인해 주세요", "%s이(가) 새 연결을 요청했습니다. uniTerm에서 확인해 주세요"},
	"de":    {"uniTerm · MCP-Freigabe-Anfrage", "%s möchte einen Befehl ausführen — in uniTerm bestätigen", "%s möchte eine neue Verbindung öffnen — in uniTerm bestätigen"},
	"es":    {"uniTerm · Solicitud de aprobación MCP", "%s solicita ejecutar un comando; confírmalo en uniTerm", "%s solicita una nueva conexión; confírmalo en uniTerm"},
	"fr":    {"uniTerm · Demande d'approbation MCP", "%s demande à exécuter une commande — à confirmer dans uniTerm", "%s demande une nouvelle connexion — à confirmer dans uniTerm"},
	"ru":    {"uniTerm · запрос на одобрение MCP", "%s запрашивает выполнение команды — подтвердите в uniTerm", "%s запрашивает новое подключение — подтвердите в uniTerm"},
	"pt":    {"uniTerm · Solicitação de aprovação MCP", "%s solicita executar um comando — confirme no uniTerm", "%s solicita uma nova conexão — confirme no uniTerm"},
	"vi":    {"uniTerm · Yêu cầu phê duyệt MCP", "%s yêu cầu chạy lệnh — xác nhận trong uniTerm", "%s yêu cầu kết nối mới — xác nhận trong uniTerm"},
	"tr":    {"uniTerm · MCP onay isteği", "%s bir komut çalıştırmak istiyor — uniTerm'de onaylayın", "%s yeni bir bağlantı açmak istiyor — uniTerm'de onaylayın"},
}

// mcpNotifyStringsFor returns the string set for lang, English fallback.
func mcpNotifyStringsFor(lang string) mcpNotifyStrings {
	if s, ok := mcpNotifyLabels[lang]; ok {
		return s
	}
	return mcpNotifyLabels["en"]
}

// mcpNotifyBody renders the notification body: inline command preview for
// short commands, truncated preview for long ones, the connect template when
// no command is involved.
func mcpNotifyBody(s mcpNotifyStrings, client, command string) string {
	switch {
	case command == "":
		return fmt.Sprintf(s.BodyConnect, client)
	case len(command) <= 60:
		return fmt.Sprintf("%s: %s", client, command)
	default:
		return fmt.Sprintf("%s: %s…", client, command[:57])
	}
}

// mcpNotifyLanguage resolves the UI language for notifications. Load errors
// and the "system" sentinel fall back to English (same as the tray menu).
func (a *App) mcpNotifyLanguage() string {
	if a.settingsStore == nil {
		return "en"
	}
	settings, err := a.settingsStore.Load()
	if err != nil {
		return "en"
	}
	return settings.Language
}

// ── Approval notification (all platforms) ───────────────────────

// notifyMCPApproval surfaces a pending MCP approval through the Wails
// notifications service when the window is unfocused, and brings the window
// forward (Focus/Show → Dock bounce on macOS, taskbar attention elsewhere).
// Platform backends live inside the service: UNUserNotificationCenter on
// macOS, wintoast on Windows, D-Bus org.freedesktop.Notifications on Linux
// (requires a running notification daemon). Strings come from
// mcpNotifyLabels above.
// shouldSurfaceApprovalOSNotification reports whether an approval needs an
// OS toast + window raise. A window that is already visible and focused shows
// the in-app dialog directly; raising or toasting on top of it only creates a
// duplicate alert that cannot be retracted on Windows.
func shouldSurfaceApprovalOSNotification(windowPresent, focused, minimised bool) bool {
	return !windowPresent || minimised || !focused
}

func (a *App) notifyMCPApproval(req mcp.ApprovalRequest) {
	w := a.win()
	if w != nil && !shouldSurfaceApprovalOSNotification(true, w.IsFocused(), w.IsMinimised()) {
		return
	}
	if a.notifier == nil {
		log.Writef("mcp: notification skipped: notifications service unavailable")
	} else {
		strs := mcpNotifyStringsFor(a.mcpNotifyLanguage())
		body := mcpNotifyBody(strs, req.Client, req.Command)
		// First line: which tab/host the request targets (session title ·
		// host for exec/file tools, connection name · host for connect).
		if target := a.mcpConnectionLabel(req.Connection); target != "" {
			body = target + "\n" + body
		}
		// First-run authorization (macOS only; always granted on the other
		// platforms). Safe to call on every request.
		if ok, err := a.notifier.CheckNotificationAuthorization(); err == nil && !ok {
			if _, err := a.notifier.RequestNotificationAuthorization(); err != nil {
				log.Writef("mcp: notification authorization failed: %v", err)
			}
		}
		if err := a.notifier.SendNotification(notifications.NotificationOptions{
			ID:    "mcp-approval",
			Title: strs.Title,
			Body:  body,
		}); err != nil {
			log.Writef("mcp: notification failed: %v", err)
		}
	}

	// Bring the window forward so the approval dialog is directly in front
	// of the user. Restore focus handling order: unminimise, show, then
	// optionally hold temporary topmost while any approval is still pending.
	a.raiseWindowForApproval(a.mcpSettings().IsFocusOnApproval())
}

// releaseMCPApproval removes id from pending and reports whether a temporary
// topmost hold taken for approvals should be released now.
func releaseMCPApproval(pending map[string]chan mcpApprovalVerdict, id string, topmostHeld bool) bool {
	delete(pending, id)
	return topmostHeld && len(pending) == 0
}

func (a *App) raiseWindowForApproval(topmost bool) {
	w := a.win()
	if w == nil {
		return
	}
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Show()
	if topmost {
		// Keep topmost flag and OS toggle under the same mutex as
		// releaseApprovalTopmost so a finishing sibling approval cannot turn
		// topmost off after a new request just enabled it.
		a.mcpApprovalsMu.Lock()
		w.SetAlwaysOnTop(true)
		a.mcpTopmostHeld = true
		a.mcpApprovalsMu.Unlock()
	}
	w.Focus()
	// Windows foreground lock can swallow Focus() from a background process;
	// reinforce with SetForegroundWindow + BringWindowToTop (no-op elsewhere).
	a.bringMainWindowToFront()
}

func (a *App) releaseApprovalTopmost(id string) {
	a.mcpApprovalsMu.Lock()
	defer a.mcpApprovalsMu.Unlock()
	delete(a.mcpApprovalSessions, id)
	if releaseMCPApproval(a.mcpApprovals, id, a.mcpTopmostHeld) {
		a.mcpTopmostHeld = false
		if w := a.win(); w != nil {
			w.SetAlwaysOnTop(false)
		}
	}
}

// mcpOnSessionControl forwards session-level agent attachment / takeover
// changes to the frontend so the terminal tab can render the live banner.
func (a *App) mcpOnSessionControl(state mcp.SessionControlState) {
	a.emit("mcp:session-control", state)
}

// mcpCancelSessionApprovals immediately denies any open approval dialogs for
// sessionID (e.g. when the user clicks Takeover) and tells the frontend to
// dismiss the dialog.
func (a *App) mcpCancelSessionApprovals(sessionID, reason string) {
	if sessionID == "" {
		return
	}
	type pending struct {
		id string
		ch chan mcpApprovalVerdict
	}
	var toCancel []pending
	a.mcpApprovalsMu.Lock()
	for id, sid := range a.mcpApprovalSessions {
		if sid == sessionID {
			if ch, ok := a.mcpApprovals[id]; ok {
				toCancel = append(toCancel, pending{id: id, ch: ch})
			}
		}
	}
	a.mcpApprovalsMu.Unlock()

	for _, p := range toCancel {
		select {
		case p.ch <- mcpApprovalVerdict{Approved: false, Reason: reason}:
		default:
		}
		a.emit("mcp:approval-cancelled", map[string]interface{}{
			"id":        p.id,
			"sessionId": sessionID,
			"reason":    reason,
		})
	}
}

// GetMCPSessionControls returns the current external MCP agent attachment
// states across all live sessions.
func (a *App) GetMCPSessionControls() []mcp.SessionControlState {
	if a.mcpServer == nil {
		return []mcp.SessionControlState{}
	}
	return a.mcpServer.ListSessionControls()
}

// SetMCPSessionAccess lets the user switch a session's MCP access level
// between "none" (user-only), "read" (read-only view), and "write" (read+write).
func (a *App) SetMCPSessionAccess(sessionID, mode string) (mcp.SessionControlState, error) {
	srv := a.ensureMCPServer()
	return srv.SetSessionAccess(sessionID, mode, "")
}

// TakeoverMCPSession immediately returns exclusive control of sessionID to the
// user: revokes external agent access, bumps the control epoch, cancels any
// pending approval dialogs for that session, and detaches any running
// foreground job watcher.
func (a *App) TakeoverMCPSession(sessionID string) mcp.SessionControlState {
	srv := a.ensureMCPServer()
	a.jobRegistry().UserInput(sessionID)
	return srv.TakeoverSession(sessionID)
}

// Unified async-job bridge: implements mcp.ForegroundJobs over the app's live
// session manager and the MCP foreground job registry. Background (non-PTY SSH
// exec) stays on the existing session.mcpExec path; this bridge owns the
// foreground live-PTY tap.

// tapSource is the additive-observer surface baseSession provides; the generic
// Session interface only exposes the single-slot setters.
type tapSource interface {
	AddDataTap(cb func([]byte)) func()
	AddStatusTap(cb func(session.SessionStatus)) func()
}

// ptyAdapter turns a generic session.Session into the narrow mcp.Pty
// surface. Data taps are additive (AddDataTap) so the frontend's own stream
// subscription is never replaced.
type ptyAdapter struct {
	s    session.Session
	taps tapSource
}

func (p ptyAdapter) Write(data []byte) error {
	if w, ok := p.s.(*session.WinRMSession); ok && len(data) > 1 && data[len(data)-1] == 10 {
		return w.WriteForegroundLine(string(data[:len(data)-1]))
	}
	return p.s.Write(data)
}

func (p ptyAdapter) OnData(cb func([]byte)) func() {
	if p.taps != nil {
		return p.taps.AddDataTap(cb)
	}
	return func() {}
}

func (p ptyAdapter) OnStatusChange(cb func(string)) func() {
	if p.taps == nil {
		return func() {}
	}
	return p.taps.AddStatusTap(func(st session.SessionStatus) {
		cb(string(st))
	})
}

func (p ptyAdapter) Alive() bool { return p.s.Status() == session.StatusConnected }

// RemoteDistro forwards the SSH banner classification for network CLI jobs.
func (p ptyAdapter) RemoteDistro() string {
	if remote, ok := p.s.(interface{ RemoteDistro() string }); ok {
		return remote.RemoteDistro()
	}
	return ""
}

func (p ptyAdapter) ForegroundShell() string {
	if _, ok := p.s.(*session.WinRMSession); ok {
		return "winrm-powershell"
	}
	if shell, ok := p.s.(interface{ ForegroundShell() string }); ok {
		return shell.ForegroundShell()
	}
	return ""
}

// ExecFilterEncoding forwards the session's legacy-charset hint (MSYS bash
// piped native output — see session.LocalSession.ExecFilterEncoding) so the
// job wrapper can re-encode it. The adapter wraps the session, so without
// this forwarding the registry's interface probe fails and every job falls
// back to the unfiltered wrapper.
func (p ptyAdapter) ExecFilterEncoding() string {
	if fe, ok := p.s.(interface{ ExecFilterEncoding() string }); ok {
		return fe.ExecFilterEncoding()
	}
	return ""
}

// newlineFor returns the Enter bytes the shell expects. Windows OpenSSH and
// PowerShell need CR; POSIX shells accept LF (the frontend mirrors this).
func newlineFor(s session.Session) string {
	if runtime.GOOS == "windows" && (s.Type() == "local" || s.Type() == "wsl") {
		return "\r"
	}
	if ssh, ok := s.(*session.SSHSession); ok && ssh.RemoteOS() == "windows-openssh" {
		return "\r"
	}
	return "\n"
}

func (a *App) jobRegistry() *mcp.Registry {
	a.jobOnce.Do(func() {
		a.jobs = mcp.NewRegistry()
	})
	return a.jobs
}

// screenCols/screenRows is the fallback emulator grid size for sessions that
// do not report a PTY size. PTY-based sessions must size the grid from the
// live PTY instead (sessionScreenSize): ConPTY and remote PTY streams rely on
// the terminal's auto-wrap at the real width — PowerShell's paste echo is
// repainted as flowing text with no CRLF between wrapped rows — so a grid
// wider than the PTY lays the same stream out on different rows, absolute
// cursor addressing lands on the wrong lines, and the watermark emitter skips
// repainted rows. The AI then receives merged fragments (or nothing) for
// everything painted above the cursor.
const (
	screenCols = 200
	screenRows = 60
)

// sessionScreenSize returns the emulator grid size for foreground jobs and
// captures: the session's live PTY size when it reports one, the generous
// fallback constants otherwise.
func sessionScreenSize(s session.Session) (int, int) {
	if sized, ok := s.(interface{ GetPendingSize() (cols, rows int) }); ok {
		if cols, rows := sized.GetPendingSize(); cols > 0 && rows > 0 {
			return cols, rows
		}
	}
	return screenCols, screenRows
}

// StartForeground implements mcp.ForegroundJobs and is the single execution
// entry for the live-terminal path: the MCP server's foreground toolset and
// the built-in AI panel's execute path both come through here, so MCP foreground job's
// per-session busy lock applies to both consumers equally.
func (a *App) StartForeground(sessionID, command string, hardLimitMs int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", errors.New("session not found: " + sessionID)
	}
	pty := ptyAdapter{s: s}
	if taps, ok := s.(tapSource); ok {
		pty.taps = taps
	}
	cols, rows := sessionScreenSize(s)
	// Seed the job emulator with the prompt line from the session's long-lived
	// capture emulator: the shell painted it before the job started, so the
	// PTY stream only resends incremental input-line repaints and the first
	// returned line would otherwise begin mid-row (unpainted prompt column).
	var seed mcp.ScreenSeed
	if cap := a.sessionCaptureFor(s); cap != nil {
		cap.mu.Lock()
		seed = cap.screen.PromptSeed()
		if seed.Line == "" {
			// The capture missed the prompt (e.g. recreated after a resize on
			// a remote that never repaints — SSH reflows far-side only). Fall
			// back to the row carried across the resize; flow-style streams
			// continue right after the seeded prompt on the fresh grid.
			seed = cap.carriedSeed
			seed.Y = 0
		}
		cap.mu.Unlock()
	}
	job, err := a.jobRegistry().StartWithScreen(
		pty, sessionID, command, newlineFor(s),
		time.Duration(hardLimitMs)*time.Millisecond,
		mcp.DefaultMaxOutput,
		cols, rows, seed,
	)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// PollForeground implements mcp.ForegroundJobs.
func (a *App) PollForeground(jobID string, offset, max int) (stdout, stderr []byte, exitCode int, state string, err error) {
	job, ok := a.jobRegistry().Lookup(jobID)
	if !ok {
		return nil, nil, -1, "unknown", mcp.ErrUnknownJob
	}
	out, errOut, code, st, jerr := job.Snapshot()
	if offset < 0 {
		offset = 0
	}
	if offset > len(out) {
		offset = len(out)
	}
	out = out[offset:]
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out, errOut, code, st, jerr
}

// StartForegroundCapture passively collects terminal output using the same
// job engine and completion rules as foreground command execution.
func (a *App) StartForegroundCapture(sessionID string, hardLimitMs int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", fmt.Errorf("session not found: %s", sessionID)
	}
	if job, ok := a.jobRegistry().Collect(sessionID, time.Duration(hardLimitMs)*time.Millisecond); ok {
		return job.ID, nil
	}
	p := ptyAdapter{s: s}
	if taps, ok := s.(tapSource); ok {
		p.taps = taps
	}
	cols, rows := sessionScreenSize(s)
	job, err := a.jobRegistry().ObserveWithScreen(p, sessionID,
		time.Duration(hardLimitMs)*time.Millisecond,
		cols, rows)
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// InterruptForeground implements mcp.ForegroundJobs.
func (a *App) InterruptForeground(jobID, _ string) error {
	return a.jobRegistry().Interrupt(jobID)
}

// screenCols/screenRows live above StartForeground; the capture emulator
// shares the same grid constants.

// sessionCapture is one session's screen emulator, attached before connecting
// so the first capture includes output already displayed by the terminal.
// Its additive taps are unsubscribed when the session disconnects.
type sessionCapture struct {
	mu        sync.Mutex
	screen    *mcp.Screen
	dataOff   func()
	statusOff func()
	// carriedSeed holds the prompt-row snapshot taken when a resize replaced
	// this capture. Remotes that don't repaint after a resize (SSH) leave the
	// fresh emulator blank, so foreground jobs fall back to this seed.
	carriedSeed mcp.ScreenSeed
}

// CaptureScreen snapshots a live session's terminal screen — what the user
// currently sees, redraw-resolved. Serves the MCP uniterm_capture tool and
// the built-in panel's collect-output fallback.
func (a *App) CaptureScreen(sessionID string, tailLines int) (string, error) {
	if a.sessionManager == nil {
		return "", errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return "", fmt.Errorf("session not found: %s", sessionID)
	}
	cap := a.sessionCaptureFor(s)
	cap.mu.Lock()
	defer cap.mu.Unlock()
	if tailLines <= 0 {
		tailLines = 200
	}
	return cap.screen.Tail(tailLines), nil
}

// sessionCaptureFor lazily creates the emulator+tap pair for a session.
func (a *App) sessionCaptureFor(s session.Session) *sessionCapture {
	a.captureMu.Lock()
	defer a.captureMu.Unlock()
	if a.captures == nil {
		a.captures = make(map[string]*sessionCapture)
	}
	if c, ok := a.captures[s.ID()]; ok {
		return c
	}
	cols, rows := sessionScreenSize(s)
	screen := mcp.NewScreen(cols, rows)
	c := &sessionCapture{screen: screen}
	if taps, ok := s.(tapSource); ok {
		c.dataOff = taps.AddDataTap(func(b []byte) {
			c.mu.Lock()
			screen.Feed(b)
			c.mu.Unlock()
		})
		// Detach asynchronously: the untap helpers take the session mutex,
		// which the tap callback itself may be running under.
		c.statusOff = taps.AddStatusTap(func(st session.SessionStatus) {
			if st == session.StatusDisconnected || st == session.StatusError {
				go a.removeCapture(s.ID())
			}
		})
	}
	a.captures[s.ID()] = c
	return c
}

// removeCapture drops a session's capture emulator and unsubscribes its taps.
func (a *App) removeCapture(id string) {
	a.captureMu.Lock()
	c, ok := a.captures[id]
	delete(a.captures, id)
	a.captureMu.Unlock()
	if ok {
		if c.dataOff != nil {
			c.dataOff()
		}
		if c.statusOff != nil {
			c.statusOff()
		}
	}
}

// SendKey types text or a control key into a live session's terminal — the
// backend twin of the built-in panel's send_terminal_key, shared by the MCP
// uniterm_send_key tool. control is "ctrl_c" | "ctrl_d" | "enter"; with text,
// sendEnter appends the shell newline.
func (a *App) SendKey(sessionID, text, control string, sendEnter bool) error {
	if a.sessionManager == nil {
		return errors.New("session manager not initialized")
	}
	s, ok := a.sessionManager.Get(sessionID)
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	var data string
	switch control {
	case "ctrl_c":
		// Built-in AI and MCP send-key calls share this path. Sending ETX
		// alone cannot finish jobs on CLIs without a shell completion marker.
		return a.jobRegistry().InterruptSession(sessionID, func() error {
			return s.Write([]byte{3})
		})
	case "ctrl_d":
		data = "\x04"
	case "enter":
		data = newlineFor(s)
	case "":
		if text == "" {
			return errors.New("either text or control is required")
		}
		data = text
		if sendEnter {
			data += newlineFor(s)
		}
	default:
		return fmt.Errorf("unknown control %q (want ctrl_c|ctrl_d|enter)", control)
	}
	return s.Write([]byte(data))
}
