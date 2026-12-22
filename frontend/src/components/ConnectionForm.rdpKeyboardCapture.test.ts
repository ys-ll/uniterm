// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import type { ConnectionConfig } from '../types/session'

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  GetPlatform: vi.fn(async () => 'linux'),
  JdbcGetPlugins: vi.fn(async () => []),
  OpenFileDialog: vi.fn(async () => ''),
  OpenFileDialogFiltered: vi.fn(async () => []),
  OpenPrivateKeyFile: vi.fn(async () => ''),
  OpenKubeconfigFile: vi.fn(async () => ''),
  ListSerialPorts: vi.fn(async () => []),
  TestConnection: vi.fn(async () => ''),
  GetDefaultSSHKeyPaths: vi.fn(async () => []),
}))

vi.mock('element-plus', async () => {
  const { defineComponent, h } = await import('vue')
  const ElInput = defineComponent({
    name: 'ElInput',
    props: { modelValue: [String, Number], placeholder: String },
    emits: ['update:modelValue'],
    setup(props) {
      return () => h('input', {
        class: 'test-input',
        placeholder: props.placeholder,
        value: String(props.modelValue ?? ''),
      })
    },
  })
  return { ElInput }
})

vi.mock('../i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('../services/message', () => ({
  msg: { error: vi.fn(), success: vi.fn(), warning: vi.fn(), info: vi.fn() },
}))

vi.mock('../services/k8sClient', () => ({
  listContexts: vi.fn(async () => []),
}))

vi.mock('../services/webSftpBridge', () => ({
  isWebServerMode: vi.fn(async () => false),
  pickBrowserFiles: vi.fn(),
  pickAndStageLocalFileInBrowser: vi.fn(),
  readBrowserFileAsText: vi.fn(),
}))

const stores = vi.hoisted(() => ({
  connectionStore: {
    connections: [],
    groupedConnections: { roots: [] },
    update: vi.fn(async () => {}),
    addGroup: vi.fn(async () => ({})),
  },
  settingsStore: {
    activeCategory: '',
    availableShells: [],
  },
  tabStore: {
    tabs: [],
    setActiveTab: vi.fn(),
    createTab: vi.fn(() => ({ id: 'tab-1' })),
  },
  panelStore: {
    createPanel: vi.fn(() => ({ id: 'panel-1' })),
    updateTitle: vi.fn(),
    movePanelToTab: vi.fn(),
  },
  identityStore: {
    load: vi.fn(async () => {}),
    identities: [],
  },
  proxyStore: {
    load: vi.fn(async () => {}),
    proxies: [],
  },
}))

vi.mock('../stores/connectionStore', () => ({ useConnectionStore: () => stores.connectionStore }))
vi.mock('../stores/settingsStore', () => ({ useSettingsStore: () => stores.settingsStore }))
vi.mock('../stores/tabStore', () => ({ useTabStore: () => stores.tabStore }))
vi.mock('../stores/panelStore', () => ({ usePanelStore: () => stores.panelStore }))
vi.mock('../stores/identityStore', () => ({ useIdentityStore: () => stores.identityStore }))
vi.mock('../stores/proxyStore', () => ({ useProxyStore: () => stores.proxyStore }))

vi.mock('./SyntaxEditor.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ name: 'SyntaxEditor', setup: (_, { slots }) => () => h('div', slots.default?.()) }) }
})
vi.mock('./IdentityEditDialog.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ name: 'IdentityEditDialog', setup: (_, { slots }) => () => h('div', slots.default?.()) }) }
})
vi.mock('./ProxyEditDialog.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ name: 'ProxyEditDialog', setup: (_, { slots }) => () => h('div', slots.default?.()) }) }
})
vi.mock('./SSHAlgorithmsDialog.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ name: 'SSHAlgorithmsDialog', setup: (_, { slots }) => () => h('div', slots.default?.()) }) }
})
vi.mock('./TotpCodePanel.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return { default: defineComponent({ name: 'TotpCodePanel', setup: (_, { slots }) => () => h('div', slots.default?.()) }) }
})

import ConnectionForm from './ConnectionForm.vue'

const slotStub = defineComponent({
  name: 'SlotStub',
  setup(_, { slots, attrs }) {
    return () => h('div', attrs, slots.default?.())
  },
})

const formItemStub = defineComponent({
  name: 'ElFormItem',
  props: { label: String },
  setup(props, { slots }) {
    return () => h('div', { class: 'test-form-item', 'data-label': props.label }, slots.default?.())
  },
})

const switchStub = defineComponent({
  name: 'ElSwitch',
  props: { modelValue: { type: Boolean, default: false } },
  emits: ['update:modelValue'],
  setup(props) {
    return () => h('input', {
      class: 'test-switch',
      type: 'checkbox',
      checked: props.modelValue,
      'data-checked': String(props.modelValue),
    })
  },
})

let cleanup: (() => void) | undefined

function baseEditConfig(overrides: Partial<ConnectionConfig> = {}): ConnectionConfig {
  return {
    id: 'conn-rdp-1',
    name: 'rdp-host',
    type: 'rdp',
    host: '20.20.23.91',
    port: 3389,
    user: 'Administrator',
    authType: 'password',
    password: 'secret',
    ...overrides,
  }
}

async function flush(rounds = 20) {
  for (let i = 0; i < rounds; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

function mountForm(editConfig: ConnectionConfig) {
  const configRef = ref<ConnectionConfig>(editConfig)
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp({
    render: () => h(ConnectionForm, { modelValue: true, editConfig: configRef.value }),
  })
  app.component('ElDialog', slotStub)
  app.component('ElForm', slotStub)
  app.component('ElFormItem', formItemStub)
  app.component('ElInput', slotStub)
  app.component('ElInputNumber', slotStub)
  app.component('ElSwitch', switchStub)
  app.component('ElSelect', slotStub)
  app.component('ElOption', slotStub)
  app.component('ElRadioGroup', slotStub)
  app.component('ElRadioButton', slotStub)
  app.component('ElCheckbox', slotStub)
  app.component('ElTooltip', slotStub)
  app.component('ElTreeSelect', slotStub)
  app.component('ElButton', slotStub)
  app.component('ElIcon', slotStub)
  app.component('ElAutocomplete', slotStub)
  app.mount(root)
  const advancedToggle = root.querySelector('.advanced-toggle') as HTMLElement | null
  expect(advancedToggle, 'advanced toggle should render for an RDP config').not.toBeNull()
  advancedToggle!.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  return { root, configRef }
}

function captureSwitchChecked(root: HTMLElement): string | null {
  const item = root.querySelector('[data-label="conn.rdpKeyboardCapture"]')
  expect(item, 'rdpKeyboardCapture form item should render').not.toBeNull()
  const toggle = item!.querySelector('.test-switch') as HTMLInputElement | null
  expect(toggle, 'rdpKeyboardCapture switch should render').not.toBeNull()
  return toggle!.getAttribute('data-checked')
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
})

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  vi.unstubAllGlobals()
})

describe('ConnectionForm rdpKeyboardCapture option', () => {
  it('hydrates an omitted rdpKeyboardCapture field to true and renders the localized label/description', async () => {
    const { root } = mountForm(baseEditConfig())
    await flush()
    expect(captureSwitchChecked(root)).toBe('true')
    const item = root.querySelector('[data-label="conn.rdpKeyboardCapture"]') as HTMLElement
    expect(item.textContent).toContain('conn.rdpKeyboardCaptureDesc')
  })

  it('hydrates an explicit false value as false and an explicit true value as true', async () => {
    const { root, configRef } = mountForm(baseEditConfig({ rdpKeyboardCapture: false }))
    await flush()
    expect(captureSwitchChecked(root)).toBe('false')

    configRef.value = baseEditConfig({ rdpKeyboardCapture: true })
    await flush()
    expect(captureSwitchChecked(root)).toBe('true')

    // An older config without the field returns to the default on instead of
    // keeping the previous edited value.
    configRef.value = baseEditConfig({ rdpKeyboardCapture: false })
    await flush()
    expect(captureSwitchChecked(root)).toBe('false')
    configRef.value = baseEditConfig()
    await flush()
    expect(captureSwitchChecked(root)).toBe('true')
  })
})
