import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import { describe, expect, it, vi } from 'vitest'

// Exercise the real component functions without loading Wails or a terminal DOM.
function componentFunctions(file: string, names: string[]): string {
  const source = readFileSync(new URL(`../src/components/${file}`, import.meta.url), 'utf8')
  const script = source.match(/<script setup[^>]*>([\s\S]*?)<\/script>/)![1]
  const ast = ts.createSourceFile(file, script, ts.ScriptTarget.Latest, true)
  const functions: string[] = []
  function visit(node: ts.Node) {
    if (ts.isFunctionDeclaration(node) && node.name && names.includes(node.name.text)) {
      functions.push(node.getText(ast))
    } else if (ts.isBinaryExpression(node) && ts.isIdentifier(node.left) && names.includes(node.left.text) && ts.isArrowFunction(node.right)) {
      functions.push(`const ${node.left.text} = ${node.right.getText(ast)}`)
    }
    ts.forEachChild(node, visit)
  }
  visit(ast)
  expect(functions).toHaveLength(names.length)
  return ts.transpile(`${functions.join('\n')}; ({ ${names.join(', ')} })`, {
    target: ts.ScriptTarget.ES2020,
  })
}

const panelCode = componentFunctions('Panel.vue', ['copyHostAddress'])
const imeCode = componentFunctions('BaseTerminal.vue', ['resetIMEState', 'resetIMEComposition'])
const bindingCode = componentFunctions('BaseTerminal.vue', ['bindListeners'])
const pipelineCode = componentFunctions('BaseTerminal.vue', ['processTerminalData'])

const menuGuards = [
  { file: 'QuickCommandsPanel.vue', name: 'isCommandPayload', accepted: [
    { kind: 'command', cmd: { id: 'cmd', command: 'pwd', sortOrder: 0 } },
  ], rejected: [{ kind: 'group', group: { id: 'group', name: 'Group', sortOrder: 0 } }] },
  { file: 'QuickCommandsPanel.vue', name: 'isGroupPayload', accepted: [
    { kind: 'group', group: { id: 'group', name: 'Group', sortOrder: 0 } },
  ], rejected: [{ kind: 'command', cmd: { id: 'cmd', command: 'pwd', sortOrder: 0 } }] },
  { file: 'DBTreePanel.vue', name: 'isDbMenuCtx', accepted: ['db', 'table', 'blank'].map(type =>
    ({ type, dbName: 'db', tableName: 'table', tableType: 'table' })), rejected: [{ type: 'col' }] },
  { file: 'MongoDBTabContent.vue', name: 'isCtxMenuData', accepted: ['db', 'col', 'blank'].map(type =>
    ({ type, db: 'db', col: 'collection' })), rejected: [{ type: 'table' }] },
  { file: 'HistoryPanel.vue', name: 'isHistoryEntry', accepted: [
    { id: 'history', command: 'pwd' },
  ], rejected: [{ id: 'history' }, { command: 'pwd' }, { id: 1, command: 'pwd' }, { id: 'history', command: 1 }] },
].map(spec => ({
  ...spec,
  guard: (runInNewContext(componentFunctions(spec.file, [spec.name])) as Record<string, (value: unknown) => boolean>)[spec.name],
}))

describe('typed menu payload boundaries', () => {
  it.each(menuGuards)('$name keeps the matching command/database menu available', ({ guard, accepted }) => {
    for (const payload of accepted) expect(guard(payload)).toBe(true)
  })

  it.each(menuGuards)('$name rejects absent and unrelated menu payloads', ({ guard, rejected }) => {
    for (const payload of [undefined, null, 0, '', [], {}, { kind: 'other' }, { type: 'other' }, ...rejected]) {
      expect(guard(payload)).toBe(false)
    }
  })
})

describe('component runtime type boundaries', () => {
  it.each([undefined, true])('accepts Wails clipboard success (%s) without writing twice', async value => {
    const browserWrite = vi.fn().mockResolvedValue(undefined)
    const success = vi.fn()
    const { copyHostAddress } = runInNewContext(panelCode, {
      moreMenuVisible: { value: true }, serverHost: { value: 'host.example' },
      Clipboard: { SetText: vi.fn().mockResolvedValue(value) },
      navigator: { clipboard: { writeText: browserWrite } },
      msg: { success }, t: (key: string) => key,
    }) as { copyHostAddress(): Promise<void> }
    await copyHostAddress()
    expect(browserWrite).not.toHaveBeenCalled()
    expect(success).toHaveBeenCalledOnce()
  })

  it('falls back to the browser when the clipboard explicitly reports failure', async () => {
    const browserWrite = vi.fn().mockResolvedValue(undefined)
    const { copyHostAddress } = runInNewContext(panelCode, {
      moreMenuVisible: { value: true }, serverHost: { value: 'host.example' },
      Clipboard: { SetText: vi.fn().mockResolvedValue(false) },
      navigator: { clipboard: { writeText: browserWrite } },
      msg: { success: vi.fn() }, t: (key: string) => key,
    }) as { copyHostAddress(): Promise<void> }
    await copyHostAddress()
    expect(browserWrite).toHaveBeenCalledWith('host.example')
  })

  it('does not rebind listeners after the terminal has been released', () => {
    const { bindListeners } = runInNewContext(bindingCode, { terminal: null }) as { bindListeners(): void }
    expect(() => bindListeners()).not.toThrow()
  })

  it.each(['rz', 'sz'].flatMap(command =>
    ['original', 'replacement', null].map(nextSessionId => ({ command, nextSessionId })),
  ))('rebuilds $command only while session $nextSessionId still owns the request', async ({ command, nextSessionId }) => {
    let release!: () => void
    let serviceSession: string | null = null
    const init = vi.fn((sessionId: string) => { serviceSession = sessionId })
    const dispose = vi.fn(() => new Promise<void>(resolve => { release = resolve }))
    const props = { mode: 'ssh', sessionId: 'original' as string | null }
    const { processTerminalData } = runInNewContext(pipelineCode, {
      props, retryOnEnter: false,
      terminalInput: { lineBuffer: { value: command }, isInAlternateScreen: () => false, handleInput: vi.fn() },
      stampCommandLine: vi.fn(), disposeZmodemService: dispose,
      initZmodemService: init, refreshGhostText: vi.fn(), suggestions: { isVisible: () => false },
      setTimeout: vi.fn(), writeTerminalInput: vi.fn(),
    }) as { processTerminalData(data: string): void }
    processTerminalData('\r')
    expect(dispose).toHaveBeenCalledWith('original', false)
    props.sessionId = nextSessionId
    // Reconnection can install B while A's backend cleanup is still pending.
    if (nextSessionId === 'replacement') init(nextSessionId)
    init.mockClear()
    release()
    await Promise.resolve()
    await Promise.resolve()
    if (nextSessionId === 'original') expect(init).toHaveBeenCalledWith('original')
    else expect(init).not.toHaveBeenCalled()
    expect(serviceSession).toBe(nextSessionId)
  })

  it('leaves a missing terminal alone while clearing an active IME composition', () => {
    const absent = runInNewContext(imeCode, { terminal: null }) as { resetIMEComposition(): void }
    expect(() => absent.resetIMEComposition()).not.toThrow()
    const blur = vi.fn()
    const composition = { _isComposing: true, _isSendingComposition: true, _dataAlreadySent: 'text' }
    const terminal = { _core: { _compositionHelper: composition }, textarea: { value: 'text', blur } }
    const active = runInNewContext(imeCode, { terminal }) as { resetIMEComposition(): void }
    active.resetIMEComposition()
    expect(composition._isComposing).toBe(false)
    expect(composition._isSendingComposition).toBe(false)
    expect(terminal.textarea.value).toBe('')
    expect(blur).toHaveBeenCalledOnce()
  })
})
