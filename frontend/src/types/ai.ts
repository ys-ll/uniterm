export type ExecutionMode = 'confirm_all' | 'confirm_write' | 'confirm_dangerous' | 'bypass'

export type AIAgentStatus = 'thinking' | 'outputting' | 'executing' | 'confirming' | 'compacting' | 'retrying'

export type AIReasoningEffort = 'default' | 'low' | 'medium' | 'high' | 'xhigh' | 'max'

export interface AIReasoningPreference {
  reasoningEffort: AIReasoningEffort
}

export interface AILocalState {
  activeModelId: string
  // Selected model name within a multi-model configuration; absent falls back
  // to the configuration's first model.
  activeModelName?: string
  modelPreferences: Record<string, AIReasoningPreference>
}

export interface ToolCall {
  id: string
  type: 'function'
  function: {
    name: string
    arguments: string
  }
}

export interface ToolResult {
  tool_call_id: string
  role: 'tool'
  content: string
}

export interface PendingTool {
  id: string
  name: string
  arguments: Record<string, unknown>
  dangerous: boolean
}

export type AIAttachmentKind = 'image' | 'text'

/**
 * An image or text-file the user attached to a user message.
 *
 * `data` holds raw base64 for images (no `data:` prefix — that is the shape
 * every upstream protocol wants) and the verbatim file contents for text
 * files. It is persisted with the session so attachments keep working across
 * turns and survive a restart. Never write it to a log.
 */
export interface AIAttachment {
  id: string
  kind: AIAttachmentKind
  name: string
  mime: string
  size: number
  data: string
}

export interface AITokenUsage {
  inputTokens: number
  outputTokens: number
  cacheReadTokens?: number
  cacheWriteTokens?: number
  reasoningTokens?: number
  totalTokens: number
  estimated?: boolean
}

export interface AISessionUsageSummary {
  inputTokens: number
  outputTokens: number
  cacheReadTokens?: number
  cacheWriteTokens?: number
  reasoningTokens?: number
  totalTokens: number
  requestCount: number
  estimatedCount?: number
  lastRequestInputTokens?: number
  lastRequestOutputTokens?: number
  lastRequestEstimated?: boolean
}

export interface AIMessage {
  id: string
  role: 'user' | 'assistant' | 'tool'
  content: string
  thinking?: string   // reasoning/thinking text streamed by the model (collapsible in UI)
  createdAt?: number           // epoch ms when the message was created
  thinkingDurationMs?: number  // how long the model's thinking lasted (assistant)
  _rawApiMsg?: Record<string, unknown>  // exact message from API, passed back verbatim
  _contextHeader?: string  // dynamic context prepended in API requests but hidden in UI
  attachments?: AIAttachment[]  // user-message attachments forwarded to the model
  usage?: AITokenUsage          // normalized token usage for this assistant turn
  tool_calls?: ToolCall[]
  tool_call_id?: string
  pendingTools?: PendingTool[]
  needsContinue?: boolean  // UI-only: max turns reached, prompt user to continue
  skillName?: string       // 显式调用的 skill 名（对话卡片渲染用）
  skillSource?: string     // 'explicit' | 'auto'
  commandName?: string     // 显式调用的 command 名（对话卡片渲染用）
  commandArgs?: string
  pendingSend?: boolean    // queued while busy: rendered as a user bubble, promoted to a real turn at the next boundary
  pendingMeta?: {          // skill/command context carried by a pendingSend message, applied on drain
    skillName?: string
    skillBody?: string
    commandBody?: string
  }
}

// UI-only placeholder stored in an assistant message's content when the
// autonomous turn limit is reached. It follows the same pattern as
// [INTERRUPTED] / [TIMEOUT]: the store keeps a stable token and the message
// component translates it at render time, so the prompt follows the active
// UI language instead of freezing at generation time.
export const MAX_TURNS_REACHED_RE = /^\[MAX_TURNS_REACHED:(\d+)\]$/

export function maxTurnsReachedPlaceholder(maxTurns: number): string {
  return `[MAX_TURNS_REACHED:${maxTurns}]`
}

export type AISessionStatus = 'blank' | 'active' | 'running'

export interface AISession {
  id: string
  name: string
  createdAt: number
  updatedAt: number
  messages: AIMessage[]
  // Terminals associated with this conversation. The association survives
  // after a run ends (and across restarts) so the next turn re-locks the same
  // terminals; the runtime occupancy lock itself lives in tabStore.
  boundPanelIds?: string[]
  contextSummary?: AIContextSummary
  usageSummary?: AISessionUsageSummary
  // True while the name is still the auto-derived default (terminal label,
  // optionally combined with the first message) and may be re-composed by
  // the first user message. Cleared by manual rename or explicit naming.
  autoNamed?: boolean
}

export interface AIContextSummary {
  source?: 'manual'
  version: 1
  content: string
  throughMessageId: string
  createdAt: number
}
