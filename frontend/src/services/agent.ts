import { panelShellPath, winRMShellLabel } from './panelShell'
import { chat, AVAILABLE_TOOLS, ChatCancelledError, ChatTimeoutError, captureChatConfiguration } from './llm'
import { prepareAgentContext } from './contextCompaction'
import { executeCommand, startCommand, captureTerminal, collectOutput, sendTerminalKey, interruptJob } from './terminalAgent'
import type { ExecuteResult } from './terminalAgent'
import {
  assessLocalRisk,
  commandEchoesObservedOutput,
  noteObservedOutput,
  resetObservedOutput,
} from './localRisk'
import { useAIStore } from '../stores/aiStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { useSkillStore } from '../stores/skillStore'
import { loadRemoteMCPTools, toAgentToolEntry, callRemoteMCPTool, isRemoteMCPTool } from './mcpTools'
import { GetSkillFile, ListSkillFiles } from '../../bindings/github.com/ys-ll/uniterm/app'
import { maxTurnsReachedPlaceholder, type AIAttachment, type AIMessage } from '../types/ai'
import { Events } from '@wailsio/runtime'
import { watch } from 'vue'
import { normalizeAIRetryCount, normalizeAIRetryInterval } from '../types/settings'
import { CancelAIRequest } from '../../bindings/github.com/ys-ll/uniterm/app'
import {
  InputValidationError,
  validateRequiredString,
  validateObject,
} from '../utils/runtimeTypeCheck'

import type { AILockConflict } from '../stores/tabStore'

export interface RunAgentResult {
  blocked?: AILockConflict[]
}

// Resolve the terminal panel currently shown on the foreground tab. Session
// runs use their own bound panels instead; this is only the auto-bind source
// for a session that has no associated terminal yet.
function getActivePanel() {
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  const activeTab = tabStore.activeTab
  if (!activeTab) return undefined

  if (activeTab.type === 'terminal' || activeTab.type === 'settings') {
    return panelStore.getPanel(activeTab.panelId)
  }

  if (activeTab.type === 'workspace' && activeTab.activePanelId) {
    return panelStore.getPanel(activeTab.activePanelId)
  }

  return undefined
}

// Existing (still-open) panels associated with a session. Closed panels are
// ignored so stale panel ids never leak into prompts or locks.
function existingBoundPanelIds(sessionId: string | undefined): string[] {
  if (!sessionId) return []
  const store = useAIStore()
  const panelStore = usePanelStore()
  return store.getBoundPanelIds(sessionId).filter(id => !!panelStore.getPanel(id))
}

function getSessionActivePanel(sessionId: string | undefined) {
  if (sessionId) {
    const panelStore = usePanelStore()
    const ids = existingBoundPanelIds(sessionId)
    for (const id of ids) {
      const p = panelStore.getPanel(id)
      if (p?.sessionId) return p
    }
    if (ids.length > 0) return panelStore.getPanel(ids[0])
  }
  return getActivePanel()
}

function hasActiveSessionFor(sessionId: string | undefined): boolean {
  return !!getSessionActivePanel(sessionId)?.sessionId
}

// Report which panels of a session are currently occupied by another running
// session. Used by the UI before clearing the input so a blocked send keeps
// the draft intact, and by runAgent as the atomic pre-flight check.
export function checkRunLocks(sessionId?: string): AILockConflict[] {
  const store = useAIStore()
  const sid = sessionId ?? store.currentSessionId ?? undefined
  if (!sid) return []
  const tabStore = useTabStore()
  let bound = existingBoundPanelIds(sid)
  if (bound.length === 0) {
    const active = getActivePanel()
    if (active) bound = [active.id]
  }
  const conflicts: AILockConflict[] = []
  for (const panelId of bound) {
    const owner = tabStore.getAIPanelOwner(panelId)
    if (owner && owner !== sid) conflicts.push({ panelId, ownerSessionId: owner })
  }
  return conflicts
}

type RiskLevel = 'read' | 'write' | 'dangerous'

export const VALID_RISK: readonly RiskLevel[] = ['read', 'write', 'dangerous']

// 风险等级排序：read < write < dangerous，用于取 max(modelRisk, localRisk)。
const RISK_RANK: Record<RiskLevel, number> = { read: 0, write: 1, dangerous: 2 }

/**
 * 计算工具调用的风险等级。
 *
 * 纵深防御：同时考虑模型自声明的 `input.risk`（不可信——prompt injection
 * 可将其篡改为 "read" 以绕过确认）和本地模式匹配 assessLocalRisk（独立于
 * 模型声明，走 ClassifyCommandRisk Go binding），取两者中更严格的一方。
 * 这样即使模型把 `rm -rf ~` 声明为 risk:"read"，localRisk 仍会返回
 * "dangerous"，最终按 dangerous 处理。
 *
 * 非 execute_command / start_command 工具一律 dangerous（default-closed）。
 */
export async function getRisk(tu: { name: string; input: Record<string, unknown> }): Promise<RiskLevel> {
  if (tu.name !== 'execute_command' && tu.name !== 'start_command') return 'dangerous'

  // 模型声明的风险（不可信）
  const declared = tu.input.risk
  const modelRisk: RiskLevel =
    declared === 'read' || declared === 'write' || declared === 'dangerous'
      ? declared
      : 'dangerous' // default-closed: unknown / missing / wrong-typed → dangerous

  // 本地模式匹配风险（独立于模型声明，由 Go 分类器静态分析）
  const command = typeof tu.input.command === 'string' ? tu.input.command : ''
  const localRisk = (await assessLocalRisk(command)) as RiskLevel

  // 取两者最高：任一来源判定为 dangerous 则 dangerous，任一判定为 write 则至少 write
  return RISK_RANK[localRisk] > RISK_RANK[modelRisk] ? localRisk : modelRisk
}

// `echoed` means the command was observed in untrusted tool output (terminal,
// skill file, MCP result). Such a command always requires the normal
// confirmation dialog in Confirm modes, regardless of its declared/local risk.
// This only ever adds confirmation: bypass stays bypass, confirm_all is
// already true, and getRisk() is untouched.
function shouldConfirm(risk: RiskLevel, echoed = false): boolean {
  const store = useAIStore()
  switch (store.mode) {
    case 'confirm_all': return true
    case 'confirm_write': return echoed || risk !== 'read'
    case 'confirm_dangerous': return echoed || risk === 'dangerous'
    case 'bypass': return false
    default: return echoed || risk !== 'read'
  }
}

// ---- Tool input validators (FE-P0-3) ----
// Hand-rolled shape checks for the 7 most-used tools. The LLM is untrusted;
// `tu.input.command as string` would yield "[object Object]" for `command: {}`.
// On any failure we throw InputValidationError so the dispatch site can
// surface the error back to the model and continue the agent loop.

function positiveMilliseconds(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : fallback
}

function nonNegativeLines(value: unknown, fallback: number, name: string): number {
  if (value === undefined || value === null) return fallback
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) {
    throw new InputValidationError(`${name} must be a non-negative integer`)
  }
  return value
}

interface ExecuteCommandInput {
  command: string
  timeout_ms: number
  head_lines: number
  tail_lines: number
  panel?: string
}

function validateExecuteCommandInput(raw: unknown): ExecuteCommandInput {
  const obj = validateObject(raw, 'execute_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    timeout_ms: positiveMilliseconds(obj.timeout_ms, 60000),
    head_lines: nonNegativeLines(obj.head_lines, 50, 'head_lines'),
    tail_lines: nonNegativeLines(obj.tail_lines, 300, 'tail_lines'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface StartCommandInput {
  command: string
  panel?: string
}

function validateStartCommandInput(raw: unknown): StartCommandInput {
  const obj = validateObject(raw, 'start_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface SendTerminalKeyInput {
  input?: string
  control?: 'ctrl_c' | 'ctrl_d' | 'enter'
  send_enter: boolean
  panel?: string
}

function validateSendTerminalKeyInput(raw: unknown): SendTerminalKeyInput {
  const obj = validateObject(raw, 'send_terminal_key input')
  const control = obj.control
  let validatedControl: 'ctrl_c' | 'ctrl_d' | 'enter' | undefined
  if (control === undefined) {
    validatedControl = undefined
  } else if (control === 'ctrl_c' || control === 'ctrl_d' || control === 'enter') {
    validatedControl = control
  } else {
    throw new InputValidationError(`control must be one of ctrl_c, ctrl_d, enter`)
  }
  return {
    input: typeof obj.input === 'string' ? obj.input : undefined,
    control: validatedControl,
    send_enter: typeof obj.send_enter === 'boolean' ? obj.send_enter : true,
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface AskUserInput {
  question: string
  header?: string
  options: Array<{ label: string; description: string }>
  multiSelect: boolean
}

function validateAskUserInput(raw: unknown): AskUserInput {
  const obj = validateObject(raw, 'ask_user input')
  const rawOptions = obj.options
  const options: Array<{ label: string; description: string }> = []
  if (Array.isArray(rawOptions)) {
    for (const item of rawOptions) {
      if (item && typeof item === 'object' && !Array.isArray(item)) {
        const o = item as Record<string, unknown>
        const label = typeof o.label === 'string' ? o.label : ''
        const description = typeof o.description === 'string' ? o.description : ''
        if (label) options.push({ label, description })
      }
    }
  }
  return {
    question: validateRequiredString(obj.question, 'question'),
    header: typeof obj.header === 'string' ? obj.header : undefined,
    options,
    multiSelect: typeof obj.multiSelect === 'boolean' ? obj.multiSelect : false,
  }
}

interface SaveSkillInput {
  name: string
  description: string
  body: string
}

function validateSaveSkillInput(raw: unknown): SaveSkillInput {
  const obj = validateObject(raw, 'save_skill input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    description: validateRequiredString(obj.description, 'description'),
    body: validateRequiredString(obj.body, 'body'),
  }
}

interface UseSkillInput {
  name: string
}

function validateUseSkillInput(raw: unknown): UseSkillInput {
  const obj = validateObject(raw, 'use_skill input')
  return { name: validateRequiredString(obj.name, 'name') }
}

interface ReadSkillFileInput {
  name: string
  path: string
}

function validateReadSkillFileInput(raw: unknown): ReadSkillFileInput {
  const obj = validateObject(raw, 'read_skill_file input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    path: validateRequiredString(obj.path, 'path'),
  }
}

// F-312: cap the bytes stored in a tool message so a single tool call can't
// blow up the conversation computed. The model can still see the beginning
// and end of long output; the in-between is dropped with a clear marker.
// 32 KB total, 8 KB head, 16 KB tail — biased to the tail because error
// messages and final state almost always live at the bottom of terminal output.
const TOOL_RESULT_MAX_BYTES = 32 * 1024
const TOOL_RESULT_HEAD_BYTES = 8 * 1024
const TOOL_RESULT_TAIL_BYTES = 16 * 1024

export function capToolResult(text: string): string {
  if (text.length <= TOOL_RESULT_MAX_BYTES) return text
  const head = text.slice(0, TOOL_RESULT_HEAD_BYTES)
  const tail = text.slice(text.length - TOOL_RESULT_TAIL_BYTES)
  const omitted = text.length - TOOL_RESULT_HEAD_BYTES - TOOL_RESULT_TAIL_BYTES
  return `${head}\n\n─────── [已截断: 工具结果共 ${text.length} 字节, 已省略 ${omitted} 字节] ────────\n调整工具参数（如 head_lines / tail_lines）或分段调用以查看被截断部分。\n\n${tail}`
}

export function formatExecuteResult(result: ExecuteResult): string {
  if (result.completed ?? (!result.cancelled && !result.timedOut && result.exitCode >= 0)) {
    const code = result.exitCode
    if (code == null || code === -1) return `${result.output}\n\n[COMMAND COMPLETED]\nExit Code: unknown`
    const status = code === 0 ? '[COMMAND COMPLETED]' : '[COMMAND FAILED]'
    return `${result.output}\n\n${status}\nExit Code: ${code}`
  }
  if (!result.timedOut) return `${result.output}\n\n[COMMAND COMPLETION UNCONFIRMED]`
  // Put the timeout guidance right after the status line so the AI sees the
  // verdict before reading the follow-up advice.
  return `${result.output}\n\n[COMMAND TIMED OUT]\n\n`
    + `⚠️ The command did not finish within the timeout and may still be running.\n`
    + `Do not resend the same command.\n`
    + `• If the output shows progress (percentages, scrolling filenames, etc.) → use collect_output to keep waiting\n`
    + `• If the output shows a password/confirmation prompt → use send_terminal_key to respond\n`
    + `• If the command is stuck and unresponsive → use interrupt_command to cancel`
}

// A start rejected because the previous execution still owns the session must
// tell the model how to proceed, not just that it failed — otherwise the model
// can only guess between retrying (futile while busy) and giving up.
function busyOrError(prefix: string, e: any): string {
  const message = String(e?.message ?? e)
  if (message.includes('session is busy')) {
    return '[COMMAND NOT STARTED: session is busy with a previous execution]\n\n'
      + `⚠️ An earlier command may still be running in the terminal.\n`
      + `Do not resend this command yet.\n`
      + `• If the previous command is still producing output → use collect_output to keep waiting for it\n`
      + `• If it is stuck → use interrupt_command to cancel it, then retry`
  }
  return `[${prefix}: ${message}]`
}

function getShellName(path?: string): string {
  if (!path) return 'Unknown'
  const lower = path.toLowerCase()
  if (lower.includes('pwsh')) return 'PowerShell'
  if (lower.includes('powershell')) return 'Windows PowerShell'
  if (lower.includes('bash')) return 'Bash'
  if (lower.includes('zsh')) return 'Zsh'
  if (lower.includes('fish')) return 'Fish'
  if (lower.includes('cmd')) return 'CMD'
  if (lower.includes('sh')) return 'Sh'
  return path.split(/[\\/]/).pop() || 'Unknown'
}

/**
 * Shell-specific suffix: appended to system rules dynamically (NOT cached).
 * Lightweight enough that it doesn't significantly impact cache efficiency.
 */
function getShellGuidance(shellPath?: string, isWindowsShell?: boolean, isWindowsOpenSSH?: boolean): string {
  if (isWindowsOpenSSH) {
    return '\n\nThe first listed panel with an active session is a Windows OpenSSH remote. Its shell could be CMD or PowerShell — determine which first (e.g. run `echo %COMSPEC%` / `ver` for CMD, or `$PSVersionTable` for PowerShell), then use the matching syntax: CMD (dir, type, cd, wmic) or PowerShell (Get-ChildItem, Get-Content, Set-Location).'
  }
  if (isWindowsShell) {
    const isCmd = shellPath?.toLowerCase().includes('cmd')
    return isCmd
      ? '\n\nThe first listed panel with an active session is Windows CMD. Use CMD syntax (dir, cd, type, wmic, etc.).'
      : '\n\nThe first listed panel with an active session is Windows PowerShell. Use cmdlets like Get-ChildItem, Set-Location, Get-Content, etc.'
  }
  return '\n\nThe first listed panel with an active session is a Unix-like shell. Use standard Unix syntax (ls, cat, grep, find, etc.).'
}

/**
 * Whether the given panel is a Windows OpenSSH remote, as detected by the
 * backend from the SSH server identification string and reported via the
 * session:status event. Only meaningful once the connection is established.
 */
function isWindowsOpenSSHPanel(p: { sessionId: string | null } | undefined): boolean {
  if (!p?.sessionId) return false
  return useSessionStore().getRemoteOS(p.sessionId) === 'windows-openssh'
}

/**
 * Build the dynamic context header injected into the latest user message.
 * Carries current shell/terminal state WITHOUT polluting the system prompt.
 */
function buildDynamicContext(sessionId: string): string {
  const store = useAIStore()
  const panelStore = usePanelStore()

  const boundPanels = existingBoundPanelIds(sessionId)
  const panelIds = boundPanels.length > 0
    ? boundPanels
    : (() => {
        const activePanel = getActivePanel()
        return activePanel ? [activePanel.id] : []
      })()

  if (panelIds.length === 0) return ''

  // List every existing bound panel so the model sees the same associated set
  // as the sidebar. Panels without an active session stay visible but marked
  // unavailable instead of disappearing or being silently replaced.
  const panels: NonNullable<ReturnType<typeof panelStore.getPanel>>[] = []
  for (const id of panelIds) {
    const p = panelStore.getPanel(id)
    if (p) panels.push(p)
  }
  if (panels.length === 0) return ''

  const parts: string[] = []
  parts.push('AVAILABLE PANELS:')

  // Collect panels, dedupe titles with id suffix
  const titleCounts = new Map<string, number>()

  // First pass: count titles to detect duplicates
  for (const p of panels) {
    titleCounts.set(p.title, (titleCounts.get(p.title) || 0) + 1)
  }

  // Second pass: build display names
  const multiple = panels.length > 1
  let idx = 1
  for (const p of panels) {
    const prompt = p.config?.aiPrompt?.trim()
    const shellPath = panelShellPath(p)
    const shellName = shellPath
      ? getShellName(shellPath)
      : (p.type === 'ssh' ? (isWindowsOpenSSHPanel(p) ? 'SSH (Windows OpenSSH)' : prompt ? 'SSH' : 'SSH (Unix-like)') : 'Unknown')

    const displayName = titleCounts.get(p.title)! > 1
      ? `${p.title} (id: ${p.id})`
      : p.title

    const lineParts: string[] = []
    lineParts.push(`  ${idx}. "${displayName}" [${winRMShellLabel(p) || shellName}]`)

    if (p.type === 'ssh' && p.config) {
      lineParts.push(` [SSH: ${p.config.user}@${p.config.host}:${p.config.port}]`)
    }
    if (!p.sessionId) lineParts.push(' (no active session)')
    // Quote multiline instructions so they cannot create another panel entry.
    if (prompt) lineParts.push(` Panel instructions: ${JSON.stringify(prompt)}`)

    parts.push(lineParts.join(''))
    idx++
  }

  if (panels.some(p => p && winRMShellLabel(p))) {
    parts.push('For WinRM, use syntax and cmdlets supported by the selected panel’s Windows PowerShell version. Do not assume versions match across panels. On 2.0 avoid newer cmdlets such as Get-CimInstance and ConvertFrom-Json.')
  }

  // Every attached panel is a terminal the model can drive directly via the
  // `panel` tool argument. Require an explicit target instead of relying on an
  // implicit default panel, so the model never assumes a target that differs
  // from what runtime resolution would pick.
  if (multiple) {
    parts.push('\nMultiple terminals are attached. Always pass the target panel\'s exact title as "panel"; a panel marked "(no active session)" cannot be targeted.')
  }

  parts.push('\n' + '='.repeat(40))

  // Associated panel set changed: a previously used panel is no longer bound.
  // There is no single implicit "now targeting" panel — every tool call picks
  // its target explicitly via the `panel` argument — so just point the model
  // back at the refreshed list.
  const lastCtx = store.peekRuntime(sessionId)?.lastPanelContext
  if (lastCtx && boundPanels.length > 0 && !boundPanels.includes(lastCtx.panelId)) {
    parts.push('\n【NOTICE】The set of associated panels changed: a previously used panel is no longer attached. Re-read AVAILABLE PANELS above and pass the target panel\'s exact title as "panel".')
  }

  return parts.join('\n')
}

/**
 * Build the system prompt: static rules from store + lightweight shell guidance.
 * Dynamic context (shell banner, switch notices) goes into the user message.
 */
function buildSystemPrompt(sessionId?: string): string {
  const store = useAIStore()
  const activePanel = getSessionActivePanel(sessionId)
  const shellPath = panelShellPath(activePanel)
  const isWindowsShell = !!shellPath && (
    shellPath.toLowerCase().includes('powershell') ||
    shellPath.toLowerCase().includes('pwsh') ||
    shellPath.toLowerCase().includes('cmd')
  )
  const isWindowsOpenSSH = isWindowsOpenSSHPanel(activePanel)
  // An unidentified SSH or serial device may have its own CLI instead of a Unix shell.
  const guidance = activePanel?.config?.aiPrompt?.trim() && !shellPath && !isWindowsOpenSSH
    ? '\n\nUse the target panel’s device-specific command syntax. Do not assume a Unix shell.'
    : getShellGuidance(shellPath, isWindowsShell, isWindowsOpenSSH)
  return store.systemPrompt + guidance + buildSkillIndex()
}

/**
 * L1 skill index: name + description of enabled skills, appended to the system
 * prompt so the model knows which skills exist (to invoke or avoid duplicating).
 */
function buildSkillIndex(): string {
  const skillStore = useSkillStore()
  const list = skillStore.enabledSkills.filter(s => s.modelInvocable)
  if (list.length === 0) return ''
  const lines = list.map(s => `- /${s.name}: ${s.description}`).join('\n')
  return `\n\nAVAILABLE SKILLS (when one matches the task, call the use_skill tool with its name to load its full instructions before acting; do NOT duplicate an existing one with save_skill):\n${lines}`
}

export async function compactConversation(): Promise<'compacted' | 'noop' | 'failed' | 'busy'> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return 'noop'
  const rt = store.getRuntime(sessionId)
  if (rt.isRunning || rt.pendingCommand || rt.pendingQuestion) return 'busy'
  store.clearFailedRequest(sessionId)
  const revision = rt.contextRevision
  const stoppedAt = rt.stopRevision
  const isCurrent = () => store.hasSession(sessionId) && store.getRuntime(sessionId) === rt
    && rt.contextRevision === revision && rt.stopRevision === stoppedAt
  const prior = store.contextSummaryFor(sessionId)
  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'compacting'
  rt.contextStats = null
  try {
    const configuration = captureChatConfiguration()
    const remoteTools = await loadRemoteMCPTools()
    const result = await prepareAgentContext(buildSystemPrompt(sessionId), [...AVAILABLE_TOOLS, ...remoteTools.map(toAgentToolEntry)],
      false, isCurrent, configuration?.model, true, sessionId)
    return result.failed ? 'failed' : store.contextSummaryFor(sessionId) !== prior ? 'compacted' : 'noop'
  } finally {
    if (rt.status === 'compacting') {
      rt.isRunning = false
      rt.status = 'thinking'
    }
  }
}

/**
 * Run one user turn (plus the autonomous tool loop that follows it).
 *
 * `attachments` are the images / text files the user attached in the sidebar.
 * They are validated by the caller (services/attachments.ts) and forwarded to
 * the model unchanged — uniTerm does not interpret them itself.
 */
export async function runAgent(userInput: string, skillName?: string, skillBody?: string, commandBody?: string, attachments?: AIAttachment[], resume?: {
  configuration: ReturnType<typeof captureChatConfiguration>
  system: string
  messages: Array<Record<string, unknown>>
  remoteTools: Awaited<ReturnType<typeof loadRemoteMCPTools>>
  retry: { count: number; intervalSeconds: number }
  turnCount: number
}, targetSessionId?: string): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = targetSessionId ?? store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  // Bind the session to the active terminal on its first turn, then acquire
  // every associated terminal atomically. A conflict blocks the send before
  // any message is written; nothing is auto-unbound or retargeted.
  let panelScope = existingBoundPanelIds(sessionId)
  if (panelScope.length === 0) {
    const activePanel = getActivePanel()
    if (activePanel) {
      const owner = tabStore.getAIPanelOwner(activePanel.id)
      if (owner && owner !== sessionId) {
        return { blocked: [{ panelId: activePanel.id, ownerSessionId: owner }] }
      }
      store.replaceBoundPanelIds(sessionId, [activePanel.id])
      panelScope = [activePanel.id]
    }
  }
  if (!hasActiveSessionFor(sessionId)) {
    // No live terminal left for this session: release any lock retained while
    // it waited for confirmation instead of leaking it.
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try { tabStore.releaseAILocks(sessionId) } catch { /* ignore */ }
    }
    return
  }
  const lockResult = tabStore.acquireAILocks(sessionId, panelScope)
  if (!lockResult.ok) {
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try { tabStore.releaseAILocks(sessionId) } catch { /* ignore */ }
    }
    return { blocked: lockResult.conflicts }
  }
  store.clearLockNotice(sessionId)
  store.clearSessionCompleted(sessionId)

  const revision = rt.contextRevision
  const stoppedAt = rt.stopRevision
  const addSessionMessage = (msg: AIMessage): AIMessage => store.addMessage(msg, sessionId)
  store.clearFailedRequest(sessionId)
  // A menu change applies to the next run, never halfway through a tool loop.
  const configuration = resume?.configuration || captureChatConfiguration()
  const preferences = useSettingsStore().settings.ai
  const retry = resume?.retry || { count: normalizeAIRetryCount(preferences.retryCount), intervalSeconds: normalizeAIRetryInterval(preferences.retryIntervalSeconds) }

  // Auto-reject any pending command/question from previous turn
  if (userInput && rt.pendingCommand) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous command was cancelled.',
      tool_call_id: rt.pendingCommand.toolId
    })
    store.clearPendingCommand(sessionId)
  }
  if (userInput && rt.pendingQuestion) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous question was dismissed.',
      tool_call_id: rt.pendingQuestion.toolId
    })
    store.clearPendingQuestion(sessionId)
  }

  // A new user turn opens a fresh provenance window: output observed during
  // the previous turn must not keep gating commands in this one.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    resetObservedOutput(sessionId)
  }

  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'thinking'
  rt.contextStats = null
  rt.thinkingText = ''
  rt.thinkingStartedAt = 0

  // Record current panel context so buildDynamicContext can detect terminal switches
  const trackPanelId = panelScope[0] ?? getActivePanel()?.id
  if (trackPanelId) {
    const tp = panelStore.getPanel(trackPanelId)
    store.setLastPanelContext(trackPanelId, panelShellPath(tp) || '', sessionId)
  }

  // An attachment-only turn (paste a screenshot, hit send) is a valid user
  // message with no prose, so attachments count towards "there is something to
  // send" alongside text, skills and commands.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    const dynamicCtx = buildDynamicContext(sessionId)
    // skill/command body goes into _contextHeader (sent to model but hidden in UI); content keeps only raw user input
    let header = dynamicCtx || ''
    if (skillName && skillBody) {
      const skillCtx = `[Skill: ${skillName}]\n${skillBody}`
      header = header ? `${skillCtx}\n\n${header}` : skillCtx
      store.addSkillCard(skillName, 'explicit', sessionId)
    }
    if (commandBody) {
      const cmdCtx = `[Command]\n${commandBody}`
      header = header ? `${cmdCtx}\n\n${header}` : cmdCtx
    }
    let content = userInput
    if (!content && skillName) content = `请执行 skill「${skillName}」。`
    else if (!content && commandBody) content = `请执行命令。`
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'user',
      content,
      _contextHeader: header || undefined,
      attachments: attachments?.length ? attachments : undefined
    })
  }

  let streamedText = ''
  let requestId = ''
  let activeAssistantMsg: AIMessage | null = null
  let turnThinkingStart = 0
  let unsubToken: (() => void) | null = null
  let unsubThinking: (() => void) | null = null
  let unwatchRun: (() => void) | null = null

  const isCurrent = () => store.hasSession(sessionId) && store.getRuntime(sessionId) === rt
    && rt.contextRevision === revision && rt.stopRevision === stoppedAt

  function finalizeThinkingDuration(msg: AIMessage) {
    if (turnThinkingStart && msg.thinking && !msg.thinkingDurationMs) {
      msg.thinkingDurationMs = Date.now() - turnThinkingStart
    }
    turnThinkingStart = 0
  }
  function cleanupStreamListeners() {
    unsubToken?.()
    unsubToken = null
    unsubThinking?.()
    unsubThinking = null
    unwatchRun?.()
    unwatchRun = null
    if (rt.activeRequestId === requestId) rt.activeRequestId = ''
    rt.retryStatus = null
    activeAssistantMsg = null
  }

  // Each concurrent run registers its own token listener; events are matched
  // by requestId so background sessions stream independently.
  unsubToken = Events.On('ai:token', (ev) => {
    const data: any = ev.data
    if (!isCurrent() || rt.stopRequested || data?.requestId !== requestId) return
    if (activeAssistantMsg && data.text) {
      if (turnThinkingStart && activeAssistantMsg.thinking && !activeAssistantMsg.thinkingDurationMs) {
        finalizeThinkingDuration(activeAssistantMsg)
      }
      activeAssistantMsg.content += data.text
      streamedText += data.text
      rt.retryStatus = null
      rt.status = 'outputting'
    }
  })
  unwatchRun = watch(() => [rt.contextRevision, rt.stopRevision], (next, prev) => {
    if (isCurrent()) return
    if (requestId) CancelAIRequest(requestId).catch(() => {})
    if (store.hasSession(sessionId) && store.getRuntime(sessionId) === rt) {
      store.clearFailedRequest(sessionId)
      if (next[0] !== prev[0]) store.clearInterruptedRetry(sessionId)
      rt.isRunning = false
      rt.retryStatus = null
    }
  }, { flush: 'sync' })

  unsubThinking = Events.On('ai:thinking', (ev) => {
    const data: any = ev.data
    if (!isCurrent() || rt.stopRequested || data?.requestId !== requestId) return
    const text = data.text ?? ''
    if (!text) return
    rt.retryStatus = null
    rt.status = 'thinking'
    if (!turnThinkingStart) {
      turnThinkingStart = Date.now()
      rt.thinkingStartedAt = turnThinkingStart
    }
    rt.thinkingText += text
    if (activeAssistantMsg) {
      activeAssistantMsg.thinking = (activeAssistantMsg.thinking || '') + text
    }
  })

  try {
  // External MCP client tools: fetched once per run and merged into the tool
  // set. A failing/external server degrades to an empty list (see mcpTools).
  const remoteTools = resume?.remoteTools || await loadRemoteMCPTools()
  const mergedTools = [...AVAILABLE_TOOLS, ...remoteTools.map(toAgentToolEntry)]

  let turnCount = resume ? resume.turnCount - 1 : 0
  let compactionFailed = false
  const maxTurns = useSettingsStore().settings.ai.maxTurns ?? 20

  while (maxTurns === 0 || turnCount < maxTurns) {
    if (!isCurrent()) {
      cleanupStreamListeners()
      return
    }
    turnCount++

    if (rt.stopRequested) {
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: '[INTERRUPTED]'
      })
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Drain queued user messages at the turn boundary. They were already
    // rendered as user bubbles when submitted (pendingSend); promote them to
    // real turns by applying their stored skill/command headers. Reset
    // turnCount so the new instruction regains its full autonomous-turn budget.
    if (!resume && store.sessionQueuedMessages(sessionId).length > 0) {
      // Each drained message is a real user turn, so it starts a new
      // provenance window just like a fresh runAgent call.
      resetObservedOutput(sessionId)
      store.finalizePendingSend(sessionId)
      turnCount = 0
    }

    const assistantMsg = addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: ''
    })
    activeAssistantMsg = assistantMsg

    const toolUses: Array<{ id: string; name: string; input: Record<string, unknown> }> = []

    requestId = crypto.randomUUID()
    rt.activeRequestId = requestId
    streamedText = ''
    let requestSent = false
    let stopReason = ''
    let failure = { outputObserved: true, retriesExhausted: false }
    const chatOptions: any = {
      configuration,
      requestId,
      sessionId,
      retry,
      system: resume?.system || buildSystemPrompt(sessionId),
      messages: [],
      tools: mergedTools,
      onRetry: (status: { retryNumber: number; maxRetries: number; delaySeconds: number; error?: string }) => {
        if (!isCurrent()) return
        rt.retryStatus = status
        rt.status = 'retrying'
      },
      onRequestError: (status: typeof failure) => { failure = status },
      onStopReason: (reason: string) => { stopReason = reason },
      onChunk: (chunk: string) => {
        if (!isCurrent() || rt.stopRequested) return
        if (streamedText) return // already handled by ai:token events
        assistantMsg.content += chunk
      },
      onToolUse: (tu: { id: string; name: string; input: Record<string, unknown> }) => {
        if (!isCurrent() || rt.stopRequested) return
        toolUses.push(tu)
      }
    }
    try {
      rt.status = 'thinking'
      rt.retryStatus = null
      store.clearInterruptedRetry(sessionId)
      const prepared: Awaited<ReturnType<typeof prepareAgentContext>> = resume ? { messages: resume.messages, failed: false }
        : await prepareAgentContext(chatOptions.system, mergedTools, compactionFailed, isCurrent, configuration?.model, false, sessionId)
      resume = undefined
      compactionFailed ||= prepared.failed
      if (!isCurrent() || rt.stopRequested) throw new ChatCancelledError()
      // Freeze the failed call's input, not a new user turn or previously executed tools.
      chatOptions.messages = JSON.parse(JSON.stringify(prepared.messages))
      requestSent = true
      await chat(chatOptions)
      if (!isCurrent()) { cleanupStreamListeners(); return }
      rt.retryStatus = null
      // Preserve raw API message blocks for conversation history
      if (chatOptions._rawApiMsg) {
        assistantMsg._rawApiMsg = chatOptions._rawApiMsg
      }
      // Record normalized token usage (real or estimated fallback) on both
      // the assistant message and the session cumulative summary.
      const turnUsage = (chatOptions as any)._usage
      if (turnUsage) {
        assistantMsg.usage = turnUsage
        store.recordSessionUsage(sessionId, turnUsage, true)
      }
      // Backfill thinking if live ai:thinking events were missed
      const thinkingFromResponse = (chatOptions as any)._thinkingText as string | undefined
      if (thinkingFromResponse && !assistantMsg.thinking) {
        assistantMsg.thinking = thinkingFromResponse
        if (!rt.thinkingText.includes(thinkingFromResponse)) {
          rt.thinkingText += thinkingFromResponse
        }
      }
      // Stamp duration if the turn ended without visible output tokens
      finalizeThinkingDuration(assistantMsg)
      if (!rt.stopRequested && stopReason === 'max_tokens') {
        throw new Error('Model output was truncated at the token limit. Ask for a shorter response or split the task.')
      }
      if (!rt.stopRequested && stopReason === 'tool_use' && toolUses.length === 0) {
        throw new Error('The model requested a tool but returned no tool call. Check the server tool calling configuration.')
      }
      // Save immediately so the complete assistant content and raw API message are persisted
      store.doSave(sessionId ?? undefined)
    } catch (e: any) {
      if (!isCurrent()) {
        cleanupStreamListeners()
        return
      }
      const errMsg = e.message ?? String(e)
      const partialText = assistantMsg.content
      // Convert the failed assistant placeholder to a display-only tool message.
      // This keeps the error visible in the UI without polluting the API conversation.
      assistantMsg.role = 'tool'
      if (e instanceof ChatCancelledError || rt.stopRequested) {
        assistantMsg.content = '[INTERRUPTED]'
      } else if (e instanceof ChatTimeoutError) {
        assistantMsg.content = '[TIMEOUT]'
      } else {
        assistantMsg.content = `[Error: ${errMsg}]`
      }
      if (partialText) assistantMsg.content = `${partialText}\n\n${assistantMsg.content}`
      delete assistantMsg._rawApiMsg
      delete assistantMsg.tool_calls
      if (requestSent && !(e instanceof ChatCancelledError) && !rt.stopRequested) {
        const snapshot = { configuration, system: chatOptions.system, messages: chatOptions.messages, remoteTools, retry, turnCount }
        const retryRequest = async () => {
          if (rt.failedRequest?.retry !== retryRequest || !isCurrent() || rt.isRunning || rt.pendingCommand || rt.pendingQuestion) return
          await runAgent('', undefined, undefined, undefined, undefined, snapshot, sessionId)
        }
        rt.failedRequest = {
          partialOutput: failure.outputObserved || !!partialText || !!assistantMsg.thinking,
          exhausted: failure.retriesExhausted,
          retry: retryRequest,
        }
      }
      store.setDebugInfo(store.conversationFor(sessionId), errMsg, sessionId)
      // The placeholder was saved before the request. Persist the failure
      // immediately too, otherwise the last failed turn stays blank on disk.
      store.doSave(sessionId ?? undefined)
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (rt.stopRequested) {
      // Cancel any tool calls that were received but not executed
      const cancelledIds = new Set<string>()
      const rawContent = assistantMsg._rawApiMsg?.content
      if (Array.isArray(rawContent)) {
        for (const block of rawContent) {
          if (block.type === 'tool_use' && !cancelledIds.has(block.id)) {
            addSessionMessage({
              id: `msg-${Date.now()}`,
              role: 'tool',
              content: 'Command was cancelled by user (Stop).',
              tool_call_id: block.id
            })
            cancelledIds.add(block.id)
          }
        }
      }
      // If no tool calls were pending, the user stopped during text generation.
      // Replace the partial assistant message with a clean stop notice.
      if (cancelledIds.size === 0) {
        assistantMsg.role = 'tool'
        assistantMsg.content = '[INTERRUPTED]'
        delete assistantMsg._rawApiMsg
        delete assistantMsg.tool_calls
      }
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Enforce single tool call.
    //
    // When the model answers with parallel tool calls, only the first one is
    // executed. The dropped ones stay in assistantMsg._rawApiMsg but never
    // receive a tool_result, which leaves a *dangling* tool_use in the stored
    // session. contextGroups() (aiContext.ts) treats an invocation without a
    // result as unresolved and keeps its group open, so it swallows the whole
    // remaining transcript into a single group. compactionCut() cannot trim
    // that group ("the newest meaningful group is always retained"), so the
    // request stays over budget every turn and the oversized tool results in
    // it get stubbed — the conversation effectively loses its history.
    //
    // Record a tool_result for every dropped call so the stored history stays
    // consistent — same shape as the stopRequested path above.
    if (toolUses.length > 1) {
      for (const skipped of toolUses.slice(1)) {
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: '[Skipped: uniTerm executes one tool call per turn.]',
          tool_call_id: skipped.id
        })
      }
      toolUses.splice(1)
    }

    // Store tool calls in the message for UI confirmation
    if (toolUses.length > 0) {
      assistantMsg.tool_calls = toolUses.map(tu => ({
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }))
    }

    if (!assistantMsg.content && toolUses.length === 0) {
      assistantMsg.content = '[No response received from the model. Check your API settings and network connection.]'
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (toolUses.length === 0) {
      // If the user queued messages while the model was responding, don't end —
      // continue looping so the next iteration drains and processes them.
      if (store.sessionQueuedMessages(sessionId).length > 0) {
        continue
      }
      rt.isRunning = false
      if (!rt.stopRequested) store.markSessionCompleted(sessionId)
      cleanupStreamListeners()
      return
    }

    // Process exactly one tool call
    const tu = toolUses[0]

    // Surface a malformed tool_use back to the model instead of executing it.
    // Returns true if the caller should `continue` (skip this iteration).
    function handleInvalidInput(reason: string): true {
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: `[Error: invalid ${tu.name} input — ${reason}]. Retry with the documented JSON shape.`,
        tool_call_id: tu.id
      })
      return true
    }

    if (tu.name === 'execute_command') {
      let validated: ExecuteCommandInput
      try {
        validated = validateExecuteCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      // Honor the model-provided timeout as-is (no clamping); the validator
      // falls back to 60s when the argument is missing or invalid.
      const timeoutMs = validated.timeout_ms
      const headLines = validated.head_lines
      const tailLines = validated.tail_lines
      const risk = await getRisk(tu)
      const echoed = commandEchoesObservedOutput(command, sessionId)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel,
          timeout: timeoutMs,
          headLines,
          tailLines
        }, sessionId)
        rt.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        rt.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await executeCommand(command, timeoutMs, headLines, tailLines, () => !isCurrent() || rt.stopRequested, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        if (result.cancelled || rt.stopRequested) {
          addSessionMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          rt.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output, command, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(formatExecuteResult(result)),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error executing command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'start_command') {
      let validated: StartCommandInput
      try {
        validated = validateStartCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      const risk = await getRisk(tu)
      const echoed = commandEchoesObservedOutput(command, sessionId)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel
        }, sessionId)
        rt.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        rt.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await startCommand(command, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, command, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(command started)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error starting command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'capture_terminal') {
      try {
        const tailLines = nonNegativeLines(tu.input.tail_lines, 200, 'tail_lines')
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await captureTerminal(tailLines, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(terminal is empty)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error capturing terminal: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'collect_output') {
      // Honor the model-provided timeout as-is (no clamping); `|| 30` falls
      // back to 30s when the argument is missing or invalid.
      const timeoutMs = positiveMilliseconds(tu.input.timeout_ms, 30000)
      try {
        const headLines = nonNegativeLines(tu.input.head_lines, 100, 'head_lines')
        const tailLines = nonNegativeLines(tu.input.tail_lines, 300, 'tail_lines')
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await collectOutput(timeoutMs, headLines, tailLines, () => !isCurrent() || rt.stopRequested, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        if (rt.stopRequested) {
          addSessionMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          rt.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(formatExecuteResult(result)),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error collecting output: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'send_terminal_key') {
      let validated: SendTerminalKeyInput
      try {
        validated = validateSendTerminalKeyInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const input = validated.input
      const control = validated.control
      const sendEnter = validated.send_enter
      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await sendTerminalKey(
          input,
          control,
          sendEnter,
          panelTitle,
          panelScope
        )
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(input sent)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending terminal input: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'interrupt_command') {
      try {
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        // Close the backend watcher (frees the session busy lock) before
        // killing the foreground process: after Ctrl+C the shell acknowledgement
        // never prints, so the watcher alone would hold the lock until the TTL.
        await interruptJob(panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        const result = await sendTerminalKey(undefined, 'ctrl_c', true, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || 'Sent Ctrl+C to interrupt the running command.'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending Ctrl+C: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'ask_user') {
      let validated: AskUserInput
      try {
        validated = validateAskUserInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const question = validated.question
      const header = validated.header
      const options = validated.options
      const multiSelect = validated.multiSelect

      store.setPendingQuestion({
        messageId: assistantMsg.id,
        toolId: tu.id,
        question,
        header,
        options,
        multiSelect,
      }, sessionId)
      assistantMsg.tool_calls = [{
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }]
      rt.status = 'confirming'
      rt.isRunning = false
      cleanupStreamListeners()
      return
    } else if (tu.name === 'save_skill') {
      let validated: SaveSkillInput
      try {
        validated = validateSaveSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const description = validated.description
      const body = validated.body
      try {
        rt.status = 'executing'
        const skillStore = useSkillStore()
        await skillStore.saveByAgent(name, description, body)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Skill saved: ${name}] The user can now invoke it with /${name}.`,
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error saving skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'use_skill') {
      let validated: UseSkillInput
      try {
        validated = validateUseSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      try {
        const skillStore = useSkillStore()
        const meta = skillStore.skills.find(s => s.name === name)
        if (!meta) throw new Error(`skill "${name}" not found`)
        if (!meta.enabled) throw new Error(`skill "${name}" is disabled`)
        if (!meta.modelInvocable) throw new Error(`skill "${name}" is not model-invocable; the user must run it manually via /${name}`)
        const body = await skillStore.getBody(name)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        const files = await ListSkillFiles(name)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        store.addSkillCard(name, 'auto', sessionId)
        const manifest = [
          body,
          files.references.length ? `\n\nREFERENCES:\n${files.references.map((f: string) => `- ${f}`).join('\n')}` : '',
          files.scripts.length ? `\n\nSCRIPTS:\n${files.scripts.map((f: string) => `- ${f}`).join('\n')}` : '',
        ].join('')
        noteObservedOutput(manifest, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill loaded: ${name}]\n${manifest}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error loading skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'read_skill_file') {
      let validated: ReadSkillFileInput
      try {
        validated = validateReadSkillFileInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const path = validated.path
      try {
        const content = await GetSkillFile(name, path)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(content, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill file: ${name}/${path}]\n${content}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error reading skill file: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (isRemoteMCPTool(tu.name)) {
      // External MCP client tool: route straight to the Go manager. Arguments
      // are passed through as the model supplied them; no terminal/risk gating.
      try {
        const result = await callRemoteMCPTool(tu.name, tu.input as Record<string, unknown>)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result || `[${tu.name} returned no output]`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error calling ${tu.name}: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    }
  }

  // Max turns reached - prompt user to continue
  if (turnCount >= maxTurns) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: maxTurnsReachedPlaceholder(maxTurns),
      needsContinue: true
    })
  }

  cleanupStreamListeners()
  rt.isRunning = false
  if (!rt.stopRequested) store.markSessionCompleted(sessionId)
  store.doSave(sessionId ?? undefined)
  } finally {
    cleanupStreamListeners()
    // Waiting for confirmation/question keeps the session running and its
    // terminal locks held; every other exit releases them.
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try {
        tabStore.releaseAILocks(sessionId)
      } catch { /* ignore */ }
    }
  }
}


export async function continueAgent(): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const lastMsg = store.messages[store.messages.length - 1]
  if (lastMsg?.needsContinue) {
    store.messages.pop()
  }
  return runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId)
}

export async function approveTool(_messageId: string): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const cmd = rt.pendingCommand
  if (!cmd) return

  if (!hasActiveSessionFor(sessionId)) {
    store.clearPendingCommand(sessionId)
    rt.isRunning = false
    useTabStore().releaseAILocks(sessionId)
    return
  }

  const panelScope = existingBoundPanelIds(sessionId)
  const addSessionMessage = (msg: AIMessage): AIMessage => store.addMessage(msg, sessionId)
  store.clearPendingCommand(sessionId)
  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'executing'

  try {
    if (cmd.toolName === 'start_command') {
      const result = await startCommand(cmd.command, cmd.panel, panelScope)
      noteObservedOutput(result.output, cmd.command, sessionId)
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(result.output || '(command started)'),
        tool_call_id: cmd.toolId
      })
    } else {
      const result = await executeCommand(
        cmd.command,
        cmd.timeout,
        cmd.headLines,
        cmd.tailLines,
        () => rt.stopRequested || !store.hasSession(sessionId),
        cmd.panel,
        panelScope
      )
      noteObservedOutput(result.output, cmd.command, sessionId)
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(formatExecuteResult(result)),
        tool_call_id: cmd.toolId
      })
    }
  } catch (e: any) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: `[Error executing command: ${e.message ?? e}]`,
      tool_call_id: cmd.toolId
    })
  }
  rt.isRunning = false
  return runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId)
}

export function rejectTool(_messageId: string) {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const cmd = rt.pendingCommand
  if (!cmd) return

  store.clearPendingCommand(sessionId)

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: 'User rejected this command.',
    tool_call_id: cmd.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}

export function answerQuestion(selectedLabels: string[], customText?: string) {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const q = rt.pendingQuestion
  if (!q) return

  store.clearPendingQuestion(sessionId)

  // Structured but model-readable: the answered question form is rebuilt in
  // the UI from this tool result, so the payload must stay parseable.
  const payload: Record<string, unknown> = {}
  if (selectedLabels.length) payload.selectedLabels = selectedLabels
  if (customText !== undefined && customText.trim() !== '') payload.customText = customText.trim()
  const answer = `User answered: ${JSON.stringify(payload)}`

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: answer,
    tool_call_id: q.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}

export function dismissQuestion() {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const q = rt.pendingQuestion
  if (!q) return

  store.clearPendingQuestion(sessionId)

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: 'User dismissed this question.',
    tool_call_id: q.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}
