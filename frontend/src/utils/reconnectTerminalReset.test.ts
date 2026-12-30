import { describe, expect, it } from 'vitest'
import { PREPARE_TERMINAL_FOR_RECONNECT, RESET_MOUSE_MODES } from './reconnectTerminalReset'

describe('PREPARE_TERMINAL_FOR_RECONNECT', () => {
  it('clears leftover mouse tracking before the new session prompt', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT.startsWith(RESET_MOUSE_MODES)).toBe(true)
  })

  it('resets SGR so leftover underline cannot paint the next prompt', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[0m')
  })

  it('restores a visible cursor and autowrap, then returns to column 0', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?25h')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?7h')
    expect(PREPARE_TERMINAL_FOR_RECONNECT.endsWith('\r')).toBe(true)
  })
})
