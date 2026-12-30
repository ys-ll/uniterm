// Sequences written into a reused xterm before a reconnect's first remote
// bytes arrive. Reconnect keeps the previous buffer (transferTerminal), so
// every terminal mode left behind by the dead session — alternate screen,
// scroll region, SGR (underline/color), hidden cursor, autowrap off, mouse
// tracking, bracketed paste, application cursor keys — would otherwise paint
// onto the new prompt. DECSTR (ESC[!p) is the VT soft reset for the
// session-independent modes; the explicit mode resets cover the ones xterm.js
// keeps outside its soft reset (mouse tracking, bracketed paste, alternate
// screen).
export const RESET_MOUSE_MODES =
  '\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1004l\x1b[?1005l\x1b[?1006l\x1b[?1015l'

export const RESET_TERMINAL_MODES =
  RESET_MOUSE_MODES +
  '\x1b[?1049l' + // leave the alternate screen buffer
  '\x1b[?2004l' + // bracketed paste off
  '\x1b[?1l' + // normal (non-application) cursor keys
  '\x1b[!p' + // DECSTR soft terminal reset (SGR, scroll region, wrap, cursor)
  '\x1b[0m' + // SGR reset (clears leftover underline / color)
  '\x1b[?25h' + // show cursor
  '\x1b[?7h' // autowrap on

// Builds the reconnect reset for a terminal whose visible screen has content
// through lastContentRow (0-based, -1 for an empty screen). Old screen content
// is scrolled into the scrollback before the screen is cleared, so history
// stays available while the new session starts on a clean screen with no
// stale content below the prompt and no blank gap. \r returns to column 0.
export function buildReconnectReset(lastContentRow: number, rows: number): string {
  const contentRows = lastContentRow >= 0 && rows > 0
    ? Math.min(lastContentRow, rows - 1) + 1
    : 0
  // Line feeds at the bottom row scroll one line off the top each, pushing
  // exactly the content rows (and nothing of the trailing blank rows) into
  // the scrollback. Restoring the cursor to the bottom first keeps the count
  // independent of where the restored cursor sat.
  const pushToScrollback = contentRows > 0
    ? '\x1b[999;1H' + '\n'.repeat(contentRows)
    : ''
  return RESET_TERMINAL_MODES + pushToScrollback + '\x1b[H\x1b[2J\r'
}

// Fallback when the terminal metrics are unavailable.
export const PREPARE_TERMINAL_FOR_RECONNECT =
  RESET_TERMINAL_MODES + '\x1b[H\x1b[2J\r'
