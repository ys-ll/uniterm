// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ElementPlus from 'element-plus'
import FileEncodePanel from './FileEncodePanel.vue'

const { computeMock, cancelMock, saveMock, openMock, saveDialogMock } = vi.hoisted(() => ({
  computeMock: vi.fn(),
  cancelMock: vi.fn(async (..._args: any[]) => undefined),
  saveMock: vi.fn(async (..._args: any[]) => undefined),
  openMock: vi.fn(async () => [] as string[]),
  saveDialogMock: vi.fn(async (..._args: any[]) => ''),
}))

vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ComputeFileEncode: computeMock,
  CancelFileEncode: cancelMock,
  SaveFileEncode: saveMock,
  OpenMultipleFilesDialog: openMock,
  SaveFileDialogFiltered: saveDialogMock,
}))

vi.mock('@wailsio/runtime', () => ({
  Events: { On: () => () => {} },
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
  saveMock.mockReset()
  saveDialogMock.mockReset()
  openMock.mockClear()
})

async function mountPanel() {
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(FileEncodePanel)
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

describe('FileEncodePanel', () => {
  it('encodes small files inline with Base64 by default', async () => {
    openMock.mockResolvedValueOnce(['/tmp/a.txt'])
    const { root } = await mountPanel()
    findButton(root, 'tools.fileSelect')!.click()
    await flush()

    computeMock.mockResolvedValueOnce([{
      path: '/tmp/a.txt', name: 'a.txt', size: 3, outputSize: 4,
      output: 'YWJj', tooLarge: false, error: '', cancelled: false,
    }])
    findButton(root, 'tools.fileCompute')!.click()
    await flush()

    expect(computeMock).toHaveBeenCalledTimes(1)
    const [, paths, encoding, decode] = computeMock.mock.calls[0]
    expect(paths).toEqual(['/tmp/a.txt'])
    expect(encoding).toBe('base64')
    expect(decode).toBe(false)
    expect(root.textContent).toContain('YWJj')
    expect(root.textContent).toContain('tools.fileStatusDone')
  })

  it('decodes to a file and saves through the streaming API', async () => {
    openMock.mockResolvedValueOnce(['/tmp/a.b64'])
    saveDialogMock.mockResolvedValueOnce('/tmp/out.bin')
    const { root, vm } = await mountPanel()
    vm.setupState.mode = 'decode'
    findButton(root, 'tools.fileSelect')!.click()
    await flush()

    computeMock.mockResolvedValueOnce([{
      path: '/tmp/a.b64', name: 'a.b64', size: 8, outputSize: 5,
      output: '', tooLarge: false, error: '', cancelled: false,
    }])
    findButton(root, 'tools.fileCompute')!.click()
    await flush()
    expect(computeMock.mock.calls[0][2]).toBe('base64')
    expect(computeMock.mock.calls[0][3]).toBe(true)
    expect(root.textContent).toContain('tools.fileDecodeReady')

    findButton(root, 'tools.fileEncodeSave')!.click()
    await flush()
    expect(saveDialogMock).toHaveBeenCalledTimes(1)
    expect(saveDialogMock.mock.calls[0][1]).toBe('a')
    expect(saveMock).toHaveBeenCalledTimes(1)
    const [jobId, src, encoding, decode, dest] = saveMock.mock.calls[0]
    expect(typeof jobId).toBe('string')
    expect(src).toBe('/tmp/a.b64')
    expect(encoding).toBe('base64')
    expect(decode).toBe(true)
    expect(dest).toBe('/tmp/out.bin')
    expect(vm.setupState.entries[0].savedPath).toBe('/tmp/out.bin')
  })

  it('reports too-large encode output and saves it to a file', async () => {
    openMock.mockResolvedValueOnce(['/tmp/big.bin'])
    saveDialogMock.mockResolvedValueOnce('/tmp/big.bin.hex')
    const { root, vm } = await mountPanel()
    vm.setupState.kind = 'hex'
    findButton(root, 'tools.fileSelect')!.click()
    await flush()

    computeMock.mockResolvedValueOnce([{
      path: '/tmp/big.bin', name: 'big.bin', size: 4 * 1024 * 1024, outputSize: 8 * 1024 * 1024,
      output: '', tooLarge: true, error: '', cancelled: false,
    }])
    findButton(root, 'tools.fileCompute')!.click()
    await flush()
    expect(computeMock.mock.calls[0][2]).toBe('hex')
    expect(root.textContent).toContain('tools.fileEncodeTooLarge')

    findButton(root, 'tools.fileEncodeSave')!.click()
    await flush()
    expect(saveDialogMock.mock.calls[0][1]).toBe('big.bin.hex')
    expect(saveMock.mock.calls[0][2]).toBe('hex')
    expect(saveMock.mock.calls[0][3]).toBe(false)
  })
})
