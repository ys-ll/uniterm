import { defineStore } from 'pinia'
import { reactive, shallowReactive } from 'vue'
import type { Panel, PanelStatus, ConnectionConfig } from '../types/workspace'
import { DisableSessionOutputLog, RegisterSessionForPanel, UnregisterSession } from '../../bindings/github.com/ys-ll/uniterm/app'

export interface TransferFileState {
  path: string
  status: 'running' | 'done' | 'failed'
}

export interface TransferTaskUI {
  id: string
  type: 'upload' | 'download'
  name: string
  // Full source/target paths from the backend's start payload — the retry
  // spec round-trips these back to SftpRetryTransfer.
  localPath: string
  remotePath: string
  percentage: number
  speed: string
  eta: string
  status: 'running' | 'paused' | 'done' | 'error' | 'cancelled'
  lastBytes: number
  lastTime: number
  total: number
  // Directory-transfer detail (empty for single-file tasks).
  fileCount: number
  completedFiles: number
  currentFile: string
  files: TransferFileState[]
  failedFiles: { path: string; error: string }[]
}

export interface VNCCache {
  rfb: any
  container: HTMLDivElement
}

export interface SPICECache {
  sc: any
  container: HTMLDivElement
}

// shallowReactive: vncCaches/spiceCaches 持有 RFB/DOM 实例，深层 reactive 代理会破坏实例方法且浪费性能。
// panels is a deep reactive Map (v1.10 semantics): components hold the panel
// objects long-term (props, watches on panel.sessionId), so in-place property
// mutations must propagate. shallowReactive here made Map values raw objects
// whose mutations were invisible to Vue — reconnect's bindSession then never
// reached BaseTerminal's sessionId watch (issue #1232).
const panelState = shallowReactive<{
  panels: Map<string, Panel>
  transferTasks: Map<string, TransferTaskUI[]>
  proxyAddrs: Map<string, string>
  vncCaches: Map<string, VNCCache>
  spiceCaches: Map<string, SPICECache>
}>({
  panels: reactive(new Map()),
  // Deep reactive too: consumers capture the task array once at setup
  // (FileTabContent) or via computed (FileSidebar), and transferTaskCenter
  // mutates it in place — pushes/property writes must notify those views.
  transferTasks: reactive(new Map()),
  proxyAddrs: shallowReactive(new Map()),
  vncCaches: new Map(),
  spiceCaches: new Map()
})

export const usePanelStore = defineStore('panel', () => {
  function makeTitleUnique(title: string, excludePanelId?: string): string {
    const others = [...panelState.panels.values()]
      .filter(p => p.id !== excludePanelId)
      .map(p => p.title)
    if (!others.includes(title)) return title
    let n = 2
    while (others.includes(`${title} (${n})`)) n++
    return `${title} (${n})`
  }

  function createPanel(config: ConnectionConfig | null, type: Panel['type'] = 'ssh'): Panel {
    const id = `panel-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
    let title: string
    if (type === 'local') {
      title = 'Local'
    } else if (config) {
      title = `${config.host} ${config.user}`
    } else {
      title = 'New Panel'
    }
    const uniqueTitle = makeTitleUnique(title)
    const panel: Panel = {
      id,
      tabId: '',
      type,
      sessionId: null,
      title: uniqueTitle,
      status: 'disconnected',
      config
    }
    panelState.panels.set(id, panel)
    return panel
  }

  function removePanel(id: string) {
    const p = panelState.panels.get(id)
    // Close any active output log so the footer banner is written and
    // the file handle is released. Fire-and-forget; the backend logs
    // any error via its own facilities.
    DisableSessionOutputLog(id).catch(() => {})
    if (p?.sessionId) {
      UnregisterSession(p.sessionId).catch(() => {})
    }
    panelState.proxyAddrs.delete(id)
    panelState.panels.delete(id)
  }

  function getPanel(id: string): Panel | undefined {
    return panelState.panels.get(id)
  }

  function bindSession(panelId: string, sessionId: string) {
    const p = panelState.panels.get(panelId)
    if (!p) return
    const prev = p.sessionId
    // panels is a deep reactive Map, so the property mutation itself notifies
    // every subscriber (props.sessionId bindings, watches).
    p.sessionId = sessionId

    // Tell the backend which panel this session belongs to so per-panel
    // output logging survives reconnects. The previous session's binding
    // is dropped best-effort — if it's already gone the backend no-ops.
    if (prev && prev !== sessionId) {
      UnregisterSession(prev).catch(() => {})
    }
    if (sessionId) {
      RegisterSessionForPanel(sessionId, panelId).catch(() => {})
    }
  }

  function updateStatus(panelId: string, status: PanelStatus) {
    const p = panelState.panels.get(panelId)
    if (p) p.status = status
  }

  function updateTitle(panelId: string, title: string) {
    const p = panelState.panels.get(panelId)
    if (!p) return
    p.title = makeTitleUnique(title, panelId)
  }

  function setOutputLog(panelId: string, state: { enabled: boolean; path: string }) {
    const p = panelState.panels.get(panelId)
    if (p) p.outputLog = state
  }

  function movePanelToTab(panelId: string, tabId: string) {
    const p = panelState.panels.get(panelId)
    if (p) p.tabId = tabId
  }

  const EMPTY_TRANSFER_TASKS: TransferTaskUI[] = []

  // Mutating accessor: creates the list so transfer events have a target.
  function getTransferTasks(panelId: string): TransferTaskUI[] {
    if (!panelId) return []
    if (!panelState.transferTasks.has(panelId)) {
      panelState.transferTasks.set(panelId, [])
    }
    return panelState.transferTasks.get(panelId)!
  }

  // Non-creating read for computed/template callers. Calling getTransferTasks
  // from a computed lazily creates empty arrays for every panel a tab touches
  // (including companion __sftp keys) that cleanup then has to chase down.
  function peekTransferTasks(panelId: string): TransferTaskUI[] {
    if (!panelId) return EMPTY_TRANSFER_TASKS
    return panelState.transferTasks.get(panelId) ?? EMPTY_TRANSFER_TASKS
  }

  function removeTransferTasks(key: string) {
    if (!key) return
    panelState.transferTasks.delete(key)
    // Closing a panel also drops its companion file-panel transfers; callers
    // pass either the base panel id or the derived __sftp key.
    panelState.transferTasks.delete(`${key}__sftp`)
  }

  function setProxyAddr(panelId: string, addr: string) {
    panelState.proxyAddrs.set(panelId, addr)
  }

  function getProxyAddr(panelId: string): string | undefined {
    return panelState.proxyAddrs.get(panelId)
  }

  function removeProxyAddr(panelId: string) {
    panelState.proxyAddrs.delete(panelId)
  }

  function setVNCCache(panelId: string, cache: VNCCache) {
    panelState.vncCaches.set(panelId, cache)
  }

  function getVNCCache(panelId: string): VNCCache | undefined {
    return panelState.vncCaches.get(panelId)
  }

  function removeVNCCache(panelId: string) {
    const cached = panelState.vncCaches.get(panelId)
    if (cached) {
      if (cached.container.parentNode) {
        cached.container.parentNode.removeChild(cached.container)
      }
      panelState.vncCaches.delete(panelId)
    }
  }

  function disconnectVNCCache(panelId: string) {
    const cached = panelState.vncCaches.get(panelId)
    if (cached) {
      try { cached.rfb?.disconnect() } catch (_) {}
    }
  }

  function setSPICECache(panelId: string, cache: SPICECache) {
    panelState.spiceCaches.set(panelId, cache)
  }

  function getSPICECache(panelId: string): SPICECache | undefined {
    return panelState.spiceCaches.get(panelId)
  }

  function removeSPICECache(panelId: string) {
    const cached = panelState.spiceCaches.get(panelId)
    if (cached) {
      if (cached.container.parentNode) {
        cached.container.parentNode.removeChild(cached.container)
      }
      panelState.spiceCaches.delete(panelId)
    }
  }

  function disconnectSPICECache(panelId: string) {
    const cached = panelState.spiceCaches.get(panelId)
    if (cached) {
      try { cached.sc?.stop() } catch (_) {}
    }
  }

  // Merge-patch a panel's config snapshot (e.g. the tab-menu color change).
  // Panels live in a shallowReactive map — the nested config object is not
  // reactive on its own, so the entry is re-set to trigger subscribers.
  function updatePanelConfig(panelId: string, patch: Partial<ConnectionConfig>) {
    const p = panelState.panels.get(panelId)
    if (!p) return
    p.config = p.config ? { ...p.config, ...patch } : ({ ...patch } as ConnectionConfig)
    panelState.panels.set(panelId, p)
  }

  return {
    panels: panelState.panels,
    transferTasks: panelState.transferTasks,
    proxyAddrs: panelState.proxyAddrs,
    vncCaches: panelState.vncCaches,
    getTransferTasks,
    peekTransferTasks,
    removeTransferTasks,
    createPanel,
    removePanel,
    getPanel,
    bindSession,
    updateStatus,
    updateTitle,
    setOutputLog,
    movePanelToTab,
    updatePanelConfig,
    setProxyAddr,
    getProxyAddr,
    removeProxyAddr,
    setVNCCache,
    getVNCCache,
    removeVNCCache,
    disconnectVNCCache,
    setSPICECache,
    getSPICECache,
    removeSPICECache,
    disconnectSPICECache
  }
})
