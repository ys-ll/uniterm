import { beforeEach, describe, expect, it } from 'vitest'
import { lastKnownViewport, rememberViewport, resetViewportMemory, waitForViewport } from './rdpViewportMemory'

describe('rdpViewportMemory', () => {
  beforeEach(() => resetViewportMemory())

  it('starts empty', () => {
    expect(lastKnownViewport()).toBeNull()
  })

  it('remembers the latest positive size', () => {
    rememberViewport(1000, 600)
    rememberViewport(1730, 990)
    expect(lastKnownViewport()).toEqual({ width: 1730, height: 990 })
  })

  it('ignores the 0x0 of a hidden tab and invalid values', () => {
    rememberViewport(1730, 990)
    rememberViewport(0, 0)
    rememberViewport(NaN, 500)
    rememberViewport(500, -1)
    expect(lastKnownViewport()).toEqual({ width: 1730, height: 990 })
  })
})

describe('waitForViewport', () => {
  beforeEach(() => resetViewportMemory())

  it('returns a size reported while waiting', async () => {
    setTimeout(() => rememberViewport(1730, 990), 30)
    expect(await waitForViewport(500, 10)).toEqual({ width: 1730, height: 990 })
  })

  it('gives up after the timeout', async () => {
    expect(await waitForViewport(60, 10)).toBeNull()
  })
})
