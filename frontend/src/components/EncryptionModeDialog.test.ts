// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive } from 'vue'

const setup = vi.fn()
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({ QuitApp: vi.fn() }))
vi.mock('../stores/credentialStore', () => ({ useCredentialStore: () => ({ setup }) }))
vi.mock('../utils/platform', () => ({ isMobilePlatform: () => false }))
// Server mode offers only master-password setup, so the password fields show
// without driving the mode picker.
vi.mock('../services/webSftpBridge', () => ({ isWebServerMode: () => Promise.resolve(serverMode) }))
vi.mock('../services/quitGuard', () => ({ flushAIForExit: vi.fn(async () => true) }))

import EncryptionModeDialog from './EncryptionModeDialog.vue'

let unmount: (() => void) | undefined
afterEach(() => { unmount?.(); unmount = undefined; setup.mockReset() })

const passthrough = (tag: string) => defineComponent({
  setup: (_, { slots }) => () => h(tag, [slots.default?.(), slots.footer?.()]),
})

let serverMode = true
async function mount(server = true) {
  serverMode = server
  const state = reactive({ visible: false, existingSecrets: 0 })
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp({ render: () => h(EncryptionModeDialog, state) })
  app.component('ElDialog', passthrough('section'))
  app.component('ElForm', passthrough('form'))
  app.component('ElFormItem', passthrough('div'))
  app.component('ElSelect', passthrough('div'))
  app.component('ElOption', passthrough('div'))
  app.component('ElInput', defineComponent({
    inheritAttrs: false,
    props: ['modelValue'], emits: ['update:modelValue'],
    setup: (props, { emit }) => () => h('input', {
      value: props.modelValue,
      onInput: (event: Event) => emit('update:modelValue', (event.target as HTMLInputElement).value),
    }),
  }))
  app.component('ElButton', defineComponent({
    props: ['loading'],
    setup: (_, { slots, attrs }) => () => h('button', { onClick: attrs.onClick }, slots.default?.()),
  }))
  app.mount(root)
  unmount = () => { app.unmount(); root.remove() }
  await Promise.resolve() // let isWebServerMode() resolve
  state.visible = true
  await nextTick()
  return root
}

async function type(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input'))
  await nextTick()
}

describe('EncryptionModeDialog', () => {
  it('clears "passwords do not match" once the user edits the fields', async () => {
    const root = await mount()
    const [pw, pw2] = Array.from(root.querySelectorAll('input'))
    const confirm = root.querySelectorAll('button')[1]

    await type(pw, 'secret-1')
    await type(pw2, 'secret-2')
    confirm.click()
    await nextTick()
    expect(root.querySelector('.form-error')?.textContent).toBe('encrypt.mismatch')
    expect(setup).not.toHaveBeenCalled()

    await type(pw2, 'secret-1')
    expect(root.querySelector('.form-error')).toBeNull()
  })
})

it('offers password setup after desktop keychain setup fails', async () => {
  setup.mockRejectedValueOnce(new Error('unavailable'))
  const root = await mount(false)
  const confirm = () => Array.from(root.querySelectorAll('button')).find(b => b.textContent === 'common.confirm')!.click()
  confirm()
  await Promise.resolve()
  await nextTick()
  expect(root.querySelector('.form-error')?.textContent).toBe('unavailable')
  root.querySelector<HTMLButtonElement>('button[link]')!.click()
  await nextTick()
  expect(root.querySelector('.form-error')).toBeNull()
  const inputs = root.querySelectorAll('input')
  await type(inputs[0], 'password')
  await type(inputs[1], 'password')
  confirm()
  expect(setup).toHaveBeenLastCalledWith('master-password', 'password')
})
