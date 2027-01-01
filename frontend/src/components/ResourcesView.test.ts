// @vitest-environment jsdom
import { createApp, nextTick } from 'vue'
import { expect, it, vi } from 'vitest'
import ElementPlus from 'element-plus'
import ResourcesView from './ResourcesView.vue'
import type { ContainerSession } from '../stores/containerStore'

vi.mock('../stores/containerStore', () => ({
  useContainerStore: () => ({ sessions: {}, loadResources: vi.fn(), refresh: vi.fn() }),
}))
vi.mock('../services/containerClient', () => ({
  volumeLinks: vi.fn(async () => [{ volume: 'demo', id: 'abc' }]),
  inspectResource: vi.fn(async () => ({
    raw: '[{"Name":"demo","IPAM":{"Config":[{"Subnet":"10.0.0.0/24"}]}}]',
    related: ['web'], relatedError: '',
  })),
}))
vi.mock('@wailsio/runtime', () => ({ Clipboard: {} }))

it.each(['network', 'volume'] as const)('opens the shared drawer from %s rows and action buttons', async kind => {
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const host = document.createElement('div')
  document.body.append(host)
  const session = {
    connId: 'demo', namespace: 'default', pending: {}, errors: {}, caps: {},
    containers: [{ id: 'abc', state: 'exited' }], network: [{ name: 'demo', protected: true }], volume: [{ name: 'demo' }],
  } as unknown as ContainerSession
  const app = createApp(ResourcesView, { session, kind, tabId: 'test' })
  try {
    app.use(ElementPlus).mount(host)
    await nextTick()
    await nextTick()
    const buttons = host.querySelectorAll<HTMLButtonElement>('.el-table__row .btn-icon')
    const check = host.querySelector<HTMLInputElement>('.el-table__row input[type=checkbox]')!
    expect(check.disabled).toBe(kind === 'network')
    if (kind === 'volume') {
      expect(host.querySelector('.related-link')?.textContent).toBe('0 / 1')
      check.click()
      await nextTick()
      expect(host.querySelector('.batch-bar')).toBeTruthy()
      expect(host.querySelector('.detail-drawer.open')).toBeNull()
      check.click()
      await nextTick()
      expect(host.querySelector('.batch-bar')).toBeNull()
    }
    expect(buttons.length).toBe(2)
    expect(buttons[1].disabled).toBe(kind === 'network')
    buttons[0].click()
    await nextTick()
    await nextTick()
    expect(host.querySelector('.detail-drawer.open .detail-body')?.textContent).toContain('web')
    if (kind === 'network') expect(host.querySelector('.detail-body')?.textContent).toContain('10.0.0.0/24')
    host.querySelectorAll<HTMLButtonElement>('.db-tab')[1].click()
    await nextTick()
    expect(host.querySelector('.json-body')?.textContent).toContain('demo')
    host.querySelector<HTMLElement>('.detail-drawer-backdrop')!.click()
    await nextTick()
    expect(host.querySelector('.detail-drawer.open')).toBeNull()
    host.querySelector<HTMLElement>('.el-table__row td')!.click()
    await nextTick()
    expect(host.querySelector('.detail-drawer.open .drawer-resizer')).toBeTruthy()
  } finally {
    app.unmount()
    host.remove()
    vi.unstubAllGlobals()
  }
})
