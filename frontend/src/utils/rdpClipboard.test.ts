import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CLIPBOARD_READY_TIMEOUT_MS, RdpClipboardSync, RdpInputQueue } from './rdpClipboard'
import type { RdpClipboardContent } from './rdpClipboard'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: Error) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

function fixture() {
  let local: RdpClipboardContent | null = { kind: 'text', text: 'local' }
  const bridge = {
    read: vi.fn(async () => local),
    publish: vi.fn(async (_content: RdpClipboardContent) => {}),
    writeText: vi.fn(async (text: string) => { local = { kind: 'text', text }; return true }),
  }
  return { bridge, sync: new RdpClipboardSync(bridge), set: (content: RdpClipboardContent | null) => { local = content } }
}

describe('RDP clipboard synchronization', () => {
  it('reclaims unchanged local text after another peer takes clipboard ownership', async () => {
    const f = fixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    const read = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(read.promise)
    const stale = f.sync.sync()
    await Promise.resolve()
    f.sync.invalidateLocal()
    read.resolve({ kind: 'text', text: 'stale local copy' })
    await stale
    expect(f.bridge.publish).not.toHaveBeenCalled()
    await f.sync.sync()
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'local' })
  })

  it('can synchronize VNC text without waiting for an RDP handshake', async () => {
    const bridge = {
      read: vi.fn(async () => ({ kind: 'text' as const, text: 'local VNC text' })),
      publish: vi.fn(async () => {}),
      writeText: vi.fn(async () => true),
    }
    const sync = new RdpClipboardSync(bridge, true)
    await sync.sync()
    expect(bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'local VNC text' })
    bridge.publish.mockClear()
    await sync.receiveText('remote VNC text')
    bridge.read.mockResolvedValue({ kind: 'text', text: 'remote VNC text' })
    await sync.sync()
    expect(bridge.publish).not.toHaveBeenCalled()
  })
  it('waits for MonitorReady and initializes even with an empty clipboard', async () => {
    const f = fixture()
    await f.sync.sync()
    expect(f.bridge.publish).not.toHaveBeenCalled()
    f.set(null)
    await f.sync.requestFormatList()
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: '' })
  })

  it('retries failed advertisements instead of caching them as successful', async () => {
    const f = fixture()
    f.bridge.publish.mockRejectedValueOnce(new Error('rejected'))
    await expect(f.sync.requestFormatList()).rejects.toThrow('rejected')
    await f.sync.sync()
    await f.sync.sync()
    expect(f.bridge.publish).toHaveBeenCalledTimes(2)
  })

  it('completes initialization before advertising an initial file copy', async () => {
    const f = fixture()
    const content = { kind: 'files' as const, files: [{ id: 'file', name: 'a.txt', size: 1, lastModified: 0 }] }
    f.set(content)
    await f.sync.requestFormatList()
    expect(f.bridge.publish.mock.calls.map(([value]) => value)).toEqual([{ kind: 'text', text: '' }, content])
  })

  it('does not echo remote text, including CRLF conversion and empty text', async () => {
    const f = fixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    await f.sync.receiveText('远程\r\n🙂')
    f.set({ kind: 'text', text: '远程\n🙂' })
    await f.sync.sync()
    await f.sync.receiveText('')
    await f.sync.sync()
    expect(f.bridge.publish).not.toHaveBeenCalled()
    expect(f.bridge.writeText).toHaveBeenLastCalledWith('')
  })

  it('invalidates an in-flight local read when remote copy arrives', async () => {
    const f = fixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    const reading = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(reading.promise)
    const polling = f.sync.sync()
    await Promise.resolve()
    const remote = f.sync.receiveText('new remote copy')
    reading.resolve({ kind: 'text', text: 'stale local copy' })
    await Promise.all([polling, remote])
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('serializes polling and paste, waiting for the same format acknowledgement', async () => {
    const f = fixture()
    await f.sync.requestFormatList()
    const ack = deferred<void>()
    f.set({ kind: 'text', text: 'new local copy' })
    f.bridge.publish.mockReturnValueOnce(ack.promise)
    const poll = f.sync.sync()
    const paste = f.sync.sync()
    await vi.waitFor(() => expect(f.bridge.publish).toHaveBeenCalledTimes(2))
    ack.resolve()
    await Promise.all([poll, paste])
    expect(f.bridge.publish).toHaveBeenCalledTimes(2)
  })

  it('does not echo downloaded files and detects switching back to text', async () => {
    const f = fixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    const files = [{ id: 'token', name: '报告.txt', size: 12, lastModified: 1 }]
    await f.sync.receiveFiles(async () => { f.set({ kind: 'files', files }); return files })
    await f.sync.sync()
    expect(f.bridge.publish).not.toHaveBeenCalled()
    f.set({ kind: 'text', text: 'local' })
    await f.sync.sync()
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'local' })
  })

  it('drops queued work on session disposal', async () => {
    const f = fixture()
    const read = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(read.promise)
    const init = f.sync.requestFormatList()
    await Promise.resolve()
    f.sync.dispose()
    read.resolve({ kind: 'text', text: 'old session' })
    await init
    await f.sync.receiveText('old remote')
    expect(f.bridge.publish).not.toHaveBeenCalled()
    expect(f.bridge.writeText).not.toHaveBeenCalled()
  })
})

describe('RDP paste clipboard synchronization', () => {
  beforeEach(() => { vi.useFakeTimers() })
  afterEach(() => { vi.useRealTimers() })

  function pasteFixture(timeoutMs?: number) {
    let local: RdpClipboardContent | null = { kind: 'text', text: 'local' }
    const bridge = {
      read: vi.fn(async () => local),
      publish: vi.fn(async (_content: RdpClipboardContent) => {}),
      writeText: vi.fn(async (text: string) => { local = { kind: 'text', text }; return true }),
    }
    const sync = timeoutMs === undefined
      ? new RdpClipboardSync(bridge)
      : new RdpClipboardSync(bridge, false, timeoutMs)
    return { bridge, sync, set: (content: RdpClipboardContent | null) => { local = content } }
  }

  it('waits for requestFormatList before publishing and reports success in order', async () => {
    const f = pasteFixture()
    expect(CLIPBOARD_READY_TIMEOUT_MS).toBe(2000)
    const initAck = deferred<void>()
    f.bridge.publish.mockReturnValueOnce(initAck.promise)
    f.set({ kind: 'text', text: 'initial' })
    const paste = f.sync.syncForPaste()
    await Promise.resolve()
    expect(f.bridge.read).not.toHaveBeenCalled()
    const ready = f.sync.requestFormatList()
    await Promise.resolve()
    await Promise.resolve()
    expect(f.bridge.read).toHaveBeenCalledTimes(1)
    expect(f.bridge.publish).toHaveBeenCalledTimes(1)
    f.set({ kind: 'text', text: 'paste me' })
    initAck.resolve()
    await ready
    await expect(paste).resolves.toBe(true)
    expect(f.bridge.publish.mock.calls.map(([content]) => content)).toEqual([
      { kind: 'text', text: 'initial' },
      { kind: 'text', text: 'paste me' },
    ])
  })

  it('returns false after the fake 2 s readiness timeout without publishing and later work drains', async () => {
    const f = pasteFixture()
    const paste = f.sync.syncForPaste()
    let settled: boolean | undefined
    void paste.then(ok => { settled = ok })
    await vi.advanceTimersByTimeAsync(1999)
    expect(settled).toBeUndefined()
    await vi.advanceTimersByTimeAsync(1)
    await expect(paste).resolves.toBe(false)
    expect(f.bridge.read).not.toHaveBeenCalled()
    expect(f.bridge.publish).not.toHaveBeenCalled()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.set({ kind: 'text', text: 'after timeout' })
    await expect(f.sync.syncForPaste()).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'after timeout' })
  })

  it('returns false for a still-not-ready clipboard using the injected timeout', async () => {
    const f = pasteFixture(25)
    const paste = f.sync.syncForPaste()
    let settled = false
    void paste.then(() => { settled = true })
    await vi.advanceTimersByTimeAsync(24)
    expect(settled).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    await expect(paste).resolves.toBe(false)
    expect(f.bridge.read).not.toHaveBeenCalled()
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('wakes a paste waiting for readiness when disposed without publishing', async () => {
    const f = pasteFixture()
    const paste = f.sync.syncForPaste()
    await Promise.resolve()
    f.sync.dispose()
    await expect(paste).resolves.toBe(false)
    expect(f.bridge.read).not.toHaveBeenCalled()
    expect(f.bridge.publish).not.toHaveBeenCalled()
    await expect(f.sync.sync()).resolves.toBeUndefined()
    f.set({ kind: 'text', text: 'after dispose' })
    await expect(f.sync.syncForPaste()).resolves.toBe(false)
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('returns false without publishing when disposed mid-paste and later work drains', async () => {
    const f = pasteFixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    const read = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(read.promise)
    f.set({ kind: 'text', text: 'pending paste' })
    const paste = f.sync.syncForPaste()
    await Promise.resolve()
    await Promise.resolve()
    expect(f.bridge.read).toHaveBeenCalledTimes(1)
    f.sync.dispose()
    read.resolve({ kind: 'text', text: 'pending paste' })
    await expect(paste).resolves.toBe(false)
    expect(f.bridge.publish).not.toHaveBeenCalled()
    await expect(f.sync.sync()).resolves.toBeUndefined()
    await f.sync.receiveText('after dispose')
    expect(f.bridge.writeText).not.toHaveBeenCalled()
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('returns true without republishing when the clipboard is already current', async () => {
    const f = pasteFixture()
    f.set({ kind: 'text', text: 'same text' })
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    await expect(f.sync.syncForPaste()).resolves.toBe(true)
    expect(f.bridge.read).toHaveBeenCalledOnce()
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('publishes when a remote revision arrives while the paste is queued', async () => {
    const f = pasteFixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    const inFlight = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(inFlight.promise)
    f.set({ kind: 'text', text: 'local copy' })
    const poll = f.sync.sync()
    await Promise.resolve()
    const paste = f.sync.syncForPaste()
    await Promise.resolve()
    await Promise.resolve()
    const remote = f.sync.receiveText('remote copy')
    inFlight.resolve({ kind: 'text', text: 'stale polled copy' })
    await poll
    await expect(paste).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenCalledTimes(1)
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'local copy' })
    await remote
  })

  it('re-reads the local clipboard when a remote revision arrives during the paste read', async () => {
    const f = pasteFixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    const firstRead = deferred<RdpClipboardContent | null>()
    f.bridge.read.mockReturnValueOnce(firstRead.promise)
    f.set({ kind: 'text', text: 'freshest local' })
    const paste = f.sync.syncForPaste()
    await Promise.resolve()
    await Promise.resolve()
    expect(f.bridge.read).toHaveBeenCalledTimes(1)
    const remote = f.sync.receiveText('remote copy')
    firstRead.resolve({ kind: 'text', text: 'stale local' })
    await expect(paste).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'freshest local' })
    await remote
  })

  it('returns false without publishing for an empty or null clipboard', async () => {
    const f = pasteFixture()
    f.set(null)
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    await expect(f.sync.syncForPaste()).resolves.toBe(false)
    f.set({ kind: 'text', text: '' })
    await expect(f.sync.syncForPaste()).resolves.toBe(false)
    expect(f.bridge.publish).not.toHaveBeenCalled()
  })

  it('publishes files and explicit paste text', async () => {
    const f = pasteFixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.bridge.read.mockClear()
    const files = [{ id: 'file-1', name: 'report.txt', size: 3, lastModified: 1 }]
    f.set({ kind: 'files', files })
    await expect(f.sync.syncForPaste()).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'files', files })
    f.bridge.publish.mockClear()
    await expect(f.sync.syncForPaste('explicit text')).resolves.toBe(true)
    expect(f.bridge.read).toHaveBeenCalledTimes(1)
    expect(f.bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'explicit text' })
  })

  it('rejects bridge failures without poisoning later clipboard work', async () => {
    const f = pasteFixture()
    await f.sync.requestFormatList()
    f.bridge.publish.mockClear()
    f.set({ kind: 'text', text: 'first' })
    f.bridge.publish.mockRejectedValueOnce(new Error('publish failed'))
    await expect(f.sync.syncForPaste()).rejects.toThrow('publish failed')
    await expect(f.sync.syncForPaste()).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenCalledTimes(2)
    expect(f.bridge.publish).toHaveBeenLastCalledWith({ kind: 'text', text: 'first' })
    f.set({ kind: 'text', text: 'second' })
    f.bridge.read.mockRejectedValueOnce(new Error('read failed'))
    await expect(f.sync.syncForPaste()).rejects.toThrow('read failed')
    await expect(f.sync.syncForPaste()).resolves.toBe(true)
    expect(f.bridge.publish).toHaveBeenLastCalledWith({ kind: 'text', text: 'second' })
  })

  it('keeps (bridge, true) construction ready for VNC and SPICE paste sync', async () => {
    const bridge = {
      read: vi.fn(async () => ({ kind: 'text' as const, text: 'vnc text' })),
      publish: vi.fn(async (_content: RdpClipboardContent) => {}),
      writeText: vi.fn(async () => true),
    }
    const sync = new RdpClipboardSync(bridge, true)
    await expect(sync.syncForPaste()).resolves.toBe(true)
    expect(bridge.publish).toHaveBeenCalledWith({ kind: 'text', text: 'vnc text' })
    await expect(sync.syncForPaste()).resolves.toBe(true)
    expect(bridge.publish).toHaveBeenCalledTimes(1)
  })
})

describe('RDP paste input ordering', () => {
  it('keeps V-down/V-up before Ctrl-up after asynchronous clipboard sync', async () => {
    const queue = new RdpInputQueue(vi.fn())
    const events: string[] = []
    const ack = deferred<void>()
    queue.enqueue(() => { events.push('ctrl-down') })
    queue.enqueue(() => ack.promise)
    for (const key of ['v-down', 'v-up', 'ctrl-up']) queue.enqueue(() => { events.push(key) })
    expect(events).toEqual(['ctrl-down'])
    ack.resolve()
    await vi.waitFor(() => expect(events).toEqual(['ctrl-down', 'v-down', 'v-up', 'ctrl-up']))
  })

  it('releases modifiers even when clipboard sync fails', async () => {
    const error = vi.fn()
    const queue = new RdpInputQueue(error)
    const release = vi.fn()
    queue.enqueue(() => Promise.reject(new Error('clipboard busy')))
    queue.enqueue(release)
    await vi.waitFor(() => expect(release).toHaveBeenCalledOnce())
    expect(error).toHaveBeenCalledOnce()
  })

  it('cancels pending paste when focus/session changes', async () => {
    const queue = new RdpInputQueue(vi.fn())
    const ack = deferred<void>()
    const oldKey = vi.fn()
    const newKey = vi.fn()
    queue.enqueue(() => ack.promise)
    queue.enqueue(oldKey)
    queue.clear()
    queue.enqueue(newKey)
    ack.resolve()
    await Promise.resolve()
    expect(oldKey).not.toHaveBeenCalled()
    expect(newKey).toHaveBeenCalledOnce()
  })
})
