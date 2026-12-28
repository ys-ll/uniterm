import { describe, expect, it } from 'vitest'
import {
  computeCacheHitRate,
  computeContextOccupancy,
  formatTokenCount,
  mergeSessionUsage,
  normalizeUsagePayload,
} from './aiUsage'
import type { AISession } from '../types/ai'

describe('aiUsage', () => {
  it('normalizes backend camelCase usage', () => {
    expect(normalizeUsagePayload({
      inputTokens: 10000,
      outputTokens: 500,
      cacheReadTokens: 8500,
      reasoningTokens: 120,
      totalTokens: 10500,
    })).toEqual({
      inputTokens: 10000,
      outputTokens: 500,
      cacheReadTokens: 8500,
      reasoningTokens: 120,
      totalTokens: 10500,
    })
  })

  it('normalizes DeepSeek and Anthropic raw usage consistently', () => {
    const ds = normalizeUsagePayload({
      prompt_tokens: 10000,
      completion_tokens: 200,
      prompt_cache_hit_tokens: 9000,
      prompt_cache_miss_tokens: 1000,
    })
    expect(ds).toEqual({
      inputTokens: 10000,
      outputTokens: 200,
      cacheReadTokens: 9000,
      totalTokens: 10200,
    })

    const ant = normalizeUsagePayload({
      input_tokens: 500,
      cache_read_input_tokens: 8000,
      cache_creation_input_tokens: 1500,
      output_tokens: 300,
    })
    expect(ant).toEqual({
      inputTokens: 10000,
      outputTokens: 300,
      cacheReadTokens: 8000,
      cacheWriteTokens: 1500,
      totalTokens: 10300,
    })
  })

  it('merges session usage and preserves lastRequest on compaction turns', () => {
    const s1 = mergeSessionUsage(undefined, {
      inputTokens: 5000,
      outputTokens: 400,
      cacheReadTokens: 4000,
      totalTokens: 5400,
    }, true)
    const s2 = mergeSessionUsage(s1, {
      inputTokens: 6000,
      outputTokens: 300,
      cacheReadTokens: 5500,
      totalTokens: 6300,
    }, false)

    expect(s2.inputTokens).toBe(11000)
    expect(s2.outputTokens).toBe(700)
    expect(s2.cacheReadTokens).toBe(9500)
    expect(s2.requestCount).toBe(2)
    expect(s2.lastRequestInputTokens).toBe(5000)
    expect(s2.lastRequestOutputTokens).toBe(400)
  })

  it('returns null cache hit rate when all requests are estimated', () => {
    expect(computeCacheHitRate({ inputTokens: 2000, cacheReadTokens: 0, requestCount: 1, estimatedCount: 1 })).toBeNull()
    expect(computeCacheHitRate({ inputTokens: 10000, cacheReadTokens: 9200, requestCount: 2, estimatedCount: 0 })).toBeCloseTo(0.92)
  })

  it('computes context occupancy from real anchor plus subsequent messages', () => {
    const session: AISession = {
      id: 's1',
      name: 'test',
      createdAt: 1,
      updatedAt: 2,
      messages: [
        { id: 'm1', role: 'user', content: 'hello' },
        {
          id: 'm2',
          role: 'assistant',
          content: 'world',
          usage: { inputTokens: 90000, outputTokens: 2000, totalTokens: 92000 },
        },
        { id: 'm3', role: 'user', content: 'follow up' },
      ],
    }

    const occ = computeContextOccupancy(session, 120000)
    expect(occ.estimated).toBe(false)
    expect(occ.usedTokens).toBeGreaterThan(92000)
    expect(occ.level).toBe('warning')
  })

  it('resets context occupancy cleanly after compaction', () => {
    const session: AISession = {
      id: 's1',
      name: 'test',
      createdAt: 1,
      updatedAt: 2,
      contextSummary: {
        version: 1,
        content: 'short summary',
        throughMessageId: 'm2',
        createdAt: 3,
      },
      messages: [
        { id: 'm1', role: 'user', content: 'hello' },
        {
          id: 'm2',
          role: 'assistant',
          content: 'world',
          usage: { inputTokens: 115000, outputTokens: 2000, totalTokens: 117000 },
        },
        { id: 'm3', role: 'user', content: 'next step' },
      ],
    }

    const occ = computeContextOccupancy(session, 120000)
    expect(occ.estimated).toBe(true)
    expect(occ.usedTokens).toBeLessThan(1000)
    expect(occ.level).toBe('normal')
  })

  it('formats token counts compactly', () => {
    expect(formatTokenCount(0)).toBe('0')
    expect(formatTokenCount(850)).toBe('850')
    expect(formatTokenCount(12400)).toBe('12.4K')
    expect(formatTokenCount(1250000)).toBe('1.25M')
  })
})
