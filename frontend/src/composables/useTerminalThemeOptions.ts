import { computed } from 'vue'
import { useSettingsStore } from '../stores/settingsStore'
import { TERMINAL_THEMES } from '../types/settings'
import type { TerminalThemeEntry } from '../types/settings'

const DARK_THEMES = TERMINAL_THEMES.filter(t => t.type === 'dark')
const LIGHT_THEMES = TERMINAL_THEMES.filter(t => t.type === 'light')

/** Flat terminal theme options for the theme <el-select>: built-in Dark and
 * Light themes followed by user-defined custom themes. Used by
 * SettingsTab.vue. */
export function useTerminalThemeOptions() {
  const settingsStore = useSettingsStore()

  const customThemeEntries = computed<TerminalThemeEntry[]>(() =>
    settingsStore.settings.customTerminalThemes.map(t => ({
      label: t.name,
      value: t.id,
      type: t.type
    }))
  )

  const terminalThemeOptions = computed<(TerminalThemeEntry & { dividerBefore?: boolean })[]>(() => {
    function withGroupDivider(list: TerminalThemeEntry[]) {
      return list.map((theme, index) => (index === 0 ? { ...theme, dividerBefore: true } : theme))
    }
    return [
      ...withGroupDivider(DARK_THEMES),
      ...withGroupDivider(LIGHT_THEMES),
      ...withGroupDivider(customThemeEntries.value),
    ]
  })

  function isCustomTheme(id: string): boolean {
    return settingsStore.settings.customTerminalThemes.some(t => t.id === id)
  }

  return { terminalThemeOptions, customThemeEntries, isCustomTheme }
}
