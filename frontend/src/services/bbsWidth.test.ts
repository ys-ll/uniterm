import { it, expect } from 'vitest'
import { Terminal } from '@xterm/xterm'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { BbsUnicodeAddon } from './bbsWidth'

it.each([false, true])('repaints the 80th column with mixed ANSI art (BBS=%s)', async bbs => {
  const t = new Terminal({ cols: 80, rows: 24, allowProposedApi: true })
  try {
    t.loadAddon(bbs ? new BbsUnicodeAddon() : new Unicode11Addon())
    t.unicode.activeVersion = bbs ? '11-bbs' : '11'
    for (const art of ['│', '▏█◢╱─◆·', '▉◣╲★●┌┘▎▕']) {
      const count = art.length
      const row = '波' + '\x1b[36m' + art + '\x1b[0m' + ' '.repeat(77 - 2 * count) + '|'
      await new Promise<void>(done => t.write('\x1b[H' + 'X'.repeat(80) + '\r' + row, done))
      const line = t.buffer.active.getLine(0)!
      expect(line.getCell(2)?.getWidth()).toBe(bbs ? 2 : 1)
      expect(line.getCell(79 - (bbs ? 0 : count))?.getChars()).toBe('|')
      expect(line.translateToString().includes('X')).toBe(!bbs)
    }
    await new Promise<void>(done => t.write('\x1b[2;1HA\u0301/水木', done))
    expect(t.buffer.active.cursorX).toBe(6)
  } finally { t.dispose() }
})
