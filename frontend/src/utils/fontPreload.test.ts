import { describe, it, expect, vi, afterEach } from 'vitest'
import { splitFontFamilies, ensureFontsLoaded } from './fontPreload'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('splitFontFamilies', () => {
  it('splits a stack, strips quotes and drops generics', () => {
    expect(splitFontFamilies('"JetBrains Mono Variable", Consolas, monospace'))
      .toEqual(['JetBrains Mono Variable', 'Consolas'])
  })

  it('handles bare names and empty input', () => {
    expect(splitFontFamilies('Fira Code')).toEqual(['Fira Code'])
    expect(splitFontFamilies('')).toEqual([])
    expect(splitFontFamilies('monospace')).toEqual([])
  })
})

describe('ensureFontsLoaded', () => {
  function stubFonts(load: ReturnType<typeof vi.fn>) {
    vi.stubGlobal('document', { fonts: { load } })
  }

  it('requests each family in the stack with a size/weight shorthand', async () => {
    const load = vi.fn(() => Promise.resolve([]))
    stubFonts(load)
    await ensureFontsLoaded('"JetBrains Mono Variable", Consolas, monospace', 13, 400)
    // Consolas is a real family (just not installed as a webfont) — loading
    // it is a legitimate no-op, only CSS generics are filtered.
    expect(load).toHaveBeenCalledTimes(2)
    expect(load).toHaveBeenCalledWith('400 13px "JetBrains Mono Variable"')
    expect(load).toHaveBeenCalledWith('400 13px "Consolas"')
  })

  it('caches faces: a repeated request does not call load again', async () => {
    const load = vi.fn(() => Promise.resolve([]))
    stubFonts(load)
    await ensureFontsLoaded('Cache Probe One', 13, 400)
    await ensureFontsLoaded('Cache Probe One', 13, 400)
    expect(load).toHaveBeenCalledOnce()
  })

  it('swallows load failures but lets a later call retry the face', async () => {
    let fail = true
    const load = vi.fn(() => (fail ? Promise.reject(new Error('offline')) : Promise.resolve([])))
    stubFonts(load)
    await ensureFontsLoaded('Retry Probe', 13, 400)
    expect(load).toHaveBeenCalledOnce()
    fail = false
    await ensureFontsLoaded('Retry Probe', 13, 400)
    expect(load).toHaveBeenCalledTimes(2)
  })

  it('resolves without touching anything when the FontFaceSet API is missing', async () => {
    vi.stubGlobal('document', {})
    await expect(ensureFontsLoaded('JetBrains Mono Variable', 13, 400)).resolves.toBeUndefined()
  })
})
