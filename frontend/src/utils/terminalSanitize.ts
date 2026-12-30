// Strip transport-level noise and binary garbage from a block of terminal
// output before it lands in xterm.
//
// The two exports are deliberately asymmetric: the history-replay path
// filters aggressively, the live `session:data` path only drops U+FFFD.
// See FFFD_RE below for why.
//
// All replacements are pure — no side effects, no logger calls — so the
// functions are trivially unit-testable. Callers that want a debug log do it
// around the call site.

// Live `session:data` only drops U+FFFD. It must NOT touch control
// characters: an interactive shell's line editor drives the cursor with
// them, and PSReadLine in particular redraws the input line using BS
// (\x08) runs. Stripping those leaves the cursor parked to the right of
// where the shell thinks it is, so typing "12" renders as "112" and a
// backspace erases the glyph but leaves the column behind as a space.
//
// The heavier filter below is safe on the history path because a restored
// scrollback is a static snapshot — there is no cursor left to steer.
const FFFD_RE = /�/g

// Single alternation covering every "drop this garbage" pass plus the
// \n{3,}→\n\n collapse. Six sequential .replace() calls each allocated a
// fresh copy of the (large) scrollback string and walked the whole buffer
// again; one global scan with a callback that dispatches on whether the
// match starts with \n keeps the same result for ~1/7 of the work.
//
// The garbage class is defined by Unicode property escapes rather than a
// hand-rolled list of blocks. Claude Code (Ink-based) emits glyphs like
// ● ⏺ ⏵ ⌘ ⌥ ⌫ ↵ ⏎ ✓ ✗ ■ □ ▶ ◆ ★ — a block allow-list silently ate most of
// them on history restore, so table borders, spinners and keyboard hints
// vanished on tab switch. Keeping every printable Letter / Number /
// Punctuation / Symbol / Separator / Mark passes those through along with
// CJK Extension A, full-width Latin, half-width Katakana and braille,
// while unassigned code points and lone surrogates still get dropped.
// \x09 \x0a \x0d \x1b are listed explicitly: they are control characters
// (no Unicode property matches them) that xterm needs.
const SANITIZE_STRIP_RE =
  /\*{2,}(?:\x18)?[ABC][0-9a-fA-F]{10,}|\x18+|\x08+|[\x00-\x08\x0b\x0c\x0e-\x1a\x1c-\x1f\x7f]|�|[^\x09\x0a\x0d\x1b\p{L}\p{N}\p{P}\p{S}\p{Z}\p{M}]|\n{3,}/gu

// BEL (\x07) is the legacy terminator for OSC sequences (\x1b]...\x07) used
// by vim, shells, and TUI apps (window title, color queries, OSC 133).
// Rewriting the OSC terminator to ST (\x1b\\) before stripping control chars
// keeps xterm's OSC parser from hanging and swallowing subsequent text,
// while standalone BEL bytes are still dropped so history replay stays silent.
const OSC_BEL_RE = /(\x1b\][^\x07\x1b\x18\x1a\r\n]*)\x07/g

export function sanitizeTerminalOutput(text: string): string {
  if (!text) return text
  const normalized = text.includes('\x1b]') ? text.replace(OSC_BEL_RE, '$1\x1b\\') : text
  return normalized.replace(SANITIZE_STRIP_RE, (m) => (m.charCodeAt(0) === 0x0a ? '\n\n' : ''))
}

// Device queries in historical output: primary/secondary DA, DSR/CPR, DECRQM,
// window size reports, XTVERSION, DECRQSS and OSC color queries. They render
// nothing, but when old session output is replayed through a fresh xterm its
// parser answers them again and emits the replies through onData, injecting
// stale report sequences into a live session. Dropping the queries on the
// replay path removes the source instead of relying on stripping the replies
// afterwards (which only covers the reply shapes known today).
const DEVICE_QUERY_RE =
  /\x1b\[(?:0*c|>\d*c|5n|\??6n|\??\d+\$p|(?:14|16|18)(?:;\d+)?t|>\d*q)|\x1bP\$q[^\x1b\x07]*(?:\x1b\\|\x07)|\x1b\](?:10|11|12);\?(?:\x07|\x1b\\)/g

export function stripDeviceQueries(text: string): string {
  if (!text) return text
  return text.replace(DEVICE_QUERY_RE, '')
}

// Live path: U+FFFD only. See FFFD_RE for why the control-character and
// binary-garbage passes are deliberately absent here.
export function sanitizeLiveTerminalOutput(text: string): string {
  if (!text) return text
  return text.replace(FFFD_RE, '')
}
