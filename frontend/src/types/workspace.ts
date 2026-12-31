export type PanelType = 'ssh' | 'telnet' | 'winrm' | 'mosh' | 'sftp' | 'settings' | 'rdp' | 'vnc' | 'spice' | 'local' | 'wsl' | 'database' | 'monitor' | 'serial' | 'tcp' | 'k8s' | 'container' | 'container-exec' | 'x11-desktop' | 'netscan' | 'web' | 'tools' | 'other'
export type PanelStatus = 'connecting' | 'connected' | 'disconnected' | 'error'

import type { ConnectionConfig } from './session'
export type { ConnectionConfig }

import type { K8sTab } from './k8s'
export type { K8sTab }

import type { ContainerTab } from './container'
export type { ContainerTab }

export interface Panel {
  id: string
  tabId: string
  type: PanelType
  sessionId: string | null
  title: string
  status: PanelStatus
  config: ConnectionConfig | null
  outputLog?: { enabled: boolean; path: string }
  // Initial remote directory the file tab should open at (terminal cwd via
  // the "open SFTP" context menu, or the sidebar's current directory via
  // "open standalone tab"). Consumed once by the tab content on first load.
  initialPath?: string
  // Web (embedded browser) panels only: the running loopback proxy's ID,
  // written by BrowserTabContent after WebProxyStart. Tab duplication reads
  // it to fetch the URL the source tab is currently viewing; popup tabs
  // inherit it to SHARE the source tab's proxy (same origin = same
  // localStorage/cookies, so popups need no second login).
  webProxyId?: string
  // Web panels: the inherited/shared proxy's loopback base URL
  // (https://127.0.0.1:<port>). Set alongside webProxyId.
  webProxyLocalUrl?: string
  // Web popup panels only: the source page's localStorage/sessionStorage
  // snapshot, captured at popup-open time. The popup's injected script asks
  // for it on boot (storage-request) and merges it into its own storage —
  // appliance viewers (MegaRAC KVM) read their session keys from there.
  // Consumed once.
  webStorageHandoff?: { local: Record<string, string>; session: Record<string, string> }
  // Web panels: the URL the tab is currently viewing, updated by the proxy's
  // page events (full document loads) and the injected script's SPA reports
  // (pushState/replaceState/popstate/hashchange). Tab duplication prefers it
  // over the saved entry URL.
  webCurrentUrl?: string
}

export interface PanelLayout {
  root: LayoutNode
}

export type LayoutNode =
  | { type: 'leaf'; panelId: string }
  | { type: 'split'; direction: 'horizontal' | 'vertical'; children: LayoutNode[]; sizes: number[] }

// ── Tab types ──

export type Tab = TerminalTab | SettingsTab | WorkspaceTab | SFTPTab | RDPTab | VNCTab | SPICETab | DBTab | MonitorTab | StartTab | K8sTab | ContainerTab | X11DesktopTab | NetscanTab | WebTab | ToolsTab | NoteTab

// Standalone note tab: edits one note in the main tab area. Pure UI tab with
// no backing panel/session; closed tabs leave the note itself untouched.
export interface NoteTab {
  type: 'note'
  id: string
  noteId: string
  name: string
  locked?: boolean
}

export interface ToolsTab {
  type: 'tools'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface TerminalTab {
  type: 'terminal'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface SettingsTab {
  type: 'settings'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface WorkspaceTab {
  type: 'workspace'
  id: string
  name: string
  panelIds: string[]
  layout: PanelLayout
  activePanelId: string | null
  maximizedPanelId?: string | null
  locked?: boolean
  // Connection id of the saved-workspace record this tab was saved to / opened
  // from. Set after the first save so the next save updates in place.
  savedWorkspaceId?: string
}

export interface SFTPTab {
  type: 'sftp'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface RDPTab {
  type: 'rdp'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface VNCTab {
  type: 'vnc'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

// Embedded browser tab (issue #841): an iframe over the backend loopback
// reverse proxy. The connection config carries the URL in host + the optional SSH
// proxy egress; extra carries the proxy handle returned by WebProxyStart.
export interface WebTab {
  type: 'web'
  id: string
  panelId: string
  name: string
  locked?: boolean
  proxyId?: string
}

export interface DBTab {
  type: 'database' | 'mongodb' | 'redis' | 'elasticsearch' | 'opensearch' | 'valkey'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface SPICETab {
  type: 'spice'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface X11DesktopTab {
  type: 'x11-desktop'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface MonitorTab {
  type: 'monitor'
  id: string
  panelId: string
  name: string
  locked?: boolean
}

export interface StartTab {
  type: 'start'
  id: string
  name: string
  viewMode: 'home' | 'group'
  groupId?: string
  locked?: boolean
}

export interface NetscanTab {
  type: 'netscan'
  id: string
  panelId: string
  name: string
  locked?: boolean
}
