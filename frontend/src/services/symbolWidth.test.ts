import { it, expect } from 'vitest'
import { Terminal } from '@xterm/xterm'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { LegacyDoubleWidthAddon, LEGACY_DOUBLE_WIDTH_VERSION } from './symbolWidth'

it.each([false, true])('repaints the 80th column with mixed ANSI art (legacy double-width=%s)', async legacy => {
  const t = new Terminal({ cols: 80, rows: 24, allowProposedApi: true })
  try {
    t.loadAddon(legacy ? new LegacyDoubleWidthAddon() : new Unicode11Addon())
    t.unicode.activeVersion = legacy ? LEGACY_DOUBLE_WIDTH_VERSION : '11'
    for (const art of ['│', '▏█◢╱─◆·', '▉◣╲★●┌┘▎▕']) {
      const count = art.length
      const row = '波' + '\x1b[36m' + art + '\x1b[0m' + ' '.repeat(77 - 2 * count) + '|'
      await new Promise<void>(done => t.write('\x1b[H' + 'X'.repeat(80) + '\r' + row, done))
      const line = t.buffer.active.getLine(0)!
      expect(line.getCell(2)?.getWidth()).toBe(legacy ? 2 : 1)
      expect(line.getCell(79 - (legacy ? 0 : count))?.getChars()).toBe('|')
      expect(line.translateToString().includes('X')).toBe(!legacy)
    }
    await new Promise<void>(done => t.write('\x1b[2;1HA\u0301/水木', done))
    expect(t.buffer.active.cursorX).toBe(6)
  } finally { t.dispose() }
})
