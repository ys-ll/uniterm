// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Terminal } from '@xterm/xterm'
import { getLineHighlightColors, OverlayHighlighter } from './overlayHighlight'

const settings = { terminal: { highlightEnabled: true } }
vi.mock('../stores/settingsStore', () => ({ useSettingsStore: () => ({ settings }) }))

let term: Terminal
let highlighter: OverlayHighlighter
let renderer: { renderRows(start: number, end: number): void }
let original: typeof renderer.renderRows

beforeEach(async () => {
  vi.stubGlobal('matchMedia', () => ({ matches: false, addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {} }))
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
  const { Terminal } = await import('@xterm/xterm')
  term = new Terminal({ cols: 20, rows: 3, scrollback: 4, allowProposedApi: true, theme: { red: '#ed1234' } })
  term.open(document.body)
  renderer = (term as any)._core._renderService._renderer.value
  original = renderer.renderRows
  settings.terminal.highlightEnabled = true
  highlighter = new OverlayHighlighter(term)
  highlighter.attach()
})

afterEach(() => {
  highlighter?.dispose()
  term?.dispose()
  document.body.replaceChildren()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function write(text: string) {
  return new Promise<void>(resolve => term.write(text, resolve))
}

function redText(row: number) {
  const el = term.element!.querySelector('.xterm-rows')!.children[row]
  return Array.from(el.querySelectorAll('span'))
    .filter(s => s.style.color === 'rgb(237, 18, 52)')
    .map(s => s.textContent).join('')
}

it('paints the first frame of each batch in color through scrolling and scrollback trim', async () => {
  const schedule = vi.spyOn(term, 'setCellColorOverrides')
  for (let i = 0; i < 6; i++) {
    await write('info\r\nERROR ' + i + '\r\n')
    renderer.renderRows(0, 2)
    expect(redText(1)).toBe('ERROR')
  }
  // jsdom has no viewport geometry for scrollLines. Move the buffer directly.
  ;(term as any)._core.buffer.ydisp--
  expect(term.buffer.active.viewportY).toBe(3)
  renderer.renderRows(0, 2)
  expect(redText(2)).toBe('ERROR')
  expect(schedule).not.toHaveBeenCalled()
})

it('only prepares dirty rows and clears overwritten text before painting', async () => {
  await write('ERROR\r\nERROR')
  const store = vi.spyOn((term as any)._core.cellColorOverrides, 'set')
  renderer.renderRows(1, 1)
  expect(store.mock.calls.map(([row]) => row)).toEqual([1])
  expect(redText(1)).toBe('ERROR')
  await write('\rplain')
  renderer.renderRows(1, 1)
  expect(redText(1)).toBe('')
})

it('clears colors on disable and restores the renderer on disposal', async () => {
  await write('ERROR')
  renderer.renderRows(0, 0)
  expect(redText(0)).toBe('ERROR')
  settings.terminal.highlightEnabled = false
  highlighter.forceRefresh()
  renderer.renderRows(0, 0)
  expect(redText(0)).toBe('')
  highlighter.dispose()
  expect(renderer.renderRows).toBe(original)
})

it('paints both halves of a match completed on the next row', async () => {
  await write(' '.repeat(18) + 'ER')
  renderer.renderRows(0, 0)
  await write('ROR')
  renderer.renderRows(1, 1)
  expect(redText(0)).toBe('ER')
  expect(redText(1)).toBe('ROR')
})

it('keeps scrollbar preview colors aligned after wide characters', async () => {
  await write('\u4e2d ERROR')
  const line = term.buffer.active.getLine(0)!
  const colors = getLineHighlightColors(line, term.cols, term.options.theme)
  expect(colors[2]).toBeUndefined()
  expect(colors.slice(3, 8)).toEqual(Array(5).fill('#ed1234'))
})
