import { beforeEach, describe, expect, it, vi } from 'vitest'

const init = vi.fn<() => Promise<void>>()

vi.mock('@ys-ll/ironrdp-wasm', () => ({ default: () => init(), setup: vi.fn() }))

describe('loadWasm', () => {
  beforeEach(() => {
    vi.resetModules()
    init.mockReset()
  })

  it('initializes the engine once when several tabs connect at the same time', async () => {
    init.mockImplementation(() => new Promise(resolve => setTimeout(resolve, 10)))
    const { loadWasm } = await import('./rdpWasm')

    const [first, second] = await Promise.all([loadWasm(), loadWasm()])

    expect(init).toHaveBeenCalledTimes(1)
    expect(second).toBe(first)
  })

  it('retries after a failed load', async () => {
    init.mockRejectedValueOnce(new Error('fetch failed')).mockResolvedValue()
    const { loadWasm } = await import('./rdpWasm')

    await expect(loadWasm()).rejects.toThrow('fetch failed')
    await loadWasm()

    expect(init).toHaveBeenCalledTimes(2)
  })
})
