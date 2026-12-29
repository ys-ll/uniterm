// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import AISidebar from './AISidebar.vue'
import { ElMessageBox } from 'element-plus'
import { CancelAIRequest } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useAIStore } from '../stores/aiStore'
import type { AIAttachment, AIMessage, AISession } from '../types/ai'

const { settings, loadSessions, saveSessions, runAgent, compactConversation, checkRunLocks } = vi.hoisted(() => ({
  settings: { ai: { models: [], sendKey: 'enter' } },
  loadSessions: vi.fn(), saveSessions: vi.fn(), runAgent: vi.fn(), compactConversation: vi.fn(),
  checkRunLocks: vi.fn(() => []),
}))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  LoadAISessions: loadSessions, SaveAISessionChanges: saveSessions,
  CancelAIRequest: vi.fn().mockResolvedValue(undefined), CancelAICompaction: vi.fn(), SaveFileDialogFiltered: vi.fn(),
  WriteFileBase64: vi.fn(), ReadLocalAttachmentFile: vi.fn(), ClipboardGetFiles: vi.fn(),
  ClipboardReadFileChunkByID: vi.fn(),
}))
vi.mock('@wailsio/runtime', () => ({ Clipboard: { Text: vi.fn() } }))
vi.mock('element-plus', () => ({ ElMessage: { error: vi.fn(), info: vi.fn() }, ElMessageBox: { confirm: vi.fn() } }))
vi.mock('../services/agent', () => ({
  runAgent, compactConversation, approveTool: vi.fn(), rejectTool: vi.fn(), continueAgent: vi.fn(),
  answerQuestion: vi.fn(), dismissQuestion: vi.fn(), checkRunLocks,
}))
vi.mock('../stores/settingsStore', () => ({ useSettingsStore: () => ({ settings }) }))
vi.mock('../stores/uiLayoutStore', () => ({ useUiLayoutStore: () => ({ showView: vi.fn() }) }))
vi.mock('../stores/tabStore', () => ({ useTabStore: () => ({
  activeTab: { type: 'terminal', panelId: 'p' },
  tabs: [{ type: 'terminal', panelId: 'p' }, { type: 'terminal', panelId: 'w1' },
    { type: 'workspace', panelIds: ['w1', 'w2', 'files'] }], clearAILockedPanels: vi.fn(),
  getAILockedPanel: () => null, getActivePanelId: () => 'p',
  getAIPanelOwner: () => null, releaseAILocks: vi.fn(), releaseAIPanelLock: vi.fn(),
  acquireAILocks: () => ({ ok: true }), isPanelAILocked: () => false,
}) }))
vi.mock('../stores/panelStore', () => ({ usePanelStore: () => ({
  getPanel: (id: string) => ({ id, title: id === 'p' ? 'Terminal' : id,
    type: id === 'files' ? 'sftp' : id === 'p' ? 'local' : 'winrm', status: 'connected' }),
}) }))
vi.mock('../stores/skillStore', () => ({ useSkillStore: () => ({
  load: vi.fn(), enabledSkills: [{ name: 'review', description: 'Review' }],
}) }))
vi.mock('../stores/commandStore', () => ({ useCommandStore: () => ({ load: vi.fn(), enabledCommands: [] }) }))
vi.mock('../i18n', () => ({ t: (key: string) => key, useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../composables/useFilePanel', () => ({ useNativeFileDrop: () => ({ bind() {}, unbind() {} }) }))
vi.mock('../composables/useClipboardWrite', () => ({ writeClipboard: vi.fn() }))
vi.mock('../utils/androidSave', () => ({ tryAndroidSave: vi.fn() }))
vi.mock('../services/webSftpBridge', () => ({ saveBase64InWebServerMode: vi.fn() }))
vi.mock('./AIMessage.vue', () => ({ default: { render: () => null } }))
vi.mock('./Menu.vue', () => ({ default: { render: () => null } }))
vi.mock('./MenuItem.vue', () => ({ default: { render: () => null } }))
vi.mock('./MenuSubmenu.vue', () => ({ default: { render: () => null } }))
vi.mock('./MenuDivider.vue', () => ({ default: { render: () => null } }))

const attachment: AIAttachment = { id: 'file', kind: 'text', name: 'log.txt', mime: 'text/plain', size: 3, data: 'log' }
function message(id: string, content: string, createdAt: number, extra: Partial<AIMessage> = {}): AIMessage {
  return { id, role: 'user', content, createdAt, ...extra }
}
function session(id: string, messages: AIMessage[], createdAt = 1): AISession {
  return { id, name: id, createdAt, updatedAt: createdAt, messages }
}

type Handlers = {
  inputText: string
  attachments: AIAttachment[]
  hashHighlightIndex: number
  skillHighlightIndex: number
  onSend(): Promise<void>
  onRetryFailed(): Promise<void>
  onStop(): void
  clearInput(): void
  insertTextAtCursor(text: string): void
}
let app: ReturnType<typeof createApp>
let editor: HTMLDivElement
let handlers: Handlers
let store: ReturnType<typeof useAIStore>
function mountSidebar() {
  const root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp(AISidebar)
  app.component('ElIcon', { template: '<span><slot /></span>' })
  const vm = app.mount(root)
  handlers = (vm.$ as unknown as { setupState: Handlers }).setupState
  editor = root.querySelector<HTMLDivElement>('.ai-editable')!
  editor.focus()
}
function key(key: string, options: KeyboardEventInit = {}) {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...options })
  editor.dispatchEvent(event)
  return event
}
async function edit(text: string) {
  editor.textContent = text
  const range = document.createRange()
  if (editor.firstChild) range.setStart(editor.firstChild, text.length)
  else range.selectNodeContents(editor)
  range.collapse(true)
  window.getSelection()!.removeAllRanges()
  window.getSelection()!.addRange(range)
  editor.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}

beforeEach(() => {
  vi.clearAllMocks()
  settings.ai.sendKey = 'enter'
  loadSessions.mockResolvedValue({ sessions: [], currentSessionId: '' })
  saveSessions.mockResolvedValue(undefined)
  runAgent.mockResolvedValue(undefined)
  setActivePinia(createPinia())
  store = useAIStore()
  store.sessions = [session('current', [message('older', 'older prompt', 10), message('newer', 'newer prompt', 20)])]
  store.currentSessionId = 'current'
  mountSidebar()
})
afterEach(() => {
  app.unmount()
  document.body.innerHTML = ''
})

describe('retry controls', () => {
  it('shows retry exhaustion and retries the saved call instead of sending input again', async () => {
    const retry = vi.fn().mockResolvedValue(undefined)
    store.failedRequest = { exhausted: true, partialOutput: false, retry }
    await nextTick()
    expect(document.body.textContent).toContain('ai.retriesExhausted')
    expect(document.body.textContent).toContain('ai.retryRequest')
    await handlers.onRetryFailed()
    expect(retry).toHaveBeenCalledOnce()
    expect(runAgent).not.toHaveBeenCalled()
  })

  it('requires confirmation for partial output and rechecks snapshot validity afterwards', async () => {
    const retry = vi.fn().mockResolvedValue(undefined)
    store.failedRequest = { exhausted: false, partialOutput: true, retry }
    vi.mocked(ElMessageBox.confirm).mockImplementationOnce(async () => {
      store.clearFailedRequest()
      return 'confirm' as Awaited<ReturnType<typeof ElMessageBox.confirm>>
    })
    await handlers.onRetryFailed()
    expect(ElMessageBox.confirm).toHaveBeenCalledOnce()
    expect(retry).not.toHaveBeenCalled()
  })

  it('shows retry progress and stops only the active request', async () => {
    store.isRunning = true
    store.status = 'retrying'
    store.retryStatus = { retryNumber: 2, maxRetries: 5, delaySeconds: 2 }
    store.activeRequestId = 'own-request'
    await nextTick()
    expect(document.body.textContent).toContain('ai.retryWaiting')
    handlers.onStop()
    expect(CancelAIRequest).toHaveBeenCalledWith('own-request')
    expect(store.retryStatus).toBeNull()
    expect(store.isRunning).toBe(false)
  })
})

describe('native /compact', () => {
  it('compacts directly instead of sending a model turn', async () => {
    compactConversation.mockResolvedValue('compacted')
    await edit('/compact')
    await handlers.onSend()
    expect(compactConversation).toHaveBeenCalledOnce()
    expect(runAgent).not.toHaveBeenCalled()
    expect(editor.textContent).toBe('')
  })

  it('preserves busy input and attachments instead of queuing the command', async () => {
    await edit('/compact')
    store.isRunning = true
    await handlers.onSend()
    store.isRunning = false
    handlers.attachments = [attachment]
    await handlers.onSend()
    expect(compactConversation).not.toHaveBeenCalled()
    expect(runAgent).not.toHaveBeenCalled()
    expect(store.queuedMessages).toEqual([])
    expect(editor.textContent).toBe('/compact')
    expect(handlers.attachments).toEqual([attachment])
  })
})

describe('AI input history', () => {
  it('starts on empty input, repeats Up towards older entries and Down back to empty', async () => {
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    expect(key('ArrowUp').defaultPrevented).toBe(true)
    expect(editor.textContent).toBe('newer prompt')
    // Let the real MutationObserver run: recalled text must not exit recall.
    await nextTick()
    key('ArrowUp')
    expect(editor.textContent).toBe('older prompt')
    key('ArrowUp')
    expect(editor.textContent).toBe('older prompt')
    key('ArrowDown')
    expect(editor.textContent).toBe('newer prompt')
    key('ArrowDown')
    expect(editor.textContent).toBe('')
    expect(handlers.inputText).toBe('')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    expect(window.getSelection()!.isCollapsed).toBe(true)
  })

  it('does not replace a draft, multiline input, or a skill/command-only chip', async () => {
    for (const draft of ['draft', 'first\nsecond']) {
      await edit(draft)
      expect(key('ArrowUp').defaultPrevented).toBe(false)
      expect(key('ArrowDown').defaultPrevented).toBe(false)
      expect(editor.textContent).toBe(draft)
    }
    for (const kind of ['skill', 'command']) {
      editor.innerHTML = `<span class="hash-tag ${kind}-tag" data-${kind}="review">/review</span>`
      editor.dispatchEvent(new Event('input', { bubbles: true }))
      expect(key('ArrowUp').defaultPrevented).toBe(false)
      expect(editor.querySelector(`.${kind}-tag`)).not.toBeNull()
    }
  })

  it.each(['shiftKey', 'ctrlKey', 'metaKey', 'altKey'] as const)('leaves %s arrows to the editor', (modifier) => {
    expect(key('ArrowUp', { [modifier]: true }).defaultPrevented).toBe(false)
    expect(editor.textContent).toBe('')
  })

  it('resets recall when typing or programmatically inserting/pasting text', async () => {
    key('ArrowUp')
    await edit('edited prompt')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    expect(editor.textContent).toBe('edited prompt')
    await edit('')
    key('ArrowUp')
    handlers.insertTextAtCursor(' pasted')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    expect(editor.textContent).toBe('newer prompt pasted')
    handlers.clearInput()
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
  })

  it.each(['/', '#'])('keeps %s menu navigation ahead of history recall', async (trigger) => {
    await edit(trigger)
    expect(key('ArrowDown').defaultPrevented).toBe(true)
    expect(editor.textContent).toBe(trigger)
    key('ArrowUp')
    expect(editor.textContent).toBe(trigger)
    expect(trigger === '/' ? handlers.skillHighlightIndex : handlers.hashHighlightIndex).toBe(0)
  })

  it.each(['/', '#'])('does not open a completion menu for recalled %s text', async (trigger) => {
    store.sessions[0].messages.push(message('trigger', `${trigger}review`, 30))
    key('ArrowUp')
    expect(editor.textContent).toBe(`${trigger}review`)
    await nextTick()
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
  })

  it.each(['isComposing', 'keyCode'])('leaves IME %s arrows and Enter alone, even with a menu open', async (flag) => {
    const options = flag === 'isComposing' ? { isComposing: true } : { keyCode: 229 }
    for (const text of ['', '/', '#']) {
      await edit(text)
      for (const k of ['ArrowUp', 'ArrowDown', 'Enter']) {
        expect(key(k, options).defaultPrevented).toBe(false)
        expect(editor.textContent).toBe(text)
      }
    }
    expect(runAgent).not.toHaveBeenCalled()
  })

  it.each(['enter', 'ctrl-enter'])('sends recalled text with the %s shortcut and resets recall', async (sendKey) => {
    settings.ai.sendKey = sendKey
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
    expect(key('Enter', { shiftKey: true }).defaultPrevented).toBe(false)
    if (sendKey === 'ctrl-enter') expect(key('Enter').defaultPrevented).toBe(false)
    expect(key('Enter', { ctrlKey: sendKey === 'ctrl-enter' }).defaultPrevented).toBe(true)
    await nextTick()
    expect(runAgent).toHaveBeenCalledWith('newer prompt', undefined, '', undefined, [])
    expect(editor.textContent).toBe('')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
  })

  it('recalls only nonempty user text across sessions by message time, never hidden context or attachments', () => {
    store.sessions = [
      session('recently-viewed', [message('old', 'old text', 10), message('tool', 'tool output', 50, { role: 'tool' })], 100),
      session('other', [
        message('assistant', 'assistant output', 60, { role: 'assistant' }),
        message('new', '<b>literal</b>\n#terminal', 30, { _contextHeader: 'SECRET', attachments: [attachment] }),
        message('empty', '', 40, { attachments: [attachment] }),
        message('whitespace', ' \n ', 45),
        message('card', '', 46, { skillName: 'review' }),
      ], 1),
    ]
    handlers.attachments = [attachment]
    key('ArrowUp')
    expect(editor.textContent).toBe('<b>literal</b>\n#terminal')
    expect(editor.querySelector('b')).toBeNull()
    expect(handlers.attachments).toEqual([attachment])
    key('ArrowUp')
    expect(editor.textContent).toBe('old text')
  })

  it('exits recall and clears recalled text on session switch but preserves an edited draft', async () => {
    store.sessions.push(session('other', []))
    key('ArrowUp')
    store.switchSession('other')
    await nextTick()
    expect(editor.textContent).toBe('')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
    await edit('unsent draft')
    store.switchSession('current')
    await nextTick()
    expect(editor.textContent).toBe('unsent draft')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
  })

  it('preserves recalled text as a draft when deleting another session invalidates its index', async () => {
    store.sessions.push(session('other', [
      message('other-old', 'other older', 30), message('other-new', 'other newer', 40),
    ]))
    for (let i = 0; i < 4; i++) key('ArrowUp')
    expect(editor.textContent).toBe('older prompt')

    store.deleteSession('other')
    await nextTick()
    expect(store.currentSessionId).toBe('current')
    const down = key('ArrowDown')
    expect(editor.textContent).toBe('older prompt')
    expect(down.defaultPrevented).toBe(false)
    expect(key('ArrowUp').defaultPrevented).toBe(false)
    expect(editor.textContent).toBe('older prompt')

    handlers.clearInput()
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
  })

  it('keeps newest message order when timestamps tie or legacy messages have none', () => {
    store.sessions = [session('legacy', [
      message('old', 'old legacy text', 0), message('new', 'new legacy text', 0),
    ])]
    key('ArrowUp')
    expect(editor.textContent).toBe('new legacy text')
    key('ArrowUp')
    expect(editor.textContent).toBe('old legacy text')
  })

  it('resets recall when a busy send queues the text', async () => {
    store.isRunning = true
    key('ArrowUp')
    await handlers.onSend()
    expect(store.queuedMessages.map(message => message.content)).toEqual(['newer prompt'])
    expect(editor.textContent).toBe('')
    expect(key('ArrowDown').defaultPrevented).toBe(false)
    expect(runAgent).not.toHaveBeenCalled()
  })

  it('does nothing with no text history', () => {
    store.sessions = []
    expect(key('ArrowUp').defaultPrevented).toBe(false)
    expect(key('ArrowDown').defaultPrevented).toBe(false)
  })

  it('survives save/reload into the fresh session created on restart without another persistence key', async () => {
    await store.doSave()
    const saved = JSON.parse(JSON.stringify(saveSessions.mock.calls[0]![0]))
    app.unmount()
    loadSessions.mockResolvedValue(saved)
    setActivePinia(createPinia())
    store = useAIStore()
    await store.init()
    expect(store.currentSessionId).not.toBe('current')
    expect(store.messages).toEqual([])
    mountSidebar()
    key('ArrowUp')
    expect(editor.textContent).toBe('newer prompt')
    key('ArrowUp')
    expect(editor.textContent).toBe('older prompt')
    expect(loadSessions).toHaveBeenCalledOnce()
    expect(saveSessions).toHaveBeenCalledOnce()
  })
})

it('lists and binds WinRM from tabs and workspaces without duplicates or file panels', () => {
  const ui = handlers as unknown as {
    availableTerminalPanels: { id: string }[]
    getPanelShellHint(id: string): string
    onAddPanelTag(id: string): void
  }
  expect(ui.availableTerminalPanels.map(p => p.id)).toEqual(['p', 'w1', 'w2'])
  expect(ui.getPanelShellHint('w1')).toContain('PowerShell')
  ui.onAddPanelTag('w2')
  expect(store.getBoundPanelIds()).toContain('w2')
})
