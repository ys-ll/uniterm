// Guards the shared 10-color icon palette (nine of which are also the tab
// tint palette): unique keys, both theme variants present, and hues that must
// stay visually distinct (brown vs orange).
import { describe, it, expect } from 'vitest'
import { ICON_COLOR_OPTIONS, ICON_COLOR_KEYS, iconColorValue, isIconColorKey } from './iconPalette'
import { TAB_COLOR_OPTIONS } from './tabColors'

describe('icon color palette', () => {
  it('defines the standard 10 colors including gray', () => {
    expect(ICON_COLOR_OPTIONS).toHaveLength(10)
    expect(new Set(ICON_COLOR_KEYS).size).toBe(10)
    expect(ICON_COLOR_KEYS).toContain('gray')
    expect(ICON_COLOR_KEYS).toContain('brown')
    for (const opt of ICON_COLOR_OPTIONS) {
      expect(opt.color).toMatch(/^#[0-9a-f]{6}$/i)
      expect(iconColorValue(opt.key)).toBe(opt.color)
    }
    expect(iconColorValue('nope')).toBeUndefined()
    expect(isIconColorKey('gray')).toBe(true)
    expect(isIconColorKey('nope')).toBe(false)
  })

  it('keeps brown distinct from orange', () => {
    expect(iconColorValue('brown')).not.toBe(iconColorValue('orange'))
  })

  it('shares its non-gray color keys and swatch colors with the tab tint palette', () => {
    const shared = ICON_COLOR_OPTIONS.filter(o => o.key !== 'gray')
    expect(TAB_COLOR_OPTIONS.map(o => o.key)).toEqual(shared.map(o => o.key))
    for (const opt of shared) {
      const tab = TAB_COLOR_OPTIONS.find(o => o.key === opt.key)!
      const rgb = tab.rgb.split(',').map(n => parseInt(n.trim(), 10).toString(16).padStart(2, '0')).join('')
      expect(opt.color.toLowerCase()).toBe(`#${rgb}`)
    }
  })
})
