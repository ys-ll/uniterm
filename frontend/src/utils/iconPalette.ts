// Shared 10-color palette for connection/group icon tinting. The same keys
// are also used by the tab-background tints (see tabColors.ts), so a stored
// color key means the same hue everywhere. Values are explicit per-theme hex
// colors (not derived from the theme accent presets) so every hue keeps its
// identity on both the dark and light surfaces — in particular brown stays a
// real brown instead of being brightened into orange.
export const ICON_COLOR_KEYS = [
  'red', 'orange', 'yellow', 'green', 'cyan', 'blue', 'purple', 'pink', 'brown', 'gray',
] as const

export type IconColorKey = typeof ICON_COLOR_KEYS[number]

export interface IconColorOption {
  key: IconColorKey
  labelKey: string
  // Single standard color shared with the tab-background palette
  // (tabColors.ts) — identical in dark and light themes so icons and swatches
  // keep the same hue everywhere.
  color: string
}

export const ICON_COLOR_OPTIONS: IconColorOption[] = [
  { key: 'red', labelKey: 'conn.colorRed', color: '#ef4444' },
  { key: 'orange', labelKey: 'conn.colorOrange', color: '#f97316' },
  { key: 'yellow', labelKey: 'conn.colorYellow', color: '#eab308' },
  { key: 'green', labelKey: 'conn.colorGreen', color: '#22c55e' },
  { key: 'cyan', labelKey: 'conn.colorCyan', color: '#06b6d4' },
  { key: 'blue', labelKey: 'conn.colorBlue', color: '#3b82f6' },
  { key: 'purple', labelKey: 'conn.colorPurple', color: '#a855f7' },
  { key: 'pink', labelKey: 'conn.colorPink', color: '#ec4899' },
  { key: 'brown', labelKey: 'conn.colorBrown', color: '#a16207' },
  { key: 'gray', labelKey: 'conn.colorGray', color: '#9ca3af' },
]

const OPTION_BY_KEY = new Map<string, IconColorOption>(ICON_COLOR_OPTIONS.map(opt => [opt.key, opt]))

export function isIconColorKey(value?: string | null): value is IconColorKey {
  return !!value && OPTION_BY_KEY.has(value)
}

// Resolve a stored color key to its concrete CSS color. Returns undefined for
// empty/unknown keys so callers can fall back to their default (auto-detected
// brand color or category color).
export function iconColorValue(key: string | undefined | null): string | undefined {
  const opt = key ? OPTION_BY_KEY.get(key) : undefined
  return opt?.color
}
