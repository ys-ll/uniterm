import type { ThemeColorPreset } from '../types/settings'

// Preset accent colors for the "theme color" setting. Each preset is a seed
// hue; the full surface/text/accent palette is derived from it for the active
// dark/light base (see buildThemePresetVars). 'default' keeps the built-in
// hand-tuned themes (dark / light) untouched.
export interface ThemeColorPresetOption {
  id: ThemeColorPreset
  labelKey: string
  /** Seed accent color used to derive the palette; empty for the default. */
  seed: string
}

export const THEME_COLOR_PRESETS: ThemeColorPresetOption[] = [
  { id: 'default', labelKey: 'settings.themeColorDefault', seed: '' },
  { id: 'red', labelKey: 'settings.themeColorRed', seed: '#ef4444' },
  { id: 'orange', labelKey: 'settings.themeColorOrange', seed: '#f97316' },
  { id: 'yellow', labelKey: 'settings.themeColorYellow', seed: '#eab308' },
  { id: 'green', labelKey: 'settings.themeColorGreen', seed: '#22c55e' },
  { id: 'cyan', labelKey: 'settings.themeColorCyan', seed: '#06b6d4' },
  { id: 'blue', labelKey: 'settings.themeColorBlue', seed: '#3b82f6' },
  { id: 'purple', labelKey: 'settings.themeColorPurple', seed: '#a855f7' },
  { id: 'pink', labelKey: 'settings.themeColorPink', seed: '#ec4899' },
  { id: 'brown', labelKey: 'settings.themeColorBrown', seed: '#a16207' },
]

// Every CSS variable buildThemePresetVars may emit. The settings store
// removes all of them before applying a new preset (or the default) so a
// previous preset's inline overrides never leak into the next theme.
export const THEME_PRESET_VAR_NAMES: string[] = [
  '--bg-base',
  '--bg-titlebar',
  '--bg-elevated',
  '--bg-surface',
  '--bg-overlay',
  '--bg-hover',
  '--bg-active',
  '--text-primary',
  '--text-secondary',
  '--text-muted',
  '--text-disabled',
  '--accent',
  '--accent-glow',
  '--accent-subtle',
  '--info',
  '--info-subtle',
  '--on-accent',
  '--border-subtle',
  '--border-hover',
  '--cat-terminal',
  '--cat-other',
  '--el-bg-color',
  '--el-bg-color-page',
  '--el-fill-color-blank',
  '--el-fill-color',
  '--el-fill-color-light',
  '--el-fill-color-lighter',
]

type Rgb = [number, number, number]

interface Hsl {
  h: number
  s: number
  l: number
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function hexToRgb(hex: string): Rgb {
  const clean = hex.replace('#', '')
  const full = clean.length === 3
    ? clean.split('').map(c => c + c).join('')
    : clean
  const n = parseInt(full, 16)
  return [(n >> 16) & 0xff, (n >> 8) & 0xff, n & 0xff]
}

function rgbToHsl([r, g, b]: Rgb): Hsl {
  const rn = r / 255
  const gn = g / 255
  const bn = b / 255
  const max = Math.max(rn, gn, bn)
  const min = Math.min(rn, gn, bn)
  const l = (max + min) / 2
  if (max === min) return { h: 0, s: 0, l: l * 100 }
  const d = max - min
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
  let h: number
  if (max === rn) h = (gn - bn) / d + (gn < bn ? 6 : 0)
  else if (max === gn) h = (bn - rn) / d + 2
  else h = (rn - gn) / d + 4
  return { h: h * 60, s: s * 100, l: l * 100 }
}

function hueToRgb(p: number, q: number, t: number): number {
  let tt = t
  if (tt < 0) tt += 1
  if (tt > 1) tt -= 1
  if (tt < 1 / 6) return p + (q - p) * 6 * tt
  if (tt < 1 / 2) return q
  if (tt < 2 / 3) return p + (q - p) * (2 / 3 - tt) * 6
  return p
}

function hslToRgb(h: number, s: number, l: number): Rgb {
  const hn = (((h % 360) + 360) % 360) / 360
  const sn = clamp(s, 0, 100) / 100
  const ln = clamp(l, 0, 100) / 100
  if (sn === 0) {
    const v = Math.round(ln * 255)
    return [v, v, v]
  }
  const q = ln < 0.5 ? ln * (1 + sn) : ln + sn - ln * sn
  const p = 2 * ln - q
  return [
    Math.round(hueToRgb(p, q, hn + 1 / 3) * 255),
    Math.round(hueToRgb(p, q, hn) * 255),
    Math.round(hueToRgb(p, q, hn - 1 / 3) * 255),
  ]
}

function rgbToHex([r, g, b]: Rgb): string {
  const hex = (v: number) => v.toString(16).padStart(2, '0')
  return `#${hex(r)}${hex(g)}${hex(b)}`
}

function rgba(rgb: Rgb, alpha: number): string {
  return `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${alpha})`
}

function relativeLuminance([r, g, b]: Rgb): number {
  const lin = (v: number) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)
  }
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}

// Pick a readable foreground for text/icons drawn on top of a solid accent.
function pickOnColor(accent: Rgb): string {
  const lum = relativeLuminance(accent)
  const contrastWhite = 1.05 / (lum + 0.05)
  const contrastBlack = (lum + 0.05) / 0.05
  return contrastWhite >= contrastBlack ? '#ffffff' : '#0b0f14'
}

// Accent color for a mode: the dark base needs a brighter accent on the dark
// surface ramp; the light base needs a deeper accent for contrast on white.
function deriveAccent(seed: Hsl, mode: 'dark' | 'light'): Hsl {
  if (mode === 'dark') {
    return {
      h: seed.h,
      s: clamp(seed.s, 60, 92),
      l: clamp(seed.l, 58, 68),
    }
  }
  return {
    h: seed.h,
    s: clamp(seed.s, 65, 92),
    l: clamp(seed.l - 14, 38, 46),
  }
}

function findPreset(id: ThemeColorPreset): ThemeColorPresetOption | undefined {
  return THEME_COLOR_PRESETS.find(p => p.id === id)
}

// The custom picker is hue-only: seeds are pure hues at a fixed
// saturation/lightness, and the palette derivation handles the rest.
export function colorToHue(hex: string): number {
  const valid = /^#[0-9a-fA-F]{6}$/.test(hex || '') ? hex : '#3b82f6'
  return Math.round(rgbToHsl(hexToRgb(valid)).h) % 360
}

export function hueToColor(hue: number): string {
  const h = ((Math.round(hue) % 360) + 360) % 360
  return rgbToHex(hslToRgb(h, 90, 55))
}

export function getPresetSwatchColor(id: ThemeColorPreset, mode: 'dark' | 'light'): string {
  const preset = findPreset(id)
  if (!preset || !preset.seed) return ''
  const accent = deriveAccent(rgbToHsl(hexToRgb(preset.seed)), mode)
  return rgbToHex(hslToRgb(accent.h, accent.s, accent.l))
}

// Derive the complete set of themed CSS variables for a preset or the user's
// custom color. Returns null for 'default' (or an invalid custom color),
// which tells the caller to clear the inline overrides and fall back to the
// built-in stylesheet themes.
export function buildThemePresetVars(
  id: ThemeColorPreset,
  mode: 'dark' | 'light',
  customColor?: string
): Record<string, string> | null {
  let seedHex: string
  if (id === 'custom') {
    if (!/^#[0-9a-fA-F]{6}$/.test(customColor || '')) return null
    seedHex = customColor!
  } else {
    const preset = findPreset(id)
    if (!preset || !preset.seed) return null
    seedHex = preset.seed
  }

  const seed = rgbToHsl(hexToRgb(seedHex))
  const hue = seed.h
  const accentHsl = deriveAccent(seed, mode)
  const accentRgb = hslToRgb(accentHsl.h, accentHsl.s, accentHsl.l)
  const accent = rgbToHex(accentRgb)
  const onAccent = pickOnColor(accentRgb)

  const infoHsl = mode === 'dark'
    ? { h: accentHsl.h, s: accentHsl.s, l: clamp(accentHsl.l + 6, 0, 78) }
    : accentHsl
  const infoRgb = hslToRgb(infoHsl.h, infoHsl.s, infoHsl.l)
  const info = rgbToHex(infoRgb)

  if (mode === 'dark') {
    const bgSat = clamp(seed.s * 0.42, 26, 40)
    const bg = (l: number) => rgbToHex(hslToRgb(hue, bgSat, l))
    const text = (l: number) => rgbToHex(hslToRgb(hue, 22, l))
    const border = (l: number) => rgbToHex(hslToRgb(hue, bgSat * 0.55, l))
    return {
      '--bg-base': bg(8),
      '--bg-titlebar': bg(10),
      '--bg-elevated': bg(15.5),
      '--bg-surface': bg(20.5),
      '--bg-overlay': bg(26),
      '--bg-hover': bg(31),
      '--bg-active': bg(37),
      '--text-primary': text(94),
      '--text-secondary': text(87),
      '--text-muted': text(73),
      '--text-disabled': text(57),
      '--accent': accent,
      '--accent-glow': rgba(accentRgb, 0.25),
      '--accent-subtle': rgba(accentRgb, 0.12),
      '--info': info,
      '--info-subtle': rgba(infoRgb, 0.1),
      '--on-accent': onAccent,
      '--border-subtle': border(30),
      '--border-hover': border(38),
      '--cat-terminal': accent,
      '--cat-other': text(87),
      '--el-bg-color': bg(15.5),
      '--el-bg-color-page': bg(8),
      '--el-fill-color-blank': bg(20.5),
      '--el-fill-color': bg(15.5),
      '--el-fill-color-light': bg(26),
      '--el-fill-color-lighter': bg(31),
    }
  }

  const bgSat = clamp(seed.s * 0.32, 20, 34)
  const bg = (l: number) => rgbToHex(hslToRgb(hue, bgSat, l))
  const text = (l: number) => rgbToHex(hslToRgb(hue, 18, l))
  const border = (l: number) => rgbToHex(hslToRgb(hue, 20, l))
  return {
    '--bg-base': bg(99),
    '--bg-titlebar': bg(93.5),
    '--bg-elevated': bg(97),
    '--bg-surface': bg(91),
    '--bg-overlay': bg(95),
    '--bg-hover': bg(87.5),
    '--bg-active': bg(82),
    '--text-primary': text(9),
    '--text-secondary': text(20),
    '--text-muted': text(35),
    '--text-disabled': text(50),
    '--accent': accent,
    '--accent-glow': rgba(accentRgb, 0.22),
    '--accent-subtle': rgba(accentRgb, 0.08),
    '--info': info,
    '--info-subtle': rgba(infoRgb, 0.08),
    '--on-accent': onAccent,
    '--border-subtle': border(80),
    '--border-hover': border(69),
    '--cat-terminal': accent,
    '--cat-other': text(20),
    '--el-bg-color': bg(99),
    '--el-bg-color-page': bg(99),
    '--el-fill-color-blank': bg(99),
    '--el-fill-color': bg(95.5),
    '--el-fill-color-light': bg(91),
    '--el-fill-color-lighter': bg(87.5),
  }
}
