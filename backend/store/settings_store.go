package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ys-ll/uniterm/backend/utils"
)

const settingsFileName = "settings.json"

func boolPtr(b bool) *bool    { return &b }
func intPtr(i int) *int       { return &i }
func strPtr(s string) *string { return &s }

type TerminalSettings struct {
	Theme             string `json:"theme"`
	FontFamily        string `json:"fontFamily"`
	FontSize          int    `json:"fontSize"`
	SelectionAction   string `json:"selectionAction"`
	RightClickAction  string `json:"rightClickAction"`
	MiddleClickAction string `json:"middleClickAction"`
	// MultilinePaste controls multi-line paste protection (issue #1370):
	// "confirm" opens an editable preview dialog before multi-line clipboard
	// content is written to the terminal, "direct" pastes without asking.
	// Empty means the frontend falls back to "confirm".
	MultilinePaste   string `json:"multilinePaste,omitempty"`
	MaxHistoryLines  int    `json:"maxHistoryLines"`
	SmartCompletion  *bool  `json:"smartCompletion"`
	SuggestionPopup  *bool  `json:"suggestionPopup"`
	InlineHint       *bool  `json:"inlineHint"`
	AiTranscription  *bool  `json:"aiTranscription"`
	HighlightEnabled *bool  `json:"highlightEnabled"`
	// HighlightColors maps a highlight category (url, host, path, …) to an
	// ANSI palette key (blue, brightBlue, red, …). Missing categories use the
	// frontend defaults.
	HighlightColors map[string]string `json:"highlightColors,omitempty"`
	// SuggestionMinChars: suggestions stay silent until this many characters
	// are on the line (issue #576). 0/absent reads as 1 on the frontend.
	SuggestionMinChars int `json:"suggestionMinChars,omitempty"`
	// SuggestionShowBuiltin / SuggestionShowHistory / SuggestionShowQuickCommand
	// control whether the suggestion popup includes built-in command
	// completions, history entries and quick commands (issue #1942). Pointer +
	// omitempty so older settings.json files still load; the frontend defaults
	// all three to true.
	SuggestionShowBuiltin      *bool `json:"suggestionShowBuiltin,omitempty"`
	SuggestionShowHistory      *bool `json:"suggestionShowHistory,omitempty"`
	SuggestionShowQuickCommand *bool `json:"suggestionShowQuickCommand,omitempty"`
	// CursorBlink controls xterm.js's cursor blink. Pointer + omitempty so
	// settings.json written by older builds (which lack this field) still
	// load; the frontend falls back to `true` when nil, matching the
	// pre-existing default behaviour.
	CursorBlink *bool `json:"cursorBlink,omitempty"`
	// CtrlWheelZoom enables Ctrl/Cmd + mouse wheel font zoom. Pointer +
	// omitempty so older settings.json files (which lack this field) still
	// load; the frontend defaults to `true` when nil, preserving the existing
	// behaviour (issue #671 lets users disable it for scroll-sensitive mice).
	CtrlWheelZoom *bool `json:"ctrlWheelZoom,omitempty"`
	// PasswordPromptOffer shows the "fill password" offer when an SSH shell
	// prints a sudo/su/doas password prompt. Pointer + omitempty so older
	// settings.json files still load; the frontend defaults to true when nil.
	PasswordPromptOffer *bool `json:"passwordPromptOffer,omitempty"`
	// SessionLogDir overrides the default directory used for session
	// output logs (issue #227). Empty means: use the OS-appropriate
	// default under ~/Documents/uniTerm/logs.
	SessionLogDir string `json:"sessionLogDir,omitempty"`
	// ZmodemDownloadDir is the device-local default directory for files
	// received with sz. Empty preserves the directory picker behavior.
	ZmodemDownloadDir string `json:"zmodemDownloadDir,omitempty"`
	// SftpDownloadDir is the device-local default directory for SFTP
	// downloads. When set, downloads save straight into it without opening
	// the directory picker. Empty preserves the picker behavior.
	SftpDownloadDir string `json:"sftpDownloadDir,omitempty"`
	// ZmodemIdleTimeoutSec is the rz/sz idle watchdog in seconds (frontend
	// clamps to 5-600, default 20). Zero means the frontend falls back to
	// its default — omitempty so older settings.json files still load.
	ZmodemIdleTimeoutSec int `json:"zmodemIdleTimeoutSec,omitempty"`
	// SessionLogFilename controls names for new output logs. Supported tokens:
	// %S session name, %H host, %Y year, %M month, %D day, %h hour, %m minute.
	SessionLogFilename string `json:"sessionLogFilename,omitempty"`
	// SessionLogAutoStart, when true, starts the session output log
	// automatically when a session registers with a panel (new tab or
	// reconnect). Pointer + omitempty so older settings.json files (which
	// lack this field) still load; the frontend defaults to false when
	// nil, preserving manual per-panel logging.
	SessionLogAutoStart *bool `json:"sessionLogAutoStart,omitempty"`
	// SessionLogTimestamps, when true, prefixes each non-empty session log
	// line with the local date and time. Pointer + omitempty so older
	// settings.json files still load; the frontend defaults to false when
	// nil.
	SessionLogTimestamps *bool `json:"sessionLogTimestamps,omitempty"`
	// WordSeparator overrides xterm.js's double-click word-selection
	// separators. Empty means the frontend falls back to its built-in
	// default. Mirrors the `wordSeparator` Terminal option.
	WordSeparator string `json:"wordSeparator,omitempty"`
	// FallbackFont is the secondary font family for glyphs the primary font
	// lacks (most useful for CJK). Empty means no explicit fallback.
	FallbackFont string `json:"fallbackFont,omitempty"`
	// FontWeight is the CSS weight of regular terminal text. Pointer +
	// omitempty so older settings.json files still load; the frontend
	// defaults to 400 when nil.
	FontWeight *int `json:"fontWeight,omitempty"`
	// CursorStyle is the focused-terminal cursor shape (block/underline/bar).
	// Empty means the frontend falls back to `block`.
	CursorStyle string `json:"cursorStyle,omitempty"`
	// MinimumContrast is xterm's text/background contrast boost (1 = off).
	// Pointer + omitempty so older settings.json files still load; the
	// frontend defaults to 4.5 when nil.
	MinimumContrast *float64 `json:"minimumContrast,omitempty"`
	// FollowTerminalPath keeps the file sidebar synced with the active
	// terminal's working directory by default. Pointer + omitempty so older
	// settings.json files still load; the frontend defaults to false when nil.
	FollowTerminalPath *bool `json:"followTerminalPath,omitempty"`
	// ShowLineNumbers / ShowTimestamps toggle the gutter columns in front of
	// the terminal. Pointer + omitempty so settings.json written by older
	// builds (which lack these fields) still loads; the frontend defaults
	// to false when nil.
	ShowLineNumbers *bool `json:"showLineNumbers,omitempty"`
	ShowTimestamps  *bool `json:"showTimestamps,omitempty"`
	// TimestampFormat renders the gutter time column (e.g. "HH:mm:ss").
	// Empty means the frontend falls back to its built-in default.
	TimestampFormat string `json:"timestampFormat,omitempty"`
	// ClearToScrollback controls what a clear-screen sequence (ED2, e.g. the
	// shell's `clear`) does (issue #1551). Pointer + omitempty so settings.json
	// written by older builds still loads; nil means true (the frontend
	// default): scroll the viewport into the scrollback before clearing,
	// preserving history, and strip ED3 (erase scrollback) so remote output
	// can never wipe the scrollback. false is standard terminal behaviour:
	// ED2 wipes only the screen and ED3 passes through, so erase-scrollback
	// sequences (e.g. a `clear && printf '\e[3J'` alias) clear the history.
	ClearToScrollback *bool `json:"clearToScrollback,omitempty"`
}

// TerminalThemeColors mirrors xterm.js's ITheme shape: the 4 base colors
// plus the 16 ANSI colors, all as hex strings.
type TerminalThemeColors struct {
	Background    string `json:"background"`
	Foreground    string `json:"foreground"`
	Cursor        string `json:"cursor"`
	Selection     string `json:"selection"`
	Black         string `json:"black"`
	Red           string `json:"red"`
	Green         string `json:"green"`
	Yellow        string `json:"yellow"`
	Blue          string `json:"blue"`
	Magenta       string `json:"magenta"`
	Cyan          string `json:"cyan"`
	White         string `json:"white"`
	BrightBlack   string `json:"brightBlack"`
	BrightRed     string `json:"brightRed"`
	BrightGreen   string `json:"brightGreen"`
	BrightYellow  string `json:"brightYellow"`
	BrightBlue    string `json:"brightBlue"`
	BrightMagenta string `json:"brightMagenta"`
	BrightCyan    string `json:"brightCyan"`
	BrightWhite   string `json:"brightWhite"`
}

// CustomTerminalTheme is a user-defined terminal color scheme, stored
// alongside (not inside) TerminalSettings since a theme is a reusable
// resource, not a single terminal session's property.
type CustomTerminalTheme struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Type   string              `json:"type"` // "dark" | "light"
	Colors TerminalThemeColors `json:"colors"`
}

type AIModelConfig struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Icon is a brand-icon key shown for this model configuration.
	Icon string `json:"icon,omitempty"`
	// Enabled controls whether the model appears in the AI chat model picker.
	// Pointer + omitempty so older configs without the field load as enabled.
	Enabled *bool  `json:"enabled,omitempty"`
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseURL"`
	Model   string `json:"model"`
	// Models holds every model name selected for this configuration; Model
	// mirrors the first entry for older readers. Empty means a legacy single
	// model configuration where Models is absent.
	Models   []string `json:"models,omitempty"`
	Protocol string   `json:"protocol"`
	// ChatGPTAccountID is an opaque local account reference; OAuth credentials
	// remain in the OS keychain rather than in persisted frontend settings.
	ChatGPTAccountID string `json:"chatGPTAccountID,omitempty"`
	// CopilotAccountID is an opaque runtime-owned account reference; Copilot
	// credentials remain in the Copilot profile and are never stored here.
	CopilotAccountID string `json:"copilotAccountID,omitempty"`
	// UserAgent overrides the HTTP User-Agent for this model's API calls.
	// Empty means the frontend/protocol default.
	UserAgent string `json:"userAgent,omitempty"`
	// ProxyId references a saved outbound proxy (proxies.json) used for all
	// HTTP traffic to this model's BaseURL. Empty = direct connection.
	ProxyID string `json:"proxyId,omitempty"`
	// SessionHeader names an HTTP header that each request to this model's
	// BaseURL carries with the current chat session's ID as the value —
	// for gateways that do prompt caching / sticky routing per session
	// (issue #1170). Empty = no such header.
	SessionHeader         string `json:"sessionHeader,omitempty"`
	RequestTimeoutSeconds int    `json:"requestTimeoutSeconds,omitempty"`
}

type AISettings struct {
	RetryCount           *int   `json:"retryCount,omitempty"`
	RetryIntervalSeconds *int   `json:"retryIntervalSeconds,omitempty"`
	MaxTurns             *int   `json:"maxTurns"`
	AutoCompact          *bool  `json:"autoCompact,omitempty"`
	ContextTokenBudget   int    `json:"contextTokenBudget,omitempty"`
	SummaryModelID       string `json:"summaryModelId,omitempty"`
	// UserMessageStyle controls how user messages render in the AI panel:
	// "" (plain, default) keeps the shared left-aligned full-width layout,
	// "bubble" right-aligns a content-sized chat bubble (issue #1478).
	UserMessageStyle string `json:"userMessageStyle,omitempty"`
	// SendKey selects the AI-panel send shortcut: "enter" (default) sends on
	// Enter, "ctrl-enter" sends on Ctrl/Cmd+Enter and Enter inserts a newline.
	SendKey string          `json:"sendKey,omitempty"`
	Models  []AIModelConfig `json:"models"`
	// Read only for migration to local_state.json. New clients omit this field.
	ActiveModelID string `json:"activeModelId,omitempty"`
}

// MCPSettings configures the external-agent MCP server endpoint. Pointer on
// AppSettings + omitempty so settings.json written by older builds still
// loads; nil means "feature off with defaults". The former per-group tool
// toggles ("tools" in old settings.json) are gone — all tools are available
// and side effects are governed by the approval policy alone; the stale
// field is ignored on load.
type MCPSettings struct {
	// Enabled starts the Streamable HTTP endpoint on launch.
	Enabled bool `json:"enabled"`
	// AllowRemote opts into listening on all interfaces (IPv4 and, when
	// available, IPv6) and accepting non-local Host headers, including
	// requests forwarded over SSH. Defaults to false so existing installations
	// stay loopback-only.
	AllowRemote bool `json:"allowRemote,omitempty"`
	// AllowedHosts restricts Host header values accepted while AllowRemote is
	// enabled: hostnames (case-insensitive) or "*.example.com" wildcards.
	// Loopback names and IP literals are always accepted; an empty list keeps
	// the permissive remote behaviour.
	AllowedHosts []string `json:"allowedHosts,omitempty"`
	// AllowedOrigins lists extra browser Origin values accepted besides
	// same-origin requests (scheme + host, e.g. "http://localhost:3000").
	// Entries with a path, credentials or wildcards are ignored.
	AllowedOrigins []string `json:"allowedOrigins,omitempty"`
	// Port for the HTTP listener; 0 = DefaultPort.
	Port int `json:"port,omitempty"`
	// Policy is the approval policy: confirm_write (default) / confirm_all /
	// confirm_dangerous / bypass. Unknown or empty values fall back to
	// confirm_write when the policy is evaluated (mcpPolicy in app_mcp.go).
	Policy string `json:"policy,omitempty"`
	// ExecMode selects which terminal-execution toolset the MCP server
	// exposes: "background" (default, non-PTY SSH exec with real exit codes)
	// or "foreground" (types into any live terminal, screen-resolved output,
	// plus capture/send-key tools). The user picks the mode — the agent never
	// chooses at call time. Unknown or empty values fall back to background
	// (mcpExecMode in app_mcp.go). Takes effect on the next MCP server start
	// (StartMCP runs after every SaveLocalState).
	ExecMode string `json:"execMode,omitempty"`
	// FocusNewTab controls whether foreground MCP sessions switch focus to the
	// newly opened terminal tab. Defaults to false so MCP connect calls open
	// silently in the tab bar without interrupting the user's active tab.
	FocusNewTab bool `json:"focusNewTab,omitempty"`
	// FocusOnApproval temporarily keeps the app window on top and brings it to
	// the front while an MCP approval request is pending. Defaults to true when
	// unset (nil) so existing saved configs keep the safe default.
	FocusOnApproval *bool `json:"focusOnApproval,omitempty"`
	// MaxConcurrentCommands applies independently to the global background command
	// and foreground job budgets. 0 uses the default; valid limits are 1–64.
	MaxConcurrentCommands int `json:"maxConcurrentCommands,omitempty"`
}

// IsFocusOnApproval reports whether approval requests should raise and
// temporarily keep the window topmost. Nil means enabled (default).
func (m MCPSettings) IsFocusOnApproval() bool {
	return m.FocusOnApproval == nil || *m.FocusOnApproval
}

// DefaultMCPSettings is the off-by-default MCP block for settings.json.
func DefaultMCPSettings() MCPSettings {
	focusOnApproval := true
	return MCPSettings{
		Enabled:               false,
		Policy:                "confirm_write",
		ExecMode:              "background",
		FocusNewTab:           false,
		FocusOnApproval:       &focusOnApproval,
		MaxConcurrentCommands: utils.CommandLimitDefault,
	}
}

type KeyBinding struct {
	Ctrl  bool   `json:"ctrl"`
	Meta  bool   `json:"meta"`
	Shift bool   `json:"shift"`
	Alt   bool   `json:"alt"`
	Key   string `json:"key"`
}

type AppSettings struct {
	Theme string `json:"theme"`
	// ThemeColorPreset selects a preset accent palette ("default", "red",
	// "orange", "yellow", "green", "cyan", "blue", "purple", "pink", "brown") that the
	// frontend expands into a full light/dark palette. Empty means "default".
	// Stored per device on purpose — settings.json is not synced.
	ThemeColorPreset string `json:"themeColorPreset,omitempty"`
	// ThemeCustomColor is the #rrggbb seed color used when ThemeColorPreset
	// is "custom". Empty means the frontend default (#3b82f6).
	ThemeCustomColor string `json:"themeCustomColor,omitempty"`
	Language         string `json:"language"`
	// UiFontSize is the UI design baseline in px (how large "normal" text
	// renders): the rem root derives from it as uiFontSize/12*16. Pointer +
	// omitempty so settings.json written by older builds still loads; nil
	// means "use the platform default" (14 on macOS, 12 elsewhere). Stored
	// per device on purpose — settings.json is not synced.
	UiFontSize *int `json:"uiFontSize,omitempty"`
	// UiFontFamily is the primary font family shown across the app interface
	// (a single family name picked from GetAllFonts, applied as the --font-ui
	// CSS variable). Pointer + omitempty so settings.json written by older
	// builds still loads; nil/empty means "use the built-in default stack".
	// Stored per device on purpose — settings.json is not synced.
	UiFontFamily *string `json:"uiFontFamily,omitempty"`
	// UiFallbackFont fills in glyphs the UI font lacks (typically CJK).
	// Same semantics as UiFontFamily; nil/empty means none.
	UiFallbackFont *string `json:"uiFallbackFont,omitempty"`
	// UiMonoFontFamily is the monospace font shown in UI code blocks, log
	// output, host addresses and other --font-mono surfaces (a single family
	// name picked from GetAllFonts). Pointer + omitempty so settings.json
	// written by older builds still loads; nil/empty means "use the built-in
	// default" (JetBrains Mono Variable). Stored per device on purpose —
	// settings.json is not synced.
	UiMonoFontFamily *string `json:"uiMonoFontFamily,omitempty"`
	// UiControlRadius is the corner-radius level for UI controls (buttons,
	// inputs, tags) on a 0-12 scale, converted to rem (value/16) for --radius-sm. Pointer +
	// omitempty so settings.json written by older builds still loads; nil
	// means the default (6). Stored per device on purpose.
	UiControlRadius *int `json:"uiControlRadius,omitempty"`
	// UiPanelRadius is the corner-radius level for panels, cards and dialogs
	// on a 0-12 scale, converted to rem (value/16) for --radius-md/--radius-lg. Same semantics as
	// UiControlRadius; nil means the default (8).
	UiPanelRadius   *int                  `json:"uiPanelRadius,omitempty"`
	Terminal        TerminalSettings      `json:"terminal"`
	AI              AISettings            `json:"ai"`
	Keyboard        map[string]KeyBinding `json:"keyboard"`
	AutoCheckUpdate *bool                 `json:"autoCheckUpdate"`
	// UpdateSource selects where update checks and downloads come from:
	// "auto" (default, picks by UI language with fallback), "github" or
	// "gitee" (domestic mirror). Pointer + omitempty so settings.json written
	// by older builds still load; nil means "auto".
	UpdateSource   *string `json:"updateSource,omitempty"`
	CloseTabPrompt *bool   `json:"closeTabPrompt"`
	CloseAppPrompt *bool   `json:"closeAppPrompt"`
	// RestoreTabsPrompt gates the "reopen last session's tabs" prompt at
	// startup (issue #937). Pointer + omitempty so settings.json written by
	// older builds still loads; nil means "on" (frontend default).
	RestoreTabsPrompt *bool         `json:"restoreTabsPrompt,omitempty"`
	SFTPBookmarks     SFTPBookmarks `json:"sftpBookmarks"`
	// SftpTransferPanelVisible remembers whether the SFTP transfer panel was
	// last left visible. Pointer + omitempty so settings.json written by older
	// builds (which lack this field) still load; nil means "use the frontend
	// default" (hidden).
	SftpTransferPanelVisible *bool                 `json:"sftpTransferPanelVisible,omitempty"`
	CustomTerminalThemes     []CustomTerminalTheme `json:"customTerminalThemes"`
	DefaultLocalShell        string                `json:"defaultLocalShell"`
	// GitBashPath is an optional user-supplied Git for Windows location (the
	// install directory or bash.exe itself, e.g. a scoop install). Resolved on
	// Windows when listing the available local shells.
	GitBashPath    string `json:"gitBashPath,omitempty"`
	// TabCloseButton controls which side of a tab renders the close (×)
	// button: "auto" (follow OS: left on macOS, right elsewhere), "left",
	// or "right". Empty falls back to "auto" on the frontend.
	TabCloseButton string `json:"tabCloseButton"`
	// ShowTabShortcutHints toggles the per-tab numeric shortcut hint
	// (e.g. Ctrl+1) on the tab itself. Pointer + omitempty so settings.json
	// written by older builds (which lack this field) still loads; the
	// frontend defaults to `true` when nil.
	ShowTabShortcutHints *bool `json:"showTabShortcutHints,omitempty"`
	// ShowTrayIcon toggles the system tray icon (macOS menu bar status item).
	// Pointer + omitempty so settings.json written by older builds still
	// loads; nil means "show" (the frontend default).
	ShowTrayIcon *bool `json:"showTrayIcon,omitempty"`
	// MinimizeToTray sends the minimize button to the tray instead of the
	// taskbar (issue #1556): tabs and sessions keep running, restore via the
	// tray icon — which is forced on while this is enabled so the hidden
	// window stays recoverable. Pointer + omitempty so settings.json written
	// by older builds still loads; nil means "off" (minimise as usual).
	MinimizeToTray *bool `json:"minimizeToTray,omitempty"`
	// CloseToTray hides the main window to the tray instead of quitting when
	// it is closed; exit fully from the tray menu. Windows desktop only.
	CloseToTray bool `json:"closeToTray,omitempty"`
	// HostListMenuStyle selects how the host list opens the connection
	// menu: "button" (hover buttons) or "rightclick". Empty means the
	// frontend falls back to `button`.
	HostListMenuStyle string `json:"hostListMenuStyle,omitempty"`
	// NewTabAction selects what the tab bar's "+" button (and the
	// newConnection shortcut) opens: "startPage" or "localTerminal".
	// Empty means the frontend falls back to "startPage".
	NewTabAction string `json:"newTabAction,omitempty"`
	// ConnectionsDisplayMode selects the connections panel list density:
	// "full" (each connection shows a subtitle line) or "compact"
	// (single-line rows). Empty means the frontend falls back to "full".
	ConnectionsDisplayMode string `json:"connectionsDisplayMode,omitempty"`
	// Display style of the quick-commands panel ("list"/"buttons"); the
	// frontend owns the fallback when empty.
	QuickCommandsDisplayMode string `json:"quickCommandsDisplayMode,omitempty"`
	// MonitorSections toggles which monitor sections are enabled (basic/
	// cpu/allCpu/memory/disk/allDisk/network). Disabled sections are hidden
	// in the UI and skipped by the monitor poll loop. Nil means "use the
	// frontend defaults" (everything enabled).
	MonitorSections map[string]bool `json:"monitorSections,omitempty"`
	// SidebarTabs toggles which connection-sidebar tab icons are visible,
	// keyed by view id (see SIDEBAR_TAB_ORDER in the frontend).
	// "connections" is always shown in the UI and never hidden. Pointer +
	// omitempty so settings.json written by older builds (which lack this
	// field) still load; a nil map means "use the frontend defaults"
	// (everything visible).
	SidebarTabs map[string]bool `json:"sidebarTabs,omitempty"`
	// PanelLocations maps a sidebar view id to its dock position:
	// "sidebar", "right" or "bottom". Nil means "use the frontend defaults"
	// (PANEL_LOCATION_DEFAULTS).
	PanelLocations map[string]string `json:"panelLocations,omitempty"`
	// PanelOrder is the global tab order across both docks (view ids);
	// views absent from the list append in default order.
	PanelOrder []string `json:"panelOrder,omitempty"`
	// StartPage controls which blocks (search/favorites/recent/groups) the
	// start page shows and in what order. Pointer + omitempty so
	// settings.json written by older builds (which lack this field) still
	// loads; a nil value means "use the frontend defaults" (everything
	// visible, search → favorites → recent → groups).
	StartPage *StartPageSettings `json:"startPage,omitempty"`
	// AutoSwitchToFilesOnConnect automatically switches the left sidebar to
	// the Files view after opening a file-capable connection (SSH/WSL/local).
	// Pointer + omitempty so older settings.json files still load; the
	// frontend defaults to false when nil.
	AutoSwitchToFilesOnConnect *bool `json:"autoSwitchToFilesOnConnect,omitempty"`
}

type SFTPBookmarks struct {
	LocalPaths  []string `json:"localPaths"`
	RemotePaths []string `json:"remotePaths"`
}

// StartPageSettings controls the layout of the new-tab start page: which
// blocks (search/favorites/recent/groups) are visible and in what order.
// Block ids are strings rather than a typed enum so hand-edited or
// cross-version settings.json files degrade gracefully (unknown ids are
// ignored by the frontend).
type StartPageSettings struct {
	Visible map[string]bool `json:"visible,omitempty"`
	Order   []string        `json:"order,omitempty"`
	// ShowLogo toggles the brand line above the start page's search box.
	// Pointer + omitempty so settings.json written by older builds (which
	// lack this field) still loads; nil means "show" (the frontend default).
	ShowLogo *bool `json:"showLogo,omitempty"`
}

type SettingsStore struct {
	configDir     string
	passwordStore PasswordStore
	mu            sync.Mutex // serializes Save + Load migration writes (STORE-05/06).
	lastSavedHash string     // F-105 skip state (pre-encryption content hash)
}

func NewSettingsStore(configDir string) (*SettingsStore, error) {
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, err
	}
	return &SettingsStore{configDir: configDir}, nil
}

func (s *SettingsStore) SetPasswordStore(ps PasswordStore) {
	s.passwordStore = ps
}

func (s *SettingsStore) filePath() string {
	return filepath.Join(s.configDir, settingsFileName)
}

func (s *SettingsStore) Save(settings AppSettings) error {
	return s.save(settings, false)
}

// ForceSave rewrites the file even when the content hash matches the
// seeded state. Used by re-keying: the plaintext is unchanged, so the
// F-105 hash-skip would otherwise swallow the re-encryption and leave
// the file under the old key.
func (s *SettingsStore) ForceSave(settings AppSettings) error {
	return s.save(settings, true)
}

func (s *SettingsStore) save(settings AppSettings, force bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Deep-copy models so we don't mutate the caller's backing array
	models := make([]AIModelConfig, len(settings.AI.Models))
	copy(models, settings.AI.Models)

	settings.AI.Models = models
	settings.AI.RetryCount = normalizeAIRetryValue(settings.AI.RetryCount, defaultAIRetryCount, 10)
	settings.AI.RetryIntervalSeconds = normalizeAIRetryValue(settings.AI.RetryIntervalSeconds, defaultAIRetryInterval, 3600)
	// Shared Save envelope (filestore.go): hash-skip, encrypt, atomic write.
	skip := s.lastSavedHash
	if force {
		// Re-keying saves unchanged plaintext under a new key — the
		// F-105 hash-skip would otherwise swallow the rewrite.
		skip = forceWrite
	}
	h, err := saveEncryptedFile(settingsFileName, s.filePath(), &settings, s.passwordStore, skip)
	s.lastSavedHash = h
	return err
}

func (s *SettingsStore) Load() (AppSettings, error) {
	// filePath is immutable after construction, so read it without the lock.
	// Disk I/O on the settings file can be slow (cold cache, encrypted FS);
	// holding the mutex across os.ReadFile would block every concurrent Save.
	path := s.filePath()
	settings, res, hash, existed, err := loadEncryptedFile[AppSettings](settingsFileName, path, s.passwordStore)
	if !existed {
		return defaultSettings(), nil
	}
	if err != nil {
		if errors.Is(err, errUnparseableConfig) {
			// STORE-09: the corrupt file was quarantined before falling back
			// to defaults so the next Save doesn't silently overwrite the
			// user's prior data.
			return defaultSettings(), nil
		}
		return AppSettings{}, err
	}
	needsSave := res.Plaintext > 0 // legacy plaintext — re-save will encrypt
	if retryCount := normalizeAIRetryValue(settings.AI.RetryCount, defaultAIRetryCount, 10); settings.AI.RetryCount != retryCount {
		settings.AI.RetryCount = retryCount
		needsSave = true
	}
	if interval := normalizeAIRetryValue(settings.AI.RetryIntervalSeconds, defaultAIRetryInterval, 3600); settings.AI.RetryIntervalSeconds != interval {
		settings.AI.RetryIntervalSeconds = interval
		needsSave = true
	}
	// Default autoCheckUpdate to true if not present
	if settings.AutoCheckUpdate == nil {
		settings.AutoCheckUpdate = boolPtr(true)
		needsSave = true
	}
	// Default updateSource to "auto" if not present
	if settings.UpdateSource == nil {
		settings.UpdateSource = strPtr("auto")
		needsSave = true
	}
	// Default maxTurns when missing (older settings.json files predating the
	// multi-model AI block, or hand-edited files). Pointer + backfill so the
	// stored copy always carries an explicit value.
	if settings.AI.MaxTurns == nil {
		settings.AI.MaxTurns = intPtr(defaultMaxTurns)
		needsSave = true
	}
	// Legacy 'deep-blue' app theme was removed: migrate it to the dark base
	// with the blue color preset so existing users keep the navy look.
	if settings.Theme == "deep-blue" {
		settings.Theme = "dark"
		if settings.ThemeColorPreset == "" || settings.ThemeColorPreset == "default" {
			settings.ThemeColorPreset = "blue"
		}
		needsSave = true
	}
	if settings.UiFontSize == nil {
		n := defaultUiFontSize()
		settings.UiFontSize = &n
		needsSave = true
	}
	if settings.UiControlRadius == nil || *settings.UiControlRadius < 0 || *settings.UiControlRadius > maxUiRadius {
		settings.UiControlRadius = intPtr(defaultUiControlRadius)
		needsSave = true
	}
	if settings.UiPanelRadius == nil || *settings.UiPanelRadius < 0 || *settings.UiPanelRadius > maxUiRadius {
		settings.UiPanelRadius = intPtr(defaultUiPanelRadius)
		needsSave = true
	}
	if settings.CloseTabPrompt == nil {
		settings.CloseTabPrompt = boolPtr(true)
		needsSave = true
	}
	if settings.CloseAppPrompt == nil {
		settings.CloseAppPrompt = boolPtr(true)
		needsSave = true
	}
	if needsSave {
		// Force: the legacy-plaintext case changes nothing in the plaintext
		// content, so the hash-skip would swallow the lazy encryption.
		if err := s.ForceSave(settings); err != nil {
			logSettingsFailure(settingsFileName, "migration/write-back", err)
		}
	} else {
		s.mu.Lock()
		s.lastSavedHash = hash
		s.mu.Unlock()
	}

	return settings, nil
}

func defaultSettings() AppSettings {
	n := defaultUiFontSize()
	return AppSettings{
		Theme:            "dark",
		ThemeColorPreset: "default",
		Language:         "system",
		UiFontSize:       &n,
		UiControlRadius:  intPtr(defaultUiControlRadius),
		UiPanelRadius:    intPtr(defaultUiPanelRadius),
		Terminal: TerminalSettings{
			Theme:                "follow-app",
			FontFamily:           "JetBrains Mono Variable",
			FontSize:             14,
			SelectionAction:      "none",
			RightClickAction:     "menu",
			MaxHistoryLines:      5000,
			FollowTerminalPath:   boolPtr(false),
			SessionLogTimestamps: boolPtr(false),
		},
		AI:              defaultAISettings(),
		Keyboard:        defaultKeyboard(),
		AutoCheckUpdate: boolPtr(true),
		UpdateSource:    strPtr("auto"),
		CloseTabPrompt:  boolPtr(true),
		CloseAppPrompt:  boolPtr(true),
		SFTPBookmarks: SFTPBookmarks{
			LocalPaths:  []string{},
			RemotePaths: []string{},
		},
		CustomTerminalThemes: []CustomTerminalTheme{},
		TabCloseButton:       "auto",
	}
}

// defaultUiFontSize returns the platform UI text baseline in px: macOS
// native text runs larger (HIG 13pt+) than the Windows 12px design size,
// and users sit further from laptop Retina screens.
func defaultUiFontSize() int {
	if runtime.GOOS == "darwin" {
		return 14
	}
	return 12
}

const (
	defaultMaxTurns        = 20
	defaultAIRetryCount    = 5
	defaultAIRetryInterval = 2
	defaultUiControlRadius = 6
	defaultUiPanelRadius   = 8
	maxUiRadius            = 12
)

func normalizeAIRetryValue(value *int, fallback, maximum int) *int {
	if value == nil || *value < 0 || *value > maximum {
		return intPtr(fallback)
	}
	return value
}

// defaultAISettings is the seed AI block for a fresh settings.json. Shared
// with AIConfigStore so the settings and ai.json defaults can never drift.
func defaultAISettings() AISettings {
	return AISettings{
		RetryCount:           intPtr(defaultAIRetryCount),
		RetryIntervalSeconds: intPtr(defaultAIRetryInterval),
		MaxTurns:             intPtr(defaultMaxTurns),
		Models: []AIModelConfig{
			{
				ID:       "model-default",
				Name:     "Default",
				APIKey:   "",
				BaseURL:  "https://api.openai.com/v1",
				Model:    "gpt-4o",
				Protocol: "anthropic",
			},
		},
	}
}

// defaultAIConfig mirrors defaultAISettings for the standalone ai.json file.
func defaultAIConfig() AIStoreData {
	ai := defaultAISettings()
	return AIStoreData{MaxTurns: ai.MaxTurns, Models: ai.Models,
		RetryCount: ai.RetryCount, RetryIntervalSeconds: ai.RetryIntervalSeconds}
}

func defaultKeyboard() map[string]KeyBinding {
	return map[string]KeyBinding{
		"nextTab":          {Ctrl: true, Shift: false, Alt: false, Key: "tab"},
		"prevTab":          {Ctrl: true, Shift: true, Alt: false, Key: "tab"},
		"newConnection":    {Ctrl: true, Shift: true, Alt: false, Key: "n"},
		"toggleSidebar":    {Ctrl: true, Shift: true, Alt: false, Key: "h"},
		"focusTerminal":    {Ctrl: true, Shift: true, Alt: false, Key: "j"},
		"focusAI":          {Ctrl: true, Shift: true, Alt: false, Key: "k"},
		"duplicateSession": {Ctrl: true, Shift: true, Alt: false, Key: "d"},
		"closePanel":       {Ctrl: true, Shift: true, Alt: false, Key: "q"},
		"navigatePrev":     {Ctrl: false, Shift: false, Alt: true, Key: "arrowleft"},
		"navigateNext":     {Ctrl: false, Shift: false, Alt: true, Key: "arrowright"},
		"openSettings":     {Ctrl: true, Shift: false, Alt: false, Key: ","},
		"lockApp":          {Ctrl: true, Shift: false, Alt: true, Key: "l"},
	}
}

// BlobName, ExportPlain and ImportPlain implement the sync exchange contract
// (SyncableStore, declared in backend/sync/backend.go).

func (s *SettingsStore) BlobName() string { return settingsFileName }

func (s *SettingsStore) ExportPlain() ([]byte, error) {
	return exportPlainStore(settingsFileName, s.filePath(), s.Load)
}

func (s *SettingsStore) ImportPlain(raw []byte) error {
	return importPlainStore(raw, s.Save)
}
