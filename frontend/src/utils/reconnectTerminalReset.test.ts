import { Terminal } from '@xterm/xterm'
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

  it('leaves the alternate screen and runs a DECSTR soft reset', () => {
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?1049l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?2004l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[?1l')
    expect(PREPARE_TERMINAL_FOR_RECONNECT).toContain('\x1b[!p')
    // Leave the alternate buffer before the soft reset runs.
    expect(PREPARE_TERMINAL_FOR_RECONNECT.indexOf('\x1b[?1049l'))
      .toBeLessThan(PREPARE_TERMINAL_FOR_RECONNECT.indexOf('\x1b[!p'))
  })
})

describe('PREPARE_TERMINAL_FOR_RECONNECT on a real xterm', () => {
  async function screenAfter(before: string): Promise<string[]> {
    const term = new Terminal({ cols: 40, rows: 10, allowProposedApi: true })
    await new Promise<void>((resolve) =>
      term.write(before + PREPARE_TERMINAL_FOR_RECONNECT + '\r\nReconnecting\r\n$ ', resolve))
    const buf = term.buffer.active
    expect(buf.type).toBe('normal')
    const lines: string[] = []
    for (let y = 0; y < buf.length; y++) {
      lines.push(buf.getLine(y)?.translateToString(true) ?? '')
    }
    term.dispose()
    while (lines.length && !lines[lines.length - 1].trim()) lines.pop()
    return lines.map((l) => l.trimEnd())
  }

  it('continues below the old output instead of overwriting it', async () => {
    expect(await screenAfter('old line 1\r\nold line 2\r\nold line 3\r\n$ logout')).toEqual([
      'old line 1', 'old line 2', 'old line 3', '$ logout', 'Reconnecting', '$',
    ])
  })

  it('ignores a stale cursor position saved by the dead session', async () => {
    expect(await screenAfter('old line 1\x1b7\r\nold line 2\r\nold line 3')).toEqual([
      'old line 1', 'old line 2', 'old line 3', 'Reconnecting', '$',
    ])
  })

  it('returns to the pre-app cursor when the session died in the alternate screen', async () => {
    expect(await screenAfter('old line 1\r\n$ vim\x1b[?1049h\x1b[2J\x1b[8;5Hvim text')).toEqual([
      'old line 1', '$ vim', 'Reconnecting', '$',
    ])
  })
})
