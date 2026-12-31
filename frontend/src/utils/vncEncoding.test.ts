import { describe, expect, it, vi } from 'vitest'
import { clampVncLevel, installVncEncoding, reorderVncEncodings } from './vncEncoding'

const DEFAULT_ENCS = [
  1, // CopyRect
  50, // H264
  7, // Tight
  -260, // TightPNG
  16, // ZRLE
  21, // JPEG
  5, // Hextile
  2, // RRE
  6, // Zlib
  0, // Raw
  -26, // QualityLevel6
  -254, // CompressLevel2
  -223, // DesktopSize
  -239, // Cursor
]

describe('reorderVncEncodings', () => {
  it('keeps default list unchanged for auto', () => {
    expect(reorderVncEncodings(DEFAULT_ENCS, 'auto')).toEqual(DEFAULT_ENCS)
    expect(reorderVncEncodings(DEFAULT_ENCS, undefined)).toEqual(DEFAULT_ENCS)
  })

  it('moves Tight and TightPNG right after CopyRect', () => {
    const out = reorderVncEncodings(DEFAULT_ENCS, 'tight')
    expect(out.slice(0, 4)).toEqual([1, 7, -260, 50])
    expect(out).toHaveLength(DEFAULT_ENCS.length)
  })

  it('moves ZRLE right after CopyRect', () => {
    const out = reorderVncEncodings(DEFAULT_ENCS, 'zrle')
    expect(out.slice(0, 3)).toEqual([1, 16, 50])
    expect(out).toHaveLength(DEFAULT_ENCS.length)
  })

  it('moves Hextile right after CopyRect', () => {
    const out = reorderVncEncodings(DEFAULT_ENCS, 'hextile')
    expect(out.slice(0, 3)).toEqual([1, 5, 50])
    expect(out).toHaveLength(DEFAULT_ENCS.length)
  })

  it('strips compressed image encodings for raw while keeping CopyRect, Raw, and pseudo-encodings', () => {
    const out = reorderVncEncodings(DEFAULT_ENCS, 'raw')
    expect(out).toEqual([1, 0, -26, -254, -223, -239])
  })
})

describe('clampVncLevel', () => {
  it('clamps to 0..9 and falls back on non-finite input', () => {
    expect(clampVncLevel(0, 6)).toBe(0)
    expect(clampVncLevel(9, 6)).toBe(9)
    expect(clampVncLevel(-3, 6)).toBe(0)
    expect(clampVncLevel(15, 6)).toBe(9)
    expect(clampVncLevel(undefined, 6)).toBe(6)
    expect(clampVncLevel(NaN, 2)).toBe(2)
  })
})

describe('installVncEncoding', () => {
  it('reorders encodings on _sendEncodings and restores cleanly on dispose', () => {
    const sent: number[][] = []
    const origClientEncodings = vi.fn((_sock: any, encs: number[]) => {
      sent.push(encs)
    })
    const RFBClass = { messages: { clientEncodings: origClientEncodings } }
    const origSend = function (this: any) {
      RFBClass.messages.clientEncodings(this._sock, [...DEFAULT_ENCS])
    }
    const rfb: any = { _sock: {}, _sendEncodings: origSend }

    const restore = installVncEncoding(rfb, RFBClass, 'zrle')
    rfb._sendEncodings()

    expect(sent).toHaveLength(1)
    expect(sent[0].slice(0, 3)).toEqual([1, 16, 50])
    expect(RFBClass.messages.clientEncodings).toBe(origClientEncodings)

    restore()
    expect(rfb._sendEncodings).toBe(origSend)
  })

  it('restores clientEncodings even when _sendEncodings throws', () => {
    const origClientEncodings = vi.fn()
    const RFBClass = { messages: { clientEncodings: origClientEncodings } }
    const rfb: any = {
      _sendEncodings() {
        throw new Error('boom')
      },
    }

    installVncEncoding(rfb, RFBClass, 'hextile')
    expect(() => rfb._sendEncodings()).toThrow('boom')
    expect(RFBClass.messages.clientEncodings).toBe(origClientEncodings)
  })
})
