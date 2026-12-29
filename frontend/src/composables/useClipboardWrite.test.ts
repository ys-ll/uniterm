import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

// vitest runs in node by default and the project has no jsdom dep; stub the
// navigator surface the module touches (clipboard, userAgent).
function stubNavigatorMember(name: string, value: unknown) {
  Object.defineProperty(globalThis.navigator, name, { configurable: true, value })
}

const WIN_UA =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36'
const MAC_UA =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36'

async function flushAsync() {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

const { mockClipboardSetText, mockClipboardText, mockIsWebServerMode } = vi.hoisted(() => ({
  mockClipboardSetText: vi.fn(),
  mockClipboardText: vi.fn(),
  mockIsWebServerMode: vi.fn(async () => false),
}))

vi.mock('@wailsio/runtime', () => ({
  Clipboard: {
    SetText: (...args: unknown[]) => mockClipboardSetText(...args),
    Text: (...args: unknown[]) => mockClipboardText(...args),
  },
}))

vi.mock('../services/webSftpBridge', () => ({
  isWebServerMode: () => mockIsWebServerMode(),
}))

import { writeClipboard, readClipboardText, readClipboardTextWithStatus, canReadBrowserClipboard } from './useClipboardWrite'

describe('writeClipboard', () => {
  let writeText: ReturnType<typeof vi.fn>

  beforeEach(() => {
    mockClipboardSetText.mockReset()
    mockClipboardText.mockReset()
    writeText = vi.fn().mockResolvedValue(undefined)
    stubNavigatorMember('userAgent', WIN_UA)
    stubNavigatorMember('clipboard', { writeText })
    vi.useRealTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  // Windows/Linux: the browser API runs in the renderer — it must be the
  // primary path so the hot selection copy never queues behind the Go main
  // thread via the Wails IPC hop.
  it('writes via the browser API first on Windows and does not touch Wails on success', async () => {
    mockClipboardSetText.mockResolvedValue(true)
    const ok = await writeClipboard('hello')
    expect(ok).toBe(true)
    expect(writeText).toHaveBeenCalledWith('hello')
    expect(mockClipboardSetText).not.toHaveBeenCalled()
  })

  it('falls back to Wails when the browser write fails on Windows', async () => {
    writeText.mockRejectedValue(new Error('document not focused'))
    mockClipboardSetText.mockResolvedValue(true)
    const ok = await writeClipboard('hello')
    expect(ok).toBe(true)
    expect(writeText).toHaveBeenCalledWith('hello')
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
  })

  // macOS: WKWebView's navigator.clipboard silently fails when the webview
  // isn't first responder — Wails must be the primary path there.
  it('writes via Wails first on macOS and does not touch the browser API on success', async () => {
    stubNavigatorMember('userAgent', MAC_UA)
    mockClipboardSetText.mockResolvedValue(true)
    const ok = await writeClipboard('hello')
    expect(ok).toBe(true)
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
    expect(writeText).not.toHaveBeenCalled()
  })

  it('accepts the Wails v3 void success result on macOS without a second browser write', async () => {
    stubNavigatorMember('userAgent', MAC_UA)
    mockClipboardSetText.mockResolvedValue(undefined)
    expect(await writeClipboard('# 分析结果\n\n```sh\necho hello\n```')).toBe(true)
    expect(mockClipboardSetText).toHaveBeenCalledTimes(1)
    expect(writeText).not.toHaveBeenCalled()
  })

  it('accepts the Wails v3 void result after a Windows browser failure', async () => {
    writeText.mockRejectedValue(new Error('document not focused'))
    mockClipboardSetText.mockResolvedValue(undefined)
    expect(await writeClipboard('hello')).toBe(true)
    expect(writeText).toHaveBeenCalledTimes(1)
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
  })

  it('falls back to the browser API when Wails resolves false on macOS', async () => {
    stubNavigatorMember('userAgent', MAC_UA)
    mockClipboardSetText.mockResolvedValue(false)
    const ok = await writeClipboard('hello')
    expect(ok).toBe(true)
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
    expect(writeText).toHaveBeenCalledWith('hello')
  })

  // A stalled Wails call (busy Go main thread) must degrade to the browser
  // path instead of leaving the copy silently dropped.
  it('falls back to the browser API when the Wails write hangs past the timeout', async () => {
    stubNavigatorMember('userAgent', MAC_UA)
    vi.useFakeTimers()
    mockClipboardSetText.mockReturnValue(new Promise(() => {}))
    const pending = writeClipboard('hello')
    await vi.advanceTimersByTimeAsync(500)
    const ok = await pending
    expect(ok).toBe(true)
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
    expect(writeText).toHaveBeenCalledWith('hello')
  })

  it('falls back to Wails when the browser write hangs past the timeout on Windows', async () => {
    vi.useFakeTimers()
    stubNavigatorMember('clipboard', { writeText: () => new Promise(() => {}) })
    mockClipboardSetText.mockResolvedValue(true)
    const pending = writeClipboard('hello')
    await vi.advanceTimersByTimeAsync(500)
    const ok = await pending
    expect(ok).toBe(true)
    expect(mockClipboardSetText).toHaveBeenCalledWith('hello')
  })
})

describe('readClipboardText', () => {
  beforeEach(() => {
    mockClipboardText.mockReset()
    vi.useRealTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('returns non-empty text immediately without retrying', async () => {
    mockClipboardText.mockResolvedValue('clipboard-content')
    const text = await readClipboardText()
    expect(text).toBe('clipboard-content')
    expect(mockClipboardText).toHaveBeenCalledTimes(1)
  })

  // An empty read can mean the clipboard was momentarily locked by another
  // process; one quiet retry rides out the contention window.
  it('retries once after a delay when the first read comes back empty', async () => {
    vi.useFakeTimers()
    mockClipboardText
      .mockResolvedValueOnce('')
      .mockResolvedValueOnce('late-content')
    const pending = readClipboardText()
    await vi.advanceTimersByTimeAsync(120)
    const text = await pending
    expect(text).toBe('late-content')
    expect(mockClipboardText).toHaveBeenCalledTimes(2)
  })

  it('retries once when the first read throws', async () => {
    vi.useFakeTimers()
    mockClipboardText
      .mockRejectedValueOnce(new Error('clipboard locked'))
      .mockResolvedValueOnce('recovered')
    const pending = readClipboardText()
    await vi.advanceTimersByTimeAsync(120)
    const text = await pending
    expect(text).toBe('recovered')
    expect(mockClipboardText).toHaveBeenCalledTimes(2)
  })

  it('gives up after one retry when both reads come back empty', async () => {
    vi.useFakeTimers()
    mockClipboardText.mockResolvedValue('')
    const pending = readClipboardText()
    await vi.advanceTimersByTimeAsync(200)
    const text = await pending
    expect(text).toBe('')
    expect(mockClipboardText).toHaveBeenCalledTimes(2)
  })
})

describe('readClipboardTextWithStatus (web-server / Docker mode)', () => {
  beforeEach(() => {
    mockIsWebServerMode.mockResolvedValue(true)
    vi.useRealTimers()
  })

  afterEach(() => {
    mockIsWebServerMode.mockResolvedValue(false)
    vi.useRealTimers()
  })

  it('reports blocked=true immediately when navigator.clipboard is unavailable (plain HTTP)', async () => {
    stubNavigatorMember('clipboard', undefined)
    expect(canReadBrowserClipboard()).toBe(false)
    const res = await readClipboardTextWithStatus()
    expect(res).toEqual({ text: '', blocked: true })
  })

  it('reports blocked=true when navigator.clipboard.readText rejects with NotAllowedError', async () => {
    const err = Object.assign(new Error('denied'), { name: 'NotAllowedError' })
    stubNavigatorMember('clipboard', { readText: vi.fn().mockRejectedValue(err) })
    expect(canReadBrowserClipboard()).toBe(true)
    const res = await readClipboardTextWithStatus()
    expect(res).toEqual({ text: '', blocked: true })
  })

  it('reads text directly on secure web origins when permission is granted', async () => {
    stubNavigatorMember('clipboard', { readText: vi.fn().mockResolvedValue('echo hi') })
    const res = await readClipboardTextWithStatus()
    expect(res).toEqual({ text: 'echo hi', blocked: false })
  })
})
