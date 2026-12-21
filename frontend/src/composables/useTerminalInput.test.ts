import { describe, it, expect, beforeAll, vi } from 'vitest'
import { useTerminalInput } from './useTerminalInput'

// handleInput schedules cursor-position reads through requestAnimationFrame
// (PR #434 rAF coalescing). The default vitest environment is node, which
// has no rAF — run the callback synchronously so assertions see the result.
beforeAll(() => {
  const g = globalThis as any
  if (typeof g.requestAnimationFrame !== 'function') {
    g.requestAnimationFrame = (cb: FrameRequestCallback) => {
      cb(0)
      return 0
    }
    g.cancelAnimationFrame = () => {}
  }
})

function mkTerminal(opts: {
  cursorY?: number; cursorX?: number; lines: string[]; rows?: number; wrapped?: number[]
} = { lines: [] }) {
  const { cursorY = 0, cursorX, lines, rows = 24 } = opts
  const wrapped = new Set(opts.wrapped ?? [])
  return {
    rows,
    buffer: {
      active: {
        y: cursorY,
        ...(cursorX === undefined ? {} : { cursorX }),
        baseY: 0,
        getLine: (y: number) => lines[y] === undefined ? undefined : {
          translateToString: () => lines[y],
          isWrapped: () => wrapped.has(y),
        },
      },
    },
  } as any
}

describe('useTerminalInput', () => {
  describe('lineBuffer (char-array backed)', () => {
    it('get/set round-trip and preserve CJK chars', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.lineBuffer.value = 'hello'
      expect(t.lineBuffer.value).toBe('hello')
      t.lineBuffer.value = 'hi 你好'
      expect(t.lineBuffer.value).toBe('hi 你好')
    })

    it('handleInput inserts at cursor in the middle without losing existing chars', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.lineBuffer.value = 'hllo'
      t.cursorIndex.value = 1
      t.handleInput('e')
      expect(t.lineBuffer.value).toBe('hello')
      expect(t.cursorIndex.value).toBe(2)
    })

    it('handleInput appends when cursor is at end', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abc')
      expect(t.lineBuffer.value).toBe('abc')
      expect(t.cursorIndex.value).toBe(3)
      expect(t.isAtLineEnd()).toBe(true)
    })

    it('handleInput backspace removes char before cursor and shifts left', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abc')
      t.cursorIndex.value = 3
      t.handleInput('\b')
      expect(t.lineBuffer.value).toBe('ab')
      expect(t.cursorIndex.value).toBe(2)
    })

    it('handleInput backspace at cursor 0 is a no-op', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abc')
      t.cursorIndex.value = 0
      t.handleInput('\b')
      expect(t.lineBuffer.value).toBe('abc')
      expect(t.cursorIndex.value).toBe(0)
    })

    it('Ctrl+A / Ctrl+E move cursor to start / end', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abcde')
      t.cursorIndex.value = 2
      t.handleInput('\x01')
      expect(t.cursorIndex.value).toBe(0)
      t.handleInput('\x05')
      expect(t.cursorIndex.value).toBe(5)
    })

    it('Ctrl+K deletes from cursor to end of line', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abcdef')
      t.cursorIndex.value = 2
      t.handleInput('\x0b')
      expect(t.lineBuffer.value).toBe('ab')
      expect(t.cursorIndex.value).toBe(2)
    })

    it('Ctrl+U deletes from beginning to cursor', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('abcdef')
      t.cursorIndex.value = 4
      t.handleInput('\x15')
      expect(t.lineBuffer.value).toBe('ef')
      expect(t.cursorIndex.value).toBe(0)
    })

    it.each([
      ['curl --header value', 19, 'curl --header ', 14],
      ['echo hello   ', 13, 'echo ', 5],
      ['echo foo/bar.txt', 16, 'echo ', 5],
      ['echo 你好😀', 8, 'echo ', 5],
      ['one two three', 7, 'one  three', 4],
      ['   ', 3, '', 0],
      ['', 0, '', 0],
      ['command', 0, 'command', 0],
    ])('Ctrl+W updates the word before the cursor: %s', (text, cursor, expected, expectedCursor) => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.lineBuffer.value = text as string
      t.cursorIndex.value = cursor as number
      t.handleInput('\x17')
      expect(t.lineBuffer.value).toBe(expected)
      expect(t.cursorIndex.value).toBe(expectedCursor)
      expect(t.currentToken.value).toBe((expected as string).slice(0, expectedCursor as number).trim())
    })

    it('does not update the suggestion model in an alternate-screen application', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.lineBuffer.value = 'echo hello'
      t.cursorIndex.value = 10
      t.handleSessionData('\x1b[?1049h')
      t.handleInput('\x17')
      expect(t.lineBuffer.value).toBe('echo hello')
    })

    it('Enter clears the local buffer', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('ls')
      t.handleInput('\r')
      expect(t.lineBuffer.value).toBe('')
      expect(t.cursorIndex.value).toBe(0)
    })

    it('isAtLineEnd reflects the char-array, not a stale string copy', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: null })
      t.handleInput('ab')
      expect(t.isAtLineEnd()).toBe(true)
      t.cursorIndex.value = 1
      expect(t.isAtLineEnd()).toBe(false)
    })
  })

  describe('getSubmittedCommand (strict prompt row at cursor)', () => {
    function makeInput(terminal: any) {
      return useTerminalInput(terminal, {
        mode: 'ssh',
        sessionId: 's1',
      })
    }

    it('returns the tracked input, which is exactly what gets sent', () => {
      const t = makeInput(mkTerminal({ cursorY: 0, lines: ['user@host:~$ stale'] }))
      t.handleInput('ls -la')
      expect(t.getSubmittedCommand()).toBe('ls -la')
    })

    it('does not fall back to the screen for whitespace-only input', () => {
      const t = makeInput(mkTerminal({ cursorY: 1, lines: ['my-last-command', 'user@host:~$ '] }))
      t.handleInput('   ')
      expect(t.getSubmittedCommand()).toBeNull()
    })

    it('reads the prompt row under the cursor when no keystrokes were tracked', () => {
      const t = makeInput(mkTerminal({
        cursorY: 0,
        lines: ['user@host:~$ git status'],
      }))
      expect(t.getSubmittedCommand()).toBe('git status')
    })

    it('joins wrapped continuation rows of the input line', () => {
      const t = makeInput(mkTerminal({
        cursorY: 4,
        lines: [
          'user@host:~$ echo aaaa',
          'bbbbbbbbbbbbbbbbbb',
          'cccccccccccccccccccc',
          'dddddddddddddddddd',
          'eeeeeeeeeeeeeeeeeeee',
        ],
        wrapped: [1, 2, 3, 4],
      }))
      expect(t.getSubmittedCommand()).toBe(
        'echo aaaabbbbbbbbbbbbbbbbbbccccccccccccccccccccdddddddddddddddddd' +
        'eeeeeeeeeeeeeeeeeeee',
      )
    })

    it('stops joining at a non-wrapped row', () => {
      const t = makeInput(mkTerminal({
        cursorY: 1,
        lines: [
          'user@host:~$ cat foo',
          'bar',
          'zz',
        ],
        wrapped: [1],
      }))
      expect(t.getSubmittedCommand()).toBe('cat foobar')
    })

    it('extracts a root prompt with brackets', () => {
      const t = makeInput(mkTerminal({
        cursorY: 0,
        lines: ['[root@node ~]# git log --oneline -5'],
      }))
      expect(t.getSubmittedCommand()).toBe('git log --oneline -5')
    })

    it('extracts from a macOS zsh "%" prompt', () => {
      const t = makeInput(mkTerminal({
        cursorY: 0,
        lines: ['dungvv@Mac src % claude'],
      }))
      expect(t.getSubmittedCommand()).toBe('claude')
    })

    it('extracts bare "$" and "%" prompts', () => {
      expect(makeInput(mkTerminal({ cursorY: 0, lines: ['$ ls'] })).getSubmittedCommand()).toBe('ls')
      expect(makeInput(mkTerminal({ cursorY: 0, lines: ['% pwd'] })).getSubmittedCommand()).toBe('pwd')
    })

    it('returns null for an idle prompt instead of reading older output rows', () => {
      const t = makeInput(mkTerminal({
        cursorY: 1,
        lines: [
          'ApiAccessLogFilter - [API] GET /api/config/flags -> 200 3ms',
          'user@host:~$ ',
        ],
      }))
      expect(t.getSubmittedCommand()).toBeNull()
    })

    it.each([
      '(com.jxzj.policy.service.impl.YangGuangInsureServiceImpl) (YangGuangInsureServiceImpl.java:617)',
      'ApiAccessLogFilter - [API] GET /api/config/flags -> 200 3ms',
      '[nio-8080-exec-4] c.j.p.controller.AuthController : 企微登录成功: userId=1, name=易芳妹',
      '=> naming to docker.io/library/atom-server:latest 0.0s',
      'e87c9a20d088',
      '"GET / HTTP/1.1" 200 -',
      '等待输入超时：自动注销',
      'Downloading: 50% complete',
      'still working...',
    ])('does not treat an output row as a command: %s', (row) => {
      const t = makeInput(mkTerminal({ cursorY: 0, lines: [row] }))
      expect(t.getSubmittedCommand()).toBeNull()
    })

    it('returns null for an empty or non-prompt row', () => {
      expect(makeInput(mkTerminal({ cursorY: 0, lines: ['no prompt here'] })).getSubmittedCommand()).toBeNull()
      expect(makeInput(mkTerminal({ cursorY: 0, lines: [''] })).getSubmittedCommand()).toBeNull()
    })

    it('falls back to the screen after a recall with no tracked keystrokes', () => {
      const t = makeInput(mkTerminal({ cursorY: 0, lines: ['user@host:~$ docker ps'] }))
      expect(t.getSubmittedCommand()).toBe('docker ps')
    })

    it('drops an aborted line so Ctrl+C is not recorded on the next Enter', () => {
      const t = makeInput(mkTerminal({ cursorY: 0, lines: ['user@host:~$ '] }))
      t.handleInput('rm -rf tmp')
      t.handleInput('\x03')
      expect(t.lineBuffer.value).toBe('')
      expect(t.getSubmittedCommand()).toBeNull()
    })

    it('prefers the redrawn prompt row while a Tab completion resync is pending', () => {
      const lines = ['user@host:~$ git sta']
      const t = makeInput(mkTerminal({ cursorY: 0, lines }))
      t.handleInput('git sta')
      t.handleInput('\t')
      t.noteLineResync()
      lines[0] = 'user@host:~$ git status'
      t.handleSessionData('git status')
      expect(t.lineBuffer.value).toBe('git sta')
      expect(t.getSubmittedCommand()).toBe('git status')
      t.clearBuffer()
    })

    it('prefers the redrawn prompt row while a history recall resync is pending', () => {
      const lines = ['user@host:~$ echo old']
      const t = makeInput(mkTerminal({ cursorY: 0, lines }))
      t.handleInput('\x1b[A')
      lines[0] = 'user@host:~$ docker ps'
      t.handleSessionData('docker ps')
      expect(t.getSubmittedCommand()).toBe('docker ps')
      t.clearBuffer()
    })

    it('keeps the real cursor column after a prefix history recall', () => {
      vi.useFakeTimers()
      try {
        const lines = ['user@host:~$ git sta']
        // Prompt is 13 cells; the typed prefix "git" ends at column 16.
        const terminal = mkTerminal({ cursorY: 0, cursorX: 16, lines })
        const t = makeInput(terminal)
        t.handleInput('git')
        t.handleInput('\x1b[A')
        lines[0] = 'user@host:~$ git status --short'
        t.handleSessionData('git status --short')
        vi.advanceTimersByTime(50)
        expect(t.lineBuffer.value).toBe('git status --short')
        expect(t.cursorIndex.value).toBe(3)
        expect(t.isAtLineEnd()).toBe(false)
        t.clearBuffer()
      } finally {
        vi.useRealTimers()
      }
    })

    it('maps a cursor on a wrapped continuation row back to its char index', () => {
      vi.useFakeTimers()
      try {
        const lines = [
          'user@host:~$ echo aaaa',
          'bbbbbbbbbbbbbbbbbb',
        ]
        // Prompt (13) + "echo aaaa" (9) = 22 cells on the first row; 5 chars
        // into the wrapped row is column 5.
        const terminal = mkTerminal({
          cursorY: 1,
          cursorX: 5,
          lines,
          wrapped: [1],
        })
        const t = makeInput(terminal)
        t.handleInput('\x1b[A')
        t.handleSessionData('x')
        vi.advanceTimersByTime(50)
        expect(t.lineBuffer.value).toBe('echo aaaabbbbbbbbbbbbbbbbbb')
        expect(t.cursorIndex.value).toBe(14)
        t.clearBuffer()
      } finally {
        vi.useRealTimers()
      }
    })
  })

  describe('multi-line paste capture', () => {
    it('collects each submitted line while feeding the line model', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: 's1' })
      const submitted: string[] = []
      t.handleInput('echo one\necho two\n', submitted)
      expect(submitted).toEqual(['echo one', 'echo two'])
      expect(t.lineBuffer.value).toBe('')
    })

    it('keeps typed text before the pasted chunk in the first line', () => {
      const t = useTerminalInput(null, { mode: 'ssh', sessionId: 's1' })
      t.handleInput('ls ')
      const submitted: string[] = []
      t.handleInput('&& pwd\r', submitted)
      expect(submitted).toEqual(['ls && pwd'])
    })
  })

  describe('password (echo-off) detection', () => {
    // A terminal whose cursor column can be moved on demand, mimicking the
    // shell echo arriving after an SSH round trip.
    function mkCoreTerminal(opts: { x: number; row?: string }) {
      const listeners: Array<() => void> = []
      const term: any = {
        rows: 24,
        buffer: {
          active: {
            y: 0,
            baseY: 0,
            cursorX: opts.x,
            getLine: (y: number) => y === 0 ? {
              translateToString: () => opts.row ?? 'user@host:~$ ',
              isWrapped: () => false,
            } : undefined,
          },
        },
        _core: {
          buffer: { x: opts.x, y: 0 },
          _renderService: { dimensions: { css: { cell: { width: 9, height: 17 } } } },
        },
        onCursorMove: (cb: () => void) => {
          listeners.push(cb)
          return {
            dispose: () => {
              const i = listeners.indexOf(cb)
              if (i >= 0) listeners.splice(i, 1)
            },
          }
        },
      }
      return {
        term,
        moveCursor: (x: number) => {
          term._core.buffer.x = x
          listeners.forEach(cb => cb())
        },
      }
    }

    it('does not treat a lagging echo as a password prompt', () => {
      vi.useFakeTimers()
      try {
        const { term, moveCursor } = mkCoreTerminal({ x: 13 })
        const t = useTerminalInput(term, { mode: 'ssh', sessionId: 's1' })
        // Two keystrokes land before the shell has echoed either of them.
        t.handleInput('c')
        t.handleInput('d')
        vi.advanceTimersByTime(50)
        moveCursor(15)
        vi.advanceTimersByTime(300)
        expect(t.isPasswordMode()).toBe(false)
        t.dispose()
      } finally {
        vi.useRealTimers()
      }
    })

    it('recognises a password prompt from the prompt row immediately', () => {
      const { term } = mkCoreTerminal({ x: 27, row: '[sudo] password for root: ' })
      const t = useTerminalInput(term, { mode: 'ssh', sessionId: 's1' })
      t.handleInput('s')
      expect(t.isPasswordMode()).toBe(true)
      t.dispose()
    })

    it('detects echo-off input once the cursor stays put past the grace period', () => {
      vi.useFakeTimers()
      try {
        const { term } = mkCoreTerminal({ x: 11, row: 'Enter PIN: ' })
        const t = useTerminalInput(term, { mode: 'ssh', sessionId: 's1' })
        t.handleInput('1')
        expect(t.isPasswordMode()).toBe(false)
        vi.advanceTimersByTime(200)
        expect(t.isPasswordMode()).toBe(true)
        t.dispose()
      } finally {
        vi.useRealTimers()
      }
    })

    it('clears password mode when a late echo finally moves the cursor', () => {
      vi.useFakeTimers()
      try {
        const { term, moveCursor } = mkCoreTerminal({ x: 13 })
        const onEchoObserved = vi.fn()
        const t = useTerminalInput(term, { mode: 'ssh', sessionId: 's1', onEchoObserved })
        t.handleInput('c')
        vi.advanceTimersByTime(200)
        expect(t.isPasswordMode()).toBe(true)
        moveCursor(14)
        expect(t.isPasswordMode()).toBe(false)
        expect(onEchoObserved).toHaveBeenCalledTimes(1)
        t.dispose()
      } finally {
        vi.useRealTimers()
      }
    })
  })

  describe('tracked modes', () => {
    // Panel.vue maps both local shells and WSL to mode 'local'. They used to be
    // skipped alongside sftp, so the line buffer stayed empty and no suggestion
    // — popup or inline hint — could ever appear outside ssh.
    it.each(['ssh', 'local'] as const)('tracks the typed line in %s mode', (mode) => {
      const t = useTerminalInput(null, { mode, sessionId: 's1' })
      t.handleInput('git st')
      expect(t.lineBuffer.value).toBe('git st')
      expect(t.currentToken.value).toBe('git st')
    })

    it('ignores sftp panels, which have no shell line', () => {
      const t = useTerminalInput(null, { mode: 'sftp', sessionId: 's1' })
      t.handleInput('git st')
      expect(t.lineBuffer.value).toBe('')
    })

    // Without this, inAlternateScreen would never be set on a local panel and
    // suggestions would draw over a locally-run vim or k9s.
    it('tracks the alternate screen in local mode', () => {
      const t = useTerminalInput(null, { mode: 'local', sessionId: 's1' })
      expect(t.isInAlternateScreen()).toBe(false)
      t.handleSessionData('\x1b[?1049h')
      expect(t.isInAlternateScreen()).toBe(true)
      t.handleInput('jjjj')
      expect(t.lineBuffer.value).toBe('')
      t.handleSessionData('\x1b[?1049l')
      expect(t.isInAlternateScreen()).toBe(false)
    })
  })
})
