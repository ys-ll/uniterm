// Sequences written into a reused xterm before a reconnect's first remote
// bytes arrive. Reconnect keeps the previous buffer (transferTerminal), so
// every terminal mode left behind by the dead session — alternate screen,
// scroll region, SGR (underline/color), hidden cursor, autowrap off, mouse
// tracking, bracketed paste, application cursor keys — would otherwise paint
// onto the new prompt. DECSTR (ESC[!p) is the VT soft reset for the
// session-independent modes; the explicit mode resets cover the ones xterm.js
// keeps outside its soft reset (mouse tracking, bracketed paste, alternate
// screen). \r returns to column 0 without clearing scrollback.
export const RESET_MOUSE_MODES =
  '\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1004l\x1b[?1005l\x1b[?1006l\x1b[?1015l'

export const PREPARE_TERMINAL_FOR_RECONNECT =
  RESET_MOUSE_MODES +
  // DECSC first: xterm.js restores the saved cursor on ?1049l even when the
  // normal buffer is already active, which would jump to the top (or to a
  // stale position) and overwrite the old output. The saved cursor is per
  // buffer, so leaving a real alternate screen still returns to the pre-app
  // position.
  '\x1b7' +
  '\x1b[?1049l' + // leave the alternate screen buffer
  '\x1b[?2004l' + // bracketed paste off
  '\x1b[?1l' + // normal (non-application) cursor keys
  '\x1b[!p' + // DECSTR soft terminal reset (SGR, scroll region, wrap, cursor)
  '\x1b[0m' + // SGR reset (clears leftover underline / color)
  '\x1b[?25h' + // show cursor
  '\x1b[?7h' + // autowrap on
  '\r'
