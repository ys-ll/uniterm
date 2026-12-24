// Macro recording and playback runtime.
//
// Recording captures terminal input (already translated to what the PTY sees)
// into text / key / sleep steps. Playback writes steps through the shared
// session write queue and, for "expect" steps, waits for a regex match in the
// session output stream.
import { Events } from '@wailsio/runtime'
import { ref } from 'vue'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import type { Macro, MacroStep } from '../stores/macroStore'
import { queuedSessionWrite } from './sessionWriter'

export const MACRO_DEFAULT_TIMEOUT_MS = 10000
export const RECORD_SLEEP_THRESHOLD_MS = 300
export const RECORD_MAX_SLEEP_MS = 30000
const RECENT_OUTPUT_LIMIT = 8192
const MATCH_BUFFER_LIMIT = 65536
const MAX_SLEEP_STEP_MS = 600000

// ── Key sequences ──

const KEY_SEQUENCES: Record<string, string> = {
  enter: '\r',
  tab: '\t',
  escape: '\x1b',
  backspace: '\x7f',
  space: ' ',
  delete: '\x1b[3~',
  insert: '\x1b[2~',
  home: '\x1b[H',
  end: '\x1b[F',
  pageup: '\x1b[5~',
  pagedown: '\x1b[6~',
  arrowup: '\x1b[A',
  arrowdown: '\x1b[B',
  arrowright: '\x1b[C',
  arrowleft: '\x1b[D',
  f1: '\x1bOP',
  f2: '\x1bOQ',
  f3: '\x1bOR',
  f4: '\x1bOS',
  f5: '\x1b[15~',
  f6: '\x1b[17~',
  f7: '\x1b[18~',
  f8: '\x1b[19~',
  f9: '\x1b[20~',
  f10: '\x1b[21~',
  f11: '\x1b[23~',
  f12: '\x1b[24~',
}

const KEY_LABELS: Record<string, string> = {
  enter: 'Enter',
  tab: 'Tab',
  escape: 'Escape',
  backspace: 'Backspace',
  space: 'Space',
  delete: 'Delete',
  insert: 'Insert',
  home: 'Home',
  end: 'End',
  pageup: 'PageUp',
  pagedown: 'PageDown',
  arrowup: 'ArrowUp',
  arrowdown: 'ArrowDown',
  arrowright: 'ArrowRight',
  arrowleft: 'ArrowLeft',
}

export const MACRO_KEY_OPTIONS: { value: string; label: string }[] = [
  ...Object.keys(KEY_SEQUENCES).map((value) => ({
    value,
    label: KEY_LABELS[value] || value.toUpperCase(),
  })),
  ...Array.from({ length: 26 }, (_, i) => {
    const letter = String.fromCharCode(97 + i)
    return { value: `ctrl+${letter}`, label: `Ctrl+${letter.toUpperCase()}` }
  }),
]

export function keyToSequence(key: string): string | null {
  const k = (key || '').toLowerCase()
  if (Object.prototype.hasOwnProperty.call(KEY_SEQUENCES, k)) return KEY_SEQUENCES[k]
  const m = /^ctrl\+([a-z])$/.exec(k)
  if (m) return String.fromCharCode(m[1].charCodeAt(0) - 96)
  return null
}

// Alternative sequences terminals/readline send for the same logical key.
const EXTRA_SEQUENCES: [string, string][] = [
  ['\x1bOA', 'arrowup'],
  ['\x1bOB', 'arrowdown'],
  ['\x1bOC', 'arrowright'],
  ['\x1bOD', 'arrowleft'],
  ['\x1bOH', 'home'],
  ['\x1bOF', 'end'],
  ['\x1b[1~', 'home'],
  ['\x1b[4~', 'end'],
  ['\x1b[7~', 'home'],
  ['\x1b[8~', 'end'],
  ['\x1b[1;2A', 'arrowup'],
  ['\x1b[1;2B', 'arrowdown'],
  ['\x1b[1;2C', 'arrowright'],
  ['\x1b[1;2D', 'arrowleft'],
]

const ESCAPE_ENTRIES: { seq: string; key: string }[] = (() => {
  const seen = new Set<string>()
  const out: { seq: string; key: string }[] = []
  const add = (seq: string, key: string) => {
    if (seq.length <= 1 || seen.has(seq)) return
    seen.add(seq)
    out.push({ seq, key })
  }
  for (const [key, seq] of Object.entries(KEY_SEQUENCES)) add(seq, key)
  for (let i = 0; i < 26; i++) {
    const letter = String.fromCharCode(97 + i)
    add(String.fromCharCode(i + 1), `ctrl+${letter}`)
  }
  for (const [seq, key] of EXTRA_SEQUENCES) add(seq, key)
  return out.sort((a, b) => b.seq.length - a.seq.length)
})()

export type InputToken = { kind: 'text'; text: string } | { kind: 'key'; key: string }

function matchEscape(data: string, i: number): { key: string | null; len: number } {
  for (const entry of ESCAPE_ENTRIES) {
    if (data.startsWith(entry.seq, i)) return { key: entry.key, len: entry.seq.length }
  }
  const next = data[i + 1]
  if (next === '[') {
    // Unknown CSI sequence: consume through its final byte (0x40-0x7e).
    let j = i + 2
    while (j < data.length) {
      const code = data.charCodeAt(j)
      if (code >= 0x40 && code <= 0x7e) {
        j++
        break
      }
      j++
    }
    return { key: null, len: j - i }
  }
  if (next === 'O' && i + 2 < data.length) return { key: null, len: 3 }
  return { key: 'escape', len: 1 }
}

/**
 * Split raw terminal input into printable text runs and logical key tokens.
 * Unknown control sequences are dropped.
 */
export function tokenizeTerminalInput(data: string): InputToken[] {
  const out: InputToken[] = []
  let text = ''
  const flushText = () => {
    if (text) {
      out.push({ kind: 'text', text })
      text = ''
    }
  }
  let i = 0
  while (i < data.length) {
    const code = data.charCodeAt(i)
    if (code === 0x1b) {
      flushText()
      const match = matchEscape(data, i)
      if (match.key) out.push({ kind: 'key', key: match.key })
      i += Math.max(1, match.len)
      continue
    }
    if (code === 0x0d || code === 0x0a) {
      flushText()
      out.push({ kind: 'key', key: 'enter' })
      i++
      continue
    }
    if (code === 0x09) {
      flushText()
      out.push({ kind: 'key', key: 'tab' })
      i++
      continue
    }
    if (code === 0x7f || code === 0x08) {
      flushText()
      out.push({ kind: 'key', key: 'backspace' })
      i++
      continue
    }
    if (code >= 1 && code <= 26) {
      flushText()
      out.push({ kind: 'key', key: `ctrl+${String.fromCharCode(code + 96)}` })
      i++
      continue
    }
    if (code < 0x20) {
      i++
      continue
    }
    text += data[i]
    i++
  }
  flushText()
  return out
}

// ── Recording ──

export class MacroRecorder {
  readonly sessionId: string
  private steps: MacroStep[] = []
  private pendingText = ''
  private lastInputAt = 0

  constructor(sessionId: string) {
    this.sessionId = sessionId
  }

  get stepCount(): number {
    return this.steps.length + (this.pendingText ? 1 : 0)
  }

  ingest(data: string, now: number = Date.now()): void {
    if (!data) return
    const tokens = tokenizeTerminalInput(data)
    if (tokens.length === 0) return
    const gap = this.lastInputAt > 0 ? now - this.lastInputAt : 0
    if (gap >= RECORD_SLEEP_THRESHOLD_MS && (this.pendingText || this.steps.length > 0)) {
      this.flushText()
      this.pushSleep(gap)
    }
    this.lastInputAt = now
    for (const token of tokens) {
      if (token.kind === 'text') {
        this.pendingText += token.text
      } else {
        this.flushText()
        this.steps.push({ type: 'key', key: token.key })
      }
    }
  }

  finish(): MacroStep[] {
    this.flushText()
    const result = this.steps
    this.steps = []
    this.pendingText = ''
    this.lastInputAt = 0
    return result
  }

  private flushText(): void {
    if (!this.pendingText) return
    this.steps.push({ type: 'text', text: this.pendingText })
    this.pendingText = ''
  }

  private pushSleep(ms: number): void {
    const value = Math.min(RECORD_MAX_SLEEP_MS, Math.max(0, Math.round(ms)))
    if (value <= 0) return
    const last = this.steps[this.steps.length - 1]
    if (last && last.type === 'sleep') {
      last.ms = Math.min(RECORD_MAX_SLEEP_MS, (last.ms || 0) + value)
    } else {
      this.steps.push({ type: 'sleep', ms: value })
    }
  }
}

export const recordingSessionId = ref<string | null>(null)
export const recordingStepCount = ref(0)
let activeRecorder: MacroRecorder | null = null

export function startRecording(sessionId: string): void {
  activeRecorder = new MacroRecorder(sessionId)
  recordingSessionId.value = sessionId
  recordingStepCount.value = 0
}

export function stopRecording(): MacroStep[] {
  const steps = activeRecorder ? activeRecorder.finish() : []
  activeRecorder = null
  recordingSessionId.value = null
  recordingStepCount.value = 0
  return steps
}

export function cancelRecording(): void {
  activeRecorder = null
  recordingSessionId.value = null
  recordingStepCount.value = 0
}

export function isRecording(): boolean {
  return activeRecorder !== null
}

/** Feed terminal input into the active recording (no-op when not recording). */
export function recordTerminalInput(sessionId: string, data: string): void {
  if (!activeRecorder || activeRecorder.sessionId !== sessionId) return
  activeRecorder.ingest(data)
  recordingStepCount.value = activeRecorder.stepCount
}

// ── Output matching ──

const ANSI_RE = /\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07]*(?:\x07|\x1b\\)|\x1b[()][AB012]|\x1b[=>]/g

export function stripAnsiForMatch(s: string): string {
  return s.replace(ANSI_RE, '').replace(/\r/g, '').replace(/\x00/g, '')
}

export interface MacroRunErrorInfo {
  stepIndex?: number
  pattern?: string
  key?: string
}

export type MacroRunErrorCode =
  | 'busy'
  | 'cancelled'
  | 'timeout'
  | 'invalidPattern'
  | 'invalidStep'

export class MacroRunError extends Error {
  readonly code: MacroRunErrorCode
  readonly stepIndex?: number
  readonly pattern?: string
  readonly key?: string

  constructor(code: MacroRunErrorCode, info: MacroRunErrorInfo = {}) {
    super(code)
    this.name = 'MacroRunError'
    this.code = code
    this.stepIndex = info.stepIndex
    this.pattern = info.pattern
    this.key = info.key
  }
}

function capTail(s: string, limit: number): string {
  return s.length > limit ? s.slice(-limit) : s
}

// ── Playback ──

export interface RunningMacroState {
  macroId: string
  name: string
  sessionId: string
  stepIndex: number
  totalSteps: number
}

export const runningMacro = ref<RunningMacroState | null>(null)

interface InternalRun {
  sessionId: string
  buffer: string
  dataListeners: Set<() => void>
  cancelListeners: Set<() => void>
}

let outputListenerInstalled = false
let currentRun: InternalRun | null = null
const recentOutput = new Map<string, string>()

/** Install the shared session:data listener (idempotent). */
export function ensureMacroOutputListener(): void {
  if (outputListenerInstalled) return
  outputListenerInstalled = true
  Events.On('session:data', (ev: any) => {
    const payload = ev?.data
    if (!payload || typeof payload.id !== 'string') return
    const chunk: string = payload.data || ''
    if (!chunk) return
    const stripped = stripAnsiForMatch(chunk)
    if (!stripped) return
    const prev = recentOutput.get(payload.id) || ''
    recentOutput.set(payload.id, capTail(prev + stripped, RECENT_OUTPUT_LIMIT))
    if (currentRun && currentRun.sessionId === payload.id) {
      currentRun.buffer = capTail(currentRun.buffer + stripped, MATCH_BUFFER_LIMIT)
      for (const listener of [...currentRun.dataListeners]) listener()
    }
  })
}

function cancellableDelay(run: InternalRun, ms: number): Promise<void> {
  return new Promise((resolve, reject) => {
    let settled = false
    let timer: ReturnType<typeof setTimeout> | null = null
    const cleanup = () => {
      if (timer !== null) clearTimeout(timer)
      timer = null
      run.cancelListeners.delete(cancel)
    }
    const cancel = () => {
      if (settled) return
      settled = true
      cleanup()
      reject(new MacroRunError('cancelled'))
    }
    timer = setTimeout(() => {
      if (settled) return
      settled = true
      cleanup()
      resolve()
    }, ms)
    run.cancelListeners.add(cancel)
  })
}

function waitForPattern(
  run: InternalRun,
  re: RegExp,
  timeoutMs: number,
  stepIndex: number,
  pattern: string,
): Promise<void> {
  return new Promise((resolve, reject) => {
    let settled = false
    let timer: ReturnType<typeof setTimeout> | null = null
    const cleanup = () => {
      if (timer !== null) clearTimeout(timer)
      timer = null
      run.dataListeners.delete(check)
      run.cancelListeners.delete(cancel)
    }
    const succeed = () => {
      if (settled) return
      settled = true
      cleanup()
      resolve()
    }
    const fail = (err: MacroRunError) => {
      if (settled) return
      settled = true
      cleanup()
      reject(err)
    }
    const check = () => {
      if (settled) return
      const match = re.exec(run.buffer)
      if (!match) return
      run.buffer = run.buffer.slice(match.index + match[0].length)
      succeed()
    }
    const cancel = () => fail(new MacroRunError('cancelled'))
    run.dataListeners.add(check)
    run.cancelListeners.add(cancel)
    check()
    if (!settled) {
      timer = setTimeout(
        () => fail(new MacroRunError('timeout', { stepIndex, pattern })),
        timeoutMs,
      )
    }
  })
}

async function runStep(run: InternalRun, step: MacroStep, index: number): Promise<void> {
  switch (step.type) {
    case 'text': {
      if (step.text) queuedSessionWrite(run.sessionId, step.text)
      run.buffer = ''
      return
    }
    case 'key': {
      const seq = keyToSequence(step.key || '')
      if (!seq) {
        throw new MacroRunError('invalidStep', { stepIndex: index, key: step.key || '' })
      }
      queuedSessionWrite(run.sessionId, seq)
      run.buffer = ''
      return
    }
    case 'sleep': {
      const ms = Math.max(0, Math.min(step.ms || 0, MAX_SLEEP_STEP_MS))
      if (ms > 0) await cancellableDelay(run, ms)
      return
    }
    case 'expect': {
      const pattern = step.pattern || ''
      let re: RegExp
      try {
        re = new RegExp(pattern, 'i')
      } catch {
        throw new MacroRunError('invalidPattern', { stepIndex: index, pattern })
      }
      if (!pattern) {
        throw new MacroRunError('invalidPattern', { stepIndex: index, pattern })
      }
      const timeoutMs =
        step.timeoutMs && step.timeoutMs > 0 ? step.timeoutMs : MACRO_DEFAULT_TIMEOUT_MS
      await waitForPattern(run, re, timeoutMs, index, pattern)
      return
    }
    default:
      throw new MacroRunError('invalidStep', { stepIndex: index, key: step.type || '' })
  }
}

export async function runMacro(macro: Macro, sessionId: string): Promise<void> {
  ensureMacroOutputListener()
  if (currentRun) throw new MacroRunError('busy')
  const run: InternalRun = {
    sessionId,
    buffer: capTail(recentOutput.get(sessionId) || '', MATCH_BUFFER_LIMIT),
    dataListeners: new Set(),
    cancelListeners: new Set(),
  }
  currentRun = run
  runningMacro.value = {
    macroId: macro.id,
    name: macro.name,
    sessionId,
    stepIndex: 0,
    totalSteps: macro.steps.length,
  }
  try {
    for (let i = 0; i < macro.steps.length; i++) {
      runningMacro.value = {
        macroId: macro.id,
        name: macro.name,
        sessionId,
        stepIndex: i,
        totalSteps: macro.steps.length,
      }
      await runStep(run, macro.steps[i], i)
    }
  } finally {
    if (currentRun === run) currentRun = null
    if (runningMacro.value?.macroId === macro.id) runningMacro.value = null
  }
}

export function stopRunningMacro(): void {
  const run = currentRun
  if (!run) return
  for (const listener of [...run.cancelListeners]) listener()
}

const TERMINAL_PANEL_TYPES = new Set(['ssh', 'telnet', 'winrm', 'mosh', 'local', 'wsl', 'serial'])

/** Session id of the active terminal panel in the active tab, if any. */
export function resolveActiveTerminalSessionId(): string | null {
  const tabStore = useTabStore()
  const panelStore = usePanelStore()
  const activeTabId = tabStore.activeTabId
  if (!activeTabId) return null
  const tab = tabStore.tabs.find((t) => t.id === activeTabId)
  if (!tab) return null
  const activePanelId =
    tab.type === 'workspace'
      ? tab.activePanelId
      : tab.type === 'terminal'
        ? tab.panelId
        : null
  if (!activePanelId) return null
  const panel = panelStore.getPanel(activePanelId)
  if (!panel?.sessionId) return null
  if (!TERMINAL_PANEL_TYPES.has(panel.type)) return null
  return panel.sessionId
}
