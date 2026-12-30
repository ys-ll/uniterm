import { Unicode11Addon } from '@xterm/addon-unicode11'
import type { IUnicodeVersionProvider, Terminal } from '@xterm/xterm'

// GBK two-byte symbols below U+3000, where Unicode terminals often
// allocate one cell but traditional Chinese ANSI artwork reserves two.
const doubleCell = /[¤§¨°±·×àáè-êìíòó÷ùúüāēěīńňōūǎǐǒǔǖǘǚǜɑɡˇˉ-ˋ˙Α-ΡΣ-Ωα-ρσ-ωЁА-яё‐–-‖‘’“”‥…‰′″‵※℃℅℉№℡Ⅰ-Ⅻⅰ-ⅹ←-↓↖-↙∈∏∑∕√∝-∠∣∥∧-∫∮∴-∷∽≈≌≒≠≡≤-≧≮≯⊕⊙⊥⊿⌒①-⑩⑴-⒛─-╋═-╳▁-▏▓-▕■□▲△▼▽◆◇○◎●◢-◥★☆☉♀♂]/u

export class BbsUnicodeAddon extends Unicode11Addon {
  override activate(terminal: Terminal) {
    // Unicode11Addon exposes its provider only via register(). Decorate a
    // fresh instance, never the shared table or the terminal's public API.
    super.activate({ unicode: { register(base: IUnicodeVersionProvider) {
      const mapped = (cp: number) => cp >= 0xa4 && cp < 0x3000 && doubleCell.test(String.fromCharCode(cp))
        ? 0x4e00 : cp
      // Delegate property packing and combining behavior to Unicode 11.
      terminal.unicode.register({
        version: '11-bbs',
        wcwidth: cp => base.wcwidth(mapped(cp)),
        charProperties: (cp, preceding) => base.charProperties(mapped(cp), preceding),
      })
    } } } as unknown as Terminal)
  }
}
