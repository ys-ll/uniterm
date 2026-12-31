import type { ConnectionConfig } from '../types/session'
import type { PanelLocation } from '../stores/uiLayoutStore'
import { fileTransferDisabled } from './fileTransferUtils'

export interface AutoSwitchFilesContext {
  enabled: boolean
  config: Pick<ConnectionConfig, 'type' | 'fileTransferProto'> | undefined
  filesTabVisible: boolean
  filesDockLocation: PanelLocation
  sidebarVisible: boolean
  narrowLayout: boolean
}

// File sidebar supports ssh (unless file transfer is explicitly disabled via
// 'none'), wsl, local, and container-exec panels.
export function supportsCompanionFileSidebar(
  config: Pick<ConnectionConfig, 'type' | 'fileTransferProto'> | undefined,
): boolean {
  if (!config) return false
  if (config.type === 'ssh') return !fileTransferDisabled(config as ConnectionConfig)
  return config.type === 'wsl' || config.type === 'local' || config.type === 'container-exec'
}

// Decide whether opening a connection should automatically switch the left
// sidebar to the Files view. Requires explicit opt-in, a file-capable
// connection, a visible Files tab docked in the left sidebar, an open sidebar,
// and non-narrow layout (narrow layout auto-collapses the sidebar on connect).
export function shouldAutoSwitchToFiles(ctx: AutoSwitchFilesContext): boolean {
  if (!ctx.enabled) return false
  if (ctx.narrowLayout || !ctx.sidebarVisible) return false
  if (!ctx.filesTabVisible) return false
  if (ctx.filesDockLocation !== 'sidebar') return false
  return supportsCompanionFileSidebar(ctx.config)
}
