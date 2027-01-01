import { beforeEach, expect, it, vi } from 'vitest'
import { nextTick, reactive, ref } from 'vue'
import { ElMessageBox } from 'element-plus'
import { useContainerBatch } from './useContainerBatch'
import { batch } from '../services/containerClient'
import type { ContainerInfo, ContainerImage, ContainerResource } from '../types/container'

const s = reactive({ namespace: 'default', connId: 'test', caps: { restart: true }, batchBusy: false })
const store = { sessions: { tab: s }, refresh: vi.fn(), loadImages: vi.fn(), loadResources: vi.fn() }
vi.mock('../stores/containerStore', () => ({ useContainerStore: () => store }))
vi.mock('../services/containerClient', () => ({ batch: vi.fn() }))
vi.mock('element-plus', () => ({
  ElMessageBox: { confirm: vi.fn().mockResolvedValue('confirm'), alert: vi.fn().mockResolvedValue('confirm') },
  ElMessage: { success: vi.fn(), error: vi.fn() },
}))

beforeEach(() => {
  vi.clearAllMocks()
  s.namespace = 'default'
  vi.mocked(batch).mockResolvedValue([])
})

it('selects only visible unprotected resources and clears across namespaces', async () => {
  const rows = ref([{ name: 'host', protected: true }, { name: 'a' }, { name: 'b' }] as ContainerResource[])
  const selection = useContainerBatch('tab', 'network', () => rows.value)
  selection.toggleAll()
  expect(selection.count).toBe(2)
  rows.value = [{ name: 'a' } as ContainerResource]
  await nextTick()
  expect(selection.count).toBe(1)
  rows.value.push({ name: 'b' } as ContainerResource)
  expect(selection.count).toBe(1)
  s.namespace = 'dev'
  expect(selection.count).toBe(0)
})

it('targets selected tags independently and retains only failed targets for retry', async () => {
  const rows = ['v1', 'v2'].map(tag => ({ id: 'same', repository: 'demo', tag }) as ContainerImage)
  const selection = useContainerBatch('tab', 'image', () => rows)
  selection.toggleAll()
  vi.mocked(batch).mockResolvedValueOnce([{ target: 'demo:v2', error: 'busy' }])
  await selection.run('rm')
  expect(batch).toHaveBeenCalledWith('test', 'default', 'image', 'rm', ['demo:v1', 'demo:v2'])
  expect(store.loadImages).toHaveBeenCalledOnce()
  expect(selection.count).toBe(1)
  expect(selection.checked(rows[1])).toBe(true)
  expect(ElMessageBox.alert).toHaveBeenCalledOnce()
})

it('cancels without changes and applies stop only to running containers', async () => {
  const rows = [{ id: 'a', state: 'running' }, { id: 'b', state: 'exited' }] as ContainerInfo[]
  const selection = useContainerBatch('tab', 'container', () => rows)
  selection.toggleAll()
  vi.mocked(ElMessageBox.confirm).mockRejectedValueOnce('cancel')
  await selection.run('rm')
  expect(batch).not.toHaveBeenCalled()
  expect(selection.count).toBe(2)
  await selection.run('stop')
  expect(batch).toHaveBeenCalledWith('test', 'default', 'container', 'stop', ['a'])
  expect(store.refresh).toHaveBeenCalledOnce()
  expect(selection.count).toBe(1)
})
