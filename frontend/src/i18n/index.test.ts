// Translation consistency guard: every locale must mirror en.json exactly
// (same keys, non-empty strings, matching {placeholder} sets), locale files
// must be wired into index.ts, and literal t('...') keys used in source must
// exist in en.json.
import { describe, expect, it } from 'vitest'
import { readFileSync, readdirSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const i18nDir = dirname(fileURLToPath(import.meta.url))
const localesDir = resolve(i18nDir, 'locales')
const srcDir = resolve(i18nDir, '..')
const indexSrc = readFileSync(resolve(i18nDir, 'index.ts'), 'utf8')

const localeFiles = readdirSync(localesDir).filter((f) => f.endsWith('.json')).sort()

function loadLocale(file: string): Record<string, string> {
  return JSON.parse(readFileSync(join(localesDir, file), 'utf8')) as Record<string, string>
}

const messages: Record<string, Record<string, string>> = Object.fromEntries(
  localeFiles.map((file) => [file.replace(/\.json$/, ''), loadLocale(file)]),
)
const en = messages.en

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
}

function walkSource(dir: string, out: string[] = []): string[] {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === 'dist') continue
    const full = join(dir, entry.name)
    if (entry.isDirectory()) {
      if (entry.name === 'locales' && dir === i18nDir) continue
      walkSource(full, out)
    } else if (/\.(ts|vue)$/.test(entry.name) && !/\.test\.ts$/.test(entry.name)) {
      out.push(full)
    }
  }
  return out
}

describe('i18n locale consistency', () => {
  it('wires every locale file into index.ts', () => {
    // Locales are wired as either static imports (English fallback) or lazy
    // `import('./locales/...json')` loaders.
    const imported = [...indexSrc.matchAll(/(?:from\s+|import\(\s*)['"]\.\/locales\/([^'"]+)\.json['"]/g)]
      .map((m) => `${m[1]}.json`)
    expect(new Set(imported).size).toBe(localeFiles.length)
    expect([...new Set(imported)].sort()).toEqual(localeFiles)
    expect(localeFiles).toContain('en.json')
    expect(indexSrc).toMatch(/from\s+['"]\.\/locales\/en\.json['"]/)
  })

  it('every locale has exactly the keys in en.json', () => {
    const enKeys = Object.keys(en)
    for (const [locale, msgs] of Object.entries(messages)) {
      const missing = enKeys.filter((key) => !(key in msgs))
      const extra = Object.keys(msgs).filter((key) => !(key in en))
      expect(missing, `${locale} is missing keys: ${missing.slice(0, 20).join(', ')}`).toEqual([])
      expect(extra, `${locale} has extra keys: ${extra.slice(0, 20).join(', ')}`).toEqual([])
    }
  })

  it('every locale value is a non-empty string', () => {
    for (const [locale, msgs] of Object.entries(messages)) {
      const bad = Object.entries(msgs).filter(([, value]) => typeof value !== 'string' || value.trim() === '')
      expect(bad.map(([key]) => key), `${locale} has empty/non-string values`).toEqual([])
    }
  })

  it('placeholder sets match en.json for every key and locale', () => {
    const mismatches: string[] = []
    for (const [locale, msgs] of Object.entries(messages)) {
      if (locale === 'en') continue
      for (const [key, enValue] of Object.entries(en)) {
        const expected = placeholders(enValue).join(',')
        const actual = placeholders(msgs[key] ?? '').join(',')
        if (expected !== actual) mismatches.push(`${locale}:${key} [{${expected}}] != [{${actual}}]`)
      }
    }
    expect(mismatches).toEqual([])
  })

  it('literal t(...) keys in source exist in en.json', () => {
    const missing: string[] = []
    const re = /\b(?:t|\$t)\(\s*['"]([^'"]+)['"]/g
    for (const file of walkSource(srcDir)) {
      const source = readFileSync(file, 'utf8')
      for (const match of source.matchAll(re)) {
        const key = match[1]
        // Keys ending in '.' are dynamic prefixes (e.g. t('theme.color.' + name)).
        if (key.endsWith('.')) continue
        if (!(key in en)) missing.push(`${key} (${file.slice(srcDir.length + 1)})`)
      }
    }
    expect([...new Set(missing)]).toEqual([])
  })
})
