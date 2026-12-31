import { describe, expect, it } from 'vitest'
import type { MCPApprovalRequest } from '../types/mcp'
import { mergeMcpApprovalQueue, removeMcpApprovalFromQueue } from './mcpApprovalQueue'

const req = (id: string, createdAt = 1000): MCPApprovalRequest => ({
  id,
  client: 'agent',
  createdAt
})

describe('mcpApprovalQueue', () => {
  it('queues concurrent requests without overwriting the current head', () => {
    const q1 = mergeMcpApprovalQueue([], [req('a', 10)])
    const q2 = mergeMcpApprovalQueue(q1, [req('b', 20)])
    expect(q2.map(x => x.id)).toEqual(['a', 'b'])
    expect(q2[0].id).toBe('a')
  })

  it('orders snapshot items by createdAt and deduplicates by id', () => {
    const queue = [req('live', 30)]
    const snapshot = [req('snap-2', 40), req('live', 30), req('snap-1', 20), { ...req('bad'), id: '' }]
    const merged = mergeMcpApprovalQueue(queue, snapshot)
    expect(merged.map(x => x.id)).toEqual(['live', 'snap-1', 'snap-2'])
  })

  it('skips snapshot items that were dismissed while the snapshot was in flight', () => {
    const dismissed = new Set(['gone'])
    const merged = mergeMcpApprovalQueue([], [req('gone'), req('stay')], id => dismissed.has(id))
    expect(merged.map(x => x.id)).toEqual(['stay'])
  })

  it('removes only the matching id and keeps identity when absent', () => {
    const queue = [req('a'), req('b')]
    expect(removeMcpApprovalFromQueue(queue, 'a').map(x => x.id)).toEqual(['b'])
    expect(removeMcpApprovalFromQueue(queue, 'missing')).toBe(queue)
  })
})
