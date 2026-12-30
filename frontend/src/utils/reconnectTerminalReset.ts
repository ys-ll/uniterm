// Sequences written into a reused xterm before a reconnect's first remote
// bytes arrive. Reconnect keeps the previous buffer (transferTerminal), so
// leftover SGR (underline/color), a hidden cursor, or autowrap-off would
// otherwise paint onto the new prompt. \r returns to column 0 without
// clearing scrollback.
export const RESET_MOUSE_MODES =
  '\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1004l\x1b[?1005l\x1b[?1006l\x1b[?1015l'

export const PREPARE_TERMINAL_FOR_RECONNECT =
  RESET_MOUSE_MODES +
  '\x1b[0m' + // SGR reset (clears leftover underline / color)
  '\x1b[?25h' + // show cursor
  '\x1b[?7h' + // autowrap on
  '\r'
