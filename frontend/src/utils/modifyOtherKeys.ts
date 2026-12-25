// Tracks xterm's modifyOtherKeys mode (XTMODKEYS, CSI > 4 ; Ps m) from the
// session output stream. TUI apps enable it when they want modified keys
// (e.g. shift+enter) delivered as CSI 27 ; mod ; key ~ instead of the plain
// legacy encoding. Only the level is needed by callers: 0 means off.

const SET_MODIFY_OTHER_KEYS = /\x1b\[>4(?:;(\d+))?m/g
// Prefix of an XTMODKEYS sequence that may be split across output chunks.
const INCOMPLETE_MODIFY_OTHER_KEYS = /^\x1b(\[(\>4?(;(\d*)?)?)?)?$/
const MAX_TAIL_LENGTH = 32

export function isConptyShiftEnterFallback(
  event: {
    type: string
    key: string
    shiftKey: boolean
    ctrlKey: boolean
    altKey: boolean
    metaKey: boolean
    isComposing?: boolean
  },
  mode: string,
  platform: string | undefined,
  modifyOtherKeysLevel: number,
): boolean {
  return event.type === 'keydown' &&
    event.key === 'Enter' &&
    event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey &&
    !event.isComposing &&
    mode === 'local' &&
    platform === 'windows' &&
    modifyOtherKeysLevel > 0
}

export class ModifyOtherKeysTracker {
  private _level = 0
  private _tail = ''

  get level(): number {
    return this._level
  }

  feed(chunk: string): number {
    const text = this._tail + chunk
    this._tail = ''
    SET_MODIFY_OTHER_KEYS.lastIndex = 0
    let match: RegExpExecArray | null
    while ((match = SET_MODIFY_OTHER_KEYS.exec(text)) !== null) {
      // An omitted Pv resets modifyOtherKeys to its initial value (0).
      this._level = match[1] === undefined ? 0 : parseInt(match[1], 10)
    }
    const escIndex = text.lastIndexOf('\x1b')
    if (escIndex !== -1) {
      const suffix = text.slice(escIndex)
      if (suffix.length <= MAX_TAIL_LENGTH && INCOMPLETE_MODIFY_OTHER_KEYS.test(suffix)) {
        this._tail = suffix
      }
    }
    return this._level
  }

  reset(): void {
    this._level = 0
    this._tail = ''
  }
}
