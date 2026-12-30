// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { createApp, h, nextTick } from 'vue'

const { openPathMock, msgErrorMock, mobileFlag, webServerFlag } = vi.hoisted(() => ({
  openPathMock: vi.fn(() => Promise.resolve()),
  msgErrorMock: vi.fn(),
  mobileFlag: { value: false },
  webServerFlag: { value: false },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  OpenPathInExplorer: openPathMock,
}))

vi.mock('../utils/platform', () => ({
  isMobilePlatform: () => mobileFlag.value,
}))

vi.mock('../services/webSftpBridge', () => ({
  isWebServerMode: () => webServerFlag.value,
}))

vi.mock('../services/message', () => ({
  msg: { error: msgErrorMock },
}))

vi.mock('../i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}))

import TransferPanel from './TransferPanel.vue'
import type { TransferTaskUI } from '../stores/panelStore'

function makeTask(overrides: Partial<TransferTaskUI> = {}): TransferTaskUI {
  return {
    id: 't1',
    type: 'download',
    name: 'report.pdf',
    localPath: '/tmp/report.pdf',
    remotePath: '/var/report.pdf',
    percentage: 100,
    speed: '',
    eta: '',
    status: 'done',
    lastBytes: 1024,
    lastTime: 0,
    total: 1024,
    fileCount: 0,
    completedFiles: 0,
    currentFile: '',
    files: [],
    failedFiles: [],
    ...overrides,
  }
}

let root: HTMLDivElement
let unmount: (() => void) | null = null

function mountPanel(tasks: TransferTaskUI[]) {
  root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp({
    render: () => h(TransferPanel, { tasks }),
  })
  app.component('el-icon', { template: '<i><slot /></i>' })
  app.mount(root)
  unmount = () => {
    app.unmount()
    root.remove()
  }
}

describe('TransferPanel open in explorer', () => {
  beforeEach(() => {
    openPathMock.mockReset().mockResolvedValue(undefined)
    msgErrorMock.mockReset()
    mobileFlag.value = false
    webServerFlag.value = false
  })

  afterEach(() => {
    unmount?.()
    unmount = null
  })

  it('reveals localPath when clicking the explorer button or double-clicking the row', async () => {
    mountPanel([makeTask()])
    await nextTick()

    const btn = root.querySelector('button[title="sftp.revealInExplorer"]') as HTMLButtonElement | null
    expect(btn).not.toBeNull()

    btn!.click()
    await nextTick()
    expect(openPathMock).toHaveBeenCalledTimes(1)
    expect(openPathMock).toHaveBeenCalledWith('/tmp/report.pdf')

    const row = root.querySelector('.transfer-task') as HTMLElement
    row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
    await nextTick()
    expect(openPathMock).toHaveBeenCalledTimes(2)
    expect(openPathMock).toHaveBeenLastCalledWith('/tmp/report.pdf')
  })

  it('hides the explorer button and ignores double-click when localPath is empty', async () => {
    mountPanel([makeTask({ localPath: '' })])
    await nextTick()

    expect(root.querySelector('button[title="sftp.revealInExplorer"]')).toBeNull()
    const row = root.querySelector('.transfer-task') as HTMLElement
    row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
    await nextTick()
    expect(openPathMock).not.toHaveBeenCalled()
  })

  it('hides the explorer button in web server mode', async () => {
    webServerFlag.value = true
    mountPanel([makeTask()])
    await nextTick()

    expect(root.querySelector('button[title="sftp.revealInExplorer"]')).toBeNull()
  })
})
