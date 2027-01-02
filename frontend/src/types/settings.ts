
import type { HighlightCategory, HighlightColorKey } from '../composables/highlightRules'
import { detectPlatformSync, type UiPlatform } from '../utils/platform'

export type TabCloseButtonPosition = 'auto' | 'left' | 'right'

export function normalizeTabCloseButton(value?: string | null): TabCloseButtonPosition {
  if (value === 'left' || value === 'right' || value === 'auto') return value
  return 'auto'
}

// Resolve 'auto' to a concrete side per OS: macOS defaults to left (matching
// Safari/native macOS style), while Windows, Linux, and mobile default to right.
export function resolveTabCloseButtonPosition(
  value?: string | null,
  platform: UiPlatform = detectPlatformSync(),
): 'left' | 'right' {
  const normalized = normalizeTabCloseButton(value)
  if (normalized === 'left' || normalized === 'right') return normalized
  return platform === 'darwin' ? 'left' : 'right'
}

export const SUPPORTED_LOCALES = [
  'zh-CN', 'zh-TW', 'en', 'ja', 'ko', 'de', 'es', 'fr', 'ru', 'pt', 'vi', 'tr'
] as const

export type Locale = typeof SUPPORTED_LOCALES[number]
export type Language = Locale | 'system'
export type Theme = 'dark' | 'light' | 'system'

// Preset accent colors for the "theme color" setting. Each seed generates a
// full matching palette (surfaces, text, borders, accent) for the active
// dark/light base. 'default' keeps the built-in hand-tuned themes; 'custom'
// derives the same palette from the user-picked themeCustomColor.
export const THEME_COLOR_PRESET_IDS = ['default', 'red', 'orange', 'yellow', 'green', 'cyan', 'blue', 'purple', 'pink', 'brown', 'custom'] as const
export type ThemeColorPreset = typeof THEME_COLOR_PRESET_IDS[number]

export function normalizeThemeColorPreset(value?: string | null): ThemeColorPreset {
  return (THEME_COLOR_PRESET_IDS as readonly string[]).includes(value || '')
    ? (value as ThemeColorPreset)
    : 'default'
}

export const DEFAULT_THEME_CUSTOM_COLOR = '#3b82f6'

export function normalizeThemeCustomColor(value?: string | null): string {
  const raw = (value || '').trim()
  return /^#[0-9a-fA-F]{6}$/.test(raw) ? raw.toLowerCase() : DEFAULT_THEME_CUSTOM_COLOR
}
export type TerminalTheme = 'uniterm-dark' | 'uniterm-darkblue' | 'uniterm-light' | 'solarized-dark' | 'solarized-light' | 'monokai' | 'dracula' | 'molokai' | 'tomorrow-night' | 'tomorrow-night-bright' | 'tomorrow' | 'one-dark' | 'one-light' | 'github-dark' | 'github-light' | 'gotham' | 'hybrid' | 'nord' | 'gruvbox-dark' | 'gruvbox-light' | 'catppuccin-mocha' | 'catppuccin-latte' | 'tokyo-night' | 'tokyo-day' | 'rose-pine' | 'rose-pine-dawn' | 'everforest-dark' | 'everforest-light' | 'ibm-carbon-dark' | 'ibm-carbon-light' | 'xshell-xterm' | 'xshell-ansi-black' | 'xshell-new-black' | 'mobaxterm-default' | 'mobaxterm-ubuntu' | 'finalshell-dark' | 'finalshell-light'

// Magic value for `AppSettings.terminal.theme`: the effective built-in theme
// is derived from the current app theme (dark -> uniterm-dark,
// light -> uniterm-light) instead of being fixed. Kept out of TERMINAL_THEMES
// because it has no color palette of its own.
export const FOLLOW_APP_THEME = 'follow-app'

// xterm.js's ITheme shape: the 4 base colors plus the 16 ANSI colors, all as hex strings.
export interface TerminalThemeColors {
  background: string
  foreground: string
  cursor: string
  selection: string
  black: string
  red: string
  green: string
  yellow: string
  blue: string
  magenta: string
  cyan: string
  white: string
  brightBlack: string
  brightRed: string
  brightGreen: string
  brightYellow: string
  brightBlue: string
  brightMagenta: string
  brightCyan: string
  brightWhite: string
}

// A user-defined terminal color scheme. Stored alongside (not inside)
// TerminalSettings since a theme is a reusable resource, not a single
// terminal session's property.
export interface CustomTerminalTheme {
  id: string
  name: string
  type: 'dark' | 'light'
  colors: TerminalThemeColors
}

// ⚠️ PERSISTENCE CONTRACT — every field added to this interface (and to
// AppSettings / AISettings / AIModelConfig below) MUST get a matching field
// in `backend/store/settings_store.go` (TerminalSettings / AppSettings / ...),
// otherwise the value silently fails to persist: settings round-trip through
// the Go struct on Save/Load, and Go drops unknown JSON keys. Add it with a
// pointer + omitempty for optional fields so older settings.json files still
// load, then run `wails3 generate bindings`.
export interface TerminalSettings {
  theme: TerminalTheme | string
  fontFamily: string
  // Secondary font family for glyphs the primary font lacks (most useful for
  // CJK: the first font usually covers Latin only, and the browser falls back
  // to this one for CJK characters). Empty means no explicit fallback; the CSS
  // generic `monospace` covers anything else. Rendered as
  // `"fontFamily", "fallbackFont", monospace`.
  fallbackFont: string
  // Weight of regular terminal text (normal/SemiBold/etc. fire on the bundled
  // JetBrains Mono Variable through its variable weight axis; fixed fonts map
  // to their nearest available weight). ANSI-bold text stays a step heavier.
  fontWeight: number
  fontSize: number
  selectionAction: 'none' | 'copy'
  rightClickAction: 'none' | 'menu' | 'paste' | 'copyOrPaste'
  middleClickAction: 'none' | 'paste' | 'menu'
  // Multi-line paste protection (issue #1370): 'confirm' opens an editable
  // preview dialog before anything with multiple lines reaches the terminal,
  // 'direct' pastes without asking. Defaults to 'confirm' — a multi-line
  // clipboard pasted unattended runs every line as its own command.
  multilinePaste: 'confirm' | 'direct'
  // Ctrl/Cmd + mouse wheel zooms the terminal font. Can be turned off (issue
  // #671) for scroll-sensitive mice; defaults to enabled.
  ctrlWheelZoom?: boolean
  // Offer to type the connection password when an SSH shell shows a
  // sudo/su/doas password prompt (always asks first). Defaults to enabled.
  passwordPromptOffer?: boolean
  maxHistoryLines: number
  smartCompletion: boolean
  // Suggestions stay silent until this many characters are on the line
  // (issue #576). Undefined reads as 1: the pre-threshold behavior.
  suggestionMinChars?: number
  // Whether the suggestion popup includes built-in command completions,
  // history entries and quick commands (issue #1942). Undefined reads as true.
  suggestionShowBuiltin?: boolean
  suggestionShowHistory?: boolean
  suggestionShowQuickCommand?: boolean
  inlineHint: boolean
  aiTranscription: boolean
  highlightEnabled: boolean
  // Per-category palette key overrides for keyword highlighting. Absent
  // categories fall back to DEFAULT_HIGHLIGHT_COLOR_KEYS.
  highlightColors?: Partial<Record<HighlightCategory, HighlightColorKey>>
  cursorBlink: boolean
  // Cursor shape when the terminal is focused, mapped straight onto xterm's
  // `cursorStyle` option.
  cursorStyle: 'block' | 'underline' | 'bar'
  // Minimum text/background contrast ratio (F-039). xterm auto-brightens or
  // darkens the foreground until this ratio is met, only for cells below it,
  // so low-contrast pairings (e.g. ls's colored blocks for 777 dirs) stay
  // readable. 1 = xterm's no-op default = disabled.
  minimumContrast: number
  // Keep the file sidebar in sync with the active terminal's working
  // directory by default. Per-panel toggles in the sidebar still override
  // this. Defaults to disabled when absent (older settings.json files).
  followTerminalPath?: boolean
  // Override for the session output log directory. Empty means the
  // OS default under ~/Documents/uniTerm/logs.
  sessionLogDir: string
  // Default local directory for files received with ZMODEM sz. Empty keeps
  // the existing behavior of asking for a directory on every transfer.
  zmodemDownloadDir: string
  // Default local directory for SFTP downloads. When set, downloads save
  // straight into it without opening the directory picker. Empty keeps the
  // existing behavior of asking on every transfer.
  sftpDownloadDir: string
  // Idle timeout for in-terminal ZMODEM (rz/sz) transfers, in seconds.
  // If no protocol activity is observed for this long, the transfer is aborted.
  // Defaults to 20 to preserve historical behavior.
  zmodemIdleTimeoutSec: number
  // Filename template: %S session, %H host, %Y year, %M month, %D day, %h hour, %m minute.
  sessionLogFilename: string
  // Start the session output log automatically for every new panel
  // (and the first session on it). Individual sessions can still be
  // toggled from the right-click menu. Defaults to false: logging
  // stays manual unless enabled here or per connection.
  sessionLogAutoStart: boolean
  // Prefix each non-empty session log line with the local date and time.
  // Defaults to false so existing log output stays unchanged.
  sessionLogTimestamps: boolean
  // Characters that act as word boundaries for xterm.js's double-click
  // word selection. Default mirrors the built-in xterm separators
  // extended with the most common shell / path punctuation, so that
  // e.g. `foo;bar` selects only `foo` on double-click.
  wordSeparator: string
  // Show a line-number gutter along the left edge of the terminal.
  // Wrapped continuation rows show no number (so a wrapped command reads as
  // one logical line). Defaults to off; the right-click menu can toggle it.
  showLineNumbers: boolean
  // Show a timestamp column recording when each logical line first appeared —
  // the prompt line when its command was executed, output lines when they
  // arrived. Wrapped continuation rows stay blank. Defaults to off.
  showTimestamps: boolean
  // Display template for the timestamp column. Tokenized: YYYY/YY (year),
  // MM/DD (month/day), HH/mm/ss (hour/minute/second), literals pass through.
  timestampFormat: string
  // What a clear-screen sequence (ED2, e.g. the shell's `clear`) does.
  // true (default): the current viewport is scrolled
  // into the scrollback before the screen clears, so history is never lost,
  // and ED3 (erase scrollback) is stripped so remote output can never wipe
  // the scrollback. false (standard terminal): ED2 and ED3 pass through
  // natively — clear wipes the screen and erase-scrollback sequences clear
  // the history.
  clearToScrollback: boolean
}

export interface AIModelConfig {
  id: string
  name: string
  /** Brand icon key shown in the settings model card (see aiBrandIcons.ts). */
  icon?: string
  /** Whether the model is offered in the AI chat model picker. Undefined = enabled. */
  enabled?: boolean
  apiKey: string
  baseURL: string
  model: string
  // Multiple model names supported by this configuration. `model` mirrors
  // the first entry for backwards compatibility with older settings.
  models?: string[]
  protocol: 'anthropic' | 'openai' | 'responses' | 'chatgpt' | 'copilot'
  // Opaque local reference to a Sign in with ChatGPT account; credentials stay
  // in the desktop OS keychain and are never copied into this config.
  chatGPTAccountID?: string
  // Opaque Copilot runtime account reference. Credentials remain in the
  // Copilot profile and are never copied into uniTerm settings.
  copilotAccountID?: string
  // See the persistence-contract note on TerminalSettings: this field MUST
  // also exist in the Go AIModelConfig (backend/store/settings_store.go).
  userAgent?: string
  // Reference to a saved outbound proxy (proxies.json) for all traffic to
  // this model's baseURL. Empty/undefined = direct connection.
  proxyId?: string
  // HTTP header name that every request to this model's baseURL carries
  // with the current chat session's ID as the value — for gateways that do
  // prompt caching / sticky routing per session (issue #1170).
  // Empty/undefined = no such header.
  sessionHeader?: string
  // Maximum time in seconds for model inference, including waiting for headers.
  requestTimeoutSeconds?: number
}

// Resolve the effective model-name list for a configuration: prefer the
// multi-model `models` array, fall back to the legacy single `model` field.
export function effectiveModelNames(config?: { model?: string | null; models?: string[] | null } | null): string[] {
  if (!config) return []
  const list = (config.models || []).map(name => (name || '').trim()).filter(Boolean)
  if (list.length) return Array.from(new Set(list))
  const single = (config.model || '').trim()
  return single ? [single] : []
}

export const DEFAULT_AI_REQUEST_TIMEOUT_SECONDS = 600
export const MAX_AI_REQUEST_TIMEOUT_SECONDS = 86400

export function normalizeAIRequestTimeoutSeconds(value?: number | null): number {
  return Number.isInteger(value) && value! >= 1 && value! <= MAX_AI_REQUEST_TIMEOUT_SECONDS
    ? value!
    : DEFAULT_AI_REQUEST_TIMEOUT_SECONDS
}

export const USER_AGENT_PRESETS: { label: string; value: string }[] = [
  { label: 'uniTerm', value: 'uniTerm' },
  { label: 'Claude Code', value: 'claude-code/1.0' },
  { label: 'Cursor', value: 'Cursor/1.0' },
  { label: 'Cline', value: 'Cline/1.0' },
  { label: 'OpenCode', value: 'opencode' },
  { label: 'ChatGPT Desktop', value: 'ChatGPT-Desktop/1.0' },
]

export function normalizeAIRetryCount(value?: number | null): number {
  return Number.isInteger(value) && value! >= 0 && value! <= 10 ? value! : 5
}

export function normalizeAIRetryInterval(value?: number | null): number {
  return Number.isInteger(value) && value! >= 0 && value! <= 3600 ? value! : 2
}

export interface AISettings {
  retryCount?: number
  retryIntervalSeconds?: number
  maxTurns: number
  autoCompact?: boolean
  contextTokenBudget?: number
  summaryModelId?: string
  userMessageStyle?: 'plain' | 'bubble'
  // AI-panel send shortcut: 'enter' (default) sends on Enter,
  // 'ctrl-enter' sends on Ctrl/Cmd+Enter and Enter inserts a newline.
  sendKey?: 'enter' | 'ctrl-enter'
  models: AIModelConfig[]
}

// Compaction trigger budget. This is a local "start compacting" line, not a
// hard request limit: an over-budget request still goes out and the provider
// is the authority on its own context window.
export const DEFAULT_CONTEXT_TOKEN_BUDGET = 96_000
// 32000 was the shipped default before the budget was raised. Treating that
// exact value as unset lets existing installs pick up the new default
// instead of staying pinned to the old one.
const LEGACY_CONTEXT_TOKEN_BUDGET = 32_000

export function normalizeContextTokenBudget(value?: number | null): number {
  if (!value || value === LEGACY_CONTEXT_TOKEN_BUDGET) return DEFAULT_CONTEXT_TOKEN_BUDGET
  return value
}

export type ShortcutAction =
  | 'nextTab' | 'prevTab'
  | 'newConnection' | 'toggleSidebar' | 'openQuickCommands'
  | 'focusAI' | 'focusTerminal'
  | 'maximizePanel'
  | 'closePanel'
  | 'navigatePrev' | 'navigateNext'
  | 'duplicateSession'
  | 'terminalSearch'
  | 'openSettings'
  | 'lockApp'
  | 'copy'
  | 'paste'
  | 'toggleLineNumbers'
  | 'toggleTimestamps'
  | 'zoomFontIn'
  | 'zoomFontOut'
  | 'toggleFilePanel'    // 切换文件边栏
  | 'toggleMonitor'      // 切换资源监控边栏
  | 'toggleNotes'        // 切换笔记面板（no default binding — opt-in）
  | 'toggleTunnels'      // 切换隧道边栏（no default binding — opt-in）
  | 'toggleHistory'      // 切换历史命令边栏（no default binding — opt-in）
  | 'toggleCommandSend'  // 切换命令发送面板（no default binding — opt-in）
  | 'resetOutput'        // 清空终端输出：wipe screen + scrollback（no default binding — opt-in）
  | 'clearScrollback'    // 清除滚动缓冲（no default binding — opt-in）
  | 'interrupt'          // send ETX (0x03) in the terminal via a custom chord (no default binding — opt-in; unset keeps xterm's built-in Ctrl+C interrupt)

// User-facing bindings only use ctrl/shift/alt. On macOS the runtime mirrors
// every ctrl combo to Cmd (per-action shortcuts register both; the digit
// shortcuts treat Ctrl and Cmd as one modifier), so Cmd is always covered by
// ctrl. Alt bindings answer to the Option key (same key event).
export interface KeyBinding {
  ctrl: boolean
  shift: boolean
  alt: boolean
  key: string
}

// tabSwitchModifier / panelSwitchModifier are not per-action bindings: only
// their modifier flags (ctrl/meta/shift/alt) are read, their `key` stays
// empty. The configured combo held together with a digit key (1-9) switches
// to that tab / workspace panel, handled by onPlatformSystemShortcut in
// App.vue. Unset = platform default (tabs: Ctrl on Windows/Linux, Cmd on
// macOS; panels: Alt/Option); an entry with no modifier set disables that
// digit family entirely. When both resolve to the same combo, tab switching
// wins and the panel digit shortcuts are suppressed.
export type KeyboardSettings = Partial<Record<ShortcutAction, KeyBinding>> & {
  tabSwitchModifier?: KeyBinding
  panelSwitchModifier?: KeyBinding
  // Global (system-wide) show/hide hotkey for the tray. Not an in-app action:
  // it is registered with the OS and fires even without focus. A binding with
  // an empty key (the "cleared" state) disables it.
  trayShowHide?: KeyBinding
}

export const SHORTCUT_LABELS: Record<ShortcutAction, string> = {
  newConnection: 'shortcut.newConnection',
  nextTab: 'shortcut.nextTab',
  prevTab: 'shortcut.prevTab',
  navigatePrev: 'shortcut.navigatePrev',
  navigateNext: 'shortcut.navigateNext',
  maximizePanel: 'shortcut.maximizePanel',
  closePanel: 'shortcut.closePanel',
  toggleSidebar: 'shortcut.toggleSidebar',
  openQuickCommands: 'shortcut.openQuickCommands',
  focusTerminal: 'shortcut.focusTerminal',
  focusAI: 'shortcut.focusAI',
  duplicateSession: 'shortcut.duplicateSession',
  terminalSearch: 'shortcut.terminalSearch',
  openSettings: 'shortcut.openSettings',
  lockApp: 'appLock.now',
  copy: 'shortcut.copy',
  paste: 'shortcut.paste',
  toggleLineNumbers: 'shortcut.toggleLineNumbers',
  toggleTimestamps: 'shortcut.toggleTimestamps',
  zoomFontIn: 'shortcut.zoomFontIn',
  zoomFontOut: 'shortcut.zoomFontOut',
  toggleFilePanel: 'shortcut.toggleFilePanel',
  toggleMonitor: 'shortcut.toggleMonitor',
  toggleNotes: 'shortcut.toggleNotes',
  toggleTunnels: 'shortcut.toggleTunnels',
  toggleHistory: 'shortcut.toggleHistory',
  toggleCommandSend: 'shortcut.toggleCommandSend',
  resetOutput: 'shortcut.resetOutput',
  clearScrollback: 'shortcut.clearScrollback',
  interrupt: 'shortcut.interrupt',
}

export const DEFAULT_KEYBOARD: KeyboardSettings = {
  nextTab: { ctrl: true, shift: false, alt: false, key: 'tab' },
  prevTab: { ctrl: true, shift: true, alt: false, key: 'tab' },
  newConnection: { ctrl: true, shift: true, alt: false, key: 'n' },
  toggleSidebar: { ctrl: true, shift: true, alt: false, key: 'h' },
  openQuickCommands: { ctrl: true, shift: true, alt: false, key: 'm' },
  focusTerminal: { ctrl: true, shift: true, alt: false, key: 'j' },
  focusAI: { ctrl: true, shift: true, alt: false, key: 'k' },
  closePanel: { ctrl: true, shift: true, alt: false, key: 'q' },
  maximizePanel: { ctrl: true, shift: true, alt: false, key: 'enter' },
  navigatePrev: { ctrl: false, shift: false, alt: true, key: 'arrowleft' },
  navigateNext: { ctrl: false, shift: false, alt: true, key: 'arrowright' },
  duplicateSession: { ctrl: true, shift: true, alt: false, key: 'd' },
  terminalSearch: { ctrl: true, shift: true, alt: false, key: 'f' },
  openSettings: { ctrl: true, shift: false, alt: false, key: ',' },
  lockApp: { ctrl: true, shift: false, alt: true, key: 'l' },
  copy: { ctrl: true, shift: true, alt: false, key: 'c' },
  paste: { ctrl: true, shift: true, alt: false, key: 'v' },
  toggleLineNumbers: { ctrl: true, shift: true, alt: false, key: 'g' },
  toggleTimestamps: { ctrl: true, shift: true, alt: false, key: 't' },
  zoomFontIn: { ctrl: true, shift: false, alt: false, key: '=' },
  zoomFontOut: { ctrl: true, shift: false, alt: false, key: '-' },
  toggleFilePanel: { ctrl: true, shift: true, alt: false, key: 'b' },   // Ctrl+Shift+B
  toggleMonitor: { ctrl: true, shift: true, alt: false, key: 'i' },     // Ctrl+Shift+I
  trayShowHide: { ctrl: true, shift: false, alt: false, key: 'm' },
}

// Older settings.json files may carry a `meta` flag on bindings. Ctrl now
// covers Cmd on macOS, so legacy meta-only bindings migrate to ctrl and the
// flag itself is dropped; untouched actions fall back to their platform
// defaults.
export function normalizeKeyBindings(kb: KeyboardSettings): KeyboardSettings {
  const out = { ...DEFAULT_KEYBOARD, ...kb } as KeyboardSettings & Record<string, KeyBinding | undefined>
  const nonActionKeys = new Set(['tabSwitchModifier', 'panelSwitchModifier', 'trayShowHide'])
  for (const key of Object.keys(out)) {
    // Drop bindings for actions that no longer exist (e.g. a removed panel).
    if (!(key in SHORTCUT_LABELS) && !nonActionKeys.has(key)) {
      delete out[key]
      continue
    }
    const b = out[key] as (KeyBinding & { meta?: boolean }) | undefined
    if (b && b.meta) {
      const migrated = { ...b, ctrl: true }
      delete migrated.meta
      out[key] = migrated
    }
  }
  // Older profiles may already assign the new default to another action.
  const lock = out.lockApp
  if (!kb.lockApp && lock && Object.entries(out).some(([action, b]) =>
    action !== 'lockApp' && b?.key?.toLowerCase() === lock.key &&
    b.ctrl === lock.ctrl && b.shift === lock.shift && b.alt === lock.alt)) {
    out.lockApp = { ctrl: false, shift: false, alt: false, key: '' }
  }
  return out
}

export interface SFTPBookmarks {
  localPaths: string[]
  remotePaths: string[]
}

// Start-page blocks: the content sections of the new-tab start
// page the user can show/hide and reorder. The search box is a fixed header
// row and is not configurable.
export type StartPageBlock = 'favorites' | 'recent' | 'groups'

export interface StartPageSettings {
  // Missing keys fall back to START_PAGE_DEFAULTS (per-key merge on load).
  visible: Record<StartPageBlock, boolean>
  // Render order of the content sections.
  order: StartPageBlock[]
  // Brand line above the search box; false hides it.
  showLogo: boolean
}

export const START_PAGE_BLOCK_LABEL_KEYS: Record<StartPageBlock, string> = {
  favorites: 'startTab.favorites',
  recent: 'startTab.recentConnections',
  groups: 'startTab.groups',
}

export const START_PAGE_DEFAULTS: StartPageSettings = {
  visible: { favorites: true, recent: true, groups: true },
  order: ['favorites', 'recent', 'groups'],
  showLogo: true,
}

export interface AppSettings {
  theme: Theme
  /** Preset accent palette; 'default' keeps the built-in theme colors. */
  themeColorPreset: ThemeColorPreset
  /** Seed color (#rrggbb) used when themeColorPreset is 'custom'. */
  themeCustomColor: string
  language: Language
  /** UI design baseline in px; the rem root derives from it (uiFontSize/12*16). */
  uiFontSize: number
  /** Primary font family for the app interface; '' = built-in default stack. */
  uiFontFamily: string
  /** Fallback UI font for glyphs the primary lacks (e.g. CJK); '' = none. */
  uiFallbackFont: string
  /** Monospace font for UI code blocks/logs/addresses; '' = built-in default. */
  uiMonoFontFamily: string
  /** Corner-radius level for UI controls (buttons, inputs, tags), 0-12 (converted to rem via /16). */
  uiControlRadius: number
  /** Corner-radius level for panels, cards and dialogs, 0-12 (converted to rem via /16). */
  uiPanelRadius: number
  terminal: TerminalSettings
  ai: AISettings
  keyboard: KeyboardSettings
  autoCheckUpdate: boolean
  // Update source for checks and downloads: "auto" picks by UI language with
  // cross-source fallback; "github" forces the official source; "gitee"
  // forces the domestic mirror.
  updateSource: 'auto' | 'github' | 'gitee'
  closeTabPrompt: boolean
  closeAppPrompt: boolean
  // Startup prompt to reopen the tabs that were open when the app last quit
  // (issue #937). The snapshot is always recorded either way.
  restoreTabsPrompt: boolean
  sftpBookmarks: SFTPBookmarks
  // Whether the dual-pane SFTP tab's transfer panel starts out visible.
  // The panel auto-pops on every new transfer task regardless of this flag;
  // the flag only remembers the last visibility across restarts.
  sftpTransferPanelVisible: boolean
  customTerminalThemes: CustomTerminalTheme[]
  defaultLocalShell: string
  gitBashPath: string
  // Which side of the tab the close (X) button sits on ('auto' follows the OS).
  tabCloseButton: TabCloseButtonPosition
  // Whether the per-tab numeric shortcut hint (e.g. Ctrl+1) is drawn on the
  // tab itself; the hover tooltips elsewhere are unaffected.
  showTabShortcutHints: boolean
  // Whether the system tray icon (macOS menu bar status item) is shown.
  // Mirrors ShowTrayIcon in backend/store/settings_store.go.
  showTrayIcon: boolean
  // The minimize button sends the window to the tray instead of the taskbar:
  // tabs and sessions keep running, restore via the tray icon (forced on
  // while this is enabled).
  // Mirrors MinimizeToTray in backend/store/settings_store.go (issue #1556).
  minimizeToTray: boolean
  // Closing the main window hides it to the tray instead of quitting; tabs,
  // sessions and MCP keep running. Windows desktop only.
  closeToTray: boolean
  // How the host list opens the connection menu: hover "⋯"/star buttons
  // ("button") or right-click only, with the hover buttons hidden
  // ("rightclick"). The right-click menu works in both modes.
  hostListMenuStyle: 'button' | 'rightclick'
  // Connections panel list density: "full" shows each connection's subtitle
  // (host) line; "compact" hides it for single-line rows.
  connectionsDisplayMode: 'full' | 'compact'
  // Quick-commands panel display style: "list" (rows with name + command)
  // or "buttons" (name-only buttons tiled horizontally).
  quickCommandsDisplayMode: 'list' | 'buttons'
  // Which monitor sections are enabled. Disabled sections are hidden in the
  // UI and skipped by the monitor poll loop on the node (less load).
  monitorSections: Record<string, boolean>
  // What the tab bar's "+" button (and the newConnection shortcut) opens:
  // the start page ("startPage", default) or a local terminal with the
  // default shell ("localTerminal").
  newTabAction: 'startPage' | 'localTerminal'
  // Automatically switch the left sidebar to the Files view when opening a
  // file-capable connection (SSH with file transfer enabled, WSL, local).
  autoSwitchToFilesOnConnect: boolean
  // Which connection-sidebar tab icons are visible, keyed by view id.
  // Missing keys fall back to SIDEBAR_TAB_DEFAULTS.
  sidebarTabs: Record<string, boolean>
  // Dock position per sidebar view ("sidebar" | "right" | "bottom"). Missing
  // keys fall back to PANEL_LOCATION_DEFAULTS. Layout companion of sidebarTabs.
  panelLocations: Record<string, 'sidebar' | 'right' | 'bottom'>
  // Global tab order across both docks (view ids); views absent from the
  // list append in SIDEBAR_TAB_ORDER order.
  panelOrder: string[]
  // Which blocks the new-tab start page shows and in what order. See the
  // persistence-contract note on TerminalSettings: this field MUST also
  // exist in the Go AppSettings (backend/store/settings_store.go).
  startPage: StartPageSettings
}

// Default visibility per sidebar view. "connections" is the primary view and
// is always shown (never hidden by either the settings card or the tab-strip
// context menu); every tab ships visible by default.
export const SIDEBAR_TAB_DEFAULTS: Record<string, boolean> = {
  connections: true,
  files: true,
  monitor: true,
  tunnels: true,
  quickCommands: true,
  macros: true,
  history: true,
  commandSend: true,
  notes: true,
  ai: true,
  tmux: true,
}

// Canonical sidebar tab order shared by the tab-strip context menu and the
// Settings card. `labelKey` is the existing i18n key for each tab's title.
export const SIDEBAR_TAB_ORDER: { key: string; labelKey: string }[] = [
  { key: 'connections', labelKey: 'header.connections' },
  { key: 'files', labelKey: 'header.files' },
  { key: 'monitor', labelKey: 'header.monitor' },
  { key: 'tunnels', labelKey: 'tunnels.tunnelsTab' },
  { key: 'quickCommands', labelKey: 'quickCommands.quickCommandsTab' },
  { key: 'macros', labelKey: 'macros.macrosTab' },
  { key: 'history', labelKey: 'quickCommands.historyTab' },
  { key: 'commandSend', labelKey: 'sidebar.commandSend' },
  { key: 'notes', labelKey: 'notes.notesTab' },
  { key: 'ai', labelKey: 'ai.title' },
  { key: 'tmux', labelKey: 'tmux.title' },
]

// Default dock position per sidebar view: "sidebar" (left), "right" (right
// rail) or "bottom" (docked panel under the tab area). Views absent from a
// saved PanelLocations map fall back to these; the mapping itself lives in
// the table below.
export const PANEL_LOCATION_DEFAULTS: Record<string, 'sidebar' | 'right' | 'bottom'> = {
  connections: 'sidebar',
  files: 'sidebar',
  monitor: 'sidebar',
  history: 'sidebar',
  ai: 'right',
  tunnels: 'right',
  quickCommands: 'bottom',
  macros: 'sidebar',
  commandSend: 'bottom',
  notes: 'bottom',
  tmux: 'right',
}

// Monitor sections with their default enabled state. Disabled sections are
// hidden in the UI and skipped by the monitor poll loop (fewer remote
// commands per tick, less load on the monitored node).
export const MONITOR_SECTION_DEFAULTS: Record<string, boolean> = {
  basic: true,
  cpu: true,
  allCpu: true,
  memory: true,
  network: true,
  allNet: true,
  disk: true,
  allDisk: true,
  clock: true,
}

// Sub-sections that only apply while their parent section is enabled
// (e.g. no per-core collection when the CPU section is off).
const MONITOR_SECTION_PARENTS: Record<string, string> = {
  allCpu: 'cpu',
  allDisk: 'disk',
  allNet: 'network',
}

// Effective enabled state of a monitor section: the section's own toggle
// AND its parent section's toggle.
export function monitorSectionEnabled(sections: Record<string, boolean> | undefined, key: string): boolean {
  if (sections?.[key] === false) return false
  const parent = MONITOR_SECTION_PARENTS[key]
  if (parent && !monitorSectionEnabled(sections, parent)) return false
  return MONITOR_SECTION_DEFAULTS[key] ?? true
}

// Platform UI text baseline: macOS native text runs larger than the
// Windows 12px design size. Mirrors index.html's pre-paint detection.
export const DEFAULT_UI_FONT_SIZE = /Mac|iPhone|iPad|iPod/.test(navigator.platform) ? 14 : 12

// Default interface font stack. Must stay in sync with the `--font-ui`
// definition in style.css (the stylesheet copy is what renders when no
// custom families are configured).
export const DEFAULT_UI_FONT_STACK =
  "-apple-system, 'Segoe UI', 'Microsoft YaHei', 'PingFang SC', 'Noto Sans CJK SC', 'WenQuanYi Micro Hei', sans-serif"

// Corner-radius sliders run 0-12 and are converted to rem (value / 16), so
// the radii scale with the UI font size: 6 = 0.375rem controls,
// 8 = 0.5rem panels.
export const MIN_UI_RADIUS = 0
export const MAX_UI_RADIUS = 12
export const DEFAULT_UI_CONTROL_RADIUS = 6
export const DEFAULT_UI_PANEL_RADIUS = 8

export function normalizeUiRadius(value: number | null | undefined, fallback: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return fallback
  return Math.min(MAX_UI_RADIUS, Math.max(MIN_UI_RADIUS, Math.round(value)))
}

export const DEFAULT_SETTINGS: AppSettings = {
  theme: 'system',
  themeColorPreset: 'default',
  themeCustomColor: DEFAULT_THEME_CUSTOM_COLOR,
  language: 'system',
  uiFontSize: DEFAULT_UI_FONT_SIZE,
  uiFontFamily: '',
  uiFallbackFont: '',
  uiMonoFontFamily: '',
  uiControlRadius: DEFAULT_UI_CONTROL_RADIUS,
  uiPanelRadius: DEFAULT_UI_PANEL_RADIUS,
  terminal: {
    theme: FOLLOW_APP_THEME,
    fontFamily: 'JetBrains Mono Variable',
    fallbackFont: '',
    fontWeight: 400,
    fontSize: 14,
    selectionAction: 'none',
    rightClickAction: 'menu',
    middleClickAction: 'paste',
    multilinePaste: 'confirm',
    maxHistoryLines: 2500,
    smartCompletion: true,
    suggestionMinChars: 1,
    suggestionShowBuiltin: true,
    suggestionShowHistory: true,
    suggestionShowQuickCommand: true,
    inlineHint: true,
    aiTranscription: true,
    highlightEnabled: true,
    highlightColors: {},
    cursorBlink: true,
    ctrlWheelZoom: true,
    cursorStyle: 'block',
    minimumContrast: 4.5,
    followTerminalPath: false,
    sessionLogDir: '',
    zmodemDownloadDir: '',
    sftpDownloadDir: '',
    zmodemIdleTimeoutSec: 20,
    sessionLogFilename: '%S_%H_%Y%M%D_%h%m.log',
    sessionLogAutoStart: false,
    sessionLogTimestamps: false,
    wordSeparator: '\\ :;~`!@#$%^&*()=+|[]{}\'",<>?',
    showLineNumbers: false,
    showTimestamps: false,
    timestampFormat: 'HH:mm:ss',
    clearToScrollback: true
  },
  ai: {
    maxTurns: 20,
    autoCompact: true,
    contextTokenBudget: DEFAULT_CONTEXT_TOKEN_BUDGET,
    summaryModelId: '',
    userMessageStyle: 'bubble',
    sendKey: 'enter',
    models: [
      {
        id: 'model-default',
        name: 'Default',
        apiKey: '',
        baseURL: 'https://api.openai.com/v1',
        model: 'gpt-4o',
        protocol: 'anthropic' as const
      }
    ],
  },
  keyboard: { ...DEFAULT_KEYBOARD },
  autoCheckUpdate: true,
  updateSource: 'auto',
  closeTabPrompt: true,
  closeAppPrompt: true,
  restoreTabsPrompt: true,
  sftpBookmarks: {
    localPaths: [],
    remotePaths: []
  },
  sftpTransferPanelVisible: false,
  customTerminalThemes: [],
  defaultLocalShell: '',
  gitBashPath: '',
  tabCloseButton: 'auto',
  showTabShortcutHints: true,
  showTrayIcon: true,
  minimizeToTray: false,
  closeToTray: false,
  hostListMenuStyle: 'button',
  connectionsDisplayMode: 'full',
  quickCommandsDisplayMode: 'buttons',
  monitorSections: { ...MONITOR_SECTION_DEFAULTS },
  newTabAction: 'startPage',
  autoSwitchToFilesOnConnect: false,
  sidebarTabs: { ...SIDEBAR_TAB_DEFAULTS },
  panelLocations: { ...PANEL_LOCATION_DEFAULTS },
  panelOrder: [],
  startPage: {
    visible: { ...START_PAGE_DEFAULTS.visible },
    order: [...START_PAGE_DEFAULTS.order],
    showLogo: START_PAGE_DEFAULTS.showLogo
  }
}

export interface TerminalThemeEntry { label: string; value: string; type: 'dark' | 'light' }
export const TERMINAL_THEMES: TerminalThemeEntry[] = [
  { label: 'uniTerm Dark', value: 'uniterm-dark', type: 'dark' },
  { label: 'uniTerm Dark Blue', value: 'uniterm-darkblue', type: 'dark' },
  { label: 'uniTerm Light', value: 'uniterm-light', type: 'light' },
  { label: 'Solarized Dark', value: 'solarized-dark', type: 'dark' },
  { label: 'Solarized Light', value: 'solarized-light', type: 'light' },
  { label: 'Monokai', value: 'monokai', type: 'dark' },
  { label: 'Dracula', value: 'dracula', type: 'dark' },
  { label: 'Molokai', value: 'molokai', type: 'dark' },
  { label: 'Tomorrow Night', value: 'tomorrow-night', type: 'dark' },
  { label: 'Tomorrow Night Bright', value: 'tomorrow-night-bright', type: 'dark' },
  { label: 'Tomorrow', value: 'tomorrow', type: 'light' },
  { label: 'One Dark', value: 'one-dark', type: 'dark' },
  { label: 'One Light', value: 'one-light', type: 'light' },
  { label: 'GitHub Dark', value: 'github-dark', type: 'dark' },
  { label: 'GitHub Light', value: 'github-light', type: 'light' },
  { label: 'Gotham', value: 'gotham', type: 'dark' },
  { label: 'Hybrid', value: 'hybrid', type: 'dark' },
  { label: 'Nord', value: 'nord', type: 'dark' },
  { label: 'Gruvbox Dark', value: 'gruvbox-dark', type: 'dark' },
  { label: 'Gruvbox Light', value: 'gruvbox-light', type: 'light' },
  { label: 'Catppuccin Mocha', value: 'catppuccin-mocha', type: 'dark' },
  { label: 'Catppuccin Latte', value: 'catppuccin-latte', type: 'light' },
  { label: 'Tokyo Night', value: 'tokyo-night', type: 'dark' },
  { label: 'Tokyo Day', value: 'tokyo-day', type: 'light' },
  { label: 'Rosé Pine', value: 'rose-pine', type: 'dark' },
  { label: 'Rosé Pine Dawn', value: 'rose-pine-dawn', type: 'light' },
  { label: 'Everforest Dark', value: 'everforest-dark', type: 'dark' },
  { label: 'Everforest Light', value: 'everforest-light', type: 'light' },
  { label: 'IBM Carbon Dark', value: 'ibm-carbon-dark', type: 'dark' },
  { label: 'IBM Carbon Light', value: 'ibm-carbon-light', type: 'light' },
  // Popular SSH client defaults
  { label: 'Xshell XTerm', value: 'xshell-xterm', type: 'dark' },
  { label: 'Xshell ANSI on Black', value: 'xshell-ansi-black', type: 'dark' },
  { label: 'Xshell New Black', value: 'xshell-new-black', type: 'dark' },
  { label: 'MobaXterm Default', value: 'mobaxterm-default', type: 'dark' },
  // Ubuntu default terminal palette (Tango + aubergine background).
  // The value id is kept as "mobaxterm-ubuntu" for saved-settings compatibility.
  { label: 'Ubuntu', value: 'mobaxterm-ubuntu', type: 'dark' },
  { label: 'FinalShell Dark', value: 'finalshell-dark', type: 'dark' },
  { label: 'FinalShell Light', value: 'finalshell-light', type: 'light' },
]

// Fallback picker options used only when enumerating installed fonts fails.
// Only the bundled default is guaranteed to exist on every machine; listing
// common OS fonts here would show options that aren't installed.
export const FONT_OPTIONS: { label: string; value: string }[] = [
  { label: 'JetBrains Mono Variable', value: 'JetBrains Mono Variable' }
]

// Terminal font-weight presets. `labelKey` is an i18n key (the option text is
// translated via `t(labelKey)`); the value is the CSS/JS number passed to
// xterm.js — the bundled JetBrains Mono Variable honors each exactly, fixed
// fonts snap to the nearest available weight.
export const FONT_WEIGHT_OPTIONS: { labelKey: string; value: number }[] = [
  { labelKey: 'settings.weightNormal', value: 400 },
  { labelKey: 'settings.weightMedium', value: 500 },
  { labelKey: 'settings.weightSemiBold', value: 600 },
  { labelKey: 'settings.weightBold', value: 700 }
]

export const SELECTION_ACTIONS: { label: string; value: TerminalSettings['selectionAction'] }[] = [
  { label: 'None', value: 'none' },
  { label: 'Copy to clipboard', value: 'copy' }
]

// Timestamp column display formats. `value` is a tokenized template consumed
// by formatTimestampMs (see utils/terminalGutter.ts); the option text is its
// i18n label followed by the template itself.
export const TIMESTAMP_FORMATS: { labelKey: string; value: string }[] = [
  { labelKey: 'settings.timestampFormatTime', value: 'HH:mm:ss' },
  { labelKey: 'settings.timestampFormatTimeMs', value: 'HH:mm:ss.SSS' },
  { labelKey: 'settings.timestampFormatDateTime', value: 'YYYY-MM-DD HH:mm:ss' },
]

export const CURSOR_STYLES: { labelKey: string; value: TerminalSettings['cursorStyle'] }[] = [
  { labelKey: 'settings.cursorStyleBlock', value: 'block' },
  { labelKey: 'settings.cursorStyleUnderline', value: 'underline' },
  { labelKey: 'settings.cursorStyleBar', value: 'bar' }
]

export const RIGHT_CLICK_ACTIONS: { label: string; value: TerminalSettings['rightClickAction'] }[] = [
  { label: 'Show context menu', value: 'menu' },
  { label: 'Paste from clipboard', value: 'paste' },
  { label: 'Copy selection, paste otherwise (Windows Terminal style)', value: 'copyOrPaste' },
  { label: 'No action', value: 'none' }
]

export const LANGUAGE_OPTIONS: { value: Locale; label: string; native: string }[] = [
  { value: 'zh-CN', label: '简体中文', native: '简体中文' },
  { value: 'zh-TW', label: '繁體中文', native: '繁體中文' },
  { value: 'en', label: 'English', native: 'English' },
  { value: 'ja', label: '日本語', native: '日本語' },
  { value: 'ko', label: '한국어', native: '한국어' },
  { value: 'de', label: 'Deutsch', native: 'Deutsch' },
  { value: 'es', label: 'Español', native: 'Español' },
  { value: 'fr', label: 'Français', native: 'Français' },
  { value: 'ru', label: 'Русский', native: 'Русский' },
  { value: 'pt', label: 'Português', native: 'Português' },
  { value: 'vi', label: 'Tiếng Việt', native: 'Tiếng Việt' },
  { value: 'tr', label: 'Türkçe', native: 'Türkçe' },
]

export interface UpdateAsset {
  name: string
  url: string
  sha256: string
  source: 'github' | 'gitee'
}

export interface UpdateInfo {
  hasUpdate: boolean
  current: string
  latest: string
  releaseUrl: string
  changelog: string
  assets: UpdateAsset[]
}
