// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import ElementPlus from 'element-plus'
import JumpChainEditDialog from './JumpChainEditDialog.vue'
import type { JumpChain } from '../types/session'

const save = vi.hoisted(() => vi.fn(async () => true))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../stores/connectionStore', () => ({ useConnectionStore: () => ({ jumpChains: [], saveJumpChains: save }) }))
vi.mock('../stores/identityStore', () => ({ useIdentityStore: () => ({ identities: [] }) }))
vi.mock('../services/webSftpBridge', () => ({ isWebServerMode: async () => false }))
vi.mock('./IdentityEditDialog.vue', () => ({ default: { render: () => null } }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({ GetDefaultSSHKeyPaths: async () => ['/home/a/key'] }))

it('moves and deletes hops without mixing credentials and hides stored private keys', async () => {
  const visible = ref(false)
  const chain: JumpChain = { id: 'jumpchain-example', name: 'Example', hops: [
    { id: 'a', name: '', type: 'ssh', host: 'entry', port: 8322, authType: 'password', user: 'a', password: 'abc' },
    { id: 'b', name: '', type: 'ssh', host: 'exit', port: 22, authType: 'keyText', user: 'b', keyContent: 'private' },
  ] }
  const app = createApp({ render: () => h(JumpChainEditDialog, { visible: visible.value, chain }) })
  app.use(ElementPlus).mount(document.createElement('div'))
  try {
    visible.value = true
    const rows = () => document.querySelectorAll<HTMLElement>('.hops > section')
    await vi.waitFor(() => expect(rows()).toHaveLength(2))
    const buttons = (i: number) => rows()[i].querySelectorAll<HTMLButtonElement>('header button')
    expect(buttons(0)[0].disabled).toBe(true)
    expect(buttons(1)[1].disabled).toBe(true)
    expect(rows()[0].querySelectorAll('header button svg')).toHaveLength(3)
    expect(rows()[1].querySelector('textarea')).toBeNull()
    buttons(1)[0].click()
    await nextTick()
    expect(rows()[0].querySelector('header')?.textContent).toContain('exit:22')
    expect(rows()[1].querySelector<HTMLInputElement>('input[type=password]')?.value).toBe('abc')
    expect(chain.hops[0].host).toBe('entry')
    buttons(0)[2].click()
    await nextTick()
    expect(rows()).toHaveLength(1)
    expect(buttons(0)[2].disabled).toBe(true)
    rows()[0].querySelector<HTMLInputElement>('input[value="key"]')!.click()
    await nextTick()
    rows()[0].querySelector<HTMLButtonElement>('button[aria-label="conn.useDefaultKey"]')!.click()
    await vi.waitFor(() => expect(rows()[0].querySelector<HTMLInputElement>('input[placeholder="conn.keyPathPlaceholder"]')?.value).toBe('/home/a/key'))
    expect(rows()[0].querySelector<HTMLInputElement>('input[type=password]')?.value).toBe('')
  } finally {
    app.unmount()
  }
})
