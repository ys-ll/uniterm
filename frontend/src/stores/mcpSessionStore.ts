import { defineStore } from 'pinia'
import { computed, reactive } from 'vue'
import type { SessionStatus } from '../types/session'

// Background MCP sessions are opened by the agent through `mcp:session-created`
// and kept as hidden tabs. Only these sessions belong in the header's MCP
// status menu; foreground MCP sessions already have an ordinary visible tab.
export interface McpSessionInfo {
  sessionId: string
  tabId: string
  name: string
  host?: string
  type: string
  status: SessionStatus
  createdAt: number
  // Monotonic creation order: multiple sessions can be created in the same
  // millisecond, so Date.now() alone would not give a stable newest-first list.
  seq: number
}

export interface McpSessionControl {
  sessionId: string
  mode: 'none' | 'read' | 'write'
  client?: string
  epoch: number
  explicit: boolean
  updatedAt: number
}

// Module-level state, following sessionStore's pattern: Wails events can fire
// before Pinia is installed, so the reactive container lives outside the store.
const mcpSessionState = reactive<{
  sessions: Map<string, McpSessionInfo>
  controls: Map<string, McpSessionControl>
}>({
  sessions: new Map(),
  controls: new Map()
})
let sequence = 0

function isTerminal(status: SessionStatus): boolean {
  return status === 'disconnected' || status === 'error'
}

export const useMcpSessionStore = defineStore('mcpSession', () => {
  // The menu is an online-state view: a session leaves as soon as the backend
  // reports it disconnected or failed, so stale entries can never accumulate.
  const sessions = computed(() =>
    [...mcpSessionState.sessions.values()]
      .filter(s => !isTerminal(s.status))
      .sort((a, b) => b.seq - a.seq)
  )

  function onCreated(info: Omit<McpSessionInfo, 'createdAt' | 'seq'>) {
    // Status events may arrive before mcp:session-created. Reconcile with the
    // authoritative status here so an already-dead session is never listed.
    if (isTerminal(info.status)) {
      mcpSessionState.sessions.delete(info.sessionId)
      return
    }
    mcpSessionState.sessions.set(info.sessionId, { ...info, createdAt: Date.now(), seq: ++sequence })
  }

  function onStatus(sessionId: string, status: SessionStatus) {
    if (isTerminal(status)) {
      mcpSessionState.controls.delete(sessionId)
    }
    const s = mcpSessionState.sessions.get(sessionId)
    if (!s) return
    if (isTerminal(status)) {
      mcpSessionState.sessions.delete(sessionId)
      return
    }
    s.status = status
  }

  function onControl(state: McpSessionControl) {
    if (!state?.sessionId) return
    if (state.mode === 'none') {
      mcpSessionState.controls.delete(state.sessionId)
      return
    }
    mcpSessionState.controls.set(state.sessionId, state)
  }

  function getControl(sessionId: string): McpSessionControl | null {
    if (!sessionId) return null
    return mcpSessionState.controls.get(sessionId) ?? null
  }

  function clearControl(sessionId: string) {
    mcpSessionState.controls.delete(sessionId)
  }

  function remove(sessionId: string) {
    mcpSessionState.sessions.delete(sessionId)
    mcpSessionState.controls.delete(sessionId)
  }

  function clear() {
    mcpSessionState.sessions.clear()
    mcpSessionState.controls.clear()
  }

  return { sessions, onCreated, onStatus, onControl, getControl, clearControl, remove, clear }
})
