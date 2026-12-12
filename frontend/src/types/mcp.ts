// MCP (external AI agents) frontend types.

export interface MCPApprovalRequest {
  id: string
  client: string
  connection?: string
  command?: string
  // Agent-supplied context; informational only, never a safety signal.
  purpose?: string
  // Computed locally by uniTerm from the command, not from purpose.
  // Empty string = connect-style request with no computed risk (backend
  // always sends the key); the UI omits the badge when it is falsy.
  risk?: '' | 'read' | 'write' | 'dangerous'
  createdAt?: number
}

export interface MCPStatus {
  running: boolean
  port: number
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
  maxConcurrentCommands?: number
}

export const DEFAULT_MCP_SETTINGS: MCPSettings = {
  enabled: false,
  allowRemote: false,
  policy: 'confirm_write',
  execMode: 'background',
  focusNewTab: false,
  maxConcurrentCommands: 8,
}
