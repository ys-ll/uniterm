import type { MCPApprovalRequest } from '../types/mcp'

function createdAtOf(item: MCPApprovalRequest): number {
  return typeof item.createdAt === 'number' && item.createdAt > 0 ? item.createdAt : Number.MAX_SAFE_INTEGER
}

/**
 * Append incoming approvals without dropping or reordering items already in
 * the queue. Keeping the current head stable avoids swapping the dialog under
 * the user's cursor. New items (e.g. from a startup snapshot) are ordered by
 * createdAt and deduplicated by id. The optional isDismissed guard prevents a
 * late snapshot from resurrecting an item that was resolved/cancelled while
 * the snapshot request was in flight.
 */
export function mergeMcpApprovalQueue(
  queue: MCPApprovalRequest[],
  incoming: readonly MCPApprovalRequest[],
  isDismissed?: (id: string) => boolean
): MCPApprovalRequest[] {
  const seen = new Set(queue.map(item => item.id))
  const fresh: MCPApprovalRequest[] = []
  for (const item of incoming) {
    if (!item || typeof item.id !== 'string' || !item.id || seen.has(item.id)) continue
    if (isDismissed && isDismissed(item.id)) continue
    seen.add(item.id)
    fresh.push(item)
  }
  fresh.sort((a, b) => createdAtOf(a) - createdAtOf(b))
  return fresh.length > 0 ? [...queue, ...fresh] : queue
}

/** Remove a specific approval by id without disturbing other queued items. */
export function removeMcpApprovalFromQueue(queue: MCPApprovalRequest[], id: string): MCPApprovalRequest[] {
  if (!queue.some(item => item.id === id)) return queue
  return queue.filter(item => item.id !== id)
}
