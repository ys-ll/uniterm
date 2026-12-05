// Unified connection launcher. One registry of per-type connect specs and one
// runner implementing the shared connect skeleton (persist → credentials →
// panel → tab → session), replacing the former family of copy-pasted
// onConnectXxx handlers in App.vue. Persistence bookkeeping for the save /
// connect / connect-only entry points lives here too, so "connect only"
// behaves uniformly for every type. Adding a connection type means adding a
// spec entry instead of a new handler.
//
// The generic terminal path (ssh/telnet/mosh/local/wsl/tcp/serial) is genuinely
// different — it must wait for the real xterm size before SessionStart — so it
// stays in App.vue and is handed in per call via `connectTerminal`.
import { CreateSession, RecordRecentConnection } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useConnectionStore } from '../stores/connectionStore'
import { usePanelStore } from '../stores/panelStore'
import { useTabStore } from '../stores/tabStore'
import { useSessionStore } from '../stores/sessionStore'
import { fileTransferProto, fileTransferDisabled } from '../utils/fileTransferUtils'
import { parseWslFromShell } from '../utils/shellLabel'
import { t } from '../i18n'
import { msg } from '../services/message'
import type { ConnectionConfig, MemberConnectResult } from '../types/session'
import type { PanelType } from '../types/workspace'

// App.vue-provided dependencies: the credential dialog and the start-tab
// repositioning helper both live in App.vue. Wired once via configureLauncher.
export interface LauncherDeps {
  ensureCredentials(config: ConnectionConfig): Promise<ConnectionConfig | null>
  closeStartAndReposition(prevStart: any): (newTabId: string) => void
}

let deps: LauncherDeps | null = null

export function configureLauncher(d: LauncherDeps) {
  deps = d
}

export interface LaunchOptions {
  // Save to the connection list + recent history (default true). "Connect
  // only" passes false: no store write, no recent entry; the transient
  // session still gets a stable id for panel/tab wiring.
  persist?: boolean
  // An existing connection was edited → update instead of add.
  wasEdit?: boolean
  // Start tab to close and reposition the new tab after.
  prevStart?: any
  // Anchor tab: the new tab is inserted right after this one (companion views
  // opened from a context menu land beside their source tab) instead of beside
  // the currently active tab.
  afterTabId?: string
  // Initial remote directory for file-browser kinds (terminal cwd from the
  // "open SFTP" context menu, or the sidebar's current directory). Stashed on
  // the panel; the file tab content consumes it on first load.
  initialPath?: string
  // Fallback for types without a spec: the generic terminal path in App.vue.
  // Returns the created panel id + status when the caller is workspace
  // orchestration (create-from-selection / open-saved); plain connects ignore it.
  connectTerminal?: (config: ConnectionConfig, persist: boolean) => Promise<MemberConnectResult | void> | MemberConnectResult | void
}

// Shared persistence bookkeeping for the save / connect / connect-only entry
// points (mirrors the former onConnect prelude).
export async function persistConnection(config: ConnectionConfig, wasEdit = false) {
  const connectionStore = useConnectionStore()
  if (wasEdit) {
    return connectionStore.update(config.id, config)
  } else {
    return connectionStore.add(config)
  }
}

export async function launchConnection(config: ConnectionConfig, opts: LaunchOptions = {}) {
  const persist = opts.persist ?? true
  if (persist && !(await persistConnection(config, opts.wasEdit ?? false))) {
    return
  } else if (!config.id) {
    // Give the transient session a stable id for panel/tab wiring even
    // though it will not be persisted to the connection list.
    config.id = `conn-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
  }

  const spec = SPECS[config.type]
  if (spec) {
    await runSpec(config.type, config, spec, opts)
    return
  }
  await opts.connectTerminal?.(config, persist)
}

// Open the protocol-agnostic file browser for a config — the SSH companion
// (SFTP/SCP per the connection's fileTransferProto preference) and the
// app:connect-sftp window event all land here. Unlike launchConnection this
// forces the SFTP spec regardless of config.type. A connection with file
// transfer disabled ('none') never opens a browser — the entry points are
// hidden, this guards the window-event path.
export async function launchFileBrowser(config: ConnectionConfig, opts: LaunchOptions = {}) {
  if (fileTransferDisabled(config)) return
  const persist = opts.persist ?? true
  if (persist) persistConnection(config)
  await runSpec('sftp', config, SPECS.sftp, opts)
}

// Open the monitor view for a config (SSH host monitor companion, and the
// app:connect-monitor window event). Forces the monitor spec regardless of
// config.type.
export async function launchMonitor(config: ConnectionConfig, opts: LaunchOptions = {}) {
  const persist = opts.persist ?? true
  if (persist) persistConnection(config)
  await runSpec('monitor', config, SPECS.monitor, opts)
}

// Open the WSL distro's file browser (wsl-file session over //wsl.localhost).
// Never persists — it is a transient view of the wsl connection.
export async function launchWslFileBrowser(config: ConnectionConfig, opts: LaunchOptions = {}) {
  const fileConfig: ConnectionConfig = { ...config, type: 'wsl-file' }
  await runSpec('wsl-file', fileConfig, SPECS['wsl-file'], { ...opts, persist: false })
}

// Open the local file browser (local-file session: dual-pane local view).
// Never persists — it is a transient companion view of a local terminal.
export async function launchLocalFileBrowser(config: ConnectionConfig, opts: LaunchOptions = {}) {
  const fileConfig: ConnectionConfig = { ...config, type: 'local-file' }
  await runSpec('local-file', fileConfig, SPECS['local-file'], { ...opts, persist: false })
}

// Open a container's file browser (container-file session over docker
// exec/cp). Never persists — it is a transient view bound to a container
// connection; the config carries the container connection id + container id.
export async function launchContainerFileBrowser(config: ConnectionConfig, opts: LaunchOptions = {}) {
  const fileConfig: ConnectionConfig = { ...config, type: 'container-file' }
  await runSpec('container-file', fileConfig, SPECS['container-file'], { ...opts, persist: false })
}

// Per-type connect behavior. Every field defaults from the SPEC KEY (which is
// the config type, or the forced kind for the companion entries), so a plain
// entry only lists its deviations:
// - title: defaults to `user@host`-style (preferring the saved name).
// - uiType: when the panel AND tab kind differ from the key (the file-transfer
//   family renders as the protocol-agnostic 'sftp' panel/tab).
// - panelType: panel-kind-only override (the database family shares the
//   'database' panel for reconnect routing while tabs keep their own kind).
// - sessionType: CreateSession kind, defaults to the key; a function form is
//   supported for per-connection resolution. componentSession instead marks
//   kinds whose tab content owns the session (x11-desktop, k8s, container).
// - sessionFirst: create the session BEFORE the tab. VNC/SPICE mount their
//   content immediately and need sessionId + proxyAddr already bound (v3
//   race: the session:status 'connected' event fires during CreateSession,
//   before the component has its session id).
// - initSession: also register the session in sessionStore.
// - needsCredentials: run ensureCredentials first (default true).
// - prepare: normalize config fields before anything else.
// - onError: session-creation failure handling; the default closes the tab
//   and removes the panel (sessionFirst failure just removes the panel).
interface ConnectSpec {
  uiType?: PanelType
  panelType?: PanelType
  title?(config: ConnectionConfig): string
  tabExtra?(config: ConnectionConfig): Record<string, unknown>
  sessionType?: string | ((config: ConnectionConfig) => string)
  componentSession?: boolean
  sessionFirst?: boolean
  initSession?: boolean
  needsCredentials?: boolean
  prepare?(config: ConnectionConfig): void
  onError?(panelId: string, e: unknown): void
}

const userHost = (c: ConnectionConfig) => c.name || `${c.user}@${c.host}`
const dbTitle = (c: ConnectionConfig) => c.name || `${c.type}:${c.user}@${c.host}`

function resolveSessionType(key: string, spec: ConnectSpec, config: ConnectionConfig): string {
  const st = spec.sessionType ?? key
  return typeof st === 'function' ? st(config) : st
}

// Database-family error UX: keep the tab open (the SQL/mongo editor is usable
// to retry) and surface the failure on the panel + toast, instead of the
// default tear-down that made a failed MongoDB-over-tunnel connect look like
// a vanishing window (issue #1048).
const dbOnError = (panelId: string, e: unknown) => {
  usePanelStore().updateStatus(panelId, 'error')
  msg.error(`${t('db.connectFailed')}: ${(e as any)?.message || String(e)}`)
}

const SPECS: Record<string, ConnectSpec> = {
  // File-transfer family: the panel/tab are the protocol-agnostic 'sftp'
  // browser; only the SESSION differs (and the ssh companion honors the
  // per-connection SFTP/SCP preference).
  sftp: { sessionType: c => fileTransferProto(c) },
  scp: { uiType: 'sftp' },
  ftp: { uiType: 'sftp' },
  smb: { uiType: 'sftp' },
  webdav: { uiType: 'sftp' },
  s3: {
    uiType: 'sftp',
    needsCredentials: false,
    title: c => c.name || (c.s3Bucket ? `s3://${c.s3Bucket}` : c.host),
  },
  rdp: { initSession: true },
  vnc: { sessionFirst: true, initSession: true, title: c => c.name || c.host },
  spice: { sessionFirst: true, initSession: true, title: c => c.name || c.host },
  // The X11DesktopTabContent owns CreateSession + X11DesktopConnect; it runs
  // when the tab mounts and reads the panel's config.
  'x11-desktop': { componentSession: true, title: c => c.name || c.host || 'X11 Desktop' },
  // Embedded browser tab (issue #841): BrowserTabContent owns the loopback
  // reverse-proxy lifecycle — WebProxyStart on mount, WebProxyStop on close —
  // reading host (the target URL) / tunnelSSHConnId / webInsecureTls from the
  // panel config.
  web: {
    componentSession: true,
    needsCredentials: false,
    title: c => c.name || c.host || 'Web',
  },
  database: {
    panelType: 'database',
    prepare: c => { c.dbType = c.dbType || 'mysql' },
    title: c => c.name || `${c.dbType}:${c.user}@${c.host}`,
    initSession: true,
    onError: dbOnError,
  },
  // Standalone NoSQL types share the database panel (reconnect routing) while
  // tabs and sessions carry their own kind. Same error UX as the database
  // family: the tab stays open on connect failure instead of vanishing, so
  // the user can read the error and retry (issue #1048).
  redis: { panelType: 'database', initSession: true, title: dbTitle, onError: dbOnError },
  mongodb: { panelType: 'database', initSession: true, title: dbTitle, onError: dbOnError },
  elasticsearch: { panelType: 'database', initSession: true, title: dbTitle, onError: dbOnError },
  opensearch: { panelType: 'database', initSession: true, title: dbTitle, onError: dbOnError },
  k8s: {
    componentSession: true,
    needsCredentials: false,
    title: c => c.name || 'K8s',
    tabExtra: c => ({ connectionId: c.id, connId: null, namespace: c.k8sNamespace || 'default' }),
  },
  container: {
    componentSession: true,
    needsCredentials: false,
    title: c => c.name || 'Container',
    tabExtra: c => ({ connectionId: c.id, runtime: c.containerRuntime ?? 'docker' }),
  },
  monitor: { initSession: true },
  // WSL distro file browser: a runtime variant of the wsl connection — the
  // config is remapped to the wsl-file session kind and never persisted.
  'wsl-file': {
    uiType: 'sftp',
    needsCredentials: false,
    title: c => c.name || `WSL ${parseWslFromShell(c.shellPath) || ''}`,
    prepare: c => { c.type = 'wsl-file' },
  },
  // Local file browser: a dual-pane view over the local filesystem (both
  // panes are local; the "remote" pane is a second local view with its own
  // cwd). No credentials, no transport.
  'local-file': {
    uiType: 'sftp',
    needsCredentials: false,
    title: c => c.name || t('conn.localFiles'),
  },
  // Container file browser: docker exec/cp backed file session over a
  // container connection. The config carries containerFileConnId +
  // containerFileContainerId; CreateSession intercepts this kind in App.
  // sessionFirst: probe the container BEFORE opening a tab, so shell-less
  // containers (k8s pause etc.) fail as a toast instead of a closing tab.
  'container-file': {
    uiType: 'sftp',
    needsCredentials: false,
    sessionFirst: true,
    title: c => c.name || 'Container Files',
    prepare: c => { c.type = 'container-file' },
    onError: (panelId, e) => {
      usePanelStore().removePanel(panelId)
      msg.error(String((e as any)?.message || e))
    },
  },
}

function isPanelType(type: ConnectionConfig['type']): type is Extract<ConnectionConfig['type'], PanelType> {
  switch (type) {
    case 'redis':
    case 'mongodb':
    case 'elasticsearch':
    case 'opensearch':
    case 'scp':
    case 'ftp':
    case 'smb':
    case 'webdav':
    case 's3':
    case 'wsl-file':
    case 'local-file':
    case 'container-file':
    case 'workspace':
      return false
    default:
      return true
  }
}

export function panelTypeForConnection(type: ConnectionConfig['type']): PanelType {
  const spec = SPECS[type]
  if (spec?.panelType) return spec.panelType
  if (spec?.uiType) return spec.uiType
  return isPanelType(type) ? type : 'other'
}

async function runSpec(key: string, config: ConnectionConfig, spec: ConnectSpec, opts: LaunchOptions) {
  const panelStore = usePanelStore()
  const tabStore = useTabStore()
  const sessionStore = useSessionStore()
  const persist = opts.persist ?? true
  spec.prepare?.(config)

  if (spec.needsCredentials !== false && deps) {
    const resolved = await deps.ensureCredentials(config)
    if (!resolved) return
    config = resolved
  }

  const displayTitle = (spec.title ?? userHost)(config)
  const uiType = spec.uiType ?? key
  const panelKind = (spec.panelType ?? uiType) as Parameters<typeof panelStore.createPanel>[1]
  const panel = panelStore.createPanel(config, panelKind)
  if (opts.initialPath) panel.initialPath = opts.initialPath
  panelStore.updateTitle(panel.id, displayTitle)
  const reposition = opts.prevStart && deps ? deps.closeStartAndReposition(opts.prevStart) : null

  const tabKind = uiType as Parameters<typeof tabStore.createTab>[0]
  let tab: { id: string } | null = null
  const openTab = () => {
    const t = useTabStore().createTab(tabKind, displayTitle, panel.id, spec.tabExtra?.(config), opts.afterTabId)
    reposition?.(t.id)
    panelStore.movePanelToTab(panel.id, t.id)
    return t
  }

  const sessionType = spec.componentSession ? undefined : resolveSessionType(key, spec, config)
  if (!sessionType) {
    // Session lifecycle belongs to the tab's content component: panel + tab
    // only.
    openTab()
    if (persist) RecordRecentConnection(config.id)
    return
  }

  if (!spec.sessionFirst) {
    tab = openTab()
    if (persist) RecordRecentConnection(config.id)
  }

  try {
    const info = await CreateSession(sessionType, config)
    // proxyAddr capture is not gated on sessionFirst: RDP keeps the
    // tab-first flow but its proxy URL must survive into the tab exactly like
    // VNC/SPICE. Only VNC/SPICE/RDP sessions ever return proxyAddr.
    if (info?.proxyAddr) panelStore.setProxyAddr(panel.id, info.proxyAddr)
    panelStore.bindSession(panel.id, info.id)
    if (spec.initSession) sessionStore.initSession(info.id)
    if (spec.sessionFirst) {
      tab = openTab()
      if (persist) RecordRecentConnection(config.id)
    }
  } catch (e) {
    // 有 onError 的类型（如 container-file）自行决定错误呈现，控制台不再刷堆栈
    if (!spec.onError) console.error(`Failed to create ${sessionType} session:`, e)
    if (spec.onError) {
      spec.onError(panel.id, e)
    } else {
      if (tab) tabStore.closeTab(tab.id)
      panelStore.removePanel(panel.id)
    }
  }
}
