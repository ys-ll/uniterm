import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useI18n } from '../i18n'
import {
  SyncGetConfig,
  SyncSaveConfig,
  SyncNow,
  SyncResolveConflict,
  SyncTestConnection,
  SyncConfigureRepo,
  SyncConfigureRemote,
  SyncTestRemote,
  SyncUpdateRemotePassword,
  SyncChangePassword,
  SyncDeleteRepo,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import { Events } from '@wailsio/runtime'
import { SyncConfig as BackendSyncConfig } from '../../bindings/github.com/ys-ll/uniterm/backend/sync/models'
import { backendErrorText } from '../utils/backendError'
// Module-level un-subscribers for sync:conflict / sync:completed listeners.
// Tracked at module scope so re-imports under HMR can detach the previous
// listener before re-subscribing (FE-03).
let unsubSyncConflict: (() => void) | null = null
let unsubSyncCompleted: (() => void) | null = null

// Connection description shared by every snapshot backend (webdav/sftp/
// s3/smb). Mirrors backend sync.RemoteConfig; the password-class secret
// lives in the keychain, never here.
export interface RemoteConfig {
  server: string
  path: string
  user: string
  bucket: string
  region: string
  urlStyle: string
  domain: string
  share: string
}

export function emptyRemoteConfig(): RemoteConfig {
  return { server: '', path: '', user: '', bucket: '', region: '', urlStyle: '', domain: '', share: '' }
}

export type SyncDirection = 'auto' | 'push' | 'pull'
export type SyncStrategy = 'smart' | 'keep' | 'overwrite'

export interface SyncConfig {
  strategy: SyncStrategy
  allowAutoOverwrite: boolean
  backend: string
  repoUrl: string
  branch: string
  username: string
  autoSync: boolean
  syncScope: string[] | null
  remote: RemoteConfig
  lastSyncedHash: string
  // Scope the lastSyncedHash was aggregated over (snapshot mode). Managed
  // by the backend; the UI only round-trips it so a settings save never
  // drops the sync anchor's provenance.
  lastSyncedScope: string[] | null
  lastSyncAt: string
  lastSyncStatus: string
  lastSyncError: string
}

// Mirrors backend syncableFiles; label reuses the app's existing i18n keys
// for each data category instead of new sync-specific strings. Ordered by
// the settings-nav grouping: app config, connections, then AI.
export const SYNC_FILE_ITEMS: { file: string; label: string }[] = [
  { file: 'settings.json', label: 'settings.basic' },
  { file: 'quickCommands.json', label: 'quickCommands.quickCommandsTab' },
  { file: 'macros.json', label: 'macros.macrosTab' },
  { file: 'notes.json', label: 'notes.notesTab' },
  { file: 'connections.json', label: 'startTab.connections' },
  { file: 'favorites.json', label: 'sidebar.favorites' },
  { file: 'tunnels.json', label: 'settings.tunnels' },
  { file: 'identities.json', label: 'settings.identities' },
  { file: 'proxies.json', label: 'settings.proxies' },
  { file: 'jumpChains.json', label: 'settings.jumpChains' },
  { file: 'ai.json', label: 'settings.ai' },
  { file: 'skills.json', label: 'sync.skills' },
  { file: 'commands.json', label: 'sync.commands' },
  { file: 'mcp_clients.json', label: 'settings.mcpClient' },
  { file: 'mirrorNotes.json', label: 'container.registries' },
]

// Files a device without a saved scope never syncs: settings.json is
// device-local, and skills/commands/mcp_clients/mirrorNotes are opt-in
// payloads. Must stay in lockstep with backend defaultSyncedFiles vs syncableFiles.
const OPT_IN_FILES = new Set(['settings.json', 'skills.json', 'commands.json', 'mcp_clients.json', 'mirrorNotes.json'])

// What a legacy device (no saved syncScope) shows as its scope: the
// always-on set only — opt-in entries start unchecked and join the scope
// only when the user ticks them.
export const LEGACY_SCOPE = SYNC_FILE_ITEMS.filter(i => !OPT_IN_FILES.has(i.file)).map(i => i.file)

export interface SyncResult {
  direction: number // 0=none, 1=push, 2=pull, 3=conflict
  message: string
  conflict?: SyncConflict
}

export interface SyncConflict {
  localTime: string
  remoteTime: string
}

export const useSyncStore = defineStore('sync', () => {
  const { t } = useI18n()

  // Result codes the backend may set on SyncResult.Code. Toasts are
  // translated here so they follow the UI language; the raw Message is a
  // Chinese-only default kept for compatibility.
  const SYNC_RESULT_CODES = new Set([
    'upToDate',
    'pulled',
    'pushed',
    'overwroteRemote',
    'overwroteLocal',
    'configured',
    'configuredAndPulled',
  ])

  function syncResultText(result: any): string {
    const message: string = result?.message ?? result?.Message ?? ''
    const code: string = result?.code ?? result?.Code ?? ''
    return code && SYNC_RESULT_CODES.has(code) ? t(`sync.result.${code}`) : message
  }

  const config = ref<SyncConfig>({
    backend: 'git',
    repoUrl: '',
    branch: 'main',
    username: '',
    autoSync: false,
    strategy: 'smart',
    allowAutoOverwrite: false,
    syncScope: null,
    remote: emptyRemoteConfig(),
    lastSyncedHash: '',
    lastSyncedScope: null,
    lastSyncAt: '',
    lastSyncStatus: '',
    lastSyncError: '',
  })
  const syncing = ref(false)
  const testingConnection = ref(false)
  const conflict = ref<SyncConflict | null>(null)
  const lastResult = ref('')

  // Dialog visibility
  const showAddRepo = ref(false)
  const showEditRepo = ref(false)
  const showChangePassword = ref(false)
  const showDeleteRepo = ref(false)

  async function loadConfig() {
    try {
      const cfg = await SyncGetConfig()
      config.value = {
        backend: cfg.backend ?? (cfg as any).Backend ?? 'git',
        repoUrl: cfg.repoUrl || '',
        branch: cfg.branch || 'main',
        username: cfg.username || '',
        autoSync: cfg.autoSync || false,
        strategy: cfg.strategy === 'keep' || cfg.strategy === 'overwrite' ? cfg.strategy : 'smart',
        allowAutoOverwrite: cfg.allowAutoOverwrite === true,
        syncScope: cfg.syncScope ?? null,
        remote: {
          server: cfg.remote?.server ?? '',
          path: cfg.remote?.path ?? '',
          user: cfg.remote?.user ?? '',
          bucket: cfg.remote?.bucket ?? '',
          region: cfg.remote?.region ?? '',
          urlStyle: cfg.remote?.urlStyle ?? '',
          domain: cfg.remote?.domain ?? '',
          share: cfg.remote?.share ?? '',
        },
        lastSyncedHash: cfg.lastSyncedHash ?? (cfg as any).LastSyncedHash ?? '',
        lastSyncedScope: cfg.lastSyncedScope ?? (cfg as any).LastSyncedScope ?? null,
        lastSyncAt: cfg.lastSyncAt || '',
        lastSyncStatus: cfg.lastSyncStatus || '',
        lastSyncError: cfg.lastSyncError || '',
      }
    } catch (e) {
      console.error('Load sync config failed:', e)
    }
  }

  async function saveConfig(token: string = '') {
    try {
      const cfg = new BackendSyncConfig()
      cfg.backend = config.value.backend
      cfg.repoUrl = config.value.repoUrl
      cfg.branch = config.value.branch
      cfg.username = config.value.username
      cfg.autoSync = config.value.autoSync
      cfg.strategy = config.value.strategy
      cfg.allowAutoOverwrite = config.value.allowAutoOverwrite
      cfg.syncScope = config.value.syncScope ?? undefined
      cfg.remote = { ...config.value.remote }
      cfg.lastSyncedHash = config.value.lastSyncedHash
      cfg.lastSyncedScope = config.value.lastSyncedScope ?? undefined
      cfg.lastSyncAt = config.value.lastSyncAt
      cfg.lastSyncStatus = config.value.lastSyncStatus
      cfg.lastSyncError = config.value.lastSyncError
      await SyncSaveConfig(cfg, token)
      await loadConfig()
    } catch (e) {
      console.error('Save sync config failed:', e)
      throw e
    }
  }

  async function doSync(target: SyncDirection = 'auto'): Promise<SyncResult | null> {
    syncing.value = true
    try {
      const result = await SyncNow(target)
      const direction = result.direction ?? (result as any).Direction ?? 0
      if (direction === 3) {
        conflict.value = result.conflict
          ? { localTime: result.conflict.localTime ?? (result.conflict as any).LocalTime ?? '',
              remoteTime: result.conflict.remoteTime ?? (result.conflict as any).RemoteTime ?? '' }
          : (result as any).Conflict
            ? { localTime: (result as any).Conflict.LocalTime ?? '', remoteTime: (result as any).Conflict.RemoteTime ?? '' }
            : null
      } else {
        conflict.value = null
      }
      lastResult.value = syncResultText(result)
      await loadConfig()
      return {
        direction,
        message: syncResultText(result),
        conflict: conflict.value ?? undefined,
      }
    } catch (e: any) {
      lastResult.value = backendErrorText(e)
      await loadConfig()
      return null
    } finally {
      syncing.value = false
    }
  }

  async function resolveConflict(useLocal: boolean): Promise<SyncResult | null> {
    syncing.value = true
    try {
      const result = await SyncResolveConflict(useLocal)
      conflict.value = null
      lastResult.value = syncResultText(result)
      await loadConfig()
      return {
        direction: result.direction ?? (result as any).Direction ?? 0,
        message: syncResultText(result),
      }
    } catch (e: any) {
      lastResult.value = backendErrorText(e)
      return null
    } finally {
      syncing.value = false
    }
  }

  async function testConnection(): Promise<string | null> {
    testingConnection.value = true
    try {
      await SyncTestConnection()
      return null
    } catch (e: any) {
      return backendErrorText(e)
    } finally {
      testingConnection.value = false
    }
  }

  async function configureRepo(repoUrl: string, username: string, token: string, masterPassword: string): Promise<SyncResult | null> {
    syncing.value = true
    try {
      const result = await SyncConfigureRepo(repoUrl, username, token, masterPassword)
      await loadConfig()
      const direction = result.direction ?? (result as any).Direction ?? 0
      if (direction === 3) {
        conflict.value = result.conflict
          ? { localTime: result.conflict.localTime ?? (result.conflict as any).LocalTime ?? '',
              remoteTime: result.conflict.remoteTime ?? (result.conflict as any).RemoteTime ?? '' }
          : (result as any).Conflict
            ? { localTime: (result as any).Conflict.LocalTime ?? '', remoteTime: (result as any).Conflict.RemoteTime ?? '' }
            : { localTime: '', remoteTime: '' }
      }
      return {
        direction,
        message: syncResultText(result),
      }
    } catch (e: any) {
      throw e
    } finally {
      syncing.value = false
    }
  }

  async function configureRemote(
    backend: string,
    remote: RemoteConfig,
    secret: string,
    masterPassword: string
  ): Promise<SyncResult | null> {
    syncing.value = true
    try {
      const result = await SyncConfigureRemote(backend, remote, secret, masterPassword)
      await loadConfig()
      const direction = result.direction ?? (result as any).Direction ?? 0
      if (direction === 3) {
        conflict.value = result.conflict
          ? { localTime: result.conflict.localTime ?? (result.conflict as any).LocalTime ?? '',
              remoteTime: result.conflict.remoteTime ?? (result.conflict as any).RemoteTime ?? '' }
          : (result as any).Conflict
            ? { localTime: (result as any).Conflict.LocalTime ?? '', remoteTime: (result as any).Conflict.RemoteTime ?? '' }
            : { localTime: '', remoteTime: '' }
      }
      return {
        direction,
        message: syncResultText(result),
      }
    } catch (e: any) {
      throw e
    } finally {
      syncing.value = false
    }
  }

  async function updateRemotePassword(secret: string, masterPassword: string): Promise<void> {
    await SyncUpdateRemotePassword(secret, masterPassword)
  }

  // Probe a snapshot remote with form-provided values (add-repo dialog's
  // test-connection button). Returns null on success, error text on failure.
  async function testRemote(backend: string, remote: RemoteConfig, secret: string): Promise<string | null> {
    try {
      await SyncTestRemote(backend, remote, secret)
      return null
    } catch (e: any) {
      return backendErrorText(e)
    }
  }

  async function changePassword(oldPassword: string, newPassword: string): Promise<void> {
    try {
      await SyncChangePassword(oldPassword, newPassword)
    } catch (e: any) {
      throw e
    }
  }

  async function deleteRepo(): Promise<void> {
    try {
      await SyncDeleteRepo()
      await loadConfig()
    } catch (e: any) {
      throw e
    }
  }

  function formatSyncTime(): string {
    if (!config.value.lastSyncAt) return t('sync.neverSynced')
    try {
      const d = new Date(config.value.lastSyncAt)
      return d.toLocaleString()
    } catch {
      return config.value.lastSyncAt
    }
  }

  // Listen for conflict events from auto-sync
  unsubSyncConflict?.()
  unsubSyncConflict =Events.On('sync:conflict', (ev) => { const data: SyncConflict = ev.data; 
    conflict.value = {
      localTime: data.localTime ?? (data as any).LocalTime ?? '',
      remoteTime: data.remoteTime ?? (data as any).RemoteTime ?? '',
    }
   })

  // Reload config when auto-sync completes
  unsubSyncCompleted?.()
  unsubSyncCompleted =Events.On('sync:completed', () => {
    loadConfig()
  })

  function dispose() {
    unsubSyncConflict?.()
    unsubSyncConflict = null
    unsubSyncCompleted?.()
    unsubSyncCompleted = null
  }

  return {
    config,
    syncing,
    testingConnection,
    conflict,
    lastResult,
    showAddRepo,
    showEditRepo,
    showChangePassword,
    showDeleteRepo,
    loadConfig,
    saveConfig,
    doSync,
    resolveConflict,
    testConnection,
    configureRepo,
    configureRemote,
    testRemote,
    updateRemotePassword,
    changePassword,
    deleteRepo,
    formatSyncTime,
    dispose
  }
})
