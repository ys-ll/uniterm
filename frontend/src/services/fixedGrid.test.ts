import { expect, it } from 'vitest'
import type { Terminal } from '@xterm/xterm'
import { FixedGridFitAddon } from './fixedGrid'

it('scales glyphs rather than changing columns on hide, restore and resize', () => {
  const host = { clientWidth: 800, clientHeight: 480 }
  const options = { fontSize: 10 }
  const screen = {
    get offsetWidth() { return options.fontSize * 40 },
    get offsetHeight() { return options.fontSize * 24 },
  }
  const element = { parentElement: host, querySelector: () => screen }
  const fit = new FixedGridFitAddon({ element, options } as unknown as Terminal)
  fit.fit()
  expect(options.fontSize).toBe(20)
  host.clientHeight = 0
  fit.fit()
  expect(options.fontSize).toBe(20)
  host.clientHeight = 360
  fit.fit()
  expect(options.fontSize).toBe(15)
})

it('fits a fixed grid at double DPI without clipping glyphs', () => {
  const options = { fontSize: 30 }
  const host = { clientWidth: 1600, clientHeight: 720 }
  const screen = {
    get offsetWidth() { return options.fontSize * 40 },
    get offsetHeight() { return options.fontSize * 24 },
  }
  const element = { ownerDocument: { defaultView: { devicePixelRatio: 2 } }, parentElement: host, querySelector: () => screen }
  const fit = new FixedGridFitAddon({ element, options } as unknown as Terminal)
  fit.fit()
  fit.fit()
  expect(options.fontSize).toBe(30)
  host.clientWidth = 950
  fit.fit()
  expect(screen.offsetWidth).toBeLessThanOrEqual(950)
})
