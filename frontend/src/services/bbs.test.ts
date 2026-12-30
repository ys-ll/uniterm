import { expect, it } from 'vitest'
import type { Terminal } from '@xterm/xterm'
import { BbsFitAddon, bbsOptions, bbsFontFamily } from './bbs'

it('uses an opaque classic palette and a fixed BBS grid', () => {
  expect(bbsOptions).toMatchObject({ cols: 80, rows: 24, minimumContrastRatio: 1,
    theme: { background: '#000000', blue: '#000080' } })
})

it('scales glyphs rather than changing columns on hide, restore and resize', () => {
  const host = { clientWidth: 800, clientHeight: 480 }
  const options = { fontSize: 10 }
  const screen = {
    get offsetWidth() { return options.fontSize * 40 },
    get offsetHeight() { return options.fontSize * 24 },
  }
  const element = { parentElement: host, querySelector: () => screen }
  const fit = new BbsFitAddon({ element, options } as unknown as Terminal)
  fit.fit()
  expect(options.fontSize).toBe(20)
  host.clientHeight = 0
  fit.fit()
  expect(options.fontSize).toBe(20)
  host.clientHeight = 360
  fit.fit()
  expect(options.fontSize).toBe(15)
})

it('defaults to NSimSun and accepts individual installed font names', () => {
  expect(bbsFontFamily()).toMatch(/^NSimSun,/)
  expect(bbsFontFamily('Sarasa Mono SC')).toMatch(/^"Sarasa Mono SC", NSimSun/)
  expect(bbsFontFamily('Consolas')).toMatch(/^"Consolas", NSimSun/)
  expect(bbsFontFamily('invalid;')).toBe(bbsFontFamily())
})

it.each([['8:15', 2], ['8:16', 0], ['8:14', 4], ['auto', 0]] as const)(
  'fits %s at double DPI without clipping glyphs', (aspect, spacing) => {
    const options = { fontSize: 30, letterSpacing: 0 }
    const host = { clientWidth: 1600, clientHeight: 720 }
    const screen = {
      get offsetWidth() { return (options.fontSize + options.letterSpacing) * 40 },
      get offsetHeight() { return options.fontSize * 24 },
    }
    const element = { ownerDocument: { defaultView: { devicePixelRatio: 2 } }, parentElement: host, querySelector: () => screen }
    const fit = new BbsFitAddon({ element, options } as unknown as Terminal, aspect)
    fit.fit()
    fit.fit()
    expect(options.letterSpacing).toBe(spacing)
    host.clientWidth = 950
    fit.fit()
    expect(screen.offsetWidth).toBeLessThanOrEqual(950)
  })
