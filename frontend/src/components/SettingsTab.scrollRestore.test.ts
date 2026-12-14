// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, KeepAlive, nextTick, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import SettingsTab from './SettingsTab.vue'
import { useSettingsStore } from '../stores/settingsStore'

vi.mock('@wailsio/runtime', () => ({
  Browser: {},
  Events: { On: vi.fn(() => () => {}), Emit: vi.fn() },
  Call: { ByID: vi.fn(async () => null), ByName: vi.fn(async () => null) },
  Create: new Proxy({}, { get: () => () => (value: unknown) => value }),
  CancellablePromise: Promise,
}))
vi.mock('../i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
  locale: { value: 'en' },
  t: (key: string) => key,
}))

let unmount: (() => void) | undefined
afterEach(() => { unmount?.(); unmount = undefined })

// jsdom has no layout: model a scrollable element, and the browser dropping the
// offset when KeepAlive detaches it.
function scrollable(el: HTMLElement) {
  let top = 0
  Object.defineProperty(el, 'scrollTop', { get: () => top, set: (value: number) => { top = value } })
  return {
    el,
    scrollTo(value: number) { top = value; el.dispatchEvent(new Event('scroll')) },
    drop() { top = 0 },
  }
}

async function mount() {
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  const pinia = createPinia()
  setActivePinia(pinia)
  const settings = useSettingsStore()
  const shown = ref(true)
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp({
    render: () => h(KeepAlive, null, { default: () => shown.value ? h(SettingsTab) : h('div') }),
  })
  app.config.warnHandler = () => {}
  app.use(pinia).mount(root)
  unmount = () => { app.unmount(); root.remove() }
  await nextTick()
  const panel = scrollable(root.querySelector('.settings-panel')!)
  const nav = scrollable(root.querySelector('.settings-sidebar')!)

  async function leave() {
    shown.value = false
    await nextTick()
    expect(panel.el.isConnected).toBe(false)
    panel.drop()
    nav.drop()
  }
  async function comeBack() {
    shown.value = true
    await nextTick()
  }
  return { settings, panel, nav, leave, comeBack }
}

describe('SettingsTab scroll position', () => {
  it('restores the panel and category list after switching to another tab and back', async () => {
    const { panel, nav, leave, comeBack } = await mount()
    panel.scrollTo(420)
    nav.scrollTo(80)

    await leave()
    await comeBack()

    expect(panel.el.scrollTop).toBe(420)
    expect(nav.el.scrollTop).toBe(80)
  })

  it('does not apply the offset to a category selected while the tab was hidden', async () => {
    const { settings, panel, leave, comeBack } = await mount()
    panel.scrollTo(420)

    await leave()
    settings.activeCategory = 'about'
    await nextTick()
    await comeBack()

    expect(panel.el.scrollTop).toBe(0)
  })
})
