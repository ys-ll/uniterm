import type { Terminal, ITheme } from '@xterm/xterm'
import type { ConnectionConfig } from '../types/session'

// v2.3.1 stored expanded scene settings, not the selected preset name.
export function isBbs(c?: Partial<ConnectionConfig> | null): boolean {
  if (!c || (c.type !== 'ssh' && c.type !== 'telnet')) return false
  if (c.bbsMode) return c.bbsMode === 'on'
  return c.gridCols === 80 && c.gridRows === 24 && c.symbolWidth === 'legacy-double' &&
    c.inputAssist === 'raw' && c.shortcutMode === 'terminal-only'
}

export const bbsTheme: ITheme = {
  background: '#000000', foreground: '#c0c0c0', cursor: '#ffffff',
  black: '#000000', red: '#800000', green: '#008000', yellow: '#808000',
  blue: '#000080', magenta: '#800080', cyan: '#008080', white: '#c0c0c0',
  brightBlack: '#808080', brightRed: '#ff0000', brightGreen: '#00ff00', brightYellow: '#ffff00',
  brightBlue: '#0000ff', brightMagenta: '#ff00ff', brightCyan: '#00ffff', brightWhite: '#ffffff',
}

export function bbsKey(e: KeyboardEvent) {
  if (e.isComposing || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return ''
  return e.key === 'Home' ? '\x1b[1~' : e.key === 'End' ? '\x1b[4~' : ''
}

const marker = /^\s*(?:[>＞▶►→◆●★]|->|=>)/u
const header = /(?:作者|发信人|發信人|发表人|发表日期|日期|编号|編號|序号|序號|版主|板主|人气|分類|分类).*(?:标题|標題|主題|主题|版名|板名|讨论区|討論區|版面|看板|中文|名称)|(?:版名|板名|讨论区|討論區|版面|看板|中文|名称|标题|標題).*(?:版主|板主|人氣|人气|作者|日期|在线|中文|英文)/
const arrow = (up: boolean) => up ? '\x1b[A' : '\x1b[B'

// Screen rows are zero-based. Never use a screen row as a remote article ID.
export function listAction(lines: string[], clicked: number, cursor: number, highlighted: number[]) {
  const top = lines.slice(0, 6).findIndex(line => header.test(line.replace(/\s/g, '')))
  if (top < 0 || clicked <= top || clicked >= lines.length - 1) return ''
  const rows: number[] = []
  for (let i = top + 1; i < lines.length - 1; i++) {
    const text = lines[i].replace(marker, '').trim()
    if (/^(?:[+*#!%~=-]?\s*(?:\d+[.)]?|置顶|置頂)\s+|[A-Za-z][\w.-]*\s+\S)/u.test(text)) rows.push(i)
  }
  const target = rows.indexOf(clicked)
  if (target < 0) return ''
  const marked = rows.filter(i => marker.test(lines[i]))
  const lit = rows.filter(i => highlighted.includes(i))
  const selected = marked.length === 1 ? marked[0] : lit.length === 1 ? lit[0] : cursor
  const current = rows.indexOf(selected)
  if (current < 0) return ''
  return arrow(target < current).repeat(Math.abs(target - current)) + '\r'
}

// Hover and click must agree even when a fixed grid is centered or scaled.
export function bbsHit(term: Terminal, e: MouseEvent) {
  if (e.defaultPrevented || e.ctrlKey || e.shiftKey || e.altKey || e.metaKey ||
      term.modes.mouseTrackingMode !== 'none' || term.hasSelection()) return
  const buf = term.buffer.active
  if (buf.viewportY !== buf.baseY) return
  const screen = term.element?.querySelector('.xterm-screen')?.getBoundingClientRect()
  if (!screen?.width || !screen.height || e.clientX < screen.left || e.clientX >= screen.right ||
      e.clientY < screen.top || e.clientY >= screen.bottom) return
  const col = Math.floor((e.clientX - screen.left) * term.cols / screen.width)
  const row = Math.floor((e.clientY - screen.top) * term.rows / screen.height)
  return { back: col < 2, row }
}

export function mouseAction(term: Terminal, e: MouseEvent | WheelEvent): string {
  const hit = bbsHit(term, e)
  if (!hit) return ''
  if ('deltaY' in e) return e.deltaY ? arrow(e.deltaY < 0) : ''
  if (e.button || e.detail > 1 || (e.target as Element | null)?.closest?.('a')) return ''
  if (hit.back) return '\x1b[D'
  const buf = term.buffer.active
  const lines: string[] = [], highlighted: number[] = []
  for (let i = 0; i < term.rows; i++) {
    const line = buf.getLine(buf.baseY + i)
    lines.push(line?.translateToString(true) ?? '')
    const cell = line?.getCell(4)
    if (cell && (cell.isInverse() || !cell.isBgDefault())) highlighted.push(i)
  }
  // Menus and Top Ten pages rely on the server's current selection.
  return listAction(lines, hit.row, buf.cursorY, highlighted) || '\r'
}
