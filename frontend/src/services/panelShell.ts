import { reactive } from 'vue'
import type { Panel } from '../types/workspace'

// WinRM always starts powershell.exe, regardless of the local shell setting.
export function panelShellPath(panel?: Pick<Panel, 'type' | 'config'> | null): string | undefined {
  if (panel?.type === 'winrm' || panel?.config?.type === 'winrm') return 'powershell.exe'
  return panel?.config?.shellPath
}

// Live connection metadata only: never persist versions with saved profiles.
const versions = reactive(new Map<string, string>())

export function updateWinRMVersion(id: string, version?: string) {
  if (!id) return
  if (typeof version === 'string' && /^\d{1,3}\.\d{1,3}$/.test(version)) versions.set(id, version)
  else versions.delete(id)
}

export function winRMShellLabel(panel: Pick<Panel, 'type' | 'config' | 'sessionId'>): string {
  if (panel.type !== 'winrm' && panel.config?.type !== 'winrm') return ''
  const version = panel.sessionId && versions.get(panel.sessionId)
  return version ? `WinRM · Windows PowerShell ${version}` : 'WinRM · Windows PowerShell'
}
