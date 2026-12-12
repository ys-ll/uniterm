// Unit tests for the assessLocalRisk wrapper. The pattern-matching cases live
// in backend/ai/mcp/risk_mirror_test.go (Go is the single classifier); this
// file covers the frontend contract: pass-through of the binding result,
// fail-closed on binding errors and out-of-union values.

import { describe, expect, it, vi, beforeEach } from 'vitest'

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ClassifyCommandRisk: vi.fn(),
}))

import { ClassifyCommandRisk } from '../../bindings/github.com/ys-ll/uniterm/app'
import { assessLocalRisk } from './localRisk'

const mockClassify = vi.mocked(ClassifyCommandRisk)

beforeEach(() => {
  mockClassify.mockReset()
})

describe('assessLocalRisk - binding contract', () => {
  it('passes the command through and returns the binding verdict', async () => {
    mockClassify.mockResolvedValue('dangerous')
    await expect(assessLocalRisk('rm -rf /tmp/x')).resolves.toBe('dangerous')
    expect(mockClassify).toHaveBeenCalledWith('rm -rf /tmp/x')

    mockClassify.mockResolvedValue('write')
    await expect(assessLocalRisk('touch /tmp/x')).resolves.toBe('write')

    mockClassify.mockResolvedValue('read')
    await expect(assessLocalRisk('ls -la')).resolves.toBe('read')
  })

  it('empty / non-string input is read without calling the binding', async () => {
    mockClassify.mockResolvedValue('dangerous')
    await expect(assessLocalRisk('')).resolves.toBe('read')
    await expect(assessLocalRisk(null as unknown as string)).resolves.toBe('read')
    await expect(assessLocalRisk(undefined as unknown as string)).resolves.toBe('read')
    expect(mockClassify).not.toHaveBeenCalled()
  })

  it('fails closed to dangerous when the binding errors', async () => {
    mockClassify.mockRejectedValue(new Error('bridge down'))
    await expect(assessLocalRisk('ls -la')).resolves.toBe('dangerous')
  })

  it('fails closed to dangerous on an out-of-union result', async () => {
    mockClassify.mockResolvedValue('risky' as never)
    await expect(assessLocalRisk('ls -la')).resolves.toBe('dangerous')
  })
})
