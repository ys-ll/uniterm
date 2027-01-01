import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import type { AppSettings, AIModelConfig, CustomTerminalTheme } from '../types/settings'
import { DEFAULT_SETTINGS, normalizeKeyBindings, normalizeContextTokenBudget, normalizeAIRetryCount, normalizeAIRetryInterval, normalizeUiRadius, normalizeThemeColorPreset, normalizeThemeCustomColor, normalizeTabCloseButton, effectiveModelNames, DEFAULT_UI_CONTROL_RADIUS, DEFAULT_UI_PANEL_RADIUS } from '../types/settings'
import { buildThemePresetVars, THEME_PRESET_VAR_NAMES } from '../utils/themePresets'
import { SaveSettings, LoadSettings, GetAvailableShells, SetDefaultSessionLogDir, FrontendLog } from '../../bindings/github.com/ys-ll/uniterm/app'
import { Events } from '@wailsio/runtime'
import { setLocale } from '../i18n'
import { useAIConfigStore } from './aiConfigStore'
import { useLocalStateStore } from './localStateStore'
import { deferToIdle } from '../utils/deferToIdle'
import { buildUiFontStack } from '../utils/formatFontFamily'
import { setAndroidSystemBarBackground } from '../utils/androidSystemBars'
import { normalizeHighlightColors } from '../composables/highlightRules'

// Module-level un-subscriber for the cross-window store:settings:changed listener.
// Tracked at module scope so re-imports under HMR can detach the previous
// listener before re-subscribing (FE-03).
let unsubSettingsChanged: (() => void) | null = null
let unsubAiChanged: (() => void) | null = null

// IPC errors can contain serialized settings. Only send fixed diagnostics.
async function logSettings(message: string) {
  try {
    await FrontendLog('settings', message)
  } catch {
    console.warn('[settings]', message)
  }
}

export const useSettingsStore = defineStore('settings', () => {
  const settings = ref<AppSettings>({ ...DEFAULT_SETTINGS, ai: { ...DEFAULT_SETTINGS.ai,
    retryCount: normalizeAIRetryCount(), retryIntervalSeconds: normalizeAIRetryInterval(),
  } })
  const loaded = ref(false)
  const availableShells = ref<string[]>([])

  const theme = computed(() => settings.value.theme)
  const language = computed(() => settings.value.language)
  const terminal = computed(() => settings.value.terminal)
  const ai = computed(() => settings.value.ai)

  // Tracks the OS color-scheme preference so `resolvedAppTheme` stays reactive
  // to live system changes while the app theme is set to 'system'.
  const systemPrefersDark = ref(window.matchMedia('(prefers-color-scheme: dark)').matches)
  // The app theme collapsed to a concrete light/dark choice (never 'system').
  // Used by the terminal to resolve FOLLOW_APP_THEME.
  const resolvedAppTheme = computed<'dark' | 'light'>(() => {
    if (settings.value.theme === 'light') return 'light'
    if (settings.value.theme === 'system') return systemPrefersDark.value ? 'dark' : 'light'
    return 'dark'
  })
  // The app theme choice with 'system' resolved to a concrete dark/light base.
  const rawAppTheme = computed<'dark' | 'light'>(() => {
    if (settings.value.theme === 'system') return systemPrefersDark.value ? 'dark' : 'light'
    return settings.value.theme === 'light' ? 'light' : 'dark'
  })

  const enabledModels = computed(() => settings.value.ai.models.filter(m => m.enabled !== false))
  const activeModelConfig = computed(() => {
    const enabled = enabledModels.value
    return enabled.find(m => m.id === useLocalStateStore().state.ai?.activeModelId) || enabled[0]
  })
  const activeModelName = computed(() => {
    const cfg = activeModelConfig.value
    if (!cfg) return ''
    const names = effectiveModelNames(cfg)
    const saved = useLocalStateStore().state.ai?.activeModelName
    return saved && names.includes(saved) ? saved : (names[0] || '')
  })
  // Effective active model with `model` resolved to the chosen variant inside
  // a multi-model configuration.
  const activeModel = computed(() => {
    const cfg = activeModelConfig.value
    if (!cfg) return undefined
    return { ...cfg, model: activeModelName.value || cfg.model }
  })
  const activeModelId = computed(() => activeModelConfig.value?.id || '')

  // Current active category in the settings page (persisted across tab switches)
  const activeCategory = ref('basic')
  // For navigating to a specific settings category from other components
  const openCategory = ref<string | null>(null)

  // Tracks the last ai.json payload pushed from this store so unrelated
  // settings saves don't rewrite the AI config file needlessly.
  let lastSavedAiJson = ''
  let applyingLoadedSettings = false
  let settingsReadyToSave = false
  // null means the local selection is durable. An empty id still needs a
  // retry if creating the initial local selection failed.
  let pendingSelection: string | null = null

  async function migrateSelection(legacyId: string) {
    pendingSelection = legacyId
    try {
      await useLocalStateStore().ensureAISelection(enabledModels.value.map(m => m.id), legacyId)
      pendingSelection = null
    } catch {
      void logSettings('local_state.json AI selection migration failed. Retrying on next settings save.')
    }
  }

  async function finishSettingsLoad(legacyId: string) {
    await migrateSelection(legacyId)
    if (legacyId && pendingSelection === null) {
      try {
        await SaveSettings(settings.value)
      } catch {
        // The local choice is durable. The next normal save also omits the old id.
        void logSettings('settings.json legacy AI selection cleanup failed. Retrying on next settings save.')
      }
    }
    settingsReadyToSave = true
  }

  // Overlay the syncable AI slice (ai.json); selection stays device-local.
  function recomposeAi() {
    const aiCfg = useAIConfigStore()
    const models = aiCfg.models.length ? aiCfg.models : settings.value.ai.models
    settings.value.ai = {
      retryCount: aiCfg.retryCount,
      retryIntervalSeconds: aiCfg.retryIntervalSeconds,
      maxTurns: aiCfg.maxTurns,
      autoCompact: aiCfg.autoCompact,
      contextTokenBudget: aiCfg.contextTokenBudget,
      summaryModelId: aiCfg.summaryModelId,
      userMessageStyle: aiCfg.userMessageStyle,
      sendKey: aiCfg.sendKey,
      models,
    }
  }

  function syncAiConfigFromSettings() {
    const aiJson = JSON.stringify(settings.value.ai)
    if (aiJson === lastSavedAiJson) return
    lastSavedAiJson = aiJson
    const aiCfg = useAIConfigStore()
    aiCfg.retryCount = normalizeAIRetryCount(settings.value.ai.retryCount)
    aiCfg.retryIntervalSeconds = normalizeAIRetryInterval(settings.value.ai.retryIntervalSeconds)
    aiCfg.maxTurns = settings.value.ai.maxTurns
    aiCfg.autoCompact = settings.value.ai.autoCompact ?? true
    aiCfg.contextTokenBudget = normalizeContextTokenBudget(settings.value.ai.contextTokenBudget)
    aiCfg.summaryModelId = settings.value.ai.summaryModelId || ''
    aiCfg.userMessageStyle = settings.value.ai.userMessageStyle === 'plain' ? 'plain' : 'bubble'
    aiCfg.sendKey = settings.value.ai.sendKey === 'ctrl-enter' ? 'ctrl-enter' : 'enter'
    aiCfg.models = settings.value.ai.models
    aiCfg.save()
  }

  // Apply the UI font baseline to the rem root and cache it for the
  // pre-paint script in index.html (avoids a wrong-size flash on reload).
  function applyUiFontSize() {
    const px = (settings.value.uiFontSize / 12) * 16
    document.documentElement.style.fontSize = px + 'px'
    try {
      localStorage.setItem('uiFontSize', String(settings.value.uiFontSize))
    } catch {
      // private mode etc. — the loaded value still applies this session
    }
  }

  // Apply the UI font families to the --font-ui / --font-mono CSS variables
  // and cache the composed stacks for the pre-paint script in index.html
  // (avoids a font swap on reload). An empty stack restores the style.css
  // default.
  function applyUiFontFamily() {
    const uiStack = buildUiFontStack(settings.value.uiFontFamily, settings.value.uiFallbackFont)
    if (uiStack) {
      document.documentElement.style.setProperty('--font-ui', uiStack)
    } else {
      document.documentElement.style.removeProperty('--font-ui')
    }
    // Monospace: a single family plus the generic tail as final fallback.
    const monoFamily = (settings.value.uiMonoFontFamily || '').trim()
    const monoStack = monoFamily ? buildUiFontStack(monoFamily) + ', monospace' : ''
    if (monoStack) {
      document.documentElement.style.setProperty('--font-mono', monoStack)
    } else {
      document.documentElement.style.removeProperty('--font-mono')
    }
    try {
      if (uiStack) {
        localStorage.setItem('uiFontStack', uiStack)
      } else {
        localStorage.removeItem('uiFontStack')
      }
      if (monoStack) {
        localStorage.setItem('uiMonoFontStack', monoStack)
      } else {
        localStorage.removeItem('uiMonoFontStack')
      }
    } catch {
      // private mode etc. — the loaded value still applies this session
    }
  }

  // Apply the UI corner-radius levels (0-10) as the numeric CSS variables
  // consumed by --radius-sm / --radius-md in style.css, and cache them for
  // the pre-paint script in index.html.
  function applyUiRadius() {
    const control = normalizeUiRadius(settings.value.uiControlRadius, DEFAULT_UI_CONTROL_RADIUS)
    const panel = normalizeUiRadius(settings.value.uiPanelRadius, DEFAULT_UI_PANEL_RADIUS)
    const rootStyle = document.documentElement.style
    rootStyle.setProperty('--ui-control-radius', String(control))
    rootStyle.setProperty('--ui-panel-radius', String(panel))
    try {
      localStorage.setItem('uiControlRadius', String(control))
      localStorage.setItem('uiPanelRadius', String(panel))
    } catch {
      // private mode etc. — the loaded values still apply this session
    }
  }

  // Derive and apply the preset theme-color palette for the resolved base
  // (dark / light) as inline CSS-variable overrides, and cache the result so
  // index.html can apply it before first paint. 'default' clears overrides.
  function applyThemeColorPreset() {
    const preset = normalizeThemeColorPreset(settings.value.themeColorPreset)
    const mode = rawAppTheme.value === 'light' ? 'light' : 'dark'
    const vars = buildThemePresetVars(preset, mode, normalizeThemeCustomColor(settings.value.themeCustomColor))
    const rootStyle = document.documentElement.style
    for (const name of THEME_PRESET_VAR_NAMES) rootStyle.removeProperty(name)
    if (vars) {
      for (const [name, value] of Object.entries(vars)) rootStyle.setProperty(name, value)
    }
    try {
      if (vars) {
        localStorage.setItem('themePresetVars', JSON.stringify(vars))
      } else {
        localStorage.removeItem('themePresetVars')
      }
    } catch {
      // private mode etc. — the inline overrides still apply this session
    }
  }

  function applyTheme() {
    let theme = settings.value.theme
    if (theme === 'system') {
      const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
      theme = prefersDark ? 'dark' : 'light'
    }
    document.documentElement.dataset.theme = theme
    // On Android, paint the system-bar/cutout padding with the theme's
    // chrome background so the bars around the app don't stay the hard-coded
    // default color (issue #1599). No-op on desktop builds.
    const barBg = getComputedStyle(document.documentElement).getPropertyValue('--bg-titlebar').trim()
    if (barBg) setAndroidSystemBarBackground(barBg)
    // Cache the resolved theme for the pre-paint script in index.html (issue
    // #1135): it applies this before the first paint so the window doesn't
    // flash the dark no-[data-theme] default while settings load.
    try {
      localStorage.setItem('appTheme', theme)
    } catch {
      // private mode etc. — the pre-paint script falls back to matchMedia
    }
  }

  async function init() {
    applyingLoadedSettings = true
    settingsReadyToSave = false
    try {
      await initSettings()
    } finally {
      applyingLoadedSettings = false
    }
  }

  async function readSettings(phase: 'init' | 'reload'): Promise<string | null> {
    let stage = 'load'
    try {
      const loadedSettings = await LoadSettings()
      if (loadedSettings) {
        stage = 'merge'
        settings.value = mergeSettings(loadedSettings)
        return (loadedSettings.ai as { activeModelId?: string })?.activeModelId || ''
      }
      stage = 'empty response'
    } catch {
      // Keep the existing settings until the next successful load.
    }
    void logSettings(`settings.json ${phase}/${stage} failed. Saving disabled until a successful reload.`)
    return null
  }

  async function initSettings() {
    await useLocalStateStore().init()
    const legacyModelId = await readSettings('init')
    loaded.value = true
    // Apply the theme before anything slow: the AI store load and the shell
    // probe (which spawns wsl.exe) below must not delay data-theme past the
    // first paint. applyTheme() only depends on the loaded settings.
    applyTheme()
    applyUiRadius()
    applyThemeColorPreset()
    await useAIConfigStore().load()
    recomposeAi()
    if (legacyModelId !== null) await finishSettingsLoad(legacyModelId)
    lastSavedAiJson = JSON.stringify(settings.value.ai)
    applyUiFontSize()
    applyUiFontFamily()
    // The shell probe enumerates installed shells (slow IPC: process
    // spawning on the Go side) and is only needed by the settings UI and the
    // "+" button — keep it off the startup critical path so first paint and
    // the remaining init IPCs are not delayed behind it. Consumers read the
    // reactive availableShells and already handle the empty (not-yet-loaded)
    // state.
    deferToIdle(() => {
      GetAvailableShells()
        .then(shells => { availableShells.value = shells })
        .catch(() => { availableShells.value = [] })
    })
    // Push the persisted log directory override to the backend so
    // logs enabled before the user opens the settings tab already
    // respect it. Fire-and-forget; the backend has a safe empty fallback.
    SetDefaultSessionLogDir(settings.value.terminal.sessionLogDir || '').catch(() => {})
    void setLocale(settings.value.language)
  }

  // Reload settings after the credential store is unlocked (e.g. after a
  // data-dir migration in master-password mode). Model apiKeys can only be
  // decrypted once the store is unlocked; re-running LoadSettings re-fetches
  // them instead of leaving the initial load's empty fallback in place.
  async function reload() {
    applyingLoadedSettings = true
    settingsReadyToSave = false
    try {
      await reloadSettings()
    } finally {
      applyingLoadedSettings = false
    }
  }

  async function reloadSettings() {
    const legacyModelId = await readSettings('reload')
    if (legacyModelId !== null) loaded.value = true
    await useAIConfigStore().load()
    recomposeAi()
    if (legacyModelId !== null) await finishSettingsLoad(legacyModelId)
    applyUiFontSize()
    applyUiFontFamily()
    applyUiRadius()
    applyTheme()
    applyThemeColorPreset()
    void setLocale(settings.value.language)
  }

  async function refreshAvailableShells() {
    try {
      availableShells.value = await GetAvailableShells()
    } catch {
      availableShells.value = []
    }
  }

  let lastBlockedReason = ''
  function canSave() {
    const reason = applyingLoadedSettings ? 'applying loaded settings' : !settingsReadyToSave ? 'settings not ready' : ''
    if (reason && reason !== lastBlockedReason) void logSettings(`settings.json save skipped: ${reason}`)
    lastBlockedReason = reason
    return !reason
  }

  async function save() {
    if (!canSave()) return
    if (pendingSelection !== null) {
      await migrateSelection(pendingSelection)
      if (!canSave()) return
    }
    try {
      await SaveSettings({ ...settings.value, ai: { ...settings.value.ai,
        ...(pendingSelection ? { activeModelId: pendingSelection } : {}),
        retryCount: normalizeAIRetryCount(settings.value.ai.retryCount),
        retryIntervalSeconds: normalizeAIRetryInterval(settings.value.ai.retryIntervalSeconds),
      } })
    } catch {
      void logSettings('settings.json save failed.')
      return
    }
    try {
      // Mirror the syncable AI slice into ai.json (skipped when unchanged).
      syncAiConfigFromSettings()
      // Keep the backend override in sync on every save. Cheap and
      // avoids the need for a dedicated watcher on this single field.
      SetDefaultSessionLogDir(settings.value.terminal.sessionLogDir || '').catch(() => {})
    } catch {
      void logSettings('settings.json saved, but applying related settings failed.')
    }
  }

  function updateTheme(value: AppSettings['theme']) {
    settings.value.theme = value
    save()
  }

  function addCustomTheme(theme: CustomTerminalTheme) {
    settings.value.customTerminalThemes.push(theme)
    save()
  }

  function updateCustomTheme(id: string, updates: Partial<CustomTerminalTheme>) {
    const idx = settings.value.customTerminalThemes.findIndex(t => t.id === id)
    if (idx >= 0) {
      settings.value.customTerminalThemes[idx] = { ...settings.value.customTerminalThemes[idx], ...updates }
      save()
    }
  }

  function removeCustomTheme(id: string) {
    const idx = settings.value.customTerminalThemes.findIndex(t => t.id === id)
    if (idx >= 0) {
      settings.value.customTerminalThemes.splice(idx, 1)
      save()
    }
  }

  function updateLanguage(value: AppSettings['language']) {
    settings.value.language = value
    void setLocale(value)
    save()
  }

  function updateTerminal(updates: Partial<AppSettings['terminal']>) {
    settings.value.terminal = { ...settings.value.terminal, ...updates }
    save()
  }

  function addModel(model: AIModelConfig) {
    settings.value.ai.models.push(model)
    save()
  }

  function updateModel(id: string, updates: Partial<AIModelConfig>) {
    const idx = settings.value.ai.models.findIndex(m => m.id === id)
    if (idx >= 0) {
      settings.value.ai.models[idx] = { ...settings.value.ai.models[idx], ...updates }
      save()
    }
  }

  function removeModel(id: string) {
    const idx = settings.value.ai.models.findIndex(m => m.id === id)
    if (idx >= 0) {
      settings.value.ai.models.splice(idx, 1)
      if (settings.value.ai.summaryModelId === id) settings.value.ai.summaryModelId = ''
      void useLocalStateStore().ensureAISelection(enabledModels.value.map(m => m.id)).catch(() => {})
      save()
    }
  }

  function setActiveModel(id: string) {
    if (!settings.value.ai.models.some(m => m.id === id)) return
    return useLocalStateStore().setActiveAIModel(id)
  }

  function setActiveModelVariant(id: string, modelName: string) {
    if (!settings.value.ai.models.some(m => m.id === id)) return
    return useLocalStateStore().setActiveAIModel(id, modelName)
  }

  const sftpBookmarks = computed(() => settings.value.sftpBookmarks)

  // Writable computed so components can toggle visibility directly; every
  // write is persisted with the settings blob. The transfer panel auto-pops
  // on new tasks regardless of this flag — it only remembers the last
  // visibility across restarts.
  const sftpTransferPanelVisible = computed<boolean>({
    get: () => settings.value.sftpTransferPanelVisible,
    set: (v: boolean) => {
      settings.value.sftpTransferPanelVisible = v
      save()
    }
  })

  function addSftpBookmark(mode: 'local' | 'remote', path: string) {
    const key = mode === 'local' ? 'localPaths' : 'remotePaths'
    const paths = settings.value.sftpBookmarks[key]
    if (!paths.includes(path)) {
      if (paths.length >= 50) {
        paths.shift()
      }
      paths.push(path)
      save()
    }
  }

  function removeSftpBookmark(mode: 'local' | 'remote', path: string) {
    const key = mode === 'local' ? 'localPaths' : 'remotePaths'
    const paths = settings.value.sftpBookmarks[key]
    const idx = paths.indexOf(path)
    if (idx >= 0) {
      paths.splice(idx, 1)
      save()
    }
  }

  // Auto-save when AI models change
  watch(() => settings.value.ai, () => {
    // Loading or applying a sync snapshot is not a request to persist an edit.
    if (!applyingLoadedSettings) void save()
  }, { deep: true, flush: 'sync' })

  // Apply theme when it changes
  watch(() => settings.value.theme, applyTheme)

  // Apply the UI font baseline as soon as it changes (no restart needed)
  watch(() => settings.value.uiFontSize, applyUiFontSize)

  // Apply the UI font families as soon as they change (no restart needed)
  watch(
    () => [settings.value.uiFontFamily, settings.value.uiFallbackFont, settings.value.uiMonoFontFamily],
    applyUiFontFamily
  )

  // Apply the UI corner-radius levels as soon as they change (no restart needed)
  watch(
    () => [settings.value.uiControlRadius, settings.value.uiPanelRadius],
    applyUiRadius
  )

  // Re-derive the preset palette whenever the preset or the resolved
  // dark/light base changes (including live OS color-scheme changes).
  watch(
    () => [settings.value.themeColorPreset, settings.value.themeCustomColor, rawAppTheme.value],
    applyThemeColorPreset
  )

  // Listen for system color scheme changes
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', (e) => {
    systemPrefersDark.value = e.matches
    if (settings.value.theme === 'system') {
      applyTheme()
    }
  })

  // Listen for settings changes from sync
  unsubSettingsChanged?.()
  unsubSettingsChanged =Events.On('store:settings:changed', (ev) => { const data: AppSettings = ev.data; 
    if (data) {
      const wasApplyingSettings = applyingLoadedSettings
      applyingLoadedSettings = true
      try {
        settings.value = mergeSettings(data)
      } finally {
        applyingLoadedSettings = wasApplyingSettings
      }
      loaded.value = true
      applyUiFontSize()
      applyUiFontFamily()
      applyUiRadius()
      applyTheme()
      applyThemeColorPreset()
    }
  })

  // AI config changed via a sync pull — refresh the local composition.
  unsubAiChanged?.()
  unsubAiChanged = Events.On('store:ai:changed', (ev) => {
    const data = ev.data as Partial<AppSettings['ai']> | null
    if (data) {
      const aiCfg = useAIConfigStore()
      aiCfg.retryCount = normalizeAIRetryCount(data.retryCount)
      aiCfg.retryIntervalSeconds = normalizeAIRetryInterval(data.retryIntervalSeconds)
      aiCfg.maxTurns = data.maxTurns ?? DEFAULT_SETTINGS.ai.maxTurns
      aiCfg.autoCompact = data.autoCompact ?? true
      aiCfg.contextTokenBudget = normalizeContextTokenBudget(data.contextTokenBudget)
      aiCfg.summaryModelId = data.summaryModelId || ''
      aiCfg.sendKey = data.sendKey === 'ctrl-enter' ? 'ctrl-enter' : 'enter'
      aiCfg.models = data.models?.length ? data.models : aiCfg.models
      const wasApplyingSettings = applyingLoadedSettings
      applyingLoadedSettings = true
      try {
        recomposeAi()
      } finally {
        applyingLoadedSettings = wasApplyingSettings
      }
      void useLocalStateStore().ensureAISelection(enabledModels.value.map(m => m.id)).catch(() => {})
      lastSavedAiJson = JSON.stringify(settings.value.ai)
    }
  })

  function dispose() {
    unsubSettingsChanged?.()
    unsubSettingsChanged = null
    unsubAiChanged?.()
    unsubAiChanged = null
  }

  return {
    settings,
    loaded,
    availableShells,
    refreshAvailableShells,
    theme,
    resolvedAppTheme,
    rawAppTheme,
    language,
    terminal,
    ai,
    activeModel,
    activeModelId,
    activeModelName,
    setActiveModelVariant,
    activeCategory,
    openCategory,
    init,
    reload,
    save,
    applyTheme,
    updateTheme,
    updateLanguage,
    updateTerminal,
    addModel,
    updateModel,
    removeModel,
    setActiveModel,
    sftpBookmarks,
    sftpTransferPanelVisible,
    addSftpBookmark,
    removeSftpBookmark,
    addCustomTheme,
    updateCustomTheme,
    removeCustomTheme,
    dispose
  }
})

function mergeSettings(loaded: AppSettings): AppSettings {
  // Legacy 'deep-blue' theme was removed: migrate it to dark + blue preset.
  const legacyDeepBlue = (loaded.theme as string) === 'deep-blue'
  return {
    theme: legacyDeepBlue ? 'dark' : (loaded.theme || DEFAULT_SETTINGS.theme),
    themeColorPreset: legacyDeepBlue && (!loaded.themeColorPreset || loaded.themeColorPreset === 'default')
      ? 'blue'
      : normalizeThemeColorPreset(loaded.themeColorPreset),
    themeCustomColor: normalizeThemeCustomColor(loaded.themeCustomColor),
    language: loaded.language || DEFAULT_SETTINGS.language,
    uiFontSize: loaded.uiFontSize ?? DEFAULT_SETTINGS.uiFontSize,
    uiFontFamily: loaded.uiFontFamily ?? DEFAULT_SETTINGS.uiFontFamily,
    uiFallbackFont: loaded.uiFallbackFont ?? DEFAULT_SETTINGS.uiFallbackFont,
    uiMonoFontFamily: loaded.uiMonoFontFamily ?? DEFAULT_SETTINGS.uiMonoFontFamily,
    uiControlRadius: normalizeUiRadius(loaded.uiControlRadius, DEFAULT_UI_CONTROL_RADIUS),
    uiPanelRadius: normalizeUiRadius(loaded.uiPanelRadius, DEFAULT_UI_PANEL_RADIUS),
    terminal: {
      ...DEFAULT_SETTINGS.terminal,
      ...loaded.terminal,
      highlightColors: normalizeHighlightColors(loaded.terminal?.highlightColors),
      followTerminalPath: loaded.terminal?.followTerminalPath ?? DEFAULT_SETTINGS.terminal.followTerminalPath,
      theme: (loaded.terminal?.theme as string) === 'dark' || (loaded.terminal?.theme as string) === 'light'
        ? DEFAULT_SETTINGS.terminal.theme
        : loaded.terminal?.theme || DEFAULT_SETTINGS.terminal.theme
    },
    ai: {
      retryCount: normalizeAIRetryCount(loaded.ai?.retryCount),
      retryIntervalSeconds: normalizeAIRetryInterval(loaded.ai?.retryIntervalSeconds),
      maxTurns: loaded.ai?.maxTurns ?? DEFAULT_SETTINGS.ai.maxTurns,
      autoCompact: loaded.ai?.autoCompact ?? true,
      contextTokenBudget: normalizeContextTokenBudget(loaded.ai?.contextTokenBudget),
      summaryModelId: loaded.ai?.summaryModelId || '',
      models: loaded.ai?.models?.length ? loaded.ai.models : DEFAULT_SETTINGS.ai.models,
    },
    keyboard: normalizeKeyBindings(loaded.keyboard || {}),
    autoCheckUpdate: loaded.autoCheckUpdate ?? DEFAULT_SETTINGS.autoCheckUpdate,
    updateSource: loaded.updateSource ?? DEFAULT_SETTINGS.updateSource,
    closeTabPrompt: loaded.closeTabPrompt ?? DEFAULT_SETTINGS.closeTabPrompt,
    closeAppPrompt: loaded.closeAppPrompt ?? DEFAULT_SETTINGS.closeAppPrompt,
    restoreTabsPrompt: loaded.restoreTabsPrompt ?? DEFAULT_SETTINGS.restoreTabsPrompt,
    sftpBookmarks: {
      localPaths: loaded.sftpBookmarks?.localPaths || [],
      remotePaths: loaded.sftpBookmarks?.remotePaths || []
    },
    sftpTransferPanelVisible: loaded.sftpTransferPanelVisible ?? DEFAULT_SETTINGS.sftpTransferPanelVisible,
    customTerminalThemes: loaded.customTerminalThemes || [],
    defaultLocalShell: loaded.defaultLocalShell ?? DEFAULT_SETTINGS.defaultLocalShell,
    gitBashPath: loaded.gitBashPath ?? DEFAULT_SETTINGS.gitBashPath,
    tabCloseButton: normalizeTabCloseButton(loaded.tabCloseButton),
    showTabShortcutHints: loaded.showTabShortcutHints ?? DEFAULT_SETTINGS.showTabShortcutHints,
    showTrayIcon: loaded.showTrayIcon ?? DEFAULT_SETTINGS.showTrayIcon,
    minimizeToTray: loaded.minimizeToTray ?? DEFAULT_SETTINGS.minimizeToTray,
    closeToTray: loaded.closeToTray ?? DEFAULT_SETTINGS.closeToTray,
    hostListMenuStyle: loaded.hostListMenuStyle || DEFAULT_SETTINGS.hostListMenuStyle,
    connectionsDisplayMode: loaded.connectionsDisplayMode === 'compact' ? 'compact' : 'full',
    quickCommandsDisplayMode: loaded.quickCommandsDisplayMode === 'list' ? 'list' : 'buttons',
    monitorSections: {
      ...DEFAULT_SETTINGS.monitorSections,
      ...(loaded.monitorSections || {})
    },
    newTabAction: loaded.newTabAction || DEFAULT_SETTINGS.newTabAction,
    autoSwitchToFilesOnConnect: loaded.autoSwitchToFilesOnConnect ?? DEFAULT_SETTINGS.autoSwitchToFilesOnConnect,
    // Per-key merge so a settings.json written before a view existed (or
    // with a key dropped) still gets the default for that view. Keys for
    // removed views are dropped rather than carried along.
    sidebarTabs: mergeKnownViewMap(loaded.sidebarTabs, DEFAULT_SETTINGS.sidebarTabs),
    // Dock layout: per-key merge like sidebarTabs; the tab order is
    // validated against known view ids and backfilled with any missing
    // views (orderedViews computes the append at read time).
    panelLocations: mergeKnownViewMap(loaded.panelLocations, DEFAULT_SETTINGS.panelLocations),
    panelOrder: (loaded.panelOrder || []).filter(v =>
      Object.keys(DEFAULT_SETTINGS.panelLocations).includes(v)
    ),
    // Per-key visible merge; the order is validated against the known block
    // ids and backfilled with any missing blocks (older settings.json files
    // or hand-edited ones).
    startPage: mergeStartPage(loaded.startPage)
  }
}

// Keep only entries whose view id still exists in the defaults; stale keys
// from removed views would otherwise inflate the dock tab counts.
function mergeKnownViewMap<T>(loaded: Record<string, T> | undefined, defaults: Record<string, T>): Record<string, T> {
  const out: Record<string, T> = { ...defaults }
  for (const [key, value] of Object.entries(loaded || {})) {
    if (key in defaults) out[key] = value
  }
  return out
}

function mergeStartPage(loaded: AppSettings['startPage']): AppSettings['startPage'] {
  const visible = {
    ...DEFAULT_SETTINGS.startPage.visible,
    ...(loaded?.visible || {})
  }
  const known = DEFAULT_SETTINGS.startPage.order
  const persisted = (loaded?.order || []).filter(b => known.includes(b))
  const order = [...persisted, ...known.filter(b => !persisted.includes(b))]
  // Brand line defaults to visible; only an explicit false hides it.
  const showLogo = loaded?.showLogo !== false
  return { visible, order, showLogo }
}
