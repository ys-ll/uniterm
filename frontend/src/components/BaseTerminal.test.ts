import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useTerminalInput } from '../composables/useTerminalInput'
import { pasteWithScroll } from '../utils/terminalPaste'
import { filterTerminalInput, stripDeviceReplies } from '../utils/terminalInputFilter'
import { createKeystrokeReorder } from '../utils/imeKeystrokeOrder'

// Exercise the component's actual onData callback without mounting Wails,
// WebGL, and every store used by BaseTerminal.
const source = readFileSync(new URL('./BaseTerminal.vue', import.meta.url), 'utf8')
const script = source.match(/<script setup[^>]*>([\s\S]*?)<\/script>/)![1]
const ast = ts.createSourceFile('BaseTerminal.ts', script, ts.ScriptTarget.Latest, true)
// onData hands each keystroke to the input-method reorder buffer, which
// releases it into processTerminalData — the rest of the pipeline. Both halves
// are needed, and they are wired back together through the real buffer below so
// this still exercises the path a keystroke actually takes.
let callback = ''
let pipeline = ''
let writeFnSrc = ''
function visit(node: ts.Node) {
  if (ts.isBinaryExpression(node) && node.left.getText(ast) === 'onDataDispose' &&
      ts.isCallExpression(node.right) && node.right.expression.getText(ast) === 'terminal.onData') {
    callback = node.right.arguments[0].getText(ast)
  }
  if (ts.isBinaryExpression(node) && node.left.getText(ast) === 'processTerminalData' &&
      ts.isArrowFunction(node.right)) {
    pipeline = node.right.getText(ast)
  }
  if (ts.isFunctionDeclaration(node) && node.name?.getText(ast) === 'writeTerminalInput') {
    writeFnSrc = node.getText(ast)
  }
  ts.forEachChild(node, visit)
}
visit(ast)
if (!callback) throw new Error('BaseTerminal onData callback not found')
if (!pipeline) throw new Error('BaseTerminal processTerminalData not found')
if (!writeFnSrc) throw new Error('BaseTerminal writeTerminalInput not found')
const executable = ts.transpile(
  `const processTerminalData = ${pipeline}; const onData = ${callback}; ({ onData, processTerminalData })`,
  { target: ts.ScriptTarget.ES2022 },
)
const writeExecutable = ts.transpile(
  `${writeFnSrc}; ({ writeTerminalInput })`,
  { target: ts.ScriptTarget.ES2022 },
)

interface SetupOverrides {
  rawInput?: boolean
  ghostShown?: unknown
  acceptGhostSuggestion?: (item: unknown) => void
  scheduleGhostText?: () => void
  replaySuppressDepth?: number
  replySuppressUntil?: number
  sessionRetryable?: boolean
}

function setup(overrides: SetupOverrides = {}) {
  vi.stubGlobal('requestAnimationFrame', () => 0)
  vi.stubGlobal('cancelAnimationFrame', () => {})
  const input = useTerminalInput(null, { mode: 'ssh', sessionId: 'test' })
  const writes: string[] = []
  const recorded: string[] = []
  const retries: string[] = []
  // The real buffer, not a pass-through: a backspace with no rewrite in flight
  // takes its immediate path, so these assertions stay synchronous.
  let pipe: (data: string) => void = () => {}
  const extracted = runInNewContext(executable, {
    imeOrder: { push: (data: string) => pipe(data) },
    rawInput: { value: !!overrides.rawInput },
    sidNow: 'test', gen: 1,
    getManagedTerminal: () => ({ onDataGeneration: 1 }),
    replaySuppressDepth: overrides.replaySuppressDepth ?? 0,
    replySuppressUntil: overrides.replySuppressUntil ?? 0, isMobileTouch: false,
    stripDeviceReplies,
    props: {
      mode: 'ssh',
      sessionId: 'test',
      onSessionStatus: (status: string) => retries.push(status),
    },
    sessionStore: { isSessionRetryable: () => overrides.sessionRetryable ?? false },
    terminalInput: input,
    terminal: null,
    stampCommandLine: () => {},
    passwordOffer: { recordCommand: () => {} },
    suggestions: {
      isVisible: () => false,
      close: () => {},
      addHistoryCommand: (command: string) => recorded.push(command),
    },
    // The inline hint is driven from the pipeline but has nothing to say
    // about Backspace delivery. Steady mode clears on each key and schedules
    // a deferred show; neither affects Backspace forwarding.
    scheduleGhostText: overrides.scheduleGhostText ?? (() => {}),
    acceptGhostSuggestion: overrides.acceptGhostSuggestion ?? (() => {}),
    ghostShown: overrides.ghostShown ?? null,
    setTimeout: () => 0,
    scheduleTimeout: () => 0,
    writeTerminalInput: (data: string, inAlt: boolean) => {
      const filtered = filterTerminalInput(data, inAlt)
      if (filtered) writes.push(filtered)
    },
  }) as { onData: (data: string) => void; processTerminalData: (data: string) => void }
  pipe = createKeystrokeReorder(data => extracted.processTerminalData(data)).push
  return { input, writes, recorded, retries, onData: extracted.onData }
}

afterEach(() => vi.unstubAllGlobals())

describe('BaseTerminal Backspace delivery', () => {
  it.each([
    'clusconf copy -b -w p[1-8]c[0-9]',
    'vim /opt/gridview/agent/etc/output_redis.ini  ',
  ])('forwards every Backspace after native paste: %s', (command) => {
    const { input, writes, onData } = setup()
    // Cmd+V/context-menu paste writes straight to the session, bypassing
    // onData and the suggestion buffer.
    pasteWithScroll({
      bracketedPasteMode: true,
      write: data => writes.push(data),
      scrollToBottom: () => {},
    }, command)
    expect(input.cursorIndex.value).toBe(0)
    for (const _ of command) onData('\x7f')
    expect(writes.slice(1)).toEqual(Array(command.length).fill('\x7f'))
  })

  it('continues forwarding when a partially tracked command reaches local cursor zero', () => {
    const { input, writes, onData } = setup()
    onData('vim ')
    // A pasted path or shell completion adds text the tracker never sees.
    writes.push('/opt/gridview/agent/etc/output_redis.ini')
    for (let i = 0; i < 42; i++) onData('\x7f')
    expect(input.cursorIndex.value).toBe(0)
    expect(writes.slice(2)).toEqual(Array(42).fill('\x7f'))
  })

  it('forwards Backspace after remote shell history recall', () => {
    const { writes, onData } = setup()
    onData('\x1b[A')
    onData('\x7f')
    expect(writes).toEqual(['\x1b[A', '\x7f'])
  })

  it('leaves alternate-screen Backspace delivery intact', () => {
    const { input, writes, onData } = setup()
    input.handleSessionData('\x1b[?1049h')
    onData('\x7f')
    expect(writes).toEqual(['\x7f'])
  })
})

describe('BaseTerminal inline hint acceptance', () => {
  it('accepts exactly the displayed hint on ArrowRight', () => {
    const shown = { type: 'history', label: 'git status', value: 'git status' }
    const accepted: unknown[] = []
    let scheduled = 0
    const { writes, onData } = setup({
      ghostShown: shown,
      acceptGhostSuggestion: item => accepted.push(item),
      scheduleGhostText: () => { scheduled++ },
    })
    onData('\x1b[C')
    expect(accepted).toEqual([shown])
    expect(writes).toEqual([])
    expect(scheduled).toBe(0)
  })

  it('forwards ArrowRight and schedules a refresh when no hint is shown', () => {
    let scheduled = 0
    const { writes, onData } = setup({
      scheduleGhostText: () => { scheduled++ },
    })
    onData('\x1b[C')
    expect(writes).toEqual(['\x1b[C'])
    expect(scheduled).toBe(1)
  })
})

describe('BaseTerminal history capture', () => {
  it('records what was actually sent to the terminal on Enter', () => {
    const { writes, recorded, onData } = setup()
    onData('git status')
    onData('\r')
    expect(writes.join('').endsWith('\r')).toBe(true)
    expect(recorded).toEqual(['git status'])
  })

  it('does not record typed text before Enter is sent', () => {
    const { recorded, onData } = setup()
    onData('git status')
    expect(recorded).toEqual([])
  })

  it('does not record in an alternate-screen application', () => {
    const { input, recorded, onData } = setup()
    input.handleSessionData('\x1b[?1049h')
    onData('ls')
    onData('\r')
    expect(recorded).toEqual([])
  })

  it('records every command in a multi-line paste', () => {
    const { recorded, onData } = setup()
    onData('echo one\necho two\n')
    expect(recorded).toEqual(['echo one', 'echo two'])
  })

  it('does not record blank lines from a multi-line paste', () => {
    const { recorded, onData } = setup()
    onData('ls\n\npwd\n')
    expect(recorded).toEqual(['ls', 'pwd'])
  })
})

describe('BaseTerminal Enter-to-retry', () => {
  it('reconnects on Enter when the session store marks the session ended', () => {
    const { writes, retries, onData } = setup({ sessionRetryable: true })
    onData('\r')
    expect(retries).toEqual(['retry'])
    expect(writes).toEqual([])
  })

  it('forwards Enter normally while the session is live', () => {
    const { writes, retries, onData } = setup()
    onData('\r')
    expect(retries).toEqual([])
    expect(writes).toEqual(['\r'])
  })
})

describe('BaseTerminal device-reply suppression and broadcast isolation (#2051)', () => {
  it('strips stale DA1/CPR device replies while replaySuppressDepth > 0 without dropping real typing', () => {
    const { writes, onData } = setup({
      replaySuppressDepth: 1,
      replySuppressUntil: Date.now() + 10_000,
    })
    onData('\x1b[?62;4;9;22c')
    onData('\x1b[24;80R')
    onData('\x1b[?62;4;9;22cls')
    expect(writes).toEqual(['ls'])
  })

  it('releases suppression once replySuppressUntil expires even if a parse callback was lost', () => {
    const { writes, onData } = setup({
      replaySuppressDepth: 1,
      replySuppressUntil: Date.now() - 1,
    })
    onData('\x1b[?62;4;9;22c')
    expect(writes).toEqual(['\x1b[?62;4;9;22c'])
  })

  it('never broadcasts DA1/CPR device replies to sibling panes', () => {
    const sent: Array<[string, string]> = []
    const { writeTerminalInput } = runInNewContext(writeExecutable, {
      props: { sessionId: 's1', panelId: 'p1', broadcastActive: true },
      filterTerminalInput,
      stripDeviceReplies,
      applyBackspaceKey: (d: string) => d,
      sessionStore: { getStatus: () => 'connected' },
      tabStore: { getAllBroadcastPanelIds: () => ['p1', 'p2'] },
      panelStore: {
        getPanel: (pid: string) => ({
          id: pid,
          sessionId: pid === 'p1' ? 's1' : 's2',
          type: 'ssh',
          config: {},
        }),
      },
      queuedSessionWrite: (sid: string, data: string) => sent.push([sid, data]),
    }) as { writeTerminalInput: (data: string, inAlt: boolean) => void }

    // Pure device reply goes ONLY to originating session s1, never to s2.
    writeTerminalInput('\x1b[?62;4;9;22c\x1b[24;80R', false)
    expect(sent).toEqual([['s1', '\x1b[?62;4;9;22c\x1b[24;80R']])

    // Normal user input broadcasts to both connected sessions.
    sent.length = 0
    writeTerminalInput('ls', false)
    expect(sent).toEqual([['s1', 'ls'], ['s2', 'ls']])
  })

  it('drops input typed into a failed/disconnected terminal instead of writing or broadcasting', () => {
    const sent: Array<[string, string]> = []
    const { writeTerminalInput } = runInNewContext(writeExecutable, {
      props: { sessionId: 's-dead', panelId: 'p-dead', broadcastActive: true },
      filterTerminalInput,
      stripDeviceReplies,
      applyBackspaceKey: (d: string) => d,
      sessionStore: { getStatus: (sid: string) => (sid === 's-dead' ? 'error' : 'connected') },
      tabStore: { getAllBroadcastPanelIds: () => ['p-dead', 'p-live'] },
      panelStore: {
        getPanel: (pid: string) => ({
          id: pid,
          sessionId: pid === 'p-dead' ? 's-dead' : 's-live',
          type: 'ssh',
          config: {},
        }),
      },
      queuedSessionWrite: (sid: string, data: string) => sent.push([sid, data]),
    }) as { writeTerminalInput: (data: string, inAlt: boolean) => void }

    writeTerminalInput('hello', false)
    expect(sent).toEqual([])
  })
})

it('forwards raw-input navigation and text without shell history or inline hints', () => {
  const scheduleGhostText = vi.fn()
  const { onData, writes, recorded, input } = setup({ rawInput: true, scheduleGhostText })
  const keys = ['x', '\x1b[B', '\t', '水木', '\r']
  keys.forEach(onData)
  expect(writes).toEqual(keys)
  expect(recorded).toEqual([])
  expect(input.lineBuffer.value).toBe('')
  expect(scheduleGhostText).not.toHaveBeenCalled()
})

describe('serial controls', () => {
  it('follows the active terminal session across connection and reconnect', () => {
    const expression = script.match(/const serialConnected = computed\(([\s\S]*?)\n\)/)![1]
    const panel = { value: { type: 'serial', status: 'disconnected' } }
    const props = { sessionId: 'first' }
    const sessionStore = { getStatus: (id: string) => id === 'first' ? 'connected' : 'connecting' }
    const connected = runInNewContext(`[${expression}][0]`, { panel, props, sessionStore })
    expect(connected()).toBe(true)
    props.sessionId = 'next'
    expect(connected()).toBe(false)
    props.sessionId = 'first'
    panel.value.type = 'ssh'
    expect(connected()).toBe(false)
  })
})
