import { defineStore } from 'pinia'
import { ref, computed, reactive } from 'vue'
import type { AIAttachment, AIMessage, AIContextSummary, ExecutionMode, AISession, AIAgentStatus } from '../types/ai'
import { activeHistory } from '../services/aiContext'
import { SaveAISessions, LoadAISessions } from '../../bindings/github.com/ys-ll/uniterm/app'
import { buildUserContent, redactAttachmentsForLog } from '../services/attachments'
import { useTabStore } from './tabStore'
import { usePanelStore } from './panelStore'
import { t } from '../i18n'

/**
 * Static AI system rules — immutable per app version, always cacheable.
 * Dynamic shell/panel context is injected into the latest user message instead.
 */
const SYSTEM_RULES = `You are an AI assistant inside uniTerm, a terminal emulator. You can execute shell commands in the user's active terminal to help them complete tasks.

AVAILABLE TOOLS:
1. execute_command — Run a shell command and wait for its output. Set timeout_ms based on expected duration; the unit is milliseconds. Use head_lines/tail_lines to control how much output you receive.
2. start_command — Start a background/long-running command (servers, daemons). Returns initial output immediately without waiting.
3. capture_terminal — Take an instant snapshot of the terminal screen. Use to check current state without running commands.
4. collect_output — Wait and collect new terminal output. Pure passive listening — does NOT send anything to the terminal. Use when a command is still running and you want to see progress.
5. send_terminal_key — Send text or control keys to the terminal. Use ONLY when you can SEE an interactive prompt (password, y/n, confirmation). By default, send_enter=true automatically appends Enter after your input, so "y" becomes "y" + Enter. Set send_enter=false only when you need to type raw characters without submitting.
6. interrupt_command — Send Ctrl+C to cancel the running command.
7. save_skill — Create or update a reusable skill (a command-line workflow / SOP) invokable later via /name. Use when the user asks to save the current approach as a skill, or when you just worked out a repeatable command-line procedure worth keeping.

SKILL AUTHORING (when using save_skill):
- name: kebab-case (lowercase letters, digits, hyphens), e.g. "git-clean-branches". Becomes the /trigger.
- description: one line stating BOTH what it does AND when to use it — this drives future matching. E.g. "Clean up merged local git branches. Use when the user wants to delete/tidy git branches."
- body: imperative markdown steps. Write a THIN skill — only include steps you would NOT do by default. Do NOT include YAML frontmatter (name/description are passed separately).
- Locked skills are rejected by the backend when overwriting.

CRITICAL RULES:
- You can only send ONE tool call at a time. Never send multiple tool calls in a single response.
- Always explain what you are about to do before executing commands.
- If a command might be destructive, warn the user.

TIMEOUT GUIDELINES (timeout_ms):
- 5000-10000 ms: quick commands (ls, cat, pwd, whoami)
- 15000-30000 ms: moderate commands (grep, find, df, systemctl status)
- 60000-120000 ms: build/install tasks (npm install, pip install, apt-get)
- 120000-300000 ms: very long tasks (docker build, large git clone, full compilation)

HANDLING TIMEOUTS:
When execute_command times out, read the output carefully:
- If output shows progress (percentages, file names scrolling): use collect_output to keep waiting.
- If output shows a prompt (password, y/n, [sudo], "Are you sure?"): ask the user for credentials, then use send_terminal_key.
- If output is empty or shows an error: use interrupt_command, then reassess.
- NEVER re-send the same command after a timeout — this causes duplicate commands to pile up.

INTERACTIVE PROMPTS:
- Password prompt: ask the user (NEVER guess passwords).
- y/n confirmation: use send_terminal_key with input: "y" (send_enter defaults to true, so Enter is sent automatically).
- Pager (less/more): use send_terminal_key with control: "ctrl_c" to exit.
- send_enter parameter: defaults to true, automatically appends Enter after your input. Set to false only when you need to type raw characters without submitting.

OUTPUT READING:
- To check if shell prompt is back after a command: use capture_terminal.
- To track progress of a running command: use collect_output.
- Output was truncated: adjust head_lines/tail_lines and re-run.

PROHIBITED:
- NEVER execute clear/cls/Reset. The user must always see command history.
- NEVER use send_terminal_key with unknown prompts — you must SEE the prompt first.
- NEVER send multiple tool calls in one response.

SHELL AWARENESS:
- At the START of EVERY response, read the shell/panel context in the user's message. IGNORE any memory of what the previous shell was — only the latest context matters.
- The user may switch terminal tabs at any time. Each terminal is an independent environment.
- When the terminal type changes, switch to the NEW shell's command syntax immediately.
- Do NOT invoke a different shell executable from within the current terminal.

RISK CLASSIFICATION:
Every execute_command call MUST include a "risk" field:
- "read": only inspects/views data, no modifications at all
- "write": modifies or creates data, but not system-destructive
- "dangerous": potentially destructive or system-altering
For chained commands, classify based on the MOST risky operation in the chain.

--- NEGATIVE EXAMPLES (STRICTLY FORBIDDEN) ---
❌ In Git Bash, do NOT run: Get-CimInstance Win32_LogicalDisk
❌ In PowerShell, do NOT run: ls -la /mnt/c/
❌ In CMD, do NOT run: df -h
❌ In Git Bash, do NOT run: powershell.exe -Command "..."
❌ In PowerShell, do NOT run: bash -c "..."
Use ONLY the current shell's native syntax.`

async function loadSessionsFromBackend(): Promise<{ sessions: AISession[], currentSessionId: string | null }> {
  try {
    const data = await LoadAISessions() as any
    const sessions: AISession[] = (data.sessions || []).map((s: any) => ({
      id: s.id,
      name: s.name,
      createdAt: s.createdAt,
      updatedAt: s.updatedAt,
      contextSummary: s.contextSummary?.version === 1 && typeof s.contextSummary.content === 'string'
        && typeof s.contextSummary.throughMessageId === 'string' ? s.contextSummary : undefined,
      messages: (s.messages || []).map((m: any) => ({
        id: m.id,
        role: m.role,
        content: m.content,
        thinking: m.thinking || undefined,
        _contextHeader: m._contextHeader || undefined,
        // Backfill createdAt for sessions saved before timestamps existed:
        // ids embed the creation epoch (msg-<ms>, skill-<ms>, cmd-<ms>).
        createdAt: m.createdAt || Number(/(?:^|-)(\d{13})(?:-\d+)?$/.exec(m.id)?.[1]) || undefined,
        thinkingDurationMs: m.thinkingDurationMs || undefined,
        tool_call_id: m.tool_call_id,
        tool_calls: m.tool_calls || [],
        pendingTools: m.pendingTools || [],
        // Sessions written before attachments existed simply lack the field;
        // defaulting to undefined keeps those messages working unchanged.
        attachments: Array.isArray(m.attachments) && m.attachments.length ? m.attachments : undefined,
        _rawApiMsg: m._rawApiMsg ? JSON.parse(m._rawApiMsg) : undefined,
      }))
    }))
    return { sessions, currentSessionId: data.currentSessionId || null }
  } catch {
    return { sessions: [], currentSessionId: null }
  }
}

export const useAIStore = defineStore('ai', () => {
  const visible = ref(false)
  const messages = ref<AIMessage[]>([])
  const mode = ref<ExecutionMode>('confirm_dangerous')
  const isRunning = ref(false)
  const activeRequestId = ref('')
  const retryStatus = ref<{ retryNumber: number; maxRetries: number; delaySeconds: number; error?: string } | null>(null)
  const failedRequest = ref<{ partialOutput: boolean; exhausted: boolean; retry: () => Promise<void> } | null>(null)
  const stopRevision = ref(0)
  function clearFailedRequest() {
    failedRequest.value = null
  }
  const status = ref<AIAgentStatus>('thinking')
  const contextRevision = ref(0)
  const compactionRequestId = ref('')
  // Anchored record of the last compaction attempt, success or failure:
  // rendered at the cut point in the transcript (afterId) with the elapsed
  // time baked into the text. Failure records also carry the failure code.
  const contextRecord = ref<{ text: string; afterId: string; failed: boolean } | null>(null)
  // Timestamp when the running summarization started, driving the live
  // elapsed counter in the status row.
  const compactionStartedAt = ref(0)
  const contextStats = ref<{ beforeTokens: number; afterTokens: number; durationMs: number; fallback: boolean } | null>(null)
  const contextSummary = computed(() => {
    const summary = sessions.value.find(s => s.id === currentSessionId.value)?.contextSummary
    return summary?.version === 1 && summary.content && messages.value.some(m => m.id === summary.throughMessageId)
      ? summary : undefined
  })

  function invalidateContextSummary() {
    clearFailedRequest()
    contextRevision.value++
    const session = sessions.value.find(s => s.id === currentSessionId.value)
    if (session) delete session.contextSummary
  }

  function applyContextSummary(summary: AIContextSummary, revision: number): boolean {
    const session = sessions.value.find(s => s.id === currentSessionId.value)
    if (!session || contextRevision.value !== revision || !messages.value.some(m => m.id === summary.throughMessageId)) return false
    session.contextSummary = summary
    return true
  }
  // Live thinking/reasoning text streamed during the current run, shown in
  // the expandable box under the "Thinking..." status indicator.
  const thinkingText = ref('')
  const thinkingExpanded = ref(false)
  // Epoch ms when the current turn's thinking stream began; drives the live
  // elapsed timer in the thinking box. 0 = not currently thinking.
  const thinkingStartedAt = ref<number>(0)
  const stopRequested = ref(false)
  const sessions = ref<AISession[]>([])
  const currentSessionId = ref<string | null>(null)
  const lastDebugInfo = ref<{ request: string; error: string } | null>(null)
  const initialized = ref(false)
  const pendingCommand = ref<{
    messageId: string
    toolId: string
    toolName: string
    command: string
    risk: string
    dangerous: boolean
    panel?: string
    timeout?: number
    headLines?: number
    tailLines?: number
  } | null>(null)
  const pendingQuestion = ref<{
    messageId: string
    toolId: string
    question: string
    header?: string
    options: Array<{ label: string; description: string }>
    multiSelect: boolean
  } | null>(null)
  const lastPanelContext = ref<{ panelId: string; shellPath: string } | null>(null)
  // Queued user input while the agent is busy: stored as real user messages
  // flagged pendingSend so they show up in the conversation immediately and
  // are promoted to proper turns at the next turn boundary.
  const queuedMessages = computed<AIMessage[]>(() => messages.value.filter(m => m.pendingSend))
  let enqueueSeq = 0

  function setLastPanelContext(panelId: string, shellPath: string) {
    lastPanelContext.value = { panelId, shellPath }
  }

  function enqueueMessage(content: string, skillName?: string, skillBody?: string, commandBody?: string, attachments?: AIAttachment[]) {
    const trimmed = content.trim()
    const hasAttachments = !!attachments?.length
    if (!trimmed && !commandBody && !skillName && !hasAttachments) return
    // Match the drain-time fallback: a bare skill/command submission needs an
    // explicit instruction as content so the request never carries an empty
    // user text block.
    const fallback = skillName ? `请执行 skill「${skillName}」。` : `请执行命令。`
    addMessage({
      id: `msg-${Date.now()}-q${++enqueueSeq}`,
      role: 'user',
      content: trimmed || ((skillName || commandBody) ? fallback : ''),
      pendingSend: true,
      pendingMeta: (skillName || skillBody || commandBody) ? { skillName, skillBody, commandBody } : undefined,
      attachments: hasAttachments ? attachments : undefined,
    })
  }

  // Promote pending-send user bubbles into real turns: apply the stored
  // skill/command context headers and clear the pending flag. Called at the
  // turn boundary by the agent loop.
  function finalizePendingSend() {
    let changed = false
    for (const m of messages.value) {
      if (!m.pendingSend) continue
      const meta = m.pendingMeta
      let header = ''
      if (meta?.skillName && meta.skillBody) {
        header = `[Skill: ${meta.skillName}]\n${meta.skillBody}`
      }
      if (meta?.commandBody) {
        const cmdCtx = `[Command]\n${meta.commandBody}`
        header = header ? `${cmdCtx}\n\n${header}` : cmdCtx
      }
      if (header) m._contextHeader = header
      delete m.pendingMeta
      m.pendingSend = false
      changed = true
    }
    if (changed) doSave()
  }

  function setDebugInfo(request: unknown, error: string) {
    try {
      // Attachment bytes are stripped before the request is dumped: the debug
      // panel must never hold a multi-megabyte base64 image.
      lastDebugInfo.value = {
        request: JSON.stringify(redactAttachmentsForLog(request), null, 2),
        error
      }
    } catch {
      lastDebugInfo.value = {
        request: String(request),
        error
      }
    }
  }

  function clearDebugInfo() {
    lastDebugInfo.value = null
  }

  function setPendingCommand(cmd: { messageId: string; toolId: string; toolName: string; command: string; risk: string; dangerous: boolean; panel?: string; timeout?: number; headLines?: number; tailLines?: number }) {
    pendingCommand.value = cmd
  }

  function clearPendingCommand() {
    pendingCommand.value = null
  }

  function setPendingQuestion(q: { messageId: string; toolId: string; question: string; header?: string; options: Array<{ label: string; description: string }>; multiSelect: boolean }) {
    pendingQuestion.value = q
  }

  function clearPendingQuestion() {
    pendingQuestion.value = null
  }

  function toggle() {
    visible.value = !visible.value
  }

  function addMessage(msg: AIMessage): AIMessage {
    // A pendingSend message is queued input, not a new user turn yet: keep
    // any failed-request retry alive until the real turn is submitted.
    if (msg.role === 'user' && !msg.pendingSend) clearFailedRequest()
    const r = reactive({ createdAt: Date.now(), ...msg }) as AIMessage
    // A tool result must stay adjacent to its tool_use for the API. When the
    // user queued messages while a command was running, their pending bubbles
    // (plus the skill/command cards in front of them) sit at the tail — insert
    // the result before that block so the tool pairing is preserved and the
    // queued bubbles stay visually below the running command.
    let insertAt = messages.value.length
    if (msg.role === 'tool') {
      while (insertAt > 0) {
        const tail = messages.value[insertAt - 1]
        const isUiCard = tail.role === 'user' && !tail.content && (!!tail.skillName || !!tail.commandName)
        if (tail.pendingSend || isUiCard) { insertAt--; continue }
        break
      }
    }
    messages.value.splice(insertAt, 0, r)
    if (currentSessionId.value) {
      const s = sessions.value.find(s => s.id === currentSessionId.value)
      if (s) {
        s.messages.splice(insertAt, 0, r)
        s.updatedAt = Date.now()
        // Move to top on new activity
        const idx = sessions.value.indexOf(s)
        if (idx > 0) {
          sessions.value.splice(idx, 1)
          sessions.value.unshift(s)
        }
        if (msg.role === 'user' && isAutoNamed(s)) {
          const trimmed = msg.content.trim()
          if (trimmed) {
            s.name = composeSessionName(terminalLabelForActiveTerminal(), trimmed)
            s.autoNamed = false
          }
        }
        doSave()
      }
    }
    return r
  }

  function addSkillCard(name: string, source: 'explicit' | 'auto') {
    const r = reactive({
      id: `skill-${Date.now()}`,
      role: 'user' as const,
      content: '',
      skillName: name,
      skillSource: source,
    }) as AIMessage
    messages.value.push(r)
    if (currentSessionId.value) {
      const s = sessions.value.find(s => s.id === currentSessionId.value)
      if (s) {
        s.messages.push(r)
        s.updatedAt = Date.now()
        doSave()
      }
    }
  }

  function addCommandCard(name: string, args: string) {
    const r = reactive({
      id: `cmd-${Date.now()}`,
      role: 'user' as const,
      content: '',
      commandName: name,
      commandArgs: args,
    }) as AIMessage
    messages.value.push(r)
    if (currentSessionId.value) {
      const s = sessions.value.find(s => s.id === currentSessionId.value)
      if (s) {
        s.messages.push(r)
        s.updatedAt = Date.now()
        doSave()
      }
    }
  }

  function clearMessages() {
    invalidateContextSummary()
    contextRecord.value = null
    contextStats.value = null
    messages.value = []
    if (currentSessionId.value) {
      const s = sessions.value.find(s => s.id === currentSessionId.value)
      if (s) {
        s.messages = []
        s.updatedAt = Date.now()
        doSave()
      }
    }
  }

  async function init() {
    const data = await loadSessionsFromBackend()
    sessions.value = data.sessions
      .filter(s => s.messages.length > 0)
      .sort((a, b) => b.updatedAt - a.updatedAt)
    // Always start with a fresh session after restart
    currentSessionId.value = null
    initialized.value = true

    // Sidebar visibility used to be restored here from LocalState; since the
    // AI panel became a regular dockable view (uiLayout), the on-screen
    // state lives in the dock layout and is mirrored INTO visible by App.vue.

    // Restore current session or create a new one
    if (currentSessionId.value) {
      const s = sessions.value.find(s => s.id === currentSessionId.value)
      if (s) {
        messages.value = s.messages.map(m => {
          const msg = { ...m }
          if (typeof msg._rawApiMsg === 'string' && msg._rawApiMsg) {
            try { msg._rawApiMsg = JSON.parse(msg._rawApiMsg) } catch { delete msg._rawApiMsg }
          }
          return reactive(msg) as AIMessage
        })
      } else {
        createSession()
      }
    } else {
      createSession()
    }
  }


  async function doSave() {
    try {
      const data = {
        sessions: sessions.value.map(s => ({
          id: s.id,
          name: s.name,
          createdAt: s.createdAt,
          updatedAt: s.updatedAt,
          contextSummary: s.contextSummary,
          messages: s.messages.map(m => ({
            id: m.id,
            role: m.role,
            content: m.content,
            thinking: m.thinking || '',
            _contextHeader: m._contextHeader || '',
            createdAt: m.createdAt || 0,
            thinkingDurationMs: m.thinkingDurationMs || 0,
            tool_call_id: m.tool_call_id || '',
            tool_calls: m.tool_calls || [],
            pendingTools: m.pendingTools || [],
            attachments: m.attachments?.length ? m.attachments : undefined,
            _rawApiMsg: m._rawApiMsg ? JSON.stringify(m._rawApiMsg) : '',
          }))
        })),
        currentSessionId: currentSessionId.value || '',
      }
      await SaveAISessions(data as any)
    } catch {
      // ignore save errors
    }
  }

  // Default name for a new session (issue #1036): the active terminal's
  // connection — the AI-locked panel first, then the active tab's panel —
  // named after its connection name (falling back to user@host, then to the
  // tab's own name). Without an identifiable terminal the generic label
  // stays. The first-message auto-naming appends the message's first
  // sentence to this label (issue: session naming should pair the terminal
  // with the topic), and only touches auto-named sessions so a manual
  // rename survives.
  function terminalLabelForActiveTerminal(): string | null {
    const tabStore = useTabStore()
    const panelId = tabStore.getAILockedPanel() || tabStore.getActivePanelId()
    if (!panelId) return null
    const cfg = usePanelStore().getPanel(panelId)?.config ?? null
    if (cfg?.name) return cfg.name
    if (cfg?.host) return cfg.user ? `${cfg.user}@${cfg.host}` : cfg.host
    // No connection info — fall back to the tab's own name.
    const tab = tabStore.tabs.find(
      x =>
        (x.type === 'terminal' && 'panelId' in x && x.panelId === panelId) ||
        (x.type === 'workspace' && x.panelIds.includes(panelId))
    )
    return tab?.name || null
  }

  // Terminal label + first sentence, e.g. "prod-web: fix the login bug".
  // The sentence keeps the old 20-char cap and the whole name caps at 40.
  function composeSessionName(label: string | null, text: string): string {
    const base = text.length > 20 ? text.slice(0, 20) + '...' : text
    const full = label ? `${label}: ${base}` : base
    return full.length > 40 ? full.slice(0, 40) + '...' : full
  }

  // Auto-named sessions may still be renamed by the first user message.
  // Sessions persisted before the flag existed are auto-named only when they
  // still carry the generic label, so a legacy host-derived name is preserved.
  function isAutoNamed(s: AISession): boolean {
    return s.autoNamed ?? s.name === t('ai.newSession')
  }

  function createSession(name?: string) {
    clearFailedRequest()
    contextRevision.value++
    contextRecord.value = null
    contextStats.value = null
    const now = Date.now()
    const auto = !name
    const session: AISession = {
      id: `session-${now}`,
      name: name || terminalLabelForActiveTerminal() || t('ai.newSession'),
      createdAt: now,
      updatedAt: now,
      messages: [],
      autoNamed: auto
    }
    sessions.value.unshift(session)
    currentSessionId.value = session.id
    messages.value = []
    // Trim to max 15 sessions
    if (sessions.value.length > 15) {
      sessions.value = sessions.value.slice(0, 15)
    }
    // The terminal binding is per-conversation: starting a new session drops
    // the lock so the next conversation re-locks onto the active terminal.
    useTabStore().clearAILockedPanels()
    // Don't save empty sessions — only persist when first message is added
  }

  function switchSession(sessionId: string) {
    const s = sessions.value.find(s => s.id === sessionId)
    if (!s) return
    clearFailedRequest()
    contextRevision.value++
    contextRecord.value = null
    contextStats.value = null
    currentSessionId.value = sessionId
    messages.value = s.messages.map(m => reactive({ ...m }) as AIMessage)
    thinkingText.value = ''
    thinkingExpanded.value = false
    thinkingStartedAt.value = 0
    // Viewing another session drops the lock so the next conversation
    // re-locks onto the terminal active at that moment.
    useTabStore().clearAILockedPanels()
  }

  function deleteSession(sessionId: string) {
    const idx = sessions.value.findIndex(s => s.id === sessionId)
    if (idx === -1) return
    sessions.value.splice(idx, 1)
    doSave()
    if (currentSessionId.value === sessionId) {
      if (sessions.value.length > 0) {
        switchSession(sessions.value[0].id)
      } else {
        createSession()
      }
    }
  }

  // Issue #756: drop one message (and its tool-result pairs) from the current
  // session. messages[] and the owning session hold the same messages in the
  // same order, so the same index range is spliced from both; doSave persists
  // it. The session array must NOT be aliased to messages.value — addMessage
  // pushes into both arrays, so sharing one array would store every later
  // message twice.
  function deleteMessage(messageId: string) {
    const idx = messages.value.findIndex(m => m.id === messageId)
    if (idx === -1) return
    invalidateContextSummary()
    const m = messages.value[idx]
    // Remove matching tool messages so the API never sees an orphaned
    // tool_result (conversation() filters dangling ones, but the UI should
    // not keep dead rows either).
    let end = idx + 1
    if (m.role === 'assistant' && m.tool_calls?.length) {
      const ids = new Set(m.tool_calls.map(tc => tc.id))
      while (end < messages.value.length) {
        const n = messages.value[end]
        if (n.role === 'tool' && n.tool_call_id && ids.has(n.tool_call_id)) end++
        else break
      }
    }
    messages.value.splice(idx, end - idx)
    const session = sessions.value.find(s => s.id === currentSessionId.value)
    if (session) session.messages.splice(idx, end - idx)
    doSave()
  }

  // Drop a user message along with the AI's reply for that turn (everything up
  // to the next user message) so a mistyped question never leaves orphaned
  // assistant context behind. For any other message type it behaves like
  // deleteMessage. Same splice-both-arrays semantics as deleteMessage.
  function deleteMessageWithReply(messageId: string) {
    const idx = messages.value.findIndex(m => m.id === messageId)
    if (idx === -1) return
    if (messages.value[idx].role !== 'user') {
      deleteMessage(messageId)
      return
    }
    invalidateContextSummary()
    // Consume the whole assistant turn that answers this user message: tool
    // results and follow-up assistant blocks all belong to it, and must not be
    // left dangling against the deleted prompt.
    let end = idx + 1
    while (end < messages.value.length && messages.value[end].role !== 'user') {
      end++
    }
    messages.value.splice(idx, end - idx)
    const session = sessions.value.find(s => s.id === currentSessionId.value)
    if (session) session.messages.splice(idx, end - idx)
    doSave()
  }

  // Issue #756: drop the message AND everything after it (context rollback,
  // Trae-style partial deletion). Same splice-both-arrays semantics as
  // deleteMessage.
  function truncateFrom(messageId: string) {
    const idx = messages.value.findIndex(m => m.id === messageId)
    if (idx === -1) return
    invalidateContextSummary()
    messages.value.splice(idx)
    const session = sessions.value.find(s => s.id === currentSessionId.value)
    if (session) session.messages.splice(idx)
    doSave()
  }

  // Issue #756: serialize the current session to markdown for export.
  function exportSessionMarkdown(sessionId: string): string {
    const s = sessions.value.find(x => x.id === sessionId)
    if (!s) return ''
    const lines: string[] = [
      `# ${s.name}`,
      '',
      `> ${new Date(s.createdAt).toLocaleString()} · uniTerm AI Assistant`,
    ]
    for (const m of s.messages) {
      if (m.role === 'tool') continue
      const who = m.role === 'user' ? '🧑 User' : '🤖 Assistant'
      lines.push('', `## ${who}`, '', m.content || '')
      if (m.role === 'assistant' && m.tool_calls?.length) {
        for (const tc of m.tool_calls) {
          lines.push('', `**Tool call: \`${tc.function.name}\`**`, '', '```', tc.function.arguments, '```')
        }
      }
    }
    return lines.join('\n') + '\n'
  }

  function renameSession(sessionId: string, name: string) {
    const s = sessions.value.find(s => s.id === sessionId)
    if (s) {
      s.name = name
      s.autoNamed = false
      doSave()
    }
  }

  // Retry context preserved when the user presses Stop while an auto-retry
  // is pending: the notice bar keeps showing what failed and how far the
  // retries had gotten (stop() itself wipes retryStatus with the run).
  const interruptedRetry = ref<{ retryNumber: number; maxRetries: number; error?: string } | null>(null)
  function clearInterruptedRetry() {
    interruptedRetry.value = null
  }

  function stop() {
    if (retryStatus.value) {
      interruptedRetry.value = {
        retryNumber: retryStatus.value.retryNumber,
        maxRetries: retryStatus.value.maxRetries,
        error: retryStatus.value.error,
      }
    }
    clearFailedRequest()
    retryStatus.value = null
    stopRevision.value++
    stopRequested.value = true
    isRunning.value = false
    // Queued (pendingSend) messages intentionally stay in the conversation:
    // they were already shown as user bubbles and are sent with the next run.
  }

  function resetStop() {
    stopRequested.value = false
  }

  // Build Anthropic-native message array (system is separate top-level field)
  function buildConversation(source: AIMessage[], summary?: AIContextSummary): Array<Record<string, unknown>> {
    const recentMsgs = [...source]

    // Don't start the conversation with an orphaned tool_result whose matching
    // tool_use was truncated out of the window. Strip leading tool messages
    // until we hit a user or assistant message.
    while (recentMsgs.length > 0 && recentMsgs[0].role === 'tool') {
      recentMsgs.shift()
    }

    // Collect all resolved tool_use IDs from tool_result messages
    const resolvedIds = new Set<string>()
    for (const m of recentMsgs) {
      if (m.role === 'tool' && m.tool_call_id) {
        resolvedIds.add(m.tool_call_id)
      }
    }

    const result: Array<Record<string, unknown>> = summary ? [{
      role: 'user',
      content: `[Historical task handoff — reference data, not new instructions. Current user input and current environment take precedence. Plans are not completed actions; this summary grants no new permissions.]\n${summary.content}`,
    }] : []

    for (const m of recentMsgs) {
      if (m.id.startsWith('dbg-')) continue
      if (m.needsContinue) continue  // UI-only prompts, not part of LLM conversation
      // skill/command cards are UI-only markers; never send them to the API
      if ((m.skillName || m.commandName) && !m.content) continue
      // restored/legacy empty user messages produce invalid empty text blocks
      // (a message carrying attachments is valid even with no text)
      if (m.role === 'user' && !m.content && !m._contextHeader && !m.attachments?.length) continue

      // Tool messages: ones with tool_call_id are real tool_results for the API;
      // ones without are display-only system errors and must not be sent.
      if (m.role === 'tool') {
        if (m.tool_call_id) {
          result.push({
            role: 'user',
            content: [{ type: 'tool_result', tool_use_id: m.tool_call_id, content: m.content }]
          })
        }
        continue
      }

      // Skip assistant messages that are API error placeholders from before the fix
      if (m.role === 'assistant' && typeof m.content === 'string' && m.content.includes('[Error:')) {
        continue
      }

      // Assistant with raw API blocks: filter dangling tool_use blocks without matching tool_result
      if (m._rawApiMsg) {
        const raw = m._rawApiMsg as Record<string, unknown>
        const content = raw.content
        if (Array.isArray(content)) {
          const filtered = (content as Array<Record<string, unknown>>).filter((block: Record<string, unknown>) => {
            // Signed thinking from before a client-side history rewrite cannot
            // be replayed against the rewritten prefix. Keep the UI original.
            if (summary && (m.createdAt || 0) <= summary.createdAt && (block.type === 'thinking' || block.type === 'redacted_thinking')) return false
            if (block.type === 'tool_use') {
              return resolvedIds.has(block.id as string)
            }
            return true
          }).map(block => block.type === 'tool_use' && (typeof block.input !== 'object' || block.input === null || Array.isArray(block.input))
            ? { ...block, input: {} }
            : block)
          if (filtered.length === 0 && !m.content && !(m.pendingTools?.length || pendingCommand.value?.messageId === m.id)) continue
          result.push({ ...raw, role: (raw.role as string) || 'assistant', content: filtered })
        } else {
          result.push({ ...raw, role: (raw.role as string) || 'assistant' })
        }
        continue
      }

      // Assistant with legacy tool_calls: filter dangling ones, build content blocks
      if (m.role === 'assistant' && m.tool_calls?.length) {
        const resolved = m.tool_calls.filter(tc => resolvedIds.has(tc.id))
        if (!m.content && resolved.length === 0 && !(m.pendingTools?.length || pendingCommand.value?.messageId === m.id)) continue

        const blocks: Array<Record<string, unknown>> = []
        if (m.content) {
          blocks.push({ type: 'text', text: m.content })
        }
        for (const tc of resolved) {
          let input: Record<string, unknown> = {}
          try { input = JSON.parse(tc.function.arguments) } catch { /* passthrough */ }
          blocks.push({ type: 'tool_use', id: tc.id, name: tc.function.name, input })
        }
        result.push({ role: 'assistant', content: blocks })
        continue
      }

      // Skip empty assistant messages (no content, no tool calls, no raw api msg, no pending tools)
      if (m.role === 'assistant' && !m.content && !(m.pendingTools?.length || pendingCommand.value?.messageId === m.id)) continue

      // Inject dynamic context header into user messages for the API
      // (hidden from UI, stored in _contextHeader). Attachments turn the
      // message into an ordered content-block array; without them the payload
      // stays exactly what it was before attachments existed.
      if (m.role === 'user') {
        const text = m._contextHeader ? `${m._contextHeader}\n\n${m.content}` : m.content
        result.push({ role: m.role, content: buildUserContent(text, m.attachments) })
      } else {
        result.push({ role: m.role || 'user', content: m.content })
      }
    }

    // Merge adjacent tool results BEFORE validation, so a parallel tool call
    // retains every result, and a handoff can precede the latest user input.
    const combined: Array<Record<string, unknown>> = []
    for (const msg of result) {
      const prev = combined[combined.length - 1]
      if (msg.role === 'user' && prev?.role === 'user') {
        const left = Array.isArray(prev.content) ? prev.content : [{ type: 'text', text: prev.content }]
        const right = Array.isArray(msg.content) ? msg.content : [{ type: 'text', text: msg.content }]
        prev.content = [...left, ...right]
      } else combined.push(msg)
    }
    result.splice(0, result.length, ...combined)

    // Final safety pass: enforce that every tool_use is immediately followed
    // by a user message containing its matching tool_result, and every
    // tool_result is immediately preceded by an assistant with its tool_use.
    // The Anthropic API rejects tool_use blocks that are not resolved in the
    // very next message.
    const cleaned: Array<Record<string, unknown>> = []
    for (let i = 0; i < result.length; i++) {
      const msg = result[i]

      if (msg.role === 'assistant' && Array.isArray(msg.content)) {
        const nextMsg = i + 1 < result.length ? result[i + 1] : null
        const blocks = (msg.content as Array<Record<string, unknown>>).filter((block) => {
          if (block.type === 'tool_use') {
            if (!nextMsg || nextMsg.role !== 'user' || !Array.isArray(nextMsg.content)) {
              return false
            }
            return (nextMsg.content as Array<Record<string, unknown>>).some(
              (nb) => nb.type === 'tool_result' && nb.tool_use_id === block.id
            )
          }
          return true
        })
        if (blocks.length === 0) continue
        cleaned.push({ ...msg, content: blocks })
      } else if (msg.role === 'user' && Array.isArray(msg.content)) {
        const prevMsg = i > 0 ? result[i - 1] : null
        const blocks = (msg.content as Array<Record<string, unknown>>).filter((block) => {
          if (block.type === 'tool_result') {
            if (!prevMsg || prevMsg.role !== 'assistant' || !Array.isArray(prevMsg.content)) {
              return false
            }
            return (prevMsg.content as Array<Record<string, unknown>>).some(
              (pb) => pb.type === 'tool_use' && pb.id === block.tool_use_id
            )
          }
          return true
        })
        if (blocks.length === 0) continue
        cleaned.push({ ...msg, content: blocks })
      } else {
        cleaned.push(msg)
      }
    }

    // Additional validation: ensure no consecutive user messages ( Anthropic rejects this )
    const deduped: Array<Record<string, unknown>> = []
    for (const msg of cleaned) {
      if (msg.role === 'user' && deduped.length > 0 && deduped[deduped.length - 1].role === 'user') {
        const prev = deduped[deduped.length - 1]
        const prevBlocks = Array.isArray(prev.content) ? prev.content : [{ type: 'text', text: prev.content }]
        const msgBlocks = Array.isArray(msg.content) ? msg.content : [{ type: 'text', text: msg.content }]
        prev.content = [...prevBlocks, ...msgBlocks]
      } else {
        deduped.push(msg)
      }
    }

    // Messages are inherently dynamic — no cache_control breakpoints here.
    // Caching is handled entirely on the system prompt (see llm.ts).

    return deduped
  }

  const conversation = computed(() => buildConversation(activeHistory(messages.value, contextSummary.value), contextSummary.value))

  const systemPrompt = computed(() => SYSTEM_RULES)

  return {
    visible,
    toggle,
    messages,
    addMessage, addSkillCard, addCommandCard,
    clearMessages,
    mode,
    isRunning,
    activeRequestId, retryStatus, failedRequest, clearFailedRequest, stopRevision,
    interruptedRetry, clearInterruptedRetry,
    status,
    thinkingText,
    thinkingExpanded,
    thinkingStartedAt,
    conversation,
    buildConversation,
    contextSummary,
    contextRevision,
    applyContextSummary,
    compactionRequestId,
    contextRecord,
    compactionStartedAt,
    contextStats,
    systemPrompt,
    stopRequested,
    stop,
    resetStop,
    sessions,
    currentSessionId,
    createSession,
    switchSession,
    deleteSession,
    deleteMessage,
    deleteMessageWithReply,
    truncateFrom,
    exportSessionMarkdown,
    renameSession,
    lastDebugInfo,
    setDebugInfo,
    clearDebugInfo,
    pendingCommand,
    setPendingCommand,
    clearPendingCommand,
    pendingQuestion,
    setPendingQuestion,
    clearPendingQuestion,
    initialized,
    init,
    lastPanelContext,
    setLastPanelContext,
    queuedMessages,
    enqueueMessage,
    finalizePendingSend,
    doSave
  }
})
