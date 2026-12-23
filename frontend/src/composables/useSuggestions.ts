import { ref } from 'vue'
import { SaveTerminalHistory, LoadTerminalHistory, LoadShellHistory } from '../../bindings/github.com/ys-ll/uniterm/app'
import { chat } from '../services/llm'
import type { BuiltinCandidate } from '../services/builtinCommands'
import { useQuickCommandStore } from '../stores/quickCommandStore'
import { shouldSkipHistoryCommand } from '../utils/commandHistoryFilter'
import { useI18n, locale } from '../i18n'

function generateUUID(): string {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = Math.random() * 16 | 0
    const v = c === 'x' ? r : (r & 0x3 | 0x8)
    return v.toString(16)
  })
}

export interface HistoryEntry {
  id: string
  command: string
}

export interface SuggestionItem {
  type: 'history' | 'quick-command' | 'completion' | 'ai-preview' | 'ai-result'
  label: string
  value: string
  icon?: string
  description?: string
  matchIndices?: number[]
  commandMatchIndices?: number[]  // For quick-command items when match is on command text
  id?: string  // For history items only
  // Read from the login shell's own history file. uniTerm does not own that
  // file, so these cannot be deleted from the popup.
  readonly?: boolean
}

export interface SuggestionsState {
  visible: boolean
  items: SuggestionItem[]
  selectedIndex: number
  loading: boolean
}

const MAX_HISTORY = 500
const MAX_COMMAND_LENGTH = 200

const historyCache = new Map<string, HistoryEntry>() // key = command
let historyLoaded = false
const historyEntries = ref<HistoryEntry[]>([])

// The login shell's own history (~/.zsh_history etc.), newest first. Read once
// per app run: it is only consulted for local panels, where the file barely
// moves while uniTerm is open, and re-reading it per keystroke would be waste.
let shellHistory: string[] = []
let shellHistoryLoaded = false

type BuiltinCommandsModule = typeof import('../services/builtinCommands')
let builtinCommandsModule: BuiltinCommandsModule | null = null
let builtinCommandsPromise: Promise<BuiltinCommandsModule> | null = null

function loadBuiltinCommands(): Promise<BuiltinCommandsModule> {
  if (builtinCommandsModule) return Promise.resolve(builtinCommandsModule)
  if (!builtinCommandsPromise) {
    builtinCommandsPromise = import('../services/builtinCommands')
      .then((mod) => {
        builtinCommandsModule = mod
        return mod
      })
      .catch((err) => {
        builtinCommandsPromise = null
        throw err
      })
  }
  return builtinCommandsPromise
}

function syncHistoryEntries() {
  // Reverse: newest first
  historyEntries.value = Array.from(historyCache.values()).reverse()
}

export function useSuggestions() {
  const { t } = useI18n()
  const state = ref<SuggestionsState>({
    visible: false,
    items: [],
    selectedIndex: -1,
    loading: false,
  })

  // If user presses Escape, suppress suggestions until next command (Enter)
  let suppressedUntilNextCommand = false

  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  let saveDebounceTimer: ReturnType<typeof setTimeout> | null = null
  let suggestionGeneration = 0

  async function loadHistory(): Promise<HistoryEntry[]> {
    if (historyLoaded) {
      syncHistoryEntries()
      return historyEntries.value
    }
    try {
      const entries = await LoadTerminalHistory()
      entries.forEach((entry: HistoryEntry) => historyCache.set(entry.command, entry))
      historyLoaded = true
      syncHistoryEntries()
      return historyEntries.value
    } catch {
      return []
    }
  }

  async function loadShellHistory(): Promise<void> {
    if (shellHistoryLoaded) return
    shellHistoryLoaded = true
    try {
      shellHistory = await LoadShellHistory()
    } catch {
      // No shell history is a normal state (unknown shell, unreadable file);
      // uniTerm's own history still works.
      shellHistory = []
    }
  }

  async function saveHistory(entries: HistoryEntry[]) {
    try {
      await SaveTerminalHistory(entries)
    } catch (e) {
      console.error('Failed to save terminal history:', e)
    }
  }

  function shouldSkipCommand(command: string): boolean {
    return shouldSkipHistoryCommand(command)
  }

  function addHistoryCommand(command: string) {
    if (shouldSkipCommand(command)) return
    if (historyCache.has(command)) {
      historyCache.delete(command)
    }
    historyCache.set(command, { id: generateUUID(), command })
    syncHistoryEntries()
    if (historyCache.size > MAX_HISTORY) {
      const firstKey = historyCache.keys().next().value
      if (firstKey !== undefined) {
        historyCache.delete(firstKey)
        syncHistoryEntries()
      }
    }
    // Debounce save to avoid blocking on every Enter (Go does JSON marshal + file write)
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  function removeHistoryCommandById(id: string) {
    let commandToDelete: string | undefined
    for (const [cmd, entry] of historyCache) {
      if (entry.id === id) {
        commandToDelete = cmd
        break
      }
    }
    if (commandToDelete === undefined) return
    historyCache.delete(commandToDelete)
    syncHistoryEntries()
    // Also remove from current visible items if present
    state.value.items = state.value.items.filter(item => {
      if (item.type !== 'history') return true
      return historyCache.has(item.value)
    })
    // Adjust selectedIndex if needed
    if (state.value.selectedIndex >= state.value.items.length) {
      state.value.selectedIndex = state.value.items.length - 1
    }
    // Close popup if no history items left
    if (state.value.items.every(item => item.type !== 'history')) {
      state.value.visible = false
    }
    // Share the same debounce timer with addHistoryCommand to avoid race
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  // Clear the whole command history (the history panel's one-click action).
  // Saves an empty snapshot immediately so the cleared state survives a
  // restart even if the app closes within the debounce window.
  async function clearHistory() {
    historyCache.clear()
    historyLoaded = true
    syncHistoryEntries()
    state.value.items = state.value.items.filter(item => item.type !== 'history')
    if (state.value.selectedIndex >= state.value.items.length) {
      state.value.selectedIndex = state.value.items.length - 1
    }
    if (state.value.items.length === 0) state.value.visible = false
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
      saveDebounceTimer = null
    }
    await saveHistory([])
  }

  function removeHistoryCommandsById(ids: string[]) {
    const idSet = new Set(ids)
    for (const [cmd, entry] of historyCache) {
      if (idSet.has(entry.id)) {
        historyCache.delete(cmd)
      }
    }
    syncHistoryEntries()
    // Also remove from current visible items if present
    state.value.items = state.value.items.filter(item => {
      if (item.type !== 'history') return true
      return historyCache.has(item.value)
    })
    // Adjust selectedIndex if needed
    if (state.value.selectedIndex >= state.value.items.length) {
      state.value.selectedIndex = state.value.items.length - 1
    }
    // Close popup if no history items left
    if (state.value.items.every(item => item.type !== 'history')) {
      state.value.visible = false
    }
    // Share the same debounce timer with addHistoryCommand to avoid race
    if (saveDebounceTimer) {
      clearTimeout(saveDebounceTimer)
    }
    saveDebounceTimer = setTimeout(() => {
      saveDebounceTimer = null
      saveHistory(Array.from(historyCache.values()))
    }, 500)
  }

  function getHistorySuggestions(prefix: string, includeShell = false): SuggestionItem[] {
    if (!prefix) return []
    const lowerPrefix = prefix.toLowerCase()
    const matches: SuggestionItem[] = []
    type Candidate = { id: string; command: string; readonly?: boolean }
    let entries: Candidate[] = Array.from(historyCache.values()).reverse()
    if (includeShell) {
      // Appended, so commands actually run in uniTerm still rank first. The
      // login shell's history belongs to this machine, hence local panels only
      // — see LoadShellHistory. shouldSkipCommand is the same secret/noise
      // filter uniTerm's own history is recorded through.
      entries = entries.concat(
        shellHistory
          .filter(command => !historyCache.has(command) && !shouldSkipCommand(command))
          .map(command => ({ id: `shell:${command}`, command, readonly: true })),
      )
    }

    // Prefix matches only. Subsequence ("Ctrl+R style") matching was tried and
    // dropped: the popup fires on every keystroke, so fuzzy hits were mostly
    // noise, and every one of them had to rewrite the whole line instead of
    // just appending a tail. Fuzzy search belongs to the history panel's
    // search box, not to suggestions.
    for (const entry of entries) {
      const cmd = entry.command
      if (cmd.length > MAX_COMMAND_LENGTH) continue
      if (cmd.toLowerCase().startsWith(lowerPrefix)) {
        const indices: number[] = []
        for (let i = 0; i < lowerPrefix.length && i < cmd.length; i++) {
          indices.push(i)
        }
        matches.push({
          type: 'history',
          label: cmd,
          value: cmd,
          description: t('terminal.suggestionHistory'),
          matchIndices: indices,
          id: entry.id,
          readonly: entry.readonly,
        })
      }
    }

    return matches.slice(0, 5)
  }

  function getQuickCommandSuggestions(prefix: string): SuggestionItem[] {
    if (!prefix) return []
    const lowerPrefix = prefix.toLowerCase()
    const matches: SuggestionItem[] = []
    // Read directly from store (lazy load if needed)
    const qcStore = useQuickCommandStore()
    if (!qcStore.loaded) {
      qcStore.load()
    }
    for (const cmd of qcStore.commands) {
      const label = cmd.name || cmd.command
      const lowerLabel = label.toLowerCase()
      const lowerCmd = cmd.command.toLowerCase()
      // Prefix only, same as history: substring hits fire on every keystroke
      // and drown the rows the user is actually heading towards.
      if (lowerLabel.startsWith(lowerPrefix) || lowerCmd.startsWith(lowerPrefix)) {
        // Compute label match indices
        const lblIdx = lowerLabel.indexOf(lowerPrefix)
        const labelIndices: number[] = []
        if (lblIdx >= 0) {
          for (let i = 0; i < lowerPrefix.length; i++) labelIndices.push(lblIdx + i)
        }
        // Compute command match indices
        const cmdIdx = lowerCmd.indexOf(lowerPrefix)
        const cmdIndices: number[] = []
        if (cmdIdx >= 0) {
          for (let i = 0; i < lowerPrefix.length; i++) cmdIndices.push(cmdIdx + i)
        }
        matches.push({
          type: 'quick-command',
          label,
          value: cmd.command,
          description: t('terminal.suggestionQuickCommand'),
          matchIndices: labelIndices.length > 0 ? labelIndices : undefined,
          commandMatchIndices: cmdIndices.length > 0 ? cmdIndices : undefined,
          id: cmd.id,
        })
      }
    }
    return matches.slice(0, 5)
  }

  async function getBuiltinCompletionSuggestions(line: string): Promise<SuggestionItem[]> {
    // The completion engine matches the whole line, unlike history which
    // prefix/fuzzy-matches a full stored command. Highlight covers the part
    // of the completed token that was typed; the rest is what accepting the
    // row appends.
    const { completeBuiltin, getLocalizedText } = await loadBuiltinCommands()
    const candidates: BuiltinCandidate[] = completeBuiltin(line)
    return candidates.map(c => {
      const tokenStart = c.full.length - c.token.length
      const matchIndices = c.matchLength > 0
        ? Array.from({ length: c.matchLength }, (_, i) => tokenStart + i)
        : undefined
      return {
        type: 'completion' as const,
        label: c.full,
        value: c.full,
        description: getLocalizedText(c.desc, locale.value),
        matchIndices,
      }
    })
  }

  async function generateAISuggestion(currentInput: string): Promise<void> {
    if (!currentInput.trim() || state.value.loading) return

    // Replace ai-preview with thinking state
    const items = state.value.items.filter(item => item.type !== 'ai-preview')
    items.push({
      type: 'ai-preview',
      label: 'Thinking...',
      value: '',
      description: 'AI',
    })
    state.value.items = items
    state.value.loading = true

    try {
      let aiResult = ''
      await chat({
        system: '你是终端命令助手。用户正在 SSH 终端中输入命令。请根据当前输入上下文，补全或改写为一个完整、正确的命令。只返回命令本身，不要添加解释、不要添加 markdown 代码块。',
        messages: [{ role: 'user', content: `当前输入: ${currentInput}` }],
        onChunk: (chunk: string) => {
          aiResult += chunk
        },
      })
      const cleaned = aiResult.trim().replace(/^```[\w]*\n?/, '').replace(/\n?```$/, '')
      if (cleaned) {
        const finalItems = state.value.items.filter(item => item.type !== 'ai-preview')
        finalItems.push({
          type: 'ai-result',
          label: cleaned,
          value: cleaned,
          description: 'AI',
        })
        state.value.items = finalItems
        state.value.selectedIndex = finalItems.length - 1
      }
    } catch {
      const finalItems = state.value.items.filter(item => item.type !== 'ai-preview')
      finalItems.push({
        type: 'ai-result',
        label: t('terminal.aiTranscribeFailed'),
        value: '',
        description: 'AI',
      })
      state.value.items = finalItems
    } finally {
      state.value.loading = false
    }
  }

  async function updateSuggestions(token: string, aiTranscriptionEnabled?: boolean, includeShellHistory = false, builtinLine?: string, popupEnabled = true, minChars = 0, showHistory = true, showQuickCommand = true, showBuiltin = true) {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
    }
    const generation = ++suggestionGeneration
    // Issue #576: suggestions stay silent until the user has typed a few
    // characters; below the threshold behaves exactly like an empty line.
    if (!token || suppressedUntilNextCommand || token.length < minChars) {
      state.value.visible = false
      state.value.items = []
      return
    }
    debounceTimer = setTimeout(async () => {
      if (state.value.loading || !token) return
      // Order: built-in command completions first (what the shell's own Tab
      // completion would offer), then quick commands, then history. The
      // completion engine gets the un-trimmed line so that "git " reads as
      // "about to type the next word" and lists subcommands.
      const completionPromise = showBuiltin
        ? getBuiltinCompletionSuggestions(builtinLine ?? token).catch(() => [])
        : Promise.resolve([])
      const [completionItems] = await Promise.all([completionPromise])
      if (generation !== suggestionGeneration) return
      const quickCommandItems = showQuickCommand ? getQuickCommandSuggestions(token) : []
      const historyItems = showHistory ? getHistorySuggestions(token, includeShellHistory) : []
      const items: SuggestionItem[] = [...completionItems, ...quickCommandItems, ...historyItems]
      if (aiTranscriptionEnabled !== false) {
        items.push({
          type: 'ai-preview',
          label: t('terminal.aiTranscribing'),
          value: '',
          description: 'AI',
        })
      }
      state.value.items = items
      state.value.selectedIndex = -1
      // The floating list is this switch's concern; the items themselves stay
      // built either way, because the inline hint (fish-style ghost text)
      // feeds on them and has its own toggle.
      state.value.visible = popupEnabled && items.length > 0
    }, 150)
  }

  function selectNext() {
    if (state.value.items.length === 0) return
    // Cancel any pending suggestion update to prevent the debounced
    // timer from resetting selectedIndex after the user has navigated.
    suggestionGeneration++
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    if (state.value.selectedIndex < 0) {
      state.value.selectedIndex = 0
    } else {
      state.value.selectedIndex = (state.value.selectedIndex + 1) % state.value.items.length
    }
  }

  function selectPrev() {
    if (state.value.items.length === 0) return
    // Cancel any pending suggestion update to prevent the debounced
    // timer from resetting selectedIndex after the user has navigated.
    suggestionGeneration++
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    if (state.value.selectedIndex < 0) {
      state.value.selectedIndex = state.value.items.length - 1
    } else {
      state.value.selectedIndex = (state.value.selectedIndex - 1 + state.value.items.length) % state.value.items.length
    }
  }

  function getSelectedItem(): SuggestionItem | null {
    if (state.value.items.length === 0 || state.value.selectedIndex < 0) return null
    return state.value.items[state.value.selectedIndex]
  }

  function close() {
    suggestionGeneration++
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
    state.value.visible = false
    state.value.items = []
    state.value.selectedIndex = -1
  }

  function suppress() {
    suppressedUntilNextCommand = true
    close()
  }

  function resetSuppress() {
    suppressedUntilNextCommand = false
  }

  function isVisible(): boolean {
    return state.value.visible
  }

  return {
    state,
    historyEntries,
    loadHistory,
    loadShellHistory,
    addHistoryCommand,
    removeHistoryCommandById,
    removeHistoryCommandsById,
    clearHistory,
    updateSuggestions,
    generateAISuggestion,
    selectNext,
    selectPrev,
    getSelectedItem,
    close,
    suppress,
    isVisible,
    resetSuppress,
  }
}
