import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useTabStore } from './tabStore'
import { usePanelStore } from './panelStore'

describe('background MCP tabs', () => {
  afterEach(() => {
    const store = useTabStore()
    for (const tab of store.mcpTabs) store.removeMcpTab(tab.id)
    for (const tab of [...store.tabs]) store.closeTab(tab.id)
  })

  it('keeps multiple new sessions out of the normal tab bar and leaves focus alone', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    const home = store.createStartTab()
    const first = store.createMcpTab('Fixture A', 'mcp-panel-a')
    const second = store.createMcpTab('Fixture B', 'mcp-panel-b')

    expect(store.tabs).toEqual([home])
    expect(store.activeTab).toEqual(home)
    expect(store.mcpTabs).toEqual([first, second])

    // The ordinary tab close path can only see the normal tab list.
    expect(store.closeTab(first.id)).toEqual([])
    expect(store.mcpTabs).toEqual([first, second])
  })

  it('removes a background tab without touching the normal tab state', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    const home = store.createStartTab()
    const first = store.createMcpTab('Fixture A', 'mcp-panel-a')
    const second = store.createMcpTab('Fixture B', 'mcp-panel-b')

    expect(store.removeMcpTab(first.id)).toEqual(first)
    expect(store.removeMcpTab(first.id)).toBeUndefined()
    expect(store.activeTab).toEqual(home)
    expect(store.mcpTabs).toEqual([second])
  })
})

describe('silent foreground MCP tabs', () => {
  afterEach(() => {
    const store = useTabStore()
    for (const tab of store.mcpTabs) store.removeMcpTab(tab.id)
    for (const tab of [...store.tabs]) store.closeTab(tab.id)
  })

  it('appends new foreground tabs without stealing focus from the active tab', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    const current = store.createTerminalTab('Work', 'panel-work')
    const second = store.createTerminalTab('Other', 'panel-other')
    store.setActiveTab(current.id)

    const mcp1 = store.createTerminalTab('MCP 1', 'panel-mcp-1', undefined, { activate: false })
    const mcp2 = store.createTerminalTab('MCP 2', 'panel-mcp-2', undefined, { activate: false })

    expect(store.activeTabId).toBe(current.id)
    expect(store.activeTab).toEqual(current)
    expect(store.tabs.map(t => t.id)).toEqual([current.id, second.id, mcp1.id, mcp2.id])
  })

  it('preserves focus on the start tab when opening silently', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    const start = store.createStartTab()

    const mcpTab = store.createTerminalTab('MCP 1', 'panel-mcp-1', undefined, { activate: false })

    expect(store.activeTabId).toBe(start.id)
    expect(store.tabs.map(t => t.id)).toEqual([start.id, mcpTab.id])
  })

  it('activates a silent tab only when no active tab exists yet', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    expect(store.activeTabId).toBeNull()

    const mcpTab = store.createTerminalTab('MCP 1', 'panel-mcp-1', undefined, { activate: false })

    expect(store.activeTabId).toBe(mcpTab.id)
    expect(store.tabs).toEqual([mcpTab])
  })
})

describe('tabStore.addNewPanelToWorkspace', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('adds a new panel beside the requested panel and activates it', () => {
    const store = useTabStore()
    const workspace = store.createWorkspaceTab('Workspace', ['panel-a'], {
      root: { type: 'leaf', panelId: 'panel-a' },
    })

    expect(store.addNewPanelToWorkspace(workspace.id, 'panel-b', 'panel-a')).toBe(true)
    expect(workspace.panelIds).toEqual(['panel-a', 'panel-b'])
    expect(workspace.activePanelId).toBe('panel-b')
    expect(workspace.layout.root).toEqual({
      type: 'split',
      direction: 'horizontal',
      sizes: [0.5, 0.5],
      children: [
        { type: 'leaf', panelId: 'panel-a' },
        { type: 'leaf', panelId: 'panel-b' },
      ],
    })
  })

  it('returns false when the target workspace no longer exists', () => {
    const store = useTabStore()
    expect(store.addNewPanelToWorkspace('missing', 'panel-b')).toBe(false)
  })

  it('accepts the first panel on an empty workspace (placeholder root)', () => {
    const store = useTabStore()
    const workspace = store.createWorkspaceTab('Workspace', [], {
      root: { type: 'leaf', panelId: '' },
    })

    expect(store.addNewPanelToWorkspace(workspace.id, 'panel-a')).toBe(true)
    expect(workspace.panelIds).toEqual(['panel-a'])
    expect(workspace.activePanelId).toBe('panel-a')
    expect(workspace.layout.root).toEqual({ type: 'leaf', panelId: 'panel-a' })
  })

  it('honors direction and insertBefore placement (drop-position split)', () => {
    const store = useTabStore()
    const workspace = store.createWorkspaceTab('Workspace', ['panel-a'], {
      root: { type: 'leaf', panelId: 'panel-a' },
    })

    expect(store.addNewPanelToWorkspace(workspace.id, 'panel-b', 'panel-a', 'vertical', true)).toBe(true)
    expect(workspace.layout.root).toEqual({
      type: 'split',
      direction: 'vertical',
      sizes: [0.5, 0.5],
      children: [
        { type: 'leaf', panelId: 'panel-b' },
        { type: 'leaf', panelId: 'panel-a' },
      ],
    })
  })
})

describe('tabStore.dissolveWorkspace', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  function seedWorkspace(count: number) {
    const store = useTabStore()
    const panelStore = usePanelStore()
    const panelIds = Array.from({ length: count }, (_, i) => {
      const p = panelStore.createPanel(null, 'ssh')
      panelStore.updateTitle(p.id, `Panel ${i}`)
      return p.id
    })
    const layout = panelIds.length === 1
      ? { root: { type: 'leaf' as const, panelId: panelIds[0] } }
      : {
          root: {
            type: 'split' as const,
            direction: 'horizontal' as const,
            sizes: panelIds.map(() => 1 / panelIds.length),
            children: panelIds.map(id => ({ type: 'leaf' as const, panelId: id })),
          },
        }
    const ws = store.createWorkspaceTab('WS', [...panelIds], layout)
    for (const id of panelIds) panelStore.movePanelToTab(id, ws.id)
    return { store, ws, panelStore, panelIds }
  }

  it('splices member panels back as terminal tabs in visual order', () => {
    const { store, ws, panelStore, panelIds } = seedWorkspace(3)
    const before = store.tabs.length

    const created = store.dissolveWorkspace(ws.id)

    expect(created.map(t => t.panelId)).toEqual(panelIds)
    expect(created.every(t => t.type === 'terminal')).toBe(true)
    // Workspace gone, 3 terminal tabs in its place
    expect(store.tabs.some(t => t.id === ws.id)).toBe(false)
    expect(store.tabs.length).toBe(before - 1 + 3)
    // Panels are re-pointed at the new tabs and still alive in the panel store
    created.forEach(t => expect(panelStore.getPanel(t.panelId)?.tabId).toBe(t.id))
    // First created tab becomes active
    expect(store.activeTabId).toBe(created[0].id)
  })

  it('clears broadcast participation but keeps AI lock', () => {
    const { store, ws, panelIds } = seedWorkspace(2)
    const [a, b] = panelIds
    expect(store.acquireAILocks('session-1', [a]).ok).toBe(true)
    store.toggleBroadcastPanel(a)
    store.toggleBroadcastPanel(b)
    expect([...store.getAllBroadcastPanelIds()].sort()).toEqual([a, b].sort())

    store.dissolveWorkspace(ws.id)

    expect(store.getAllBroadcastPanelIds()).toEqual([])
    expect(store.isPanelAILocked(a)).toBe(true)
  })

  it('clears drag tracking when dissolving mid-drag', () => {
    const { store, ws } = seedWorkspace(1)
    store.setDraggingTabId(ws.id)

    store.dissolveWorkspace(ws.id)

    expect(store.draggingTabId).toBeNull()
  })

  it('returns empty for a missing workspace', () => {
    const store = useTabStore()
    expect(store.dissolveWorkspace('missing')).toEqual([])
  })
})

describe('tabStore.applyWorkspaceLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  function seedPanel(id: string) {
    const panelStore = usePanelStore()
    const p = panelStore.createPanel(null, 'ssh')
    // Tests need a deterministic id; re-key the map entry.
    panelStore.panels.delete(p.id)
    p.id = id
    panelStore.panels.set(id, p)
    return p
  }

  it('sets the layout and derives panelIds', () => {
    const store = useTabStore()
    const ws = store.createWorkspaceTab('WS', [], { root: { type: 'leaf', panelId: '' } })
    seedPanel('p1')
    seedPanel('p2')

    const ok = store.applyWorkspaceLayout(ws.id, {
      root: {
        type: 'split',
        direction: 'horizontal',
        sizes: [0.5, 0.5],
        children: [
          { type: 'leaf', panelId: 'p1' },
          { type: 'leaf', panelId: 'p2' },
        ],
      },
    })

    expect(ok).toBe(true)
    expect(ws.panelIds).toEqual(['p1', 'p2'])
    expect(ws.layout.root.type).toBe('split')
  })

  it('prunes leaves referencing dead panels and collapses splits', () => {
    const store = useTabStore()
    const ws = store.createWorkspaceTab('WS', [], { root: { type: 'leaf', panelId: '' } })
    seedPanel('alive')

    store.applyWorkspaceLayout(ws.id, {
      root: {
        type: 'split',
        direction: 'horizontal',
        sizes: [0.5, 0.5],
        children: [
          { type: 'leaf', panelId: 'alive' },
          { type: 'leaf', panelId: 'ghost' },
        ],
      },
    })

    expect(ws.panelIds).toEqual(['alive'])
    expect(ws.layout.root).toEqual({ type: 'leaf', panelId: 'alive' })
  })

  it('rejects a fully-dead layout without corrupting the workspace', () => {
    const store = useTabStore()
    const ws = store.createWorkspaceTab('WS', [], { root: { type: 'leaf', panelId: '' } })

    const ok = store.applyWorkspaceLayout(ws.id, { root: { type: 'leaf', panelId: 'ghost' } })

    expect(ok).toBe(false)
    expect(ws.layout.root).toEqual({ type: 'leaf', panelId: '' })
  })
})

describe('tabStore.buildGridLayout', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('returns a single leaf for one panel', () => {
    const store = useTabStore()
    expect(store.buildGridLayout(['p1'])).toEqual({ root: { type: 'leaf', panelId: 'p1' } })
  })

  it('balances three panels into a 1-vs-2 split with equal areas', () => {
    const store = useTabStore()
    const layout = store.buildGridLayout(['p1', 'p2', 'p3'])
    expect(layout.root).toEqual({
      type: 'split',
      direction: 'horizontal',
      sizes: [1 / 3, 2 / 3],
      children: [
        { type: 'leaf', panelId: 'p1' },
        {
          type: 'split',
          direction: 'vertical',
          sizes: [0.5, 0.5],
          children: [
            { type: 'leaf', panelId: 'p2' },
            { type: 'leaf', panelId: 'p3' },
          ],
        },
      ],
    })
  })

  it('handles five panels without degenerate chains', () => {
    const store = useTabStore()
    const root = store.buildGridLayout(['p1', 'p2', 'p3', 'p4', 'p5']).root
    expect(root.type).toBe('split')
    const leaves = store.collectPanelIds(root)
    expect(leaves).toEqual(['p1', 'p2', 'p3', 'p4', 'p5'])
  })
})

describe('tabStore tab rename request', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('tracks which tab was asked to rename and clears the request', () => {
    const store = useTabStore()
    expect(store.renamingTabId).toBeNull()
    store.beginTabRename('tab-1')
    expect(store.renamingTabId).toBe('tab-1')
    store.endTabRename()
    expect(store.renamingTabId).toBeNull()
  })
})

describe('note tabs', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    const store = useTabStore()
    for (const tab of [...store.tabs]) store.closeTab(tab.id)
  })

  it('opens one tab per note and activates the existing one on reopen', () => {
    const store = useTabStore()
    const first = store.createNoteTab('note-1', 'Note One')
    const other = store.createNoteTab('note-2', 'Note Two')
    const reopened = store.createNoteTab('note-1', 'Note One')

    expect(reopened.id).toBe(first.id)
    expect(store.tabs).toHaveLength(2)
    expect(store.activeTabId).toBe(first.id)
    expect(store.tabs.map(t => t.id)).toEqual([first.id, other.id])
  })

  it('closes a note tab without touching panels', () => {
    const store = useTabStore()
    const panelStore = usePanelStore()
    const panel = panelStore.createPanel(null, 'tools')
    const toolsTab = store.createTab('tools', 'Tools', panel.id)
    const noteTab = store.createNoteTab('note-1', 'Note One')

    expect(store.closeTab(noteTab.id)).toEqual([])
    expect(panelStore.getPanel(panel.id)).toBeTruthy()
    expect(store.tabs.map(t => t.id)).toEqual([toolsTab.id])
  })
})
