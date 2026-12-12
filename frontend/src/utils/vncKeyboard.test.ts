import { describe, expect, it, vi } from 'vitest'
import { VncModifierSync, VncNativeKeyboard } from './vncKeyboard'
import type { NativeRdpKey } from './remoteKeyboard'

function key(scancode: number, down: boolean, extra: Partial<NativeRdpKey> = {}): NativeRdpKey {
  return { captureID: 'vnc', scancode, down, ctrl: false, shift: false, meta: false, repeat: false, reset: false, ...extra }
}

describe('VNC native shortcut translation', () => {
  it('sends Alt+Tab and both Windows keys using RFB keysyms', () => {
    const send = vi.fn()
    const keyboard = new VncNativeKeyboard(send)
    for (const scan of [0x38, 0x0f, 0xe05b, 0xe05c]) keyboard.key(key(scan, true))
    expect(send.mock.calls).toEqual([
      [0xffe9, 'AltLeft', true], [0xff09, 'Tab', true],
      [0xffeb, 'MetaLeft', true], [0xffec, 'MetaRight', true],
    ])
  })

  it('keeps repeated keys and their releases paired across modifier changes', () => {
    const send = vi.fn()
    const keyboard = new VncNativeKeyboard(send)
    keyboard.key(key(0xe05b, true))
    keyboard.key(key(0x12, true, { virtualKey: 0x45, shift: true }))
    keyboard.key(key(0x12, true, { virtualKey: 0x45, repeat: true }))
    keyboard.key(key(0xe05b, false))
    keyboard.key(key(0x12, false))
    expect(send.mock.calls.slice(1)).toEqual([
      [0x45, 'KeyE', true], [0x45, 'KeyE', true], [0xffeb, 'MetaLeft', false], [0x45, 'KeyE', false],
    ])
  })

  it('releases held remote shortcut keys once when focus leaves', () => {
    const send = vi.fn()
    const keyboard = new VncNativeKeyboard(send)
    keyboard.key(key(0x38, true))
    keyboard.key(key(0x3e, true))
    send.mockClear()
    keyboard.release()
    keyboard.release()
    expect(send.mock.calls).toEqual([[0xffc1, 'F4', false], [0xffe9, 'AltLeft', false]])
  })

  it('ignores unsupported scan codes', () => {
    const send = vi.fn()
    const keyboard = new VncNativeKeyboard(send)
    keyboard.key(key(0, true))
    keyboard.release()
    expect(send).not.toHaveBeenCalled()
  })
})

describe('VNC DOM modifier synchronization', () => {
  function createSync() {
    const held = new Set<string>()
    const calls: Array<[number, string, boolean]> = []
    const sync = new VncModifierSync(
      code => held.has(code),
      (keysym, code, down) => {
        if (down) held.add(code)
        else held.delete(code)
        calls.push([keysym, code, down])
      },
    )
    return { held, calls, sync }
  }

  it('does nothing when Shift or Control is already held', () => {
    const { held, calls, sync } = createSync()
    held.add('ShiftLeft')
    sync.beforeKeyDown({ code: 'Digit2', shiftKey: true, ctrlKey: false })
    sync.afterKeyUp({ code: 'Digit2', shiftKey: true, ctrlKey: false })
    sync.afterKeyUp({ code: 'ShiftLeft', shiftKey: false, ctrlKey: false })
    expect(calls).toEqual([])
  })

  it('synthesizes ShiftLeft for Shift+2 when Shift keydown was missed and releases on Shift keyup', () => {
    const { calls, sync } = createSync()
    sync.beforeKeyDown({ code: 'Digit2', shiftKey: true, ctrlKey: false })
    sync.afterKeyUp({ code: 'Digit2', shiftKey: true, ctrlKey: false })
    expect(calls).toEqual([[0xffe1, 'ShiftLeft', true]])
    sync.afterKeyUp({ code: 'ShiftLeft', shiftKey: false, ctrlKey: false })
    expect(calls).toEqual([
      [0xffe1, 'ShiftLeft', true],
      [0xffe1, 'ShiftLeft', false],
    ])
  })

  it('synthesizes ControlLeft for Ctrl+C and releases when ctrlKey clears on keyup', () => {
    const { calls, sync } = createSync()
    sync.beforeKeyDown({ code: 'KeyC', shiftKey: false, ctrlKey: true })
    sync.afterKeyUp({ code: 'KeyC', shiftKey: false, ctrlKey: false })
    expect(calls).toEqual([
      [0xffe3, 'ControlLeft', true],
      [0xffe3, 'ControlLeft', false],
    ])
  })

  it('releases synthesized ShiftLeft if a subsequent keydown arrives without shiftKey', () => {
    const { calls, sync } = createSync()
    sync.beforeKeyDown({ code: 'KeyA', shiftKey: true, ctrlKey: false })
    sync.beforeKeyDown({ code: 'KeyB', shiftKey: false, ctrlKey: false })
    expect(calls).toEqual([
      [0xffe1, 'ShiftLeft', true],
      [0xffe1, 'ShiftLeft', false],
    ])
  })

  it('clears synthesized state on reset without double-releasing', () => {
    const { held, calls, sync } = createSync()
    sync.beforeKeyDown({ code: 'Digit2', shiftKey: true, ctrlKey: false })
    held.clear()
    sync.reset()
    calls.length = 0
    sync.afterKeyUp({ code: 'ShiftLeft', shiftKey: false, ctrlKey: false })
    expect(calls).toEqual([])
  })
})
