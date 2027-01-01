// @vitest-environment jsdom
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { applyBackspaceKey } from '../utils/terminalOptions'
import SerialFields from './SerialFields.vue'
import SerialStatus from './SerialStatus.vue'
import type { ConnectionConfig } from '../types/session'

const api = vi.hoisted(() => ({ SerialConfigure: vi.fn(), SerialBreak: vi.fn() }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => api)
const store = vi.hoisted(() => ({ connections: [{ id: 'profile', type: 'serial' }], update: vi.fn() }))
vi.mock('../stores/connectionStore', () => ({ useConnectionStore: () => store }))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../services/message', () => ({ msg: { error: vi.fn() } }))

describe('serial terminal', () => {
  it('separates basic connection fields from advanced protocol parameters', async () => {
    const section = ref<'basic' | 'protocol'>('basic')
    const root = document.createElement('div')
    const app = createApp({ render: () => h(SerialFields, { form: {}, section: section.value }) })
    app.component('ElFormItem', defineComponent({
      props: { label: String },
      setup(props) { return () => h('span', props.label) },
    }))
    app.mount(root)
    try {
      const labels = () => Array.from(root.querySelectorAll('span'), node => node.textContent)
      expect(labels()).toEqual(['serial.baudRate', 'serial.dataBits', 'serial.stopBits', 'serial.parity'])
      section.value = 'protocol'
      await nextTick()
      expect(labels()).toEqual(['serial.flow', 'DTR', 'RTS'])
    } finally {
      app.unmount()
    }
  })

  it('maps physical backspace according to the saved profile', () => {
    expect(applyBackspaceKey('\x7f', undefined, 'serial')).toBe('\x7f')
    expect(applyBackspaceKey('\x7f', 'bs', 'serial')).toBe('\x08')
    expect(applyBackspaceKey('\x7f', 'vt220', 'serial')).toBe('\x1b[3~')
  })

  it.each(['temporary', 'apply', 'save', 'failed'] as const)('handles %s serial settings', async (action) => {
    vi.clearAllMocks()
    store.update.mockResolvedValue(true)
    const saved = vi.fn()
    if (action === 'failed') api.SerialConfigure.mockRejectedValueOnce(new Error('unsupported baud rate'))
    const config = { id: action === 'temporary' ? '' : 'profile', type: 'serial', serialPort: 'COM5', serialBaudRate: 9600, serialFlowControl: 'rtscts' } as ConnectionConfig
    const root = document.createElement('div')
    const status = ref<InstanceType<typeof SerialStatus>>()
    const app = createApp({ render: () => h(SerialStatus, { ref: status, sessionId: 's', config, connected: true, onSaved: saved }) })
    const slot = defineComponent({ setup(_, { slots }) { return () => h('div', [slots.default?.(), slots.footer?.()]) } })
    for (const tag of ['ElDialog','ElForm','ElFormItem','ElButton']) app.component(tag, slot)
    app.component('ElSelect', defineComponent({
      props: ['modelValue', 'disabled'],
      emits: ['update:modelValue'],
      setup(props, { emit }) {
        return () => h('button', { disabled: props.disabled, onClick: () => emit('update:modelValue', '57600') }, String(props.modelValue))
      },
    }))
    app.mount(root)
    try {
      const bar = root.querySelector('.serial-status') as HTMLElement
      expect(bar.textContent).toContain('9600 8N1')
      expect(bar.textContent).toContain('RTS/CTS')
      bar.click()
      await nextTick()
      expect(root.querySelector('button:disabled')).not.toBeNull()
      const buttons = Array.from(root.querySelectorAll('button'))
      buttons.find(b => b.textContent === '9600')!.click()
      await nextTick()
      const button = (key: string) => Array.from(root.querySelectorAll('div')).find(d => d.textContent === key)
      expect(!!button('serial.saveProfile')).toBe(action !== 'temporary')
      const save = action === 'save' || action === 'failed'
      button(save ? 'serial.saveProfile' : 'serial.apply')!.click()
      await Promise.resolve()
      await Promise.resolve()
      await nextTick()
      expect(api.SerialConfigure).toHaveBeenCalledWith('s', expect.objectContaining({ serialBaudRate: 57600 }))
      expect(bar.textContent).toContain(action === 'failed' ? '9600' : '57600')
      if (action === 'save') {
        expect(store.update).toHaveBeenCalledWith('profile', expect.objectContaining({ serialBaudRate: 57600 }))
        expect(store.update.mock.calls[0][1]).not.toHaveProperty('serialPort')
        expect(saved).toHaveBeenCalledOnce()
      } else {
        expect(store.update).not.toHaveBeenCalled()
        expect(saved).not.toHaveBeenCalled()
      }
      expect(config.serialBaudRate).toBe(9600)
      await status.value!.sendBreak()
      expect(api.SerialBreak).toHaveBeenCalledWith('s')
    } finally {
      app.unmount()
    }
  })
})
