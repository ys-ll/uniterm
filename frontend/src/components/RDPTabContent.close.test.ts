// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { ConnectionConfig } from '../types/session'
import { rememberViewport } from '../utils/rdpViewportMemory'

const statusListeners: Array<(ev: { data: any }) => void> = []
let connectResolver: ((sess: any) => void) | null = null
let connectRejecter: ((err: any) => void) | null = null
let runRejecter: ((err: any) => void) | null = null
let shutdownSpy = vi.fn()
let freeSpy = vi.fn()

vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: vi.fn((name: string, cb: (ev: { data: any }) => void) => {
      if (name === 'session:status') statusListeners.push(cb)
      return () => {
        const idx = statusListeners.indexOf(cb)
        if (idx >= 0) statusListeners.splice(idx, 1)
      }
    }),
  },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  CreateSession: vi.fn(async () => ({ id: 'sess-new', proxyAddr: 'ws://127.0.0.1:9999/tok' })),
  CloseSession: vi.fn(async () => {}),
  FrontendLog: vi.fn(async () => {}),
  ClipboardGetFiles: vi.fn(async () => []),
  ClipboardReadFileChunkByID: vi.fn(async () => ''),
  ClipboardBeginFileTransfer: vi.fn(async () => ''),
  ClipboardWriteFileChunk: vi.fn(async () => {}),
  ClipboardFinishFileTransfer: vi.fn(async () => {}),
  ClipboardAbortFileTransfer: vi.fn(async () => {}),
  SetRDPKeyboardCapture: vi.fn(async () => false),
  DisableSessionOutputLog: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
}))

vi.mock('../i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('../composables/useClipboardWrite', () => ({
  writeClipboard: vi.fn(async () => {}),
  readClipboardText: vi.fn(async () => ''),
}))

vi.mock('../stores/connectionStore', () => ({
  useConnectionStore: () => ({
    connections: [],
    update: vi.fn(async () => {}),
  }),
}))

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
  class SessionBuilder {
    username() { return this }
    password() { return this }
    destination() { return this }
    proxyAddress() { return this }
    authToken() { return this }
    desktopSize() { return this }
    renderCanvas() { return this }
    serverDomain() { return this }
    extension() { return this }
    setCursorStyleCallback() { return this }
    setCursorStyleCallbackContext() { return this }
    remoteClipboardChangedCallback() { return this }
    forceClipboardUpdateCallback() { return this }
    connect() {
      return new Promise((resolve, reject) => {
        connectResolver = resolve
        connectRejecter = reject
      })
    }
  }
  return {
    default: vi.fn(async () => {}),
    setup: vi.fn(),
    Extension,
    DesktopSize,
    SessionBuilder,
  }
})

import RDPTabContent from './RDPTabContent.vue'
import { usePanelStore } from '../stores/panelStore'

class FakeResizeObserver {
  observe() {}
  disconnect() {}
}

let cleanup: (() => void) | undefined

beforeEach(() => {
  statusListeners.length = 0
  connectResolver = null
  connectRejecter = null
  runRejecter = null
  shutdownSpy = vi.fn()
  freeSpy = vi.fn()
  setActivePinia(createPinia())
  vi.stubGlobal('ResizeObserver', FakeResizeObserver)
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })))
})

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  vi.unstubAllGlobals()
})

async function flush() {
  for (let i = 0; i < 8; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

async function mountRdpTab(panelId = 'panel-rdp-1', sessionId = 'sess-rdp-1') {
  const pinia = createPinia()
  setActivePinia(pinia)
  const panelStore = usePanelStore(pinia)
  panelStore.setProxyAddr(panelId, 'ws://127.0.0.1:43210/test-token')

  const config: ConnectionConfig = {
    id: 'conn-rdp-1',
    name: '20.20.23.91-win7 32',
    type: 'rdp',
    host: '20.20.23.91',
    port: 3389,
    user: 'Administrator',
    authType: 'password',
    password: 'secret',
  }

  const root = document.createElement('div')
  document.body.appendChild(root)

  const stub = defineComponent({ setup: (_, { slots }) => () => h('div', slots.default?.()) })
  const app = createApp({
    render: () => h(RDPTabContent, { panelId, config, sessionId }),
  })
  app.use(pinia)
  app.component('ElIcon', stub)
  app.component('ElButton', stub)
  app.component('ElSelect', stub)
  app.component('ElOption', stub)
  app.component('ElDropdown', stub)
  app.component('ElDropdownMenu', stub)
  app.component('ElDropdownItem', stub)
  app.component('ElInput', stub)
  app.component('ElDialog', stub)
  // jsdom has no layout; stand in for a pane another tab already measured.
  rememberViewport(1280, 720)
  app.mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  await flush()
  return { root, panelId, sessionId }
}

describe('RDPTabContent panel:close handling (#1818)', () => {
  it('tears down cleanly on panel:close and ignores subsequent WebSocket close rejection', async () => {
    const { root, panelId, sessionId } = await mountRdpTab()
    await vi.waitFor(() => expect(connectResolver).not.toBeNull())

    connectResolver!({
      desktopSize: () => ({ width: 1280, height: 720, free: vi.fn() }),
      shutdown: shutdownSpy,
      releaseAllInputs: vi.fn(),
      free: freeSpy,
      run: () => new Promise((_, reject) => {
        runRejecter = reject
      }),
    })
    await vi.waitFor(() => expect(runRejecter).not.toBeNull())

    // Simulate clicking X on the RDP tab: App dispatches panel:close before CloseSession.
    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId } }))
    expect(shutdownSpy).toHaveBeenCalledTimes(1)

    // Simulate backend RDPProxy closing the WebSocket right after panel:close.
    runRejecter!({
      kind: () => 0,
      backtrace: () => 'read frame: WebSocket connection failed',
    })
    for (const cb of [...statusListeners]) {
      cb({ data: { id: sessionId, status: 'error', errorMessage: 'WebSocket connection failed' } })
    }
    await flush()

    expect(root.querySelector('.rdp-error-text')).toBeNull()
    expect(root.textContent).not.toContain('WebSocket connection failed')
    expect(statusListeners).toHaveLength(0)
  })

  it('ignores connect rejection when panel:close fires mid-handshake', async () => {
    const { root, panelId } = await mountRdpTab('panel-rdp-2', 'sess-rdp-2')
    await vi.waitFor(() => expect(connectRejecter).not.toBeNull())

    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId } }))
    connectRejecter!({
      kind: () => 0,
      backtrace: () => 'read frame: WebSocket connection failed',
    })
    await flush()

    expect(root.querySelector('.rdp-error-text')).toBeNull()
    expect(root.textContent).not.toContain('WebSocket connection failed')
  })
})
