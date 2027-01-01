// @vitest-environment jsdom
import { createApp, h, ref } from 'vue'
import { it, vi, expect } from 'vitest'
import { stats } from '../services/containerClient'
import type { ContainerInfo, ContainerStats } from '../types/container'
import { useContainerStats } from './useContainerStats'

vi.mock('../services/containerClient', () => ({ stats: vi.fn() }))

it('matches short IDs, prevents overlapping calls and stops polling hidden lists', async () => {
  vi.useFakeTimers()
  let notify!: (entries: { isIntersecting: boolean }[]) => void
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: typeof notify) { notify = callback }
    observe() {}
    disconnect() {}
  })
  const sample = { id: '123456789abc', cpuPercent: '2%' } as ContainerStats
  let finish!: (rows: ContainerStats[]) => void
  vi.mocked(stats).mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValue([sample])
  let monitor!: ReturnType<typeof useContainerStats>
  const app = createApp({
    setup() {
      const root = ref<HTMLElement | null>(null)
      monitor = useContainerStats(root, 'demo')
      return () => h('div', { ref: root })
    },
  })
  try {
    app.mount(document.createElement('div'))
    notify([{ isIntersecting: true }])
    await vi.advanceTimersByTimeAsync(10000)
    expect(stats).toHaveBeenCalledOnce()
    finish([sample])
    await vi.advanceTimersByTimeAsync(5000)
    expect(stats).toHaveBeenCalledTimes(2)
    const row = { id: '123456789abcdef', state: 'running' } as ContainerInfo
    expect(monitor.sample(row)?.cpuPercent).toBe('2%')
    notify([{ isIntersecting: false }])
    await vi.advanceTimersByTimeAsync(10000)
    expect(stats).toHaveBeenCalledTimes(2)
  } finally {
    app.unmount()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  }
})
