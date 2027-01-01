// Match parsed logical lines just before xterm paints the requested rows.
// The fork's color store changes presentation only, never the PTY data.
import { isCommandContinuation, isLogicalContinuation, updateCommandWraps } from '../services/terminalCommandWrap'
import type { Terminal as XTerm, IBufferCell, IBufferLine, ICellColorSpan, IDisposable } from '@xterm/xterm'
import {
  matchTextSpans,
  HIGHLIGHT_RULES,
  HIGHLIGHT_CATEGORY_ORDER,
  DEFAULT_HIGHLIGHT_COLOR_KEYS,
  isHighlightColorKey,
  stitchLogicalText,
  splitSpansToRows,
  type HighlightCategory,
  type HighlightColorKey,
} from './highlightRules'
import { useSettingsStore } from '../stores/settingsStore'

// xterm.js default palette values, used when the active theme doesn't
// define the expected key.
const FALLBACK_COLORS: Record<HighlightColorKey, string> = {
  black: '#000000',
  red: '#cd3131',
  green: '#0dbc79',
  yellow: '#e5e510',
  blue: '#2472c8',
  magenta: '#bc3fbc',
  cyan: '#11a8cd',
  white: '#e5e5e5',
  brightBlack: '#666666',
  brightRed: '#f14c4c',
  brightGreen: '#23d18b',
  brightYellow: '#f5f543',
  brightBlue: '#2f9ded',
  brightMagenta: '#d33682',
  brightCyan: '#29b8db',
  brightWhite: '#e5e5e5',
}

/** Resolve the highlight color for every category from the terminal's
 * current theme palette. `overrides` are the user's per-category palette key
 * overrides; missing or invalid entries fall back to the category default. */
export function resolveHighlightColors(
  theme: unknown,
  overrides?: Partial<Record<HighlightCategory, HighlightColorKey>>,
): Record<HighlightCategory, string> {
  const t = theme as Record<string, string | undefined> | undefined
  const colors = {} as Record<HighlightCategory, string>
  for (const category of HIGHLIGHT_CATEGORY_ORDER) {
    const override = overrides?.[category]
    const key = isHighlightColorKey(override) ? override : DEFAULT_HIGHLIGHT_COLOR_KEYS[category]
    colors[category] = t?.[key] ?? FALLBACK_COLORS[key] ?? '#cccccc'
  }
  return colors
}

/** Per-column highlight color for one buffer line (undefined = no highlight).
 * Used by the scrollbar screen preview to match the terminal's highlighting. */
export function getLineHighlightColors(
  line: IBufferLine,
  cols: number,
  theme: unknown,
  overrides?: Partial<Record<HighlightCategory, HighlightColorKey>>,
): Array<string | undefined> {
  const colors = resolveHighlightColors(theme, overrides)
  const perCol: Array<string | undefined> = new Array(cols)
  const lineText = line.translateToString(true, 0, cols)
  if (!lineText) return perCol
  const hasMultibyte = /[^\x00-\xFF]/.test(lineText)
  const cellMap = hasMultibyte
    ? buildStringToCellMap(line, lineText.length, cols)
    : null
  const { spans } = matchTextSpans(lineText, HIGHLIGHT_RULES)
  for (const span of spans) {
    const color = colors[span.category]
    const cellStartCol = cellMap ? (cellMap[span.start] ?? span.start) : span.start
    const cellEndCol = cellMap ? (cellMap[span.end] ?? span.end) : span.end
    for (let col = cellStartCol; col < cellEndCol; col++) perCol[col] = color
  }
  return perCol
}

interface HighlightSpan {
  cellStartCol: number
  cellWidth: number
  category: HighlightCategory
}

// The pinned fork exposes color overrides but no public pre-paint event.
// Keep private renderer access here. Using the store directly during paint
// avoids the extra render that setCellColorOverrides schedules.
interface PaintStore {
  set(line: number, spans: ICellColorSpan[] | null): boolean
  clear(): void
}
interface RowRenderer {
  renderRows(start: number, end: number): void
}
interface PaintRange { start: number, end: number }

function beforePaint(
  term: XTerm,
  prepare: (start: number, end: number, store: PaintStore) => PaintRange | undefined,
): IDisposable | undefined {
  const core = (term as unknown as { _core?: {
    cellColorOverrides?: PaintStore
    _renderService?: { _renderer?: { value?: RowRenderer } }
  } })._core
  const renderer = core?._renderService?._renderer?.value
  const store = core?.cellColorOverrides
  if (!renderer?.renderRows || !store?.set || !store.clear) return
  const original = renderer.renderRows
  const wrapped = (start: number, end: number) => {
    const range = prepare(start, end, store)
    original.call(renderer, range?.start ?? start, range?.end ?? end)
  }
  renderer.renderRows = wrapped
  return { dispose() {
    if (renderer.renderRows === wrapped) renderer.renderRows = original
  } }
}

const MAX_CACHED_MATCH_LINES = 3000
// Upper bound of physical rows stitched into one logical line for matching.
// Covers every realistic wrapped log line; beyond it rows scan standalone
// (a construct straddling the cap seam stays unhighlighted, same as the
// per-physical-line behavior).
const MAX_STITCH_ROWS = 64

  /** Map string indices from translateToString to cell columns. Needed only
   * for lines containing wide chars (CJK), where string index ≠ cell column. */
function buildStringToCellMap(
  line: IBufferLine,
  stringLength: number,
  maxCols: number,
  scratchCell?: IBufferCell,
  ): number[] {
  const map: number[] = []
  let col = 0
  let cellEndCol = 0
  // Mirror translateToString's traversal: advance by `width || 1` so wide-char
  // continuation cells (width 0) are skipped while NUL cells (also width 0,
  // emitted as a space) still contribute one entry.
  while (col < maxCols && map.length < stringLength) {
      const cell = scratchCell ? line.getCell(col, scratchCell) : line.getCell(col)
      if (!cell) break
      const chars = cell.getChars()
      const width = cell.getWidth()
      const stride = width || 1
      if (chars.length === 0) {
        map.push(col)
      } else {
        for (let i = 0; i < chars.length; i++) map.push(col)
      }
      cellEndCol = col + stride
      col += stride
  }
  map.push(cellEndCol) // sentinel: end position
  return map
  }

/** Walk up from lineY to the first physical row of its logical line.
 * xterm sets isWrapped on the row wrapped TO (row N.isWrapped ⇒ N continues
 * N-1), so the walk continues only while the CURRENT row is itself marked as
 * a continuation — the previous row's flag says nothing about this row. */
export function logicalLineStart(
  getLine: (y: number) => { isWrapped: boolean } | undefined,
  lineY: number,
  maxStitchRows: number,
): number {
  let startY = lineY
  while (startY > 0 && lineY - startY < maxStitchRows - 1) {
    const cur = getLine(startY)
    if (!cur || !cur.isWrapped) break
    startY--
  }
  return startY
}

export class OverlayHighlighter {
  private term: XTerm
  // Cache by content, not absolute row: after scrollback fills, every
  // new log line shifts the indices of all the other visible lines.
  private lineMatchCache = new Map<string, ReturnType<typeof matchTextSpans>>()
  private paintHook?: IDisposable
  private disposables: IDisposable[] = []
  private dead = false
  /** Marker anchored at buffer line 0; disposed by xterm when that line is
   * trimmed from scrollback, letting us detect cache-wide index shifts. */
  private sentinelMarker: unknown = null
  private sentinelDisposable: IDisposable | null = null
  private bufferTrimmed = false
  /** Absolute override indices belong to one buffer at a time. */
  private lastBufferType: string | null = null

  constructor(term: XTerm) {
    this.term = term

    this.disposables.push(
      term.onWriteParsed(() => updateCommandWraps(term)),
      term.onResize(() => this.forceRefresh()),
    )
  }

  public attach(): void {
    this.paintHook = beforePaint(this.term, (start, end, store) => this.refreshViewport(start, end, store))
    if (this.paintHook) {
      this.disposables.push(this.paintHook)
      this.term.refresh(0, this.term.rows - 1)
    } else {
      // Compatibility path for renderers without the fork's DOM hook.
      this.disposables.push(
        this.term.onWriteParsed(() => this.refreshViewport()),
        this.term.onScroll(() => this.refreshViewport()),
      )
      this.refreshViewport()
    }
  }

  public dispose(): void {
    if (this.dead) return
    this.dead = true
    this.invalidateAll()
    this.lineMatchCache.clear()
    for (const d of this.disposables.splice(0)) {
      try {
        d.dispose()
      } catch {
        // Keep disposing the remaining subscriptions after a failure.
      }
    }
  }

  private isEnabled(): boolean {
    if (this.dead) return false
    return useSettingsStore().settings.terminal.highlightEnabled ?? true
  }

  /** Public mirror of isEnabled() for render-mirroring consumers. */
  public isActive(): boolean {
    return this.isEnabled()
  }

  private invalidateAll(store?: PaintStore): void {
    this.disposeSentinel()
    this.bufferTrimmed = false
    try {
      if (store) store.clear()
      else this.term.clearCellColorOverrides()
    } catch {
      // Terminal may already be disposed during teardown.
    }
  }

  private installSentinel(): void {
    this.disposeSentinel()
    const buffer = this.term.buffer.active
    if (!buffer || buffer.length === 0) return
    const cursorAbsoluteY = buffer.baseY + buffer.cursorY
    const marker = this.term.registerMarker(-cursorAbsoluteY)
    if (!marker || marker.line < 0) return
    this.sentinelMarker = marker
    this.sentinelDisposable = marker.onDispose(() => {
      this.bufferTrimmed = true
      this.sentinelMarker = null
      this.sentinelDisposable = null
    })
  }

  private disposeSentinel(): void {
    this.sentinelDisposable?.dispose()
    ;(this.sentinelMarker as { dispose(): void } | null)?.dispose()
    this.sentinelMarker = null
    this.sentinelDisposable = null
  }

  public forceRefresh(): void {
    if (this.dead) return
    this.invalidateAll()
    this.lineMatchCache.clear()
    // clearCellColorOverrides requests a full repaint in the fork.
    if (!this.paintHook) this.refreshViewport()
  }

  private scanLogicalLine(
    startY: number,
    cols: number,
    scratchCell: IBufferCell,
  ): Map<number, HighlightSpan[]> {
    const buffer = this.term.buffer.active
    const rows: IBufferLine[] = []
    const texts: string[] = []
    let y = startY
    while (y < buffer.length && rows.length < MAX_STITCH_ROWS) {
      const line = buffer.getLine(y)
      if (!line) break
      rows.push(line)
      texts.push(line.translateToString(!isCommandContinuation(this.term, y + 1), 0, cols))
      const next = buffer.getLine(y + 1)
      if (!next || !isLogicalContinuation(this.term, y + 1)) break
      y++
    }

    const perRow = new Map<number, HighlightSpan[]>()
    const stitched = stitchLogicalText(texts)
    let result = this.lineMatchCache.get(stitched.text)
    if (!result) {
      result = matchTextSpans(stitched.text, HIGHLIGHT_RULES, { maxMatches: 120 })
      // Avoid retaining huge wrapped strings. Cache only string offsets:
      // the same text can have different wrap points and cell widths.
      if (result.complete && stitched.text.length <= 1024) {
        if (this.lineMatchCache.size >= MAX_CACHED_MATCH_LINES) {
          this.lineMatchCache.delete(this.lineMatchCache.keys().next().value!)
        }
        this.lineMatchCache.set(stitched.text, result)
      }
    }

    // String index → cell column: the renderer's override consumer walks
    // spans with a monotonic pointer, so they must be in column order.
    const perRowLocal = splitSpansToRows(result.spans, stitched.starts)
    for (let i = 0; i < rows.length; i++) {
      const hasMultibyte = /[^\x00-\xFF]/.test(texts[i])
      const cellMap = hasMultibyte
        ? buildStringToCellMap(rows[i], texts[i].length, cols, scratchCell)
        : null
      const spans: HighlightSpan[] = []
      for (const s of perRowLocal[i]) {
        const cellStartCol = cellMap ? (cellMap[s.start] ?? s.start) : s.start
        const cellEndCol = cellMap ? (cellMap[s.end] ?? s.end) : s.end
        const cellWidth = cellEndCol - cellStartCol
        if (cellWidth <= 0) continue
        spans.push({ cellStartCol, cellWidth, category: s.category })
      }
      perRow.set(startY + i, spans)
    }
    return perRow
  }

  private refreshViewport(start = 0, end = this.term.rows - 1, store?: PaintStore): PaintRange | undefined {
    if (this.dead) return
    try {
      if (this.isEnabled()) return this.refreshViewportInner(start, end, store)
    } catch (error) {
      // Never let an optional highlighter prevent the terminal from painting.
      console.warn('[overlayHighlight] disabling highlighter', error)
      this.dispose()
    }
  }

  private refreshViewportInner(start: number, end: number, store?: PaintStore): PaintRange {
    const buffer = this.term.buffer.active
    const bufferType = buffer.type

    if (bufferType !== this.lastBufferType || this.bufferTrimmed) {
      this.invalidateAll(store)
      this.lastBufferType = bufferType
    }
    // Sentinel only makes sense on the normal buffer: the alternate buffer
    // has no scrollback trimming, and a marker created there dies on switch.
    if (!this.sentinelMarker && bufferType === 'normal') this.installSentinel()

    const viewportY = buffer.viewportY
    const cols = this.term.cols
    const colors = resolveHighlightColors(
      this.term.options.theme,
      useSettingsStore().settings.terminal.highlightColors,
    )

    const range = { start, end }
    const first = viewportY + start
    const last = Math.min(buffer.length - 1, viewportY + end)
    const scratchCell = buffer.getNullCell()
    for (let y = last; y >= first;) {
      const top = logicalLineStart(row => ({ isWrapped: isLogicalContinuation(this.term, row) }), y, MAX_STITCH_ROWS)
      const matches = this.scanLogicalLine(top, cols, scratchCell)
      for (const [row, spans] of matches) {
        const overrides = spans.length ? spans.map(s => ({
          col: s.cellStartCol,
          width: s.cellWidth,
          color: colors[s.category],
        })) : null
        if (store) {
          const changed = store.set(row, overrides)
          // A match can cross the dirty range's soft-wrap boundary.
          if (changed && (row < first || row > last) && row >= viewportY && row < viewportY + this.term.rows) {
            range.start = Math.min(range.start, row - viewportY)
            range.end = Math.max(range.end, row - viewportY)
          }
        } else {
          this.term.setCellColorOverrides(row, overrides)
        }
      }
      y = top - 1
    }
    return range
  }
}

const attached = new WeakMap<XTerm, OverlayHighlighter>()

/** Attach an overlay highlighter to a terminal (idempotent per terminal).
 * Applies to every terminal type; the "文本高亮" setting is the only gate. */
export function attachOverlayHighlighter(term: XTerm): void {
  if (attached.has(term)) return
  const highlighter = new OverlayHighlighter(term)
  attached.set(term, highlighter)
  highlighter.attach()
}

/** Dispose the highlighter bound to a terminal and drop its registry entry.
 * Safe to call during terminal teardown, even if the terminal is already gone. */
export function disposeOverlayHighlighter(term: XTerm): void {
  const highlighter = attached.get(term)
  if (!highlighter) return
  attached.delete(term)
  highlighter.dispose()
}

/** Call after the terminal's theme was swapped: re-applies highlight colors
 * from the new palette immediately (no need to wait for output/scroll). */
export function notifyOverlayHighlightThemeChanged(term: XTerm): void {
  attached.get(term)?.forceRefresh()
}

/** Whether keyword highlighting is actively applied to this terminal right
 * now (attached and enabled in settings). Consumers that mirror the
 * terminal's rendering — like the scrollbar screen preview — use this to
 * stay in sync. */
export function isOverlayHighlightActive(term: XTerm): boolean {
  return attached.get(term)?.isActive() ?? false
}
