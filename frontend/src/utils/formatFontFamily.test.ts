import { describe, it, expect } from 'vitest'
import { normalizeFontFamilyValue, normalizeOptionalFontFamilyValue } from './formatFontFamily'

describe('normalizeFontFamilyValue', () => {
  const known = new Set(['JetBrains Mono Variable', 'DejaVu Sans Mono'])

  it('keeps a known bare family name', () => {
    expect(normalizeFontFamilyValue('DejaVu Sans Mono', known)).toBe('DejaVu Sans Mono')
  })

  it('keeps the first family of a legacy stack when it is installed', () => {
    expect(normalizeFontFamilyValue('"DejaVu Sans Mono", monospace', known)).toBe('DejaVu Sans Mono')
  })

  it('falls back to the bundled default when the saved family is not installed', () => {
    expect(normalizeFontFamilyValue('Consolas, "Courier New", monospace', known)).toBe('JetBrains Mono Variable')
    expect(normalizeFontFamilyValue('Consolas', known)).toBe('JetBrains Mono Variable')
    expect(normalizeFontFamilyValue('', known)).toBe('JetBrains Mono Variable')
  })
})

describe('normalizeOptionalFontFamilyValue', () => {
  const known = new Set(['JetBrains Mono Variable', 'DejaVu Sans Mono'])

  it('keeps known values and empty values', () => {
    expect(normalizeOptionalFontFamilyValue('DejaVu Sans Mono', known)).toBe('DejaVu Sans Mono')
    expect(normalizeOptionalFontFamilyValue('', known)).toBe('')
  })

  it('clears unavailable values', () => {
    expect(normalizeOptionalFontFamilyValue('Consolas, monospace', known)).toBe('')
    expect(normalizeOptionalFontFamilyValue('Consolas', known)).toBe('')
  })
})
