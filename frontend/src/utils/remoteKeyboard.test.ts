import { describe, expect, it, vi } from 'vitest'
import { isRdpPasteKey, queueRemoteKeyboardChange, remoteDesktopOwnsKey, releaseRemoteKeyboardFocus, RDP_LOCK_KEY_CODES, lockKeysSignature, readLockKeys } from './remoteKeyboard'
import { loadKeybindings, onGlobalKeydown } from '../composables/useKeyboardShortcuts'
import { DEFAULT_KEYBOARD } from '../types/settings'

describe('remote keyboard ownership', () => {
  it('keeps application shortcuts out of the focused RDP desktop', () => {
    const closePanel = vi.fn()
    loadKeybindings(DEFAULT_KEYBOARD, { closePanel } as any)
    const closest = vi.fn(() => ({}))
    const event = {
      key: 'q', ctrlKey: true, shiftKey: true, target: { closest },
      preventDefault: vi.fn(), stopPropagation: vi.fn(),
    } as unknown as KeyboardEvent
    expect(remoteDesktopOwnsKey(event)).toBe(true)
    onGlobalKeydown(event)
    expect(closest).toHaveBeenCalledWith('[data-remote-keyboard="true"]')
    expect(closePanel).not.toHaveBeenCalled()
    expect(event.preventDefault).not.toHaveBeenCalled()
    closest.mockReturnValue(null as any)
    onGlobalKeydown(event)
    expect(closePanel).toHaveBeenCalledOnce()
  })

  it('accepts events without a DOM target', () => {
    expect(remoteDesktopOwnsKey({ target: null } as KeyboardEvent)).toBe(false)
  })

  it('releases remote keyboard capture before a local menu opens', () => {
    const blur = vi.fn()
    const closest = vi.fn(() => ({}))
    vi.stubGlobal('document', { activeElement: { closest, blur } })
    try {
      releaseRemoteKeyboardFocus()
      expect(blur).toHaveBeenCalledOnce()
      closest.mockReturnValue(null as any)
      releaseRemoteKeyboardFocus()
      expect(blur).toHaveBeenCalledOnce()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('serializes focus/blur across panels and recovers from bridge failures', async () => {
    const calls: string[] = []
    let finish!: () => void
    const first = queueRemoteKeyboardChange(async () => {
      calls.push('focus first')
      await new Promise<void>(resolve => { finish = resolve })
    })
    const blur = queueRemoteKeyboardChange(async () => { calls.push('blur first'); throw Error('bridge error') })
    const recovered = blur.catch(() => {})
    const second = queueRemoteKeyboardChange(async () => { calls.push('focus second') })
    await Promise.resolve()
    expect(calls).toEqual(['focus first'])
    finish()
    await Promise.all([first, recovered, second])
    expect(calls).toEqual(['focus first', 'blur first', 'focus second'])
  })
})

describe('native paste keys retain the clipboard barrier', () => {
  it('recognizes both Ctrl/Win+V and Shift+Insert by physical scan code', () => {
    expect(isRdpPasteKey(0x2f, true, false, false)).toBe(true)
    expect(isRdpPasteKey(0x2f, false, true, false)).toBe(true)
    expect(isRdpPasteKey(0xe052, false, false, true)).toBe(true)
    expect(isRdpPasteKey(0x2f, false, false, false)).toBe(false)
    expect(isRdpPasteKey(0x52, false, false, true)).toBe(false)
  })
})

describe('RDP lock key sync helpers', () => {
  const event = (on: string[]) => ({ getModifierState: (key: string) => on.includes(key) })

  it('reads Num/Caps/Scroll lock state from an event', () => {
    expect(readLockKeys(event(['NumLock']))).toEqual({ scroll: false, num: true, caps: false })
    expect(readLockKeys(event(['CapsLock', 'ScrollLock']))).toEqual({ scroll: true, num: false, caps: true })
  })

  it('gives distinct signatures per state', () => {
    const all = new Set<string>()
    for (const scroll of [false, true]) for (const num of [false, true]) for (const caps of [false, true]) {
      all.add(lockKeysSignature({ scroll, num, caps }))
    }
    expect(all.size).toBe(8)
  })

  it('treats only the toggle keys as lock keys', () => {
    expect(RDP_LOCK_KEY_CODES.has('NumLock')).toBe(true)
    expect(RDP_LOCK_KEY_CODES.has('Numpad5')).toBe(false)
  })
})
