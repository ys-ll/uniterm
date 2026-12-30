import { describe, expect, it } from 'vitest'
import {
  PREPARE_TERMINAL_FOR_RECONNECT,
  RESET_MOUSE_MODES,
  buildReconnectReset,
} from './reconnectTerminalReset'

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

  it('leaves the alternate screen and runs a DECSTR soft reset', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?1049l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?2004l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?1l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[!p')
    // Leave the alternate buffer before the soft reset runs.
    expect(PREPARE_TERMINAL_FOR_RECONNECT.indexOf('\x1b[?1049l'))
      .toBeLessThan(PREPARE_TERMINAL_FOR_RECONNECT.indexOf('\x1b[!p'))
  })

  it('clears the screen and homes the cursor', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT.endsWith('\x1b[H\x1b[2J\r')).toBe(true)
  })
})

describe('buildReconnectReset', () => {
  it('pushes the content rows into scrollback before clearing', () => {
    const seq = buildReconnectReset(4, 24)
    expect(seq).toContain('\x1b[999;1H' + '\n'.repeat(5))
    expect(seq.indexOf('\x1b[999;1H')).toBeGreaterThan(seq.indexOf('\x1b[?7h'))
    expect(seq.endsWith('\x1b[H\x1b[2J\r')).toBe(true)
  })

  it('skips scrolling for an empty screen', () => {
    const seq = buildReconnectReset(-1, 24)
    expect(seq).not.toContain('\x1b[999;1H')
    expect(seq).not.toContain('\n')
  })

  it('clamps the content row to the screen height', () => {
    expect(buildReconnectReset(99, 24)).toContain('\n'.repeat(24))
    expect(buildReconnectReset(1, 0)).not.toContain('\n')
  })
})
