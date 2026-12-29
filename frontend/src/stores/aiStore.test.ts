// AI session store behaviors:
//
// 1. Default naming (issue #1036): a new session created while a terminal is
//    connected is named after that terminal's connection, so the history list
//    stays identifiable as it grows. Without a terminal the generic label
//    stays. The first user message then appends its first sentence to that
//    label; a manual rename is never overwritten.
// 2. Session-boundary binding: creating a new session or switching to another
//    session clears the locked panel, so the next conversation re-locks onto
//    whatever terminal is active at that moment.

import { describe, expect, it, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(() => () => {}), Off: vi.fn() },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  LoadAISessions: vi.fn().mockResolvedValue({ sessions: [], currentSessionId: '' }),
  SaveAISessionChanges: vi.fn().mockResolvedValue(undefined),
  DisableSessionOutputLog: vi.fn().mockResolvedValue(undefined),
  RegisterSessionForPanel: vi.fn().mockResolvedValue(undefined),
  UnregisterSession: vi.fn().mockResolvedValue(undefined),
  LoadLocalState: vi.fn().mockResolvedValue({}),
  SaveLocalState: vi.fn().mockResolvedValue(undefined),
}))

import { useAIStore } from './aiStore'
import { useTabStore } from './tabStore'
import { usePanelStore } from './panelStore'
import { t } from '../i18n'
import type { ConnectionConfig } from '../types/session'

describe('replaying saved tool calls', () => {
  it('repairs an empty string input without mutating saved history', () => {
    setActivePinia(createPinia())
    const ai = useAIStore()
    const raw = { role: 'assistant', content: [{ type: 'tool_use', id: 't1', name: 'interrupt_command', input: '' }] }
    const history = [
      { id: 'a', role: 'assistant' as const, content: '', _rawApiMsg: raw },
      { id: 'b', role: 'tool' as const, content: 'done', tool_call_id: 't1' },
    ]
    const conversation = ai.buildConversation(history)
    expect(conversation[0].content).toEqual([{ type: 'tool_use', id: 't1', name: 'interrupt_command', input: {} }])
    expect(raw.content[0].input).toBe('')
  })

  it.each([null, [], 'invalid', 42])('repairs invalid saved input %s', (input) => {
    setActivePinia(createPinia())
    const ai = useAIStore()
    const history = [
      { id: 'a', role: 'assistant' as const, content: '', _rawApiMsg: { content: [{ type: 'tool_use', id: 't1', input }] } },
      { id: 'b', role: 'tool' as const, content: 'done', tool_call_id: 't1' },
    ]
    expect(ai.buildConversation(history)[0].content).toEqual([{ type: 'tool_use', id: 't1', input: {} }])
  })
})

function sshConfig(overrides: Partial<ConnectionConfig> = {}): ConnectionConfig {
  return {
    id: 'conn-1',
    name: 'prod-web',
    type: 'ssh',
    host: '10.0.0.1',
    port: 22,
    user: 'root',
    authType: 'password',
    ...overrides,
  } as ConnectionConfig
}

// tabState is a module-level reactive singleton (not pinia state), so tabs
// created by earlier tests in this file leak into later ones — close them
// so "no active terminal" cases start clean.
function closeAllTabs() {
  const tabStore = useTabStore()
  for (const tab of [...tabStore.tabs]) {
    tabStore.closeTab(tab.id)
  }
  tabStore.clearAILockedPanels()
}

function setupTerminalPanel(cfg: ConnectionConfig | null): string {
  closeAllTabs()
  const tabStore = useTabStore()
  const panelStore = usePanelStore()
  const panel = panelStore.createPanel(cfg, 'ssh')
  const tab = tabStore.createTerminalTab('test', panel.id)
  tabStore.setActiveTab(tab.id)
  return panel.id
}

describe('session default naming from the active terminal (#1036)', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    closeAllTabs()
    await useAIStore().init()
  })

  it('names a new session after the active terminal connection', () => {
    const ai = useAIStore()
    setupTerminalPanel(sshConfig())
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    expect(s.name).toBe('prod-web')
  })

  it('falls back to user@host when the connection has no name', () => {
    const ai = useAIStore()
    setupTerminalPanel(sshConfig({ name: '' }))
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    expect(s.name).toBe('root@10.0.0.1')
  })

  it('keeps the generic label without an active terminal', () => {
    const ai = useAIStore()
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    expect(s.name).toBe(t('ai.newSession'))
  })

  it('falls back to the tab name for a config-less panel', () => {
    const ai = useAIStore()
    setupTerminalPanel(null)
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    expect(s.name).toBe('test')
  })

  it('prefers the session\'s associated terminal over the active tab', () => {
    const ai = useAIStore()
    const tabStore = useTabStore()
    const panelStore = usePanelStore()
    const prodPanelId = setupTerminalPanel(sshConfig()) // active tab: prod-web
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!

    const dbPanel = panelStore.createPanel(sshConfig({ id: 'conn-2', name: 'db', host: '10.0.0.2' }), 'ssh')
    const dbTab = tabStore.createTerminalTab('db', dbPanel.id)
    ai.ensureBoundPanel(s.id, dbPanel.id)
    // Move focus back to the prod tab; the bound terminal still wins.
    const prodTab = tabStore.tabs.find(tab => tab.type === 'terminal' && tab.panelId === prodPanelId)!
    tabStore.setActiveTab(prodTab.id)
    expect(dbTab.id).not.toBe(prodTab.id)
    tabStore.setActiveTab(prodTab.id)

    ai.addMessage({ id: 'msg-1', role: 'user', content: 'ping' })
    expect(s.name.startsWith('db')).toBe(true)
  })

  it('the first user message combines the host label with the first sentence', () => {
    const ai = useAIStore()
    setupTerminalPanel(sshConfig())
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'a fairly long first message' })
    expect(s.name).toBe('prod-web: a fairly long first ...')
  })

  it('the first user message still auto-names generic-label sessions', () => {
    const ai = useAIStore()
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'hello world this is a long message' })
    expect(s.name).toBe('hello world this is ...')
  })

  it('a manual rename survives the first user message', () => {
    const ai = useAIStore()
    setupTerminalPanel(sshConfig())
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.renameSession(s.id, 'my own name')
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'hello world' })
    expect(s.name).toBe('my own name')
  })

  it('an explicit name argument wins over the host label', () => {
    const ai = useAIStore()
    setupTerminalPanel(sshConfig())
    ai.createSession('custom topic')
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    expect(s.name).toBe('custom topic')
  })
})

describe('session terminal association persists across session changes', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    closeAllTabs()
    setupTerminalPanel(sshConfig())
    await useAIStore().init()
  })

  it('createSession keeps other sessions\' bound terminals and running locks', () => {
    const ai = useAIStore()
    const tabStore = useTabStore()
    const firstId = ai.currentSessionId!
    ai.ensureBoundPanel(firstId, 'panel-1')
    expect(tabStore.acquireAILocks(firstId, ['panel-1']).ok).toBe(true)

    ai.createSession()

    expect(ai.getBoundPanelIds(firstId)).toEqual(['panel-1'])
    expect(tabStore.getAIPanelOwner('panel-1')).toBe(firstId)
    expect(tabStore.isPanelAILocked('panel-1')).toBe(true)
  })

  it('switchSession keeps each session\'s bound terminals', () => {
    const ai = useAIStore()
    const firstId = ai.currentSessionId!
    ai.ensureBoundPanel(firstId, 'panel-1')
    ai.createSession()
    const secondId = ai.currentSessionId!
    ai.ensureBoundPanel(secondId, 'panel-2')

    ai.switchSession(firstId)
    expect(ai.getBoundPanelIds()).toEqual(['panel-1'])
    ai.switchSession(secondId)
    expect(ai.getBoundPanelIds()).toEqual(['panel-2'])
  })
})

describe('session status and runtime isolation', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    closeAllTabs()
    setupTerminalPanel(sshConfig())
    await useAIStore().init()
  })

  it('marks sessions blank, active and running independently', () => {
    const ai = useAIStore()
    const blankId = ai.currentSessionId!
    ai.createSession()
    const activeId = ai.currentSessionId!
    ai.addMessage({ id: 'a1', role: 'user', content: 'hi' })
    ai.createSession()
    const runningId = ai.currentSessionId!
    const rt = ai.getRuntime(runningId)
    rt.isRunning = true
    ai.addMessage({ id: 'b1', role: 'user', content: 'working' })

    expect(ai.sessionStatus(blankId)).toBe('blank')
    expect(ai.sessionStatus(activeId)).toBe('active')
    expect(ai.sessionStatus(runningId)).toBe('running')
  })

  it('keeps per-session messages, pending confirmation and context separate', () => {
    const ai = useAIStore()
    const firstId = ai.currentSessionId!
    ai.addMessage({ id: 'f1', role: 'user', content: 'first' })
    ai.setPendingCommand({
      messageId: 'f1', toolId: 't1', toolName: 'execute_command',
      command: 'ls', risk: 'read', dangerous: false,
    })
    ai.createSession()
    const secondId = ai.currentSessionId!
    ai.addMessage({ id: 's1', role: 'user', content: 'second' })

    expect(ai.getMessages(firstId).map(m => m.id)).toEqual(['f1'])
    expect(ai.getMessages(secondId).map(m => m.id)).toEqual(['s1'])
    expect(ai.getRuntime(firstId).pendingCommand?.toolId).toBe('t1')
    expect(ai.pendingCommand).toBeNull()
    expect(ai.sessionStatus(firstId)).toBe('running')
    expect(ai.sessionStatus(secondId)).toBe('active')
  })

  it('marks background completions unread until the session is opened', () => {
    const ai = useAIStore()
    const backgroundId = ai.currentSessionId!
    ai.createSession()
    const foregroundId = ai.currentSessionId!
    ai.markSessionCompleted(foregroundId)
    expect(ai.isSessionCompletedUnread(foregroundId)).toBe(false)
    expect(ai.hasUnreadCompletedSessions).toBe(false)

    ai.markSessionCompleted(backgroundId)
    expect(ai.isSessionCompletedUnread(backgroundId)).toBe(true)
    expect(ai.hasUnreadCompletedSessions).toBe(true)

    ai.switchSession(backgroundId)
    expect(ai.isSessionCompletedUnread(backgroundId)).toBe(false)
    expect(ai.hasUnreadCompletedSessions).toBe(false)
  })

  it('keeps lock notices per session and clears them explicitly', () => {
    const ai = useAIStore()
    const firstId = ai.currentSessionId!
    ai.setLockNotice('occupied A')
    ai.createSession()
    const secondId = ai.currentSessionId!
    expect(ai.lockNotice).toBeNull()
    ai.setLockNotice('occupied B')
    expect(ai.lockNotice).toBe('occupied B')
    ai.switchSession(firstId)
    expect(ai.lockNotice).toBe('occupied A')
    ai.clearLockNotice()
    expect(ai.lockNotice).toBeNull()
    ai.switchSession(secondId)
    expect(ai.lockNotice).toBe('occupied B')
  })

  it('restores bound terminals from persisted sessions', async () => {
    const loadSessions = vi.mocked((await import('../../bindings/github.com/ys-ll/uniterm/app')).LoadAISessions)
    loadSessions.mockResolvedValueOnce({
      sessions: [{
        id: 'saved', name: 'saved', createdAt: 1, updatedAt: 1, boundPanelIds: ['panel-a', 'panel-b'],
        messages: [{ id: 'm1', role: 'user', content: 'saved', createdAt: 1 }],
      }],
      currentSessionId: 'saved',
    } as any)
    const ai = useAIStore()
    ai.sessions = []
    ai.currentSessionId = null
    await ai.init()
    expect(ai.getBoundPanelIds('saved')).toEqual(['panel-a', 'panel-b'])
    // Loaded history is inactive until used in this launch.
    expect(ai.sessionStatus('saved')).toBe('blank')
  })
})

describe('message deletion keeps the session array independent', () => {
  beforeEach(async () => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    closeAllTabs()
    await useAIStore().init()
  })

  // Regression: deleteMessage / deleteMessageWithReply / truncateFrom used to
  // alias session.messages to messages.value, which made the double push in
  // addMessage store every later message twice (duplicate ids in the saved
  // session).
  it('adding messages after a delete does not duplicate them in the session', () => {
    const ai = useAIStore()
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'first' })
    ai.addMessage({ id: 'msg-2', role: 'assistant', content: 'reply' })

    ai.deleteMessage('msg-1')
    ai.addMessage({ id: 'msg-3', role: 'user', content: 'second' })
    ai.addMessage({ id: 'msg-4', role: 'assistant', content: 'reply 2' })

    const ids = s.messages.map(m => m.id)
    expect(ids).toEqual(['msg-2', 'msg-3', 'msg-4'])
    expect(new Set(ids).size).toBe(ids.length)
    expect(ai.messages.map(m => m.id)).toEqual(ids)
  })

  it('adding messages after delete-with-reply does not duplicate them in the session', () => {
    const ai = useAIStore()
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'first' })
    ai.addMessage({ id: 'msg-2', role: 'assistant', content: 'reply' })

    ai.deleteMessageWithReply('msg-1')
    ai.addMessage({ id: 'msg-3', role: 'user', content: 'second' })

    const ids = s.messages.map(m => m.id)
    expect(ids).toEqual(['msg-3'])
    expect(ai.messages.map(m => m.id)).toEqual(ids)
  })

  it('adding messages after truncateFrom does not duplicate them in the session', () => {
    const ai = useAIStore()
    ai.createSession()
    const s = ai.sessions.find(s => s.id === ai.currentSessionId)!
    ai.addMessage({ id: 'msg-1', role: 'user', content: 'first' })
    ai.addMessage({ id: 'msg-2', role: 'assistant', content: 'reply' })
    ai.addMessage({ id: 'msg-3', role: 'user', content: 'second' })
    ai.addMessage({ id: 'msg-4', role: 'assistant', content: 'reply 2' })

    ai.truncateFrom('msg-2')
    ai.addMessage({ id: 'msg-5', role: 'user', content: 'third' })

    const ids = s.messages.map(m => m.id)
    expect(ids).toEqual(['msg-1', 'msg-5'])
    expect(ai.messages.map(m => m.id)).toEqual(ids)
  })
})

describe('AI system rules for multiple attached terminals', () => {
  it('tells the model every listed panel is a directly operable terminal', () => {
    setActivePinia(createPinia())
    const prompt = useAIStore().systemPrompt
    expect(prompt).toContain('MULTIPLE TERMINALS')
    expect(prompt).toContain('attached terminal')
    expect(prompt).toContain('no active session')
    expect(prompt).toContain('target panel\'s exact title from AVAILABLE PANELS')
    expect(prompt).toContain('required to choose the target explicitly')
    expect(prompt).toContain('operate each machine directly through its own panel')
    expect(prompt).toContain('do NOT ask the user for that machine\'s password')
    expect(prompt).toContain('never silently use a different panel')
    expect(prompt).not.toContain('Omitting "panel" runs on the default panel')
  })
})

describe('incremental persistence and exit', () => {
  async function setup() {
    setActivePinia(createPinia())
    const store = useAIStore()
    const save = vi.mocked((await import('../../bindings/github.com/ys-ll/uniterm/app')).SaveAISessionChanges)
    save.mockClear()
    store.createSession()
    const id = store.currentSessionId!
    store.createSession()
    return { store, save, id }
  }
  it('waits for the last background change without serializing the foreground session', async () => {
    const { store, save, id } = await setup()
    let release!: () => void
    save.mockImplementationOnce(() => new Promise<void>(resolve => { release = resolve }) as any)
    store.renameSession(id, 'one')
    store.renameSession(id, 'two')
    const quit = store.flushForQuit()
    expect(save).toHaveBeenCalledTimes(1)
    release()
    expect(await quit).toBe('ok')
    expect(save).toHaveBeenCalledTimes(2)
    expect(save.mock.calls[1][0].sessions.map((s: { id: string, name: string }) => [s.id, s.name])).toEqual([[id, 'two']])
  })
  it('retains a failed write and cancels exit until retry succeeds', async () => {
    const { store, save, id } = await setup()
    save.mockRejectedValue(new Error('disk full'))
    await store.doSave(id)
    expect(await store.flushForQuit()).toBe('failed')
    save.mockResolvedValue(undefined)
    expect(await store.flushForQuit()).toBe('ok')
    expect(save.mock.calls.at(-1)![0].sessions[0].id).toBe(id)
  })
  it('defers session limit cleanup until the next normal save', async () => {
    const { store, save, id } = await setup()
    for (let i = 0; i < 14; i++) store.createSession()
    expect(await store.flushForQuit()).toBe('ok')
    expect(save).not.toHaveBeenCalled()
    await store.doSave()
    expect(save.mock.calls[0][0].deletedIds).toEqual([id])
  })
  it('does not quit while the agent is running', async () => {
    const { store, id } = await setup()
    store.getRuntime(id).isRunning = true
    expect(await store.flushForQuit()).toBe('busy')
  })
})
