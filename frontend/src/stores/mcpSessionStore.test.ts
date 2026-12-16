import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useMcpSessionStore } from './mcpSessionStore'

describe('MCP session status store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    useMcpSessionStore().clear()
  })

  it('tracks only non-terminal sessions and orders newest first', () => {
    const store = useMcpSessionStore()
    store.onCreated({ sessionId: 'a', tabId: 't-a', name: 'Alpha', type: 'ssh', status: 'connecting' })
    store.onCreated({ sessionId: 'b', tabId: 't-b', name: 'Beta', type: 'ssh', status: 'connected' })
    store.onCreated({ sessionId: 'c', tabId: 't-c', name: 'Dead', type: 'ssh', status: 'disconnected' })

    expect(store.sessions.map(s => s.sessionId)).toEqual(['b', 'a'])
  })

  it('drops a session on disconnect or error', () => {
    const store = useMcpSessionStore()
    store.onCreated({ sessionId: 'a', tabId: 't-a', name: 'Alpha', type: 'ssh', status: 'connected' })
    store.onCreated({ sessionId: 'b', tabId: 't-b', name: 'Beta', type: 'ssh', status: 'connected' })

    store.onStatus('a', 'disconnected')
    expect(store.sessions.map(s => s.sessionId)).toEqual(['b'])

    store.onStatus('b', 'error')
    expect(store.sessions).toEqual([])
  })

  it('keeps connecting status visible but preserves connectivity updates', () => {
    const store = useMcpSessionStore()
    store.onCreated({ sessionId: 'a', tabId: 't-a', name: 'Alpha', host: '10.0.0.1', type: 'ssh', status: 'connecting' })
    expect(store.sessions[0].host).toBe('10.0.0.1')
    expect(store.sessions[0].status).toBe('connecting')

    store.onStatus('a', 'connected')
    expect(store.sessions[0].status).toBe('connected')
  })

  it('ignores status updates for sessions it never saw', () => {
    const store = useMcpSessionStore()
    store.onStatus('unknown', 'connected')
    expect(store.sessions).toEqual([])
  })
})
