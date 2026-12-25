// Quick-command cursor landing support. The editor places an emoji marker
// inside the command text, and save-time parsing strips it into a numeric
// code-point index stored as cursorPos. Paste-only sends append left-arrow
// bytes so the shell's own line editor moves its caret, then the user fills
// in the blank and presses Enter.
//
// Indices are Unicode code point indices (Array.from), matching how shell
// line editors move by character rather than UTF-16 code unit or byte.

export const CURSOR_MARKER = '📍'

function isMarker(ch: string): boolean {
  return ch === CURSOR_MARKER
}

/** Code point index -> UTF-16 offset in the joined text. */
function codePointIndexToUtf16(chars: string[], index: number): number {
  return chars.slice(0, index).join('').length
}

/**
 * Remove any existing marker and insert a fresh one at the caret (UTF-16
 * offset, as reported by textarea.selectionStart). Returns the new text and
 * the caret offset placed right after the inserted marker.
 */
export function insertCursorMarker(text: string, caret: number): { text: string; caret: number } {
  const clamped = Math.max(0, Math.min(caret, text.length))
  const chars = Array.from(text)

  // Map the UTF-16 caret to a code point boundary, snapping a caret inside a
  // surrogate pair to the start of that character.
  let cpCaret = chars.length
  let utf16 = 0
  for (let i = 0; i < chars.length; i++) {
    const len = chars[i].length
    if (clamped <= utf16 || clamped < utf16 + len) {
      cpCaret = i
      break
    }
    utf16 += len
    if (clamped === utf16) {
      cpCaret = i + 1
      break
    }
  }

  let markersBefore = 0
  for (let i = 0; i < cpCaret; i++) {
    if (isMarker(chars[i])) markersBefore++
  }
  const strippedChars = chars.filter(c => !isMarker(c))
  const insertAt = Math.max(0, Math.min(cpCaret - markersBefore, strippedChars.length))
  strippedChars.splice(insertAt, 0, CURSOR_MARKER)

  return {
    text: strippedChars.join(''),
    caret: codePointIndexToUtf16(strippedChars, insertAt + 1),
  }
}

/**
 * Remove all markers from the text and return the caret offset where the
 * first marker used to be.
 */
export function clearCursorMarker(text: string): { text: string; caret: number } {
  const chars = Array.from(text)
  const firstMarker = chars.findIndex(isMarker)
  const strippedChars = chars.filter(c => !isMarker(c))
  const insertAt = firstMarker < 0 ? strippedChars.length : Math.min(firstMarker, strippedChars.length)
  return {
    text: strippedChars.join(''),
    caret: codePointIndexToUtf16(strippedChars, insertAt),
  }
}

/**
 * Render a stored command + cursorPos back into editor text with the marker
 * shown at the landing spot. Out-of-range positions leave the text untouched.
 */
export function formatCommandWithCursor(command: string, cursorPos?: number): string {
  if (cursorPos === undefined || !Number.isInteger(cursorPos) || cursorPos < 0) return command
  const chars = Array.from(command)
  if (cursorPos >= chars.length) return command
  chars.splice(cursorPos, 0, CURSOR_MARKER)
  return chars.join('')
}

/**
 * Strip markers from editor text and resolve it into the stored command and
 * optional cursorPos. Mirrors the dialog's trim: the returned command is
 * trimmed and the position is adjusted for stripped leading whitespace.
 */
export function parseCursorCommand(raw: string): { command: string; cursorPos?: number } {
  const chars = Array.from(raw)
  const firstMarker = chars.findIndex(isMarker)
  const strippedChars = chars.filter(c => !isMarker(c))
  const rawCommand = strippedChars.join('')
  const command = rawCommand.trim()
  if (firstMarker < 0 || !command) return { command }

  const leadingTrim = strippedChars.length - Array.from(rawCommand.trimStart()).length
  let pos = firstMarker - leadingTrim
  if (pos < 0) pos = 0
  // A landing spot at the end is the default behavior; don't persist it.
  if (pos >= Array.from(command).length) return { command }
  return { command, cursorPos: pos }
}

/**
 * Payload for paste-only sends. With a valid single-line cursorPos, append
 * one left-arrow (`ESC [ D`) per trailing code point so the shell's line
 * editor moves its caret to that spot. Multi-line commands fall back to a
 * plain paste.
 */
export function buildPastePayload(command: string, cursorPos?: number): string {
  if (!command || cursorPos === undefined) return command
  if (!Number.isInteger(cursorPos) || cursorPos < 0) return command
  if (/[\r\n]/.test(command)) return command
  const chars = Array.from(command)
  if (cursorPos >= chars.length) return command
  return command + '\x1b[D'.repeat(chars.length - cursorPos)
}
