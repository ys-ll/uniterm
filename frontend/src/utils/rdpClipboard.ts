export type ClipboardFile = { id?: string; name: string; size: number; lastModified: number }
export type RdpClipboardContent =
  | { kind: 'text'; text: string }
  | { kind: 'files'; files: ClipboardFile[] }

export const CLIPBOARD_READY_TIMEOUT_MS = 2000

type ClipboardBridge = {
  read(): Promise<RdpClipboardContent | null>
  publish(content: RdpClipboardContent): Promise<void>
  writeText(text: string): Promise<boolean>
}

function contentKey(content: RdpClipboardContent): string {
  // Windows converts LF to CRLF when serving CF_UNICODETEXT.
  return content.kind === 'text'
    ? `text:${content.text.replace(/\r\n/g, '\n')}`
    : `files:${JSON.stringify(content.files)}`
}

/** One clipboard owner per session. Remote writes must never be echoed back. */
export class RdpClipboardSync {
  private ready = false
  private disposed = false
  private revision = 0
  private lastKey: string | undefined
  private tail: Promise<void> = Promise.resolve()
  private readyWaiters: Array<(ready: boolean) => void> = []

  constructor(
    private readonly bridge: ClipboardBridge,
    initiallyReady = false,
    private readonly readyTimeoutMs = CLIPBOARD_READY_TIMEOUT_MS,
  ) {
    this.ready = initiallyReady
  }

  private enqueue<T>(action: () => Promise<T>): Promise<T> {
    const result = this.tail.then(action)
    // A failed read/write/advertise must not poison later retries.
    this.tail = result.then(() => {}, () => {})
    return result
  }

  private wakeReadyWaiters(ready: boolean) {
    const waiters = this.readyWaiters
    this.readyWaiters = []
    for (const wake of waiters) wake(ready)
  }

  private waitForReady(): Promise<boolean> {
    if (this.disposed) return Promise.resolve(false)
    if (this.ready) return Promise.resolve(true)
    return new Promise(resolve => {
      let settled = false
      let timer: ReturnType<typeof setTimeout> | undefined
      const wake = (ready: boolean) => {
        if (settled) return
        settled = true
        clearTimeout(timer)
        resolve(ready && this.ready && !this.disposed)
      }
      timer = setTimeout(() => {
        if (settled) return
        settled = true
        this.readyWaiters = this.readyWaiters.filter(waiter => waiter !== wake)
        resolve(false)
      }, this.readyTimeoutMs)
      this.readyWaiters.push(wake)
    })
  }

  requestFormatList(): Promise<void> {
    // MonitorReady is the protocol's initialization trigger. Do not send
    // capabilities/format lists from polling before it arrives.
    this.ready = true
    this.wakeReadyWaiters(true)
    return this.sync(true)
  }

  invalidateLocal(): void {
    ++this.revision
    this.lastKey = undefined
  }

  sync(force = false, text?: string): Promise<void> {
    const revision = this.revision
    return this.enqueue(async () => {
      if (!this.ready || this.disposed || (!force && revision !== this.revision)) return
      let content: RdpClipboardContent | null = text === undefined
        ? await this.bridge.read()
        : { kind: 'text', text }
      if (this.disposed) return
      if (revision !== this.revision) {
        if (!force) return
        content = { kind: 'text', text: '' }
      }
      // Even an empty initial clipboard must complete the handshake.
      if (!content && force) content = { kind: 'text', text: '' }
      if (!content) return
      const key = contentKey(content)
      if (!force && key === this.lastKey) return
      // initiate_file_copy requires Ready. Only a text/empty format list
      // drives the client's initial Capabilities + TempDir + FormatList.
      if (force && content.kind === 'files') await this.bridge.publish({ kind: 'text', text: '' })
      if (this.disposed) return
      await this.bridge.publish(content)
      if (!this.disposed && revision === this.revision) this.lastKey = key
    })
  }

  async syncForPaste(text?: string): Promise<boolean> {
    if (!await this.waitForReady()) return false
    return this.enqueue(async () => {
      if (!this.ready || this.disposed) return false
      let revision = this.revision
      const readLocal = async (): Promise<RdpClipboardContent | null> => text === undefined
        ? await this.bridge.read()
        : { kind: 'text', text }
      let content = await readLocal()
      // A remote copy may have replaced the local clipboard while this paste
      // waited in the queue or during the read; prefer what is there now.
      while (!this.disposed && text === undefined && revision !== this.revision) {
        revision = this.revision
        content = await this.bridge.read()
      }
      if (this.disposed || !this.ready) return false
      if (!content || (content.kind === 'text' ? content.text === '' : content.files.length === 0)) return false
      const key = contentKey(content)
      if (key === this.lastKey) return true
      await this.bridge.publish(content)
      if (this.disposed || !this.ready) return false
      if (revision === this.revision) this.lastKey = key
      return true
    })
  }

  receiveText(text: string): Promise<void> {
    ++this.revision // Invalidate any local read already in flight.
    return this.enqueue(async () => {
      if (this.disposed) return
      if (!await this.bridge.writeText(text)) throw new Error('System clipboard write failed')
      if (!this.disposed) this.lastKey = contentKey({ kind: 'text', text })
    })
  }

  receiveFiles(download: () => Promise<ClipboardFile[]>): Promise<void> {
    const revision = ++this.revision
    return this.enqueue(async () => {
      if (this.disposed || revision !== this.revision) return
      const files = await download()
      if (!this.disposed && revision === this.revision) this.lastKey = contentKey({ kind: 'files', files })
    })
  }

  dispose() {
    this.disposed = true
    ++this.revision
    this.wakeReadyWaiters(false)
  }
}

/** Keep all key transitions ordered while clipboard I/O delays a paste. */
export class RdpInputQueue {
  private tasks: Array<() => void | Promise<void>> = []
  private busy = false
  private generation = 0

  constructor(private readonly onError: (error: unknown) => void) {}

  enqueue(action: () => void | Promise<void>) {
    this.tasks.push(action)
    this.drain()
  }

  clear() {
    ++this.generation
    this.tasks = []
    this.busy = false
  }

  private drain() {
    if (this.busy) return
    while (this.tasks.length) {
      const action = this.tasks.shift()!
      try {
        const result = action()
        if (result) {
          this.busy = true
          const generation = this.generation
          Promise.resolve(result).catch(this.onError).then(() => {
            if (generation !== this.generation) return
            this.busy = false
            this.drain()
          })
          return
        }
      } catch (error) {
        this.onError(error)
      }
    }
  }
}
