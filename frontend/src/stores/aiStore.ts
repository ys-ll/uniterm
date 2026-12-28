import { coalesceSaves } from './coalesceSaves'
import { defineStore } from 'pinia'
import { ref, computed, reactive } from 'vue'
import type { AIAttachment, AIMessage, AIContextSummary, AISessionUsageSummary, AITokenUsage, ExecutionMode, AISession, AISessionStatus, AIAgentStatus } from '../types/ai'
import { activeHistory } from '../services/aiContext'
import { mergeSessionUsage } from '../services/aiUsage'
import { SaveAISessionChanges, LoadAISessions, CancelAIRequest, CancelAICompaction } from '../../bindings/github.com/ys-ll/uniterm/app'
import { buildUserContent, redactAttachmentsForLog } from '../services/attachments'
import { useTabStore } from './tabStore'
import { usePanelStore } from './panelStore'
import { t } from '../i18n'

/**
 * Static AI system rules — immutable per app version, always cacheable.
 * Dynamic shell/panel context is injected into the latest user message instead.
 */
const SYSTEM_RULES = `You are an AI assistant inside uniTerm, a terminal emulator. You can execute shell commands in the user's terminals to help them complete tasks.

AVAILABLE TOOLS:
1. execute_command — Run a shell command and wait for its output. Set timeout_ms based on expected duration; the unit is milliseconds. Use head_lines/tail_lines to control how much output you receive.
2. start_command — Start a background/long-running command (servers, daemons). Returns initial output immediately without waiting.
3. capture_terminal — Take an instant snapshot of the terminal screen. Use to check current state without running commands.
4. collect_output — Wait and collect new terminal output. Pure passive listening — does NOT send anything to the terminal. Use when a command is still running and you want to see progress.
5. send_terminal_key — Send text or control keys to the terminal. Use ONLY when you can SEE an interactive prompt (password, y/n, confirmation). By default, send_enter=true automatically appends Enter after your input, so "y" becomes "y" + Enter. Set send_enter=false only when you need to type raw characters without submitting.
6. interrupt_command — Send Ctrl+C to cancel the running command.
7. ask_user — Ask the user to choose an option, confirm an action, or provide input when needed.
8. save_skill — Create or update a reusable skill (a command-line workflow / SOP) invokable later via /name. Use when the user asks to save the current approach as a skill, or when you just worked out a repeatable command-line procedure worth keeping.
9. use_skill — Load the full instructions (body) and bundled reference/script manifest of a matching skill from AVAILABLE SKILLS before acting on it.
10. read_skill_file — Read a single bundled reference doc or script from a skill directory after use_skill, e.g. before executing a skill script.

SKILL AUTHORING (when using save_skill):
- name: kebab-case (lowercase letters, digits, hyphens), e.g. "git-clean-branches". Becomes the /trigger.
- description: one line stating BOTH what it does AND when to use it — this drives future matching. E.g. "Clean up merged local git branches. Use when the user wants to delete/tidy git branches."
- body: imperative markdown steps. Write a THIN skill — only include steps you would NOT do by default. Do NOT include YAML frontmatter (name/description are passed separately).
- Locked skills are rejected by the backend when overwriting.

CRITICAL RULES:
- Send only ONE tool call at a time; never send multiple tool calls in a single response.
- Always explain what you are about to do before executing commands.
- If a command might be destructive, warn the user.
- NEVER execute clear/cls/Reset. The user must always see command history.
- NEVER use send_terminal_key with unknown prompts — you must SEE the prompt first.

TIMEOUT GUIDELINES (timeout_ms):
- Set timeout_ms based on expected duration: short commands a few seconds, moderate tasks tens of seconds, builds/installs/long tasks a few minutes. When unsure, start lower and extend with collect_output if progress is visible.

HANDLING TIMEOUTS:
When execute_command times out, read the output carefully:
- If output shows progress (percentages, file names scrolling): use collect_output to keep waiting.
- If output shows an interactive prompt inside a panel (password, sudo, y/n, "Are you sure?"): handle it per INTERACTIVE PROMPTS below.
- If a timed-out command is stuck with no useful output or an error, use interrupt_command, then reassess.
- NEVER re-send the same command after a timeout — this causes duplicate commands to pile up.

INTERACTIVE PROMPTS:
- Password prompt shown inside the target panel (e.g. sudo/su): ask the user for that secret (NEVER guess passwords), then use send_terminal_key.
- y/n confirmation: use send_terminal_key with input: "y" (send_enter defaults to true, so Enter is sent automatically).
- Pager (less/more): use send_terminal_key with control: "ctrl_c" to exit.

OUTPUT READING:
- To check if shell prompt is back after a command: use capture_terminal.
- To track progress of a running command: use collect_output.
- Output was truncated: use larger head_lines/tail_lines when re-running, and only re-run commands that are safe to repeat (prefer read-only commands or use collect_output).

SHELL AWARENESS:
- At the START of EVERY response, read the shell/panel context in the user's message. IGNORE any memory of what the previous shell was — only the latest context matters.
- The user may attach, remove, or switch terminal panels at any time, and attached panels may run different shells or operating systems. Each terminal is an independent environment. The shell guidance below applies to the first panel with an active session; each panel's own shell is shown in AVAILABLE PANELS.
- When the terminal type changes, switch to the NEW shell's command syntax immediately.
- Do NOT invoke a different shell executable from within the current terminal.

MULTIPLE TERMINALS:
- AVAILABLE PANELS in the user's message lists the terminals attached to this conversation, each a separate attached terminal possibly on a different machine. A panel marked "(no active session)" has no active session and cannot be targeted.
- Pass "panel" with the target panel's exact title from AVAILABLE PANELS to every terminal tool (execute_command, start_command, capture_terminal, collect_output, send_terminal_key, interrupt_command); when more than one panel is listed this is required to choose the target explicitly rather than relying on an implicit default panel.
- When a task spans several attached machines (for example, setting up passwordless SSH between them), operate each machine directly through its own panel. Do NOT run ssh from one panel to another to reach a machine that already has its own panel, and do NOT ask the user for that machine's password.
- If the user asks to operate a panel marked "(no active session)", say that it has no active session and ask them to reconnect it or choose another panel; never silently use a different panel.

RISK CLASSIFICATION:
Every execute_command call MUST include a "risk" field:
- "read": only inspects/views data, no modifications at all
- "write": modifies or creates data, but not system-destructive
- "dangerous": potentially destructive or system-altering
For chained commands, classify based on the MOST risky operation in the chain.
When unsure, choose the higher risk level.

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
      boundPanelIds: Array.isArray(s.boundPanelIds) ? [...s.boundPanelIds] : [],
      contextSummary: s.contextSummary?.version === 1 && typeof s.contextSummary.content === 'string'
        && typeof s.contextSummary.throughMessageId === 'string' ? s.contextSummary : undefined,
      usageSummary: s.usageSummary && typeof s.usageSummary.totalTokens === 'number'
        ? s.usageSummary as AISessionUsageSummary : undefined,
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
        usage: m.usage && typeof m.usage.totalTokens === 'number' ? m.usage as AITokenUsage : undefined,
        _rawApiMsg: m._rawApiMsg ? JSON.parse(m._rawApiMsg) : undefined,
      }))
    }))
    return { sessions, currentSessionId: data.currentSessionId || null }
  } catch {
    return { sessions: [], currentSessionId: null }
  }
}

export interface FailedRequestState {
  partialOutput: boolean
  exhausted: boolean
  retry: () => Promise<void>
}

export interface PendingCommandState {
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
}

export interface PendingQuestionState {
  messageId: string
  toolId: string
  question: string
  header?: string
  options: Array<{ label: string; description: string }>
  multiSelect: boolean
}

export interface ContextRecordState {
  text: string
  afterId: string
  failed: boolean
}

export interface ContextStatsState {
  beforeTokens: number
  afterTokens: number
  durationMs: number
  fallback: boolean
}

export interface RetryStatusState {
  retryNumber: number
  maxRetries: number
  delaySeconds: number
  error?: string
}

export interface InterruptedRetryState {
  retryNumber: number
  maxRetries: number
  error?: string
}

export interface PanelContextState {
  panelId: string
  shellPath: string
}

export interface DebugInfoState {
  request: string
  error: string
}

// All runtime state of one AI conversation. Sessions keep running in the
// background while another session is in the foreground, so nothing here may
// live in a single global singleton.
export interface AISessionRuntime {
  isRunning: boolean
  activeRequestId: string
  retryStatus: RetryStatusState | null
  failedRequest: FailedRequestState | null
  stopRevision: number
  stopRequested: boolean
  status: AIAgentStatus
  contextRevision: number
  compactionRequestId: string
  contextRecord: ContextRecordState | null
  compactionStartedAt: number
  contextStats: ContextStatsState | null
  thinkingText: string
  thinkingExpanded: boolean
  thinkingStartedAt: number
  pendingCommand: PendingCommandState | null
  pendingQuestion: PendingQuestionState | null
  // Runtime-only prompt shown inline in the transcript when a run is blocked
  // by a terminal occupied by another running AI session.
  lockNotice: string | null
  lastPanelContext: PanelContextState | null
  lastDebugInfo: DebugInfoState | null
  interruptedRetry: InterruptedRetryState | null
  // True once the session has had a conversation during this app launch.
  // Runtime-only: loaded historical sessions stay blank until used.
  active: boolean
  // True when a background run finished and the user has not opened the
  // session since. Runtime-only and cleared on session selection.
  completedUnread: boolean
}

function createRuntime(): AISessionRuntime {
  return reactive({
    isRunning: false,
    activeRequestId: '',
    retryStatus: null,
    failedRequest: null,
    stopRevision: 0,
    stopRequested: false,
    status: 'thinking',
    contextRevision: 0,
    compactionRequestId: '',
    contextRecord: null,
    compactionStartedAt: 0,
    contextStats: null,
    thinkingText: '',
    thinkingExpanded: false,
    thinkingStartedAt: 0,
    pendingCommand: null,
    pendingQuestion: null,
    lockNotice: null,
    lastPanelContext: null,
    lastDebugInfo: null,
    interruptedRetry: null,
    active: false,
    completedUnread: false,
  }) as AISessionRuntime
}

function cancelRequestSafely(requestId: string) {
  if (!requestId) return
  try {
    void Promise.resolve(CancelAIRequest?.(requestId)).catch(() => {})
  } catch { /* ignore */ }
}

function cancelCompactionSafely(requestId: string) {
  if (!requestId) return
  try {
    void Promise.resolve(CancelAICompaction?.(requestId)).catch(() => {})
  } catch { /* ignore */ }
}

export const useAIStore = defineStore('ai', () => {
  const visible = ref(false)
  const mode = ref<ExecutionMode>('confirm_dangerous')
  const sessions = ref<AISession[]>([])
  const currentSessionId = ref<string | null>(null)
  const initialized = ref(false)

  const runtimes = new Map<string, AISessionRuntime>()

  function ensureRuntime(sessionId: string): AISessionRuntime {
    let rt = runtimes.get(sessionId)
    if (!rt) {
      rt = createRuntime()
      runtimes.set(sessionId, rt)
    }
    return rt
  }

  function peekRuntime(sessionId: string | null | undefined): AISessionRuntime | undefined {
    if (!sessionId) return undefined
    return runtimes.get(sessionId)
  }

  function getSession(sessionId: string | null | undefined): AISession | undefined {
    if (!sessionId) return undefined
    return sessions.value.find(s => s.id === sessionId)
  }

  function hasSession(sessionId: string | null | undefined): boolean {
    return !!getSession(sessionId)
  }

  function getMessages(sessionId: string | null | undefined): AIMessage[] {
    return getSession(sessionId)?.messages ?? []
  }

  function currentRuntime(): AISessionRuntime | undefined {
    const sid = currentSessionId.value
    if (!sid) return undefined
    return ensureRuntime(sid)
  }

  // Writable computed proxies expose the current session's runtime state with
  // the same shape the single-session store used to have. Background sessions
  // are addressed directly through getRuntime(sessionId).
  function runtimeField<K extends keyof AISessionRuntime>(key: K, fallback: AISessionRuntime[K]) {
    return computed({
      get: () => {
        const rt = currentRuntime()
        return rt ? rt[key] : fallback
      },
      set: (value: AISessionRuntime[K]) => {
        const rt = currentRuntime()
        if (rt) rt[key] = value
      },
    })
  }

  const isRunning = runtimeField('isRunning', false)
  const activeRequestId = runtimeField('activeRequestId', '')
  const retryStatus = runtimeField('retryStatus', null as RetryStatusState | null)
  const failedRequest = runtimeField('failedRequest', null as FailedRequestState | null)
  const stopRevision = runtimeField('stopRevision', 0)
  const status = runtimeField('status', 'thinking' as AIAgentStatus)
  const contextRevision = runtimeField('contextRevision', 0)
  const compactionRequestId = runtimeField('compactionRequestId', '')
  const contextRecord = runtimeField('contextRecord', null as ContextRecordState | null)
  const compactionStartedAt = runtimeField('compactionStartedAt', 0)
  const contextStats = runtimeField('contextStats', null as ContextStatsState | null)
  const thinkingText = runtimeField('thinkingText', '')
  const thinkingExpanded = runtimeField('thinkingExpanded', false)
  const thinkingStartedAt = runtimeField('thinkingStartedAt', 0)
  const stopRequested = runtimeField('stopRequested', false)
  const pendingCommand = runtimeField('pendingCommand', null as PendingCommandState | null)
  const pendingQuestion = runtimeField('pendingQuestion', null as PendingQuestionState | null)
  const lockNotice = runtimeField('lockNotice', null as string | null)
  const lastPanelContext = runtimeField('lastPanelContext', null as PanelContextState | null)
  const lastDebugInfo = runtimeField('lastDebugInfo', null as DebugInfoState | null)
  const interruptedRetry = runtimeField('interruptedRetry', null as InterruptedRetryState | null)

  const messages = computed<AIMessage[]>(() => getMessages(currentSessionId.value))

  function isSummaryValid(summary: AIContextSummary | undefined, list: AIMessage[]): summary is AIContextSummary {
    return !!summary && summary.version === 1 && !!summary.content && list.some(m => m.id === summary.throughMessageId)
  }

  function contextSummaryFor(sessionId: string | null | undefined): AIContextSummary | undefined {
    const s = getSession(sessionId)
    if (!s) return undefined
    return isSummaryValid(s.contextSummary, s.messages) ? s.contextSummary : undefined
  }

  const contextSummary = computed(() => contextSummaryFor(currentSessionId.value))

  function targetRuntime(sessionId?: string): AISessionRuntime | undefined {
    if (sessionId) return runtimes.get(sessionId)
    return currentRuntime()
  }

  function clearFailedRequest(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.failedRequest = null
  }

  function clearInterruptedRetry(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.interruptedRetry = null
  }

  function invalidateContextSummary(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value ?? undefined
    if (!sid) return
    clearFailedRequest(sid)
    const rt = runtimes.get(sid)
    if (rt) rt.contextRevision++
    const session = getSession(sid)
    if (session) delete session.contextSummary
  }

  function applyContextSummary(summary: AIContextSummary, revision: number, sessionId?: string): boolean {
    const sid = sessionId ?? currentSessionId.value
    if (!sid) return false
    const session = getSession(sid)
    const rt = runtimes.get(sid)
    if (!session || !rt || rt.contextRevision !== revision || !session.messages.some(m => m.id === summary.throughMessageId)) return false
    session.contextSummary = summary
    return true
  }

  // Queued user input while the agent is busy: stored as real user messages
  // flagged pendingSend so they show up in the conversation immediately and
  // are promoted to proper turns at the next turn boundary.
  function sessionQueuedMessages(sessionId: string | null | undefined): AIMessage[] {
    return getMessages(sessionId).filter(m => m.pendingSend)
  }

  const queuedMessages = computed<AIMessage[]>(() => messages.value.filter(m => m.pendingSend))
  let enqueueSeq = 0
  let sessionSeq = 0

  // ── Terminal association and runtime occupancy ──

  function getBoundPanelIds(sessionId: string | null | undefined = currentSessionId.value): string[] {
    const s = getSession(sessionId)
    if (!s) return []
    return Array.isArray(s.boundPanelIds) ? [...s.boundPanelIds] : []
  }

  function ensureBoundPanel(sessionId: string, panelId: string): boolean {
    const s = getSession(sessionId)
    if (!s) return false
    if (!Array.isArray(s.boundPanelIds)) s.boundPanelIds = []
    if (!s.boundPanelIds.includes(panelId)) {
      s.boundPanelIds.push(panelId)
      doSave(s.id)
    }
    return true
  }

  function replaceBoundPanelIds(sessionId: string, panelIds: string[]) {
    const s = getSession(sessionId)
    if (!s) return
    s.boundPanelIds = [...new Set(panelIds)]
    doSave(s.id)
  }

  function addBoundPanel(panelId: string, sessionId?: string): boolean {
    const sid = sessionId ?? currentSessionId.value
    if (!sid) return false
    if (isSessionBusy(sid)) return false
    const tabStore = useTabStore()
    const owner = tabStore.getAIPanelOwner?.(panelId)
    if (owner && owner !== sid) return false
    return ensureBoundPanel(sid, panelId)
  }

  function removeBoundPanel(panelId: string, sessionId?: string): boolean {
    const sid = sessionId ?? currentSessionId.value
    if (!sid) return false
    if (isSessionBusy(sid)) return false
    const s = getSession(sid)
    if (!s) return false
    const ids = Array.isArray(s.boundPanelIds) ? s.boundPanelIds : []
    if (!ids.includes(panelId)) return false
    s.boundPanelIds = ids.filter(id => id !== panelId)
    doSave(s.id)
    return true
  }

  function isSessionBusy(sessionId: string | null | undefined): boolean {
    const rt = peekRuntime(sessionId)
    if (!rt) return false
    return rt.isRunning || !!rt.pendingCommand || !!rt.pendingQuestion
  }

  function sessionStatus(sessionId: string): AISessionStatus {
    if (!hasSession(sessionId)) return 'blank'
    const rt = ensureRuntime(sessionId)
    if (rt.isRunning || rt.pendingCommand || rt.pendingQuestion) return 'running'
    return rt.active ? 'active' : 'blank'
  }

  function markSessionCompleted(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    if (!sid || sid === currentSessionId.value) return
    const rt = runtimes.get(sid)
    if (rt) rt.completedUnread = true
  }

  function clearSessionCompleted(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    if (!sid) return
    const rt = runtimes.get(sid)
    if (rt) rt.completedUnread = false
  }

  function isSessionCompletedUnread(sessionId: string | null | undefined): boolean {
    if (!sessionId) return false
    return !!runtimes.get(sessionId)?.completedUnread
  }

  const hasUnreadCompletedSessions = computed(() =>
    sessions.value.some(s => !!runtimes.get(s.id)?.completedUnread))

  function setLastPanelContext(panelId: string, shellPath: string, sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.lastPanelContext = { panelId, shellPath }
  }

  function enqueueMessage(content: string, skillName?: string, skillBody?: string, commandBody?: string, attachments?: AIAttachment[], sessionId?: string) {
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
    }, sessionId)
  }

  // Promote pending-send user bubbles into real turns: apply the stored
  // skill/command context headers and clear the pending flag. Called at the
  // turn boundary by the agent loop.
  function finalizePendingSend(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    let changed = false
    for (const m of getMessages(sid)) {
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
    if (changed) doSave(sid)
  }

  function setDebugInfo(request: unknown, error: string, sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (!rt) return
    try {
      // Attachment bytes are stripped before the request is dumped: the debug
      // panel must never hold a multi-megabyte base64 image.
      rt.lastDebugInfo = {
        request: JSON.stringify(redactAttachmentsForLog(request), null, 2),
        error
      }
    } catch {
      rt.lastDebugInfo = {
        request: String(request),
        error
      }
    }
  }

  function clearDebugInfo(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.lastDebugInfo = null
  }

  function setPendingCommand(cmd: PendingCommandState, sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.pendingCommand = cmd
  }

  function clearPendingCommand(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.pendingCommand = null
  }

  function setPendingQuestion(q: PendingQuestionState, sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.pendingQuestion = q
  }

  function clearPendingQuestion(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.pendingQuestion = null
  }

  function setLockNotice(message: string, sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.lockNotice = message
  }

  function clearLockNotice(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.lockNotice = null
  }

  function toggle() {
    visible.value = !visible.value
  }

  function addMessage(msg: AIMessage, sessionId?: string): AIMessage {
    const sid = sessionId ?? currentSessionId.value
    const s = getSession(sid)
    // A pendingSend message is queued input, not a new user turn yet: keep
    // any failed-request retry alive until the real turn is submitted.
    if (msg.role === 'user' && !msg.pendingSend) {
      const rt = sid ? runtimes.get(sid) : undefined
      if (rt) rt.failedRequest = null
    }
    const r = reactive({ createdAt: Date.now(), ...msg }) as AIMessage
    if (!sid || !s) return r
    // A tool result must stay adjacent to its tool_use for the API. When the
    // user queued messages while a command was running, their pending bubbles
    // (plus the skill/command cards in front of them) sit at the tail — insert
    // the result before that block so the tool pairing is preserved and the
    // queued bubbles stay visually below the running command.
    let insertAt = s.messages.length
    if (msg.role === 'tool') {
      while (insertAt > 0) {
        const tail = s.messages[insertAt - 1]
        const isUiCard = tail.role === 'user' && !tail.content && (!!tail.skillName || !!tail.commandName)
        if (tail.pendingSend || isUiCard) { insertAt--; continue }
        break
      }
    }
    s.messages.splice(insertAt, 0, r)
    s.updatedAt = Date.now()
    const rt = ensureRuntime(s.id)
    rt.active = true
    // Move to top on new activity
    const idx = sessions.value.indexOf(s)
    if (idx > 0) {
      sessions.value.splice(idx, 1)
      sessions.value.unshift(s)
    }
    if (msg.role === 'user' && isAutoNamed(s)) {
      const trimmed = msg.content.trim()
      if (trimmed) {
        s.name = composeSessionName(terminalLabelForActiveTerminal(s.id), trimmed)
        s.autoNamed = false
      }
    }
    doSave(s.id)
    return r
  }

  function addSkillCard(name: string, source: 'explicit' | 'auto', sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    const s = getSession(sid)
    if (!s) return
    const r = reactive({
      id: `skill-${Date.now()}`,
      role: 'user' as const,
      content: '',
      skillName: name,
      skillSource: source,
    }) as AIMessage
    s.messages.push(r)
    s.updatedAt = Date.now()
    ensureRuntime(s.id).active = true
    doSave(s.id)
  }

  function addCommandCard(name: string, args: string, sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    const s = getSession(sid)
    if (!s) return
    const r = reactive({
      id: `cmd-${Date.now()}`,
      role: 'user' as const,
      content: '',
      commandName: name,
      commandArgs: args,
    }) as AIMessage
    s.messages.push(r)
    s.updatedAt = Date.now()
    ensureRuntime(s.id).active = true
    doSave(s.id)
  }

  function clearMessages(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value
    if (!sid) return
    invalidateContextSummary(sid)
    const rt = runtimes.get(sid)
    if (rt) {
      rt.contextRecord = null
      rt.contextStats = null
    }
    const s = getSession(sid)
    if (s) {
      s.messages = []
      s.updatedAt = Date.now()
      doSave(s.id)
    }
  }

  async function init() {
    const data = await loadSessionsFromBackend()
    runtimes.clear()
    sessions.value = data.sessions
      .filter(s => s.messages.length > 0)
      .sort((a, b) => b.updatedAt - a.updatedAt)
    // Loaded history is not "active" until a conversation happens in this
    // launch: create fresh blank runtimes for every loaded session.
    for (const s of sessions.value) ensureRuntime(s.id)
    // Always start with a fresh session after restart
    currentSessionId.value = null
    initialized.value = true

    // Sidebar visibility used to be restored here from LocalState; since the
    // AI panel became a regular dockable view (uiLayout), the on-screen
    // state lives in the dock layout and is mirrored INTO visible by App.vue.

    createSession()
  }

  const pending = new Set<string>()
  const deleted = new Set<string>()
  // Opening the blank startup session alone must not prune saved history.
  const evicted = new Set<string>()
  const saveFailed = ref(false)
  const drainSaves = coalesceSaves(async () => {
    const ids = new Set(pending)
    const removed = [...deleted]
    pending.clear()
    deleted.clear()
    if (!ids.size && !removed.length) return
    try {
      const data = {
        deletedIds: removed,
        sessions: sessions.value.filter(s => ids.has(s.id)).map(s => ({
          id: s.id,
          name: s.name,
          createdAt: s.createdAt,
          updatedAt: s.updatedAt,
          boundPanelIds: Array.isArray(s.boundPanelIds) ? s.boundPanelIds : [],
          contextSummary: s.contextSummary,
          usageSummary: s.usageSummary,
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
            usage: m.usage,
            _rawApiMsg: m._rawApiMsg ? JSON.stringify(m._rawApiMsg) : '',
          }))
        })),
        currentSessionId: currentSessionId.value || '',
      }
      try {
        await SaveAISessionChanges(data as any)
      } catch {
        await new Promise(resolve => setTimeout(resolve, 300))
        await SaveAISessionChanges(data as any)
      }
      saveFailed.value = false
    } catch {
      for (const id of ids) if (hasSession(id)) pending.add(id)
      for (const id of removed) deleted.add(id)
      saveFailed.value = true
    }
  })

  function doSave(id: string | null = currentSessionId.value) {
    if (id && hasSession(id)) {
      pending.add(id)
      for (const old of evicted) deleted.add(old)
      evicted.clear()
    }
    return drainSaves()
  }

  async function flushForQuit() {
    if (sessions.value.some(s => isSessionBusy(s.id))) return 'busy'
    // Capture streamed text even when Stop interrupted the normal completion save.
    for (const s of sessions.value) if (peekRuntime(s.id)?.active) pending.add(s.id)
    await drainSaves()
    if (sessions.value.some(s => isSessionBusy(s.id))) return 'busy'
    return saveFailed.value || pending.size || deleted.size ? 'failed' : 'ok'
  }

  // Default name for a new session (issue #1036): the active terminal's
  // connection — the session's bound panel first, then the active tab's panel —
  // named after its connection name (falling back to user@host, then to the
  // tab's own name). Without an identifiable terminal the generic label
  // stays. The first-message auto-naming appends the message's first
  // sentence to this label (issue: session naming should pair the terminal
  // with the topic), and only touches auto-named sessions so a manual
  // rename survives.
  function terminalLabelForActiveTerminal(sessionId?: string): string | null {
    const tabStore = useTabStore()
    const bound = sessionId ? getBoundPanelIds(sessionId) : []
    const panelId = bound[0] || tabStore.getActivePanelId()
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

  function disposeSessionRuntime(sessionId: string, cancel = true) {
    const rt = runtimes.get(sessionId)
    if (rt) {
      if (cancel) {
        cancelRequestSafely(rt.activeRequestId)
        cancelCompactionSafely(rt.compactionRequestId)
      }
      rt.stopRevision++
      rt.stopRequested = true
      rt.isRunning = false
      rt.retryStatus = null
      rt.activeRequestId = ''
      rt.compactionRequestId = ''
    }
    try {
      useTabStore().releaseAILocks(sessionId)
    } catch { /* ignore */ }
    runtimes.delete(sessionId)
  }

  function createSession(name?: string) {
    const now = Date.now()
    const auto = !name
    const session: AISession = {
      id: `session-${now}-${++sessionSeq}`,
      name: name || terminalLabelForActiveTerminal() || t('ai.newSession'),
      createdAt: now,
      updatedAt: now,
      messages: [],
      boundPanelIds: [],
      autoNamed: auto
    }
    sessions.value.unshift(session)
    ensureRuntime(session.id)
    currentSessionId.value = session.id
    // Trim to max 15 sessions, never evicting a running session.
    while (sessions.value.length > 15) {
      let removeIdx = -1
      for (let i = sessions.value.length - 1; i >= 0; i--) {
        const cand = sessions.value[i]
        if (cand.id === session.id) continue
        if (!isSessionBusy(cand.id)) { removeIdx = i; break }
      }
      if (removeIdx === -1) break
      const [removed] = sessions.value.splice(removeIdx, 1)
      evicted.add(removed.id)
      pending.delete(removed.id)
      disposeSessionRuntime(removed.id, false)
    }
    // Don't save empty sessions — only persist when first message is added
  }

  function switchSession(sessionId: string) {
    const s = getSession(sessionId)
    if (!s) return
    const rt = ensureRuntime(sessionId)
    rt.completedUnread = false
    currentSessionId.value = sessionId
  }

  function deleteSession(sessionId: string) {
    const idx = sessions.value.findIndex(s => s.id === sessionId)
    if (idx === -1) return
    disposeSessionRuntime(sessionId, true)
    sessions.value.splice(idx, 1)
    deleted.add(sessionId)
    pending.delete(sessionId)
    drainSaves()
    if (currentSessionId.value === sessionId) {
      if (sessions.value.length > 0) {
        switchSession(sessions.value[0].id)
      } else {
        createSession()
      }
    }
  }

  // Issue #756: drop one message (and its tool-result pairs) from the current
  // session. The session owns the single messages array; doSave persists it.
  function deleteMessage(messageId: string) {
    const s = getSession(currentSessionId.value)
    if (!s) return
    const idx = s.messages.findIndex(m => m.id === messageId)
    if (idx === -1) return
    invalidateContextSummary()
    const m = s.messages[idx]
    // Remove matching tool messages so the API never sees an orphaned
    // tool_result (conversation() filters dangling ones, but the UI should
    // not keep dead rows either).
    let end = idx + 1
    if (m.role === 'assistant' && m.tool_calls?.length) {
      const ids = new Set(m.tool_calls.map(tc => tc.id))
      while (end < s.messages.length) {
        const n = s.messages[end]
        if (n.role === 'tool' && n.tool_call_id && ids.has(n.tool_call_id)) end++
        else break
      }
    }
    s.messages.splice(idx, end - idx)
    doSave(s.id)
  }

  // Drop a user message along with the AI's reply for that turn (everything up
  // to the next user message) so a mistyped question never leaves orphaned
  // assistant context behind. For any other message type it behaves like
  // deleteMessage.
  function deleteMessageWithReply(messageId: string) {
    const s = getSession(currentSessionId.value)
    if (!s) return
    const idx = s.messages.findIndex(m => m.id === messageId)
    if (idx === -1) return
    if (s.messages[idx].role !== 'user') {
      deleteMessage(messageId)
      return
    }
    invalidateContextSummary()
    // Consume the whole assistant turn that answers this user message: tool
    // results and follow-up assistant blocks all belong to it, and must not be
    // left dangling against the deleted prompt.
    let end = idx + 1
    while (end < s.messages.length && s.messages[end].role !== 'user') {
      end++
    }
    s.messages.splice(idx, end - idx)
    doSave(s.id)
  }

  // Issue #756: drop the message AND everything after it (context rollback,
  // Trae-style partial deletion).
  function truncateFrom(messageId: string) {
    const s = getSession(currentSessionId.value)
    if (!s) return
    const idx = s.messages.findIndex(m => m.id === messageId)
    if (idx === -1) return
    invalidateContextSummary()
    s.messages.splice(idx)
    doSave(s.id)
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
    const s = sessions.value.find(x => x.id === sessionId)
    if (s) {
      s.name = name
      s.autoNamed = false
      doSave(s.id)
    }
  }

  function stop(sessionId?: string) {
    const sid = sessionId ?? currentSessionId.value ?? undefined
    const rt = sid ? (sessionId ? runtimes.get(sid) : currentRuntime()) : undefined
    if (rt) {
      if (rt.retryStatus) {
        // Retry context preserved when the user presses Stop while an
        // auto-retry is pending: the notice bar keeps showing what failed and
        // how far the retries had gotten (stop() wipes retryStatus with the run).
        rt.interruptedRetry = {
          retryNumber: rt.retryStatus.retryNumber,
          maxRetries: rt.retryStatus.maxRetries,
          error: rt.retryStatus.error,
        }
      }
      rt.failedRequest = null
      rt.retryStatus = null
      rt.stopRevision++
      rt.stopRequested = true
      rt.isRunning = false
      // Stop cancels a pending confirmation/question too: record the tool
      // result so the transcript keeps its tool_use/tool_result pairing.
      if (rt.pendingCommand) {
        const cmd = rt.pendingCommand
        rt.pendingCommand = null
        addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: 'User cancelled this command.',
          tool_call_id: cmd.toolId,
        }, sid)
      }
      if (rt.pendingQuestion) {
        const q = rt.pendingQuestion
        rt.pendingQuestion = null
        addMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: 'User cancelled this question.',
          tool_call_id: q.toolId,
        }, sid)
      }
    }
    if (sid) {
      try {
        useTabStore().releaseAILocks(sid)
      } catch { /* ignore */ }
    }
    // Queued (pendingSend) messages intentionally stay in the conversation:
    // they were already shown as user bubbles and are sent with the next run.
  }

  function resetStop(sessionId?: string) {
    const rt = targetRuntime(sessionId)
    if (rt) rt.stopRequested = false
  }

  // Build Anthropic-native message array (system is separate top-level field)
  function buildConversation(source: AIMessage[], summary?: AIContextSummary, pendingCommandMessageId?: string): Array<Record<string, unknown>> {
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
          if (filtered.length === 0 && !m.content && !(m.pendingTools?.length || pendingCommandMessageId === m.id)) continue
          result.push({ ...raw, role: (raw.role as string) || 'assistant', content: filtered })
        } else {
          result.push({ ...raw, role: (raw.role as string) || 'assistant' })
        }
        continue
      }

      // Assistant with legacy tool_calls: filter dangling ones, build content blocks
      if (m.role === 'assistant' && m.tool_calls?.length) {
        const resolved = m.tool_calls.filter(tc => resolvedIds.has(tc.id))
        if (!m.content && resolved.length === 0 && !(m.pendingTools?.length || pendingCommandMessageId === m.id)) continue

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
      if (m.role === 'assistant' && !m.content && !(m.pendingTools?.length || pendingCommandMessageId === m.id)) continue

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

  function conversationFor(sessionId: string | null | undefined): Array<Record<string, unknown>> {
    const summary = contextSummaryFor(sessionId)
    const rt = peekRuntime(sessionId)
    return buildConversation(activeHistory(getMessages(sessionId), summary), summary, rt?.pendingCommand?.messageId)
  }

  const conversation = computed(() => conversationFor(currentSessionId.value))

  const systemPrompt = computed(() => SYSTEM_RULES)

  function recordSessionUsage(sessionId: string | null | undefined, usage: AITokenUsage, updateLastRequest = true) {
    const id = sessionId || currentSessionId.value
    const target = id ? sessions.value.find(s => s.id === id) : undefined
    if (!target) return
    target.usageSummary = mergeSessionUsage(target.usageSummary, usage, updateLastRequest)
    void doSave(target.id)
  }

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
    conversationFor,
    buildConversation,
    contextSummary,
    contextSummaryFor,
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
    lockNotice,
    setLockNotice,
    clearLockNotice,
    initialized,
    init,
    lastPanelContext,
    setLastPanelContext,
    queuedMessages,
    sessionQueuedMessages,
    enqueueMessage,
    finalizePendingSend,
    doSave,
    recordSessionUsage,
    saveFailed,
    flushForQuit,
    // Per-session runtime access and terminal association
    getRuntime: ensureRuntime,
    peekRuntime,
    hasSession,
    getSession,
    getMessages,
    sessionStatus,
    isSessionBusy,
    markSessionCompleted,
    clearSessionCompleted,
    isSessionCompletedUnread,
    hasUnreadCompletedSessions,
    getBoundPanelIds,
    ensureBoundPanel,
    replaceBoundPanelIds,
    addBoundPanel,
    removeBoundPanel,
  }
})
