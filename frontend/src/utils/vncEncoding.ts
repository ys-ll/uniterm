export type VncEncodingPreference = 'auto' | 'tight' | 'zrle' | 'hextile' | 'raw'

// Standard RFB encoding IDs (matching @novnc/novnc core/encodings.js).
const ENC_RAW = 0
const ENC_COPYRECT = 1
const ENC_RRE = 2
const ENC_HEXTILE = 5
const ENC_ZLIB = 6
const ENC_TIGHT = 7
const ENC_ZRLE = 16
const ENC_JPEG = 21
const ENC_H264 = 50
const ENC_TIGHT_PNG = -260

const IMAGE_ENCODINGS = new Set<number>([
  ENC_H264,
  ENC_TIGHT,
  ENC_TIGHT_PNG,
  ENC_ZRLE,
  ENC_JPEG,
  ENC_HEXTILE,
  ENC_RRE,
  ENC_ZLIB,
  ENC_RAW,
])

/**
 * Reorders or filters the RFB encoding list according to the user's preference
 * while keeping CopyRect, Raw, and all pseudo-encodings (cursor, clipboard,
 * resize, quality/compression levels, etc.) intact.
 */
export function reorderVncEncodings(
  encs: readonly number[],
  preference?: VncEncodingPreference | string,
): number[] {
  const pref = (preference || 'auto').toLowerCase()
  if (pref === 'auto') return [...encs]

  if (pref === 'raw') {
    // Strip compressed image encodings so the server sends Raw (with CopyRect).
    return encs.filter(enc => !IMAGE_ENCODINGS.has(enc) || enc === ENC_RAW)
  }

  let priority: number[]
  switch (pref) {
    case 'tight':
      priority = [ENC_TIGHT, ENC_TIGHT_PNG]
      break
    case 'zrle':
      priority = [ENC_ZRLE]
      break
    case 'hextile':
      priority = [ENC_HEXTILE]
      break
    default:
      return [...encs]
  }

  const prioritized = priority.filter(id => encs.includes(id))
  if (prioritized.length === 0) return [...encs]

  const prioritySet = new Set(prioritized)
  const out: number[] = []
  let inserted = false

  for (const enc of encs) {
    if (prioritySet.has(enc)) continue
    if (!inserted && enc !== ENC_COPYRECT) {
      out.push(...prioritized)
      inserted = true
    }
    out.push(enc)
  }
  if (!inserted) out.push(...prioritized)
  return out
}

export function clampVncLevel(value: unknown, fallback: number): number {
  const n = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(n)) return fallback
  return Math.max(0, Math.min(9, Math.round(n)))
}

/**
 * Wraps a noVNC RFB instance's `_sendEncodings` method so that its
 * `SetEncodings` payload respects `preference`. Returns a restore function.
 */
export function installVncEncoding(
  rfb: any,
  RFBClass: any,
  preference?: VncEncodingPreference | string,
): () => void {
  const pref = (preference || 'auto').toLowerCase()
  if (
    pref === 'auto' ||
    !rfb ||
    typeof rfb._sendEncodings !== 'function' ||
    !RFBClass?.messages ||
    typeof RFBClass.messages.clientEncodings !== 'function'
  ) {
    return () => {}
  }

  const origSendEncodings = rfb._sendEncodings
  const wrapped = function (this: any, ...args: any[]) {
    const origClientEncodings = RFBClass.messages.clientEncodings
    RFBClass.messages.clientEncodings = (sock: any, encs: number[]) => {
      return origClientEncodings.call(
        RFBClass.messages,
        sock,
        reorderVncEncodings(encs, pref),
      )
    }
    try {
      return origSendEncodings.apply(this, args)
    } finally {
      RFBClass.messages.clientEncodings = origClientEncodings
    }
  }

  rfb._sendEncodings = wrapped
  return () => {
    if (rfb._sendEncodings === wrapped) {
      rfb._sendEncodings = origSendEncodings
    }
  }
}
