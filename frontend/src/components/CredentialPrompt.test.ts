// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive } from 'vue'
import CredentialPrompt from './CredentialPrompt.vue'
import type { CredentialResult } from './CredentialPrompt.vue'
import { vi } from 'vitest'

vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

let unmount: (() => void) | undefined
afterEach(() => { unmount?.(); unmount = undefined })

async function mount(required = true, allowSave = true) {
  const state = reactive({ visible: false, allowSave, busy: false })
  const results: (CredentialResult | null)[] = []
  const root = document.createElement('div')
  document.body.append(root)
  const app = createApp({
    render: () => h(CredentialPrompt, {
      ...state, title: 'Credentials', fields: ['user', 'password'],
      requiredFields: required ? ['user', 'password'] : undefined,
      initialUser: 'administrator',
      onResolve: (result: CredentialResult | null) => results.push(result),
    }),
  })
  app.component('ElDialog', defineComponent({
    setup: (_, { slots }) => () => h('section', [slots.default?.(), slots.footer?.()]),
  }))
  app.component('ElInput', defineComponent({
    inheritAttrs: false,
    props: ['modelValue', 'disabled'], emits: ['update:modelValue'],
    setup: (props, { emit, attrs }) => () => h('input', {
      ...attrs, value: props.modelValue, disabled: props.disabled,
      onInput: (event: Event) => emit('update:modelValue', (event.target as HTMLInputElement).value),
    }),
  }))
  app.component('ElButton', defineComponent({
    props: ['disabled', 'loading'],
    setup: (props, { slots }) => () => h('button', { disabled: props.disabled || props.loading }, slots.default?.()),
  }))
  app.mount(root)
  unmount = () => { app.unmount(); root.remove() }
  state.visible = true
  await nextTick()
  return { root, state, results }
}

describe('CredentialPrompt', () => {
  it('keeps NLA Connect and Save & Connect disabled until a password is entered, including Enter-key submission', async () => {
    const { root, results } = await mount()
    const inputs = root.querySelectorAll('input')
    const buttons = root.querySelectorAll('button')
    expect(inputs[0].value).toBe('administrator')
    expect(buttons[1].disabled).toBe(true)
    expect(buttons[2].disabled).toBe(true)
    inputs[1].dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter' }))
    expect(results).toEqual([])
    inputs[1].value = 'temporary password'
    inputs[1].dispatchEvent(new Event('input'))
    await nextTick()
    expect(buttons[2].disabled).toBe(false)
    buttons[2].click()
    expect(results).toEqual([{ action: 'connect', user: 'administrator', password: 'temporary password' }])
  })

  it('can hide Save & Connect for identities and unsaved profiles, and supports cancellation', async () => {
    const { root, results } = await mount(true, false)
    const buttons = root.querySelectorAll('button')
    expect(buttons).toHaveLength(2)
    expect(root.textContent).not.toContain('conn.saveConnect')
    buttons[0].click()
    expect(results).toEqual([null])
  })

  it('preserves optional-password behavior for existing non-RDP callers', async () => {
    const { root, results } = await mount(false)
    const buttons = root.querySelectorAll('button')
    expect(buttons[2].disabled).toBe(false)
    buttons[2].click()
    expect(results).toEqual([{ action: 'connect', user: 'administrator', password: '' }])
  })

  it('blocks repeated submissions while credentials are being saved', async () => {
    const { root, state, results } = await mount(false)
    state.busy = true
    await nextTick()
    expect(root.querySelector('input')!.disabled).toBe(true)
    expect(root.querySelectorAll('button')[2].disabled).toBe(true)
    root.querySelectorAll('input')[1].dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter' }))
    expect(results).toEqual([])
  })
})
