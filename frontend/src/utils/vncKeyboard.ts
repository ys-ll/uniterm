import { REMOTE_KEY_SCANCODES } from './remoteKeyboard'
import type { NativeRdpKey } from './remoteKeyboard'

const codes = Object.fromEntries(Object.entries(REMOTE_KEY_SCANCODES).map(([code, scan]) => [scan, code]))
const special: Record<string, number> = {
  AltLeft: 0xffe9, AltRight: 0xffea, ControlLeft: 0xffe3, ControlRight: 0xffe4,
  ShiftLeft: 0xffe1, ShiftRight: 0xffe2, MetaLeft: 0xffeb, MetaRight: 0xffec,
  Tab: 0xff09, Escape: 0xff1b, Enter: 0xff0d, Backspace: 0xff08, Space: 0x20,
  ArrowUp: 0xff52, ArrowDown: 0xff54, ArrowLeft: 0xff51, ArrowRight: 0xff53,
  Home: 0xff50, End: 0xff57, Insert: 0xff63, Delete: 0xffff,
  PageUp: 0xff55, PageDown: 0xff56, ContextMenu: 0xff67, NumpadEnter: 0xff8d,
  CapsLock: 0xffe5, NumLock: 0xff7f, ScrollLock: 0xff14, PrintScreen: 0xff61,
  NumpadMultiply: 0xffaa, NumpadAdd: 0xffab, NumpadSubtract: 0xffad,
  NumpadDecimal: 0xffae, NumpadDivide: 0xffaf,
}
const punctuation: Record<string, string> = {
  Minus: '-_', Equal: '=+', BracketLeft: '[{', BracketRight: ']}',
  Backslash: '\\|', Semicolon: ';:', Quote: '\'"', Backquote: '`~',
  Comma: ',<', Period: '.>', Slash: '/?', IntlBackslash: '\\|',
}

function nativeKey(event: NativeRdpKey): { code: string; keysym: number } | null {
  const code = codes[event.scancode]
  if (!code) return null
  const vk = event.virtualKey ?? 0
  if (vk >= 0x41 && vk <= 0x5a) return { code, keysym: vk + (event.shift ? 0 : 32) }
  let keysym = special[code]
  if (keysym === undefined && /^F\d+$/.test(code)) keysym = 0xffbe + Number(code.slice(1)) - 1
  if (keysym === undefined && /^Key[A-Z]$/.test(code)) keysym = (event.shift ? code[3] : code[3].toLowerCase()).charCodeAt(0)
  if (keysym === undefined && /^Digit\d$/.test(code)) keysym = (event.shift ? ')!@#$%^&*('[Number(code[5])] : code[5]).charCodeAt(0)
  if (keysym === undefined && /^Numpad\d$/.test(code)) keysym = 0xffb0 + Number(code[6])
  if (keysym === undefined && punctuation[code]) keysym = punctuation[code].charCodeAt(event.shift ? 1 : 0)
  return { code, keysym: keysym ?? 0 }
}

export class VncNativeKeyboard {
  private pressed = new Map<number, { code: string; keysym: number }>()

  constructor(private readonly send: (keysym: number, code: string, down: boolean) => void) {}

  key(event: NativeRdpKey) {
    const key = this.pressed.get(event.scancode) ?? nativeKey(event)
    if (!key) return
    if (event.down) this.pressed.set(event.scancode, key)
    else this.pressed.delete(event.scancode)
    this.send(key.keysym, key.code, event.down)
  }

  release() {
    for (const key of Array.from(this.pressed.values()).reverse()) this.send(key.keysym, key.code, false)
    this.pressed.clear()
  }
}

type ModifierSpec = {
  flag: 'shiftKey' | 'ctrlKey'
  left: string
  right: string
  keysym: number
}

const SYNC_MODIFIERS: readonly ModifierSpec[] = [
  { flag: 'shiftKey', left: 'ShiftLeft', right: 'ShiftRight', keysym: 0xffe1 },
  { flag: 'ctrlKey', left: 'ControlLeft', right: 'ControlRight', keysym: 0xffe3 },
]

const SYNC_MODIFIER_CODES = new Set(SYNC_MODIFIERS.flatMap(m => [m.left, m.right]))

export type VncModifierKeyEvent = Pick<KeyboardEvent, 'code' | 'shiftKey' | 'ctrlKey'>

/**
 * Keeps remote Shift/Control state in sync with DOM KeyboardEvent modifier flags
 * when a standalone modifier keydown was missed (e.g. held before focus or dropped
 * by macOS/IME). Without this, QEMU/KVM servers using QEMUExtendedKeyEvent ignore
 * keysyms and interpret bare scancodes, turning Shift+2 into '2' and Ctrl+C into 'c'.
 */
export class VncModifierSync {
  private synthesized = new Set<string>()

  constructor(
    private readonly isHeld: (code: string) => boolean,
    private readonly send: (keysym: number, code: string, down: boolean) => void,
  ) {}

  beforeKeyDown(event: VncModifierKeyEvent) {
    if (SYNC_MODIFIER_CODES.has(event.code)) {
      this.synthesized.delete(event.code)
      return
    }
    for (const mod of SYNC_MODIFIERS) {
      const want = event[mod.flag]
      const held = this.isHeld(mod.left) || this.isHeld(mod.right)
      if (want && !held) {
        this.synthesized.add(mod.left)
        this.send(mod.keysym, mod.left, true)
      } else if (!want && this.synthesized.has(mod.left)) {
        this.synthesized.delete(mod.left)
        this.send(mod.keysym, mod.left, false)
      }
    }
  }

  afterKeyUp(event: VncModifierKeyEvent) {
    for (const mod of SYNC_MODIFIERS) {
      if (!this.synthesized.has(mod.left)) continue
      if (event.code === mod.left || event.code === mod.right || !event[mod.flag]) {
        this.synthesized.delete(mod.left)
        this.send(mod.keysym, mod.left, false)
      }
    }
  }

  isModifierCode(code: string): boolean {
    return SYNC_MODIFIER_CODES.has(code)
  }

  reset() {
    this.synthesized.clear()
  }
}
