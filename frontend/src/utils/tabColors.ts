// Preset tab tint palette shared by the connection form and tab rendering.
// Values are the solid RGB channels; the tab background is rendered with a
// low alpha over the theme background so text and status indicators stay
// readable in both light and dark themes. Stored value is the `key`, so
// adjusting a shade here does not invalidate saved connections.
export interface TabColorOption {
  key: string
  rgb: string // "r, g, b" for use in rgba(var(--tab-tint-rgb), alpha)
  i18nKey: string
}

export const TAB_COLOR_OPTIONS: TabColorOption[] = [
  { key: 'red', rgb: '239, 68, 68', i18nKey: 'conn.colorRed' },
  { key: 'orange', rgb: '249, 115, 22', i18nKey: 'conn.colorOrange' },
  { key: 'yellow', rgb: '234, 179, 8', i18nKey: 'conn.colorYellow' },
  { key: 'green', rgb: '34, 197, 94', i18nKey: 'conn.colorGreen' },
  { key: 'cyan', rgb: '6, 182, 212', i18nKey: 'conn.colorCyan' },
  { key: 'blue', rgb: '59, 130, 246', i18nKey: 'conn.colorBlue' },
  { key: 'purple', rgb: '168, 85, 247', i18nKey: 'conn.colorPurple' },
]

/** Resolve a stored colour key to its CSS RGB channels, or null if unset/unknown. */
export function tabColorRgb(key?: string | null): string | null {
  if (!key) return null
  return TAB_COLOR_OPTIONS.find(o => o.key === key)?.rgb ?? null
}

/** Inline style tinting an icon with a connection's tab colour (if set). */
export function tabColorIconStyle(color?: string | null): { color: string } | undefined {
  const rgb = tabColorRgb(color)
  return rgb ? { color: `rgb(${rgb})` } : undefined
}

/** Most frequent colour key among a set of connections, resolved to RGB
 *  channels — used to tint a group card with its dominant member colour. */
export function dominantTabColorRgb(colors: (string | undefined | null)[]): string | null {
  const counts = new Map<string, number>()
  let best: string | null = null
  let bestN = 0
  for (const c of colors) {
    if (!c) continue
    const n = (counts.get(c) ?? 0) + 1
    counts.set(c, n)
    if (n > bestN) {
      bestN = n
      best = c
    }
  }
  return best ? tabColorRgb(best) : null
}
