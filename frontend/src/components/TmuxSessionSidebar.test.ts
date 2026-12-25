// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, nextTick, reactive } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import { useSessionStore } from '../stores/sessionStore'
import TmuxSessionSidebar from './TmuxSessionSidebar.vue'
import { TmuxListKeys, TmuxListSessions } from '../../bindings/github.com/ys-ll/uniterm/app'

const initialPanel = () => ({
  type: 'ssh', sessionId: 'first',
  config: { sshDiscoveryEnabled: false as boolean | undefined },
})
const panel = reactive(initialPanel())
const { events } = vi.hoisted(() => ({
  events: new Map<string, (ev: { data: { id: string } }) => void>(),
}))
vi.mock('@wailsio/runtime', () => ({ Events: {
  On(name: string, handler: (ev: { data: { id: string } }) => void) {
    events.set(name, handler)
    return () => events.delete(name)
  },
} }))
vi.mock('../stores/zmodemStore', () => ({ useZmodemStore: () => ({}) }))
beforeEach(() => {
  Object.assign(panel, initialPanel())
  setActivePinia(createPinia())
  const store = useSessionStore()
  for (const id of ['first', 'replacement']) {
    store.removeSession(id)
    store.initSession(id)
    store.updateStatus(id, 'connected')
  }
})
vi.mock('../stores/panelStore', () => ({ usePanelStore: () => ({ getPanel: () => panel }) }))
vi.mock('../stores/companionStore', () => ({ useCompanionStore: () => ({ getActiveSshPanelId: () => 'panel' }) }))
vi.mock('../stores/connectionStore', () => ({ useConnectionStore: () => ({}) }))
vi.mock('../stores/localStateStore', () => ({ useLocalStateStore: () => ({ state: {} }) }))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../services/message', () => ({ msg: {} }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  TmuxListSessions: vi.fn().mockResolvedValue([]),
  TmuxListKeys: vi.fn().mockResolvedValue([]),
}))

const root = document.createElement('div')
function mount() {
  const app = createApp(TmuxSessionSidebar)
  for (const name of ['ElIcon', 'ElDialog', 'ElForm', 'ElFormItem', 'ElInput', 'ElButton']) {
    app.component(name, { render: () => null })
  }
  app.mount(root)
  return app
}
let app: ReturnType<typeof mount>
afterEach(() => {
  app.unmount()
  vi.clearAllMocks()
})

it('keeps tmux manual on SSH login and does not carry a manual refresh across reconnects', async () => {
  app = mount()
  expect(TmuxListSessions).not.toHaveBeenCalled()
  expect(TmuxListKeys).not.toHaveBeenCalled()
  root.querySelector<HTMLButtonElement>('button[title="common.refresh"]')!.click()
  expect(TmuxListSessions).toHaveBeenCalledWith('first')
  expect(TmuxListKeys).toHaveBeenCalledWith('first')
  useSessionStore().updateStatus('first', 'disconnected')
  await nextTick()
  panel.sessionId = 'replacement'
  await nextTick()
  expect(TmuxListSessions).toHaveBeenCalledTimes(1)
  expect(TmuxListKeys).toHaveBeenCalledTimes(1)
})

it.each([undefined, true])('waits for shell confirmation per SSH session with discovery=%s', async (enabled) => {
  panel.config.sshDiscoveryEnabled = enabled
  app = mount()
  expect(TmuxListSessions).not.toHaveBeenCalled()
  expect(TmuxListKeys).not.toHaveBeenCalled()
  const confirm = events.get('session:ssh-shell-confirmed')!
  confirm({ data: { id: 'first' } })
  await nextTick()
  expect(TmuxListSessions).toHaveBeenCalledWith('first')
  expect(TmuxListKeys).toHaveBeenCalledWith('first')
  panel.sessionId = 'replacement'
  await nextTick()
  confirm({ data: { id: 'first' } })
  await nextTick()
  expect(TmuxListSessions).toHaveBeenCalledTimes(1)
  expect(TmuxListKeys).toHaveBeenCalledTimes(1)
  confirm({ data: { id: 'replacement' } })
  await nextTick()
  expect(TmuxListSessions).toHaveBeenLastCalledWith('replacement')
  expect(TmuxListKeys).toHaveBeenLastCalledWith('replacement')
})
