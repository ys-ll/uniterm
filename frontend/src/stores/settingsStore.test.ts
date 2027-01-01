import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { Events } from '@wailsio/runtime'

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
  FrontendLog: vi.fn(),
  LoadSettings: vi.fn(), SaveSettings: vi.fn(), LoadLocalState: vi.fn(), SaveLocalState: vi.fn(),
  LoadAIModels: vi.fn(), SaveAIModels: vi.fn(), GetAvailableShells: vi.fn(), SetDefaultSessionLogDir: vi.fn(),
}))
import { FrontendLog, LoadSettings, SaveSettings, LoadLocalState, SaveLocalState, LoadAIModels, SaveAIModels, GetAvailableShells, SetDefaultSessionLogDir } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useSettingsStore } from './settingsStore'
import { useLocalStateStore } from './localStateStore'
import { useAIConfigStore } from './aiConfigStore'

const models = ['a', 'b'].map(id => ({ id, name: id, model: id, baseURL: 'https://example.com', apiKey: '', protocol: 'responses' }))
beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  vi.mocked(LoadSettings).mockResolvedValue({ ai: { maxTurns: 20, models: models.map(model => ({ ...model })), activeModelId: 'b' } } as any)
  vi.mocked(LoadLocalState).mockResolvedValue({ sidebarVisible: false } as any)
  vi.mocked(LoadAIModels).mockResolvedValue({ models: models.map(model => ({ ...model })), maxTurns: 20 } as any)
  vi.mocked(SaveLocalState).mockResolvedValue(undefined)
  vi.mocked(SaveSettings).mockResolvedValue(undefined)
  vi.mocked(GetAvailableShells).mockResolvedValue([])
  vi.mocked(SetDefaultSessionLogDir).mockResolvedValue(undefined)
})

describe('active AI model migration', () => {
  it('saves the old choice locally before removing it from settings', async () => {
    const store = useSettingsStore()
    await store.init()
    expect(FrontendLog).not.toHaveBeenCalled()
    expect(store.activeModelId).toBe('b')
    expect(useLocalStateStore().state.sidebarVisible).toBe(false)
    expect(vi.mocked(SaveLocalState).mock.invocationCallOrder[0]).toBeLessThan(vi.mocked(SaveSettings).mock.invocationCallOrder[0])
    expect(vi.mocked(SaveSettings).mock.calls[0][0].ai).not.toHaveProperty('activeModelId')
    vi.mocked(SaveSettings).mockClear()
    await store.setActiveModel('a')
    expect(store.activeModelId).toBe('a')
    expect(SaveSettings).not.toHaveBeenCalled()
    expect(SaveAIModels).not.toHaveBeenCalled()
  })

  it('prefers the existing local choice', async () => {
    vi.mocked(LoadLocalState).mockResolvedValue({ ai: { activeModelId: 'a', modelPreferences: {} } } as any)
    await useSettingsStore().init()
    expect(useSettingsStore().activeModelId).toBe('a')
  })

  it.each(['init', 'reload'] as const)('repairs an obsolete local choice on %s', async action => {
    vi.mocked(LoadLocalState).mockResolvedValue({ ai: { activeModelId: 'removed', modelPreferences: {} } } as any)
    const store = useSettingsStore()
    await store[action]()
    expect(store.activeModelId).toBe('b')
    expect(SaveLocalState).toHaveBeenCalledWith(expect.objectContaining({
      ai: { activeModelId: 'b', modelPreferences: {} },
    }))
    expect(vi.mocked(SaveSettings).mock.calls[0][0].ai).not.toHaveProperty('activeModelId')
  })

  it('keeps the legacy id during local write failures and retries without restarting', async () => {
    vi.mocked(SaveLocalState).mockRejectedValueOnce(new Error('busy')).mockRejectedValueOnce(new Error('busy'))
    const store = useSettingsStore()
    await store.init()
    expect(SaveSettings).not.toHaveBeenCalled()
    expect(FrontendLog).toHaveBeenCalledWith('settings', expect.stringContaining('AI selection migration failed'))
    store.settings.theme = 'dark'
    store.settings.sidebarTabs.monitor = false
    await store.save()
    expect(vi.mocked(SaveSettings).mock.calls[0][0]).toMatchObject({
      theme: 'dark', sidebarTabs: { monitor: false }, ai: { activeModelId: 'b' },
    })
    await store.save()
    expect(SaveLocalState).toHaveBeenCalledTimes(3)
    expect(vi.mocked(SaveSettings).mock.calls[1][0].ai).not.toHaveProperty('activeModelId')
    expect(store.activeModelId).toBe('b')
  })

  it('recovers when only the legacy field cleanup failed', async () => {
    vi.mocked(SaveSettings).mockRejectedValueOnce(new Error('busy'))
    const store = useSettingsStore()
    await store.init()
    expect(FrontendLog).toHaveBeenCalledWith('settings', expect.stringContaining('cleanup failed'))
    store.settings.terminal.theme = 'dracula'
    await store.save()
    expect(SaveLocalState).toHaveBeenCalledTimes(1)
    expect(vi.mocked(SaveSettings).mock.calls[1][0].terminal.theme).toBe('dracula')
    expect(vi.mocked(SaveSettings).mock.calls[1][0].ai).not.toHaveProperty('activeModelId')
  })

  it('defers migration when settings cannot be read until unlock', async () => {
    vi.mocked(LoadSettings).mockRejectedValueOnce(new Error('locked'))
    const store = useSettingsStore()
    await store.init()
    expect(SaveLocalState).not.toHaveBeenCalled()
    await store.save()
    await store.save()
    expect(SaveSettings).not.toHaveBeenCalled()
    expect(FrontendLog).toHaveBeenCalledWith('settings', expect.stringContaining('init/load failed'))
    expect(FrontendLog).toHaveBeenCalledWith('settings', expect.stringContaining('save skipped: settings not ready'))
    expect(FrontendLog).toHaveBeenCalledTimes(2)
    await store.reload()
    expect(store.activeModelId).toBe('b')
  })

  it('logs save failures without forwarding the IPC payload', async () => {
    const store = useSettingsStore()
    await store.init()
    vi.mocked(SaveSettings).mockRejectedValueOnce(new Error('secret-sentinel'))
    await store.save()
    expect(FrontendLog).toHaveBeenCalledWith('settings', 'settings.json save failed.')
    expect(JSON.stringify(vi.mocked(FrontendLog).mock.calls)).not.toContain('secret-sentinel')
  })
})

describe('AI retry preferences', () => {
  it('defaults legacy settings to five retries and a two-second interval', async () => {
    const store = useSettingsStore()
    await store.init()
    expect(store.ai).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
    expect(useAIConfigStore()).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
  })

  it.each([[0, 0], [3, 15], [10, 3600]])('round-trips retries %i / interval %i through both stores', async (retryCount, retryIntervalSeconds) => {
    const store = useSettingsStore()
    await store.init()
    const preferences = { retryCount, retryIntervalSeconds }
    Object.assign(store.settings.ai, preferences)
    await store.save()
    const savedAI = JSON.parse(JSON.stringify(vi.mocked(SaveAIModels).mock.calls.slice(-1)[0][0]))
    const savedSettings = JSON.parse(JSON.stringify(vi.mocked(SaveSettings).mock.calls.slice(-1)[0][0]))
    expect(savedAI).toMatchObject(preferences)
    expect(savedSettings.ai).toMatchObject(preferences)
    vi.mocked(LoadAIModels).mockResolvedValue(savedAI)
    vi.mocked(LoadSettings).mockResolvedValue(savedSettings)
    setActivePinia(createPinia())
    const restarted = useSettingsStore()
    await restarted.init()
    expect(restarted.ai).toMatchObject(preferences)
    await restarted.reload()
    expect(restarted.ai).toMatchObject(preferences)
  })

  it.each([
    [undefined, undefined], [null, null], [-1, -1], [11, 3601], [1.5, 0.5], [NaN, Infinity],
  ])('normalizes invalid or missing retries %s / interval %s on load and save', async (retryCount, retryIntervalSeconds) => {
    vi.mocked(LoadAIModels).mockResolvedValue({ models, retryCount, retryIntervalSeconds } as any)
    const store = useSettingsStore()
    await store.init()
    expect(store.ai).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
    Object.assign(store.settings.ai, { retryCount, retryIntervalSeconds })
    await store.save()
    expect(vi.mocked(SaveSettings).mock.calls.slice(-1)[0][0].ai).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
    expect(vi.mocked(SaveAIModels).mock.calls.slice(-1)[0][0]).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
    const config = useAIConfigStore()
    Object.assign(config, { retryCount, retryIntervalSeconds })
    await config.save()
    expect(vi.mocked(SaveAIModels).mock.calls.slice(-1)[0][0]).toMatchObject({ retryCount: 5, retryIntervalSeconds: 2 })
  })

  it.each([
    [{ retryCount: 0, retryIntervalSeconds: 0 }, { retryCount: 0, retryIntervalSeconds: 0 }],
    [{ retryCount: 7, retryIntervalSeconds: 20 }, { retryCount: 7, retryIntervalSeconds: 20 }],
    [{}, { retryCount: 5, retryIntervalSeconds: 2 }],
    [{ retryCount: 99, retryIntervalSeconds: -1 }, { retryCount: 5, retryIntervalSeconds: 2 }],
  ])('preserves and normalizes retries received through both sync events: %j', async (preferences, expected) => {
    const store = useSettingsStore()
    await store.init()
    vi.mocked(SaveSettings).mockClear()
    vi.mocked(SaveAIModels).mockClear()
    const settingsListener = vi.mocked(Events.On).mock.calls.find(call => call[0] === 'store:settings:changed')![1]
    settingsListener({ data: { ai: { models, ...preferences } } } as any)
    expect(store.ai).toMatchObject(expected)
    const aiListener = vi.mocked(Events.On).mock.calls.find(call => call[0] === 'store:ai:changed')![1]
    aiListener({ data: { models, ...preferences } } as any)
    expect(store.ai).toMatchObject(expected)
    expect(useAIConfigStore()).toMatchObject(expected)
    expect(SaveSettings).not.toHaveBeenCalled()
    expect(SaveAIModels).not.toHaveBeenCalled()
  })
})

describe('AI context preferences', () => {
  it('defaults legacy configurations to automatic 96K compaction with the current model', async () => {
    const store = useSettingsStore()
    await store.init()
    expect(store.ai).toMatchObject({ autoCompact: true, contextTokenBudget: 96000, summaryModelId: '' })
  })

  it('persists context settings to ai.json and restores them in a fresh store', async () => {
    const store = useSettingsStore()
    await store.init()
    Object.assign(store.settings.ai, { autoCompact: false, contextTokenBudget: 512000, summaryModelId: 'a' })
    store.settings.ai.models[0].requestTimeoutSeconds = 1200
    await store.save()
    const saved = JSON.parse(JSON.stringify(vi.mocked(SaveAIModels).mock.calls.slice(-1)[0][0]))
    expect(saved).toMatchObject({ autoCompact: false, contextTokenBudget: 512000, summaryModelId: 'a' })
    expect(saved.models[0].requestTimeoutSeconds).toBe(1200)
    vi.mocked(LoadAIModels).mockResolvedValue(saved)
    setActivePinia(createPinia())
    const restarted = useSettingsStore()
    await restarted.init()
    expect(restarted.ai).toMatchObject({ autoCompact: false, contextTokenBudget: 512000, summaryModelId: 'a' })
    expect(restarted.ai.models[0].requestTimeoutSeconds).toBe(1200)
  })

  it('resets the summary model selection when the selected model is removed', async () => {
    const store = useSettingsStore()
    await store.init()
    store.settings.ai.summaryModelId = 'a'
    store.removeModel('a')
    expect(store.settings.ai.summaryModelId).toBe('')
  })

  it('applies context preferences received through cloud sync', async () => {
    const store = useSettingsStore()
    await store.init()
    const listener = vi.mocked(Events.On).mock.calls.find(call => call[0] === 'store:ai:changed')![1]
    listener({ data: { models, maxTurns: 20, autoCompact: false, contextTokenBudget: 1000000, summaryModelId: 'b' } } as any)
    expect(store.ai).toMatchObject({ autoCompact: false, contextTokenBudget: 1000000, summaryModelId: 'b' })
  })
})

describe('follow terminal path preference', () => {
  it('defaults to disabled when the loaded settings omit the field', async () => {
    const store = useSettingsStore()
    await store.init()
    expect(store.settings.terminal.followTerminalPath).toBe(false)
  })

  it('preserves an explicit enabled value from loaded settings', async () => {
    vi.mocked(LoadSettings).mockResolvedValue({
      ai: { maxTurns: 20, models: models.map(model => ({ ...model })) },
      terminal: { followTerminalPath: true },
    } as any)
    const store = useSettingsStore()
    await store.init()
    expect(store.settings.terminal.followTerminalPath).toBe(true)
  })
})
