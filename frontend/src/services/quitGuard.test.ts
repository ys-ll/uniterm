import { beforeEach, describe, expect, it, vi } from 'vitest'

const { flushForQuit, warning, error } = vi.hoisted(() => ({
  flushForQuit: vi.fn(),
  warning: vi.fn(),
  error: vi.fn(),
}))
vi.mock('element-plus', () => ({ ElMessage: { warning, error } }))
vi.mock('../i18n', () => ({ t: (key: string) => key }))
vi.mock('../stores/aiStore', () => ({ useAIStore: () => ({ flushForQuit }) }))

import { flushAIForExit } from './quitGuard'

describe('flushAIForExit', () => {
  beforeEach(() => {
    flushForQuit.mockReset()
    warning.mockReset()
    error.mockReset()
  })

  it('allows exit when history is flushed', async () => {
    flushForQuit.mockResolvedValue('ok')
    expect(await flushAIForExit()).toBe(true)
    expect(warning).not.toHaveBeenCalled()
    expect(error).not.toHaveBeenCalled()
  })

  it('blocks exit while an agent is busy', async () => {
    flushForQuit.mockResolvedValue('busy')
    expect(await flushAIForExit()).toBe(false)
    expect(warning).toHaveBeenCalledWith('ai.quitBusy')
    expect(error).not.toHaveBeenCalled()
  })

  it('blocks exit when saving failed', async () => {
    flushForQuit.mockResolvedValue('failed')
    expect(await flushAIForExit()).toBe(false)
    expect(error).toHaveBeenCalledWith('ai.quitUnsaved')
  })
})
