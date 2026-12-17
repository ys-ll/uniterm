import { describe, it, expect } from 'vitest'
import { cursorCellHasContent, pickGhostSuggestion } from './terminalGhostText'

const history = (value: string) => ({ type: 'history', value })
const quick = (value: string) => ({ type: 'quick-command', value })
const completion = (value: string) => ({ type: 'completion', value })

describe('pickGhostSuggestion', () => {
  it('hints the tail of the first continuing suggestion', () => {
    const items = [history('ls -la'), history('ls -lh')]
    const hit = pickGhostSuggestion(items, 'ls ')
    expect(hit?.value).toBe('ls -la')
    expect(hit!.value.slice('ls '.length)).toBe('-la')
  })

  it('prefers history over a quick command, regardless of list order', () => {
    // The popup lists completions first, but the hint continues what the user
    // actually ran recently.
    const items = [quick('docker compose up -d'), history('docker ps')]
    expect(pickGhostSuggestion(items, 'docker ')?.value).toBe('docker ps')
  })

  it('prefers history over catalog completions', () => {
    const items = [completion('git status'), history('git status --short')]
    expect(pickGhostSuggestion(items, 'git st')?.value).toBe('git status --short')
  })

  it('falls back to a quick command, then a completion', () => {
    expect(pickGhostSuggestion([completion('git status'), quick('git stash')], 'git st')?.value).toBe('git stash')
    expect(pickGhostSuggestion([completion('git status')], 'git st')?.value).toBe('git status')
  })

  it('ignores suggestions that do not continue the typed text', () => {
    // Only a literal prefix has a tail that can be drawn after the cursor; the
    // typed text is never rewritten mid-line.
    const items = [history('git status'), history('grep -rn status .')]
    expect(pickGhostSuggestion(items, 'gst')).toBeNull()
  })

  it('is case-sensitive so the hint cannot rewrite what was typed', () => {
    // History matching is case-insensitive, so this item really does reach the
    // popup. Hinting "atus" after "GIT st" would read as "GIT status".
    expect(pickGhostSuggestion([history('git status')], 'GIT st')).toBeNull()
  })

  it('hints nothing once the line already equals the suggestion', () => {
    // This is what lets a second Tab fall through to the remote shell.
    expect(pickGhostSuggestion([history('git status')], 'git status')).toBeNull()
  })

  it('skips AI items', () => {
    // ai-preview carries no command; ai-result lands seconds later and would
    // flicker the hint in after the user has moved on.
    const items = [
      { type: 'ai-preview', value: '' },
      { type: 'ai-result', value: 'git status --short' },
    ]
    expect(pickGhostSuggestion(items, 'git s')).toBeNull()
  })

  it('hints nothing on an empty line', () => {
    expect(pickGhostSuggestion([history('git status')], '')).toBeNull()
  })
})

function mkTerminalWithCells(line: string[], cursorX: number) {
  return {
    cols: line.length,
    buffer: {
      active: {
        type: 'normal',
        cursorX,
        cursorY: 0,
        baseY: 0,
        cols: line.length,
        getLine: () => ({
          getCell: (x: number) => x < line.length ? { getChars: () => line[x] } : undefined,
        }),
      },
    },
  } as any
}

describe('cursorCellHasContent', () => {
  it('is false when the cells at and after the cursor are blank', () => {
    expect(cursorCellHasContent(mkTerminalWithCells(['g', 'i', 't', ' ', ' '], 3))).toBe(false)
  })

  it('detects a recalled tail or shell inline suggestion after the cursor', () => {
    expect(cursorCellHasContent(mkTerminalWithCells(['g', 'i', 't', ' ', 's'], 3))).toBe(true)
  })

  it('is false for the alternate screen and terminals without cell access', () => {
    const alt = mkTerminalWithCells(['a'], 0)
    alt.buffer.active.type = 'alternate'
    expect(cursorCellHasContent(alt)).toBe(false)
    expect(cursorCellHasContent({ cols: 80 } as any)).toBe(false)
  })
})
