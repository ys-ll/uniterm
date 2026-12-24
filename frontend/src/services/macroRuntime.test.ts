import { describe, expect, it, vi, beforeEach } from 'vitest'

const h = vi.hoisted(() => ({
  onHandler: null as null | ((ev: any) => void),
  writes: [] as { sessionId: string; data: string }[],
}))

vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: (_name: string, cb: (ev: any) => void) => {
      h.onHandler = cb
      return () => {}
    },
  },
}))

vi.mock('./sessionWriter', () => ({
  queuedSessionWrite: (sessionId: string, data: string) => {
    h.writes.push({ sessionId, data })
  },
}))

vi.mock('../stores/tabStore', () => ({
  useTabStore: () => ({ activeTabId: null, tabs: [] }),
}))

vi.mock('../stores/panelStore', () => ({
  usePanelStore: () => ({ getPanel: () => undefined }),
}))

import {
  MacroRecorder,
  MacroRunError,
  keyToSequence,
  runMacro,
  stopRunningMacro,
  stripAnsiForMatch,
  tokenizeTerminalInput,
} from './macroRuntime'
import type { Macro } from '../stores/macroStore'

const flush = () => new Promise<void>((r) => setTimeout(r, 0))

describe('macro key sequences', () => {
  it('maps named keys and ctrl letters', () => {
    expect(keyToSequence('enter')).toBe('\r')
    expect(keyToSequence('Tab')).toBe('\t')
    expect(keyToSequence('backspace')).toBe('\x7f')
    expect(keyToSequence('arrowup')).toBe('\x1b[A')
    expect(keyToSequence('f1')).toBe('\x1bOP')
    expect(keyToSequence('ctrl+c')).toBe('\x03')
    expect(keyToSequence('nope')).toBeNull()
  })
})

describe('tokenizeTerminalInput', () => {
  it('splits text and named/control keys', () => {
    expect(tokenizeTerminalInput('ls -l\r')).toEqual([
      { kind: 'text', text: 'ls -l' },
      { kind: 'key', key: 'enter' },
    ])
    expect(tokenizeTerminalInput('\x1b[A\x7f\x03')).toEqual([
      { kind: 'key', key: 'arrowup' },
      { kind: 'key', key: 'backspace' },
      { kind: 'key', key: 'ctrl+c' },
    ])
  })

  it('drops unknown CSI sequences', () => {
    expect(tokenizeTerminalInput('a\x1b[999~b')).toEqual([
      { kind: 'text', text: 'a' },
      { kind: 'text', text: 'b' },
    ])
  })
})

describe('MacroRecorder', () => {
  it('merges fast text and emits keys and sleeps', () => {
    const rec = new MacroRecorder('s1')
    rec.ingest('ls', 1000)
    rec.ingest(' -l', 1100)
    rec.ingest('\r', 1200)
    rec.ingest('who', 2000)
    rec.ingest('\r', 2050)
    expect(rec.finish()).toEqual([
      { type: 'text', text: 'ls -l' },
      { type: 'key', key: 'enter' },
      { type: 'sleep', ms: 800 },
      { type: 'text', text: 'who' },
      { type: 'key', key: 'enter' },
    ])
  })

  it('caps long sleeps', () => {
    const rec = new MacroRecorder('s1')
    rec.ingest('a', 1000)
    rec.ingest('b', 1000 + 60000)
    expect(rec.finish()).toEqual([
      { type: 'text', text: 'a' },
      { type: 'sleep', ms: 30000 },
      { type: 'text', text: 'b' },
    ])
  })
})

describe('stripAnsiForMatch', () => {
  it('strips CSI/OSC/CR', () => {
    expect(stripAnsiForMatch('\x1b[32mLogin:\x1b[0m\r\n')).toBe('Login:\n')
  })
})

describe('runMacro', () => {
  beforeEach(() => {
    h.writes.length = 0
  })

  it('waits for expected output then sends the next step', async () => {
    const macro: Macro = {
      id: 'm1',
      name: 'login',
      sortOrder: 1,
      steps: [
        { type: 'expect', pattern: 'login:', timeoutMs: 1000 },
        { type: 'text', text: 'admin\r' },
        { type: 'expect', pattern: 'pass\\w+:', timeoutMs: 1000 },
        { type: 'key', key: 'tab' },
      ],
    }
    const run = runMacro(macro, 'session-a')
    await flush()
    h.onHandler?.({ data: { id: 'session-a', data: '\x1b[1mLogin:\x1b[0m ' } })
    await flush()
    expect(h.writes).toEqual([{ sessionId: 'session-a', data: 'admin\r' }])
    h.onHandler?.({ data: { id: 'session-a', data: 'Pass\x1b[0mword: ' } })
    await run
    expect(h.writes).toEqual([
      { sessionId: 'session-a', data: 'admin\r' },
      { sessionId: 'session-a', data: '\t' },
    ])
  })

  it('matches recent output from before the run started', async () => {
    h.onHandler?.({ data: { id: 'session-b', data: 'host selected: 3' } })
    const macro: Macro = {
      id: 'm2',
      name: 'pick',
      sortOrder: 2,
      steps: [
        { type: 'expect', pattern: 'selected: \\d+', timeoutMs: 100 },
        { type: 'text', text: '3' },
      ],
    }
    await runMacro(macro, 'session-b')
    expect(h.writes).toEqual([{ sessionId: 'session-b', data: '3' }])
  })

  it('times out when the pattern never arrives', async () => {
    const macro: Macro = {
      id: 'm3',
      name: 'timeout',
      sortOrder: 3,
      steps: [{ type: 'expect', pattern: 'never', timeoutMs: 20 }],
    }
    await expect(runMacro(macro, 'session-c')).rejects.toMatchObject({
      code: 'timeout',
      stepIndex: 0,
      pattern: 'never',
    })
  })

  it('rejects invalid regex', async () => {
    const macro: Macro = {
      id: 'm4',
      name: 'bad',
      sortOrder: 4,
      steps: [{ type: 'expect', pattern: '(', timeoutMs: 100 }],
    }
    await expect(runMacro(macro, 'session-d')).rejects.toBeInstanceOf(MacroRunError)
  })

  it('can be stopped while sleeping', async () => {
    const macro: Macro = {
      id: 'm5',
      name: 'sleep',
      sortOrder: 5,
      steps: [{ type: 'sleep', ms: 10000 }],
    }
    const run = runMacro(macro, 'session-e')
    await flush()
    stopRunningMacro()
    await expect(run).rejects.toMatchObject({ code: 'cancelled' })
  })
})
