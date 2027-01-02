// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick } from 'vue'
import GroupPingDialog from './GroupPingDialog.vue'

// jsdom has no layout. Supply dimensions but render the real virtual table.
vi.mock('element-plus', async importOriginal => {
  const ep = await importOriginal<typeof import('element-plus')>()
  const { defineComponent } = await import('vue')
  return {
    ...ep,
    ElAutoResizer: defineComponent({
      setup: (_, { slots }) => () => slots.default?.({ width: 800, height: 320 }),
    }),
  }
})

const ping = vi.fn()
const localRanges = vi.fn()
const save = vi.fn()
vi.mock('./saveScanCsv', () => ({ saveScanCsv: (...args: unknown[]) => save(...args) }))
vi.mock('../../stores/connectionStore', () => ({ useConnectionStore: () => ({
  connections: [{ type: 'ssh', id: 'sid', name: 'demo', user: 'test', host: 'host' }],
}) }))
vi.mock('../../composables/useRemoteCaptureCredentials', () => ({ useRemoteCaptureCredentials: () => ({
  resolveRemoteCaptureCredentials: async () => ({ user: 'test', password: '' }),
  invalidRemoteCaptureCredentials: vi.fn(),
}) }))
vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  LocalPingRanges: () => localRanges(),
  Ping: (...args: unknown[]) => ping(...args),
}))
vi.mock('../../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
const writeClipboard = vi.fn().mockResolvedValue(true)
vi.mock('../../services/message', () => ({ msg: { success: vi.fn() } }))
vi.mock('../../composables/useClipboardWrite', () => ({ writeClipboard: (value: string) => writeClipboard(value) }))

function mountDialog() {
  const root = document.createElement('div')
  const app = createApp(GroupPingDialog)
  app.directive('loading', {})
  for (const name of ['ElDialog', 'ElTag', 'ElButton', 'ElOption', 'ElRadioButton']) {
    app.component(name, defineComponent({
      setup: (_, { slots }) => () => h(name === 'ElButton' ? 'button' : name === 'ElOption' ? 'option' : 'div', slots.default?.()),
    }))
  }
  app.component('ElRadioGroup', defineComponent({
    emits: ['update:modelValue'],
    setup: (_, { emit }) => () => h('a', { onClick: () => emit('update:modelValue', 'table') }),
  }))
  app.component('ElInputNumber', defineComponent({
    props: ['modelValue'],
    emits: ['update:modelValue'],
    setup: (props, { emit }) => () => h('input', {
      type: 'number', value: props.modelValue,
      onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLInputElement).valueAsNumber),
    }),
  }))
  app.component('ElSelect', defineComponent({
    emits: ['update:modelValue'],
    setup: (_, { emit, slots }) => () => h('select', {
      onChange: (e: Event) => emit('update:modelValue', (e.target as HTMLSelectElement).value),
    }, slots.default?.()),
  }))
  const inputStub = defineComponent({
    emits: ['update:modelValue'],
    setup: (_, { emit }) => () => h('input', {
      onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLInputElement).value),
    }),
  })
  app.component('ElAutocomplete', inputStub)
  app.component('ElInput', inputStub)
  app.mount(root)
  return { root, app }
}

it('discards stale batches after stop and respects subnet bounds on restart', async () => {
  let finish!: (result: object[]) => void
  const cancel = vi.fn()
  ping.mockReturnValueOnce(Object.assign(new Promise<object[]>(resolve => { finish = resolve }), { cancel }))
    .mockResolvedValueOnce(Array(32).fill({ state: 'reply', latencyMs: 5 }))
    .mockResolvedValueOnce([{ state: 'error' }, { state: 'silent' }])
  localRanges.mockResolvedValueOnce([{ base: '192.168.1', first: 129, last: 162 }])
  const { root, app } = mountDialog()
  try {
    const click = () => root.querySelector<HTMLButtonElement>('.scan-controls button')!.click()
    await vi.waitFor(() => expect(root.querySelectorAll('button.pending')).toHaveLength(34))
    const cells = root.querySelectorAll<HTMLButtonElement>('.grid button')
    // .134 and .135 end one row, then .136 starts the next.
    expect(Array.from(cells).slice(5, 8).map(cell => cell.style.gridColumnStart)).toEqual(['14', '15', '1'])
    click()
    await nextTick()
    click()
    await nextTick()
    click()
    await vi.waitFor(() => expect(root.querySelectorAll('button.reply')).toHaveLength(32))
    expect(cancel).toHaveBeenCalledOnce()
    finish(Array(32).fill({ state: 'error' }))
    await Promise.resolve()
    await nextTick()
    expect(ping.mock.calls).toEqual([
      ['local', '192.168.1', 129, 160, '', ''], ['local', '192.168.1', 129, 160, '', ''], ['local', '192.168.1', 161, 162, '', ''],
    ])
    expect(root.querySelectorAll('button.error')).toHaveLength(1)
    expect(root.querySelector<HTMLButtonElement>('button.silent')?.title).toContain('192.168.1.162')
    const input = root.querySelector('input')!
    input.value = '192.168.999'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(root.querySelector('.grid button')).toBeNull()
    input.value = '192.168.2.0/24'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(root.querySelector<HTMLButtonElement>('button.pending')?.title).toContain('192.168.2.129')
  } finally {
    app.unmount()
  }
})

it('accepts a routed private prefix without a local interface and runs SSH ranges', async () => {
  localRanges.mockResolvedValueOnce([])
  ping.mockReset().mockResolvedValue(Array(32).fill({ state: 'reply', latencyMs: 5 }))
  const { root, app } = mountDialog()
  const enter = async (value: string) => {
    const input = root.querySelector('input')!
    input.value = value
    input.dispatchEvent(new Event('input'))
    await nextTick()
  }
  try {
    await nextTick()
    await enter('172.22.1')
    root.querySelector<HTMLButtonElement>('.scan-controls button')!.click()
    expect(ping).toHaveBeenCalledWith('local', '172.22.1', 1, 32, '', '')
    await vi.waitFor(() => expect(ping).toHaveBeenCalledTimes(8))
    const select = root.querySelector('select')!
    select.value = 'sid'
    select.dispatchEvent(new Event('change'))
    await nextTick()
    expect(root.querySelector<HTMLButtonElement>('button.pending')?.title).toContain('172.22.1.1')
    ping.mockImplementation((_id: string, _base: string, from: number, to: number) =>
      Promise.resolve(Array.from({ length: to - from + 1 }, () => ({
        state: 'reply', latencyMs: from === 1 ? 76 : 5,
      }))))
    root.querySelector<HTMLButtonElement>('.scan-controls button')!.click()
    await vi.waitFor(() => expect(root.querySelector<HTMLButtonElement>('button.reply')?.title).toContain('76 ms'))
    await vi.waitFor(() => expect(ping).toHaveBeenCalledTimes(16))
    expect(ping).toHaveBeenNthCalledWith(9, 'sid', '172.22.1', 1, 32, 'test', '')
    expect(ping).toHaveBeenLastCalledWith('sid', '172.22.1', 225, 254, 'test', '')
    root.querySelector('a')!.click()
    await nextTick()
    expect(root.querySelector('.ping-table')?.textContent).toContain('172.22.1.1')
    root.querySelectorAll<HTMLButtonElement>('.scan-controls button')[1].click()
    expect(save.mock.calls[save.mock.calls.length - 1][1]).toContain('"172.22.1.1","","groupPing.reply","76"')
    select.value = 'local'
    select.dispatchEvent(new Event('change'))
    await nextTick()
    expect(root.querySelector('.ping-table')?.textContent).toContain('172.22.1.2')
    expect(root.querySelectorAll('.el-table-v2__row').length).toBeLessThan(30)
  } finally {
    app.unmount()
  }
})

it('shows RTT boundaries, switches views and exports the same results', async () => {
  localRanges.mockResolvedValueOnce([{ base: '172.22.1', first: 1, last: 5 }])
  ping.mockResolvedValueOnce([
    { state: 'reply', latencyMs: 0, mac: '00:11:22:33:44:55' },
    ...[100, 200, 201].map(latencyMs => ({ state: 'reply', latencyMs })),
    { state: 'silent' },
  ])
  const { root, app } = mountDialog()
  try {
    await vi.waitFor(() => expect(root.querySelectorAll('button.pending')).toHaveLength(5))
    root.querySelector<HTMLButtonElement>('.scan-controls button')!.click()
    await vi.waitFor(() => expect(root.querySelectorAll('button.warn')).toHaveLength(2))
    expect(root.querySelector<HTMLButtonElement>('button.reply')?.title).toContain('<1 ms')
    expect(root.querySelector<HTMLButtonElement>('button.slow')?.title).toContain('201 ms')
    expect(root.querySelector('.legend')?.textContent).toContain('100–200 ms')
    root.querySelector('a')!.click()
    await nextTick()
    expect(root.querySelector('.ping-table')?.textContent).toContain('172.22.1.4')
    const mac = Array.from(root.querySelectorAll<HTMLElement>('.ping-table [role="button"]')).filter(e => e.textContent?.includes(':'))
    expect(mac).toHaveLength(1)
    mac[0].click()
    expect(writeClipboard).toHaveBeenCalledWith('00:11:22:33:44:55')
    root.querySelectorAll<HTMLButtonElement>('.scan-controls button')[1].click()
    const csv = save.mock.calls[save.mock.calls.length - 1][1]
    expect(csv).toContain('"172.22.1.4","","groupPing.reply","201"')
    expect(csv).toContain('"172.22.1.5","","groupPing.silent",""')
  } finally {
    app.unmount()
  }
})

it('cancels the active SSH call and ignores its late response', async () => {
  localRanges.mockResolvedValueOnce([{ base: '172.22.1', first: 1, last: 5 }])
  const cancel = vi.fn()
  let finish!: (value: object[]) => void
  ping.mockReset().mockReturnValueOnce(Object.assign(new Promise<object[]>(resolve => { finish = resolve }), { cancel }))
  const { root, app } = mountDialog()
  try {
    const select = root.querySelector('select')!
    select.value = 'sid'
    select.dispatchEvent(new Event('change'))
    await vi.waitFor(() => expect(root.querySelector('button.pending')).not.toBeNull())
    const action = () => root.querySelector<HTMLButtonElement>('.scan-controls button')!
    action().click()
    await vi.waitFor(() => expect(ping).toHaveBeenCalledOnce())
    expect(action().querySelector('.ping-spinner')).not.toBeNull()
    expect(action().textContent?.trim()).toBe('netscan.common.stop')
    action().click()
    expect(cancel).toHaveBeenCalledOnce()
    finish([{ state: 'reply', latencyMs: 15 }])
    await nextTick()
    await nextTick()
    expect(action().textContent).toBe('Ping')
    expect(root.querySelector('button.reply')).toBeNull()
  } finally {
    app.unmount()
  }
})

it('validates and persists thresholds, then recolors without another ping', async () => {
  localStorage.removeItem('groupPing.thresholds')
  localRanges.mockResolvedValue([{ base: '172.22.1', first: 1, last: 1 }])
  ping.mockReset().mockResolvedValueOnce([{ state: 'reply', latencyMs: 80 }])
  let dialog = mountDialog()
  const button = (key: string) => Array.from(dialog.root.querySelectorAll('button'))
    .find(b => b.textContent?.trim() === key)!
  try {
    await vi.waitFor(() => expect(dialog.root.querySelector('button.pending')).not.toBeNull())
    button('Ping').click()
    await vi.waitFor(() => expect(dialog.root.querySelector('button.reply')).not.toBeNull())
    button('groupPing.thresholds').click()
    await nextTick()
    const fields = dialog.root.querySelectorAll<HTMLInputElement>('.thresholds input')
    fields[0].value = '200'
    fields[0].dispatchEvent(new Event('input'))
    await nextTick()
    expect(button('common.save').disabled).toBe(true)
    fields[0].value = '60'
    fields[0].dispatchEvent(new Event('input'))
    await nextTick()
    button('common.save').click()
    await nextTick()
    expect(dialog.root.querySelector('button.warn')).not.toBeNull()
    expect(ping).toHaveBeenCalledOnce()
    dialog.app.unmount()
    dialog = mountDialog()
    expect(dialog.root.querySelector('.legend')?.textContent).toContain('60–200 ms')
    button('groupPing.thresholds').click()
    await nextTick()
    button('settings.highlightColorsReset').click()
    await nextTick()
    button('common.save').click()
    await nextTick()
    expect(dialog.root.querySelector('.legend')?.textContent).toContain('100–200 ms')
  } finally {
    dialog.app.unmount()
    localStorage.removeItem('groupPing.thresholds')
  }
})
