import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

// sessionStore (imported by containerStore) calls EventsOn at module load; stub it.
vi.mock('@wailsio/runtime', async (importOriginal) => ({
  ...(await importOriginal()),
  Events: { On: vi.fn(() => () => {}), Off: vi.fn() },
}))

vi.mock('../services/containerClient', () => ({
  connect: vi.fn().mockResolvedValue(undefined),
  capabilities: vi.fn().mockResolvedValue({ namespaces: false }),
  resources: vi.fn().mockResolvedValue([]),
  disconnect: vi.fn(),
  list: vi.fn().mockResolvedValue([
    { id: 'a1', name: 'web', image: 'nginx', state: 'running', status: 'Up', ports: '', createdAt: '' },
  ]),
  inspect: vi.fn(),
  action: vi.fn().mockResolvedValue(undefined),
  rename: vi.fn(),
  stats: vi.fn().mockResolvedValue([]),
  images: vi.fn().mockResolvedValue([]),
  removeImage: vi.fn(),
  create: vi.fn(),
  namespaces: vi.fn().mockResolvedValue([]),
  setNamespace: vi.fn().mockResolvedValue(undefined),
  startLogs: vi.fn(),
  startPull: vi.fn(),
}))

import { useContainerStore } from './containerStore'
import * as client from '../services/containerClient'

const tab = { type: 'container' as const, id: 'tab1', panelId: 'p1', name: 'c', connectionId: 'conn1', runtime: 'docker' as const }

describe('containerStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  afterEach(() => {
    // 清掉 open 启动的轮询定时器
    const store = useContainerStore()
    Object.keys(store.sessions).forEach(id => store.close(id))
  })

  it('open connects and loads containers', async () => {
    const store = useContainerStore()
    await store.open(tab)
    expect(client.connect).toHaveBeenCalledWith('conn1', undefined)
    const s = store.sessions['tab1']
    expect(s.containers).toHaveLength(1)
    expect(s.containers[0].name).toBe('web')
    expect(s.error).toBe('')
  })

  it('open surfaces connect error', async () => {
    vi.mocked(client.connect).mockRejectedValueOnce(new Error('docker not found'))
    const store = useContainerStore()
    await store.open(tab)
    expect(store.sessions['tab1'].error).toContain('docker not found')
  })

  it('open with cancelled credentials shows error without connecting', async () => {
    const store = useContainerStore()
    await store.open(tab, { error: 'cancelled' })
    expect(client.connect).not.toHaveBeenCalled()
    expect(store.sessions['tab1'].error).toBe('cancelled')
    expect(store.sessions['tab1'].loading).toBe(false)
  })

  it('action calls client and refreshes', async () => {
    const store = useContainerStore()
    await store.open(tab)
    await store.action('tab1', 'a1', 'stop')
    expect(client.action).toHaveBeenCalledWith('conn1', 'a1', 'stop')
    expect(client.list).toHaveBeenCalledTimes(2)
  })

  it('shares concurrent reads and keeps the previous list on refresh failure', async () => {
    const store = useContainerStore()
    await store.open(tab)
    await Promise.all([store.loadImages(tab.id), store.loadImages(tab.id)])
    expect(client.images).toHaveBeenCalledTimes(1)
    vi.mocked(client.list).mockRejectedValueOnce(new Error('offline'))
    await store.refresh(tab.id)
    const s = store.sessions[tab.id]
    expect(s.error).toBe('')
    expect(s.errors.containers).toBe('offline')
    expect(s.containers[0].name).toBe('web')
    expect(s.pending.containers).toBe(false)
    await store.refresh(tab.id)
    expect(s.errors.containers).toBeUndefined()
  })

  it('does not switch namespace after failure or apply stale responses', async () => {
    const store = useContainerStore()
    await store.open({ ...tab, runtime: 'nerdctl' })
    const s = store.sessions[tab.id]
    vi.mocked(client.setNamespace).mockRejectedValueOnce(new Error('invalid namespace'))
    await expect(store.setNamespace(tab.id, 'missing')).rejects.toThrow('invalid namespace')
    expect(s.namespace).toBe('default')
    expect(s.switching).toBe(false)
    let resolve!: (value: Awaited<ReturnType<typeof client.list>>) => void
    vi.mocked(client.list).mockReturnValueOnce(new Promise(done => { resolve = done }))
    const old = store.refresh(tab.id)
    await store.setNamespace(tab.id, 'other')
    resolve([])
    await old
    expect(s.namespace).toBe('other')
    expect(s.containers[0].name).toBe('web')
    expect(client.images).toHaveBeenCalledOnce()
    expect(client.resources).toHaveBeenCalledWith('conn1', 'network')
    expect(client.resources).toHaveBeenCalledWith('conn1', 'volume')
  })

  it('close disconnects and drops session', async () => {
    const store = useContainerStore()
    await store.open(tab)
    store.close('tab1')
    expect(client.disconnect).toHaveBeenCalledWith('conn1')
    expect(store.sessions['tab1']).toBeUndefined()
  })
})
