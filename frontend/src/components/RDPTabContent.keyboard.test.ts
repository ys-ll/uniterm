// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { ConnectionConfig } from '../types/session'
import { rememberViewport } from '../utils/rdpViewportMemory'
import { REMOTE_KEY_SCANCODES as SCAN } from '../utils/remoteKeyboard'
import {
  ClipboardGetFiles,
  CloseSession,
  FrontendLog,
  SetRDPKeyboardCapture,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import { readClipboardText } from '../composables/useClipboardWrite'
import { installGlobalListener, loadKeybindings, uninstallGlobalListener } from '../composables/useKeyboardShortcuts'

const MAC_UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36'
const WINDOWS_UA = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36'

type RecordedEvent = { kind: string; scancode?: number; down?: boolean; button?: number; text?: string }

const statusListeners: Array<(ev: { data: any }) => void> = []
const keyboardListeners: Array<(ev: { data: any }) => void> = []
const appliedEvents: RecordedEvent[] = []
const extensionCallbacks = new Map<string, any>()

let connectResolver: ((sess: any) => void) | null = null
let runRejecter: ((err: any) => void) | null = null
let forceClipboardUpdate: (() => void) | null = null
let clipboardFiles: any[] = []
let clipboardText = 'local clipboard text'
let clipboardReadError: Error | null = null
let clipboardPublishError: Error | null = null
let readClipboardImpl: (() => Promise<string>) | null = null
let shutdownImpl: (() => void) | null = null

const connectionStoreMock = vi.hoisted(() => ({
  connections: [] as ConnectionConfig[],
  update: vi.fn(async () => {}),
}))

vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: vi.fn((name: string, cb: (ev: { data: any }) => void) => {
      const listeners = name === 'session:status'
        ? statusListeners
        : name === 'remote-desktop:keyboard'
          ? keyboardListeners
          : null
      if (!listeners) return () => {}
      listeners.push(cb)
      return () => {
        const idx = listeners.indexOf(cb)
        if (idx >= 0) listeners.splice(idx, 1)
      }
    }),
  },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  CreateSession: vi.fn(async () => ({ id: 'sess-new', proxyAddr: 'ws://127.0.0.1:9999/tok' })),
  CloseSession: vi.fn(async () => {}),
  FrontendLog: vi.fn(async () => {}),
  ClipboardGetFiles: vi.fn(async () => clipboardFiles),
  ClipboardReadFileChunkByID: vi.fn(async () => ''),
  ClipboardBeginFileTransfer: vi.fn(async () => ''),
  ClipboardWriteFileChunk: vi.fn(async () => {}),
  ClipboardFinishFileTransfer: vi.fn(async () => {}),
  ClipboardAbortFileTransfer: vi.fn(async () => {}),
  SetRDPKeyboardCapture: vi.fn(async () => true),
  DisableSessionOutputLog: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
}))

vi.mock('../i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('../composables/useClipboardWrite', () => ({
  writeClipboard: vi.fn(async () => true),
  readClipboardText: vi.fn(async () => {
    if (clipboardReadError) throw clipboardReadError
    if (readClipboardImpl) return readClipboardImpl()
    return clipboardText
  }),
}))

vi.mock('../stores/connectionStore', () => ({
  useConnectionStore: () => connectionStoreMock,
}))

vi.mock('./RemoteMobileControls.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      name: 'RemoteMobileControls',
      props: { open: { type: Boolean, default: false }, active: Boolean, target: Object, touchEnabled: Boolean },
      emits: ['update:open'],
      setup(props, { emit }) {
        return () => h('button', {
          class: 'test-mobile-kb-toggle',
          onClick: () => emit('update:open', !props.open),
        })
      },
    }),
  }
})

vi.mock('../composables/useRemoteDesktopPreferences', () => ({
  useRemoteDesktopPreferences: () => ({
    zoom: ref<number | 'adaptive' | 'stretch'>(1),
  }),
}))

vi.mock('../composables/useRdpCredentials', () => ({
  useRdpCredentials: () => ({
    prompt: { visible: false, user: '', password: '', allowSave: false, busy: false },
    effectiveUser: ref('Administrator'),
    effectivePassword: ref('secret'),
    credentialSource: ref('saved'),
    ensure: vi.fn(async () => true),
    resolvePrompt: vi.fn(async () => {}),
    authenticationFailed: vi.fn(),
    cancel: vi.fn(),
    dispose: vi.fn(),
  }),
}))

vi.mock('@ys-ll/ironrdp-wasm', () => {
  class Extension {
    constructor(public name: string, public value: any) {}
  }
  class DesktopSize {
    constructor(public width: number, public height: number) {}
  }
  class ClipboardData {
    texts: Array<[string, string]> = []
    addText(mime: string, text: string) { this.texts.push([mime, text]) }
    free() {}
  }
  class InputTransaction {
    events: any[] = []
    addEvent(event: any) { this.events.push(event) }
  }
  class DeviceEvent {
    static keyPressed(scancode: number) { return { kind: 'key', scancode, down: true } }
    static keyReleased(scancode: number) { return { kind: 'key', scancode, down: false } }
    static mouseMove(x: number, y: number) { return { kind: 'mouse-move', x, y } }
    static mouseButtonPressed(button: number) { return { kind: 'mouse', button, down: true } }
    static mouseButtonReleased(button: number) { return { kind: 'mouse', button, down: false } }
    static wheelRotations(vertical: boolean, amount: number, unit: number) { return { kind: 'wheel', vertical, amount, unit } }
    static unicodePressed(ch: string) { return { kind: 'unicode', ch, down: true } }
    static unicodeReleased(ch: string) { return { kind: 'unicode', ch, down: false } }
  }
  class SessionBuilder {
    username() { return this }
    password() { return this }
    destination() { return this }
    proxyAddress() { return this }
    authToken() { return this }
    desktopSize() { return this }
    renderCanvas() { return this }
    serverDomain() { return this }
    extension(ext: Extension) {
      if (ext.name === 'format_list_response_callback') extensionCallbacks.set('formatList', ext.value)
      return this
    }
    setCursorStyleCallback() { return this }
    setCursorStyleCallbackContext() { return this }
    remoteClipboardChangedCallback() { return this }
    forceClipboardUpdateCallback(cb: () => void) {
      forceClipboardUpdate = cb
      return this
    }
    connect() {
      return new Promise((resolve) => { connectResolver = resolve })
    }
  }
  return {
    default: vi.fn(async () => {}),
    setup: vi.fn(),
    Extension,
    DesktopSize,
    ClipboardData,
    InputTransaction,
    DeviceEvent,
    RotationUnit: { Pixel: 0, Line: 1, Page: 2 },
    SessionBuilder,
  }
})

import RDPTabContent from './RDPTabContent.vue'
import { usePanelStore } from '../stores/panelStore'

class FakeResizeObserver {
  observe() {}
  disconnect() {}
}

const genericStub = defineComponent({
  setup: (_, { slots }) => () => h('div', slots.default?.()),
})

let cleanup: (() => void) | undefined

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>(yes => { resolve = yes })
  return { promise, resolve }
}

async function flush(rounds = 40) {
  for (let i = 0; i < rounds; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

function setUserAgent(ua: string) {
  Object.defineProperty(window.navigator, 'userAgent', { configurable: true, value: ua })
}

function captureCalls(): any[][] {
  return vi.mocked(SetRDPKeyboardCapture).mock.calls as unknown as any[][]
}

function currentCaptureId(): string {
  const calls = captureCalls()
  for (let i = calls.length - 1; i >= 0; i--) {
    if (calls[i][2] === true) return String(calls[i][1])
  }
  throw new Error('keyboard capture was not installed')
}

function keyEvents(): Array<[number, boolean]> {
  return appliedEvents
    .filter(event => event.kind === 'key')
    .map(event => [event.scancode!, event.down!])
}

function clearApplied() {
  appliedEvents.length = 0
}

function logContains(fragment: string) {
  return vi.mocked(FrontendLog).mock.calls.some((call: unknown[]) => String(call[1]).includes(fragment))
}

type NativeKeyInit = {
  scancode: number
  down: boolean
  repeat?: boolean
  ctrl?: boolean
  shift?: boolean
  meta?: boolean
  reset?: boolean
}

function sendNativeKey(init: NativeKeyInit) {
  const payload = {
    captureID: currentCaptureId(),
    scancode: init.scancode,
    down: init.down,
    repeat: init.repeat ?? false,
    ctrl: init.ctrl ?? false,
    shift: init.shift ?? false,
    meta: init.meta ?? false,
    reset: init.reset ?? false,
  }
  for (const listener of [...keyboardListeners]) listener({ data: payload })
}

function sendDomKeyDown(container: HTMLElement, init: KeyboardEventInit) {
  const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })
  container.dispatchEvent(event)
  return event
}

function sendDomKeyUp(container: HTMLElement, init: KeyboardEventInit) {
  const event = new KeyboardEvent('keyup', { bubbles: true, cancelable: true, ...init })
  container.dispatchEvent(event)
  return event
}

function dispatchPasteEvent(container: HTMLElement, opts: { text?: string; files?: File[] }) {
  const event = new Event('paste', { bubbles: true, cancelable: true }) as any
  event.clipboardData = {
    getData: (type: string) => (type === 'text' ? opts.text ?? '' : ''),
    files: opts.files ?? [],
  }
  container.dispatchEvent(event)
  return event
}

async function markClipboardReady(session: { onClipboardPaste: any }) {
  if (!forceClipboardUpdate) throw new Error('clipboard update callback missing')
  forceClipboardUpdate()
  await vi.waitFor(() => expect(session.onClipboardPaste).toHaveBeenCalled())
  await flush()
}

function baseConnectionConfig(overrides: Partial<ConnectionConfig> = {}): ConnectionConfig {
  return {
    id: 'conn-rdp-1',
    name: '20.20.23.91-win7 32',
    type: 'rdp',
    host: '20.20.23.91',
    port: 3389,
    user: 'Administrator',
    authType: 'password',
    password: 'secret',
    ...overrides,
  }
}

async function mountRdpTab(panelId: string, sessionId: string, ua: string, configOverrides: Partial<ConnectionConfig> = {}) {
  setUserAgent(ua)
  const pinia = createPinia()
  setActivePinia(pinia)
  const panelStore = usePanelStore(pinia)
  panelStore.setProxyAddr(panelId, 'ws://127.0.0.1:43210/test-token')

  const config = baseConnectionConfig(configOverrides)

  const root = document.createElement('div')
  document.body.appendChild(root)

  const app = createApp({
    render: () => h(RDPTabContent, { panelId, config, sessionId }),
  })
  app.use(pinia)
  app.component('ElIcon', genericStub)
  app.component('ElButton', genericStub)
  app.component('ElSelect', genericStub)
  app.component('ElOption', genericStub)
  app.component('ElInput', genericStub)
  app.component('ElDialog', genericStub)
  rememberViewport(1280, 720)
  app.mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  await flush()
  const container = root.querySelector('.rdp-tab-content') as HTMLElement
  return { root, container, panelId, sessionId }
}

function makeSession() {
  return {
    desktopSize: () => ({ width: 1280, height: 720, free: vi.fn() }),
    shutdown: vi.fn(() => { shutdownImpl?.() }),
    releaseAllInputs: vi.fn(),
    applyInputs: vi.fn((tx: any) => {
      for (const event of tx.events) appliedEvents.push(event)
    }),
    synchronizeLockKeys: vi.fn(),
    invokeExtension: vi.fn(async () => {}),
    onClipboardPaste: vi.fn(async (data: any) => {
      if (clipboardPublishError) throw clipboardPublishError
      appliedEvents.push({ kind: 'clipboard-publish', text: data?.texts?.[0]?.[1] })
      extensionCallbacks.get('formatList')?.(true)
    }),
    free: vi.fn(),
    run: () => new Promise<void>((_resolve, reject) => { runRejecter = reject }),
  }
}

async function connectRdp(
  panelId = 'panel-rdp-kb',
  sessionId = 'sess-rdp-kb',
  ua = MAC_UA,
  opts: { config?: Partial<ConnectionConfig>; expectCapture?: boolean } = {},
) {
  const mounted = await mountRdpTab(panelId, sessionId, ua, opts.config)
  await vi.waitFor(() => expect(connectResolver).not.toBeNull())
  const session = makeSession()
  connectResolver!(session)
  await vi.waitFor(() => expect(runRejecter).not.toBeNull())
  await flush()
  await vi.waitFor(() => expect(document.activeElement).toBe(mounted.container))
  if (opts.expectCapture !== false) {
    await vi.waitFor(() => {
      if (!captureCalls().some(call => call[2] === true)) throw new Error('capture not installed')
    })
  }
  await flush()
  return { ...mounted, session }
}

beforeEach(async () => {
  statusListeners.length = 0
  keyboardListeners.length = 0
  appliedEvents.length = 0
  extensionCallbacks.clear()
  connectResolver = null
  runRejecter = null
  forceClipboardUpdate = null
  clipboardFiles = []
  clipboardText = 'local clipboard text'
  clipboardReadError = null
  clipboardPublishError = null
  readClipboardImpl = null
  shutdownImpl = null
  connectionStoreMock.connections = reactive([])
  connectionStoreMock.update.mockClear()
  setActivePinia(createPinia())
  vi.stubGlobal('ResizeObserver', FakeResizeObserver)
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })))
  vi.mocked(SetRDPKeyboardCapture).mockImplementation(async () => true)
  vi.mocked(SetRDPKeyboardCapture).mockClear()
  vi.mocked(CloseSession).mockImplementation(async () => {})
  vi.mocked(FrontendLog).mockClear()
  vi.mocked(ClipboardGetFiles).mockClear()
  vi.mocked(readClipboardText).mockClear()
  await flush(4)
})

afterEach(async () => {
  uninstallGlobalListener()
  cleanup?.()
  cleanup = undefined
  await flush(4)
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('RDPTabContent keyboard capture', () => {
  it('installs capture on default focus and releases it on focus loss', async () => {
    const { container, sessionId, session } = await connectRdp('panel-kb-1', 'sess-kb-1', MAC_UA)
    expect(container.getAttribute('data-remote-keyboard')).toBe('true')
    const captureID = currentCaptureId()
    expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, captureID, true)

    window.dispatchEvent(new Event('blur'))
    await flush()
    await vi.waitFor(() => {
      expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, captureID, false)
    })
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(session.releaseAllInputs).toHaveBeenCalled()
  })

  it('resets keyboard state and recaptures on native reset', async () => {
    const { session } = await connectRdp('panel-kb-reset', 'sess-kb-reset', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    const oldCapture = currentCaptureId()
    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    sendNativeKey({ scancode: SCAN.ControlLeft, down: true, ctrl: true, meta: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: 0, down: false, reset: true })
    await flush()
    expect(session.releaseAllInputs).toHaveBeenCalled()
    await vi.waitFor(() => {
      const calls = captureCalls()
      if (!calls.some(call => call[2] === false && call[1] === oldCapture)) throw new Error('capture not released')
      if (!calls.some(call => call[2] === true && call[1] !== oldCapture)) throw new Error('capture not re-installed')
    })

    clearApplied()
    sendNativeKey({ scancode: SCAN.ControlLeft, down: false })
    sendNativeKey({ scancode: SCAN.MetaLeft, down: false })
    await flush()
    expect(keyEvents()).toEqual([])
  })
})

describe('RDPTabContent macOS Cmd+V paste barrier', () => {
  it('waits for syncForPaste on macOS Cmd+V, then emits ControlLeft down, V down, V up, ControlLeft up with no Meta', async () => {
    const { session } = await connectRdp('panel-kb-2', 'sess-kb-2', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = 'fresh paste text'
    const read = deferred<string>()
    readClipboardImpl = () => read.promise

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    await flush()
    expect(appliedEvents).toEqual([])
    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true })
    await flush()
    expect(appliedEvents).toEqual([])

    read.resolve('fresh paste text')
    await flush()
    expect(appliedEvents.map(event => event.kind)).toEqual(['clipboard-publish', 'key', 'key'])
    expect(appliedEvents[0].text).toBe('fresh paste text')
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
    ])

    sendNativeKey({ scancode: SCAN.KeyV, down: false })
    await flush()
    sendNativeKey({ scancode: SCAN.MetaLeft, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
      [SCAN.ControlLeft, false],
    ])
    expect(keyEvents().some(([scan]) => scan === SCAN.MetaLeft || scan === SCAN.MetaRight)).toBe(false)
  })

  it('suppresses V down, repeats, and release on syncForPaste false, releases synthesized Ctrl, and forwards the next key', async () => {
    const { session } = await connectRdp('panel-kb-3', 'sess-kb-3', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = ''
    clipboardFiles = []
    vi.mocked(FrontendLog).mockClear()

    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, ctrl: false })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, repeat: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: SCAN.KeyV, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.ControlLeft, false],
    ])

    sendNativeKey({ scancode: SCAN.KeyA, down: true })
    sendNativeKey({ scancode: SCAN.KeyA, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.ControlLeft, false],
      [SCAN.KeyA, true],
      [SCAN.KeyA, false],
    ])
    expect(logContains('suppressing key 2f')).toBe(true)
  })

  it('suppresses V down when syncForPaste rejects, keeps Command release consistent, and forwards the next key', async () => {
    const { session } = await connectRdp('panel-kb-4', 'sess-kb-4', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardReadError = new Error('clipboard read exploded')
    vi.mocked(FrontendLog).mockClear()

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, repeat: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: SCAN.KeyV, down: false })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    sendNativeKey({ scancode: SCAN.MetaLeft, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.ControlLeft, false],
    ])

    sendNativeKey({ scancode: SCAN.KeyA, down: true })
    sendNativeKey({ scancode: SCAN.KeyA, down: false })
    await flush()
    expect(keyEvents().slice(2)).toEqual([
      [SCAN.KeyA, true],
      [SCAN.KeyA, false],
    ])
    expect(logContains('paste clipboard sync failed')).toBe(true)
  })

  it('suppresses V down after the never-ready clipboard timeout using fake timers', async () => {
    await connectRdp('panel-kb-5', 'sess-kb-5', MAC_UA)
    vi.useFakeTimers()
    clearApplied()
    try {
      sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, ctrl: false })
      await flush()
      expect(appliedEvents).toEqual([])
      await vi.advanceTimersByTimeAsync(1999)
      expect(appliedEvents).toEqual([])
      await vi.advanceTimersByTimeAsync(1)
      await flush()
      expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

      sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, repeat: true })
      await flush()
      expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

      sendNativeKey({ scancode: SCAN.KeyV, down: false })
      await flush()
      expect(keyEvents()).toEqual([
        [SCAN.ControlLeft, true],
        [SCAN.ControlLeft, false],
      ])

      sendNativeKey({ scancode: SCAN.KeyA, down: true })
      sendNativeKey({ scancode: SCAN.KeyA, down: false })
      await flush()
      expect(keyEvents().slice(2)).toEqual([
        [SCAN.KeyA, true],
        [SCAN.KeyA, false],
      ])
    } finally {
      vi.useRealTimers()
    }
  })

  it('suppresses Shift+Insert on syncForPaste failure without dropping the physical Shift release', async () => {
    const { container, session } = await connectRdp('panel-kb-6', 'sess-kb-6', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = ''
    clipboardFiles = []

    sendDomKeyDown(container, { code: 'ShiftLeft', key: 'Shift', shiftKey: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ShiftLeft, true]])

    sendDomKeyDown(container, { code: 'Insert', key: 'Insert', shiftKey: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ShiftLeft, true]])

    sendDomKeyDown(container, { code: 'Insert', key: 'Insert', shiftKey: true, repeat: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ShiftLeft, true]])

    sendDomKeyUp(container, { code: 'Insert', key: 'Insert' })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ShiftLeft, true]])

    sendDomKeyUp(container, { code: 'ShiftLeft', key: 'Shift' })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ShiftLeft, true],
      [SCAN.ShiftLeft, false],
    ])
  })
})

describe('RDPTabContent DOM and onPaste paths', () => {
  it('forwards DOM Ctrl+V through the translator with preventDefault and keeps F12 local', async () => {
    const { container, session } = await connectRdp('panel-kb-7', 'sess-kb-7', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()

    const f12 = sendDomKeyDown(container, { code: 'F12', key: 'F12' })
    await flush()
    expect(f12.defaultPrevented).toBe(false)
    expect(keyEvents()).toEqual([])

    const down = sendDomKeyDown(container, { code: 'KeyV', key: 'v', ctrlKey: true })
    await flush()
    expect(down.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
    ])

    const up = sendDomKeyUp(container, { code: 'KeyV', key: 'v', ctrlKey: true })
    await flush()
    expect(up.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
      [SCAN.ControlLeft, false],
    ])
  })

  it('sends a single state-aware paste transaction from DOM onPaste after syncForPaste succeeds', async () => {
    const { container, session } = await connectRdp('panel-kb-8', 'sess-kb-8', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()
    vi.mocked(ClipboardGetFiles).mockClear()

    const event = dispatchPasteEvent(container, { text: 'pasted from event', files: [] })
    await flush()
    expect(event.defaultPrevented).toBe(true)
    expect(appliedEvents.map(entry => entry.kind)).toEqual([
      'clipboard-publish',
      'key',
      'key',
      'key',
      'key',
    ])
    expect(appliedEvents[0].text).toBe('pasted from event')
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
      [SCAN.ControlLeft, false],
    ])
    expect(session.applyInputs).toHaveBeenCalledTimes(4)
    expect(ClipboardGetFiles).toHaveBeenCalledTimes(1)
  })

  it('onPaste reuses a held physical Ctrl instead of releasing it', async () => {
    const { container, session } = await connectRdp('panel-kb-9', 'sess-kb-9', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()

    sendDomKeyDown(container, { code: 'ControlLeft', key: 'Control', ctrlKey: true })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])

    dispatchPasteEvent(container, { text: 'local clipboard text', files: [] })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
    ])

    sendDomKeyUp(container, { code: 'ControlLeft', key: 'Control' })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.ControlLeft, true],
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
      [SCAN.ControlLeft, false],
    ])
  })

  it('onPaste sends nothing when syncForPaste returns false', async () => {
    const { container, session } = await connectRdp('panel-kb-10', 'sess-kb-10', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardFiles = []
    clipboardText = ''
    vi.mocked(FrontendLog).mockClear()

    const event = dispatchPasteEvent(container, {
      text: '',
      files: [new File(['x'], 'a.txt', { type: 'text/plain' })],
    })
    await flush()
    expect(event.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([])
    expect(session.applyInputs).not.toHaveBeenCalled()
    expect(logContains('paste clipboard sync not ready')).toBe(true)
  })

  it('onPaste sends nothing when syncForPaste rejects', async () => {
    const { container, session } = await connectRdp('panel-kb-11', 'sess-kb-11', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardPublishError = new Error('publish failed')
    vi.mocked(FrontendLog).mockClear()

    const event = dispatchPasteEvent(container, { text: 'brand new clipboard', files: [] })
    await flush()
    expect(event.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([])
    expect(session.applyInputs).not.toHaveBeenCalled()
    expect(logContains('paste clipboard sync failed')).toBe(true)
  })

  it('onPaste sends nothing when clipboardSync is unavailable during teardown', async () => {
    const { container, session, panelId } = await connectRdp('panel-kb-12', 'sess-kb-12', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()
    vi.mocked(FrontendLog).mockClear()
    vi.mocked(CloseSession).mockImplementationOnce(() => new Promise<void>(() => {}))
    shutdownImpl = () => {
      shutdownImpl = null
      dispatchPasteEvent(container, { text: 'paste during teardown', files: [] })
    }

    window.dispatchEvent(new CustomEvent('panel:reconnect', { detail: { panelId } }))
    await flush()
    expect(keyEvents()).toEqual([])
    expect(session.applyInputs).not.toHaveBeenCalled()
    expect(logContains('paste clipboard sync unavailable')).toBe(true)
  })
})

describe('RDPTabContent focus, lifecycle, and unchanged paths', () => {
  it('focus loss releases inputs, resets translator state and clears suppressed paste keys', async () => {
    const { container, session, sessionId } = await connectRdp('panel-kb-13', 'sess-kb-13', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = ''
    clipboardFiles = []
    const oldCapture = currentCaptureId()

    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true, ctrl: false })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.ControlLeft, true]])
    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    await flush()

    window.dispatchEvent(new Event('blur'))
    await flush()
    expect(session.releaseAllInputs).toHaveBeenCalled()
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    await vi.waitFor(() => {
      expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, oldCapture, false)
    })

    window.dispatchEvent(new Event('focus'))
    await vi.waitFor(() => {
      if (!captureCalls().some(call => call[2] === true && call[1] !== oldCapture)) {
        throw new Error('capture not re-installed')
      }
    })
    await flush()
    clearApplied()

    sendNativeKey({ scancode: SCAN.KeyV, down: true })
    await flush()
    sendNativeKey({ scancode: SCAN.KeyV, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
    ])

    sendNativeKey({ scancode: SCAN.MetaLeft, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.KeyV, true],
      [SCAN.KeyV, false],
    ])
  })

  it('cancels queued paste sends when focus is lost mid-await, even after refocus', async () => {
    const { session } = await connectRdp('panel-kb-14', 'sess-kb-14', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = 'fresh mid-await'
    const read = deferred<string>()
    readClipboardImpl = () => read.promise
    const oldCapture = currentCaptureId()

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true })
    await flush()
    expect(appliedEvents).toEqual([])

    window.dispatchEvent(new Event('blur'))
    await flush()
    window.dispatchEvent(new Event('focus'))
    await vi.waitFor(() => {
      if (!captureCalls().some(call => call[2] === true && call[1] !== oldCapture)) {
        throw new Error('capture not re-installed')
      }
    })
    await flush()

    read.resolve('fresh mid-await')
    await flush()
    expect(keyEvents()).toEqual([])

    clearApplied()
    sendNativeKey({ scancode: SCAN.KeyA, down: true })
    sendNativeKey({ scancode: SCAN.KeyA, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.KeyA, true],
      [SCAN.KeyA, false],
    ])
  })

  it('cancels queued paste sends when disposed mid-await', async () => {
    const { panelId, session } = await connectRdp('panel-kb-15', 'sess-kb-15', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = 'fresh dispose'
    const read = deferred<string>()
    readClipboardImpl = () => read.promise

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true })
    await flush()
    expect(appliedEvents).toEqual([])

    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId } }))
    await flush()
    read.resolve('fresh dispose')
    await flush()
    expect(keyEvents()).toEqual([])
    expect(session.shutdown).toHaveBeenCalled()
  })

  it('cancels queued paste sends when the session disconnects mid-await', async () => {
    const { session, sessionId } = await connectRdp('panel-kb-18', 'sess-kb-18', MAC_UA)
    await markClipboardReady(session)
    clearApplied()
    clipboardText = 'fresh disconnect'
    const read = deferred<string>()
    readClipboardImpl = () => read.promise

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    sendNativeKey({ scancode: SCAN.KeyV, down: true, meta: true })
    await flush()
    expect(appliedEvents).toEqual([])

    for (const listener of [...statusListeners]) {
      listener({ data: { id: sessionId, status: 'disconnected' } })
    }
    await flush()
    read.resolve('fresh disconnect')
    await flush()
    expect(keyEvents()).toEqual([])
  })

  it('keeps lock-key synchronization and raw Keys menu combos working', async () => {
    const { container, session } = await connectRdp('panel-kb-16', 'sess-kb-16', WINDOWS_UA)
    await markClipboardReady(session)
    clearApplied()

    const numLock = new KeyboardEvent('keydown', {
      code: 'NumLock',
      key: 'NumLock',
      bubbles: true,
      cancelable: true,
    })
    vi.spyOn(numLock, 'getModifierState').mockImplementation((key: string) => key === 'NumLock')
    container.dispatchEvent(numLock)
    await flush()
    expect(session.synchronizeLockKeys).toHaveBeenCalledWith(false, true, false, false)
    expect(keyEvents()).toEqual([])

    const openMenu = async (label: string) => {
      const trigger = container.querySelector('.rdp-keys-trigger-text') as HTMLElement
      trigger.dispatchEvent(new MouseEvent('click', { bubbles: true }))
      await flush()
      const item = [...document.body.querySelectorAll('.conn-context-menu .menu-item')]
        .find(el => el.textContent?.trim() === label) as HTMLElement | undefined
      expect(item).toBeDefined()
      return item as HTMLElement
    }

    const winL = await openMenu('Win+L')
    winL.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.MetaLeft, true],
      [SCAN.KeyL, true],
      [SCAN.KeyL, false],
      [SCAN.MetaLeft, false],
    ])

    clearApplied()
    const win = await openMenu('Win')
    win.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.MetaLeft, true],
      [SCAN.MetaLeft, false],
    ])
  })

  it('flushes a pending macOS Command before mouse button handling', async () => {
    const { container } = await connectRdp('panel-kb-17', 'sess-kb-17', MAC_UA)
    clearApplied()
    const canvas = container.querySelector('.rdp-area') as HTMLCanvasElement
    canvas.getBoundingClientRect = () => ({
      left: 0,
      top: 0,
      width: 300,
      height: 150,
      right: 300,
      bottom: 150,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    }) as DOMRect

    sendNativeKey({ scancode: SCAN.MetaLeft, down: true, meta: true })
    await flush()
    expect(keyEvents()).toEqual([])

    canvas.dispatchEvent(new MouseEvent('mousedown', {
      bubbles: true,
      cancelable: true,
      button: 0,
      clientX: 10,
      clientY: 10,
    }))
    await flush()
    expect(appliedEvents[0]).toEqual({ kind: 'key', scancode: SCAN.MetaLeft, down: true })
    expect(keyEvents()).toEqual([[SCAN.MetaLeft, true]])
    expect(appliedEvents.some(event => event.kind === 'mouse' && event.down === true)).toBe(true)

    sendNativeKey({ scancode: SCAN.MetaLeft, down: false })
    await flush()
    expect(keyEvents()).toEqual([
      [SCAN.MetaLeft, true],
      [SCAN.MetaLeft, false],
    ])
  })
})

describe('RDPTabContent keyboard capture opt-out', () => {
  it('treats an omitted rdpKeyboardCapture field as capture on', async () => {
    const { container, sessionId } = await connectRdp('panel-opt-1', 'sess-opt-1', MAC_UA)
    expect(container.getAttribute('data-remote-keyboard')).toBe('true')
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    const captureID = currentCaptureId()
    expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, captureID, true)
  })

  it('skips native capture when the saved connection sets rdpKeyboardCapture false, keeps data-remote-ime, and forwards plain DOM keys', async () => {
    connectionStoreMock.connections = reactive([baseConnectionConfig({ rdpKeyboardCapture: false })])
    const { container, session } = await connectRdp('panel-opt-2', 'sess-opt-2', MAC_UA, { expectCapture: false })
    expect(captureCalls().filter(call => call[2] === true)).toEqual([])
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    expect(session.releaseAllInputs).not.toHaveBeenCalled()

    clearApplied()
    const down = sendDomKeyDown(container, { code: 'KeyA', key: 'a' })
    await flush()
    expect(down.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([[SCAN.KeyA, true]])
    sendDomKeyUp(container, { code: 'KeyA', key: 'a' })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.KeyA, true], [SCAN.KeyA, false]])
    expect(session.releaseAllInputs).not.toHaveBeenCalled()

    window.dispatchEvent(new Event('blur'))
    await flush()
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(container.getAttribute('data-remote-ime')).toBeNull()
    expect(session.releaseAllInputs).toHaveBeenCalled()
  })

  it('releases capture and removes data-remote-keyboard when the saved connection changes true->false, then re-captures when set back to true without reconnecting', async () => {
    connectionStoreMock.connections = reactive([baseConnectionConfig({ rdpKeyboardCapture: true })])
    const { container, sessionId, session } = await connectRdp('panel-opt-3', 'sess-opt-3', MAC_UA)
    const firstCapture = currentCaptureId()
    expect(container.getAttribute('data-remote-keyboard')).toBe('true')
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    vi.mocked(CloseSession).mockClear()

    connectionStoreMock.connections[0].rdpKeyboardCapture = false
    await flush()
    await vi.waitFor(() => {
      expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, firstCapture, false)
    })
    await flush()
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    expect(captureCalls().filter(call => call[2] === true && call[1] !== firstCapture)).toEqual([])

    clearApplied()
    sendDomKeyDown(container, { code: 'KeyB', key: 'b' })
    await flush()
    sendDomKeyUp(container, { code: 'KeyB', key: 'b' })
    await flush()
    expect(keyEvents()).toEqual([[SCAN.KeyB, true], [SCAN.KeyB, false]])

    connectionStoreMock.connections[0].rdpKeyboardCapture = true
    await flush()
    await vi.waitFor(() => {
      if (!captureCalls().some(call => call[2] === true && call[1] !== firstCapture)) {
        throw new Error('capture not re-installed')
      }
    })
    await flush()
    expect(container.getAttribute('data-remote-keyboard')).toBe('true')
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    expect(session.shutdown).not.toHaveBeenCalled()
    expect(CloseSession).not.toHaveBeenCalled()
  })

  it('suppresses a real capture-phase global shortcut while capture is on and fires it locally when capture is off', async () => {
    const zoomFontIn = vi.fn()
    loadKeybindings(
      { zoomFontIn: { ctrl: true, shift: false, alt: false, key: '=' } },
      { zoomFontIn } as any,
    )
    installGlobalListener()
    connectionStoreMock.connections = reactive([baseConnectionConfig({ rdpKeyboardCapture: true })])
    const { container, sessionId } = await connectRdp('panel-opt-4', 'sess-opt-4', MAC_UA)
    const captureID = currentCaptureId()

    clearApplied()
    const suppressed = sendDomKeyDown(container, { code: 'Equal', key: '=', ctrlKey: true })
    await flush()
    expect(zoomFontIn).not.toHaveBeenCalled()
    expect(suppressed.defaultPrevented).toBe(true)
    expect(keyEvents().some(([scan, down]) => scan === SCAN.Equal && down)).toBe(true)
    sendDomKeyUp(container, { code: 'Equal', key: '=', ctrlKey: true })
    await flush()

    connectionStoreMock.connections[0].rdpKeyboardCapture = false
    await flush()
    await vi.waitFor(() => {
      expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, captureID, false)
    })
    await flush()
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(container.getAttribute('data-remote-ime')).toBe('true')

    clearApplied()
    const local = sendDomKeyDown(container, { code: 'Equal', key: '=', ctrlKey: true })
    await flush()
    expect(zoomFontIn).toHaveBeenCalledTimes(1)
    expect(local.defaultPrevented).toBe(true)
    expect(keyEvents()).toEqual([])
  })

  it('keeps data-remote-keyboard for the mobile soft keyboard even when capture is off', async () => {
    connectionStoreMock.connections = reactive([baseConnectionConfig({ rdpKeyboardCapture: false })])
    const { container } = await connectRdp('panel-opt-5', 'sess-opt-5', MAC_UA, { expectCapture: false })
    expect(container.getAttribute('data-remote-keyboard')).toBeNull()
    expect(container.getAttribute('data-remote-ime')).toBe('true')
    const toggle = container.querySelector('.test-mobile-kb-toggle') as HTMLElement
    expect(toggle).not.toBeNull()
    toggle.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()
    expect(container.getAttribute('data-remote-keyboard')).toBe('true')
    expect(captureCalls().filter(call => call[2] === true)).toEqual([])
  })
})

describe('RDPTabContent macOS pointer drag (#1823)', () => {
  function makePointerEvent(type: string, init: Record<string, any> = {}): Event {
    const ev = new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      ...init,
    }) as any
    ev.pointerId = init.pointerId ?? 1
    ev.pointerType = init.pointerType ?? 'mouse'
    return ev
  }

  it('captures pointer on pointerdown, forwards continuous drag moves, deduplicates mouse events, and releases on pointerup', async () => {
    const { container } = await connectRdp('panel-drag-1', 'sess-drag-1', MAC_UA)
    const viewport = container.querySelector('.rdp-viewport') as HTMLElement
    const canvas = container.querySelector('canvas.rdp-area') as HTMLCanvasElement
    const captured = new Set<number>()
    const setPointerCapture = vi.fn((id: number) => { captured.add(id) })
    const releasePointerCapture = vi.fn((id: number) => { captured.delete(id) })
    const hasPointerCapture = vi.fn((id: number) => captured.has(id))
    viewport.setPointerCapture = setPointerCapture
    viewport.releasePointerCapture = releasePointerCapture
    viewport.hasPointerCapture = hasPointerCapture

    vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({
      left: 0,
      top: 0,
      width: 400,
      height: 200,
      right: 400,
      bottom: 200,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    } as DOMRect)

    clearApplied()

    // Pointer down + paired synthetic mousedown should only press once.
    canvas.dispatchEvent(makePointerEvent('pointerdown', { pointerId: 7, button: 0, buttons: 1, clientX: 40, clientY: 30 }))
    canvas.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0, buttons: 1, clientX: 40, clientY: 30 }))
    await flush()

    expect(setPointerCapture).toHaveBeenCalledWith(7)
    const downs = appliedEvents.filter(e => e.kind === 'mouse' && e.down === true)
    expect(downs).toHaveLength(1)

    // Drag moves across canvas (including paired mousemove which must be deduplicated).
    canvas.dispatchEvent(makePointerEvent('pointermove', { pointerId: 7, buttons: 1, clientX: 120, clientY: 80 }))
    canvas.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, cancelable: true, buttons: 1, clientX: 120, clientY: 80 }))
    canvas.dispatchEvent(makePointerEvent('pointermove', { pointerId: 7, buttons: 1, clientX: 200, clientY: 110 }))
    await flush()

    // Release via pointerup + paired window mouseup should only release once.
    canvas.dispatchEvent(makePointerEvent('pointerup', { pointerId: 7, button: 0, buttons: 0, clientX: 200, clientY: 110 }))
    window.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, cancelable: true, button: 0, buttons: 0, clientX: 200, clientY: 110 }))
    await flush()

    expect(releasePointerCapture).toHaveBeenCalledWith(7)
    const ups = appliedEvents.filter(e => e.kind === 'mouse' && e.down === false)
    expect(ups).toHaveLength(1)
  })

  it('releases stuck mouse buttons on pointercancel', async () => {
    const { container } = await connectRdp('panel-drag-2', 'sess-drag-2', MAC_UA)
    const viewport = container.querySelector('.rdp-viewport') as HTMLElement
    const canvas = container.querySelector('canvas.rdp-area') as HTMLCanvasElement
    viewport.setPointerCapture = vi.fn()
    viewport.releasePointerCapture = vi.fn()
    viewport.hasPointerCapture = vi.fn(() => true)
    vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue({
      left: 0, top: 0, width: 400, height: 200, right: 400, bottom: 200, x: 0, y: 0, toJSON: () => ({}),
    } as DOMRect)

    clearApplied()
    canvas.dispatchEvent(makePointerEvent('pointerdown', { pointerId: 9, button: 0, buttons: 1, clientX: 20, clientY: 20 }))
    canvas.dispatchEvent(makePointerEvent('pointercancel', { pointerId: 9, button: 0, buttons: 0, clientX: 25, clientY: 25 }))
    await flush()

    expect(appliedEvents.filter(e => e.kind === 'mouse' && e.down === true)).toHaveLength(1)
    expect(appliedEvents.filter(e => e.kind === 'mouse' && e.down === false)).toHaveLength(1)
  })
})

describe('RDPTabContent Windows hotkey capture recovery (#2023)', () => {
  const WIN_UA = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)'
  it('auto-focuses and arms native keyboard capture on mouseenter over the viewport', async () => {
    const { container, sessionId } = await connectRdp('panel-hk-1', 'sess-hk-1', WIN_UA)
    const viewport = container.querySelector('.rdp-viewport') as HTMLElement

    // Simulate focus moving to a non-input element (e.g. tab strip / toolbar button).
    const other = document.createElement('button')
    document.body.appendChild(other)
    other.focus()
    await flush()
    expect(document.activeElement).toBe(other)

    SetRDPKeyboardCapture.mockClear()
    viewport.dispatchEvent(new MouseEvent('mouseenter', { bubbles: false }))
    await flush()

    expect(document.activeElement).toBe(container)
    await vi.waitFor(() => {
      expect(SetRDPKeyboardCapture).toHaveBeenCalledWith(sessionId, expect.any(String), true)
    })
    other.remove()
  })

  it('retries native keyboard capture after an initial SetRDPKeyboardCapture failure', async () => {
    let attempts = 0
    SetRDPKeyboardCapture.mockImplementation(async (_sid: string, _cid: string, enabled: boolean) => {
      if (!enabled) return false
      attempts += 1
      if (attempts === 1) return false
      return true
    })

    const { container } = await connectRdp('panel-hk-2', 'sess-hk-2', WIN_UA, { expectCapture: false })
    await flush()
    const viewport = container.querySelector('.rdp-viewport') as HTMLElement

    // First attempt returned false; moving mouse over the viewport must retry and succeed.
    viewport.dispatchEvent(new MouseEvent('mouseenter', { bubbles: false }))
    await flush()

    await vi.waitFor(() => {
      expect(attempts).toBeGreaterThanOrEqual(2)
    })
  })
})
