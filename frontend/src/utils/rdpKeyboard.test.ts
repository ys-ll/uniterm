import { describe, expect, it } from 'vitest'
import { REMOTE_KEY_SCANCODES } from './remoteKeyboard'
import { RdpKeyboard } from './rdpKeyboard'
import type { RdpKeyInput } from './rdpKeyboard'

const key = (scancode: number, down: boolean, extra: Partial<RdpKeyInput> = {}): RdpKeyInput => ({
  scancode,
  down,
  ...extra,
})

describe('RdpKeyboard macOS Command mapping', () => {
  it('maps Cmd+V to an ordered Ctrl+V paste transaction with no Meta', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })

  it('maps right Command to ControlRight for the shortcut pair', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaRight, true, { meta: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlRight, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaRight, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlRight, down: false },
    ])
  })

  it('maps Command+C/X/A/Z/F/W to Ctrl chords without paste', () => {
    for (const code of ['KeyC', 'KeyX', 'KeyA', 'KeyZ', 'KeyF', 'KeyW']) {
      const kb = new RdpKeyboard({ mac: true })
      expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
      expect(kb.key(key(REMOTE_KEY_SCANCODES[code], true, { meta: true }))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
        { scancode: REMOTE_KEY_SCANCODES[code], down: true },
      ])
      expect(kb.key(key(REMOTE_KEY_SCANCODES[code], false))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES[code], down: false },
      ])
      expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
      ])
    }
  })

  it('preserves Command-as-Windows for Cmd+Tab', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Tab, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.Tab, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Tab, false, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Tab, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])
  })

  it('emits a Meta tap for a bare Command press and release', () => {
    const left = new RdpKeyboard({ mac: true })
    expect(left.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(left.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])

    const right = new RdpKeyboard({ mac: true })
    expect(right.key(key(REMOTE_KEY_SCANCODES.MetaRight, true, { meta: true }))).toEqual([])
    expect(right.key(key(REMOTE_KEY_SCANCODES.MetaRight, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaRight, down: true },
      { scancode: REMOTE_KEY_SCANCODES.MetaRight, down: false },
    ])
  })

  it('flushes a pending Command as Meta down and releases it once', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.flushPendingCommand()).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(kb.flushPendingCommand()).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
    ])
    expect(kb.flushPendingCommand()).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyQ, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyQ, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyQ, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyQ, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([])
  })

  it('refcounts Cmd+Ctrl aliases until the last Ctrl source is released in either order', () => {
    for (const ctrlReleasedFirst of [true, false]) {
      const kb = new RdpKeyboard({ mac: true })
      expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
      expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true, meta: true }))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      ])
      expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { ctrl: true, meta: true }))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
      ])
      expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false, { ctrl: true, meta: true }))).toEqual([
        { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      ])
      if (ctrlReleasedFirst) {
        expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false, { meta: true }))).toEqual([])
        expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
          { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
        ])
      } else {
        expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false, { ctrl: true }))).toEqual([])
        expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([
          { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
        ])
      }
    }
  })
})

describe('RdpKeyboard missed modifiers and repeat handling', () => {
  it('maps a missed Command keydown on V to Ctrl+V and releases on V up', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true, ctrl: false }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })

  it('synthesizes and releases missed Ctrl on Ctrl+V', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })

  it('synthesizes and releases missed Shift on Shift+Insert', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, true, { shift: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, false, { shift: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: false },
    ])
  })

  it('synthesizes a missed Meta flag without treating Win+V as paste on non-mac', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true, ctrl: false }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])
  })

  it('synthesizes a missed Meta flag for non-shortcut keys on mac', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyQ, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyQ, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyQ, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyQ, down: false },
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])
  })

  it('removes a synthetic modifier on the next keydown and keeps a Command chord Ctrl', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, true, { shift: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyB, true))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: false },
      { scancode: REMOTE_KEY_SCANCODES.KeyB, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyB, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyB, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: false },
    ])

    const chord = new RdpKeyboard({ mac: true })
    expect(chord.key(key(REMOTE_KEY_SCANCODES.KeyC, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyC, down: true },
    ])
    expect(chord.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true, ctrl: false }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(chord.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(chord.key(key(REMOTE_KEY_SCANCODES.KeyC, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyC, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })

  it('emits nothing for repeated modifiers and does not re-paste on key repeats', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true, repeat: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true, repeat: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])

    const ctrl = new RdpKeyboard({ mac: false })
    expect(ctrl.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
    ])
    expect(ctrl.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true, repeat: true }))).toEqual([])
    expect(ctrl.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true }))).toEqual([])
    expect(ctrl.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })
})

describe('RdpKeyboard non-mac and paste helper behavior', () => {
  it('keeps Windows Win and Win+V unchanged and not paste', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true, ctrl: false }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.MetaLeft, down: false },
    ])
  })

  it('maps Windows Ctrl+V and Shift+Insert with paste', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])

    expect(kb.key(key(REMOTE_KEY_SCANCODES.ShiftLeft, true, { shift: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, true, { shift: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ShiftLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ShiftLeft, down: false },
    ])
  })

  it('does not mark bare V or Insert as paste', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, true))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.Insert, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.Insert, down: false },
    ])
  })

  it('returns a state-aware pasteShortcut transaction and preserves held Ctrl', () => {
    const free = new RdpKeyboard({ mac: false })
    expect(free.pasteShortcut()).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
    expect(free.key(key(REMOTE_KEY_SCANCODES.KeyA, true))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: true },
    ])

    const held = new RdpKeyboard({ mac: false })
    expect(held.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
    ])
    expect(held.pasteShortcut()).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(held.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])

    const heldRight = new RdpKeyboard({ mac: false })
    expect(heldRight.key(key(REMOTE_KEY_SCANCODES.ControlRight, true, { ctrl: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlRight, down: true },
    ])
    expect(heldRight.pasteShortcut()).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
    ])
    expect(heldRight.key(key(REMOTE_KEY_SCANCODES.ControlRight, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlRight, down: false },
    ])
  })

  it('resets silently and leaves no held state or pending Command', () => {
    const kb = new RdpKeyboard({ mac: true })
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, true, { meta: true }))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, true, { ctrl: true, meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, true, { ctrl: true, meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: true },
    ])
    expect(kb.reset()).toBeUndefined()
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, false))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.MetaLeft, false))).toEqual([])
    expect(kb.flushPendingCommand()).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, true, { meta: true }))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: true },
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: true, paste: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyV, down: false },
      { scancode: REMOTE_KEY_SCANCODES.ControlLeft, down: false },
    ])
  })

  it('ignores unknown scancodes and stray keyups', () => {
    const kb = new RdpKeyboard({ mac: false })
    expect(kb.key(key(0x1234, true))).toEqual([])
    expect(kb.key(key(0x1234, false))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyV, false))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.ControlLeft, false))).toEqual([])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, true))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: true },
    ])
    expect(kb.key(key(REMOTE_KEY_SCANCODES.KeyA, false))).toEqual([
      { scancode: REMOTE_KEY_SCANCODES.KeyA, down: false },
    ])
  })
})
