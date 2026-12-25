// Overlay keyword highlighter. Instead of rewriting the pty stream, it
// re-scans the xterm buffer after writes/scrolls and recolors matched cells
// through the CellColorOverrideStore API patched into our @xterm/xterm fork
// (setCellColorOverrides). Colors are applied to the original rendered text
// inside the DOM renderer — no overlay DOM of our own, no alignment concerns,
// no interaction with the data stream.
//
// The API takes absolute (ydisp-independent) buffer line indexes, which stay
// stable as content scrolls, so overrides set once keep tracking their line.
// Invalidations needed on our side: scrollback trims (sentinel marker),
// resize reflows, and alternate-buffer switches — each wipes the store.
//
// Performance machinery: visible-viewport-only scans (bottom-up so fresh
// output highlights first), an LRU over immutable scrollback lines, a
// per-refresh time budget with rAF continuation, and a write debounce with a
// max-wait escape so sustained output still gets highlighted. Matching is per
// logical line: rows the terminal soft-wrapped (isWrapped) are stitched
// together before matching so wrapped strings highlight as one run.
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

interface RefreshBudget {
  deadlineMs: number
  hitLimit: boolean
}

// Minimum spacing between synchronous (first-paint) scans. onWriteParsed
// runs in the write task, before the render frame's rAF — scanning there
// colors rows before their FIRST paint. Writes following within the same
// frame fall back to the trailing debounce and catch up on the next scan.
const SYNC_SCAN_MIN_INTERVAL_MS = 10
// Trailing catch-up only: batches writes that arrived inside the sync-scan
// gate window (e.g. output stopping right after a scan). One frame long —
// anything longer just delays those rows' color.
const DEBOUNCE_MS = 16
// Sustained output keeps resetting the trailing write debounce; after this
// long a refresh runs anyway so highlights keep up with a long stream
// instead of only appearing once the output ends.
const WRITE_MAX_WAIT_MS = 500
const SCROLL_IDLE_DEBOUNCE_MS = 120
const MAX_REFRESH_TIME_MS = 3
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
  /** Immutable (scrollback) absolute line index → resolved spans, including []. */
  private lineMatchCache = new Map<number, HighlightSpan[]>()
  private writeDebounceTimer: ReturnType<typeof setTimeout> | null = null
  private writePendingSince = 0
  private lastSyncScan = -Infinity
  private scrollDebounceTimer: ReturnType<typeof setTimeout> | null = null
  private continuationFrame: number | null = null
  private disposables: IDisposable[] = []
  private dead = false
  private lastViewportY = -1

  /** Marker anchored at buffer line 0; disposed by xterm when that line is
   * trimmed from scrollback, letting us detect cache-wide index shifts. */
  private sentinelMarker: unknown = null
  private sentinelDisposable: IDisposable | null = null
  private bufferTrimmed = false
  /** Active buffer kind at the last refresh; a switch means every override
   * and cached span is stale (full-screen app took over / released). */
  private lastBufferType: string | null = null

  constructor(term: XTerm) {
    this.term = term

    this.disposables.push(
      this.term.onWriteParsed(() => { updateCommandWraps(this.term); this.triggerWriteRefresh() }),
      this.term.onResize(() => {
        this.invalidateAll()
        this.lastViewportY = -1
        this.triggerWriteRefresh()
      }),
      this.term.onRender(() => {
        const currentViewportY = this.term.buffer.active?.viewportY ?? 0
        if (currentViewportY !== this.lastViewportY) {
          this.lastViewportY = currentViewportY
          this.triggerScrollRefresh()
        }
      }),
    )
  }

  /** Kick off an initial pass. The enable decision itself is re-evaluated on
   * every refresh, so toggling the setting in the UI works live without
   * re-attaching. */
  public attach(): void {
    this.triggerWriteRefresh()
  }

  public dispose(): void {
    if (this.dead) return
    this.dead = true
    this.invalidateAll()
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

  private clearTimers(): void {
    if (this.writeDebounceTimer) {
      clearTimeout(this.writeDebounceTimer)
      this.writeDebounceTimer = null
    }
    if (this.scrollDebounceTimer) {
      clearTimeout(this.scrollDebounceTimer)
      this.scrollDebounceTimer = null
    }
    this.cancelContinuationRefresh()
  }

  private invalidateAll(): void {
    this.clearTimers()
    try {
      this.term.clearCellColorOverrides()
    } catch {
      // Terminal may already be disposed during teardown.
    }
    this.lineMatchCache.clear()
    this.disposeSentinel()
    this.bufferTrimmed = false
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

  private canRefresh(): boolean {
    if (!this.isEnabled() || this.dead) return false
    try {
      // Touch the buffer so a disposed terminal flips us off here rather
      // than throwing inside the scan.
      void this.term.buffer.active.type
      return true
    } catch {
      this.dead = true
      return false
    }
  }

  private triggerWriteRefresh(): void {
    if (!this.canRefresh()) return
    if (this.scrollDebounceTimer !== null) return
    const now = performance.now()
    // Scan synchronously when the last scan isn't brand new: this runs before
    // the render frame, so new rows are painted colored from the start —
    // no white flash. Rapid follow-up writes within the same frame batch
    // through the trailing debounce instead.
    if (now - this.lastSyncScan >= SYNC_SCAN_MIN_INTERVAL_MS) {
      this.lastSyncScan = now
      this.writePendingSince = now
      this.refreshViewport()
      return
    }
    if (this.writeDebounceTimer) {
      clearTimeout(this.writeDebounceTimer)
    } else {
      this.writePendingSince = now
    }
    if (now - this.writePendingSince >= WRITE_MAX_WAIT_MS) {
      this.writeDebounceTimer = null
      this.refreshViewport()
      return
    }
    this.writeDebounceTimer = setTimeout(() => {
      this.writeDebounceTimer = null
      this.refreshViewport()
    }, DEBOUNCE_MS)
  }

  /** Trailing debounce: scrolling preempts pending highlight work. */
  private triggerScrollRefresh(): void {
    if (!this.canRefresh()) return
    if (this.writeDebounceTimer !== null) {
      clearTimeout(this.writeDebounceTimer)
      this.writeDebounceTimer = null
    }
    this.cancelContinuationRefresh()
    if (this.scrollDebounceTimer !== null) clearTimeout(this.scrollDebounceTimer)
    this.scrollDebounceTimer = setTimeout(() => {
      this.scrollDebounceTimer = null
      this.refreshViewport()
    }, SCROLL_IDLE_DEBOUNCE_MS)
  }

  /** A refresh hit its time budget mid-viewport — continue on the next frame
   * so the rest of the viewport completes without waiting for another
   * terminal event. */
  private triggerContinuationRefresh(): void {
    if (!this.canRefresh()) return
    if (this.continuationFrame !== null || this.scrollDebounceTimer !== null) return
    this.continuationFrame = requestAnimationFrame(() => {
      this.continuationFrame = null
      this.refreshViewport()
    })
  }

  /** Re-apply overrides after a theme switch: colors are resolved per
   * refresh from the terminal's palette, so a forced pass over the viewport
   * rewrites them with the new theme's colors (and wiping the store drops
   * the stale colors baked into off-viewport rows). */
  public forceRefresh(): void {
    if (this.dead) return
    if (!this.isEnabled()) {
      // Turning highlighting off must also remove colors already baked into
      // cells while it was on.
      this.clearTimers()
      try {
        this.term.clearCellColorOverrides()
      } catch {
        this.dead = true
        return
      }
      this.lineMatchCache.clear()
      this.lastViewportY = -1
      return
    }
    if (!this.canRefresh()) return
    this.term.clearCellColorOverrides()
    this.lineMatchCache.clear()
    this.lastViewportY = -1
    this.refreshViewport()
  }

  private cancelContinuationRefresh(): void {
    if (this.continuationFrame !== null) {
      cancelAnimationFrame(this.continuationFrame)
      this.continuationFrame = null
    }
  }

  private getCachedSpans(lineY: number): HighlightSpan[] | undefined {
    const spans = this.lineMatchCache.get(lineY)
    if (spans === undefined) return undefined
    // LRU touch
    this.lineMatchCache.delete(lineY)
    this.lineMatchCache.set(lineY, spans)
    return spans
  }

  private setCachedSpans(lineY: number, spans: HighlightSpan[]): void {
    this.lineMatchCache.delete(lineY)
    this.lineMatchCache.set(lineY, spans)
    while (this.lineMatchCache.size > MAX_CACHED_MATCH_LINES) {
      const oldest = this.lineMatchCache.keys().next().value
      if (oldest === undefined) break
      this.lineMatchCache.delete(oldest)
    }
  }


  private isBudgetExhausted(budget: RefreshBudget): boolean {
    if (budget.hitLimit) return true
    if (performance.now() > budget.deadlineMs) {
      budget.hitLimit = true
      return true
    }
    return false
  }

  /** Match rules over one logical line: the physical rows [startY …] stitched
   * together while the terminal's `isWrapped` flag says they were folded.
   * Spans come back per physical row — clipped at the wrap seam, mapped to
   * cell columns — ready for setCellColorOverrides. */
  private scanLogicalLine(
    startY: number,
    cols: number,
    scratchCell: IBufferCell,
    budget: RefreshBudget,
  ): { perRow: Map<number, HighlightSpan[]>; complete: boolean } {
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
    if (!stitched.text) {
      for (let i = 0; i < rows.length; i++) perRow.set(startY + i, [])
      return { perRow, complete: true }
    }
    const result = matchTextSpans(stitched.text, HIGHLIGHT_RULES, {
      maxMatches: 120,
      shouldStop: () => this.isBudgetExhausted(budget),
    })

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
    return { perRow, complete: result.complete }
  }

  private refreshViewport(): void {
    if (!this.canRefresh()) return
    try {
      this.refreshViewportInner()
    } catch {
      // Terminal disposed mid-refresh; stop all future work.
      this.dead = true
      this.clearTimers()
    }
  }

  private refreshViewportInner(): void {
    const buffer = this.term.buffer.active
    const bufferType = buffer.type

    // Entering or leaving a full-screen app invalidates everything at once:
    // absolute indices refer to a different buffer and the match cache
    // describes the other screen.
    if (bufferType !== this.lastBufferType) {
      this.term.clearCellColorOverrides()
      this.lineMatchCache.clear()
      this.disposeSentinel()
      this.bufferTrimmed = false
      this.lastBufferType = bufferType
    }

    if (this.bufferTrimmed) {
      // Scrollback was trimmed: all absolute indices shifted.
      this.invalidateAll()
    }
    // Sentinel only makes sense on the normal buffer: the alternate buffer
    // has no scrollback trimming, and a marker created there dies on switch.
    if (!this.sentinelMarker && bufferType === 'normal') this.installSentinel()

    const viewportY = buffer.viewportY
    const rows = this.term.rows
    const cols = this.term.cols
    const totalLines = buffer.length
    const screenStartY = buffer.baseY
    const budget: RefreshBudget = {
      deadlineMs: performance.now() + MAX_REFRESH_TIME_MS,
      hitLimit: false,
    }
    const colors = resolveHighlightColors(
      this.term.options.theme,
      useSettingsStore().settings.terminal.highlightColors,
    )

    // Visible viewport only, bottom-up: newly output lines sit at the bottom
    // of the screen, so a truncated pass decorates them first.
    const scanStart = viewportY
    const scanEnd = Math.min(totalLines - 1, viewportY + rows - 1)
    const scratchCell = buffer.getNullCell()
    // Rows whose overrides were already synced by a stitched logical-line
    // scan during this refresh.
    const covered = new Set<number>()

    for (let lineY = scanEnd; lineY >= scanStart; lineY--) {
      if (this.isBudgetExhausted(budget)) break
      if (covered.has(lineY)) continue
      const line = buffer.getLine(lineY)
      if (!line) continue

      // Walk up to the logical line's first row: continuation rows above are
      // stitched into this scan so matches can straddle the wrap seam.
      const startY = logicalLineStart((y) => ({ isWrapped: isLogicalContinuation(this.term, y) }), lineY, MAX_STITCH_ROWS)

      let spans: HighlightSpan[] | undefined
      if (lineY < screenStartY && startY === lineY) {
        // Standalone scrollback row: cacheable per row as before.
        const cached = this.getCachedSpans(lineY)
        if (cached !== undefined) {
          spans = cached
        }
      }
      if (spans === undefined) {
        const result = this.scanLogicalLine(startY, cols, scratchCell, budget)
        for (const [y, rowSpans] of result.perRow) {
          covered.add(y)
          if (y < screenStartY && result.complete) this.setCachedSpans(y, rowSpans)
          // Always sync the row's overrides: empty spans clear stale entries
          // (e.g. a vim redraw removed the match). The store no-ops when
          // nothing changed. Overrides for lines above the viewport are kept
          // so scrolling back re-renders them immediately without a rescan.
          this.setOverrides(y, rowSpans, colors)
        }
        lineY = startY
        continue
      }

      this.setOverrides(lineY, spans, colors)
    }

    if (budget.hitLimit) {
      this.triggerContinuationRefresh()
    }
  }

  /** Apply one row's spans as cell color overrides. */
  private setOverrides(
    lineY: number,
    spans: HighlightSpan[],
    colors: Record<HighlightCategory, string>,
  ): void {
    this.term.setCellColorOverrides(
      lineY,
      spans.length > 0
        ? spans.map((s): ICellColorSpan => ({
            col: s.cellStartCol,
            width: s.cellWidth,
            color: colors[s.category],
          }))
        : null,
    )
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
