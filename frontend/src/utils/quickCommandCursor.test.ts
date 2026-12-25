import { describe, expect, it } from 'vitest'
import {
  CURSOR_MARKER,
  insertCursorMarker,
  clearCursorMarker,
  formatCommandWithCursor,
  parseCursorCommand,
  buildPastePayload,
} from './quickCommandCursor'

describe('insertCursorMarker', () => {
  it('inserts the marker at the caret and moves the caret after it', () => {
    const result = insertCursorMarker('ssh user@host', 4)
    expect(result.text).toBe(`ssh ${CURSOR_MARKER}user@host`)
    expect(result.caret).toBe(4 + CURSOR_MARKER.length)
  })

  it('inserts at the start and at the end', () => {
    expect(insertCursorMarker('ls', 0)).toEqual({ text: `${CURSOR_MARKER}ls`, caret: CURSOR_MARKER.length })
    expect(insertCursorMarker('ls', 2)).toEqual({ text: `ls${CURSOR_MARKER}`, caret: 2 + CURSOR_MARKER.length })
  })

  it('moves an existing marker to the new caret', () => {
    const result = insertCursorMarker(`ssh ${CURSOR_MARKER}user@host`, 10)
    expect(result.text).toBe(`ssh user${CURSOR_MARKER}@host`)
    expect(result.caret).toBe(`ssh user${CURSOR_MARKER}`.length)
  })

  it('keeps the marker in place when the caret is on either side of it', () => {
    const text = `ssh ${CURSOR_MARKER}user@host`
    expect(insertCursorMarker(text, 4).text).toBe(text)
    expect(insertCursorMarker(text, 4 + CURSOR_MARKER.length).text).toBe(text)
    expect(insertCursorMarker(text, 5).text).toBe(text)
  })

  it('handles astral and multi-byte characters', () => {
    const result = insertCursorMarker('echo 你好世界', 7)
    expect(result.text).toBe(`echo 你好${CURSOR_MARKER}世界`)
    expect(result.caret).toBe(`echo 你好${CURSOR_MARKER}`.length)

    const emoji = insertCursorMarker('a😀b', 1)
    expect(emoji.text).toBe(`a${CURSOR_MARKER}😀b`)
  })
})

describe('clearCursorMarker', () => {
  it('removes the marker and puts the caret where it was', () => {
    expect(clearCursorMarker(`ssh ${CURSOR_MARKER}user@host`)).toEqual({ text: 'ssh user@host', caret: 4 })
  })

  it('removes all markers and appends the caret when none exist', () => {
    expect(clearCursorMarker(`${CURSOR_MARKER}a${CURSOR_MARKER}b`)).toEqual({ text: 'ab', caret: 0 })
    expect(clearCursorMarker('ls')).toEqual({ text: 'ls', caret: 2 })
  })
})

describe('formatCommandWithCursor', () => {
  it('renders the marker at a code point index', () => {
    expect(formatCommandWithCursor('ssh user@host', 4)).toBe(`ssh ${CURSOR_MARKER}user@host`)
    expect(formatCommandWithCursor('echo 你好世界', 7)).toBe(`echo 你好${CURSOR_MARKER}世界`)
    expect(formatCommandWithCursor('ls', 0)).toBe(`${CURSOR_MARKER}ls`)
  })

  it('leaves text untouched for unset or out-of-range positions', () => {
    expect(formatCommandWithCursor('ls')).toBe('ls')
    expect(formatCommandWithCursor('ls', 2)).toBe('ls')
    expect(formatCommandWithCursor('ls', 99)).toBe('ls')
    expect(formatCommandWithCursor('ls', -1)).toBe('ls')
    expect(formatCommandWithCursor('', 0)).toBe('')
  })
})

describe('parseCursorCommand', () => {
  it('strips the marker and returns a code point index', () => {
    expect(parseCursorCommand(`ssh ${CURSOR_MARKER}user@host`)).toEqual({ command: 'ssh user@host', cursorPos: 4 })
    expect(parseCursorCommand(`echo 你好${CURSOR_MARKER}世界`)).toEqual({ command: 'echo 你好世界', cursorPos: 7 })
    expect(parseCursorCommand(`${CURSOR_MARKER}ssh host`)).toEqual({ command: 'ssh host', cursorPos: 0 })
  })

  it('does not persist a cursor at the end or on an empty command', () => {
    expect(parseCursorCommand(`ssh host${CURSOR_MARKER}`)).toEqual({ command: 'ssh host' })
    expect(parseCursorCommand(CURSOR_MARKER)).toEqual({ command: '' })
    expect(parseCursorCommand('')).toEqual({ command: '' })
  })

  it('trims the command and adjusts the cursor for leading whitespace', () => {
    expect(parseCursorCommand(`  ssh ${CURSOR_MARKER}host  `)).toEqual({ command: 'ssh host', cursorPos: 4 })
    expect(parseCursorCommand(`${CURSOR_MARKER}  ssh host`)).toEqual({ command: 'ssh host', cursorPos: 0 })
  })

  it('uses the first marker and drops any extras', () => {
    expect(parseCursorCommand(`${CURSOR_MARKER}ssh ${CURSOR_MARKER}host`)).toEqual({ command: 'ssh host', cursorPos: 0 })
  })

  it('keeps plain commands unchanged', () => {
    expect(parseCursorCommand('  ls -la  ')).toEqual({ command: 'ls -la' })
    expect(parseCursorCommand('echo a\necho b')).toEqual({ command: 'echo a\necho b' })
  })
})

describe('buildPastePayload', () => {
  it('returns the plain command without a cursor', () => {
    expect(buildPastePayload('ssh host')).toBe('ssh host')
    expect(buildPastePayload('ssh host', undefined)).toBe('ssh host')
  })

  it('appends left-arrow sequences for trailing characters', () => {
    expect(buildPastePayload('ssh host', 4)).toBe('ssh host\x1b[D\x1b[D\x1b[D\x1b[D')
    expect(buildPastePayload('ls', 0)).toBe('ls\x1b[D\x1b[D')
    expect(buildPastePayload('echo 你好', 5)).toBe('echo 你好\x1b[D\x1b[D')
  })

  it('degrades to plain text for invalid or end positions', () => {
    expect(buildPastePayload('ls', 2)).toBe('ls')
    expect(buildPastePayload('ls', 5)).toBe('ls')
    expect(buildPastePayload('ls', -1)).toBe('ls')
    expect(buildPastePayload('', 0)).toBe('')
  })

  it('degrades to plain text for multi-line commands', () => {
    expect(buildPastePayload('echo a\necho b', 3)).toBe('echo a\necho b')
    expect(buildPastePayload('echo a\recho b', 3)).toBe('echo a\recho b')
  })
})
