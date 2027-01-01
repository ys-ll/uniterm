import { defineStore } from 'pinia'
import { ref } from 'vue'
import { LoadLocalState, SaveLocalState } from '../../bindings/github.com/ys-ll/uniterm/app'
import type { MCPSettings } from '../types/mcp'
import { DEFAULT_MCP_SETTINGS } from '../types/mcp'
import type { SavedTabsSnapshot } from '../types/tabSnapshot'
import type { AILocalState, AIReasoningPreference } from '../types/ai'
import { normalizeReasoning } from '../services/aiReasoning'

export const DEFAULT_COMMAND_SEND_DELAY_MS = 100
export const MAX_COMMAND_SEND_DELAY_MS = 10000

export function normalizeCommandSendDelayMs(value?: number | null): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return DEFAULT_COMMAND_SEND_DELAY_MS
  // Out-of-range input clamps to the nearest bound so a too-large value lands
  // on the maximum instead of silently resetting to the default.
  return Math.min(MAX_COMMAND_SEND_DELAY_MS, Math.max(0, Math.round(value)))
}

// Shape of the backend's LocalState store (bindings are untyped JS, so the
// type is declared here and must stay in sync with backend/store).
interface LocalState {
  ai: AILocalState | null
  sidebarVisible: boolean
  aiSidebarVisible: boolean
  // Persisted sidebar widths in px (0 = old config, keep component default).
  sidebarWidth: number
  aiSidebarWidth: number
  // Notes panel list-column width in px (0 = keep the component default).
  notesListWidth: number
  // Notes editor starts in markdown-preview mode instead of editing.
  notesPreviewMode: boolean
  // Notes editor view mode: 'edit' | 'preview' | 'split' ('' = older config,
  // fall back to notesPreviewMode).
  notesViewMode: string
  // Notes category chip row collapsed to a single line.
  notesCategoriesCollapsed: boolean
  collapsedGroupIds: string[]
  collapsedQuickCommandGroupIds: string[]
  windowX: number
  windowY: number
  windowWidth: number
  windowHeight: number
  windowMaximised: boolean
  backgroundEnabled: boolean
  backgroundImage: string
  backgroundOpacity: number
  backgroundBlur: number
  backgroundFit: string
  systemTitleBar: boolean
  externalEditor: string
  // SFTP file-list columns the user hid via the header context menu. Columns
  // absent from the list stay visible.
  sftpHiddenColumns: string[]
  // Show-hidden-files toggle of the SFTP file list, one per pane mode (local
  // vs remote). Shared by every file list of the same mode; local-only UI
  // preference, never synced.
  sftpShowHiddenLocal: boolean
  sftpShowHiddenRemote: boolean
  // Last directory used by the SFTP upload/download pickers (shared by both).
  // Per device — never synced.
  sftpDialogDir: string
  // MCP server config (external AI agents). Per device — never synced.
  mcp: MCPSettings
  // Open-tabs snapshot for "reopen last session's tabs". Opaque shape
  // (types/tabSnapshot.ts); local-only, never synced.
  lastTabsSnapshot: SavedTabsSnapshot | null
  // Bottom panel (docked panel under the tab area) visibility/height.
  // Local-only UI state, never synced. Height is px; 0 means an older
  // config and keeps the frontend default.
  bottomPanelVisible: boolean
  bottomPanelHeight: number
  // Dock-strip tab labels mode: "active" (default, only the active tab
  // shows its panel name), "all" (every tab labeled) or "none" (icon-only).
  // Local-only UI preference, never synced.
  panelTabLabels: string
  // Title-bar panel toggle buttons: "right" (default) keeps all of them on
  // the header's right edge, "split" moves the sidebar toggle to the
  // header's left edge. Local-only UI preference, never synced.
  panelToggleLayout: string
  // Command-send panel's edited content. Local-only text,
  // never synced; restored when the panel mounts.
  commandSendDraft: string
  // Word-wrap toggle of the command-send editor. Local-only UI preference.
  commandSendWrap: boolean
  // Command-send panel's delivery mode for multi-line content:
  // 'lines' executes every line, 'bracketed' pastes as a block without
  // executing. Local-only UI preference, never synced.
  commandSendMode: 'lines' | 'bracketed'
  // Delay between lines when the command-send panel executes a multi-line
  // draft line by line, in milliseconds. 0 sends the whole
  // draft in one write. Local-only, never synced.
  commandSendDelayMs: number
  // Command-send: append a trailing Enter on send. Local-only UI preference.
  commandSendAppendEnter: boolean
  // Root directory of each built-in local server (http/tftp/ssh/ftp/s3),
  // restored when the Local Services dialog opens. Local-only, never synced.
  localServiceDirs: Record<string, string>
  // Tmux panel's key-bindings help section collapsed. Local-only UI
  // preference, never synced; false (default) keeps it expanded.
  tmuxKeysCollapsed: boolean
}

const DEFAULT: LocalState = {
  ai: null,
  sidebarVisible: true,
  aiSidebarVisible: true,
  sidebarWidth: 240,
  aiSidebarWidth: 360,
  notesListWidth: 0,
  notesPreviewMode: false,
  notesViewMode: '',
  notesCategoriesCollapsed: false,
  collapsedGroupIds: [],
  collapsedQuickCommandGroupIds: [],
  windowX: 0,
  windowY: 0,
  windowWidth: 0,
  windowHeight: 0,
  windowMaximised: false,
  backgroundEnabled: false,
  backgroundImage: '',
  backgroundOpacity: 60,
  backgroundBlur: 3,
  backgroundFit: 'cover',
  systemTitleBar: false,
  externalEditor: '',
  sftpHiddenColumns: [],
  sftpShowHiddenLocal: false,
  sftpShowHiddenRemote: false,
  sftpDialogDir: '',
  mcp: { ...DEFAULT_MCP_SETTINGS },
  lastTabsSnapshot: null,
  bottomPanelVisible: true,
  bottomPanelHeight: 220,
  panelTabLabels: 'active',
  panelToggleLayout: 'right',
  commandSendDraft: '',
  commandSendWrap: true,
  commandSendMode: 'lines',
  commandSendDelayMs: DEFAULT_COMMAND_SEND_DELAY_MS,
  commandSendAppendEnter: true,
  localServiceDirs: {},
  tmuxKeysCollapsed: false,
} as LocalState

export const useLocalStateStore = defineStore('localState', () => {
  const state = ref<LocalState>({ ...DEFAULT })
  const loaded = ref(false)
  let initPromise: Promise<void> | null = null
  let saveQueue: Promise<void> = Promise.resolve()
  let savedAIJson = JSON.stringify(state.value.ai)

  async function init() {
    if (loaded.value) return
    if (!initPromise) {
      initPromise = (async () => {
        try {
          const s = await LoadLocalState()
          state.value = { ...DEFAULT, ...s } as LocalState
          state.value.commandSendMode = state.value.commandSendMode === 'bracketed' ? 'bracketed' : 'lines'
          state.value.commandSendDelayMs = normalizeCommandSendDelayMs(state.value.commandSendDelayMs)
          savedAIJson = JSON.stringify(state.value.ai)
          if (state.value.ai) {
            state.value.ai.modelPreferences = Object.fromEntries(
              Object.entries(state.value.ai.modelPreferences || {}).map(([id, preference]) => [id, normalizeReasoning(preference)])
            )
          }
        } catch {
          // keep defaults
        } finally {
          loaded.value = true
        }
      })()
    }
    return initPromise
  }

  async function update(patch: Partial<LocalState>) {
    if (!loaded.value) await init()
    state.value = { ...state.value, ...patch } as LocalState
    // Preserve save order so a slower earlier write cannot undo a new selection.
    const snapshot = JSON.parse(JSON.stringify(state.value)) as LocalState
    const saved = saveQueue.then(async () => {
      await SaveLocalState(snapshot)
      savedAIJson = JSON.stringify(snapshot.ai)
    })
    saveQueue = saved.catch(() => {})
    return saved.then(() => true, () => false)
  }

  async function ensureAISelection(modelIds: string[], legacyId = '') {
    await init()
    const previous = state.value.ai
    // A removed or disabled local choice must not hide a valid legacy choice.
    const validIds = modelIds.filter(id => typeof id === 'string' && id.trim())
    const activeModelId = [previous?.activeModelId, legacyId].find(id => id && validIds.includes(id))
      || validIds[0] || ''
    const ai: AILocalState = { activeModelId, modelPreferences: previous?.modelPreferences || {} }
    if (previous?.activeModelId === activeModelId && previous.activeModelName) ai.activeModelName = previous.activeModelName
    if (JSON.stringify(ai) !== savedAIJson) {
      if (!await update({ ai })) throw new Error('Could not save AI selection')
    }
  }

  async function setActiveAIModel(id: string, modelName?: string) {
    await init()
    const previous = state.value.ai
    const modelPreferences = { ...(previous?.modelPreferences || {}) }
    // Keep the reasoning effort unchanged when switching models: carry the
    // current model's preference over to the newly selected one.
    const currentId = previous?.activeModelId
    if (currentId && currentId !== id) {
      modelPreferences[id] = normalizeReasoning(modelPreferences[currentId])
    }
    const ai: AILocalState = { activeModelId: id, modelPreferences }
    const selectedName = modelName || previous?.activeModelName
    if (selectedName) ai.activeModelName = selectedName
    if (!await update({ ai })) throw new Error('Could not save AI selection')
  }

  async function setAIReasoning(modelId: string, preference: AIReasoningPreference) {
    await init()
    const saved = await update({ ai: {
      activeModelId: state.value.ai?.activeModelId || modelId,
      modelPreferences: { ...state.value.ai?.modelPreferences, [modelId]: normalizeReasoning(preference) },
    } })
    if (!saved) throw new Error('Could not save AI reasoning preferences')
  }

  return { state, loaded, init, update, ensureAISelection, setActiveAIModel, setAIReasoning }
})
