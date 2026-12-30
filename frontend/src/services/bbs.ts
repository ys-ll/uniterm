import { FitAddon } from '@xterm/addon-fit'
import type { Terminal, ITerminalOptions, ITerminalInitOnlyOptions } from '@xterm/xterm'

export function bbsFontFamily(name?: string) {
  const family = name?.trim()
  const fallback = 'NSimSun, "新宋体", monospace'
  if (!family || family === 'NSimSun' || !/^[\p{L}\p{N} ._-]+$/u.test(family)) return fallback
  return `"${family}", ${fallback}`
}

export const bbsOptions: ITerminalOptions & ITerminalInitOnlyOptions = {
  cols: 80, rows: 24, scrollback: 0, minimumContrastRatio: 1,
  allowTransparency: false, drawBoldTextInBrightColors: true,
  fontFamily: bbsFontFamily(), fontWeight: 400,
  theme: {
    background: '#000000', foreground: '#c0c0c0', cursor: '#ffffff',
    black: '#000000', red: '#800000', green: '#008000', yellow: '#808000',
    blue: '#000080', magenta: '#800080', cyan: '#008080', white: '#c0c0c0',
    brightBlack: '#808080', brightRed: '#ff0000', brightGreen: '#00ff00', brightYellow: '#ffff00',
    brightBlue: '#0000ff', brightMagenta: '#ff00ff', brightCyan: '#00ffff', brightWhite: '#ffffff',
  },
}

// The server owns a fixed grid. Measure xterm's actual screen, not the
// surrounding viewport, which may include padding or a scrollbar.
export class BbsFitAddon extends FitAddon {
  private last = ''
  constructor(private readonly term: Terminal, private readonly aspect = '8:15') { super() }

  override fit() {
    const root = this.term.element
    const host = root?.parentElement
    const screen = root?.querySelector<HTMLElement>('.xterm-screen')
    if (!host || !screen || !host.clientWidth || !host.clientHeight) return
    const opts = this.term.options
    const dpr = root?.ownerDocument?.defaultView?.devicePixelRatio || 1
    const rowUnits = this.aspect === '8:16' ? 16 : this.aspect === '8:14' ? 14 : 15
    const key = () => [host.clientWidth, host.clientHeight, screen.offsetWidth, screen.offsetHeight, opts.fontSize, dpr, opts.fontFamily].join(':')
    if (this.last === key()) return
    // Correct rounding after xterm snaps each cell to device pixels.
    for (let step = 0; step < 8; step++) {
      const h = screen.offsetHeight
      if (!screen.offsetWidth || !h) return
      // DOM renderer adds letterSpacing in device pixels. Widen narrow cells
      // without reducing line height or squeezing adjacent glyphs together.
      if (this.aspect !== 'auto') {
        const current = opts.letterSpacing ?? 0
        const delta = (h / 24 * 8 / rowUnits - screen.offsetWidth / 80) * dpr
        const spacing = Math.max(0, current + Math.round(delta))
        if (spacing !== current) opts.letterSpacing = spacing
      }
      const w = screen.offsetWidth
      const size = opts.fontSize ?? 13
      const ratio = Math.min(host.clientWidth / w, host.clientHeight / h)
      const next = Math.max(1, Math.min(120, Math.floor(size * ratio)))
      if (next === size || (step && ratio >= 1)) break
      if (step === 7) break
      opts.fontSize = next
    }
    this.last = key()
  }
}
