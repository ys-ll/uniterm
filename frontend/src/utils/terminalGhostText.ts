import type { Terminal } from '@xterm/xterm'

// Inline suggestion hint for the terminal, fish / zsh-autosuggestions style:
// the rest of the matched command drawn dimmed, starting at the cursor cell.
//
// The element lives inside xterm's own `.xterm-screen`, which is already
// position:relative, so cell coordinates place it on the character grid with
// nothing to measure. This is the same placement trick xterm uses for its IME
// composition view.
//
// Font and colour are a different matter: xterm hangs the font off .xterm-rows
// and the colour off the per-cell spans within it, so an element appended to
// .xterm-screen inherits neither and must copy both.
//
// Nothing is ever written to the PTY: the hint is a local overlay, so there is
// no echo to undo and no way for it to desync the shell's own line state.

export interface GhostText {
  /** Draw `text` at the cursor. An empty string hides the hint. */
  set(text: string): void
  dispose(): void
}

interface GhostCandidate {
  type: string
  value: string
}

/**
 * The suggestion whose text literally continues `typed`, so its tail can be
 * drawn after the cursor — or null when nothing can be hinted.
 *
 * Type priority: history first, then quick commands, then catalog
 * completions. The hint continues what the user was doing, and the variant
 * they actually ran recently beats the generic form the catalog offers —
 * zsh-autosuggestions ordering. The popup keeps the opposite order
 * (completions lead) because there the catalog is the discovery surface.
 *
 * The prefix test is case-sensitive on purpose. History matching is
 * case-insensitive, so "GIT st" also offers "git status": a fine popup entry,
 * but hinting "atus" after it would draw a command nobody could have typed.
 *
 * AI items are excluded: 'ai-preview' carries no command at all, and
 * 'ai-result' arrives seconds later, which would make the hint flicker in
 * after the user has moved on.
 */
const GHOST_TYPE_PRIORITY = ['history', 'quick-command', 'completion'] as const

export function pickGhostSuggestion<T extends GhostCandidate>(
  items: readonly T[],
  typed: string,
): T | null {
  if (!typed) return null
  for (const type of GHOST_TYPE_PRIORITY) {
    const hit = items.find(item =>
      item.type === type &&
      item.value.length > typed.length &&
      item.value.startsWith(typed),
    )
    if (hit) return hit
  }
  return null
}

const noopGhostText: GhostText = { set() {}, dispose() {} }

// Approximate terminal-cell width of one code point. The hint only needs the
// grid for command text, but wide CJK/emoji glyphs occupy two cells and would
// shift the rest of the tail if treated as one.
function charCellWidth(char: string): number {
  if (/\p{Mark}/u.test(char)) return 0
  const cp = char.codePointAt(0) ?? 0
  if (
    cp >= 0x1100 && (
      cp <= 0x115f ||
      cp === 0x2329 || cp === 0x232a ||
      (cp >= 0x2e80 && cp <= 0xa4cf && cp !== 0x303f) ||
      (cp >= 0xac00 && cp <= 0xd7a3) ||
      (cp >= 0xf900 && cp <= 0xfaff) ||
      (cp >= 0xfe10 && cp <= 0xfe19) ||
      (cp >= 0xfe30 && cp <= 0xfe6f) ||
      (cp >= 0xff00 && cp <= 0xff60) ||
      (cp >= 0xffe0 && cp <= 0xffe6) ||
      (cp >= 0x1f300 && cp <= 0x1f64f) ||
      (cp >= 0x1f900 && cp <= 0x1f9ff) ||
      (cp >= 0x20000 && cp <= 0x3fffd)
    )
  ) return 2
  return 1
}

interface XtermGeometryInternals {
  buffer?: { x: number; y: number }
  _renderService?: { dimensions?: { css?: { cell?: { width: number; height: number } } } }
}

interface CellGeometry {
  left: number
  top: number
  width: number
  height: number
}

function cellGeometry(terminal: Terminal): CellGeometry | null {
  const core = (terminal as Terminal & { _core?: XtermGeometryInternals })._core
  const buffer = core?.buffer
  const cell = core?._renderService?.dimensions?.css?.cell
  if (!buffer || !cell?.width || !cell?.height) return null
  return {
    left: buffer.x * cell.width,
    top: buffer.y * cell.height,
    width: cell.width,
    height: cell.height,
  }
}

interface XtermCellLike {
  getChars(): string
}

interface XtermLineLike {
  getCell?: (x: number) => XtermCellLike | undefined
}

interface XtermActiveBufferLike {
  type?: string
  cursorX?: number
  cursorY?: number
  baseY?: number
  cols?: number
  getLine?: (y: number) => XtermLineLike | undefined
}

/**
 * True when the cell at the real terminal cursor (or the one right after it)
 * already holds text. Shells paint inline suggestions such as
 * zsh-autosuggestions after the cursor, and prefix history recall (zsh's
 * up-line-or-history) leaves the recalled tail after a mid-line cursor. A
 * ghost drawn there would sit on top of existing glyphs.
 */
export function cursorCellHasContent(terminal: Terminal): boolean {
  const active = (terminal as unknown as {
    buffer?: { active?: XtermActiveBufferLike }
  }).buffer?.active
  if (!active || (active.type && active.type !== 'normal')) return false
  const { cursorX, cursorY } = active
  if (typeof cursorX !== 'number' || typeof cursorY !== 'number') return false
  const line = active.getLine?.((active.baseY ?? 0) + cursorY)
  if (!line || typeof line.getCell !== 'function') return false
  const cols = active.cols ?? terminal.cols ?? 0
  const end = cols > 0 ? Math.min(cols, cursorX + 2) : cursorX + 2
  for (let x = cursorX; x < end; x++) {
    const chars = line.getCell(x)?.getChars?.()
    if (chars && chars.trim().length > 0) return true
  }
  return false
}

export function installGhostText(terminal: Terminal): GhostText {
  const screen = terminal.element?.querySelector('.xterm-screen') as HTMLElement | null
  if (!screen) return noopGhostText
  // xterm puts the font on .xterm-rows and the colour on the per-cell spans
  // inside it. Neither is an ancestor of an element appended to .xterm-screen,
  // so nothing here is inherited — see applyAppearance.
  const rows = terminal.element?.querySelector('.xterm-rows') as HTMLElement | null

  const element = document.createElement('div')
  // aria-hidden: the hint is a visual affordance, and the screen reader already
  // announces the characters the user actually typed.
  element.setAttribute('aria-hidden', 'true')
  element.style.cssText = [
    'position:absolute',
    'pointer-events:none',
    'user-select:none',
    'white-space:pre',
    'font-kerning:none',
    'font-variant-ligatures:none',
    // Dim by opacity rather than a fixed colour so the hint stays legible on
    // every theme, including the user's custom ones. 0.4 was too faint to
    // notice at an 11px terminal font; 0.55 still reads as a hint next to
    // full-strength text.
    'opacity:0.55',
    'z-index:2',
    'display:none',
  ].join(';')
  screen.appendChild(element)

  // Fish shows a small → after its ghost text for the same reason: without an
  // on-screen affordance there is no way to discover that → accepts the hint.
  const cue = document.createElement('span')
  cue.textContent = '→'
  cue.style.cssText = 'display:inline-block;vertical-align:top;margin-left:0.5em'
  element.appendChild(cue)

  let text = ''
  let renderedText = ''
  let renderedCellWidth = 0
  const textSpans: HTMLSpanElement[] = []

  // Lay the tail out one character per cell instead of relying on the font's
  // natural advance plus letter-spacing. Each glyph sits in a fixed-width
  // inline-block sized from xterm's cell width, so the hint stays on the grid
  // regardless of font metrics or xterm's cached spacing.
  const rebuildText = (cellWidth: number) => {
    for (const span of textSpans) span.remove()
    textSpans.length = 0
    for (const char of Array.from(text)) {
      const width = charCellWidth(char)
      if (width === 0 && textSpans.length > 0) {
        // Combining mark belongs to the previous glyph's cell.
        textSpans[textSpans.length - 1].textContent += char
        continue
      }
      const span = document.createElement('span')
      span.textContent = char
      span.style.cssText = [
        'display:inline-block',
        'vertical-align:top',
        'white-space:pre',
        `width:${Math.max(1, width) * cellWidth}px`,
      ].join(';')
      element.insertBefore(span, cue)
      textSpans.push(span)
    }
    renderedText = text
    renderedCellWidth = cellWidth
  }

  // Copy what the overlay cannot inherit. Left out, the hint renders as black
  // 16px Times: invisible on a dark theme, and too wide to sit on the character
  // grid. Read fresh each time so changing font or theme carries over.
  const applyAppearance = () => {
    const options = terminal.options
    element.style.fontFamily = options.fontFamily ?? 'monospace'
    element.style.fontSize = `${options.fontSize ?? 14}px`
    element.style.fontWeight = String(options.fontWeight ?? 'normal')
    // Do not copy rows.style.letterSpacing: xterm sets it from its WidthCache,
    // which can measure 0 before the terminal is laid out (notably in WKWebView
    // on macOS) and leave the row container with a full-cell-space stale value.
    // The per-character spans place glyphs on the grid themselves.
    // getComputedStyle is the fallback only — themes normally carry an explicit
    // foreground, and the `||` keeps the style recalc out of the common path.
    element.style.color =
      options.theme?.foreground || (rows ? getComputedStyle(rows).color : '#ffffff')
  }

  const render = () => {
    const geometry = text ? cellGeometry(terminal) : null
    if (!geometry) {
      element.style.display = 'none'
      return
    }
    if (text !== renderedText || geometry.width !== renderedCellWidth) {
      rebuildText(geometry.width)
    }
    applyAppearance()
    element.style.left = `${geometry.left}px`
    element.style.top = `${geometry.top}px`
    element.style.lineHeight = `${geometry.height}px`
    element.style.display = ''
  }

  // The hint is placed from the cursor cell, and the cursor moves on its own:
  // the shell echoes the keystroke after set() has already run, and arriving
  // output scrolls the viewport under a hint that is already on screen. Both
  // raise onCursorMove, so re-placing there keeps the hint glued to the cursor.
  //
  // onRender would read like the better signal but never fires in this xterm
  // fork — measured in a browser: two content-changing writes produced zero
  // onRender events and one onCursorMove each.
  const renderDispose = terminal.onCursorMove(render)

  return {
    set(next: string) {
      if (next === text) {
        // Same text, but the cursor may have moved — reposition, skip the
        // textContent write that would invalidate layout for nothing.
        if (text) render()
        return
      }
      text = next
      render()
    },
    dispose() {
      renderDispose.dispose()
      element.remove()
    },
  }
}
