package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	backendCopilot "github.com/ys-ll/uniterm/backend/ai/copilot"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/ai/mcpclient"
	"github.com/ys-ll/uniterm/backend/ai/siwc"
	"github.com/ys-ll/uniterm/backend/container"
	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/backend/firewall"
	"github.com/ys-ll/uniterm/backend/importer"
	"github.com/ys-ll/uniterm/backend/k8s"
	"github.com/ys-ll/uniterm/backend/kdf"
	"github.com/ys-ll/uniterm/backend/localsrv"
	"github.com/ys-ll/uniterm/backend/log"
	"github.com/ys-ll/uniterm/backend/netscan"
	"github.com/ys-ll/uniterm/backend/packetcap"
	"github.com/ys-ll/uniterm/backend/platform"
	"github.com/ys-ll/uniterm/backend/serverpolicy"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/backend/sync"
	"github.com/ys-ll/uniterm/backend/update"
	"github.com/ys-ll/uniterm/backend/utils"
	"github.com/ys-ll/uniterm/backend/webproxy"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	stdsync "sync"
	"sync/atomic"
	"time"
)

type App struct {
	ctx              context.Context
	app              *application.App
	window           *application.WebviewWindow
	tray             *application.SystemTray
	trayLang         string                             // resolved UI language the tray menu was last built with
	notifier         *notifications.NotificationService // system notifications (MCP approval prompts)
	sessionManager   *session.SessionManager
	k8sManager       *k8s.Manager
	netscanManager   *netscan.Manager
	packetcapManager *packetcap.Manager
	firewallManager  *firewall.Manager
	localsrvManager  *localsrv.Manager
	containerManager *container.Manager
	webProxies       *webproxy.Manager
	// quitting marks that the full shutdown sequence (App.shutdown) has begun.
	// Set by shutdown(); the native-close hook (main.go) reads it to let
	// already-quitting closes pass through to the default close handler.
	quitting    atomic.Bool
	uiReady     atomic.Bool
	closeToTray atomic.Bool
	// Launch / deep-link state (issue #1571, #1831).
	startHidden        bool
	forceStartMCP      bool
	standaloneInstance bool
	exitWhenDone       bool
	deepLinkMu         stdsync.Mutex
	deepLinkReady      bool
	pendingDeepLinks   []DeepLinkAction
	// launchEcho holds the launch URLs parsed from argv during cold start.
	// Windows/Linux deliver a single URL argument both in os.Args and (via
	// Wails) as an ApplicationLaunchedWithUrl event, so the event is matched
	// against this set and dropped instead of opening the link twice. Cleared
	// once the frontend is ready.
	launchEchoMu         stdsync.Mutex
	launchEcho           map[string]struct{}
	connectionStore      *store.ConnectionStore
	jdbcPluginStore      *store.JDBCPluginStore
	aiSessionStore       *store.AISessionStore
	settingsStore        *store.SettingsStore
	aiConfigStore        *store.AIConfigStore
	identityStore        *store.IdentityStore
	proxyStore           *store.ProxyStore
	localStateStore      *store.LocalStateStore
	quickCommandsStore   *store.QuickCommandsStore
	macroStore           *store.MacroStore
	notesStore           *store.NotesStore
	mirrorNotesStore     *store.MirrorNotesStore
	skillsStore          *store.SkillsStore
	commandsStore        *store.CommandsStore
	tunnelStore          *store.TunnelStore
	terminalHistoryStore *store.TerminalHistoryStore
	recentStore          *store.RecentStore
	favoriteStore        *store.FavoriteStore
	syncService          *sync.SyncService
	// syncSecrets is the server-build encrypted-file backing store for the
	// sync keychain (server_secrets.go); nil on desktop, which uses the OS
	// keychain. Kept on the App so a master-password change rekeys it.
	syncSecrets    secretRekeyer
	tunnelService  *session.TunnelService
	tunnelStartsMu stdsync.Mutex
	tunnelStarts   map[string]*tunnelStartRequest
	tunnelsClosed  bool
	mainHwnd       uintptr
	// hwndMu serializes lazy mainHwnd resolution (ensureMainWindowHwnd) and
	// the one-time WndProc subclass install that follows it.
	hwndMu stdsync.Mutex
	// enumMu serializes the shared EnumWindows callback below. syscall
	// callback slots are a fixed-size runtime table (cb_max = 2000, entries
	// never freed), so the callback is registered exactly once — registering
	// per call aborts the process with "too many callback functions" (#1426).
	enumMu          stdsync.Mutex
	enumWindowsCb   uintptr
	enumResult      uintptr
	rdpKeyboardMu   stdsync.Mutex
	rdpKeyboard     *platform.RDPKeyboardCapture
	rdpCaptureID    string
	originalWndProc uintptr
	wndProcCb       uintptr // keep alive to prevent GC
	inSizeMove      bool
	webviewDataPath string
	// dataDir is the resolved config data directory, passed to store
	// constructors. Resolved at startup; finalized by bootstrap in a later task.
	dataDir           string
	appLock           desktopLock
	credentialStore   *credentials.Store
	storesReady       bool
	chatCancel        atomic.Pointer[context.CancelFunc] // F-308: active stream cancellation, per-call swap so overlap is safe
	aiRequests        stdsync.Map                        // request ID -> *aiRequestState (chat, including retry waits)
	compactionCancels stdsync.Map                        // request ID -> context.CancelFunc; independent of chat streams
	fileHashJobsMu    stdsync.Mutex
	fileHashJobs      map[string]context.CancelFunc // job ID -> active file hash cancellation
	moveResizeCh      chan string                   // defer EventsEmit from WndProc
	// F-043: foreground flag — true while the window is visible and the
	// user is interacting; background goroutines (keepalive, output_log
	// flush, k8s watches, auto-sync) should consult IsForeground before
	// burning CPU. Updated via SetAppVisibility (frontend bridge) and a
	// low-frequency minimised poll as a fallback for paths that don't
	// fire visibilitychange (e.g. app hidden via Cmd+H on macOS).
	foreground   atomic.Bool
	foregroundMu stdsync.RWMutex
	// F-212: last seen connections snapshot so emitConnDelta (F-204) can
	// compute upsert/remove deltas without re-shipping the full store on
	// every save.
	lastConnSnapshot   session.ConnectionStoreData
	lastConnSnapshotMu stdsync.RWMutex

	// Separate reusable clients keep inference header deadlines independent
	// from model discovery/auth requests without losing connection reuse.
	httpClient          *http.Client
	httpClientOnce      stdsync.Once
	inferenceClient     *http.Client
	inferenceClientOnce stdsync.Once

	// ChatGPT plan credentials stay in the OS keychain and are only read by
	// backend inference/model-list calls; no token is exposed to the renderer.
	chatGPTOnce       stdsync.Once
	chatGPTManager    *siwc.Manager
	chatGPTManagerErr error

	// Copilot runtime-owned credentials are separate from uniTerm's keychain
	// records; the manager is started lazily by desktop-only settings/inference.
	copilotOnce       stdsync.Once
	copilotManager    *backendCopilot.Manager
	copilotManagerErr error

	// MCP server (external AI agents): listener + token auth + approval
	// bridge. Lazily created once stores are ready (ensureMCPServer).
	mcpServer *mcp.Server
	mcpOnce   stdsync.Once
	// mcpApprovals maps pending approval request ids to their answer channels.
	mcpApprovals        map[string]chan mcpApprovalVerdict
	mcpApprovalSessions map[string]string
	// mcpApprovalPayloads keeps the dialog payload for each pending approval
	// so a late-mounting or reloaded frontend can reconcile via
	// GetPendingMCPApprovals. Guarded by mcpApprovalsMu.
	mcpApprovalPayloads map[string]MCPApprovalPayload
	mcpApprovalsMu      stdsync.Mutex
	// mcpTopmostHeld is true while approval handling holds temporary window
	// topmost; guarded by mcpApprovalsMu.
	mcpTopmostHeld bool
	// Token hot-reload cache: mcp.json mtime → parsed token map.
	mcpTokenCacheMu    stdsync.RWMutex
	mcpTokenCache      map[string]mcp.TokenInfo
	mcpTokenCacheMtime time.Time

	// MCP client (uniTerm connects to external MCP servers). Separate from the
	// mcpServer above: that one exposes uniTerm to external agents; this one
	// feeds external tools into the built-in AI panel. Lazily created.
	mcpClient      *mcpclient.Manager
	mcpClientStore *store.MCPClientStore
	mcpClientOnce  stdsync.Once
	// Unified async foreground-job registry — the single execution engine for
	// both the MCP server's foreground toolset and the built-in AI panel's
	// execute path. Background non-PTY exec stays on the session mcpExec path.
	jobs    *mcp.Registry
	jobOnce stdsync.Once

	// Session-lifetime screen emulators backing CaptureScreen (the MCP
	// uniterm_capture tool and the frontend's collect-output fallback). One
	// per session, attached before connecting; fed via additive data
	// taps, removed when the session disconnects.
	captureMu stdsync.Mutex
	captures  map[string]*sessionCapture

	// session objects and the log file spans all of them. sessionToPanel
	// tracks the current session→panel binding so emitData can look up
	// the right logger. panelAutoTriggered records which panels have
	// already been considered for the LogOnConnect auto-enable so
	// reconnects don't re-enable a log the user manually stopped.
	panelLogs          map[string]*session.OutputLogger
	sessionToPanel     map[string]string
	panelAutoTriggered map[string]bool
	panelLogMu         stdsync.Mutex
	// MCP file tools: per-SSH-session companion file-transfer session ids
	// (created lazily, protocol per the connection's fileTransferProto) and
	// the completion waiters registered by in-flight MCP transfers.
	mcpFileSessions    map[string]string
	mcpFileMu          stdsync.Mutex
	mcpTransferWaiters map[string]chan mcpTransferOutcome
	mcpTransferMu      stdsync.Mutex
	// customLogDir, when non-empty, overrides defaultSessionLogDir()
	// as the target for new session logs. Set from settings via
	// SetDefaultSessionLogDir; ongoing logs are not migrated.
	// sessionLogAutoStart, when true, starts the log of the first
	// session on every panel automatically (global default; the
	// per-connection LogOnConnect still applies independently).
	customLogDir         string
	sessionLogFilename   string
	sessionLogAutoStart  bool
	sessionLogTimestamps bool
	sessionLogSettingsMu stdsync.RWMutex

	// errCh accumulates non-fatal init failures during startup() so the
	// frontend can surface them (see StartupError / "app:startup-error"
	// event). Stores may stay nil if their init fails — the existing
	// nil-guard pattern is preserved so today's working configs keep
	// loading; the additive channel just makes the failure visible.
	errCh      chan error
	startupErr error
}

// A request owns cancellation while configuration and credentials are loading,
// before the tunnel service has registered its connection lifecycle.
type tunnelStartRequest struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	state  session.TunnelState
	err    error
}

func NewApp(webviewDataPath string) *App {
	a := &App{
		webviewDataPath:    webviewDataPath,
		panelLogs:          make(map[string]*session.OutputLogger),
		sessionToPanel:     make(map[string]string),
		panelAutoTriggered: make(map[string]bool),
		mcpFileSessions:    make(map[string]string),
		mcpTransferWaiters: make(map[string]chan mcpTransferOutcome),
		k8sManager:         k8s.NewManager(),
		netscanManager:     netscan.NewManager(),
		packetcapManager:   packetcap.NewManager(),
		firewallManager:    firewall.NewManager(),
		localsrvManager:    localsrv.NewManager(),
		containerManager:   container.NewManager(),
		webProxies:         webproxy.NewManager(),
		errCh:              make(chan error, 16),
	}

	// Transfer progress is published as Wails events, not OSC sequences in the
	// terminal data stream. MCP file tools additionally hook completion
	// events to synchronously wait on their transfer tasks.
	session.TransferEventSink = func(sid string, payload map[string]any) {
		a.mcpDispatchTransferEvent(payload)
		a.emit("sftp:transfer", payload)
	}

	// OSC-7 cwd reports from SSH/WSL terminals (see backend/session/shell_
	// integration.go) are forwarded so the frontend can follow the active
	// directory in the sidebar.
	session.TerminalCwdSink = func(sid string, cwd string) {
		a.emit("terminal:cwd", map[string]any{"sessionId": sid, "cwd": cwd})
	}

	// Password prompt offers (sudo/su/doas). The event carries the prompt
	// text and trust signals only — never the password; the frontend answers
	// through SessionFillPasswordPrompt with the offer ID.
	session.PasswordPromptSink = func(sid string, ev session.PasswordPromptEvent) {
		a.emit("terminal:password-prompt", map[string]any{"sessionId": sid, "event": ev})
	}

	return a
}

// emit is a v3 helper that forwards an event to the frontend. It no-ops when
// the application reference is not yet attached (e.g. in unit tests that build
// an App without a running Wails runtime), matching the previous
// `if a.ctx != nil` defensiveness.
func (a *App) emit(name string, data ...any) {
	if a.app == nil {
		return
	}
	// In the headless server build the gateway reaps idle workers by HTTP
	// activity alone, which misses WebSocket-only usage (a user watching
	// terminal output). Mark every real event emission as activity; no-op on
	// desktop.
	if serverMode {
		touchWebActivity()
	}
	a.app.Event.Emit(name, data...)
}

// requestFlushQuit asks the frontend to flush pending state (AI history)
// before quitting. Before the frontend has mounted there is nothing to flush
// and nobody listening, so quit directly instead of leaving the window
// unclosable.
func (a *App) requestFlushQuit() {
	if a.app == nil {
		return
	}
	if !a.uiReady.Load() {
		go a.app.Quit()
		return
	}
	a.emit("app:flush-quit")
}

// win returns the single application window, used to drive window operations
// from the v3 application object.
func (a *App) win() *application.WebviewWindow {
	return a.window
}

// ensureMainWindowHwnd returns the main window HWND, resolving it on first
// use and caching the result. Resolution must stay lazy: wails starts the
// services before it runs the pending windows, so the native window does not
// exist yet when ServiceStartup runs — the original eager lookup at startup
// always failed, left mainHwnd at zero forever, and silently disabled the
// WndProc subclass (native window:resize-end, #656), while every
// remote-desktop keyboard capture fell back to an un-cached EnumWindows
// sweep that leaked one syscall callback per focus toggle until the process
// aborted with "too many callback functions" (#1426). A successful
// resolution installs the subclass as well, reviving the resize-end events.
func (a *App) ensureMainWindowHwnd() uintptr {
	a.hwndMu.Lock()
	defer a.hwndMu.Unlock()
	if a.mainHwnd != 0 {
		return a.mainHwnd
	}
	hwnd := a.findMainWindow()
	if hwnd == 0 {
		return 0
	}
	a.mainHwnd = hwnd
	a.subclassMainWindow()
	return hwnd
}

func (a *App) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	a.ctx = ctx

	a.k8sManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	a.netscanManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	a.packetcapManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	a.firewallManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	a.localsrvManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	a.containerManager.SetEventEmitter(func(name string, payload any) {
		a.emit(name, payload)
	})
	// Host key change events: resolve the sessionId→panel binding so the
	// frontend dialog can offer "accept and reconnect" on the right panel.
	session.SetHostKeyEmitter(func(name string, payload any) {
		if m, ok := payload.(map[string]any); ok {
			if sid, _ := m["sessionId"].(string); sid != "" {
				a.panelLogMu.Lock()
				if pid := a.sessionToPanel[sid]; pid != "" {
					m["panelId"] = pid
				}
				a.panelLogMu.Unlock()
			}
		}
		a.emit(name, payload)
	})

	// Init logger first so subsequent log.Writef calls actually write
	if err := log.Init(); err != nil {
		fmt.Printf("WARN: log.Init failed: %v\n", err)
	}

	// On macOS, disable the system press-and-hold accent picker for this app so
	// that holding a key repeats input in the terminal (see app_darwin.go).
	a.configureMacKeyRepeat()

	a.sessionManager = session.NewSessionManager()
	a.tunnelService = session.NewTunnelService()

	// Defer EventsEmit from WndProc to avoid blocking the modal resize/move loop.
	a.moveResizeCh = make(chan string, 10)
	go func() {
		for evt := range a.moveResizeCh {
			a.emit(evt)
			if evt == "window:resize-end" {
				// Notify the frontend that the native window stopped resizing
				// (drag-to-restore / maximize / programmatic resize). The terminal
				// re-fits on this signal because the browser does not always fire a
				// final window.resize at the settled size after a native drag, which
				// otherwise leaves the canvas at a stale small row count (issue #656).
				// Platform-neutral name; on non-Windows it simply never fires.
				a.saveWindowStateFromRuntime()
			}
		}
	}()

	// The main HWND is NOT resolved here: wails runs the pending windows only
	// after services start, so the native window does not exist yet and the
	// old eager lookup always failed (leaving mainHwnd at zero for the whole
	// process lifetime). Resolution moved to ensureMainWindowHwnd, called on
	// first need — see there for the full history (#1426, #656).

	// Resolve data directory. First run (no bootstrap, no existing config)
	// defers all store init until the frontend calls SetDataDir. The headless
	// server build has no interactive first run — pin the default directory
	// up front so stores initialize during startup.
	if serverMode {
		if dd0, err0 := store.ResolveDataDir(); err0 == nil && dd0.FirstRun {
			_ = store.WriteBootstrap("default", "")
		}
	}
	dd, err := store.ResolveDataDir()
	if err != nil {
		log.Writef("Failed to resolve data dir: %v", err)
		a.sendStartupErr(fmt.Errorf("data dir: %w", err))
		a.drainStartupErr()
		return nil
	}
	if dd.FirstRun {
		a.dataDir = ""
		a.emit("app:firstRun", nil)
		a.drainStartupErr()
		return nil
	}
	a.dataDir = dd.Path

	a.initStores(dd.Path, dd.Upgrade)
	return nil
}

// initStores initializes every config store under dataDir and brings up the
// credential store + sync service. Extracted from startup so first-run defers
// it until SetDataDir picks a directory; on the normal path it runs once at
// startup. Runs exactly once either way.
func (a *App) initStores(dataDir string, upgrade bool) {
	// Point clink:// local shells at the app data dir (they drop a tuned
	// clink profile next to the stores; see backend/session/local_clink.go).
	session.SetClinkProfileDir(filepath.Join(dataDir, "clink"))

	// Extract the JDBC bridge jar and prepare jdbc/drivers/ under the data
	// dir (no-op cost when the user never connects to a JDBC-only database).
	database.SetupJDBC(dataDir)

	// Load the JDBC plugin registry and register every ENABLED plugin as a
	// database type (drivers/ under the data dir holds the driver jars).
	if jps, err := store.NewJDBCPluginStore(dataDir); err != nil {
		log.Writef("Failed to init jdbc plugin store: %v", err)
	} else {
		a.jdbcPluginStore = jps
		migrateLegacyJdbcJarPaths(jps)
		a.registerJDBCPlugins()
	}

	cs, err := store.NewConnectionStore(dataDir)
	if err != nil {
		log.Writef("Failed to init connection store: %v", err)
		a.sendStartupErr(fmt.Errorf("connection store: %w", err))
	} else {
		a.connectionStore = cs
	}

	ass, err := store.NewAISessionStore(dataDir)
	if err != nil {
		log.Writef("Failed to init AI session store: %v", err)
		a.sendStartupErr(fmt.Errorf("ai session store: %w", err))
	} else {
		a.aiSessionStore = ass
	}

	ss, err := store.NewSettingsStore(dataDir)
	if err != nil {
		log.Writef("Failed to init settings store: %v", err)
		a.sendStartupErr(fmt.Errorf("settings store: %w", err))
	} else {
		a.settingsStore = ss
		// Prime the session-log directory override from persisted settings
		// so a log Enable that lands before the settings UI opens still
		// respects the user's choice from a prior run.
		if settings, err := ss.Load(); err == nil {
			a.applyTraySettings(&settings)
			a.SetDefaultSessionLogDir(settings.Terminal.SessionLogDir)
			a.setSessionLogFilename(settings.Terminal.SessionLogFilename)
			a.setSessionLogAutoStart(settings.Terminal.SessionLogAutoStart != nil && *settings.Terminal.SessionLogAutoStart)
			a.setSessionLogTimestamps(settings.Terminal.SessionLogTimestamps != nil && *settings.Terminal.SessionLogTimestamps)
		}
	}

	acs, err := store.NewAIConfigStore(dataDir)
	if err != nil {
		log.Writef("Failed to init AI config store: %v", err)
		a.sendStartupErr(fmt.Errorf("ai config store: %w", err))
	} else {
		a.aiConfigStore = acs
	}
	a.mcpClientStore = store.NewMCPClientStore(dataDir)

	is, err := store.NewIdentityStore(dataDir)
	if err != nil {
		log.Writef("Failed to init identity store: %v", err)
		a.sendStartupErr(fmt.Errorf("identity store: %w", err))
	} else {
		a.identityStore = is
	}

	ps, err := store.NewProxyStore(dataDir)
	if err != nil {
		log.Writef("Failed to init proxy store: %v", err)
		a.sendStartupErr(fmt.Errorf("proxy store: %w", err))
	} else {
		a.proxyStore = ps
	}

	a.terminalHistoryStore = store.NewTerminalHistoryStore(dataDir)
	a.quickCommandsStore = store.NewQuickCommandsStore(dataDir)
	a.macroStore = store.NewMacroStore(dataDir)
	a.notesStore = store.NewNotesStore(dataDir)
	a.mirrorNotesStore = store.NewMirrorNotesStore(dataDir)
	a.skillsStore = store.NewSkillsStore(dataDir)
	a.commandsStore = store.NewCommandsStore(dataDir)
	a.tunnelStore = store.NewTunnelStore(dataDir)
	a.localStateStore = store.NewLocalStateStore(dataDir)
	a.recentStore = store.NewRecentStore(dataDir)
	if _, err := a.recentStore.Load(); err != nil {
		log.Writef("recentStore.Load: %v", err)
	}
	a.favoriteStore = store.NewFavoriteStore(dataDir)
	if _, err := a.favoriteStore.Load(); err != nil {
		log.Writef("favoriteStore.Load: %v", err)
	}

	// Push tunnel runtime state to the frontend, and bring up auto-start tunnels.
	a.tunnelService.SetStateCallback(func(st session.TunnelState) {
		a.emit("tunnel:state", st)
	})
	go a.watchForeground(a.ctx)

	// Credential store + auto-unlock / upgrade (wires PasswordStore into
	// connection + settings stores).
	a.initCredentials(dataDir, upgrade)
	// Resolve saved tunnel credentials only after the credential store is ready.
	go a.autoStartTunnels()

	// Sync service: sync metadata (sync-config.json + local repo clone) lives
	// in the system user-config dir; the config files it encrypts/decrypts are
	// read from dataDir.
	syncSvc, err := sync.NewSyncService(dataDir)
	if err != nil {
		log.Writef("Failed to create sync service: %v", err)
		a.sendStartupErr(fmt.Errorf("sync service: %w", err))
	} else {
		a.syncService = syncSvc
		// Normalize enc:v1: fields at the sync boundary using the credential
		// store (set by initCredentials above).
		syncSvc.SetPasswordStore(a.credentialStore)
		// Server builds: the container has no OS keychain, so the sync
		// keychain gets an encrypted-file backing store. Values re-encrypt
		// under the login-password-derived master key, so they survive
		// worker/container restarts (issue #1423, symptom 2).
		if serverMode && a.credentialStore != nil {
			a.syncSecrets = newFileSecretStore(dataDir, a.credentialStore)
			syncSvc.SetSecretBackend(a.syncSecrets)
		}
		// Config-exchange registry: the sync layer holds only SyncableStore
		// interface values (sync → store would cycle through credentials),
		// so the concrete stores are assembled here — the only place that
		// imports both packages.
		syncSvc.SetStores(a.syncableStores())
		// Auto-sync on startup if enabled
		if syncSvc.IsAutoSyncEnabled() {
			go func() {
				result, err := syncSvc.AutoSync()
				if err != nil {
					log.Writef("Auto-sync on startup failed: %v", err)
				} else if result.Direction == sync.SyncConflict {
					a.emit("sync:conflict", map[string]interface{}{
						"localTime":  result.Conflict.LocalTime.Format(time.RFC3339),
						"remoteTime": result.Conflict.RemoteTime.Format(time.RFC3339),
					})
				}
				// Reload in-memory stores after a startup pull so the UI shows
				// the freshly synced config without requiring a restart.
				if err == nil && result.Direction == sync.SyncPull {
					a.reloadStoresAfterSync()
				}
				a.emit("sync:completed")
			}()
		}
	}

	a.storesReady = true

	// External-agent MCP server: auto-start when enabled in settings, or when
	// explicitly requested via CLI (--start-mcp) / deep link (uniterm://mcp/start).
	a.mcpApprovals = make(map[string]chan mcpApprovalVerdict)
	a.mcpApprovalSessions = make(map[string]string)
	a.mcpApprovalPayloads = make(map[string]MCPApprovalPayload)
	var mcpErr error
	if a.forceStartMCP {
		mcpErr = a.EnsureMCPRunning()
	} else {
		mcpErr = a.StartMCP()
	}
	if mcpErr != nil {
		log.Writef("mcp: start failed: %v", mcpErr)
		a.emit("app:startup-error", "MCP server: "+mcpErr.Error())
	}

	// MCP client: connect persisted external servers so their tools are
	// available to the built-in AI panel. Failures are logged per-server; one
	// bad external server never blocks startup.
	a.StartMCPClient()

	// Raise the window to the foreground once, shortly after launch. On Windows a
	// relaunched instance can otherwise land behind other windows; the short delay
	// keeps this one-shot raise inside the window where the old (foreground)
	// process is still alive, which is what grants the set-foreground permission
	// (see RelaunchApp). No-op on other platforms or when started hidden in tray.
	if !a.startHidden {
		go func() {
			time.Sleep(250 * time.Millisecond)
			a.bringMainWindowToFront()
		}()
	}

	// Drain any non-fatal init failures and surface them to the frontend so
	// the user sees a banner instead of getting an NPE on the first store
	// call. Additive only — stores that failed to init are still nil and
	// guarded as before; the app still launches.
	a.drainStartupErr()
	if a.startupErr != nil {
		a.emit("app:startup-error", a.startupErr.Error())
	}
}

// secretRekeyer is implemented by the server-build sync secret store
// (fileSecretStore): a master-password change must carry the encrypted sync
// secrets to the new key. Desktop has no implementation (OS keychain entries
// are keyed by name, not by the master key) and leaves the field nil.
type secretRekeyer interface {
	sync.SecretStore
	Rekey(oldKey, newKey []byte) error
}

// initCredentials wires the credential store as the PasswordStore for the
// connection + settings stores, silently auto-upgrading existing users
// (bootstrap + keychain mode + legacy migration) or auto-unlocking on the
// normal path.
func (a *App) initCredentials(dataDir string, upgrade bool) {
	cred := credentials.New(dataDir, credentialKeychain())
	// The reset/setup ciphertext guards scan the data dir; the declaring
	// manifest lives in the store package. Wired for both builds: server
	// stores need the same reset/setup guard coverage as desktop.
	secretFiles := make([]string, 0, len(store.SecretFiles))
	for _, sf := range store.SecretFiles {
		secretFiles = append(secretFiles, sf.File)
	}
	cred.SetSecretFiles(secretFiles)
	if !serverMode {
		a.initAppLock(cred)
	}
	// Server mode: the gateway forwards the tenant's login password via
	// UNITERM_MASTER_PASSWORD and it doubles as the credential master
	// password — no plaintext keychain.json holds the data key. Fresh stores
	// auto-set-up in master-password mode; locked stores wait for the browser
	// unlock dialog (the user re-enters their login password). Legacy
	// keychain-mode server stores predate this model and cannot be migrated
	// blindly, so they surface as keychain-lost/locked rather than silently
	// re-encrypted.
	if serverMode {
		pw := os.Getenv("UNITERM_MASTER_PASSWORD")
		meta, _ := credentials.ReadMeta(dataDir)
		switch {
		case meta == nil:
			if pw != "" {
				if err := cred.Setup(credentials.ModeMasterPassword, pw); err != nil {
					log.Writef("[server] credential auto-setup failed: %v", err)
				}
			}
		case meta.Mode == credentials.ModeMasterPassword:
			if pw != "" {
				// AutoUnlock first: it loads meta (a fresh Store has no mode
				// loaded) and recovers an in-process keychain cache if any;
				// Unlock then verifies the login-password-derived key.
				_ = cred.AutoUnlock()
				if !cred.Unlocked() {
					if err := cred.Unlock(pw); err != nil {
						log.Writef("[server] credential auto-unlock failed (locked until browser unlock): %v", err)
					}
				}
			}
		default:
			// Pre-existing keychain-mode server store: the plaintext key file
			// contradicts the login-password-as-master model. Force the
			// browser setup dialog by leaving NeedsSetup/locked state.
			log.Writef("[server] legacy keychain-mode store found; browser setup required")
		}
		a.credentialStore = cred
		a.wirePasswordStore(cred, false)
		return
	}

	if upgrade {
		// Only this once (the upgrade migration) is worth logging; ordinary
		// starts share the same AutoUnlock path and would be noise.
		m, _ := credentials.ReadMeta(dataDir)
		if m != nil {
			log.Writef("[upgrade] existing credentials.meta mode=%q", m.Mode)
		} else {
			log.Writef("[upgrade] no credentials.meta → auto-setup keychain")
		}
		// Existing user: silently auto-upgrade to default + keychain mode.
		if err := store.WriteBootstrap("default", ""); err != nil {
			log.Writef("bootstrap write failed (default pointer): %v", err)
		}
		// Idempotency (review Critical #1): Setup generates a NEW random key and
		// overwrites the keychain entry. If a prior upgrade already ran but
		// bootstrap.json was lost (deleted / <exe>/data unwritable / portable zip
		// extracted to a new folder), credentials.meta still exists and the fields
		// are already encrypted under the persisted key — running Setup again would
		// orphan them. Recover the existing key instead.
		if meta, _ := credentials.ReadMeta(dataDir); meta == nil {
			if err := cred.Setup(credentials.ModeKeychain, ""); err != nil {
				log.Writef("credential auto-upgrade setup failed: %v", err)
			} else if _, err := store.MigrateLegacyKeychainToInPlace(dataDir, sync.NewKeychain(), cred); err != nil {
				log.Writef("legacy migration failed: %v", err)
			}
		} else if err := cred.AutoUnlock(); err != nil {
			log.Writef("credential auto-unlock failed: %v", err)
		}
		// Re-run the legacy migration on every upgrade. It is idempotent (only
		// backfills connections whose JSON password field is still empty) and
		// closes the window where a user's first-launch migration failed and
		// was then skipped forever because credentials.meta already existed.
		// Only meaningful when the credential store holds a usable key.
		if cred.Unlocked() {
			if _, err := store.MigrateLegacyKeychainToInPlace(dataDir, sync.NewKeychain(), cred); err != nil {
				log.Writef("legacy migration failed: %v", err)
			}
		}
	} else if err := cred.AutoUnlock(); err != nil {
		log.Writef("credential auto-unlock failed: %v", err)
	}

	a.credentialStore = cred
	// Only log when startup lands in a state that prompts a credential dialog
	// (setup/keychain-lost), so a normal unlocked start stays silent.
	if st := cred.Status(); st.NeedsSetup || st.KeychainLost {
		log.Writef("[cred-dialog] mode=%q unlocked=%v keychainLost=%v needsSetup=%v",
			st.Mode, st.Unlocked, st.KeychainLost, st.NeedsSetup)
	}
	a.wirePasswordStore(cred, true)
}

// wirePasswordStore wires the credential store into every store that keeps
// manifest-encrypted secret fields. Shared by desktop and server. Both halves
// of the wiring must survive the mode split: dropping connection+settings
// broke every connection save in server builds (ErrNoCipher), dropping
// identity/proxy/ai/mcp made browser-created identities vanish on reload
// (issue #1423). Safe to call twice for a store.
func (a *App) wirePasswordStore(cred *credentials.Store, runMigrations bool) {
	if a.connectionStore != nil {
		a.connectionStore.SetPasswordStore(cred)
		// Fall back to the pre-enc:v1 keychain (conn/<id>) so passwords from
		// the old scheme remain usable if the one-shot migration didn't run.
		a.connectionStore.SetLegacyKeychain(sync.NewKeychain())
	}
	if a.settingsStore != nil {
		a.settingsStore.SetPasswordStore(cred)
	}
	if a.aiConfigStore != nil {
		a.aiConfigStore.SetPasswordStore(cred)
		// One-shot settings->ai.json migration. Runs after the password store
		// is wired so model apiKeys land encrypted; the settings.json copy is
		// left intact so a rollback to a pre-split build still finds them.
		if runMigrations && a.settingsStore != nil {
			if settings, err := a.settingsStore.Load(); err == nil {
				if err := a.aiConfigStore.MigrateFromSettingsIfNeeded(settings); err != nil {
					log.Writef("ai.json migration failed: %v", err)
				}
			}
		}
	}
	if a.identityStore != nil {
		a.identityStore.SetPasswordStore(cred)
	}
	if a.proxyStore != nil {
		a.proxyStore.SetPasswordStore(cred)
	}
	if a.tunnelStore != nil {
		a.tunnelStore.SetPasswordStore(cred)
	}
	if a.mcpClientStore != nil {
		a.mcpClientStore.SetPasswordStore(cred)
	}
}

// sendStartupErr records a non-fatal init failure so the frontend can see
// it after startup completes. Channel is buffered (16) and only written
// from the startup goroutine, so the send is non-blocking.
func (a *App) sendStartupErr(err error) {
	if err == nil {
		return
	}
	select {
	case a.errCh <- err:
	default:
		// Channel full — best-effort drop. The log line is the
		// last-resort record in this case.
		log.Writef("startup error channel full, dropping: %v", err)
	}
}

// drainStartupErr joins every error sent during startup into a single
// startupErr the frontend can query via StartupError().
func (a *App) drainStartupErr() {
	var errs []error
	for {
		select {
		case err := <-a.errCh:
			if err != nil {
				errs = append(errs, err)
			}
		default:
			a.startupErr = errors.Join(errs...)
			return
		}
	}
}

// StartupError returns a human-readable, newline-joined list of any
// non-fatal errors that occurred during startup, or "" if startup
// completed cleanly. The frontend can call this on demand (e.g. after
// the "app:startup-error" event) to display a banner.
func (a *App) StartupError() string {
	if a.startupErr == nil {
		return ""
	}
	return a.startupErr.Error()
}

// saveWindowStateFromRuntime saves the current window geometry using runtime
// API calls. Called from the WndProc event loop on Windows (WM_EXITSIZEMOVE).
func (a *App) saveWindowStateFromRuntime() {
	if a.standaloneInstance || a.localStateStore == nil {
		return
	}
	// Server mode (headless): no window to query.
	if a.window == nil {
		return
	}
	// Do not save geometry when minimised — the position is off-screen
	// (-32000, -32000 on Windows) and the size is the tiny taskbar thumbnail,
	// which would restore incorrectly.
	if a.win().IsMinimised() {
		return
	}
	x, y := a.window.Position()
	width, height := a.window.Size()
	_ = a.localStateStore.SaveGeometry(x, y, width, height, a.window.IsMaximised())
}

func (a *App) SaveWindowState(x, y, width, height int, maximised bool) {
	if a.localStateStore == nil {
		return
	}
	_ = a.localStateStore.SaveGeometry(x, y, width, height, maximised)
}

// resetWindowGeometry recovers a lost window (tray menu item): shows it,
// restores it from maximised, centres it on the PRIMARY screen at the app's
// standard 1200x800, and persists the new geometry so the next start doesn't
// restore the lost position. The size is clamped to the primary screen's
// work area so the taskbar isn't covered.
func (a *App) resetWindowGeometry() {
	win := a.win()
	if win == nil || a.app == nil {
		return
	}
	centerDefaultWindow(win, a.app.Screen.GetPrimary())

	// Persist so a restart doesn't resurrect the lost position. Deferred so
	// the window manager settles the move/resize first.
	time.AfterFunc(300*time.Millisecond, a.saveWindowStateFromRuntime)

	// The whole point is recovering a lost window — raise it to the
	// foreground last so the repositioned result is what the user sees.
	showMainWindow(win)
}

func centerDefaultWindow(win *application.WebviewWindow, screen *application.Screen) {
	win.UnMaximise()
	const stdW, stdH = 1200, 800
	if screen == nil {
		win.SetSize(stdW, stdH)
		win.Center()
		return
	}
	wa := screen.WorkArea
	w, h := min(stdW, wa.Width), min(stdH, wa.Height)
	win.SetBounds(application.Rect{
		X: wa.X + (wa.Width-w)/2, Y: wa.Y + (wa.Height-h)/2,
		Width: w, Height: h,
	})
}

// IsForeground reports whether the app window is currently in the
// foreground. Background goroutines consult this before running work
// that should pause when the user can't see the terminal (F-043).
func (a *App) IsForeground() bool {
	return a.foreground.Load()
}

// SetAppVisibility is the lifecycle hook the frontend fires from
// document.visibilitychange. It updates the foreground flag, emits a
// `app:visibility` event so other Go-side listeners (e.g. auto-sync,
// AI SSE keepalive) can pause/resume, and is safe to call from any
// goroutine.
//
// Pass visible=false when the page goes hidden (tab switch, OS minimise,
// Cmd+H, etc.). The polling goroutine started in startup() is a
// fallback for cases where the JS event doesn't fire (e.g. macOS Cmd+H
// before any document has loaded).
func (a *App) SetAppVisibility(visible bool) {
	prev := a.foreground.Load()
	if prev == visible {
		return
	}
	a.foreground.Store(visible)
	a.foregroundMu.Lock()
	a.foregroundMu.Unlock()
	if a.ctx != nil {
		a.emit("app:visibility", visible)
	}
}

// connDelta is the wire shape for store:connections:delta — only the
// changed connection (or all connections on first emit) crosses the
// bridge instead of the full store blob. See F-204.
type connDelta struct {
	Kind string                       `json:"kind"`         // "upsert" | "remove" | "replace"
	ID   string                       `json:"id,omitempty"` // for upsert/remove
	Conn *session.ConnectionConfig    `json:"connection,omitempty"`
	All  *session.ConnectionStoreData `json:"all,omitempty"` // for replace (first emit)
}

// F-205: typed event shapes + pooled buffer so session:data emits
// stop allocating a fresh map[string]interface{} per chunk.
type sessionDataEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

type sessionBinaryEvent struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

var sessionDataPool = stdsync.Pool{
	New: func() any {
		b := &bytes.Buffer{}
		b.Grow(8 * 1024) // typical SSH chunk size, avoids re-grow on small inputs
		return b
	},
}

// computeConnDelta returns the set of upsert/remove deltas between
// the last snapshot and newData. If no snapshot exists yet (first save
// after startup), returns a single "replace" delta carrying the full
// new data so the frontend can hydrate without waiting for a sync.
func (a *App) computeConnDelta(newData session.ConnectionStoreData) []connDelta {
	a.lastConnSnapshotMu.RLock()
	prev := a.lastConnSnapshot
	a.lastConnSnapshotMu.RUnlock()

	if prev.Connections == nil && prev.Groups == nil {
		// F-204: no prior snapshot — ship a single replace so the
		// frontend can hydrate without waiting for sync.
		all := newData
		return []connDelta{{Kind: "replace", All: &all}}
	}

	prevIDs := make(map[string]struct{}, len(prev.Connections))
	for _, c := range prev.Connections {
		prevIDs[c.ID] = struct{}{}
	}
	newIDs := make(map[string]struct{}, len(newData.Connections))
	for _, c := range newData.Connections {
		newIDs[c.ID] = struct{}{}
	}

	var deltas []connDelta
	for _, c := range newData.Connections {
		if _, ok := prevIDs[c.ID]; !ok {
			cc := c
			deltas = append(deltas, connDelta{Kind: "upsert", ID: c.ID, Conn: &cc})
		}
	}
	for id := range prevIDs {
		if _, ok := newIDs[id]; !ok {
			deltas = append(deltas, connDelta{Kind: "remove", ID: id})
		}
	}
	return deltas
}

// saveConnSnapshot updates the snapshot used for future delta
// computation. Called after every successful Save.
func (a *App) saveConnSnapshot(data session.ConnectionStoreData) {
	a.lastConnSnapshotMu.Lock()
	a.lastConnSnapshot = data
	a.lastConnSnapshotMu.Unlock()
}

// which don't fire the JS visibilitychange event (Cmd+H on macOS before
// the WebView is loaded, OS-level Alt+Tab) still update the foreground
// flag. Runs every 2s — coarse on purpose, this is a lifecycle hint not
// a hot path. Exits when ctx is done.
func (a *App) watchForeground(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.ctx == nil {
				continue
			}
			if a.window == nil {
				continue
			}
			visible := !a.win().IsMinimised()
			if visible != a.foreground.Load() {
				a.SetAppVisibility(visible)
			}
		}
	}
}

func (a *App) shutdown() {
	a.quitting.Store(true)
	// Persist the geometry on every quit path (tray menu, Cmd+Q, OS close,
	// relaunch) — the frontend only saves on resize/close inside the app, so
	// without this the next launch opens at the default size (issue #1279).
	// Runs before Hide(): Hide() is what makes the teardown invisible.
	a.saveWindowStateFromRuntime()

	// Hide the window first so the user perceives an instant close — the exact
	// "disappear" behaviour of the upstream build. Releasing WebView2 below calls
	// ICoreWebView2Controller::Close(), which gracefully tears down the control's
	// renderer; doing that while the window is still visible produces a brief
	// "window goes black, then exits" transition. Hiding the window makes that
	// teardown invisible, so the close feels immediate. Hide() is thread-safe and
	// dispatches to the UI thread like the rest of shutdown().
	if a.window != nil {
		a.window.Hide()
	}

	// Release the WebView2 COM controller while still on the UI thread and the
	// message loop is alive. This gracefully closes the WebView2 control and
	// terminates the browser subprocess (msedgewebview2.exe) BEFORE the process
	// reaches ExitProcess, so the WebView2 DLL-detach teardown has no live
	// subprocess to block on and the app exits normally instead of freezing.
	// (wails beta.27 never releases WebView2 on quit; see webview2_release.go.)
	releaseWebView2(a.window)
	a.closeRDPKeyboard()
	a.unsubclassMainWindow()
	if a.mcpServer != nil {
		a.mcpServer.Stop()
	}
	if a.mcpClient != nil {
		a.mcpClient.CloseAll()
	}
	database.JDBCShutdown()
	if a.copilotManager != nil {
		if err := a.copilotManager.Close(); err != nil {
			log.Writef("Copilot runtime shutdown failed: %v", err)
		}
	}
	a.tunnelStartsMu.Lock()
	a.tunnelsClosed = true
	for _, request := range a.tunnelStarts {
		request.cancel()
	}
	a.tunnelStartsMu.Unlock()
	if a.tunnelService != nil {
		a.tunnelService.Shutdown()
	}
	if a.sessionManager != nil {
		a.sessionManager.CloseAll()
	}
	a.netscanManager.StopAll()
	if a.packetcapManager != nil {
		a.packetcapManager.StopAll()
	}
	// Stop the built-in local file servers (HTTP/TFTP/SSH/FTP). This runs on a
	// background goroutine so it can never block the main/UI thread that
	// shutdown() executes on — that would otherwise freeze the window (the
	// WM_QUIT/PostQuitMessage that tears down the message loop never runs).
	// Stopping is cancellation-driven; if any server goroutine is still mid
	// teardown when the process exits, the OS reaps it, so no background
	// process or bound port survives a full app close.
	go a.localsrvManager.StopAll()
	if a.webProxies != nil {
		go a.webProxies.StopAll()
	}
	cleanupExtEditsOnExit()
	session.CleanupSSHX11Server()
	if a.terminalHistoryStore != nil {
		_ = a.terminalHistoryStore.Close()
	}
	// Release the log handle so external cleanup (and tests removing their
	// temp data dir) can delete the file on production-data cleanup paths.
	log.Close()
	os.RemoveAll(a.webviewDataPath)
}

// FavoriteStore methods

func (a *App) GetFavoriteConnections() []string {
	if a.favoriteStore == nil {
		return []string{}
	}
	return a.favoriteStore.GetAll()
}

func (a *App) SaveFavoriteConnections(ids []string) error {
	if a.favoriteStore == nil {
		return fmt.Errorf("favorite store not initialized")
	}
	if _, err := a.favoriteStore.Load(); err != nil {
		log.Writef("favoriteStore.Load: %v", err)
	}
	err := a.favoriteStore.Save(ids)
	if err == nil {
		a.emit("store:favorites:changed", a.favoriteStore.GetAll())
		a.triggerAutoSync()
	}
	return err
}

// ConnectionStore methods

func (a *App) SaveConnections(data session.ConnectionStoreData) error {
	if err := a.saveConnections(data); err != nil {
		return err
	}
	a.triggerAutoSync()
	return nil
}

func (a *App) saveConnections(data session.ConnectionStoreData) error {
	if a.connectionStore == nil {
		return fmt.Errorf("connection store not initialized")
	}
	err := a.connectionStore.Save(data)
	if err == nil {
		a.emit("store:connections:changed", data)
	}
	return err
}

func (a *App) LoadConnections() (session.ConnectionStoreData, error) {
	if a.connectionStore == nil {
		return session.ConnectionStoreData{}, fmt.Errorf("connection store not initialized")
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return data, err
	}
	chains, err := a.connectionStore.JumpChains.Load()
	data.JumpChains = chains.JumpChains
	return data, err
}

func (a *App) SaveJumpChains(chains []session.JumpChain) error {
	if a.connectionStore == nil {
		return fmt.Errorf("connection store not initialized")
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return err
	}
	data.JumpChains = chains
	if err := data.ValidateJumpChains(); err != nil {
		return err
	}
	if err := a.connectionStore.JumpChains.Save(store.JumpChainData{JumpChains: chains}); err != nil {
		return err
	}
	a.emit("store:jumpChains:changed", chains)
	a.triggerAutoSync()
	return nil
}

// GetTOTPCode returns the current code for a decrypted TOTP secret. Bastion
// web consoles ask the user to type the current code while binding an
// authenticator, so the UI needs to display what SSH would submit (#1583).
// The secret is already available to the frontend via LoadConnections; this
// method keeps code generation in one place instead of duplicating RFC 6238.
func (a *App) GetTOTPCode(secret string) (session.TOTPCode, error) {
	return session.CurrentTOTPCode(secret, time.Now())
}

func (a *App) LoadIdentities() (session.IdentityStoreData, error) {
	if a.identityStore == nil {
		return session.IdentityStoreData{Identities: []session.Identity{}}, nil
	}
	return a.identityStore.Load()
}

func (a *App) SaveIdentities(data session.IdentityStoreData) error {
	if a.identityStore == nil {
		return fmt.Errorf("identity store not initialized")
	}
	return a.identityStore.Save(data)
}

func (a *App) LoadProxies() (session.ProxyStoreData, error) {
	if a.proxyStore == nil {
		return session.ProxyStoreData{Proxies: []session.Proxy{}}, nil
	}
	return a.proxyStore.Load()
}

func (a *App) SaveProxies(data session.ProxyStoreData) error {
	if a.proxyStore == nil {
		return fmt.Errorf("proxy store not initialized")
	}
	return a.proxyStore.Save(data)
}

type ExportOptions struct {
	JumpChainIDs   []string `json:"jumpChainIds"`
	ProxyIDs       []string `json:"proxyIds"`
	ConnectionIDs  []string `json:"connectionIds"`
	GroupIDs       []string `json:"groupIds"`
	IdentityIDs    []string `json:"identityIds"`
	TunnelIDs      []string `json:"tunnelIds"`
	TunnelGroupIDs []string `json:"tunnelGroupIds"`
	QuickCommands  bool     `json:"quickCommands"`
}

func (a *App) ExportConnections(destPath, password string, options ExportOptions) error {
	destPath, err := a.confineLocalPath(destPath)
	if err != nil {
		return err
	}
	out, err := a.exportArchive(password, options)
	if err != nil {
		return err
	}
	return os.WriteFile(destPath, out, 0600)
}

// ExportConnectionsData returns the same archive for browser downloads.
func (a *App) ExportConnectionsData(password string, options ExportOptions) (string, error) {
	out, err := a.exportArchive(password, options)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out), nil
}

func (a *App) exportArchive(password string, options ExportOptions) ([]byte, error) {
	var data session.ConnectionStoreData
	var err error
	hasTunnels := len(options.TunnelIDs)+len(options.TunnelGroupIDs) > 0
	if len(options.ConnectionIDs)+len(options.GroupIDs)+len(options.JumpChainIDs) > 0 {
		data, err = a.LoadConnections()
		if err != nil {
			return nil, err
		}
	} else if !hasTunnels && len(options.IdentityIDs)+len(options.ProxyIDs) == 0 && !options.QuickCommands {
		return nil, fmt.Errorf("select data to export")
	}
	var tunnels *session.TunnelStoreData
	if hasTunnels {
		ts, err := a.LoadTunnels()
		if err != nil {
			return nil, err
		}
		tunnels, err = importer.SelectTunnels(ts, options.TunnelIDs, options.TunnelGroupIDs)
		if err != nil {
			return nil, err
		}
	}
	var source session.ProxyStoreData
	if len(options.ProxyIDs) > 0 {
		source, err = a.LoadProxies()
		if err != nil {
			return nil, err
		}
	}
	data, proxies, err := importer.SelectNetwork(data, source, options.JumpChainIDs, options.ProxyIDs)
	if err != nil {
		return nil, err
	}
	data, err = importer.SelectConnections(data, options.ConnectionIDs, options.GroupIDs, tunnels)
	if err != nil {
		return nil, err
	}
	for _, c := range data.Connections {
		if c.ProxyId != "" && c.ProxyId != "system" && !slices.Contains(options.ProxyIDs, c.ProxyId) {
			return nil, fmt.Errorf("missing proxy for %s", c.Name)
		}
	}
	var identities *session.IdentityStoreData
	if len(options.IdentityIDs) > 0 || len(data.Connections)+len(data.JumpChains) > 0 {
		ids, err := a.LoadIdentities()
		if err != nil {
			return nil, err
		}
		data, identities, err = importer.SelectIdentities(data, ids, options.IdentityIDs)
		if err != nil {
			return nil, err
		}
	}
	var qc *store.QuickCommandData
	if options.QuickCommands {
		qc, err = a.loadQuickCommandsForExport()
		if err != nil {
			return nil, err
		}
	}
	return importer.ExportArchive(data, password, qc, identities, tunnels, proxies)
}

// loadQuickCommandsForExport returns nil when the store is unavailable so an
// export still succeeds on a partial setup; a read failure is surfaced rather
// than silently dropping the user's saved commands.
func (a *App) loadQuickCommandsForExport() (*store.QuickCommandData, error) {
	if a.quickCommandsStore == nil {
		return nil, nil
	}
	qc, err := a.quickCommandsStore.Load()
	if err != nil {
		return nil, err
	}
	return &qc, nil
}

// ParseImportFile parses a third-party or own-format file into an ImportResult
// with regenerated ids. It does not write to the store.
func (a *App) ParseImportFile(format, srcPath, password string) (*importer.ImportResult, error) {
	srcPath, err := a.confineLocalPath(srcPath)
	if err != nil {
		return nil, err
	}
	return importer.Parse(format, srcPath, importer.ParseOptions{Password: password})
}

// ApplyImport saves dependencies first. Imported IDs are fresh, so same-name
// credentials on the destination never replace the ones used by the archive.
func (a *App) ApplyImport(result importer.ImportResult) error {
	var merged session.ConnectionStoreData
	hasConnections := len(result.JumpChains) > 0 || len(result.Groups) > 0 || len(result.Connections) > 0
	if hasConnections {
		existing, err := a.LoadConnections()
		if err != nil {
			return err
		}
		merged = importer.MergeImported(existing, session.ConnectionStoreData{JumpChains: result.JumpChains, Groups: result.Groups, Connections: result.Connections})
	}
	var err error
	var tunnels session.TunnelStoreData
	if incoming := result.Tunnels; incoming != nil {
		tunnels, err = a.LoadTunnels()
		if err != nil {
			return err
		}
		tunnels.Groups = append(tunnels.Groups, incoming.Groups...)
		tunnels.Tunnels = append(tunnels.Tunnels, incoming.Tunnels...)
	}
	if incoming := result.Proxies; incoming != nil && len(incoming.Proxies) > 0 {
		ps, err := a.LoadProxies()
		if err != nil {
			return err
		}
		ps.Proxies = append(ps.Proxies, incoming.Proxies...)
		if err := a.SaveProxies(ps); err != nil {
			return err
		}
		a.emit("store:proxies:changed", ps)
	}
	if incoming := result.Identities; incoming != nil && len(incoming.Identities) > 0 {
		ids, err := a.LoadIdentities()
		if err != nil {
			return err
		}
		ids.Identities = append(ids.Identities, incoming.Identities...)
		if err := a.SaveIdentities(ids); err != nil {
			return err
		}
		a.emit("store:identities:changed", ids)
	}
	if hasConnections {
		if len(result.JumpChains) > 0 {
			if err := a.SaveJumpChains(merged.JumpChains); err != nil {
				return err
			}
		}
		merged.JumpChains = nil
		if err := a.saveConnections(merged); err != nil {
			return err
		}
	}
	if result.Tunnels != nil {
		if err := a.SaveTunnels(tunnels); err != nil {
			return err
		}
	}
	if err := a.mergeImportedQuickCommands(result.QuickCommands); err != nil {
		return err
	}
	a.triggerAutoSync()
	return nil
}

// mergeImportedQuickCommands appends imported commands by name, skipping ones
// already present so re-importing the same backup is idempotent. Imported
// groups are merged the same way, and a command's groupId is rewritten to the
// local group id when a same-named group already exists.
func (a *App) mergeImportedQuickCommands(incoming *store.QuickCommandData) error {
	if incoming == nil || a.quickCommandsStore == nil {
		return nil
	}
	existing, err := a.quickCommandsStore.Load()
	if err != nil {
		return err
	}
	if existing.Groups == nil {
		existing.Groups = []store.QuickCommandGroup{}
	}
	if existing.Commands == nil {
		existing.Commands = []store.QuickCommand{}
	}

	groupByName := make(map[string]string, len(existing.Groups))
	for _, g := range existing.Groups {
		groupByName[g.Name] = g.ID
	}
	groupIDRemap := map[string]string{}
	for _, g := range incoming.Groups {
		if localID, ok := groupByName[g.Name]; ok {
			groupIDRemap[g.ID] = localID
			continue
		}
		groupIDRemap[g.ID] = g.ID
		groupByName[g.Name] = g.ID
		existing.Groups = append(existing.Groups, g)
	}
	// Name alone is not a safe identity: the UI lets a command have an empty
	// name and fall back to its command text. Key on the pair so unnamed
	// commands still round-trip, and re-importing the same backup stays a no-op.
	commandKeys := make(map[string]bool, len(existing.Commands))
	for _, c := range existing.Commands {
		commandKeys[c.Name+"\x00"+c.Command] = true
	}
	for _, c := range incoming.Commands {
		key := c.Name + "\x00" + c.Command
		if commandKeys[key] {
			continue
		}
		if localID, ok := groupIDRemap[c.GroupID]; ok {
			c.GroupID = localID
		}
		commandKeys[key] = true
		existing.Commands = append(existing.Commands, c)
	}
	if existing.Version == 0 {
		existing.Version = 1
	}
	return a.quickCommandsStore.Save(existing)
}

// TunnelStore methods

func (a *App) SaveTunnels(data session.TunnelStoreData) error {
	if a.tunnelStore == nil {
		return fmt.Errorf("tunnel store not initialized")
	}
	err := a.tunnelStore.Save(data)
	if err == nil {
		// Cancel pending reconnects as well as live forwards when a tunnel is
		// removed, including deletions saved by another window.
		if a.tunnelService != nil {
			kept := make(map[string]bool, len(data.Tunnels))
			for _, tunnel := range data.Tunnels {
				kept[tunnel.ID] = true
			}
			a.tunnelStartsMu.Lock()
			for id, request := range a.tunnelStarts {
				if !kept[id] {
					request.cancel()
				}
			}
			a.tunnelStartsMu.Unlock()
			for _, state := range a.tunnelService.TunnelStates() {
				if !kept[state.ID] {
					a.tunnelService.StopTunnel(state.ID)
				}
			}
		}
		a.emit("store:tunnels:changed", data)
	}
	return err
}

func (a *App) LoadTunnels() (session.TunnelStoreData, error) {
	if a.tunnelStore == nil {
		return session.TunnelStoreData{}, fmt.Errorf("tunnel store not initialized")
	}
	return a.tunnelStore.Load()
}

// connResolver returns a resolver over the current saved connections so the
// tunnel layer can look up the exit connection and recurse its jump hosts.
func (a *App) connResolver() (session.ConnResolver, error) {
	conns, err := a.LoadConnections()
	if err != nil {
		return nil, err
	}
	index := conns.SSHIndex()
	idResolve, err := a.identityResolver()
	if err != nil {
		return nil, err
	}
	return func(id string) (session.ConnectionConfig, bool) {
		c, ok := index[id]
		if !ok {
			return session.ConnectionConfig{}, false
		}
		if c.AuthType == "identity" {
			m, err := session.MaterializeIdentity(c, idResolve)
			if err != nil {
				return session.ConnectionConfig{}, false
			}
			return m, true
		}
		return c, true
	}, nil
}

// identityResolver 返回基于当前身份库的解密 resolver（镜像 connResolver）。
func (a *App) identityResolver() (session.IdentityResolver, error) {
	if a.identityStore == nil {
		return func(string) (session.Identity, bool) { return session.Identity{}, false }, nil
	}
	data, err := a.identityStore.Load()
	if err != nil {
		return nil, err
	}
	index := make(map[string]session.Identity, len(data.Identities))
	for _, id := range data.Identities {
		index[id.ID] = id
	}
	return func(id string) (session.Identity, bool) {
		ident, ok := index[id]
		return ident, ok
	}, nil
}

// materializeIdentity resolves an identity-reference config into a concrete
// password/key config. No-op for non-identity configs.
func (a *App) materializeIdentity(config session.ConnectionConfig) (session.ConnectionConfig, error) {
	if config.AuthType != "identity" {
		return config, nil
	}
	resolve, err := a.identityResolver()
	if err != nil {
		return config, err
	}
	return session.MaterializeIdentity(config, resolve)
}

// proxyResolver returns a resolver over the saved proxies (mirrors identityResolver).
func (a *App) proxyResolver() (session.ProxyResolver, error) {
	if a.proxyStore == nil {
		return func(string) (session.SocksProxy, bool) { return session.SocksProxy{}, false }, nil
	}
	data, err := a.proxyStore.Load()
	if err != nil {
		return nil, err
	}
	index := make(map[string]session.Proxy, len(data.Proxies))
	for _, p := range data.Proxies {
		index[p.ID] = p
	}
	return func(id string) (session.SocksProxy, bool) {
		p, ok := index[id]
		if !ok || !p.IsActive() {
			return session.SocksProxy{}, false
		}
		return session.SocksProxy{Kind: p.Kind, Host: p.Host, Port: p.Port, User: p.User, Pass: p.Pass}, true
	}, nil
}

// systemProxyFor resolves the OS system proxy for reaching host:port: the
// registry/system config, PAC scripts, and the HTTP(S)_PROXY env fallback,
// via the shared cached resolver (llmProxy). direct=true means the system
// resolved this target to a direct connection (no proxy or PAC says DIRECT).
func systemProxyFor(host string, port int) (*session.SocksProxy, bool, error) {
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: net.JoinHostPort(host, strconv.Itoa(port))}}
	u, err := llmProxy(req)
	if err != nil {
		return nil, false, err
	}
	if u == nil || u.Host == "" {
		return nil, true, nil
	}
	switch u.Scheme {
	case "socks", "socks5":
		return &session.SocksProxy{Kind: "socks5", Host: u.Hostname(), Port: proxyPort(u, 1080)}, false, nil
	default: // "http", "https"
		return &session.SocksProxy{Kind: "http", Host: u.Hostname(), Port: proxyPort(u, 80)}, false, nil
	}
}

// proxyPort extracts the port from a resolved proxy URL, falling back to the
// scheme's conventional default when the system config omitted it.
func proxyPort(u *url.URL, fallback int) int {
	if n, err := strconv.Atoi(u.Port()); err == nil && n > 0 {
		return n
	}
	return fallback
}

// materializeProxy resolves config.ProxyId into config.Proxy. No-op when no
// proxy is set. Mirrors materializeIdentity. The "system" sentinel resolves
// the OS system proxy against the connection target (see systemProxyFor). A
// proxy disabled via its enable toggle (issue #749) is skipped silently: the
// connection dials directly.
func (a *App) materializeProxy(config session.ConnectionConfig) (session.ConnectionConfig, error) {
	if config.ProxyId == "" {
		return config, nil
	}
	if config.ProxyId == session.ProxyIDSystem {
		p, direct, err := systemProxyFor(config.Host, config.Port)
		if err != nil {
			return config, fmt.Errorf("resolve system proxy: %w", err)
		}
		if direct {
			return config, nil
		}
		config.Proxy = p
		return config, nil
	}
	resolve, err := a.proxyResolver()
	if err != nil {
		return config, err
	}
	p, ok := resolve(config.ProxyId)
	if !ok {
		if name, disabled := a.proxyDisabledName(config.ProxyId); disabled {
			log.Writef("[materializeProxy] proxy %q disabled, connecting direct", name)
			return config, nil
		}
		return config, fmt.Errorf("referenced proxy not found: %s", config.ProxyId)
	}
	config.Proxy = &p
	return config, nil
}

// proxyDisabledName reports whether the referenced proxy exists but is toggled
// off, returning its name for logging.
func (a *App) proxyDisabledName(id string) (string, bool) {
	if a.proxyStore == nil {
		return "", false
	}
	data, err := a.proxyStore.Load()
	if err != nil {
		return "", false
	}
	for _, p := range data.Proxies {
		if p.ID == id {
			return p.Name, !p.IsActive()
		}
	}
	return "", false
}

// withExitCredOverride wraps a ConnResolver so the tunnel's exit connection
// gets its empty user/password filled from inline credentials — the same
// semantics as the TunnelSSHUser/TunnelSSHPassword handling in app_terminal.go:
// inline values only fill EMPTY fields (never overwrite saved ones) and only on
// the exit hop. Empty inline credentials return the resolver unchanged.
func withExitCredOverride(resolve session.ConnResolver, exitID, user, password string) session.ConnResolver {
	if user == "" && password == "" {
		return resolve
	}
	return func(id string) (session.ConnectionConfig, bool) {
		cfg, ok := resolve(id)
		if !ok || id != exitID {
			return cfg, ok
		}
		if cfg.User == "" && user != "" {
			cfg.User = user
		}
		if cfg.Password == "" && password != "" {
			cfg.Password = password
		}
		return cfg, true
	}
}

// StartTunnel brings the tunnel with the given ID up and returns its state.
// user/password carry inline credentials resolved by the frontend's credential
// dialog for exit connections with nothing saved; they only fill empty fields.
func (a *App) StartTunnel(id, user, password string) (session.TunnelState, error) {
	return a.startTunnel(id, user, password, false)
}

func (a *App) startTunnel(id, user, password string, autoStartOnly bool) (session.TunnelState, error) {
	return a.runTunnelStart(id, func(ctx context.Context) (session.TunnelState, error) {
		if a.tunnelService == nil || a.tunnelStore == nil || a.connectionStore == nil {
			return session.TunnelState{}, fmt.Errorf("tunnel service not initialized")
		}
		data, err := a.tunnelStore.Load()
		if err != nil {
			return session.TunnelState{}, err
		}
		var t *session.Tunnel
		for i := range data.Tunnels {
			if data.Tunnels[i].ID == id {
				t = &data.Tunnels[i]
				break
			}
		}
		if t == nil {
			if autoStartOnly {
				return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
			}
			return session.TunnelState{}, fmt.Errorf("tunnel %s not found", id)
		}
		if ctx.Err() != nil || (autoStartOnly && !t.AutoStart) {
			return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
		}
		resolve, err := a.connResolver()
		if err != nil {
			return session.TunnelState{}, err
		}
		resolve = withExitCredOverride(resolve, t.SSHConnID, user, password)
		st := a.tunnelService.StartTunnelContext(ctx, *t, resolve)
		// A failed start is reported through the state (error, or reconnecting when
		// automatic retries are enabled, with Error text);
		// returning a Go error here too would turn the Wails call into a rejected
		// promise and the frontend would lose the state it needs for the toast.
		return st, nil
	})
}

func (a *App) runTunnelStart(id string, start func(context.Context) (session.TunnelState, error)) (session.TunnelState, error) {
	a.tunnelStartsMu.Lock()
	if a.tunnelsClosed {
		a.tunnelStartsMu.Unlock()
		return session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
	}
	if existing := a.tunnelStarts[id]; existing != nil && existing.ctx.Err() == nil {
		a.tunnelStartsMu.Unlock()
		<-existing.done
		return existing.state, existing.err
	}
	ctx, cancel := context.WithCancel(context.Background())
	request := &tunnelStartRequest{ctx: ctx, cancel: cancel, done: make(chan struct{})}
	if a.tunnelStarts == nil {
		a.tunnelStarts = make(map[string]*tunnelStartRequest)
	}
	a.tunnelStarts[id] = request
	a.tunnelStartsMu.Unlock()
	defer func() {
		a.tunnelStartsMu.Lock()
		if a.tunnelStarts[id] == request {
			delete(a.tunnelStarts, id)
		}
		close(request.done)
		a.tunnelStartsMu.Unlock()
	}()
	request.state, request.err = start(ctx)
	if ctx.Err() != nil {
		request.state, request.err = session.TunnelState{ID: id, Status: session.TunnelStopped}, nil
	}
	// The service retains ctx for a running/retrying lifecycle. Cancelling it
	// here would stop a successful start as soon as its RPC returned.
	if request.err != nil || request.state.Status == session.TunnelStopped || request.state.Status == session.TunnelError {
		cancel()
	}
	return request.state, request.err
}

// StopTunnel tears down the tunnel with the given ID.
func (a *App) StopTunnel(id string) error {
	a.tunnelStartsMu.Lock()
	if request := a.tunnelStarts[id]; request != nil {
		request.cancel()
	}
	a.tunnelStartsMu.Unlock()
	if a.tunnelService != nil {
		a.tunnelService.StopTunnel(id)
	}
	return nil
}

// TestTunnel validates an unsaved tunnel configuration: it brings the tunnel
// up under a throwaway ID through the same path as StartTunnel (SSH chain
// dial/auth, then listener bind — for remote mode that also proves the port is
// free on the server) and tears it down immediately. Status=Running means
// everything bound; Error carries the reason. user/password carry inline
// credentials resolved by the frontend's credential dialog (same override
// semantics as StartTunnel).

func (a *App) TestTunnel(t session.Tunnel, user, password string) (session.TunnelState, error) {
	if a.tunnelService == nil || a.connectionStore == nil {
		return session.TunnelState{}, fmt.Errorf("tunnel service not initialized")
	}
	resolve, err := a.connResolver()
	if err != nil {
		return session.TunnelState{}, err
	}
	resolve = withExitCredOverride(resolve, t.SSHConnID, user, password)
	st := a.tunnelService.TestTunnel(t, resolve)
	return st, nil
}

// ListTunnelStates returns the runtime state of every known tunnel.
func (a *App) ListTunnelStates() []session.TunnelState {
	if a.tunnelService == nil {
		return nil
	}
	return a.tunnelService.TunnelStates()
}

// autoStartTunnels starts every tunnel flagged AutoStart. Errors surface via the
// per-tunnel state event, not as a startup failure.
func (a *App) autoStartTunnels() {
	if a.tunnelService == nil || a.tunnelStore == nil || a.connectionStore == nil {
		return
	}
	data, err := a.tunnelStore.Load()
	if err != nil {
		return
	}
	for _, t := range data.Tunnels {
		if t.AutoStart {
			// A previous connection may take time to establish. Re-read this
			// definition so a tunnel deleted or disabled meanwhile stays stopped.
			st, err := a.startTunnel(t.ID, "", "", true)
			if err != nil {
				log.Writef("auto-start tunnel %s (%s): %v", t.Name, t.ID, err)
			} else if st.Error != "" {
				// The failure also reaches the frontend via the tunnel:state
				// event; the log keeps a trace for diagnostics.
				log.Writef("auto-start tunnel %s (%s): %s", t.Name, t.ID, st.Error)
			}
		}
	}
}

// LocalStateStore methods — sidecar visibility that stays local, never synced.

func (a *App) SaveLocalState(state store.LocalState) error {
	if a.localStateStore == nil {
		return fmt.Errorf("local state store not initialized")
	}
	// A policy change must invalidate remembered "always allow" decisions:
	// a decision made under a looser policy cannot carry over to a stricter
	// one, and vice versa. Capture the old value before saving.
	oldPolicy := a.mcpPolicy()
	err := a.localStateStore.Save(state)
	if err == nil {
		if a.mcpPolicy() != oldPolicy && a.mcpServer != nil {
			a.mcpServer.ClearApprovalCache()
		}
		// MCP endpoint follows the enabled switch / port without a restart.
		if mcpErr := a.StartMCP(); mcpErr != nil {
			log.Writef("mcp: restart after local state save failed: %v", mcpErr)
		}
	}
	return err
}

func (a *App) LoadLocalState() (store.LocalState, error) {
	if a.localStateStore == nil {
		return store.LocalState{SidebarVisible: true, AISidebarVisible: true}, nil
	}
	return a.localStateStore.Load()
}

// bgDir returns the directory holding the (local-only, never-synced)
// background image. It is rooted under the active data directory so the
// image moves with the config when the data dir is migrated. It is
// created on demand.
func (a *App) bgDir() (string, error) {
	base := a.dataDir
	if base == "" {
		var err error
		base, err = store.DefaultDataDir()
		if err != nil {
			return "", err
		}
	}
	dir := filepath.Join(base, "backgrounds")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

var allowedBgExt = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
}

// SetBackgroundImage copies the chosen image into the app's backgrounds
// directory as a single fixed file (overwriting any previous one) and
// returns the stored file name. It does NOT touch local_state.json.
func (a *App) SetBackgroundImage(srcPath string) (string, error) {
	srcPath, err := a.confineLocalPath(srcPath)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	if _, ok := allowedBgExt[ext]; !ok {
		return "", fmt.Errorf("unsupported image type: %s", ext)
	}
	dir, err := a.bgDir()
	if err != nil {
		return "", err
	}
	for e := range allowedBgExt {
		_ = os.Remove(filepath.Join(dir, "bg"+e))
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer src.Close()
	name := "bg" + ext
	dst, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return "", err
	}
	return name, nil
}

// GetBackgroundImage reads the stored background file and returns it as a
// data URL. Returns an empty string (no error) when name is empty or the
// file is missing, so the frontend degrades gracefully.
func (a *App) GetBackgroundImage(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	ext := strings.ToLower(filepath.Ext(name))
	mime, ok := allowedBgExt[ext]
	if !ok {
		return "", nil
	}
	dir, err := a.bgDir()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// ClearBackgroundImage removes any stored background image file.
func (a *App) ClearBackgroundImage() error {
	dir, err := a.bgDir()
	if err != nil {
		return err
	}
	for e := range allowedBgExt {
		_ = os.Remove(filepath.Join(dir, "bg"+e))
	}
	return nil
}

// syncableStores assembles the config-exchange registry handed to the sync
// service. It lives in app.go because this is the only package that imports
// both backend/sync and backend/store — the concrete stores satisfy
// sync.SyncableStore structurally, so neither package needs to import the
// other (sync → store would cycle through credentials). A store that failed
// to init is skipped: sync then never exchanges that blob, instead of
// panicking on a nil receiver.
func (a *App) syncableStores() []sync.SyncableStore {
	stores := make([]sync.SyncableStore, 0, 8)
	if a.connectionStore != nil {
		stores = append(stores, a.connectionStore, &a.connectionStore.JumpChains)
	}
	if a.identityStore != nil {
		stores = append(stores, a.identityStore)
	}
	if a.proxyStore != nil {
		stores = append(stores, a.proxyStore)
	}
	if a.aiConfigStore != nil {
		stores = append(stores, a.aiConfigStore)
	}
	if a.favoriteStore != nil {
		stores = append(stores, a.favoriteStore)
	}
	if a.quickCommandsStore != nil {
		stores = append(stores, a.quickCommandsStore)
	}
	if a.macroStore != nil {
		stores = append(stores, a.macroStore)
	}
	if a.notesStore != nil {
		stores = append(stores, a.notesStore)
	}
	if a.mirrorNotesStore != nil {
		stores = append(stores, a.mirrorNotesStore)
	}
	if a.tunnelStore != nil {
		stores = append(stores, a.tunnelStore)
	}
	if a.settingsStore != nil {
		stores = append(stores, a.settingsStore)
	}
	if a.skillsStore != nil {
		stores = append(stores, a.skillsStore)
	}
	if a.commandsStore != nil {
		stores = append(stores, a.commandsStore)
	}
	if a.mcpClientStore != nil {
		stores = append(stores, a.mcpClientStore)
	}
	return stores
}

// reloadStoresAfterSync reloads every store a sync pull may have rewritten
// and emits events so the frontend refreshes without a restart.
func (a *App) reloadStoresAfterSync() {
	if a.connectionStore != nil {
		if data, err := a.connectionStore.JumpChains.Load(); err == nil {
			a.emit("store:jumpChains:changed", data.JumpChains)
		}
		if data, err := a.connectionStore.Load(); err == nil {
			a.emit("store:connections:changed", data)
		}
	}
	if a.settingsStore != nil {
		if settings, err := a.settingsStore.Load(); err == nil {
			a.applyTraySettings(&settings)
			a.emit("store:settings:changed", settings)
		}
	}
	if a.aiConfigStore != nil {
		if cfg, err := a.aiConfigStore.Load(); err == nil {
			a.emit("store:ai:changed", cfg)
		}
	}
	if a.quickCommandsStore != nil {
		if data, err := a.quickCommandsStore.Load(); err == nil {
			a.emit("store:quickCommands:changed", data)
		}
	}
	if a.macroStore != nil {
		if data, err := a.macroStore.Load(); err == nil {
			a.emit("store:macros:changed", data)
		}
	}
	if a.notesStore != nil {
		if data, err := a.notesStore.Load(); err == nil {
			a.emit("store:notes:changed", data)
		}
	}
	if a.mirrorNotesStore != nil {
		if data, err := a.mirrorNotesStore.Load(); err == nil {
			a.emit("store:mirrorNotes:changed", data)
		}
	}
	if a.identityStore != nil {
		if data, err := a.identityStore.Load(); err == nil {
			a.emit("store:identities:changed", data)
		}
	}
	if a.proxyStore != nil {
		if data, err := a.proxyStore.Load(); err == nil {
			a.emit("store:proxies:changed", data)
		}
	}
	if a.favoriteStore != nil {
		if data, err := a.favoriteStore.Load(); err == nil {
			a.emit("store:favorites:changed", data)
		}
	}
	if a.tunnelStore != nil {
		if data, err := a.tunnelStore.Load(); err == nil {
			a.emit("store:tunnels:changed", data)
		}
	}
	if a.skillsStore != nil {
		a.emit("store:skills:changed", nil)
	}
	if a.commandsStore != nil {
		a.emit("store:commands:changed", nil)
	}
	a.reloadMCPClientsAfterSync()
}

func (a *App) triggerAutoSync() {
	if a.syncService == nil || !a.syncService.IsAutoSyncEnabled() {
		return
	}
	go func() {
		result, err := a.syncService.AutoSync()
		if err != nil {
			log.Writef("Auto-sync failed: %v", err)
		} else if result.Direction == sync.SyncConflict {
			a.emit("sync:conflict", map[string]interface{}{
				"localTime":  result.Conflict.LocalTime.Format(time.RFC3339),
				"remoteTime": result.Conflict.RemoteTime.Format(time.RFC3339),
			})
		}
		if err == nil && result.Direction == sync.SyncPull {
			a.reloadStoresAfterSync()
		}
		a.emit("sync:completed")
	}()
}

// waitSyncReady briefly blocks on the async NewSyncService's Ready()
// channel so callers that arrive during the ~ms-scale startup window
// don't fail with "sync service not initialized" (F-407). Returns
// true once ready, false on timeout.
func (a *App) waitSyncReady(timeout time.Duration) bool {
	if a.syncService == nil {
		return false
	}
	select {
	case <-a.syncService.Ready():
		return true
	case <-time.After(timeout):
		return false
	}
}

func (a *App) SyncGetConfig() (sync.SyncConfig, error) {
	if a.syncService == nil {
		return sync.SyncConfig{}, fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return sync.SyncConfig{}, fmt.Errorf("sync service still initializing")
	}
	return a.syncService.GetConfig()
}

// SyncSaveConfig saves the sync configuration.
func (a *App) SyncSaveConfig(config sync.SyncConfig, token string) error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.SaveConfig(config, token)
}

// SyncNow runs an immediate sync.
func (a *App) SyncNow(direction string) (*sync.SyncResult, error) {
	if a.syncService == nil {
		return nil, fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return nil, fmt.Errorf("sync service still initializing")
	}
	result, err := a.syncService.SyncTo(direction)
	if err != nil {
		return nil, err
	}
	if result.Direction == sync.SyncConflict {
		a.emit("sync:conflict", map[string]interface{}{
			"localTime":  result.Conflict.LocalTime.Format(time.RFC3339),
			"remoteTime": result.Conflict.RemoteTime.Format(time.RFC3339),
		})
	}
	if result.Direction == sync.SyncPull {
		a.reloadStoresAfterSync()
	}
	a.emit("sync:completed")
	return result, nil
}

// SyncResolveConflict resolves a sync conflict.
func (a *App) SyncResolveConflict(useLocal bool) (*sync.SyncResult, error) {
	if a.syncService == nil {
		return nil, fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return nil, fmt.Errorf("sync service still initializing")
	}
	result, err := a.syncService.ResolveConflict(useLocal)
	if err != nil {
		return nil, err
	}
	if result.Direction == sync.SyncPull {
		a.reloadStoresAfterSync()
	}
	return result, nil
}

// SyncTestConnection tests the repository connection.
func (a *App) SyncTestConnection() error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.TestConnection()
}

// SyncConfigureRepo sets up a new or existing sync repository.
func (a *App) SyncConfigureRepo(repoURL, username, token, masterPassword string) (*sync.SyncResult, error) {
	if a.syncService == nil {
		return nil, fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return nil, fmt.Errorf("sync service still initializing")
	}
	result, err := a.syncService.ConfigureRepo(repoURL, username, token, masterPassword)
	if err == nil {
		a.reloadStoresAfterSync()
		a.emit("sync:completed")
	}
	return result, err
}

// SyncTestRemote probes a snapshot remote with form-provided values
// (the add-repo dialog's test-connection button), without saving anything.
func (a *App) SyncTestRemote(backend string, remote sync.RemoteConfig, secret string) error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.TestRemote(backend, remote, secret)
}

// SyncConfigureRemote configures a snapshot remote (webdav/sftp/s3/smb)
// as the sync backend.
func (a *App) SyncConfigureRemote(backend string, remote sync.RemoteConfig, secret, masterPassword string) (*sync.SyncResult, error) {
	if a.syncService == nil {
		return nil, fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return nil, fmt.Errorf("sync service still initializing")
	}
	result, err := a.syncService.ConfigureRepoRemote(backend, remote, secret, masterPassword)
	if err == nil {
		a.reloadStoresAfterSync()
		a.emit("sync:completed")
	}
	return result, err
}

// SyncChangePassword re-encrypts synced files with a new master password.
func (a *App) SyncChangePassword(oldPassword, newPassword string) error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.ChangePassword(oldPassword, newPassword)
}

// SyncVerifyPassword verifies the given password can decrypt the repo config.
func (a *App) SyncVerifyPassword(password, username, token string) error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.VerifySyncPassword(password, username, token)
}

// SyncUpdateRemotePassword swaps the snapshot remote credential only. The
// server,
// remote folder and username are display-only in the edit dialog —
// changing the sync target must go through delete + re-configure.
func (a *App) SyncUpdateRemotePassword(secret, masterPassword string) error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.UpdateRemotePassword(secret, masterPassword)
}

// SyncDeleteRepo removes the sync repository configuration.
func (a *App) SyncDeleteRepo() error {
	if a.syncService == nil {
		return fmt.Errorf("sync service not initialized")
	}
	if !a.waitSyncReady(time.Second) {
		return fmt.Errorf("sync service still initializing")
	}
	return a.syncService.DeleteRepo()
}

// AI Session Store methods

func (a *App) SaveAISessions(data store.AISessionData) error {
	if a.aiSessionStore == nil {
		return fmt.Errorf("AI session store not initialized")
	}
	return a.aiSessionStore.Save(data)
}

// SaveAISessionChanges is separate so an old backend cannot mistake a patch for a full snapshot.
func (a *App) SaveAISessionChanges(data store.AISessionData) error {
	data.Partial = true
	return a.SaveAISessions(data)
}

func (a *App) LoadAISessions() (store.AISessionData, error) {
	if a.aiSessionStore == nil {
		return store.AISessionData{}, fmt.Errorf("AI session store not initialized")
	}
	return a.aiSessionStore.Load()
}

// SettingsStore methods

func (a *App) SaveSettings(settings store.AppSettings) error {
	if a.settingsStore == nil {
		return fmt.Errorf("settings store not initialized")
	}
	err := a.settingsStore.Save(settings)
	if err == nil {
		a.applyTraySettings(&settings)
		a.SetDefaultSessionLogDir(settings.Terminal.SessionLogDir)
		a.setSessionLogFilename(settings.Terminal.SessionLogFilename)
		a.setSessionLogAutoStart(settings.Terminal.SessionLogAutoStart != nil && *settings.Terminal.SessionLogAutoStart)
		a.setSessionLogTimestamps(settings.Terminal.SessionLogTimestamps != nil && *settings.Terminal.SessionLogTimestamps)
		a.triggerAutoSync()
		// Re-apply the global show/hide hotkey so binding changes (and the
		// enable switch) take effect immediately. No-op when unchanged.
		applyGlobalShowHideHotkey(a.app, a.window, trayHotkeyBinding(&settings))
		// Rebuild the tray menu when the UI language changed (issue #1215).
		// No-op when the resolved language is unchanged.
		a.refreshTrayLanguage(settings.Language)
	}
	return err
}

func (a *App) LoadSettings() (store.AppSettings, error) {
	if a.settingsStore == nil {
		return store.AppSettings{}, fmt.Errorf("settings store not initialized")
	}
	return a.settingsStore.Load()
}

// AIConfigStore methods

func (a *App) LoadAIModels() (store.AIStoreData, error) {
	if a.aiConfigStore == nil {
		return store.AIStoreData{}, fmt.Errorf("ai config store not initialized")
	}
	return a.aiConfigStore.Load()
}

func (a *App) SaveAIModels(cfg store.AIStoreData) error {
	if a.aiConfigStore == nil {
		return fmt.Errorf("ai config store not initialized")
	}
	err := a.aiConfigStore.Save(cfg)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

// QuickCommandsStore methods

func (a *App) SaveQuickCommands(data store.QuickCommandData) error {
	if a.quickCommandsStore == nil {
		return fmt.Errorf("quick commands store not initialized")
	}
	err := a.quickCommandsStore.Save(data)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) LoadQuickCommands() (store.QuickCommandData, error) {
	if a.quickCommandsStore == nil {
		return store.QuickCommandData{}, fmt.Errorf("quick commands store not initialized")
	}
	return a.quickCommandsStore.Load()
}

// MacroStore methods

func (a *App) SaveMacros(data store.MacroData) error {
	if a.macroStore == nil {
		return fmt.Errorf("macro store not initialized")
	}
	err := a.macroStore.Save(data)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) LoadMacros() (store.MacroData, error) {
	if a.macroStore == nil {
		return store.MacroData{}, fmt.Errorf("macro store not initialized")
	}
	return a.macroStore.Load()
}

// NotesStore methods

func (a *App) SaveNotes(data store.NotesData) error {
	if a.notesStore == nil {
		return fmt.Errorf("notes store not initialized")
	}
	err := a.notesStore.Save(data)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) LoadNotes() (store.NotesData, error) {
	if a.notesStore == nil {
		return store.NotesData{}, fmt.Errorf("notes store not initialized")
	}
	return a.notesStore.Load()
}

// MirrorNotesStore methods — labels for registry mirrors, kept locally.

func (a *App) SaveMirrorNotes(data store.MirrorNotesData) error {
	if a.mirrorNotesStore == nil {
		return fmt.Errorf("mirror notes store not initialized")
	}
	err := a.mirrorNotesStore.Save(data)
	if err != nil {
		return err
	}
	a.emit("store:mirrorNotes:changed", a.mirrorNotesStore.GetAll())
	a.triggerAutoSync()
	return err
}

func (a *App) LoadMirrorNotes() (store.MirrorNotesData, error) {
	if a.mirrorNotesStore == nil {
		return store.MirrorNotesData{}, fmt.Errorf("mirror notes store not initialized")
	}
	return a.mirrorNotesStore.Load()
}

// CommandsStore methods

func (a *App) ListCommands() ([]store.CommandMeta, error) {
	if a.commandsStore == nil {
		return nil, fmt.Errorf("commands store not initialized")
	}
	return a.commandsStore.List()
}

func (a *App) GetCommandBody(name string) (string, error) {
	if a.commandsStore == nil {
		return "", fmt.Errorf("commands store not initialized")
	}
	return a.commandsStore.GetBody(name)
}

func (a *App) SetCommandEnabled(name string, enabled bool) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.SetEnabled(name, enabled)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SetCommandLocked(name string, locked bool) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.SetLocked(name, locked)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SetCommandSortOrder(name string, order int) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.SetSortOrder(name, order)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) DeleteCommand(name string) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.Delete(name)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) CreateCommand(name, description, argumentHint, body string) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.CreateCommand(name, description, argumentHint, body)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

func (a *App) SaveCommand(name, description, argumentHint, body string) error {
	if a.commandsStore == nil {
		return fmt.Errorf("commands store not initialized")
	}
	err := a.commandsStore.SaveCommand(name, description, argumentHint, body)
	if err == nil {
		a.triggerAutoSync()
	}
	return err
}

// expandDialogDir expands a leading "~" and returns dir only if it is an
// existing absolute directory; otherwise it returns "".
func expandDialogDir(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		dir = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), "/"))
	}
	if dir == "" || !filepath.IsAbs(dir) {
		return ""
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return dir
}

// resolveDialogDir picks the first candidate that is an existing directory,
// falling back to the home directory. The platform pickers silently ignore a
// non-existent directory URL and reopen at the OS-remembered "last location",
// which on macOS is frequently somewhere with no visible route to ~/... (#947),
// so the fallback has to be resolved here rather than left to the panel.
func resolveDialogDir(candidates ...string) string {
	for _, c := range candidates {
		if dir := expandDialogDir(c); dir != "" {
			return dir
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

// openFileDialog builds an open-file picker that starts in a known-good
// directory (first existing candidate). Hidden files are revealed whenever the
// start directory is itself inside a dot directory (~/.ssh, ~/.kube): the
// platform panels hide those entries by default, so navigating up to home and
// back would otherwise leave the target unreachable rather than merely hard to
// find.
func (a *App) openFileDialog(title string, startDirs ...string) *application.OpenFileDialogStruct {
	dir := resolveDialogDir(startDirs...)
	return a.app.Dialog.OpenFile().
		SetTitle(title).
		SetDirectory(dir).
		ShowHiddenFiles(hasHiddenSegment(dir))
}

// hasHiddenSegment reports whether any path segment starts with a dot, i.e.
// whether reaching dir again by hand requires hidden files to be visible.
func hasHiddenSegment(dir string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(dir), "/") {
		if len(seg) > 1 && seg[0] == '.' {
			return true
		}
	}
	return false
}

// OpenFileDialog opens a single-file picker. startDir is optional and accepts
// "~"-prefixed paths; it defaults to the home directory.
func (a *App) OpenFileDialog(startDir ...string) (string, error) {
	return a.openFileDialog("Select File", firstArg(startDir)).PromptForSingleSelection()
}

// firstArg unwraps the optional trailing argument the dialog bindings take, so
// existing zero-argument callers keep working.
func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// OpenPrivateKeyFile opens the private-key picker, reads the selected file's
// text and returns it for direct use with the "keyText" auth type (#720). The
// content is validated before returning; a passphrase-protected key is accepted
// (the user supplies its passphrase separately) but content that doesn't look
// like a PEM private key is rejected with an immediate error.
//
// The picker starts in ~/.ssh with hidden files shown, since that is where keys
// live and a dot directory is otherwise unreachable in the panel.
func (a *App) OpenPrivateKeyFile() (string, error) {
	path, err := a.openFileDialog("Select Private Key", "~/.ssh").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		// Picker cancelled — nothing to import.
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read private key: %w", err)
	}
	content := string(data)
	if err := validatePrivateKeyText(content); err != nil {
		return "", err
	}
	return content, nil
}

// validatePrivateKeyText parses content as a private key when possible. An
// OpenSSH/RSA/EC/DSA PEM parsed without a passphrase is valid. Content that
// clearly isn't a private key is rejected up front; content that looks like a
// PEM private key but requires a passphrase to crack is accepted, since the key
// passphrase is entered separately on the form.
func validatePrivateKeyText(content string) error {
	data := []byte(content)
	if _, err := ssh.ParsePrivateKey(data); err == nil {
		return nil
	}
	// Parse can only succeed for an unencrypted key; a passphrase-protected key
	// aborts at the decryption step while still being a valid PEM private key,
	// so accept anything that carries the private-key envelope and reject
	// content that never looked like a key to begin with.
	if !looksLikePrivateKeyPEM(data) {
		return utils.UserErr("invalid_private_key")
	}
	return nil
}

// looksLikePrivateKeyPEM reports whether data begins with a PEM private-key
// envelope (-----BEGIN ... PRIVATE KEY-----), whitespace-insensitive.
func looksLikePrivateKeyPEM(data []byte) bool {
	head := strings.ToUpper(string(bytes.TrimSpace(data)))
	const prefix = "-----BEGIN "
	if !strings.HasPrefix(head, prefix) || !strings.Contains(head, "PRIVATE KEY-----") {
		return false
	}
	return true
}

// OpenKubeconfigFile opens the kubeconfig picker, reads the selected file and
// returns its text for pasting into the inline kubeconfig field. The content is
// parsed as a kubeconfig before returning so obviously wrong files are rejected
// up front; full connection validity is still checked when a context is loaded.
// Starts in ~/.kube with hidden files shown, for the same reason as the key
// picker.
func (a *App) OpenKubeconfigFile() (string, error) {
	path, err := a.openFileDialog("Select Kubeconfig", "~/.kube").
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		// Picker cancelled — nothing to import.
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read kubeconfig: %w", err)
	}
	if _, err := k8s.ParseBytes(data); err != nil {
		return "", utils.UserErr("invalid_kubeconfig")
	}
	return string(data), nil
}

// OpenFileDialogFiltered is like OpenFileDialog but restricts the picker to
// a single extension filter (e.g. for importing a specific file format).
func (a *App) OpenFileDialogFiltered(title, filterDisplayName, filterPattern string, startDir ...string) (string, error) {
	return a.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:     title,
		Directory: resolveDialogDir(firstArg(startDir)),
		Filters: []application.FileFilter{
			{DisplayName: filterDisplayName, Pattern: filterPattern},
		},
	}).PromptForSingleSelection()
}

// OpenMultipleFilesDialog / OpenDirectoryDialog accept a candidate list of
// start directories (e.g. [last-used dir, local pane cwd]); the first existing
// one wins, home is the final fallback.
func (a *App) OpenMultipleFilesDialog(startDir ...string) ([]string, error) {
	return a.openFileDialog("Select Files", startDir...).
		PromptForMultipleSelection()
}

func (a *App) OpenDirectoryDialog(startDir ...string) (string, error) {
	return a.openFileDialog("Select Directory", startDir...).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
}

func (a *App) SaveFileDialog(defaultName string, startDir ...string) (string, error) {
	return a.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:     "Save File",
		Filename:  defaultName,
		Directory: resolveDialogDir(firstArg(startDir)),
	}).PromptForSingleSelection()
}

// SaveFileDialogFiltered is like SaveFileDialog but restricts the picker to
// a single extension filter (e.g. for exporting a specific file format).
func (a *App) SaveFileDialogFiltered(title, defaultName, filterDisplayName, filterPattern string, startDir ...string) (string, error) {
	return a.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:     title,
		Filename:  defaultName,
		Directory: resolveDialogDir(firstArg(startDir)),
		Filters: []application.FileFilter{
			{DisplayName: filterDisplayName, Pattern: filterPattern},
		},
	}).PromptForSingleSelection()
}

func (a *App) GetDesktopPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, "Desktop"), nil
}

// GetSaveTempPath stages a file under the app's temp dir for the Android
// "save to" flow: Android has no save dialog that returns a filesystem path
// (the system picker yields a SAF URI), so exports are written here first and
// the Android layer streams the staged file into the user-chosen destination,
// deleting it afterwards. Only used on Android; desktop flows pick a real
// destination via the save dialog instead. The returned name is uniquified so
// concurrent exports never collide on the same staged file.
func (a *App) GetSaveTempPath(fileName string) (string, error) {
	name := filepath.Base(strings.ReplaceAll(fileName, "\\", "/"))
	if name == "" || name == "." || name == ".." {
		name = "export.bin"
	}
	if serverMode {
		// Server mode: the only writable staging area a tenant gets is the
		// /api/web staging root, so exports/zmodem downloads land there and are
		// confined by the same roots as every other tenant path.
		staging, err := serverStagingDir()
		if err != nil {
			return "", err
		}
		dir := filepath.Join(staging, "save")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		return filepath.Join(dir, fmt.Sprintf("%d_%s", time.Now().UnixNano(), name)), nil
	}
	dir := filepath.Join(os.TempDir(), "save")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("%d_%s", time.Now().UnixNano(), name)), nil
}

// GetDefaultSSHKeyPaths returns the local default SSH private-key paths for
// the connection form's "use default" button. The standard OpenSSH names under
// ~/.ssh are listed in preference order (id_ed25519, id_rsa, id_ecdsa,
// id_dsa), and only the ones that exist are returned — the frontend cycles
// through them on repeated clicks. When none exist it returns the
// conventional ~/.ssh/id_rsa so the field still gets filled. Paths are always
// absolute — "~" is never expanded at connect time, so a bare "~/.ssh/id_rsa"
// would fail to read.
func (a *App) GetDefaultSSHKeyPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	sshDir := filepath.Join(home, ".ssh")
	var paths []string
	for _, name := range []string{"id_ed25519", "id_rsa", "id_ecdsa", "id_dsa"} {
		p := filepath.Join(sshDir, name)
		if _, err := os.Stat(p); err == nil {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		paths = append(paths, filepath.Join(sshDir, "id_rsa"))
	}
	return paths
}

func (a *App) GetPlatform() string {
	return goruntime.GOOS
}

func (a *App) GetAllFonts() ([]platform.FontInfo, error) {
	return platform.GetAllFonts()
}

func (a *App) OnConnectionsChanged(callback func(session.ConnectionStoreData)) {
	a.app.Event.On("store:connections:changed", func(e *application.CustomEvent) {
		if data, ok := e.Data.(session.ConnectionStoreData); ok {
			callback(data)
		}
	})
}

type AppInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Features reports, per server-policy group, whether the backend bound
	// that group's methods. The frontend uses it to hide UI for denied
	// feature groups instead of calling unbound methods (which surface as
	// "unknown bound method id" errors). Desktop builds report every group
	// enabled (AllowAll).
	Features map[string]bool `json:"features"`
}

func (a *App) GetAppInfo() AppInfo {
	policy := currentServerPolicy()
	features := make(map[string]bool, len(serverpolicy.Groups))
	for _, group := range serverpolicy.Groups {
		features[string(group)] = policy.Enabled(group)
	}
	return AppInfo{
		Name:     "Carrear's Terminal",
		Version:  Version,
		Features: features,
	}
}

// relaunchPending marks that the successor process should be spawned once
// shutdown has released the single-instance lock (in PostShutdown on macOS,
// after w3app.Run() returns elsewhere). Quitting BEFORE spawning keeps it compatible
// with single-instance locking: if the successor were spawned first, it
// would see the lock still held and exit immediately, killing the app.
// (The old spawn-first order existed to inherit Windows set-foreground
// permission; the successor now focuses itself at startup instead.)
var relaunchPending atomic.Bool

func relaunchIfPending() {
	// Consume the request so PostShutdown and the Run fallback cannot both
	// launch a successor if the platform returns from its native event loop.
	if relaunchPending.Swap(false) {
		if err := spawnSuccessorProcess(); err != nil {
			log.Writef("relaunch: spawn successor failed: %v", err)
		}
	}
}

// RelaunchApp quits the current instance and spawns a fresh one afterwards
// so settings that are fixed at startup (e.g. the window title bar) can take
// effect.
func (a *App) RelaunchApp() {
	relaunchPending.Store(true)
	a.app.Quit()
}

// QuitApp exits the application. The unlock dialog offers it so a user who
// wants neither to unlock nor to clear credentials is never forced into
// either choice.
func (a *App) QuitApp() {
	a.app.Quit()
}

func (a *App) CheckForUpdate(source string) (*update.UpdateInfo, error) {
	// In the headless server build updates come from the container image, not
	// from a self-updating binary.
	if serverMode {
		return nil, errors.New("updates are managed by the container image in server mode")
	}
	return update.Check(Version, source)
}

// updateManager holds the in-progress update state (download → apply).
var updateManager = update.NewManager()

// emitUpdateProgress forwards update progress payloads to the frontend.
func (a *App) emitUpdateProgress(p update.Progress) {
	a.app.Event.Emit("update:progress", p)
}

// DownloadUpdate downloads and verifies the best available update asset from
// the ordered candidate list (primary source first, mirror as fallback).
// Progress is streamed to the frontend via the update:progress event.
func (a *App) DownloadUpdate(assets []update.UpdateAsset) error {
	if devBuild {
		return fmt.Errorf("updates are disabled in development builds")
	}
	if serverMode {
		return fmt.Errorf("updates are managed by the container image in server mode")
	}
	if len(assets) == 0 {
		return fmt.Errorf("no update assets available")
	}
	_, err := updateManager.Download(assets, a.emitUpdateProgress)
	return err
}

// ApplyUpdate installs the staged update and restarts the app. For Windows
// installer-channel installs it spawns a detached updater that runs the new
// NSIS installer after this process exits (the installer relaunches the app),
// so it just quits instead of relaunching.
func (a *App) ApplyUpdate() error {
	if serverMode {
		return fmt.Errorf("updates are managed by the container image in server mode")
	}
	if err := updateManager.Apply(a.emitUpdateProgress); err != nil {
		return err
	}
	if update.DetectChannel() == update.ChannelInstaller {
		a.app.Quit()
		return nil
	}
	a.RelaunchApp()
	return nil
}

// FrontendLog writes a frontend log message to the application log file.
// This is the canonical interface for the frontend to persist debug/audit
// messages alongside backend logs.
func (a *App) FrontendLog(tag string, message string) {
	_ = log.Init()
	log.Writef("[%s] %s", tag, message)
}

// resolveExplorerTarget normalizes `path` and determines whether to open a
// directory directly or reveal a file. If the target no longer exists (for
// example, a downloaded file moved or deleted after completion), it falls back
// to the parent directory when that directory still exists.
func resolveExplorerTarget(path string) (string, bool, error) {
	if strings.TrimSpace(path) == "" {
		return "", false, fmt.Errorf("empty path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	info, err := os.Stat(abs)
	if err == nil {
		return abs, info.IsDir(), nil
	}
	parent := filepath.Dir(abs)
	if parent != abs {
		if pinfo, perr := os.Stat(parent); perr == nil && pinfo.IsDir() {
			return parent, true, nil
		}
	}
	return "", false, err
}

// OpenPathInExplorer reveals the given file in the platform file
// manager. On Windows uses `explorer /select,<path>`; macOS uses
// `open -R`; Linux uses `xdg-open <dir>` (no selection semantic in
// xdg-open, so the parent directory is opened).
func (a *App) OpenPathInExplorer(path string) error {
	abs, isDir, err := resolveExplorerTarget(path)
	if err != nil {
		return err
	}
	switch goruntime.GOOS {
	case "windows":
		// explorer.exe returns exit code 1 on success; ignore Run's error.
		if isDir {
			_ = exec.Command("explorer", abs).Run()
		} else {
			_ = exec.Command("explorer", "/select,", abs).Run()
		}
		return nil
	case "darwin":
		if isDir {
			return exec.Command("open", abs).Run()
		}
		return exec.Command("open", "-R", abs).Run()
	default:
		if isDir {
			return exec.Command("xdg-open", abs).Run()
		}
		return exec.Command("xdg-open", filepath.Dir(abs)).Run()
	}
}

// LaunchMstsc opens the given RDP connection in the Windows Remote Desktop
// client (mstsc.exe) instead of the built-in RDP client. Windows-only;
// other platforms return an error.
func (a *App) LaunchMstsc(config session.ConnectionConfig) error {
	if config.Type != "rdp" {
		return fmt.Errorf("not an RDP connection")
	}
	return platform.LaunchMstsc(platform.MstscOptions{
		Host:   config.Host,
		Port:   config.Port,
		User:   config.User,
		Domain: config.RdpDomain,
		Admin:  config.RdpAdminSession,
	})
}

type desktopLock struct {
	stdsync.Mutex
	stopWatching func()
	path         string
	config       store.AppLockConfig
	startup      bool
	locked       bool
	failures     int
	retry        time.Time
}

type AppLockState struct {
	Policy  store.AppLockSettings `json:"policy"`
	Locked  bool                  `json:"locked"`
	Startup bool                  `json:"startup"`
}

func (a *App) initAppLock(cs *credentials.Store) {
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	path, pathErr := store.AppLockPath(cs.DirHash())
	l.path = path
	l.config = store.AppLockConfig{AppLockSettings: store.AppLockSettings{Mode: store.AppLockOff}}
	l.locked, l.startup = false, false
	data, err := os.ReadFile(path)
	if pathErr == nil && errors.Is(err, os.ErrNotExist) {
		return
	}
	var saved struct {
		store.AppLockConfig
		LegacyIdle int `json:"idle"`
	}
	if pathErr != nil || err != nil || json.Unmarshal(data, &saved) != nil {
		// Do not fall back to automatic unlock on a damaged policy.
		saved.AppLockConfig = store.AppLockConfig{AppLockSettings: store.AppLockSettings{Mode: store.AppLockMaster, Startup: true, System: true}}
	}
	// Policies written before mode selection always used the master password.
	if saved.Mode == "" {
		saved.Mode = store.AppLockMaster
	}
	// Older versions used zero minutes to disable idle locking.
	if saved.IdleMinutes == 0 && saved.LegacyIdle > 0 {
		saved.IdleEnabled = true
		saved.IdleMinutes = saved.LegacyIdle
	}
	if saved.IdleMinutes < store.AppLockMinMinutes || saved.IdleMinutes > store.AppLockMaxMinutes {
		saved.IdleMinutes = store.AppLockDefaultMinutes
	}
	l.config = saved.AppLockConfig
	l.startup = saved.Mode != store.AppLockOff && saved.Startup
	l.locked = l.startup
	if l.startup && saved.Mode == store.AppLockMaster {
		cs.RequirePassword(true)
	}
}

func (a *App) clearAppLock() {
	if serverMode {
		return
	}
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	if l.config.Mode != store.AppLockMaster {
		return
	}
	_ = os.Remove(l.path)
	l.config = store.AppLockConfig{AppLockSettings: store.AppLockSettings{Mode: store.AppLockOff}}
	l.startup = false
	l.locked = false
	a.credentialStore.RequirePassword(false)
	a.emit("app-lock:changed")
}

func (a *App) GetAppLock() AppLockState {
	if serverMode {
		return AppLockState{}
	}
	if a.win() != nil {
		a.ensureMainWindowHwnd()
	}
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	policy := l.config.AppLockSettings
	// The first-run directory picker can mount before initCredentials.
	if policy.Mode == "" {
		policy.Mode = store.AppLockOff
	}
	if policy.IdleMinutes == 0 {
		policy.IdleMinutes = store.AppLockDefaultMinutes
	}
	return AppLockState{Policy: policy, Locked: l.locked, Startup: l.startup}
}

func (a *App) lockForSession() {
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	if l.config.System {
		a.lockAppLocked()
	}
}

func (a *App) LockApp() {
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	a.lockAppLocked()
}

func (a *App) lockAppLocked() {
	cs := a.credentialStore
	if serverMode || a.appLock.locked || cs == nil || !cs.Unlocked() || a.appLock.config.Mode == store.AppLockOff || a.appLock.config.Mode == "" {
		return
	}
	a.appLock.locked = true
	// Release OS-level keyboard capture before the password field gets focus.
	a.rdpKeyboardMu.Lock()
	capture, id := a.rdpKeyboard, a.rdpCaptureID
	a.rdpKeyboardMu.Unlock()
	if capture != nil && id != "" {
		capture.Release(id)
	}
	a.emit("app-lock:changed")
}

// Runtime locks keep the live key for background sessions. Verify against
// that key without replacing it or writing a new keychain entry.
func (a *App) verifyAppPassword(mode, password string) error {
	cs, l := a.credentialStore, &a.appLock
	if serverMode || cs == nil {
		return errors.New("credentials unavailable")
	}
	if time.Now().Before(l.retry) {
		return errors.New("retry later")
	}
	var err error
	switch mode {
	case store.AppLockIndependent:
		if len(l.config.Salt) == 0 || subtle.ConstantTimeCompare(kdf.DeriveKey(password, l.config.Salt), l.config.Verifier) != 1 {
			err = errors.New("incorrect app password")
		}
	case store.AppLockMaster:
		if !cs.UsesMasterPassword() {
			return errors.New("master password required")
		}
		if cs.Unlocked() {
			meta, e := credentials.ReadMeta(cs.DataDir())
			if e != nil || meta == nil || meta.Mode != credentials.ModeMasterPassword {
				return errors.New("invalid credential metadata")
			}
			if subtle.ConstantTimeCompare(kdf.DeriveKey(password, meta.Salt), cs.Key()) != 1 {
				err = credentials.ErrWrongMasterPassword
			}
		} else {
			err = cs.Unlock(password)
		}
	default:
		return errors.New("invalid app lock mode")
	}
	if err != nil {
		l.failures++
		l.retry = time.Now().Add(time.Duration(min(30, 1<<min(5, l.failures-1))) * time.Second)
		return err
	}
	l.failures = 0
	l.retry = time.Time{}
	return nil
}

func (a *App) SetAppLock(policy store.AppLockSettings, currentPassword, newPassword string) error {
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	cs := a.credentialStore
	if policy.IdleMinutes == 0 && !policy.IdleEnabled {
		policy.IdleMinutes = store.AppLockDefaultMinutes
	}
	if serverMode || cs == nil || !cs.Unlocked() || l.locked || policy.IdleMinutes < store.AppLockMinMinutes || policy.IdleMinutes > store.AppLockMaxMinutes {
		return errors.New("invalid lock settings")
	}
	old := l.config.Mode
	// Every change to an existing lock must authenticate with its current password.
	if old != store.AppLockOff {
		if currentPassword == "" {
			return errors.New("current password required")
		}
		if err := a.verifyAppPassword(old, currentPassword); err != nil {
			return err
		}
	}
	next := store.AppLockConfig{AppLockSettings: policy}
	switch policy.Mode {
	case store.AppLockOff:
		next.AppLockSettings = store.AppLockSettings{Mode: store.AppLockOff, IdleMinutes: store.AppLockDefaultMinutes}
	case store.AppLockMaster:
		if old != store.AppLockMaster {
			if err := a.verifyAppPassword(policy.Mode, newPassword); err != nil {
				return err
			}
		}
	case store.AppLockIndependent:
		if newPassword != "" {
			salt, err := kdf.GenerateSalt()
			if err != nil {
				return err
			}
			next.Salt = salt
			next.Verifier = kdf.DeriveKey(newPassword, salt)
		} else if old == store.AppLockIndependent {
			next.Salt, next.Verifier = l.config.Salt, l.config.Verifier
		} else {
			return errors.New("app password required")
		}
	default:
		return errors.New("invalid lock mode")
	}

	// Older empty stores have no ciphertext to validate an entered password.
	// Install the same verifier as Rekey before requiring it at startup.
	if policy.Mode == store.AppLockMaster && policy.Startup {
		meta, err := credentials.ReadMeta(cs.DataDir())
		if err != nil || meta == nil {
			return errors.New("missing credential metadata")
		}
		if meta.KeyCheck == "" {
			meta.KeyCheck, err = credentials.EncryptField("master-password", cs.Key())
			if err != nil {
				return err
			}
			if err = credentials.WriteMeta(cs.DataDir(), meta); err != nil {
				return err
			}
		}
	}
	if err := next.Save(l.path); err != nil {
		return err
	}
	l.config = next
	if old == store.AppLockMaster || next.Mode == store.AppLockMaster {
		cs.RequirePassword(next.Mode == store.AppLockMaster && next.Startup)
	}
	a.emit("app-lock:changed")
	return nil
}

func (a *App) UnlockApp(password string, trust bool) error {
	l := &a.appLock
	l.Lock()
	defer l.Unlock()
	if serverMode || !l.locked || a.credentialStore == nil {
		return errors.New("not locked")
	}
	if err := a.verifyAppPassword(l.config.Mode, password); err != nil {
		return err
	}
	if l.startup && trust {
		p := l.config
		p.Startup = false
		if err := p.Save(l.path); err != nil {
			return err
		}
		l.config = p
		if p.Mode == store.AppLockMaster {
			a.credentialStore.RequirePassword(false)
		}
	}
	l.startup = false
	l.locked = false
	a.emit("app-lock:changed")
	return nil
}

type DataDirInfo struct {
	DataDir  string `json:"dataDir"`
	Type     string `json:"type"`
	FirstRun bool   `json:"firstRun"`
}

type CredentialStatus struct {
	Mode            string `json:"mode"`
	Unlocked        bool   `json:"unlocked"`
	NeedsSetup      bool   `json:"needsSetup"`
	KeychainLost    bool   `json:"keychainLost"`
	DecryptFailed   bool   `json:"decryptFailed"`
	ExistingSecrets int    `json:"existingSecrets"`
}

// GetDataDirInfo returns the current data directory info for the settings tab.
func (a *App) GetDataDirInfo() (DataDirInfo, error) {
	if a.dataDir == "" {
		return DataDirInfo{DataDir: "", Type: "default", FirstRun: true}, nil
	}
	return DataDirInfo{DataDir: a.dataDir, Type: a.dataDirType(), FirstRun: false}, nil
}

// SetDataDir selects the data directory (first-run) or changes it (migrate
// flag). Returns an error if the target is not writable or, for a non-migrate
// change into an existing dir, the new dir's credentials cannot be unlocked.
func (a *App) SetDataDir(kind, customDir string, migrate bool) error {
	target, err := dataDirFor(kind, customDir)
	if err != nil {
		return err
	}
	// Migrating onto the current data dir (or into a directory inside it)
	// would copyDir the dir onto itself and then removeDataDir the only
	// copy. Refuse before anything is touched.
	if a.dataDir != "" && dataDirContains(a.dataDir, target) {
		return fmt.Errorf("the chosen directory is the current data dir (or inside it): %s", target)
	}
	if !isWritable(target) {
		return fmt.Errorf("directory not writable: %s", target)
	}
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}

	// On first run: init stores at the target and return.
	if a.dataDir == "" {
		a.dataDir = target
		if err := store.WriteBootstrap(kind, customDir); err != nil {
			log.Writef("bootstrap write failed (data dir pointer): %v", err)
		}
		a.initStores(target, false)
		a.emit("app:dataDirReady", target)
		if !serverMode {
			a.emit("app-lock:changed")
		}
		return nil
	}

	// Change directory (runtime).
	if migrate {
		if err := copyDir(a.dataDir, target); err != nil {
			return err
		}
		// Ruling 15: keychain entries are scoped by data-dir hash. The copied
		// files are still encrypted under the current key, but the target dir
		// has no keychain-key/<targetHash> entry, so AutoUnlock would report
		// KeychainLost after restart. Re-scope the current key to the target
		// hash (no re-encryption needed — files stay under the same key).
		// Master-password mode needs nothing: its salt is copied and the user
		// re-enters the password.
		if cs := a.credentialStore; cs != nil {
			st := cs.Status()
			if st.Mode == credentials.ModeKeychain && st.Unlocked {
				if err := credentials.New(target, credentialKeychain()).Rekey(credentials.ModeKeychain, nil, cs.Key()); err != nil {
					return err
				}
			}
		}
	} else if !dirUnlockable(target) {
		return errors.New("cannot unlock credentials in the target directory")
	}
	if err := store.WriteBootstrap(kind, customDir); err != nil {
		log.Writef("bootstrap write failed (migrate pointer): %v", err)
	}
	// Remove the source only after bootstrap points at the target; any earlier
	// failure leaves the old dir intact so the user can retry without loss.
	if migrate {
		if err := removeDataDir(a.dataDir); err != nil {
			return err
		}
	}
	return errors.New("restart required") // frontend prompts restart
}

func (a *App) GetCredentialStatus() (CredentialStatus, error) {
	if a.credentialStore == nil {
		return CredentialStatus{NeedsSetup: true}, nil
	}
	st := a.credentialStore.Status()
	return CredentialStatus{
		Mode:            st.Mode,
		Unlocked:        st.Unlocked,
		NeedsSetup:      st.NeedsSetup,
		KeychainLost:    st.KeychainLost,
		DecryptFailed:   st.DecryptFailed,
		ExistingSecrets: st.ExistingSecrets,
	}, nil
}

func (a *App) SetupCredentials(mode, masterPassword string) error {
	if a.credentialStore == nil {
		return errors.New("credential store not initialized")
	}
	return a.credentialStore.Setup(mode, masterPassword)
}

func (a *App) UnlockCredentials(masterPassword string) error {
	if a.credentialStore == nil {
		return errors.New("credential store not initialized")
	}
	return a.credentialStore.Unlock(masterPassword)
}

func (a *App) SwitchCredentialMode(targetMode, masterPassword string) error {
	cs := a.credentialStore
	if cs == nil || !cs.Status().Unlocked {
		return errors.New("credentials locked")
	}
	oldKey := cs.Key()

	var newKey, newSalt []byte
	switch targetMode {
	case credentials.ModeKeychain:
		// Switching away from master-password removes a protection layer, so
		// require the current master password once — the same verification
		// ChangeMasterPassword does before re-keying.
		if meta, _ := credentials.ReadMeta(a.dataDir); meta != nil && meta.Mode == credentials.ModeMasterPassword {
			if string(sync.DeriveKey(masterPassword, meta.Salt)) != string(oldKey) {
				return errors.New("master password incorrect")
			}
		}
		var err error
		newKey, err = randomKey32()
		if err != nil {
			return err
		}
	case credentials.ModeMasterPassword:
		if masterPassword == "" {
			return errors.New("master password required")
		}
		var err error
		newSalt, err = sync.GenerateSalt()
		if err != nil {
			return err
		}
		newKey = sync.DeriveKey(masterPassword, newSalt)
	default:
		return fmt.Errorf("unknown mode %q", targetMode)
	}

	if err := a.reencryptAll(cs, oldKey, newKey); err != nil {
		return err
	}
	if err := cs.Rekey(targetMode, newSalt, newKey); err != nil {
		// Roll files back under oldKey; otherwise a failed Rekey leaves them
		// encrypted under a key that is never persisted.
		_ = a.reencryptAll(cs, newKey, oldKey)
		return err
	}
	if a.syncSecrets != nil {
		if err := a.syncSecrets.Rekey(oldKey, newKey); err != nil {
			// Restore consistency: put the sync secrets back under oldKey and
			// roll the config stores back too, mirroring the Rekey rollback.
			_ = a.syncSecrets.Rekey(newKey, oldKey)
			_ = a.reencryptAll(cs, newKey, oldKey)
			return err
		}
	}
	if targetMode == credentials.ModeKeychain {
		a.clearAppLock()
		_ = cs.ClearKeychainCache()
	}
	return nil
}

func (a *App) ChangeMasterPassword(oldPassword, newPassword string) error {
	cs := a.credentialStore
	if cs == nil {
		return errors.New("credential store not initialized")
	}
	meta, _ := credentials.ReadMeta(a.dataDir)
	if meta == nil || meta.Mode != credentials.ModeMasterPassword {
		return errors.New("not in master-password mode")
	}
	// Verify the old password derives the current key.
	if string(sync.DeriveKey(oldPassword, meta.Salt)) != string(cs.Key()) {
		return errors.New("old password incorrect")
	}
	oldKey := cs.Key()
	newSalt, err := sync.GenerateSalt()
	if err != nil {
		return err
	}
	newKey := sync.DeriveKey(newPassword, newSalt)
	if err := a.reencryptAll(cs, oldKey, newKey); err != nil {
		return err
	}
	if err := cs.Rekey(credentials.ModeMasterPassword, newSalt, newKey); err != nil {
		_ = a.reencryptAll(cs, newKey, oldKey)
		return err
	}
	if a.syncSecrets != nil {
		if err := a.syncSecrets.Rekey(oldKey, newKey); err != nil {
			_ = a.syncSecrets.Rekey(newKey, oldKey)
			_ = a.reencryptAll(cs, newKey, oldKey)
			return err
		}
	}
	return nil
}

func (a *App) ResetCredentials() error {
	cs := a.credentialStore
	if cs == nil {
		return errors.New("credential store not initialized")
	}
	// Clear all encrypted fields, delete meta + keychain cache.
	a.clearEncryptedFields()
	cs.SetKey(nil)
	a.clearAppLock()
	_ = cs.ClearKeychainCache()
	_ = os.Remove(credentials.MetaPath(a.dataDir))
	return nil
}

// reencryptAll decrypts all secret fields under oldKey and re-encrypts them
// under newKey by loading (decrypt) then force-saving (encrypt) every store
// with wired secrets. The force flag bypasses the F-105 hash-skip: a rekey
// saves unchanged plaintext under a new key, which the skip would otherwise
// swallow — meta/keychain would then point at the new key while every file
// stays under the old one (an unrecoverable lockout).
//
// All loads run before any write, so a load failure leaves the files
// untouched. Saves all run to completion before errors are checked; on any
// failure the key goes back to oldKey and every store is force-saved again,
// which re-encrypts it under the old key — all files end up under a single
// consistent key, exactly as before the rekey.
//
// The wired store set is checked against the SecretFiles manifest before any
// key is swapped, so a secret file without a wired store (the ai.json gap
// that once stayed under the old key) fails the rekey loudly instead of
// being silently skipped.
func (a *App) reencryptAll(cs *credentials.Store, oldKey, newKey []byte) error {
	if a.connectionStore == nil || a.settingsStore == nil || a.identityStore == nil || a.proxyStore == nil || a.aiConfigStore == nil || a.mcpClientStore == nil || a.tunnelStore == nil {
		return errors.New("stores not initialized")
	}
	conns, err := a.connectionStore.Load()
	if err != nil {
		return err
	}
	settings, err := a.settingsStore.Load()
	if err != nil {
		return err
	}
	idents, err := a.identityStore.Load()
	if err != nil {
		return err
	}
	chains, err := a.connectionStore.JumpChains.Load()
	if err != nil {
		return err
	}
	proxies, err := a.proxyStore.Load()
	if err != nil {
		return err
	}
	ai, err := a.aiConfigStore.Load()
	if err != nil {
		return err
	}
	mcpClients, err := a.mcpClientStore.Load()
	if err != nil {
		return err
	}
	tunnels, err := a.tunnelStore.Load()
	if err != nil {
		return err
	}
	saves := []func() error{
		func() error { return a.connectionStore.ForceSave(conns) },
		func() error { return a.settingsStore.ForceSave(settings) },
		func() error { return a.identityStore.ForceSave(idents) },
		func() error { return a.proxyStore.ForceSave(proxies) },
		func() error { return a.connectionStore.JumpChains.ForceSave(chains) },
		func() error { return a.aiConfigStore.ForceSave(ai) },
		func() error { return a.mcpClientStore.ForceSave(mcpClients) },
		func() error { return a.tunnelStore.ForceSave(tunnels) },
	}
	cs.SetKey(newKey)
	var saveErrs []error
	for _, save := range saves {
		if err := save(); err != nil {
			saveErrs = append(saveErrs, err)
		}
	}
	if len(saveErrs) == 0 {
		return nil
	}
	// Roll everything back under oldKey. The failed store's file is still
	// under the old key, so re-saving it is a no-op rewrite of the same
	// ciphertext; the rest are switched back.
	cs.SetKey(oldKey)
	for _, save := range saves {
		_ = save()
	}
	return errors.Join(saveErrs...)
}

// dataDirContains reports whether sub denotes the same directory as dir or
// lies inside it. The comparison is lexical after Clean — the migration guard
// runs before the target necessarily exists, so there is no filesystem
// round-trip to resolve symlinks through; Windows paths are case-insensitive.
func dataDirContains(dir, sub string) bool {
	dir, sub = filepath.Clean(dir), filepath.Clean(sub)
	if goruntime.GOOS == "windows" {
		dir, sub = strings.ToLower(dir), strings.ToLower(sub)
	}
	if dir == sub {
		return true
	}
	rel, err := filepath.Rel(dir, sub)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// clearEncryptedFields blanks every manifest-declared secret field WITHOUT
// decrypting. It must work while the credential store is gone (reset), when
// Load()/Save() would fail because they require the master key to decrypt the
// very fields being cleared. The field list is the store's secret-field
// manifest — the same one encryption and the setup guard derive from; the
// hand-written list this used to be missed key content and ai.json, leaving
// ciphertext behind that wedged the next Setup.
func (a *App) clearEncryptedFields() {
	store.ClearAllSecretFields(a.dataDir)
}

// clearSecretsInFile blanks the secret fields (connections[].password or
// ai.models[].apiKey) in a raw JSON config file, preserving every other field.
// Missing/corrupt files are left untouched.
func clearSecretsInFile(path, kind string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return
	}
	switch kind {
	case "connections":
		if conns, ok := obj["connections"].([]interface{}); ok {
			for _, c := range conns {
				if cm, ok := c.(map[string]interface{}); ok {
					cm["password"] = ""
				}
			}
		}
	case "settings":
		if ai, ok := obj["ai"].(map[string]interface{}); ok {
			if models, ok := ai["models"].([]interface{}); ok {
				for _, m := range models {
					if mm, ok := m.(map[string]interface{}); ok {
						mm["apiKey"] = ""
					}
				}
			}
		}
	case "identities":
		if ids, ok := obj["identities"].([]interface{}); ok {
			for _, id := range ids {
				if im, ok := id.(map[string]interface{}); ok {
					im["password"] = ""
				}
			}
		}
	case "proxies":
		if ps, ok := obj["proxies"].([]interface{}); ok {
			for _, p := range ps {
				if pm, ok := p.(map[string]interface{}); ok {
					pm["pass"] = ""
				}
			}
		}
	}
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, out, 0600)
}

func (a *App) dataDirType() string {
	if dd, err := store.ResolveDataDir(); err == nil {
		return dd.Type
	}
	return "custom"
}

func dataDirFor(kind, customDir string) (string, error) {
	switch kind {
	case "default":
		return store.DefaultDataDir()
	case "portable":
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.Dir(exe), "data"), nil
	case "custom":
		if customDir == "" {
			return "", errors.New("custom dir required")
		}
		return customDir, nil
	default:
		return "", fmt.Errorf("unknown data dir kind %q", kind)
	}
}

func isWritable(dir string) bool {
	probe := filepath.Join(dir, ".probe")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false
	}
	if err := os.WriteFile(probe, []byte("x"), 0600); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

func randomKey32() ([]byte, error) {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	return k, nil
}

// removeDataDir deletes the files copied out of src during a migration so the
// move leaves no duplicate user data behind. It skips the same skipMigrate
// artifacts (sync repo, sync-config.json, bootstrap.json, .git) that copyDir
// left in place — those are not user config and must stay put.
func removeDataDir(src string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == src {
			return nil // keep the source directory itself
		}
		rel, _ := filepath.Rel(src, path)
		if skipMigrate(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if info.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if skipMigrate(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

// skipMigrate reports whether a path (relative to the data-dir root) should be
// excluded from a migration copy. Sync artifacts — the sync working repo, a
// legacy bare repo, and sync-config.json — live in the system default dir and
// are not user data; bootstrap.json is a startup pointer that always sits at
// <exe>/data. Any .git directory is skipped defensively: git object files are
// read-only, so copying them is slow and error-prone.
func skipMigrate(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if p == ".git" {
			return true
		}
	}
	switch parts[0] {
	case "sync-repo", "sync-repo.git", "sync-config.json", "bootstrap.json":
		return true
	}
	return false
}

func dirUnlockable(target string) bool {
	meta, err := credentials.ReadMeta(target)
	if err != nil || meta == nil {
		return true // no meta → new/empty dir is fine
	}
	probe := credentials.New(target, credentialKeychain())
	if err := probe.AutoUnlock(); err != nil {
		return false
	}
	return probe.Status().Unlocked
}

// ── Network Scanner tool (IP-range scan + per-host port scan) ──
// Scans run asynchronously; results stream back as "netscan:*" events
// carrying the scanId returned here.

// GetLocalSubnet returns the /24 subnet of the primary outbound interface
// (first three octets plus this machine's own last octet), so the frontend
// can prefill the IP-range inputs in Moba-style base + last-octet form.
func (a *App) GetLocalSubnet() (netscan.LocalSubnet, error) {
	return netscan.DetectLocalSubnet()
}

// StartIPScan scans [startIP, endIP] for alive hosts (TCP liveness, service
// ports, MAC from the ARP cache, reverse-DNS hostname). Returns the scan id.
func (a *App) StartIPScan(startIP, endIP string) (string, error) {
	return a.netscanManager.StartIPScan(startIP, endIP)
}

// StopIPScan cancels a running IP scan. A no-op for unknown/finished ids.
func (a *App) StopIPScan(scanId string) {
	a.netscanManager.Stop(scanId)
}

// StartPortScan scans one host's ports: the known-ports list when commonOnly
// is true, otherwise the inclusive range [startPort, endPort] (1-65535).
// workers caps the concurrent probes (<=0 uses the backend default).
// Returns the scan id.
func (a *App) StartPortScan(host string, commonOnly bool, startPort, endPort, workers int) (string, error) {
	return a.netscanManager.StartPortScan(host, commonOnly, startPort, endPort, workers)
}

// StopPortScan cancels a running port scan. A no-op for unknown/finished ids.
func (a *App) StopPortScan(scanId string) {
	a.netscanManager.Stop(scanId)
}

// ListCaptureInterfaces returns the interfaces that can be captured on,
// ordered with the most likely-to-work (real, non-loopback, has an IP) first.
// On Windows this is available without elevation; starting a capture is where
// an elevated worker may be spawned.
func (a *App) ListCaptureInterfaces() []packetcap.Interface {
	return packetcap.ListInterfaces()
}

// StartCapture begins a live packet capture on the selected interface with the
// given filter. When uniTerm runs unelevated it transparently spawns an
// elevated worker (runas) that does the raw-socket capture and streams packets
// back; an admin-rights prompt may appear unless the system suppresses UAC
// prompts. Returns the capture id.
func (a *App) StartCapture(cfg packetcap.CaptureConfig) (string, error) {
	return a.packetcapManager.Start(cfg)
}

// StopCapture stops the capture with the given id. A no-op for unknown or
// already-finished ids.
func (a *App) StopCapture(captureId string) {
	log.Writef("pktcap StopCapture called id=%q", captureId)
	a.packetcapManager.Stop(captureId)
}

// ListRemoteInterfaces enumerates the network interfaces of a remote Linux /
// macOS host over SSH (tcpdump host). user/password are inline credentials
// resolved by the frontend's credential dialog for a connection with nothing
// saved; they only fill empty fields (same semantics as tunnels).
func (a *App) ListRemoteInterfaces(connID, user, password string) ([]packetcap.Interface, error) {
	r, err := a.resolveRemoteSSH(connID, user, password)
	if err != nil {
		return nil, err
	}
	return packetcap.ListRemoteInterfaces(r)
}

// StartRemoteCapture begins a remote packet capture: it connects to the SSH
// host referenced by cfg.RemoteConnID, runs tcpdump there and streams the
// resulting frames back through the same capture pipeline as local captures.
// user/password are inline credentials resolved by the frontend for a
// connection with nothing saved (fill empty fields only). Returns the capture
// id.
func (a *App) StartRemoteCapture(cfg packetcap.CaptureConfig, user, password string) (string, error) {
	// Remote captures must carry the resolved SSH target before the manager
	// will accept them; resolve from the saved connection now.
	r, err := a.resolveRemoteSSH(cfg.RemoteConnID, user, password)
	if err != nil {
		return "", err
	}
	cfg.Remote = true
	cfg.SSHConfig = r
	return a.packetcapManager.Start(cfg)
}

// resolveRemoteSSH resolves a saved connection id into a ResolvedSSH dial
// target, applying the same "inline credentials only fill empty fields" rule as
// tunnels (withExitCredOverride) so a connection without saved credentials can
// still be used with a one-time password from the UI.
func (a *App) resolveRemoteSSH(connID, user, password string) (*packetcap.ResolvedSSH, error) {
	resolve, err := a.connResolver()
	if err != nil {
		return nil, fmt.Errorf("connections unavailable: %w", err)
	}
	// 远程抓包必须优先采用前端本次输入的账密（用户显式重新输入，往往是为了
	// 纠正连接里已存的旧/错误密码）。若沿用隧道“只填空缺”的 withExitCredOverride，
	// 连接里已存的密码会一直压过新输入值，导致输对也登录失败。
	resolve = withRemoteCredOverride(resolve, connID, user, password)
	cfg, ok := resolve(connID)
	if !ok {
		return nil, fmt.Errorf("remote connection %q not found", connID)
	}
	if cfg.Host == "" || cfg.User == "" {
		return nil, fmt.Errorf("remote connection %q has no host/user", connID)
	}
	return &packetcap.ResolvedSSH{
		Host:       cfg.Host,
		Port:       cfg.Port,
		User:       cfg.User,
		Password:   cfg.Password,
		AuthType:   cfg.AuthType,
		KeyPath:    cfg.KeyPath,
		KeyContent: cfg.KeyContent,
		IdentityID: cfg.IdentityId,
	}, nil
}

// withRemoteCredOverride prioritises the user/password supplied inline by the
// frontend over whatever the connection config already holds. This is the
// correct semantic for remote packet capture: the user dialogs in fresh
// credentials precisely to correct a stale/wrong password, so the new values
// must win. For key-based auth (password is not used) we never overwrite the
// password, only the user field.
func withRemoteCredOverride(resolve session.ConnResolver, exitID, user, password string) session.ConnResolver {
	return func(id string) (session.ConnectionConfig, bool) {
		cfg, ok := resolve(id)
		if !ok || id != exitID {
			return cfg, ok
		}
		if user != "" {
			cfg.User = user
		}
		isKey := cfg.AuthType == "key" || cfg.AuthType == "keyText"
		if password != "" && !isKey {
			cfg.Password = password
		}
		return cfg, true
	}
}

// firewallResolve resolves a saved connection id into a firewall.ResolvedSSH
// dial target, applying the same "inline credentials only fill empty fields"
// rule as remote captures. Called by every firewall bound method.
func (a *App) firewallResolve(connID, user, password string) (*firewall.ResolvedSSH, error) {
	resolve, err := a.connResolver()
	if err != nil {
		return nil, fmt.Errorf("connections unavailable: %w", err)
	}
	resolve = withRemoteCredOverride(resolve, connID, user, password)
	cfg, ok := resolve(connID)
	if !ok {
		return nil, fmt.Errorf("remote connection %q not found", connID)
	}
	if cfg.Host == "" || cfg.User == "" {
		return nil, fmt.Errorf("remote connection %q has no host/user", connID)
	}
	return &firewall.ResolvedSSH{
		Host:       cfg.Host,
		Port:       cfg.Port,
		User:       cfg.User,
		Password:   cfg.Password,
		AuthType:   cfg.AuthType,
		KeyPath:    cfg.KeyPath,
		KeyContent: cfg.KeyContent,
		IdentityID: cfg.IdentityId,
	}, nil
}

// FirewallProbe detects which firewall backend the remote host has and whether
// it is active. Returns an error wrapping firewall.ErrNotInstalled when neither
// firewalld nor ufw is present. user/password are inline credentials resolved
// by the frontend for a connection with nothing saved.
func (a *App) FirewallProbe(connID, user, password string) (*firewall.Status, error) {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return nil, err
	}
	ev := map[string]any{"host": r.Host}
	status, err := a.firewallManager.Probe(r)
	ev["status"] = status
	if err != nil {
		if errors.Is(err, firewall.ErrNotInstalled) {
			a.emit(firewall.EventError, map[string]any{"host": r.Host, "message": err.Error()})
		}
		return status, err
	}
	a.emit(firewall.EventStatus, ev)
	return status, nil
}

// FirewallSetEnabled turns the detected firewall on (enable) or off (disable).
func (a *App) FirewallSetEnabled(connID, user, password string, enable bool) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	if err := a.firewallManager.SetEnabled(r, enable); err != nil {
		return err
	}
	// Refresh status so the UI reflects the new active state.
	_, _ = a.FirewallProbe(connID, user, password)
	return nil
}

// FirewallSetAutoStart toggles whether the detected firewall starts on boot
// (systemctl enable/disable). It does not change the current runtime state or
// rules, so a lockout check is not needed.
func (a *App) FirewallSetAutoStart(connID, user, password string, enable bool) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	if err := a.firewallManager.SetAutoStart(r, enable); err != nil {
		return err
	}
	// Refresh status so the UI reflects the new auto-start state.
	_, _ = a.FirewallProbe(connID, user, password)
	return nil
}

// FirewallSaveConfig writes the desired port rules to the server's persistent
// configuration. For firewalld this deliberately does not reload the runtime
// configuration; FirewallApplyConfig performs that separate step.
func (a *App) FirewallSaveConfig(connID, user, password string, rules []firewall.PortRule) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	return a.firewallManager.SaveConfig(r, rules)
}

// FirewallApplyConfig reloads the persistent configuration into the running
// firewall after verifying that SSH cannot be locked out.
func (a *App) FirewallApplyConfig(connID, user, password string) error {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return err
	}
	return a.firewallManager.ApplyConfig(r)
}

// FirewallListRules returns the current port rules for display.
func (a *App) FirewallListRules(connID, user, password string) ([]firewall.PortRule, error) {
	r, err := a.firewallResolve(connID, user, password)
	if err != nil {
		return nil, err
	}
	return a.firewallManager.ListRules(r)
}

// autotestUpdate drives the full update pipeline (check → download → verify →
// apply → restart) unattended. It is inert unless UNITERM_UPDATE_AUTOTEST=1;
// combine with UNITERM_UPDATE_API_BASE pointing at a local release server to
// end-to-end test a locally built old/new version pair:
//
//	run 1 (old binary): check → download → apply → relaunch itself with the
//	                    same env, then quit
//	run 2 (new binary): check finds no newer version → log PASS → exit 0
//
// The verdict is observable in ~/.uniterm/uniterm.log:
//
//	[autotest] APPLIED vX → vY
//	[autotest] PASS: running latest vY
func (a *App) autotestUpdate() {
	time.Sleep(4 * time.Second) // let the app + event plumbing settle
	if a.window != nil {
		a.window.Hide() // defensive: headless e2e runs must not flash a window
	}

	log.Writef("[autotest] start, current=%s", Version)

	info, err := update.Check(Version, "github")
	if err != nil {
		log.Writef("[autotest] CHECK FAILED: %v", err)
		os.Exit(2)
	}
	if !info.HasUpdate {
		log.Writef("[autotest] PASS: running latest %s", info.Latest)
		os.Exit(0)
	}

	log.Writef("[autotest] update available: %s -> %s (%d assets)", Version, info.Latest, len(info.Assets))

	if _, err := updateManager.Download(info.Assets, func(p update.Progress) {
		log.Writef("[autotest] progress: %s received=%d total=%d", p.Phase, p.Received, p.Total)
	}); err != nil {
		log.Writef("[autotest] DOWNLOAD FAILED: %v", err)
		os.Exit(3)
	}
	log.Writef("[autotest] download verified, applying")

	if err := updateManager.Apply(func(p update.Progress) {
		log.Writef("[autotest] progress: %s", p.Phase)
	}); err != nil {
		log.Writef("[autotest] APPLY FAILED: %v", err)
		os.Exit(4)
	}

	log.Writef("[autotest] APPLIED %s -> %s; relaunching same env", Version, info.Latest)

	// Relaunch through the shared quit-then-spawn path: run 2 inherits the
	// full environment (including UNITERM_UPDATE_AUTOTEST) and starts only
	// after run 1 has released the single-instance lock. Spawning first
	// would make run 2 exit as a "second instance".
	relaunchPending.Store(true)
	a.app.Quit()
}

// TestConnection returns a short human-readable description on success, or a
// readable error (never echoing the password) on failure.
func (a *App) TestConnection(config session.ConnectionConfig) (string, error) {
	// SQLite carries a worker-local file in Host; confine it before any probe.
	if config.DBType == "sqlite" {
		host, err := a.confineSQLiteHost(config.Host)
		if err != nil {
			return "", err
		}
		config.Host = host
	}
	// Resolve identity / proxy references for the protocols that consume them
	// (ssh-family). No-ops when not configured.
	mc, err := a.materializeIdentity(config)
	if err != nil {
		return "", err
	}
	mc, err = a.materializeProxy(mc)
	if err != nil {
		return "", err
	}

	switch mc.Type {
	case "k8s":
		return a.testK8sConnection(mc)
	case "container":
		return a.testContainerConnection(mc)
	default:
		// Honor the jump-host tunnel exactly like a real session connect
		// (CreateSession): establish the local forward first, point the
		// probe at the listener, then tear the tunnel down when done.
		if mc.TunnelSSHConnID != "" {
			key := uuid.New().String()
			if err := a.setupJumpHostTunnel(key, mc.Type, &mc); err != nil {
				return "", err
			}
			defer a.tunnelService.Stop(key)
		}
		return session.ProbeConnection(mc)
	}
}

// testContainerConnection probes the container engine reachability. Reuses the
// same building blocks as ContainerConnect (NewProvider + ValidateRuntime), but
// without registering a persistent connection. For SSH transport it loads the
// referenced SSH connection from the store, materializes its identity, dials,
// and runs the runtime probe on the remote host.
func (a *App) testContainerConnection(config session.ConnectionConfig) (string, error) {
	if a.connectionStore == nil {
		return "", fmt.Errorf("connection store not initialized")
	}
	// A local probe runs the worker's container CLI, so it follows the same
	// transport rule as ContainerConnect. SSH probes are unaffected.
	if err := a.checkContainerTransport(config.ContainerTransport); err != nil {
		return "", err
	}
	rt := container.Runtime(config.ContainerRuntime)
	mode, err := container.ParseRunMode(config.ContainerRunMode)
	if err != nil {
		return "", err
	}

	if config.ContainerTransport == "local" {
		if mode.UsesSudo() && goruntime.GOOS != "linux" {
			return "", fmt.Errorf("sudo run mode is only supported for local container connections on Linux")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		runner := container.NewLocalRunnerWithMode(mode)
		if mode.UsesSudo() {
			if err := container.ValidateSudo(ctx, runner); err != nil {
				return "", err
			}
		}
		if err := container.ValidateRuntime(ctx, rt, runner); err != nil {
			return "", err
		}
		return fmt.Sprintf("container: %s engine reachable locally", rt), nil
	}

	// SSH transport: resolve the referenced SSH connection.
	if config.ContainerSSHConnID == "" {
		return "", fmt.Errorf("referenced SSH connection missing")
	}
	data, err := a.connectionStore.Load()
	if err != nil {
		return "", err
	}
	var sshCfg *session.ConnectionConfig
	for _, c := range data.Connections {
		if c.ID == config.ContainerSSHConnID {
			sshCfg = &c
			break
		}
	}
	if sshCfg == nil {
		return "", fmt.Errorf("referenced SSH connection not found: %s", config.ContainerSSHConnID)
	}
	if sshCfg.AuthType == "identity" {
		m, err := a.materializeIdentity(*sshCfg)
		if err != nil {
			return "", err
		}
		sshCfg = &m
	}

	// Mirror ContainerConnect: honor the referenced connection's own jump-host
	// tunnel before dialing through it.
	if sshCfg.TunnelSSHConnID != "" && a.tunnelService != nil {
		key := uuid.New().String()
		if err := a.setupJumpHostTunnel(key, "container", sshCfg); err != nil {
			return "", err
		}
		defer a.tunnelService.Stop(key)
	}

	client, err := session.DialSSHClient(*sshCfg)
	if err != nil {
		return "", fmt.Errorf("container over ssh: %w", err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	runner := container.NewSSHRunnerWithMode(client, mode)
	if mode.UsesSudo() {
		if err := container.ValidateSudo(ctx, runner); err != nil {
			return "", err
		}
	}
	if err := container.ValidateRuntime(ctx, rt, runner); err != nil {
		return "", err
	}
	return fmt.Sprintf("container: %s engine reachable via ssh %s@%s", rt, sshCfg.User, sshCfg.Host), nil
}

// testK8sConnection probes the kubernetes apiserver by building a client from
// the kubeconfig (lazy, no I/O) and issuing a GET /version. Reuses ConnectWith /
// Request / Disconnect so auth, tunnel dial override and TLS all behave exactly
// like a real K8sConnect. An incorrect cluster name or credentials surface as
// a non-2xx status or a dial error.
func (a *App) testK8sConnection(config session.ConnectionConfig) (string, error) {
	if a.k8sManager == nil {
		return "", fmt.Errorf("k8s manager not initialized")
	}

	sourceIsPath := config.K8sConfigInline == ""
	source := config.K8sConfigInline
	if sourceIsPath {
		source = config.K8sConfigPath
	}
	raw, err := a.readKubeconfigSource(source, sourceIsPath)
	if err != nil {
		return "", err
	}
	contextName := config.K8sContext
	tunnelID := config.TunnelSSHConnID

	if tunnelID == "" {
		opts := k8s.ConnectOptions{}
		if config.ProxyId != "" {
			// The "system" sentinel resolves against the apiserver target, so
			// fill Host/Port from the kubeconfig when the form left them empty.
			if config.Host == "" || config.Port == 0 {
				if kc, err := k8s.ParseBytes(raw); err == nil {
					if host, port, err := k8sContextServerAddr(kc, contextName); err == nil {
						config.Host, config.Port = host, port
					}
				}
			}
			mc, err := a.materializeProxy(config)
			if err != nil {
				return "", err
			}
			if mc.Proxy != nil {
				opts.DialOverride = session.ProxyDialFunc(mc.Proxy)
			}
		}
		connID, err := a.k8sManager.ConnectWith(raw, contextName, opts)
		if err != nil {
			return "", err
		}
		defer a.k8sManager.Disconnect(connID)
		return a.probeK8sAPIServer(connID, contextName)
	}

	// SSH tunnel for k8s (mirrors K8sConnect).
	if a.tunnelService == nil || a.connectionStore == nil {
		return "", fmt.Errorf("tunnel service or connection store not initialized")
	}

	kc, err := k8s.ParseBytes(raw)
	if err != nil {
		return "", fmt.Errorf("kubeconfig: %w", err)
	}
	ctxName := contextName
	if ctxName == "" {
		ctxName = kc.CurrentContext
	}
	ctxEntry, ok := kc.Contexts[ctxName]
	if !ok {
		return "", fmt.Errorf("context %q not found", ctxName)
	}
	cluster, ok := kc.Clusters[ctxEntry.Cluster]
	if !ok {
		return "", fmt.Errorf("cluster %q not found", ctxEntry.Cluster)
	}
	targetHost, targetPort, err := k8s.ParseServerAddr(cluster.Server)
	if err != nil {
		return "", fmt.Errorf("parse apiserver url: %w", err)
	}

	tunnelKey := uuid.New().String()
	tunnelConfig := config
	tunnelConfig.Host, tunnelConfig.Port = targetHost, targetPort
	if err := a.setupJumpHostTunnel(tunnelKey, "k8s", &tunnelConfig); err != nil {
		return "", err
	}
	localPort := tunnelConfig.Port

	var dialer net.Dialer
	dialOverride := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", k8s.LocalAddr(localPort))
	}
	onClose := func() { a.tunnelService.Stop(tunnelKey) }
	connID, err := a.k8sManager.ConnectWith(raw, contextName, k8s.ConnectOptions{
		PresetID:     tunnelKey,
		DialOverride: dialOverride,
		OnClose:      onClose,
	})
	if err != nil {
		a.tunnelService.Stop(tunnelKey)
		return "", err
	}
	defer a.k8sManager.Disconnect(connID)
	return a.probeK8sAPIServer(connID, contextName)
}

// probeK8sAPIServer issues a GET /version on an existing k8s connection and maps
// the result to a readable success/failure.
func (a *App) probeK8sAPIServer(connID, contextName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	status, _, err := a.k8sManager.Request(ctx, connID, "GET", "/version", nil, "")
	if err != nil {
		return "", fmt.Errorf("k8s apiserver: %w", err)
	}
	if status >= 400 {
		label := contextName
		if label == "" {
			label = "current context"
		}
		return "", fmt.Errorf("k8s apiserver (%s) returned HTTP %d", label, status)
	}
	label := contextName
	if label == "" {
		label = "current context"
	}
	return fmt.Sprintf("k8s: connected to apiserver (context %q)", label), nil
}
