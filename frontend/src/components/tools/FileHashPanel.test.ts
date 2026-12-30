// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ElementPlus from 'element-plus'
import FileHashPanel from './FileHashPanel.vue'

const { computeMock, cancelMock, openMock, eventHandlers } = vi.hoisted(() => ({
  computeMock: vi.fn(),
  cancelMock: vi.fn(async () => undefined),
  openMock: vi.fn(async () => [] as string[]),
  eventHandlers: {} as Record<string, (ev: any) => void>,
}))

vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ComputeFileHashes: computeMock,
  CancelFileHash: cancelMock,
  OpenMultipleFilesDialog: openMock,
}))

vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: (name: string, cb: (ev: any) => void) => {
      eventHandlers[name] = cb
      return () => { delete eventHandlers[name] }
    },
  },
}))

vi.mock('../../composables/useFilePanel', async () => {
  const { ref } = await import('vue')
  return {
    useDragOver: () => ({
      dragOver: ref(false),
      onDragEnter: vi.fn(),
      onDragLeave: vi.fn(),
      onDragOver: vi.fn(),
      clearDragState: vi.fn(),
    }),
    useNativeFileDrop: () => ({ bind: vi.fn(), unbind: vi.fn() }),
  }
})

vi.mock('../../composables/useCopyText', () => ({ useCopyText: () => vi.fn() }))
vi.mock('../../i18n', () => ({ t: (key: string) => key, useI18n: () => ({ t: (key: string) => key }) }))

class RO {
  observe() { /* noop */ }
  unobserve() { /* noop */ }
  disconnect() { /* noop */ }
}
beforeAll(() => {
  ;(globalThis as any).ResizeObserver = RO
})

const mountedApps: ReturnType<typeof createApp>[] = []
afterEach(() => {
  mountedApps.splice(0).forEach(a => a.unmount())
  computeMock.mockReset()
  cancelMock.mockClear()
  openMock.mockClear()
  for (const key of Object.keys(eventHandlers)) delete eventHandlers[key]
})

async function mountPanel() {
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(FileHashPanel)
  mountedApps.push(app)
  app.use(ElementPlus)
  const mounted = app.mount(root) as any
  await nextTick()
  return { root, vm: mounted.$ }
}

function findButton(root: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(b => b.textContent?.includes(text))
}

async function flush() {
  for (let i = 0; i < 6; i++) await nextTick()
}

describe('FileHashPanel', () => {
  it('adds files, computes with default md5 and shows results', async () => {
    openMock.mockResolvedValueOnce(['/tmp/a.txt', '/tmp/b.bin', '/tmp/a.txt'])
    const { root, vm } = await mountPanel()
    expect(vm.setupState.selectedAlgos).toEqual(['md5'])

    findButton(root, 'tools.fileSelect')!.click()
    await flush()
    expect(root.querySelectorAll('.file-row').length).toBe(2)
    expect(root.textContent).toContain('/tmp/b.bin')

    computeMock.mockImplementationOnce(async (_jobId: string, paths: string[]) =>
      paths.map((p) => ({
        path: p,
        name: p.split('/').pop(),
        size: 3,
        hashes: { md5: '900150983cd24fb0d6963f7d28e17f72' },
        error: '',
        cancelled: false,
      })),
    )
    findButton(root, 'tools.fileCompute')!.click()
    await flush()

    expect(computeMock).toHaveBeenCalledTimes(1)
    const [jobId, paths, algos] = computeMock.mock.calls[0]
    expect(typeof jobId).toBe('string')
    expect(jobId.length).toBeGreaterThan(0)
    expect(paths).toEqual(['/tmp/a.txt', '/tmp/b.bin'])
    expect(algos).toEqual(['md5'])
    expect(root.textContent).toContain('900150983cd24fb0d6963f7d28e17f72')
    expect(root.textContent).toContain('tools.fileStatusDone')
  })

  it('keeps results when algorithm selection changes and clears them on compute', async () => {
    openMock.mockResolvedValueOnce(['/tmp/a.txt'])
    const { root, vm } = await mountPanel()
    findButton(root, 'tools.fileSelect')!.click()
    await flush()

    computeMock.mockResolvedValueOnce([{
      path: '/tmp/a.txt', name: 'a.txt', size: 3,
      hashes: { md5: '900150983cd24fb0d6963f7d28e17f72' }, error: '', cancelled: false,
    }])
    findButton(root, 'tools.fileCompute')!.click()
    await flush()
    expect(root.textContent).toContain('tools.fileStatusDone')
    expect(root.textContent).toContain('900150983cd24fb0d6963f7d28e17f72')

    vm.setupState.selectedAlgos = ['md5', 'sha256']
    await flush()
    expect(root.textContent).toContain('tools.fileStatusDone')
    expect(root.textContent).toContain('900150983cd24fb0d6963f7d28e17f72')

    let resolveJob!: (v: any) => void
    computeMock.mockImplementationOnce(() => new Promise((resolve) => { resolveJob = resolve }))
    findButton(root, 'tools.fileCompute')!.click()
    await nextTick()
    expect(root.textContent).not.toContain('900150983cd24fb0d6963f7d28e17f72')
    expect(root.textContent).toContain('tools.fileStatusRunning')

    resolveJob([{
      path: '/tmp/a.txt', name: 'a.txt', size: 3,
      hashes: {
        md5: '900150983cd24fb0d6963f7d28e17f72',
        sha256: 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
      },
      error: '', cancelled: false,
    }])
    await flush()
    expect(root.textContent).toContain('tools.fileStatusDone')
    expect(root.textContent).toContain('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
    expect(computeMock.mock.calls[1][2]).toEqual(['md5', 'sha256'])
  })

  it('reports progress, cancels, and retries a cancelled file', async () => {
    openMock.mockResolvedValueOnce(['/tmp/a.txt'])
    const { root, vm } = await mountPanel()
    findButton(root, 'tools.fileSelect')!.click()
    await flush()

    let resolveJob!: (v: any) => void
    computeMock.mockImplementationOnce(() => new Promise((resolve) => { resolveJob = resolve }))
    findButton(root, 'tools.fileCompute')!.click()
    await flush()

    const jobId = computeMock.mock.calls[0][0]
    eventHandlers['tools:file-hash-progress']?.({
      data: { jobId, path: '/tmp/a.txt', loaded: 5, total: 10 },
    })
    await nextTick()
    expect(root.textContent).toContain('50%')

    findButton(root, 'common.cancel')!.click()
    await flush()
    expect(cancelMock).toHaveBeenCalledWith(jobId)

    resolveJob([{ path: '/tmp/a.txt', name: 'a.txt', size: 10, hashes: {}, error: '', cancelled: true }])
    await flush()
    expect(root.textContent).toContain('tools.fileStatusCancelled')
    expect(vm.setupState.running).toBe(false)

    computeMock.mockResolvedValueOnce([{
      path: '/tmp/a.txt', name: 'a.txt', size: 10,
      hashes: { md5: '900150983cd24fb0d6963f7d28e17f72' }, error: '', cancelled: false,
    }])
    findButton(root, 'tools.fileRetry')!.click()
    await flush()
    expect(computeMock).toHaveBeenCalledTimes(2)
    expect(root.textContent).toContain('tools.fileStatusDone')
  })
})
