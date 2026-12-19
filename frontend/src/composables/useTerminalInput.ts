import { ref, computed } from 'vue'
import type { Terminal } from '@xterm/xterm'

export interface CursorPosition {
  x: number
  y: number
}

export interface UseTerminalInputOptions {
  mode: 'ssh' | 'sftp' | 'local'
  sessionId: string | null | undefined
  onResetSuppress?: () => void
  onLineResync?: () => void
  onEchoObserved?: () => void
}

export function useTerminalInput(terminal: Terminal | null, options: UseTerminalInputOptions) {
  // Char-array source of truth — mid-string inserts cost O(n) splice instead
  // of two string copies + concat per keystroke. lineBuffer mirrors as string.
  const lineChars = ref<string[]>([])
  const lineBuffer = computed<string>({
    get: () => lineChars.value.join(''),
    set: (val) => { lineChars.value = Array.from(val) }
  })
  const cursorIndex = ref(0)
  const currentToken = ref('')
  // The same text un-trimmed. The built-in completion engine needs the
  // trailing whitespace: "git " means "next word", while the trimmed "git"
  // is indistinguishable from a command name still being typed.
  const currentTokenRaw = ref('')
  const cursorPixelPos = ref<CursorPosition>({ x: 0, y: 0 })

  // sftp panels have no shell line to track. Local and WSL shells (Panel.vue
  // maps both to mode 'local') do, and they need handleSessionData just as much
  // as ssh: without it inAlternateScreen is never set, and suggestions would
  // pop up over a locally-run vim or k9s.
  const tracksShellInput = options.mode === 'ssh' || options.mode === 'local'

  let inAlternateScreen = false
  let isPasswordPrompt = false
  let cursorPosRAF: number | null = null

  // Password (echo-off) detection. A shell with echo on advances the terminal
  // cursor as it echoes each character; an echo-off prompt leaves the cursor
  // at the prompt. The echo is asynchronous — over SSH it can arrive after
  // several frames — so "the cursor has not moved yet" is not proof of
  // echo-off. Only a cursor still sitting at the line-start column after a
  // grace period counts.
  let lineStartCursorX: number | null = null
  let lineEchoObserved = false
  let passwordCheckTimer: ReturnType<typeof setTimeout> | null = null
  const PASSWORD_ECHO_GRACE_MS = 150
  const PASSWORD_PROMPT_RE = /(pass(word|wort)|passphrase|密码|密碼|口令|パスワード|비밀번호|пароль|contraseña|senha|mot de passe)[^:：]*[:：]\s*$/i

  // Set when Tab or Up/Down redraws the line through the shell (completion
  // echo or history recall). That echo never passes through handleInput, so
  // without a resync the local line model would stay at the pre-key text.
  // handleSessionData consumes the flag.
  let pendingLineResync = false
  let lineResyncTimer: ReturnType<typeof setTimeout> | null = null

  function stripAnsi(str: string): string {
    return str
      // OSC sequences: ESC ] ... BEL or ESC ] ... ESC \
      .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, '')
      // CSI sequences: ESC [ params final-byte
      .replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, '')
      // Single-char FE escapes: ESC @ to ESC _, ESC ` to ESC ~
      .replace(/\x1b[@-Z\-_]/g, '')
      // Character set designation: ESC ( B, ESC ) B, etc.
      .replace(/\x1b[()[\]{}][0-9A-Za-z]/g, '')
  }

  const MAX_COMMAND_LENGTH = 200
  const MAX_PROMPT_LENGTH = 160

  // Prompt symbols in the order shells/themes use them. `]` is deliberately
  // absent: log prefixes like "[nio-8080-exec-4]" would otherwise split a
  // log row into a fake prompt + command.
  const PROMPT_END = '[$#%>❯➜→»λ]'

  // True only for text that can plausibly be a prompt body. The old check
  // accepted any text as long as it contained one of the symbols, which
  // turned program output (stack traces, access logs, docker build rows)
  // into history entries whenever Enter was pressed on an empty prompt.
  function looksLikePrompt(prompt: string, symbol: string): boolean {
    const p = prompt.trim()
    if (!p || p.length > MAX_PROMPT_LENGTH) return false
    if (/[\x00-\x1f]/.test(p)) return false
    // Log / build output that happens to carry one of the symbols.
    if (/(?:^|\s)(?:GET|POST|PUT|DELETE|PATCH|HTTP\/\d|INFO|WARN|ERROR|DEBUG)\b/i.test(p)) return false
    if (/\.java:\d+|->|\b\d+ms\b|=>/.test(p)) return false
    if (/^[([{]/.test(p) && !/@/.test(p)) return false
    // user@host[:path], [user@host path], (venv) user@host:dir
    if (/[\w.-]+@[\w.-]+/.test(p)) return true
    // PowerShell / cmd prompts: PS C:\dir, C:\Users\EDY
    if (/^(?:PS\s+)?(?:[A-Za-z]:\\|\\\\)/.test(p)) return true
    // Powerline / starship glyphs: a short, log-free prefix ending in the
    // glyph ("~/src ❯", "host dir ❯").
    if ('❯➜→»λ'.includes(symbol)) {
      return /^[^\[\](){}|<>:;]*$/.test(p)
    }
    // Short host/user prompts: "bash-5.1$", "host:dir#", "root%".
    if (/^[\w.:~/-]+$/.test(p)) {
      // A percentage in output ("50% done") is not a prompt.
      if (symbol === '%' && /^\d+$/.test(p)) return false
      return true
    }
    return false
  }

  // Approximate terminal-cell width of one code point, used to convert a
  // screen column back into a character index in the line model.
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

  function displayCellWidth(text: string): number {
    let cells = 0
    for (const char of Array.from(text)) cells += charCellWidth(char)
    return cells
  }

  function cellOffsetToCharIndex(text: string, cells: number): number {
    if (cells <= 0) return 0
    let used = 0
    let index = 0
    for (const char of Array.from(text)) {
      const width = charCellWidth(char)
      if (used + width > cells) break
      used += width
      index += char.length
      if (used === cells) break
    }
    return index
  }

  // Splits one screen row into prompt + typed command, or null when the row
  // is not a prompt row. Returns { command: '' } for an idle prompt so the
  // caller stops there instead of scanning older output rows.
  function parsePromptRow(text: string): { command: string; prefixEnd: number } | null {
    const attached = text.match(new RegExp(`^(.+?)(${PROMPT_END})(?:\\s+|$)(.*)$`))
    if (attached && looksLikePrompt(attached[1], attached[2])) {
      return {
        command: attached[3].trim(),
        prefixEnd: text.length - attached[3].length,
      }
    }
    // Bare "$ cmd" / "% cmd" prompt (no user@host prefix). `#` is left out:
    // "# comment" is a shell comment, not a root prompt.
    const bare = text.match(/^([$%])(?:\s+|$)(.*)$/)
    if (bare) {
      return {
        command: bare[2].trim(),
        prefixEnd: text.length - bare[2].length,
      }
    }
    return null
  }

  // Reads the command from the input row under the cursor. Only the row that
  // starts with a real prompt (plus its wrapped continuation rows) is read —
  // never arbitrary rows above it, which belong to program output.
  //
  // cursorIndex comes from the real terminal cursor, not the command length:
  // zsh's prefix history recall (up-line-or-history) and mid-line edits leave
  // the cursor inside the line, with real command text after it.
  function getCurrentInputFromTerminal(): { command: string; cursorIndex: number } | null {
    if (!terminal) return null
    try {
      const buffer = (terminal as any).buffer?.active
      if (!buffer) return null
      const baseY = buffer.baseY ?? 0
      const relY = typeof buffer.cursorY === 'number' ? buffer.cursorY : buffer.y
      if (typeof relY !== 'number') return null
      const cursorRow = baseY + relY
      const cursorLine = buffer.getLine(cursorRow)
      if (!cursorLine) return null
      const cursorText = stripAnsi(cursorLine.translateToString().trim())
      if (!cursorText) return null

      // Walk up across wrapped continuation rows to the row holding the prompt.
      let top = cursorRow
      for (let step = 0; step < 50 && top > 0; step++) {
        const line = buffer.getLine(top)
        if (!line || typeof line.isWrapped !== 'function' || !line.isWrapped()) break
        top--
      }
      const topLine = buffer.getLine(top)
      if (!topLine) return null
      const topText = stripAnsi(topLine.translateToString().trim())
      const parsed = parsePromptRow(topText)
      if (!parsed) return null

      let full = parsed.command
      for (let y = top + 1; y <= cursorRow; y++) {
        const cont = buffer.getLine(y)
        if (!cont || typeof cont.isWrapped !== 'function' || !cont.isWrapped()) break
        full += stripAnsi(cont.translateToString().trim())
      }
      if (!full || full.includes('__AI_DONE_')) return null
      if (full.length > MAX_COMMAND_LENGTH) return null

      let cursorIndex = full.length
      const cursorX = typeof buffer.cursorX === 'number' ? buffer.cursorX : null
      if (cursorX !== null) {
        let cellsBeforeCursor: number
        if (top === cursorRow) {
          const promptCells = displayCellWidth(topText.slice(0, parsed.prefixEnd))
          cellsBeforeCursor = cursorX - promptCells
        } else {
          cellsBeforeCursor = displayCellWidth(parsed.command)
          for (let y = top + 1; y < cursorRow; y++) {
            const row = buffer.getLine(y)
            if (!row) break
            cellsBeforeCursor += displayCellWidth(stripAnsi(row.translateToString().trim()))
          }
          cellsBeforeCursor += cursorX
        }
        cellsBeforeCursor = Math.max(0, cellsBeforeCursor)
        cursorIndex = Math.max(0, Math.min(full.length, cellOffsetToCharIndex(full, cellsBeforeCursor)))
      }
      return { command: full, cursorIndex }
    } catch {
      // Ignore errors
    }
    return null
  }

  function updateToken() {
    const buf = lineChars.value
    const idx = cursorIndex.value
    let beforeCursor = ''
    for (let i = 0; i < idx && i < buf.length; i++) beforeCursor += buf[i]
    // Use the entire command before cursor for suggestion matching,
    // so "git status" matches history entries like "git status --short".
    currentToken.value = beforeCursor.trim()
    currentTokenRaw.value = beforeCursor
  }

  function readCursorX(): number | null {
    if (!terminal) return null
    try {
      const x = (terminal as any)._core?.buffer?.x
      return typeof x === 'number' ? x : null
    } catch {
      return null
    }
  }

  function readCursorRowText(): string {
    if (!terminal) return ''
    try {
      const active = (terminal as any).buffer?.active
      if (!active) return ''
      const baseY = active.baseY ?? 0
      const relY = typeof active.cursorY === 'number' ? active.cursorY : active.y
      if (typeof relY !== 'number') return ''
      return active.getLine?.(baseY + relY)?.translateToString?.(true) ?? ''
    } catch {
      return ''
    }
  }

  function clearPasswordCheck() {
    if (passwordCheckTimer !== null) {
      clearTimeout(passwordCheckTimer)
      passwordCheckTimer = null
    }
  }

  function resetPasswordState() {
    clearPasswordCheck()
    lineStartCursorX = null
    lineEchoObserved = false
    isPasswordPrompt = false
  }

  // First printable character of a line: remember where the prompt left the
  // cursor. Known password prompts are recognised from the prompt row right
  // away; any other echo-off prompt is caught by the cursor check below.
  function beginLineTracking() {
    clearPasswordCheck()
    lineEchoObserved = false
    isPasswordPrompt = false
    lineStartCursorX = readCursorX()
    if (PASSWORD_PROMPT_RE.test(readCursorRowText())) {
      isPasswordPrompt = true
      lineEchoObserved = true
    }
  }

  function observeCursorX(cursorX: number) {
    if (lineStartCursorX === null || lineEchoObserved) return
    if (cursorX !== lineStartCursorX) {
      // The shell echoed input and the cursor advanced: echo is on.
      lineEchoObserved = true
      clearPasswordCheck()
      isPasswordPrompt = false
      options.onEchoObserved?.()
    }
  }

  function schedulePasswordCheck() {
    if (passwordCheckTimer !== null || lineStartCursorX === null || lineEchoObserved) return
    passwordCheckTimer = setTimeout(() => {
      passwordCheckTimer = null
      if (lineStartCursorX === null || lineEchoObserved) return
      const x = readCursorX()
      if (x !== null && x === lineStartCursorX) {
        isPasswordPrompt = true
      }
    }, PASSWORD_ECHO_GRACE_MS)
  }

  let cursorMoveDispose: { dispose(): void } | null = null
  if (terminal && typeof (terminal as any).onCursorMove === 'function') {
    cursorMoveDispose = (terminal as any).onCursorMove(() => {
      const x = readCursorX()
      if (x !== null) observeCursorX(x)
    })
  }

  function updateCursorPosition() {
    if (!terminal) {
      cursorPixelPos.value = { x: 0, y: 0 }
      return
    }
    try {
      const core = (terminal as any)._core
      if (!core) return
      const buffer = core.buffer
      const renderer = core._renderService
      if (!buffer || !renderer) return
      const cursorX = buffer.x
      const cursorY = buffer.y
      const dims = renderer.dimensions
      if (dims && dims.css && dims.css.cell) {
        const cellWidth = dims.css.cell.width || 9
        const cellHeight = dims.css.cell.height || 17
        const x = cursorX * cellWidth
        const belowY = (cursorY + 1) * cellHeight
        cursorPixelPos.value = { x, y: belowY }
      }
      // Echo off (password mode): the local buffer grew but the terminal
      // cursor is still at the line-start column. The grace timer keeps a
      // lagging echo (fast typing over SSH) from being mistaken for it.
      observeCursorX(cursorX)
      if (lineChars.value.length > 0) schedulePasswordCheck()
    } catch {
      const el = terminal.element
      if (el) {
        const rect = el.getBoundingClientRect()
        cursorPixelPos.value = { x: 0, y: rect.height }
      }
    }
  }

  function isAtLineEnd(): boolean {
    return cursorIndex.value >= lineChars.value.length
  }

  function handleInput(data: string, submitted?: string[]) {
    if (!tracksShellInput) return
    if (inAlternateScreen) return
    let editedInChunk = false
    for (let i = 0; i < data.length; i++) {
      const char = data[i]
      const code = data.charCodeAt(i)
      if (char === '\r' || char === '\n') {
        // A multi-character chunk (paste) can carry several commands. Capture
        // each line before the buffer is cleared; single Enter is captured by
        // the caller via getSubmittedCommand so popups can still consume it.
        if (submitted && !isPasswordPrompt) {
          if (pendingLineResync && !editedInChunk) {
            const command = getSubmittedCommand()
            if (command) submitted.push(command)
          } else {
            const command = lineChars.value.join('').trim()
            if (command && command.length <= MAX_COMMAND_LENGTH && !command.includes('__AI_DONE_')) {
              submitted.push(command)
            }
          }
        }
        editedInChunk = false
        // History is recorded by the caller only when the keystroke is
        // actually written to the session (suggestion popups can consume
        // Enter, and alternate-screen apps must not record anything).
        if (isPasswordPrompt) {
          isPasswordPrompt = false
        }
        clearBuffer()
        // Reset suggestion suppress on new command
        if (options.onResetSuppress) {
          options.onResetSuppress()
        }
      } else if (code === 3) {
        // Ctrl+C aborts the current line; the shell draws a fresh prompt.
        // Drop the model so an aborted command is not read back on the next
        // Enter (nothing is recorded because nothing was submitted).
        isPasswordPrompt = false
        clearBuffer()
        if (options.onResetSuppress) {
          options.onResetSuppress()
        }
      } else if (code === 127 || char === '\b') {
        if (cursorIndex.value > 0) {
          lineChars.value.splice(cursorIndex.value - 1, 1)
          cursorIndex.value--
        }
      } else if (code === 1) {
        // Ctrl+A — beginning of line
        cursorIndex.value = 0
      } else if (code === 5) {
        // Ctrl+E — end of line
        cursorIndex.value = lineChars.value.length
      } else if (code === 11) {
        // Ctrl+K — delete from cursor to end of line
        lineChars.value.length = cursorIndex.value
      } else if (code === 23) {
        // Ctrl+W (also Ctrl+Backspace on Unix): mirror unix-word-rubout.
        // This is only the suggestion model; the remote shell edits itself.
        const end = Math.min(cursorIndex.value, lineChars.value.length)
        let start = end
        while (start > 0 && /\s/u.test(lineChars.value[start - 1])) start--
        while (start > 0 && !/\s/u.test(lineChars.value[start - 1])) start--
        lineChars.value.splice(start, end - start)
        cursorIndex.value = start
      } else if (code === 21) {
        // Ctrl+U — delete from beginning to cursor
        lineChars.value.splice(0, cursorIndex.value)
        cursorIndex.value = 0
      } else if (code === 27) {
        i++
        if (data[i] === '[') {
          i++
          let param = ''
          while (i < data.length && ((data[i] >= '0' && data[i] <= '9') || data[i] === ';')) {
            param += data[i]
            i++
          }
          const finalChar = data[i]
          if (finalChar === 'D') {
            // Left arrow
            if (cursorIndex.value > 0) cursorIndex.value--
          } else if (finalChar === 'C') {
            // Right arrow
            if (cursorIndex.value < lineChars.value.length) cursorIndex.value++
          } else if (finalChar === 'A' || finalChar === 'B') {
            // Up/Down recall from the shell's own history. The recalled text
            // never passes through handleInput; resync from the echo.
            noteLineResync()
          } else if (finalChar === 'H' && param === '') {
            // Home
            cursorIndex.value = 0
          } else if (finalChar === 'F' && param === '') {
            // End
            cursorIndex.value = lineChars.value.length
          } else if (finalChar === '~') {
            if (param === '1' || param === '7') {
              // Home (alternate)
              cursorIndex.value = 0
            } else if (param === '4' || param === '8') {
              // End (alternate)
              cursorIndex.value = lineChars.value.length
            } else if (param === '3') {
              // Delete
              if (cursorIndex.value < lineChars.value.length) {
                lineChars.value.splice(cursorIndex.value, 1)
              }
            }
          }
        }
      } else if (code >= 32) {
        // Support all printable characters including CJK
        if (lineChars.value.length === 0) beginLineTracking()
        lineChars.value.splice(cursorIndex.value, 0, char)
        cursorIndex.value++
        editedInChunk = true
      }
    }
    if (lineChars.value.length === 0) resetPasswordState()
    updateToken()
    // Coalesce cursor position update to next paint frame via rAF. The
    // suggestion popup only needs roughly correct placement, so per-keystroke
    // updates are wasteful under typing bursts — rAF naturally coalesces
    // multiple keystrokes within one frame into a single update.
    if (cursorPosRAF !== null) {
      cancelAnimationFrame(cursorPosRAF)
    }
    cursorPosRAF = requestAnimationFrame(() => {
      cursorPosRAF = null
      updateCursorPosition()
    })
  }

  // Re-read the input line from the terminal buffer after a shell completion
  // echo or history recall. getCurrentInputFromTerminal parses the input row
  // the same way the Enter fallback does; returning null keeps the current
  // estimate — no worse than before.
  function syncFromTerminal() {
    if (isPasswordPrompt) return
    const input = getCurrentInputFromTerminal()
    if (input === null) return
    lineChars.value = Array.from(input.command)
    cursorIndex.value = input.cursorIndex
    // The line now comes from the shell's own redraw, not from our keystrokes.
    resetPasswordState()
    updateToken()
  }

  // Arm a post-key resync once the shell's redraw echo has settled. The echo
  // may arrive split across several chunks and always after this point, so
  // each chunk re-arms a short timer; when it finally fires, xterm has
  // applied the writes and the buffer holds the redrawn line.
  // onLineResync lets the caller refresh the inline hint.
  function noteLineResync() {
    if (!tracksShellInput || inAlternateScreen) return
    pendingLineResync = true
    if (lineResyncTimer !== null) clearTimeout(lineResyncTimer)
  }

  // What the user is about to submit, captured before handleInput clears the
  // line model. Prefers the tracked input: it is exactly what gets sent.
  // After Tab or Up/Down the shell redraws the line without passing through
  // handleInput; until the deferred resync lands, lineChars still holds the
  // pre-key text, so the redrawn screen row wins during that window.
  // Falls back to the terminal row only when no keystrokes were tracked
  // (e.g. a recall still in flight), and then only for a real prompt row.
  function getSubmittedCommand(): string | null {
    if (!tracksShellInput || isPasswordPrompt) return null
    if (pendingLineResync) {
      const fromScreen = getCurrentInputFromTerminal()
      if (fromScreen?.command) return fromScreen.command
    }
    const typed = lineChars.value.join('')
    if (typed.length > 0) {
      const command = typed.trim()
      if (!command || command.length > MAX_COMMAND_LENGTH) return null
      return command
    }
    const command = getCurrentInputFromTerminal()?.command
    if (!command || command.includes('__AI_DONE_')) return null
    return command
  }

  function handleSessionData(data: string) {
    if (!tracksShellInput) return

    // Detect alternate screen buffer enter/exit (vim, k9s, less, etc.)
    if (data.includes('\x1b[?1049h') || data.includes('\x1b[?47h')) {
      inAlternateScreen = true
      pendingLineResync = false
      return
    }
    if (data.includes('\x1b[?1049l') || data.includes('\x1b[?47l')) {
      inAlternateScreen = false
    }

    if (pendingLineResync && !inAlternateScreen) {
      // Each arriving chunk re-arms the timer — completion echoes can arrive
      // split across several writes, and the buffer is only complete once the
      // stream has gone quiet.
      if (lineResyncTimer !== null) clearTimeout(lineResyncTimer)
      lineResyncTimer = setTimeout(() => {
        lineResyncTimer = null
        pendingLineResync = false
        syncFromTerminal()
        options.onLineResync?.()
      }, 50)
    }
  }

  function clearBuffer() {
    lineChars.value = []
    cursorIndex.value = 0
    currentToken.value = ''
    currentTokenRaw.value = ''
    pendingLineResync = false
    resetPasswordState()
    if (lineResyncTimer !== null) {
      clearTimeout(lineResyncTimer)
      lineResyncTimer = null
    }
  }

  function dispose() {
    resetPasswordState()
    cursorMoveDispose?.dispose()
    cursorMoveDispose = null
    if (cursorPosRAF !== null) {
      cancelAnimationFrame(cursorPosRAF)
      cursorPosRAF = null
    }
    if (lineResyncTimer !== null) {
      clearTimeout(lineResyncTimer)
      lineResyncTimer = null
    }
  }

  function isInAlternateScreen(): boolean {
    return inAlternateScreen
  }

  function isPasswordMode(): boolean {
    return isPasswordPrompt
  }

  return {
    lineBuffer,
    cursorIndex,
    currentToken,
    currentTokenRaw,
    cursorPixelPos,
    isAtLineEnd,
    handleInput,
    handleSessionData,
    noteLineResync,
    getSubmittedCommand,
    clearBuffer,
    isInAlternateScreen,
    isPasswordMode,
    dispose,
  }
}
