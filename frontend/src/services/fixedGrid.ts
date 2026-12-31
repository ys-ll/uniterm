import { FitAddon } from '@xterm/addon-fit'
import type { Terminal } from '@xterm/xterm'

// Scale the font so a fixed grid (e.g. the 80x24 grid traditional BBS
// servers assume) fits the pane. Unlike FitAddon this never changes cols or
// rows; the server owns the grid and the glyphs scale around it. Measure
// xterm's actual screen, not the surrounding viewport, which may include
// padding or a scrollbar.
export class FixedGridFitAddon extends FitAddon {
  private last = ''
  constructor(private readonly term: Terminal) { super() }

  override fit() {
    const root = this.term.element
    const host = root?.parentElement
    const screen = root?.querySelector<HTMLElement>('.xterm-screen')
    if (!host || !screen || !host.clientWidth || !host.clientHeight) return
    const opts = this.term.options
    const key = () => [host.clientWidth, host.clientHeight, screen.offsetWidth, screen.offsetHeight, opts.fontSize, opts.fontFamily].join(':')
    if (this.last === key()) return
    // Iterate because xterm snaps each cell to whole pixels after a font-size
    // change; the first estimate can leave the grid a little over the pane.
    for (let step = 0; step < 8; step++) {
      const w = screen.offsetWidth
      const h = screen.offsetHeight
      if (!w || !h) return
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
