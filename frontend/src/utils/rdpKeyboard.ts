import { REMOTE_KEY_SCANCODES } from './remoteKeyboard'
import type { NativeRdpKey } from './remoteKeyboard'

export type RdpKeyInput = Pick<NativeRdpKey, 'scancode' | 'down'> &
  Partial<Pick<NativeRdpKey, 'repeat' | 'ctrl' | 'shift' | 'meta'>>

export type RdpKeyAction = {
  scancode: number
  down: boolean
  paste?: true
}

type ModifierAxis = 'ctrl' | 'shift' | 'meta'

type ModifierSource = {
  axis: ModifierAxis
  target: number
}

const SCAN = REMOTE_KEY_SCANCODES
const KNOWN_SCANCODES = new Set(Object.values(SCAN))
const SHORTCUT_SCANCODES = new Set([
  SCAN.KeyC, SCAN.KeyX, SCAN.KeyV, SCAN.KeyA, SCAN.KeyZ, SCAN.KeyF, SCAN.KeyW,
])
const COMMAND_SCANCODES = new Set([SCAN.MetaLeft, SCAN.MetaRight])
const AXES: readonly ModifierAxis[] = ['ctrl', 'shift', 'meta']
const SYNTH_TARGET: Record<ModifierAxis, number> = {
  ctrl: SCAN.ControlLeft,
  shift: SCAN.ShiftLeft,
  meta: SCAN.MetaLeft,
}
const PHYSICAL_MODIFIERS: Record<number, ModifierAxis> = {
  [SCAN.ControlLeft]: 'ctrl',
  [SCAN.ControlRight]: 'ctrl',
  [SCAN.ShiftLeft]: 'shift',
  [SCAN.ShiftRight]: 'shift',
  [SCAN.MetaLeft]: 'meta',
  [SCAN.MetaRight]: 'meta',
}

type CommandState = 'pending' | 'meta' | 'ctrl'

/** RDP-only keyboard translation state machine.
 *
 * macOS buffers physical Command so Cmd+C/X/V/A/Z/F/W can become remote Ctrl
 * chords while every other Command chord stays the Windows key. Physical
 * modifier sources are reference-counted against synthetic modifiers so a
 * missed modifier keydown cannot stick and a real hold is never released early.
 */
export class RdpKeyboard {
  private readonly mac: boolean
  private sources = new Map<string, ModifierSource>()
  private commandStates = new Map<number, CommandState>()
  private pendingCommands: number[] = []
  private heldKeys = new Set<number>()

  constructor(options: { mac: boolean }) {
    this.mac = options.mac
  }

  key(input: RdpKeyInput): RdpKeyAction[] {
    const scan = input.scancode
    if (!KNOWN_SCANCODES.has(scan)) return []
    const repeat = !!input.repeat
    const physicalAxis = PHYSICAL_MODIFIERS[scan]
    if (physicalAxis) {
      if (repeat) return []
      if (this.mac && COMMAND_SCANCODES.has(scan)) {
        return input.down ? this.commandDown(scan) : this.commandUp(scan)
      }
      return input.down ? this.modifierKeyDown(scan, physicalAxis) : this.modifierKeyUp(scan, physicalAxis)
    }
    return input.down ? this.nonModifierDown(input, repeat) : this.nonModifierUp(input)
  }

  pasteShortcut(): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    const ctrlHeld = this.axisHeld('ctrl')
    if (!ctrlHeld) actions.push({ scancode: SCAN.ControlLeft, down: true })
    actions.push({ scancode: SCAN.KeyV, down: true, paste: true })
    actions.push({ scancode: SCAN.KeyV, down: false })
    if (!ctrlHeld) actions.push({ scancode: SCAN.ControlLeft, down: false })
    return actions
  }

  flushPendingCommand(): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    const pending = this.pendingCommands
    this.pendingCommands = []
    for (const scan of pending) {
      this.commandStates.set(scan, 'meta')
      actions.push(...this.addSource(`cmd:${scan}`, 'meta', scan))
    }
    return actions
  }

  reset(): void {
    this.sources.clear()
    this.commandStates.clear()
    this.pendingCommands = []
    this.heldKeys.clear()
  }

  private nonModifierDown(input: RdpKeyInput, repeat: boolean): RdpKeyAction[] {
    const scan = input.scancode
    const shortcutKey = SHORTCUT_SCANCODES.has(scan)
    const pending = this.pendingCommands.length > 0
    const commandShortcut = this.mac && shortcutKey && (pending || (!!input.meta && !this.hasCommandMeta()))
    const actions: RdpKeyAction[] = []
    if (this.mac && pending) actions.push(...this.resolvePendingCommand(shortcutKey))
    const axes = {
      ctrl: !!input.ctrl || commandShortcut,
      shift: !!input.shift,
      meta: (!!input.meta && !commandShortcut) || this.hasCommandMeta(),
    }
    actions.push(...this.reconcileSynthetic(axes))
    const paste = !repeat && ((axes.ctrl && scan === SCAN.KeyV) || (axes.shift && scan === SCAN.Insert))
    const action: RdpKeyAction = { scancode: scan, down: true }
    if (paste) action.paste = true
    actions.push(action)
    this.heldKeys.add(scan)
    return actions
  }

  private nonModifierUp(input: RdpKeyInput): RdpKeyAction[] {
    const scan = input.scancode
    const actions: RdpKeyAction[] = []
    if (this.heldKeys.has(scan)) {
      this.heldKeys.delete(scan)
      actions.push({ scancode: scan, down: false })
    }
    if (this.heldKeys.size === 0) actions.push(...this.releaseSynthetic())
    return actions
  }

  private resolvePendingCommand(shortcut: boolean): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    const pending = this.pendingCommands
    this.pendingCommands = []
    for (const scan of pending) {
      if (shortcut) {
        this.commandStates.set(scan, 'ctrl')
        const target = scan === SCAN.MetaLeft ? SCAN.ControlLeft : SCAN.ControlRight
        actions.push(...this.addSource(`cmd:${scan}`, 'ctrl', target))
      } else {
        this.commandStates.set(scan, 'meta')
        actions.push(...this.addSource(`cmd:${scan}`, 'meta', scan))
      }
    }
    return actions
  }

  private commandDown(scan: number): RdpKeyAction[] {
    if (this.commandStates.has(scan)) return []
    this.commandStates.set(scan, 'pending')
    this.pendingCommands.push(scan)
    return []
  }

  private commandUp(scan: number): RdpKeyAction[] {
    const state = this.commandStates.get(scan)
    if (!state) {
      return [...this.removeSource('synth:ctrl'), ...this.removeSource('synth:meta')]
    }
    this.commandStates.delete(scan)
    if (state === 'pending') {
      const index = this.pendingCommands.indexOf(scan)
      if (index >= 0) this.pendingCommands.splice(index, 1)
      return [
        { scancode: scan, down: true },
        { scancode: scan, down: false },
      ]
    }
    return this.removeSource(`cmd:${scan}`)
  }

  private modifierKeyDown(scan: number, axis: ModifierAxis): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    const id = `phys:${scan}`
    if (this.sources.has(id)) return actions
    actions.push(...this.addSource(id, axis, scan))
    actions.push(...this.removeSource(`synth:${axis}`))
    return actions
  }

  private modifierKeyUp(scan: number, axis: ModifierAxis): RdpKeyAction[] {
    const id = `phys:${scan}`
    if (this.sources.has(id)) return this.removeSource(id)
    return this.removeSource(`synth:${axis}`)
  }

  private hasCommandMeta(): boolean {
    for (const state of this.commandStates.values()) if (state === 'meta') return true
    return false
  }

  private axisHeld(axis: ModifierAxis): boolean {
    for (const source of this.sources.values()) if (source.axis === axis) return true
    return false
  }

  private axisHeldByNonSynthetic(axis: ModifierAxis): boolean {
    for (const [id, source] of this.sources) {
      if (source.axis === axis && !id.startsWith('synth:')) return true
    }
    return false
  }

  private countTarget(target: number): number {
    let count = 0
    for (const source of this.sources.values()) if (source.target === target) count++
    return count
  }

  private addSource(id: string, axis: ModifierAxis, target: number): RdpKeyAction[] {
    if (this.sources.has(id)) return []
    const before = this.countTarget(target)
    this.sources.set(id, { axis, target })
    return before === 0 ? [{ scancode: target, down: true }] : []
  }

  private removeSource(id: string): RdpKeyAction[] {
    const source = this.sources.get(id)
    if (!source) return []
    this.sources.delete(id)
    return this.countTarget(source.target) === 0 ? [{ scancode: source.target, down: false }] : []
  }

  private reconcileSynthetic(axes: Record<ModifierAxis, boolean>): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    for (const axis of AXES) {
      const id = `synth:${axis}`
      const active = this.sources.has(id)
      const want = axes[axis] && !this.axisHeldByNonSynthetic(axis)
      if (want && !active) actions.push(...this.addSource(id, axis, SYNTH_TARGET[axis]))
      else if (!want && active) actions.push(...this.removeSource(id))
    }
    return actions
  }

  private releaseSynthetic(): RdpKeyAction[] {
    const actions: RdpKeyAction[] = []
    for (const axis of AXES) actions.push(...this.removeSource(`synth:${axis}`))
    return actions
  }
}
