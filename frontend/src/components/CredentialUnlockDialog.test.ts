// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive } from 'vue'
import CredentialUnlockDialog from './CredentialUnlockDialog.vue'

const cred = {
  status: reactive({ mode: 'keychain', unlocked: false, keychainLost: false, decryptFailed: false }),
  unlock: vi.fn(),
  loadStatus: vi.fn(),
}
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../stores/credentialStore', () => ({ useCredentialStore: () => cred }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({ QuitApp: vi.fn() }))
vi.mock('../services/quitGuard', () => ({ flushAIForExit: vi.fn() }))

it('offers retry without reset while the keychain is temporarily unavailable', async () => {
  const root = document.createElement('div')
  const done = vi.fn()
  const app = createApp(CredentialUnlockDialog, { visible: true, onDone: done })
  app.component('ElDialog', defineComponent({
    setup: (_, { slots }) => () => h('section', [slots.default?.(), slots.footer?.()]),
  }))
  app.component('ElButton', defineComponent({
    setup: (_, { slots }) => () => h('button', slots.default?.()),
  }))
  app.component('ElInput', defineComponent({ render: () => h('input') }))
  app.mount(root)
  try {
    expect(root.textContent).toContain('unlock.keychainUnavailable')
    expect(root.textContent).not.toContain('unlock.reset')
    expect(root.querySelector('input')).toBeNull()
    Array.from(root.querySelectorAll('button')).find(b => b.textContent === 'unlock.confirm')!.click()
    await nextTick()
    expect(cred.unlock).toHaveBeenCalledWith('')
    expect(done).toHaveBeenCalled()
  } finally {
    app.unmount()
  }
})
