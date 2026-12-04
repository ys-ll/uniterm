import { afterEach, describe, expect, it } from 'vitest'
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

  it('restores the previous tab and reopens the same panel and session', () => {
    setActivePinia(createPinia())
    const store = useTabStore()
    const panels = usePanelStore()
    const home = store.createStartTab()
    const panel = panels.createPanel(null)
    panel.sessionId = 'mcp-session-a'
    const first = store.createMcpTab('Fixture A', panel.id)
    const second = store.createMcpTab('Fixture B', 'mcp-panel-b')

    store.showMcpTab(first.id)
    expect(store.getActivePanelId()).toBe(panel.id)
    store.showMcpTab(second.id)
    expect(store.hideMcpTab(second.id)).toBe(true)
    expect(store.activeTab).toEqual(home)

    store.showMcpTab(first.id)
    expect(store.activeTab).toEqual(first)
    expect(panels.getPanel(store.getActivePanelId()!)?.sessionId).toBe('mcp-session-a')
    expect(store.removeMcpTab(first.id)).toEqual(first)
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
