import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick, watch, type WatchStopHandle } from 'vue'

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  DisableSessionOutputLog: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
}))

import { usePanelStore } from './panelStore'

const watchers: WatchStopHandle[] = []

beforeEach(() => {
  setActivePinia(createPinia())
  usePanelStore().proxyAddrs.clear()
  usePanelStore().transferTasks.clear()
})

afterEach(() => {
  watchers.splice(0).forEach(stop => stop())
})

describe('remote desktop proxy readiness', () => {
  it('starts a waiting RDP client when the proxy address arrives after mount', async () => {
    const store = usePanelStore()
    const startClient = vi.fn()
    watchers.push(watch(() => store.getProxyAddr('rdp-panel'), address => {
      if (address) startClient(address)
    }, { immediate: true }))
    await nextTick()
    expect(startClient).not.toHaveBeenCalled()

    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:41000/rdp-token')
    await nextTick()
    expect(startClient).toHaveBeenCalledExactlyOnceWith('ws://127.0.0.1:41000/rdp-token')
  })

  it('updates only the owning panel when a proxy is replaced or removed', async () => {
    const store = usePanelStore()
    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:41000/old-token')
    const changed = vi.fn()
    watchers.push(watch(() => store.getProxyAddr('rdp-panel'), changed))

    store.setProxyAddr('other-panel', 'ws://127.0.0.1:42000/other-token')
    await nextTick()
    expect(changed).not.toHaveBeenCalled()

    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:43000/new-token')
    await nextTick()
    expect(changed).toHaveBeenCalledTimes(1)
    expect(changed.mock.calls[0]?.[0]).toBe('ws://127.0.0.1:43000/new-token')

    store.removeProxyAddr('rdp-panel')
    await nextTick()
    expect(changed).toHaveBeenCalledTimes(2)
    expect(changed.mock.calls[1]?.[0]).toBeUndefined()
  })
})
describe('transfer task list lifecycle', () => {
  it('peekTransferTasks does not create entries for missing or empty keys', () => {
    const store = usePanelStore()
    expect(store.peekTransferTasks('missing-panel')).toEqual([])
    expect(store.peekTransferTasks('')).toEqual([])
    expect(store.transferTasks.size).toBe(0)

    // Read-only accessor still sees lists created by transfer routing.
    store.getTransferTasks('missing-panel').push({ id: 't1' } as any)
    expect(store.peekTransferTasks('missing-panel').map(t => t.id)).toEqual(['t1'])
  })

  it('getTransferTasks ignores an empty key', () => {
    const store = usePanelStore()
    expect(store.getTransferTasks('')).toEqual([])
    expect(store.transferTasks.size).toBe(0)
  })

  it('removeTransferTasks drops the panel and its companion sftp list', () => {
    const store = usePanelStore()
    store.getTransferTasks('panel-1')
    store.getTransferTasks('panel-1__sftp')
    store.getTransferTasks('panel-2')

    store.removeTransferTasks('panel-1')
    expect(store.transferTasks.has('panel-1')).toBe(false)
    expect(store.transferTasks.has('panel-1__sftp')).toBe(false)
    expect(store.transferTasks.has('panel-2')).toBe(true)

    // Removing by the companion key is a no-op for an empty key and does not
    // throw for missing entries.
    store.removeTransferTasks('')
    expect(store.transferTasks.has('panel-2')).toBe(true)
  })
})
