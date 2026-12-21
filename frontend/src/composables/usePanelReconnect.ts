// Reconnect orchestration for file-transfer panels (sftp/scp/ftp/smb/webdav/
// s3/wsl-file — every panel whose tab content is the protocol-agnostic file
// browser). Extracted from App.vue's reconnectSftpPanel so the tab right-click
// 「重连」 and the refresh-triggered auto-reconnect share one implementation:
// close the old session, create a fresh one from the panel's stored config,
// rebind the panel, and wait for the new session to report connected.
import { Events } from '@wailsio/runtime'
import { CreateSession, CloseSession, ListSessions } from '../../bindings/github.com/ys-ll/uniterm/app'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { fileTransferProto } from '../utils/fileTransferUtils'

// One in-flight reconnect per panel: concurrent triggers (refresh spam, a
// burst of failed listings) share the same attempt instead of stacking
// close/create cycles. Keyed by panel id; removed on completion.
const inflight = new Map<string, Promise<string | null>>()

// Error text captured during the last reconnect attempt, keyed by panel id.
// The backend emits the connect error before CreateSession even returns to
// the caller, so the component's own sessionId-filtered listeners can miss it.
// Capturing from a global listener registered before CreateSession gives
// callers a reliable classification (auth rejection vs. network error).
const lastError = new Map<string, string | null>()

// How long to wait for the fresh session to report connected. Matches the
// SSH dial timeout on the backend (30s); polling covers both synchronously
// connecting types (SFTP/S3, already up when CreateSession returns) and
// async ones (FTP) that flip to connected a moment later.
const CONNECT_TIMEOUT_MS = 30_000
const CONNECT_POLL_MS = 300
// Grace period for the failure events to arrive over IPC after the session is
// already reported as failed/gone.
const ERROR_CAPTURE_GRACE_MS = 300

export function isPanelReconnecting(panelId: string): boolean {
  return inflight.has(panelId)
}

// Error message captured for the last completed reconnect attempt on this
// panel, or null when the attempt succeeded or no message was emitted.
export function getReconnectError(panelId: string): string | null {
  return lastError.get(panelId) ?? null
}

// Reconnect a file-transfer panel. Resolves with the NEW session id once the
// session is connected; resolves null when the fresh session fails to come up
// or rejects with the underlying error when the reconnect itself could not run.
// Returns via the shared in-flight promise when a reconnect for this panel is
// already running.
export function reconnectFileTransferPanel(panelId: string): Promise<string | null> {
  const existing = inflight.get(panelId)
  if (existing) return existing
  lastError.delete(panelId)
  const attempt = doReconnect(panelId).then((result) => {
    // Only record the error if this attempt is still the one registered — a
    // stale attempt superseded by a credential retry must not overwrite the
    // newer attempt's captured error.
    if (inflight.get(panelId) === attempt) lastError.set(panelId, result.error)
    return result.id
  }).finally(() => {
    // Only release the slot if this attempt is still the one registered — a
    // stale attempt's cleanup must not delete a newer (credential-retry)
    // reconnect that replaced it.
    if (inflight.get(panelId) === attempt) inflight.delete(panelId)
  })
  inflight.set(panelId, attempt)
  return attempt
}

// Drop an in-flight reconnect so the next reconnectFileTransferPanel call
// always starts a FRESH doReconnect (which re-reads the panel's current
// config). Used before a credential-retry reconnect: the previous attempt may
// still be polling a session that the backend already closed, and returning
// it would swallow the retry with the stale (wrong) credentials.
export function invalidateReconnect(panelId: string): void {
  inflight.delete(panelId)
}

interface ReconnectOutcome {
  id: string | null
  error: string | null
}

async function doReconnect(panelId: string): Promise<ReconnectOutcome> {
  const panelStore = usePanelStore()
  const sessionStore = useSessionStore()
  const panel = panelStore.getPanel(panelId)
  const cfg = panel?.config
  if (!cfg || !cfg.type) return { id: null, error: null }

  const oldId = panel.sessionId
  if (oldId) {
    try { await CloseSession(oldId) } catch (_) {}
  }

  // Capture connect-failure text for any session created during this attempt.
  // The listeners are registered before CreateSession because the backend's
  // connect goroutine can fail and emit before CreateSession resolves.
  const captured = new Map<string, string>()
  const unsubStatus = Events.On('session:status', (ev) => {
    const payload = ev.data as { id?: string; status?: string; errorMessage?: string }
    if (payload?.id && payload.status === 'error' && payload.errorMessage) {
      captured.set(payload.id, payload.errorMessage)
    }
  })
  const unsubData = Events.On('session:data', (ev) => {
    const payload = ev.data as { id?: string; data?: string }
    if (!payload?.id || !payload.data) return
    const match = payload.data.match(/\[Connection failed: ([^\]]+)\]/)
    if (match && !captured.has(payload.id)) captured.set(payload.id, match[1])
  })

  try {
    // SSH-based file panels carry the protocol preference on the config; the
    // file-transfer types (ftp/smb/...) already match their session type.
    const proto = fileTransferProto(cfg)
    const sessionType = cfg.type === 'ssh' ? proto : cfg.type
    const info = await CreateSession(sessionType, cfg)
    panelStore.bindSession(panelId, info.id)
    sessionStore.initSession(info.id)
    const ok = await waitUntilConnected(info.id)
    let error = captured.get(info.id) ?? null
    if (!ok && !error) {
      error = await waitForCapturedError(captured, info.id, ERROR_CAPTURE_GRACE_MS)
    }
    return { id: ok ? info.id : null, error }
  } finally {
    unsubStatus()
    unsubData()
  }
}

async function waitForCapturedError(
  captured: Map<string, string>,
  sid: string,
  timeoutMs: number,
): Promise<string | null> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const err = captured.get(sid)
    if (err) return err
    await new Promise(r => setTimeout(r, 25))
  }
  return captured.get(sid) ?? null
}

async function waitUntilConnected(sid: string): Promise<boolean> {
  const deadline = Date.now() + CONNECT_TIMEOUT_MS
  while (Date.now() < deadline) {
    try {
      const sessions = await ListSessions()
      // ListSessions comes from the untyped Wails bindings (same as callers
      // like FileTabContent's probe), so the shape is annotated locally.
      const session = (sessions as Array<{ id: string; status: string }>)
        .find(s => s.id === sid)
      // A session that no longer appears at all has been closed by the backend
      // after a connect failure. Treat it as terminal immediately — otherwise
      // this polls ListSessions for the whole CONNECT_TIMEOUT window, keeping
      // the in-flight reconnect entry alive and swallowing a later
      // credential-retry reconnect (which would otherwise build a fresh session
      // with the newly entered password).
      if (!session) return false
      const status = session.status
      if (status === 'connected') return true
      if (status === 'error' || status === 'disconnected') return false
    } catch { /* transient IPC failure — keep polling until the deadline */ }
    await new Promise(r => setTimeout(r, CONNECT_POLL_MS))
  }
  return false
}
