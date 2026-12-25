import { describe, it, expect } from 'vitest'
import { ModifyOtherKeysTracker, isConptyShiftEnterFallback } from './modifyOtherKeys'

describe('ModifyOtherKeysTracker', () => {
  it('starts disabled and tracks XTMODKEYS level', () => {
    const t = new ModifyOtherKeysTracker()
    expect(t.level).toBe(0)
    expect(t.feed('\x1b[>4;1m')).toBe(1)
    expect(t.level).toBe(1)
    expect(t.feed('\x1b[>4;2m')).toBe(2)
    expect(t.feed('\x1b[>4;0m')).toBe(0)
  })

  it('resets on an XTMODKEYS sequence with omitted value', () => {
    const t = new ModifyOtherKeysTracker()
    t.feed('\x1b[>4;1m')
    expect(t.feed('\x1b[>4m')).toBe(0)
  })

  it('tracks a sequence split across chunks', () => {
    const t = new ModifyOtherKeysTracker()
    expect(t.feed('prefix\x1b[>')).toBe(0)
    expect(t.feed('4;')).toBe(0)
    expect(t.feed('1m')).toBe(1)
  })

  it('tracks a sequence split immediately after ESC', () => {
    const t = new ModifyOtherKeysTracker()
    t.feed('\x1b')
    expect(t.feed('[>4;1m')).toBe(1)
  })

  it('ignores other XTMODKEYS resources and unrelated output', () => {
    const t = new ModifyOtherKeysTracker()
    t.feed('\x1b[>3;1mhello\x1b[?2004h')
    expect(t.level).toBe(0)
    t.feed('\x1b[>4;1m')
    t.feed('\x1b[>3;0m')
    expect(t.level).toBe(1)
  })

  it('reset clears level and partial sequence state', () => {
    const t = new ModifyOtherKeysTracker()
    t.feed('\x1b[>4;1m\x1b[>')
    t.reset()
    expect(t.level).toBe(0)
    expect(t.feed('4;1m')).toBe(0)
  })
})

describe('isConptyShiftEnterFallback', () => {
  const shiftEnter = {
    type: 'keydown',
    key: 'Enter',
    shiftKey: true,
    ctrlKey: false,
    altKey: false,
    metaKey: false,
  }

  it('matches shift+enter on Windows local sessions with modifyOtherKeys on', () => {
    expect(isConptyShiftEnterFallback(shiftEnter, 'local', 'windows', 1)).toBe(true)
  })

  it('requires the local mode and Windows platform', () => {
    expect(isConptyShiftEnterFallback(shiftEnter, 'ssh', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback(shiftEnter, 'local', 'linux', 1)).toBe(false)
    expect(isConptyShiftEnterFallback(shiftEnter, 'local', 'darwin', 1)).toBe(false)
  })

  it('requires modifyOtherKeys to be enabled', () => {
    expect(isConptyShiftEnterFallback(shiftEnter, 'local', 'windows', 0)).toBe(false)
  })

  it('matches only keydown of shift+enter without other modifiers', () => {
    expect(isConptyShiftEnterFallback({ ...shiftEnter, type: 'keyup' }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ ...shiftEnter, key: 'a' }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ ...shiftEnter, ctrlKey: true }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ ...shiftEnter, altKey: true }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ ...shiftEnter, metaKey: true }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ ...shiftEnter, isComposing: true }, 'local', 'windows', 1)).toBe(false)
    expect(isConptyShiftEnterFallback({ type: 'keydown', key: 'Enter', shiftKey: false, ctrlKey: false, altKey: false, metaKey: false }, 'local', 'windows', 1)).toBe(false)
  })
})
