import type { AISession, AISessionUsageSummary, AITokenUsage } from '../types/ai'
import { activeHistory, estimateRequestTokens, estimateTokens, isContextMessage } from './aiContext'

function nonNegativeInt(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0
}

/**
 * Normalizes a usage object returned by the backend (or raw provider payload)
 * into uniTerm's unified AITokenUsage shape. Returns null if no real counts
 * are present.
 */
export function normalizeUsagePayload(raw: unknown): AITokenUsage | null {
  if (!raw || typeof raw !== 'object') return null
  const obj = raw as Record<string, unknown>

  // Already normalized by backend (camelCase)
  if ('inputTokens' in obj || 'outputTokens' in obj || 'totalTokens' in obj) {
    const inputTokens = nonNegativeInt(obj.inputTokens)
    const outputTokens = nonNegativeInt(obj.outputTokens)
    const cacheReadTokens = nonNegativeInt(obj.cacheReadTokens)
    const cacheWriteTokens = nonNegativeInt(obj.cacheWriteTokens)
    const reasoningTokens = nonNegativeInt(obj.reasoningTokens)
    const totalTokens = nonNegativeInt(obj.totalTokens) || (inputTokens + outputTokens)
    if (inputTokens === 0 && outputTokens === 0 && totalTokens === 0) return null
    const out: AITokenUsage = { inputTokens, outputTokens, totalTokens }
    if (cacheReadTokens > 0) out.cacheReadTokens = cacheReadTokens
    if (cacheWriteTokens > 0) out.cacheWriteTokens = cacheWriteTokens
    if (reasoningTokens > 0) out.reasoningTokens = reasoningTokens
    if (obj.estimated === true) out.estimated = true
    return out
  }

  // Raw OpenAI / DeepSeek shape
  if ('prompt_tokens' in obj || 'completion_tokens' in obj || 'prompt_cache_hit_tokens' in obj) {
    const promptDetails = (obj.prompt_tokens_details && typeof obj.prompt_tokens_details === 'object')
      ? obj.prompt_tokens_details as Record<string, unknown>
      : null
    const completionDetails = (obj.completion_tokens_details && typeof obj.completion_tokens_details === 'object')
      ? obj.completion_tokens_details as Record<string, unknown>
      : null
    const cacheHit = nonNegativeInt(obj.prompt_cache_hit_tokens)
    const cacheMiss = nonNegativeInt(obj.prompt_cache_miss_tokens)
    const cacheReadTokens = cacheHit || nonNegativeInt(promptDetails?.cached_tokens)
    let inputTokens = nonNegativeInt(obj.prompt_tokens)
    if (inputTokens === 0 && (cacheHit > 0 || cacheMiss > 0)) inputTokens = cacheHit + cacheMiss
    if (inputTokens < cacheReadTokens) inputTokens = cacheReadTokens
    const outputTokens = nonNegativeInt(obj.completion_tokens)
    const reasoningTokens = nonNegativeInt(completionDetails?.reasoning_tokens)
    const totalTokens = nonNegativeInt(obj.total_tokens) || (inputTokens + outputTokens)
    if (inputTokens === 0 && outputTokens === 0 && totalTokens === 0) return null
    const out: AITokenUsage = { inputTokens, outputTokens, totalTokens }
    if (cacheReadTokens > 0) out.cacheReadTokens = cacheReadTokens
    if (reasoningTokens > 0) out.reasoningTokens = reasoningTokens
    return out
  }

  // Raw Anthropic / Responses shape
  if ('input_tokens' in obj || 'output_tokens' in obj) {
    const inputDetails = (obj.input_tokens_details && typeof obj.input_tokens_details === 'object')
      ? obj.input_tokens_details as Record<string, unknown>
      : null
    const outputDetails = (obj.output_tokens_details && typeof obj.output_tokens_details === 'object')
      ? obj.output_tokens_details as Record<string, unknown>
      : null
    const outputTokens = nonNegativeInt(obj.output_tokens)
    const reasoningTokens = nonNegativeInt(outputDetails?.reasoning_tokens)

    // Responses API uses input_tokens_details.cached_tokens (already included in input_tokens).
    // Anthropic uses cache_read_input_tokens / cache_creation_input_tokens (excluded from input_tokens).
    if ('cache_read_input_tokens' in obj || 'cache_creation_input_tokens' in obj) {
      const cacheReadTokens = nonNegativeInt(obj.cache_read_input_tokens)
      const cacheWriteTokens = nonNegativeInt(obj.cache_creation_input_tokens)
      const inputTokens = nonNegativeInt(obj.input_tokens) + cacheReadTokens + cacheWriteTokens
      const totalTokens = inputTokens + outputTokens
      if (inputTokens === 0 && outputTokens === 0) return null
      const out: AITokenUsage = { inputTokens, outputTokens, totalTokens }
      if (cacheReadTokens > 0) out.cacheReadTokens = cacheReadTokens
      if (cacheWriteTokens > 0) out.cacheWriteTokens = cacheWriteTokens
      return out
    }

    const inputTokens = nonNegativeInt(obj.input_tokens)
    const cacheReadTokens = nonNegativeInt(inputDetails?.cached_tokens)
    const totalTokens = nonNegativeInt(obj.total_tokens) || (inputTokens + outputTokens)
    if (inputTokens === 0 && outputTokens === 0 && totalTokens === 0) return null
    const out: AITokenUsage = { inputTokens, outputTokens, totalTokens }
    if (cacheReadTokens > 0) out.cacheReadTokens = cacheReadTokens
    if (reasoningTokens > 0) out.reasoningTokens = reasoningTokens
    return out
  }

  return null
}

export function estimateUsageFallback(
  system: string,
  messages: Array<Record<string, unknown>>,
  tools: unknown,
  rawContent: unknown,
): AITokenUsage {
  const inputTokens = estimateRequestTokens(system, messages, tools)
  const outputTokens = estimateTokens(rawContent)
  return {
    inputTokens,
    outputTokens,
    totalTokens: inputTokens + outputTokens,
    estimated: true,
  }
}

export function mergeSessionUsage(
  current: AISessionUsageSummary | undefined,
  usage: AITokenUsage,
  updateLastRequest = true,
): AISessionUsageSummary {
  const next: AISessionUsageSummary = {
    inputTokens: (current?.inputTokens || 0) + usage.inputTokens,
    outputTokens: (current?.outputTokens || 0) + usage.outputTokens,
    totalTokens: (current?.totalTokens || 0) + usage.totalTokens,
    requestCount: (current?.requestCount || 0) + 1,
  }
  const cacheRead = (current?.cacheReadTokens || 0) + (usage.cacheReadTokens || 0)
  if (cacheRead > 0) next.cacheReadTokens = cacheRead
  const cacheWrite = (current?.cacheWriteTokens || 0) + (usage.cacheWriteTokens || 0)
  if (cacheWrite > 0) next.cacheWriteTokens = cacheWrite
  const reasoning = (current?.reasoningTokens || 0) + (usage.reasoningTokens || 0)
  if (reasoning > 0) next.reasoningTokens = reasoning
  const estimatedCount = (current?.estimatedCount || 0) + (usage.estimated ? 1 : 0)
  if (estimatedCount > 0) next.estimatedCount = estimatedCount

  if (updateLastRequest) {
    next.lastRequestInputTokens = usage.inputTokens
    next.lastRequestOutputTokens = usage.outputTokens
    if (usage.estimated) next.lastRequestEstimated = true
  } else if (current) {
    if (current.lastRequestInputTokens) next.lastRequestInputTokens = current.lastRequestInputTokens
    if (current.lastRequestOutputTokens) next.lastRequestOutputTokens = current.lastRequestOutputTokens
    if (current.lastRequestEstimated) next.lastRequestEstimated = true
  }
  return next
}

/**
 * Computes cache hit rate in [0, 1] when input tokens are available and at
 * least one real (non-estimated) request has been recorded. Returns null if
 * all requests were locally estimated or no input tokens exist.
 */
export function computeCacheHitRate(
  summary: Pick<AISessionUsageSummary, 'inputTokens' | 'cacheReadTokens' | 'requestCount' | 'estimatedCount'> | null | undefined,
): number | null {
  if (!summary || summary.inputTokens <= 0) return null
  if (summary.requestCount > 0 && (summary.estimatedCount || 0) >= summary.requestCount) {
    return null
  }
  const hit = Math.min(summary.inputTokens, summary.cacheReadTokens || 0)
  return hit / summary.inputTokens
}

export function formatTokenCount(tokens: number): string {
  if (!Number.isFinite(tokens) || tokens <= 0) return '0'
  if (tokens >= 1_000_000) {
    const v = tokens / 1_000_000
    return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)}M`
  }
  if (tokens >= 1_000) {
    const v = tokens / 1_000
    return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)}K`
  }
  return String(Math.round(tokens))
}

export interface ContextOccupancy {
  usedTokens: number
  budgetTokens: number
  ratio: number
  estimated: boolean
  level: 'normal' | 'warning' | 'danger'
}

/**
 * Estimates current context window occupancy for a session. Anchors on the
 * latest active-history assistant message's real provider-reported usage
 * (inputTokens + outputTokens) and adds local estimates for any subsequent
 * messages. Falls back to full local estimation when no real usage exists in
 * the active window (e.g. immediately after compaction or unsupported proxy).
 */
export function computeContextOccupancy(
  session: AISession | undefined,
  budgetTokens: number,
): ContextOccupancy {
  const safeBudget = Math.max(16_000, Math.floor(budgetTokens || 120_000))
  if (!session || session.messages.length === 0) {
    return { usedTokens: 0, budgetTokens: safeBudget, ratio: 0, estimated: true, level: 'normal' }
  }

  const active = activeHistory(session.messages, session.contextSummary)
  let anchorIdx = -1
  for (let i = active.length - 1; i >= 0; i--) {
    const m = active[i]
    if (m.role === 'assistant' && m.usage && !m.usage.estimated && m.usage.inputTokens > 0) {
      anchorIdx = i
      break
    }
  }

  let usedTokens = 0
  let estimated = true
  if (anchorIdx >= 0) {
    const anchor = active[anchorIdx].usage!
    usedTokens = anchor.inputTokens + anchor.outputTokens
    estimated = false
    for (let i = anchorIdx + 1; i < active.length; i++) {
      const m = active[i]
      if (!isContextMessage(m)) continue
      const content = m._rawApiMsg || { role: m.role, content: m.content, tool_calls: m.tool_calls }
      usedTokens += estimateTokens(content) + estimateTokens(m._contextHeader)
      for (const a of m.attachments || []) {
        usedTokens += a.kind === 'image' ? 4096 : estimateTokens(a.data)
      }
    }
  } else {
    if (session.contextSummary?.content) {
      usedTokens += estimateTokens(session.contextSummary.content)
    }
    for (const m of active) {
      if (!isContextMessage(m)) continue
      const content = m._rawApiMsg || { role: m.role, content: m.content, tool_calls: m.tool_calls }
      usedTokens += estimateTokens(content) + estimateTokens(m._contextHeader)
      for (const a of m.attachments || []) {
        usedTokens += a.kind === 'image' ? 4096 : estimateTokens(a.data)
      }
    }
  }

  const ratio = safeBudget > 0 ? usedTokens / safeBudget : 0
  const level: ContextOccupancy['level'] = ratio >= 0.9 ? 'danger' : ratio >= 0.75 ? 'warning' : 'normal'
  return { usedTokens, budgetTokens: safeBudget, ratio, estimated, level }
}
