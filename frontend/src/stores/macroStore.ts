import { defineStore } from 'pinia'
import { ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { SaveMacros, LoadMacros } from '../../bindings/github.com/ys-ll/uniterm/app'
import { t } from '../i18n'
import { msg } from '../services/message'
import {
  runMacro,
  stopRunningMacro,
  runningMacro,
  resolveActiveTerminalSessionId,
  ensureMacroOutputListener,
  MacroRunError,
} from '../services/macroRuntime'
import {
  setMacroShortcuts,
  type MacroShortcutBinding,
} from '../composables/useKeyboardShortcuts'
import { focusActivePanelTerminal } from '../composables/useFocusTerminal'

export type MacroStepType = 'text' | 'key' | 'sleep' | 'expect'

export interface MacroStep {
  type: MacroStepType
  text?: string
  key?: string
  ms?: number
  pattern?: string
  timeoutMs?: number
}

export type MacroShortcut = MacroShortcutBinding

export interface Macro {
  id: string
  name: string
  remark?: string
  steps: MacroStep[]
  shortcut?: MacroShortcut
  sortOrder: number
}

let idCounter = 0
function genId(): string {
  return `macro-${Date.now()}-${++idCounter}`
}

export function shortcutKey(b: MacroShortcut): string {
  if (!b || !b.key) return ''
  return `${b.ctrl ? 'ctrl+' : ''}${b.shift ? 'shift+' : ''}${b.alt ? 'alt+' : ''}${b.key.toLowerCase()}`
}

function normalizeShortcut(raw: unknown): MacroShortcut | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const r = raw as Record<string, unknown>
  if (typeof r.key !== 'string' || !r.key) return undefined
  return {
    ctrl: !!r.ctrl,
    shift: !!r.shift,
    alt: !!r.alt,
    key: r.key.toLowerCase(),
  }
}

function normalizeStep(raw: unknown): MacroStep | null {
  if (!raw || typeof raw !== 'object') return null
  const r = raw as Record<string, unknown>
  switch (r.type) {
    case 'text': {
      const text = typeof r.text === 'string' ? r.text : ''
      return text ? { type: 'text', text } : null
    }
    case 'key': {
      const key = typeof r.key === 'string' ? r.key : ''
      return key ? { type: 'key', key } : null
    }
    case 'sleep': {
      const ms = typeof r.ms === 'number' && Number.isFinite(r.ms) ? Math.max(0, Math.round(r.ms)) : 0
      return { type: 'sleep', ms }
    }
    case 'expect': {
      const pattern = typeof r.pattern === 'string' ? r.pattern : ''
      if (!pattern) return null
      const timeoutMs =
        typeof r.timeoutMs === 'number' && r.timeoutMs > 0 ? Math.round(r.timeoutMs) : 10000
      return { type: 'expect', pattern, timeoutMs }
    }
    default:
      return null
  }
}

function normalizeMacros(raw: unknown): Macro[] {
  if (!Array.isArray(raw)) return []
  const out: Macro[] = []
  raw.forEach((item, index) => {
    if (!item || typeof item !== 'object') return
    const r = item as Record<string, any>
    const stepsRaw = Array.isArray(r.steps) ? r.steps : []
    const steps: MacroStep[] = []
    for (const s of stepsRaw) {
      const step = normalizeStep(s)
      if (step) steps.push(step)
    }
    out.push({
      id: typeof r.id === 'string' && r.id ? r.id : genId(),
      name: typeof r.name === 'string' && r.name ? r.name : t('macros.untitled'),
      remark: typeof r.remark === 'string' && r.remark ? r.remark : undefined,
      steps,
      shortcut: normalizeShortcut(r.shortcut),
      sortOrder: typeof r.sortOrder === 'number' && Number.isFinite(r.sortOrder) ? r.sortOrder : index + 1,
    })
  })
  return out.sort((a, b) => a.sortOrder - b.sortOrder)
}

// Un-subscriber for the sync-pull store:macros:changed listener (module-level,
// mirroring notesStore).
let unsubMacrosChanged: (() => void) | null = null

export const useMacroStore = defineStore('macros', () => {
  const macros = ref<Macro[]>([])
  const loaded = ref(false)

  async function load() {
    try {
      ensureMacroOutputListener()
      const data: any = await LoadMacros()
      macros.value = normalizeMacros(data?.macros || [])
    } catch (e) {
      console.error('Failed to load macros:', e)
      macros.value = []
    }
    loaded.value = true
    refreshShortcuts()
  }

  // A sync pull may have rewritten macros.json wholesale — reload and
  // refresh hotkeys.
  unsubMacrosChanged?.()
  unsubMacrosChanged = Events.On('store:macros:changed', () => { void load() })

  async function save() {
    try {
      await SaveMacros({
        version: 1,
        macros: JSON.parse(JSON.stringify(macros.value)),
      } as any)
    } catch (e) {
      console.error('Failed to save macros:', e)
      msg.error(t('macros.saveFailed', { error: String(e) }))
    }
  }

  function refreshShortcuts() {
    const entries: { binding: MacroShortcut; handler: () => void }[] = []
    for (const m of macros.value) {
      if (!m.shortcut || !m.shortcut.key) continue
      entries.push({
        binding: { ...m.shortcut },
        handler: () => {
          void runMacroById(m.id)
        },
      })
    }
    setMacroShortcuts(entries)
  }

  function nextSortOrder(): number {
    return macros.value.reduce((max, m) => Math.max(max, m.sortOrder || 0), 0) + 1
  }

  function addMacro(input: {
    name: string
    remark?: string
    steps: MacroStep[]
    shortcut?: MacroShortcut
  }): Macro {
    const macro: Macro = {
      id: genId(),
      name: input.name,
      remark: input.remark || undefined,
      steps: input.steps.map((s) => ({ ...s })),
      shortcut: input.shortcut ? { ...input.shortcut } : undefined,
      sortOrder: nextSortOrder(),
    }
    macros.value.push(macro)
    void save()
    refreshShortcuts()
    return macro
  }

  function updateMacro(
    id: string,
    input: {
      name: string
      remark?: string
      steps: MacroStep[]
      shortcut?: MacroShortcut
    },
  ): void {
    const idx = macros.value.findIndex((m) => m.id === id)
    if (idx < 0) return
    const prev = macros.value[idx]
    macros.value[idx] = {
      ...prev,
      name: input.name,
      remark: input.remark || undefined,
      steps: input.steps.map((s) => ({ ...s })),
      shortcut: input.shortcut ? { ...input.shortcut } : undefined,
    }
    void save()
    refreshShortcuts()
  }

  function deleteMacro(id: string): void {
    if (runningMacro.value?.macroId === id) stopRunningMacro()
    macros.value = macros.value.filter((m) => m.id !== id)
    void save()
    refreshShortcuts()
  }

  function duplicateMacro(id: string): Macro | null {
    const src = macros.value.find((m) => m.id === id)
    if (!src) return null
    const copy: Macro = {
      id: genId(),
      name: `${src.name} (${t('common.copy')})`,
      remark: src.remark,
      steps: src.steps.map((s) => ({ ...s })),
      shortcut: undefined,
      sortOrder: nextSortOrder(),
    }
    macros.value.push(copy)
    void save()
    refreshShortcuts()
    return copy
  }

  function hasShortcutConflict(binding: MacroShortcut, excludeId?: string): boolean {
    const target = shortcutKey(binding)
    if (!target) return false
    return macros.value.some(
      (m) => m.id !== excludeId && !!m.shortcut?.key && shortcutKey(m.shortcut) === target,
    )
  }

  function handleRunError(err: unknown) {
    if (!(err instanceof MacroRunError)) {
      msg.error(t('macros.runFailed', { error: String(err) }))
      return
    }
    const step = String((err.stepIndex ?? 0) + 1)
    switch (err.code) {
      case 'cancelled':
        msg.info(t('macros.cancelled'))
        break
      case 'timeout':
        msg.error(t('macros.errorTimeout', { step, pattern: err.pattern || '' }))
        break
      case 'invalidPattern':
        msg.error(t('macros.errorInvalidPattern', { step, pattern: err.pattern || '' }))
        break
      case 'invalidStep':
        msg.error(t('macros.errorInvalidStep', { step, key: err.key || '' }))
        break
      case 'busy':
        msg.warning(t('macros.alreadyRunning'))
        break
      default:
        msg.error(t('macros.runFailed', { error: String(err) }))
    }
  }

  async function runMacroById(id: string, sessionId?: string): Promise<void> {
    const macro = macros.value.find((m) => m.id === id)
    if (!macro) return
    if (runningMacro.value) {
      msg.warning(t('macros.alreadyRunning'))
      return
    }
    const sid = sessionId || resolveActiveTerminalSessionId()
    if (!sid) {
      msg.warning(t('macros.noActiveSession'))
      return
    }
    const runPromise = runMacro(macro, sid)
    focusActivePanelTerminal()
    try {
      await runPromise
    } catch (e) {
      handleRunError(e)
    }
  }

  return {
    macros,
    loaded,
    runningMacro,
    load,
    save,
    addMacro,
    updateMacro,
    deleteMacro,
    duplicateMacro,
    hasShortcutConflict,
    runMacroById,
    stopRunningMacro,
    refreshShortcuts,
  }
})
