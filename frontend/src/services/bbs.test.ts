import { expect, it } from 'vitest'
import type { Terminal } from '@xterm/xterm'
import { isBbs, bbsKey, bbsTheme, listAction, bbsHit, mouseAction } from './bbs'

it('recognizes expanded v2.3.1 settings without enabling plain SSH or legacy UNIX', () => {
  const config = { type: 'ssh', gridCols: 80, gridRows: 24, inputAssist: 'raw', shortcutMode: 'terminal-only', symbolWidth: 'legacy-double' } as const
  expect(isBbs(config)).toBe(true)
  expect(isBbs({ ...config, bbsMode: 'off' })).toBe(false)
  expect(isBbs({ ...config, symbolWidth: '' })).toBe(false)
  expect(isBbs({ type: 'ssh' })).toBe(false)
  expect(isBbs({ type: 'telnet', bbsMode: 'on' })).toBe(true)
  expect(bbsTheme.background).toBe('#000000')
  expect(bbsTheme.blue).toBe('#000080')
})
it('uses numeric Home and End sequences only without modifiers', () => {
  expect(bbsKey({ key: 'Home' } as KeyboardEvent)).toBe('\x1b[1~')
  expect(bbsKey({ key: 'End' } as KeyboardEvent)).toBe('\x1b[4~')
  expect(bbsKey({ key: 'End', shiftKey: true } as KeyboardEvent)).toBe('')
})
it('moves by selectable items and enters titles and boards', () => {
  const articles = ['水木', '编号 发信人 日期 标 题', '◆ 123 a 文章', '----', ' 124 b 标题', '状态']
  expect(listAction(articles, 4, 0, [])).toBe('\x1b[B\r')
  expect(listAction(articles, 2, 0, [])).toBe('\r')
  expect(listAction(articles, 3, 2, [])).toBe('')
  const boards = ['编号 版面名称 版主', '  1 Test 测试', ' 2 Music 音乐', '页码']
  expect(listAction(boards, 1, 0, [2])).toBe('\x1b[A\r')
  expect(listAction(['文章正文', '  1 Test 测试', '状态'], 1, 1, [])).toBe('')
})
it('maps the actual centered screen and respects native mouse tracking', () => {
  const box = { left: 100, right: 900, top: 50, bottom: 530, width: 800, height: 480 }
  const term = { cols: 80, rows: 24, modes: { mouseTrackingMode: 'none' }, hasSelection: () => false,
    element: { querySelector: () => ({ getBoundingClientRect: () => box }) },
    buffer: { active: { viewportY: 0, baseY: 0 } } } as unknown as Terminal
  const e = { clientX: 110, clientY: 80 } as MouseEvent
  expect(mouseAction(term, e)).toBe('\x1b[D')
  expect(mouseAction(term, { ...e, deltaY: 120 } as WheelEvent)).toBe('\x1b[B')
  expect(mouseAction(term, { ...e, deltaY: -120 } as WheelEvent)).toBe('\x1b[A')
  expect(mouseAction(term, { ...e, clientX: 99 } as MouseEvent)).toBe('')
  Object.assign(term.modes, { mouseTrackingMode: 'vt200' })
  expect(mouseAction(term, e)).toBe('')
})

it('shows back only inside the left two cells and otherwise enters the current menu item', () => {
  const box = { left: 100, right: 900, top: 50, bottom: 530, width: 800, height: 480 }
  const active = { viewportY: 0, baseY: 0, cursorY: 1, getLine: () => undefined }
  const term = { cols: 80, rows: 24, modes: { mouseTrackingMode: 'none' }, hasSelection: () => false,
    element: { querySelector: () => ({ getBoundingClientRect: () => box }) },
    buffer: { active } } as unknown as Terminal
  const click = { clientX: 120, clientY: 90, button: 0, detail: 1 } as MouseEvent
  const edge = { ...click, clientX: 119.9 } as MouseEvent
  expect(bbsHit(term, edge)?.back).toBe(true)
  expect(mouseAction(term, edge)).toBe('\x1b[D')
  expect(bbsHit(term, click)?.back).toBe(false)
  expect(mouseAction(term, click)).toBe('\r')
  for (const extra of [{ button: 2 }, { shiftKey: true }, { detail: 2 }, { clientX: 99 }, { clientY: 530 }]) {
    expect(mouseAction(term, { ...click, ...extra } as MouseEvent)).toBe('')
  }
  active.baseY = 1
  expect(mouseAction(term, click)).toBe('')
  active.viewportY = 1
  term.hasSelection = () => true
  expect(mouseAction(term, click)).toBe('')
  expect(bbsHit(term, edge)).toBeUndefined()
})
