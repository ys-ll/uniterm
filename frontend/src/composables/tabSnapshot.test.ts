import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.hoisted(() => {
  vi.stubGlobal('window', { matchMedia: () => ({ matches: false, addEventListener: () => {} }) })
  vi.stubGlobal('document', {
    createElement: () => ({}),
    documentElement: { dataset: {}, style: { setProperty: () => {}, removeProperty: () => {} } },
  })
  vi.stubGlobal('localStorage', { setItem: () => {}, removeItem: () => {} })
  vi.stubGlobal('getComputedStyle', () => ({ getPropertyValue: () => '' }))
})
vi.mock('@wailsio/runtime', () => ({ Events: { On: vi.fn(() => () => {}) } }))
vi.mock('../i18n', () => ({ setLocale: vi.fn() }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  LoadSettings: vi.fn(), SaveSettings: vi.fn(), LoadLocalState: vi.fn(), SaveLocalState: vi.fn(),
  LoadAIModels: vi.fn(), SaveAIModels: vi.fn(), GetAvailableShells: vi.fn(), SetDefaultSessionLogDir: vi.fn(),
}))
vi.mock('./connectionLauncher', () => ({
  launchConnection: vi.fn(),
  launchFileBrowser: vi.fn(),
  launchMonitor: vi.fn(),
  launchWslFileBrowser: vi.fn(),
  launchLocalFileBrowser: vi.fn(),
}))
vi.mock('../services/message', () => ({ msg: { error: vi.fn(), warning: vi.fn(), success: vi.fn(), info: vi.fn() } }))
vi.mock('./savedWorkspace', () => ({ openSavedWorkspace: vi.fn(), serializeWorkspaceState: vi.fn() }))

import { LoadSettings, LoadLocalState, SaveLocalState, LoadAIModels, GetAvailableShells, SetDefaultSessionLogDir } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useSettingsStore } from '../stores/settingsStore'
import { useLocalStateStore } from '../stores/localStateStore'
import { useConnectionStore } from '../stores/connectionStore'
import { usePanelStore } from '../stores/panelStore'
import { useTabStore } from '../stores/tabStore'
import { buildTabSnapshot, maybeRestoreLastTabs, restoreTabsSnapshot } from './tabSnapshot'
import type { RestoreDeps } from './tabSnapshot'
import {
  launchConnection,
  launchFileBrowser,
  launchLocalFileBrowser,
  launchMonitor,
  launchWslFileBrowser,
} from './connectionLauncher'

const snapshot = {
  tabs: [{ kind: 'terminal' as const, name: 'Local', connectionId: '', type: 'local', shellPath: '/bin/zsh' }],
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  vi.mocked(LoadLocalState).mockResolvedValue({ lastTabsSnapshot: snapshot } as any)
  vi.mocked(SaveLocalState).mockResolvedValue(undefined)
  vi.mocked(LoadAIModels).mockResolvedValue({ models: [], maxTurns: 20 } as any)
  vi.mocked(GetAvailableShells).mockResolvedValue([])
  vi.mocked(SetDefaultSessionLogDir).mockResolvedValue(undefined)
})

describe('startup tab restore', () => {
  it.each([false, true, undefined])('waits for delayed settings with restoreTabsPrompt=%s', async enabled => {
    let finishLoad!: (settings: any) => void
    vi.mocked(LoadSettings).mockImplementation(() => new Promise(resolve => { finishLoad = resolve }))
    const settings = useSettingsStore()
    const init = settings.init()
    // Reproduce App.vue mounting after local state loads but before settings.
    await useLocalStateStore().init()
    const confirm = vi.fn().mockResolvedValue(true)
    const deps: RestoreDeps = { connectTerminal: vi.fn(), connectMember: vi.fn() }
    const restore = maybeRestoreLastTabs(confirm, deps)
    expect(settings.settings.restoreTabsPrompt).toBe(true)
    expect(confirm).not.toHaveBeenCalled()
    expect(deps.connectTerminal).not.toHaveBeenCalled()

    finishLoad({ restoreTabsPrompt: enabled })
    await init
    await restore
    if (enabled === false) {
      expect(confirm).not.toHaveBeenCalled()
      expect(deps.connectTerminal).not.toHaveBeenCalled()
      expect(useLocalStateStore().state.lastTabsSnapshot).toEqual(snapshot)
    } else {
      expect(confirm).toHaveBeenCalledExactlyOnceWith(1)
      expect(deps.connectTerminal).toHaveBeenCalledWith(expect.objectContaining({ type: 'local', shellPath: '/bin/zsh' }), false)
    }
  })

  it('does not wait again when settings are already loaded', async () => {
    vi.mocked(LoadSettings).mockResolvedValue({ restoreTabsPrompt: false } as any)
    await useSettingsStore().init()
    const confirm = vi.fn()
    await maybeRestoreLastTabs(confirm, { connectTerminal: vi.fn(), connectMember: vi.fn() })
    expect(confirm).not.toHaveBeenCalled()
  })

  it('clears the saved snapshot when the user declines', async () => {
    vi.mocked(LoadSettings).mockResolvedValue({ restoreTabsPrompt: true } as any)
    await useSettingsStore().init()
    const deps: RestoreDeps = { connectTerminal: vi.fn(), connectMember: vi.fn() }
    await maybeRestoreLastTabs(vi.fn().mockResolvedValue(false), deps)
    expect(useLocalStateStore().state.lastTabsSnapshot).toBeNull()
    expect(deps.connectTerminal).not.toHaveBeenCalled()
  })

  it('preserves the snapshot on a prompt error', async () => {
    vi.mocked(LoadSettings).mockResolvedValue({ restoreTabsPrompt: true } as any)
    await useSettingsStore().init()
    await useLocalStateStore().init()
    const deps = { connectTerminal: vi.fn(), connectMember: vi.fn() }
    const confirm = vi.fn().mockRejectedValue(new Error('prompt failed'))
    await expect(maybeRestoreLastTabs(confirm, deps)).rejects.toThrow('prompt failed')
    expect(useLocalStateStore().state.lastTabsSnapshot).toEqual(snapshot)
    expect(deps.connectTerminal).not.toHaveBeenCalled()
  })

  it('does not prompt when there are no saved tabs', async () => {
    vi.mocked(LoadSettings).mockResolvedValue({ restoreTabsPrompt: true } as any)
    vi.mocked(LoadLocalState).mockResolvedValue({ lastTabsSnapshot: { tabs: [] } } as any)
    await useSettingsStore().init()
    const confirm = vi.fn()
    await maybeRestoreLastTabs(confirm, { connectTerminal: vi.fn(), connectMember: vi.fn() })
    expect(confirm).not.toHaveBeenCalled()
  })
})

// Issue #1336: a tab renamed from the context menu must come back under its
// custom name, not under the connection's name (the launcher titles tabs from
// config.name).
describe('restore keeps renamed tab names', () => {
  const hostTab = { kind: 'terminal' as const, name: 'prod-db', connectionId: 'c1', type: 'ssh', shellPath: '' }

  beforeEach(() => {
    useConnectionStore().connections.push({
      id: 'c1', name: 'user@host', type: 'ssh', host: 'host', port: 22, user: 'user', authType: 'password',
    } as any)
  })

  it('restores the saved custom name of a host-backed tab', async () => {
    const deps: RestoreDeps = { connectTerminal: vi.fn(), connectMember: vi.fn() }
    await restoreTabsSnapshot({ tabs: [hostTab] }, deps)
    expect(launchConnection).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'c1', name: 'prod-db' }),
      { persist: false, connectTerminal: deps.connectTerminal },
    )
  })

  it('falls back to the connection name when the snapshot has no name', async () => {
    const deps: RestoreDeps = { connectTerminal: vi.fn(), connectMember: vi.fn() }
    await restoreTabsSnapshot({ tabs: [{ ...hostTab, name: '' }] }, deps)
    expect(launchConnection).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'c1', name: 'user@host' }),
      expect.anything(),
    )
  })
})

describe('companion tab restore', () => {
  const deps = (): RestoreDeps => ({ connectTerminal: vi.fn(), connectMember: vi.fn() })

  beforeEach(() => {
    useConnectionStore().connections.push(
      { id: 'ssh-1', name: 'prod', type: 'ssh', host: '10.0.0.1', port: 22, user: 'root', authType: 'password' } as any,
      { id: 'wsl-1', name: 'Ubuntu', type: 'wsl', host: '', port: 0, user: '', authType: 'password', shellPath: 'wsl.exe -d Ubuntu' } as any,
      { id: 'local-1', name: 'Local Shell', type: 'local', host: '', port: 0, user: '', authType: 'password', shellPath: '/bin/zsh' } as any,
      { id: 'ctr-1', name: 'Docker Host', type: 'container', host: '', port: 0, user: '', authType: 'password' } as any,
      { id: 'ftp-1', name: 'FTP Server', type: 'ftp', host: 'ftp.example.com', port: 21, user: 'ftp', authType: 'password' } as any,
      { id: 'sftp-1', name: 'Standalone SFTP', type: 'sftp', host: 'sftp.example.com', port: 22, user: 'u', authType: 'password' } as any,
    )
  })

  it('restores an SSH terminal and its companion SFTP tab as terminal + SFTP', async () => {
    const d = deps()
    await restoreTabsSnapshot({
      tabs: [
        { kind: 'terminal', name: 'prod', connectionId: 'ssh-1', type: 'ssh', shellPath: '' },
        { kind: 'sftp', name: 'prod-files', connectionId: 'ssh-1', type: 'sftp', shellPath: '' },
      ],
    }, d)
    expect(launchConnection).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'ssh-1', type: 'ssh', name: 'prod' }),
      { persist: false, connectTerminal: d.connectTerminal },
    )
    expect(launchFileBrowser).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'ssh-1', type: 'ssh', name: 'prod-files' }),
      { persist: false },
    )
  })

  it('restores an SSH companion monitor tab via launchMonitor', async () => {
    await restoreTabsSnapshot({
      tabs: [{ kind: 'monitor', name: 'prod-mon', connectionId: 'ssh-1', type: 'monitor', shellPath: '' }],
    }, deps())
    expect(launchMonitor).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'ssh-1', type: 'ssh', name: 'prod-mon' }),
      { persist: false },
    )
    expect(launchConnection).not.toHaveBeenCalled()
  })

  it('restores saved WSL and local companion file browsers via their specialized launchers', async () => {
    await restoreTabsSnapshot({
      tabs: [
        { kind: 'sftp', name: 'Ubuntu Files', connectionId: 'wsl-1', type: 'wsl-file', shellPath: 'wsl.exe -d Ubuntu' },
        { kind: 'sftp', name: 'Local Files', connectionId: 'local-1', type: 'local-file', shellPath: '/bin/zsh' },
      ],
    }, deps())
    expect(launchWslFileBrowser).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'wsl-1', type: 'wsl', name: 'Ubuntu Files' }),
      { persist: false },
    )
    expect(launchLocalFileBrowser).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: 'local-1', type: 'local', name: 'Local Files' }),
      { persist: false },
    )
    expect(launchConnection).not.toHaveBeenCalled()
  })

  it('skips container companion file browser tabs instead of reopening container management', async () => {
    await restoreTabsSnapshot({
      tabs: [{ kind: 'sftp', name: 'nginx', connectionId: 'ctr-1', type: 'container-file', shellPath: '' }],
    }, deps())
    expect(launchConnection).not.toHaveBeenCalled()
    expect(launchFileBrowser).not.toHaveBeenCalled()
  })

  it('keeps standalone file-transfer connections (ftp, sftp) on launchConnection', async () => {
    const d = deps()
    await restoreTabsSnapshot({
      tabs: [
        { kind: 'sftp', name: 'FTP Server', connectionId: 'ftp-1', type: 'sftp', shellPath: '' },
        { kind: 'sftp', name: 'Standalone SFTP', connectionId: 'sftp-1', type: 'sftp', shellPath: '' },
      ],
    }, d)
    expect(launchConnection).toHaveBeenCalledTimes(2)
    expect(launchConnection).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({ id: 'ftp-1', type: 'ftp', name: 'FTP Server' }),
      { persist: false, connectTerminal: d.connectTerminal },
    )
    expect(launchConnection).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({ id: 'sftp-1', type: 'sftp', name: 'Standalone SFTP' }),
      { persist: false, connectTerminal: d.connectTerminal },
    )
    expect(launchFileBrowser).not.toHaveBeenCalled()
  })

  it('snapshots and restores transient wsl-file and local-file tabs without a saved connectionId', async () => {
    const panelStore = usePanelStore()
    const tabStore = useTabStore()
    const wslPanel = panelStore.createPanel(
      { id: '', name: 'WSL Ubuntu', type: 'wsl-file', host: '', port: 0, user: '', authType: 'password', shellPath: 'wsl.exe -d Ubuntu' } as any,
      'sftp',
    )
    tabStore.createTab('sftp', 'WSL Ubuntu', wslPanel.id)
    const localPanel = panelStore.createPanel(
      { id: '', name: 'Local Files', type: 'local-file', host: '', port: 0, user: '', authType: 'password', shellPath: '' } as any,
      'sftp',
    )
    tabStore.createTab('sftp', 'Local Files', localPanel.id)

    const snap = buildTabSnapshot()
    expect(snap.tabs).toEqual([
      { kind: 'sftp', name: 'WSL Ubuntu', connectionId: '', type: 'wsl-file', shellPath: 'wsl.exe -d Ubuntu' },
      { kind: 'sftp', name: 'Local Files', connectionId: '', type: 'local-file', shellPath: '' },
    ])

    await restoreTabsSnapshot(snap, deps())
    expect(launchWslFileBrowser).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ type: 'wsl-file', name: 'WSL Ubuntu', shellPath: 'wsl.exe -d Ubuntu' }),
      { persist: false },
    )
    expect(launchLocalFileBrowser).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ type: 'local-file', name: 'Local Files' }),
      { persist: false },
    )
  })
})
