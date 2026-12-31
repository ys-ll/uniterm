import { describe, expect, it } from 'vitest'
import {
  shouldAutoSwitchToFiles,
  supportsCompanionFileSidebar,
  type AutoSwitchFilesContext,
} from './autoSwitchFiles'

function makeCtx(overrides: Partial<AutoSwitchFilesContext> = {}): AutoSwitchFilesContext {
  return {
    enabled: true,
    config: { type: 'ssh' },
    filesTabVisible: true,
    filesDockLocation: 'sidebar',
    sidebarVisible: true,
    narrowLayout: false,
    ...overrides,
  }
}

describe('supportsCompanionFileSidebar', () => {
  it('accepts ssh (sftp/scp/default), wsl, local, and container-exec', () => {
    expect(supportsCompanionFileSidebar({ type: 'ssh' })).toBe(true)
    expect(supportsCompanionFileSidebar({ type: 'ssh', fileTransferProto: 'sftp' })).toBe(true)
    expect(supportsCompanionFileSidebar({ type: 'ssh', fileTransferProto: 'scp' })).toBe(true)
    expect(supportsCompanionFileSidebar({ type: 'wsl' })).toBe(true)
    expect(supportsCompanionFileSidebar({ type: 'local' })).toBe(true)
    expect(supportsCompanionFileSidebar({ type: 'container-exec' })).toBe(true)
  })

  it('rejects ssh with fileTransferProto none and non-file connection types', () => {
    expect(supportsCompanionFileSidebar({ type: 'ssh', fileTransferProto: 'none' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'rdp' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'vnc' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'telnet' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'serial' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'database' })).toBe(false)
    expect(supportsCompanionFileSidebar({ type: 'k8s' })).toBe(false)
    expect(supportsCompanionFileSidebar(undefined)).toBe(false)
  })
})

describe('shouldAutoSwitchToFiles', () => {
  it('returns true when enabled and all preconditions hold', () => {
    expect(shouldAutoSwitchToFiles(makeCtx())).toBe(true)
    expect(shouldAutoSwitchToFiles(makeCtx({ config: { type: 'wsl' } }))).toBe(true)
  })

  it('returns false when disabled (default behavior)', () => {
    expect(shouldAutoSwitchToFiles(makeCtx({ enabled: false }))).toBe(false)
  })

  it('returns false when sidebar is collapsed or in narrow layout', () => {
    expect(shouldAutoSwitchToFiles(makeCtx({ sidebarVisible: false }))).toBe(false)
    expect(shouldAutoSwitchToFiles(makeCtx({ narrowLayout: true }))).toBe(false)
  })

  it('returns false when files tab is hidden or docked outside the left sidebar', () => {
    expect(shouldAutoSwitchToFiles(makeCtx({ filesTabVisible: false }))).toBe(false)
    expect(shouldAutoSwitchToFiles(makeCtx({ filesDockLocation: 'right' }))).toBe(false)
    expect(shouldAutoSwitchToFiles(makeCtx({ filesDockLocation: 'bottom' }))).toBe(false)
  })

  it('returns false for non-file-capable connections', () => {
    expect(shouldAutoSwitchToFiles(makeCtx({ config: { type: 'rdp' } }))).toBe(false)
    expect(shouldAutoSwitchToFiles(makeCtx({ config: { type: 'ssh', fileTransferProto: 'none' } }))).toBe(false)
  })
})
