// MCP (external AI agents) frontend types.

// Connect requests establish a trust relationship; exec requests approve a
// one-off command. The backend sends `kind`; older payloads are inferred from
// `command` being empty.
export type MCPApprovalKind = 'connect' | 'exec'

export interface MCPApprovalTarget {
  name: string
  type?: string
  host?: string
  port?: number
  user?: string
}

export interface MCPApprovalRequest {
  id: string
  kind?: MCPApprovalKind
  client: string
  connection?: string
  command?: string
  target?: MCPApprovalTarget | null
  // Every target of a batch connect request (one approval covering all of
  // them); the dialog renders the list when it holds more than one entry.
  targets?: MCPApprovalTarget[] | null
  // Agent-supplied context; informational only, never a safety signal.
  purpose?: string
  // Computed locally by uniTerm from the command, not from purpose.
  // Empty string = connect-style request with no computed risk (backend
  // always sends the key); the UI omits the badge when it is falsy.
  risk?: '' | 'read' | 'write' | 'dangerous'
  createdAt?: number
  // Authoritative backend approval timeout in milliseconds; combined with
  // createdAt it drives the dialog countdown clock.
  timeoutMs?: number
  // Whether an "always allow" choice can be remembered for this request.
  // False for connection approvals and dangerous commands.
  cacheable?: boolean
}

export interface MCPStatus {
  running: boolean
  port: number
  // Actual bind host reported by the backend while running.
  bindHost?: string
  allowRemote?: boolean
  // Why the listener failed to start (port in use, permission, ...).
  lastError?: string
}

// One token row shown in settings (hash never leaves the backend).
export interface MCPTokenView {
  name: string
  // "" / "full" = all tools; "read" = read-only tools only.
  scope?: string
}

// Mirrors Go store.MCPSettings — lives in local_state.json (per device),
// never in synced settings.
export interface MCPSettings {
  enabled: boolean
  allowRemote?: boolean
  port?: number
  policy?: string
  execMode?: string
  focusNewTab?: boolean
  // Temporarily keep the app window topmost and bring it forward on approval
  // requests. Defaults to true.
  focusOnApproval?: boolean
  maxConcurrentCommands?: number
  // Host header allowlist for remote mode (hostnames / *.example.com).
  allowedHosts?: string[]
  // Extra browser Origin values accepted besides same-origin requests.
  allowedOrigins?: string[]
}

export const DEFAULT_MCP_SETTINGS: MCPSettings = {
  enabled: false,
  allowRemote: false,
  policy: 'confirm_write',
  execMode: 'background',
  focusNewTab: false,
  focusOnApproval: true,
  maxConcurrentCommands: 8,
  allowedHosts: [],
  allowedOrigins: [],
}
