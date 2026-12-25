import { computed, ref } from 'vue'
import type { Language, Locale } from '../types/settings'
import { SUPPORTED_LOCALES } from '../types/settings'

import en from './locales/en.json'

type Messages = Record<string, string>
type LocaleLoader = () => Promise<{ default: Messages }>

// English is the fallback used by translate() and stays in the main bundle.
// Every other locale is fetched on demand and cached once loaded.
const messages: Partial<Record<Locale, Messages>> = { en }

const localeLoaders: Record<Locale, LocaleLoader | null> = {
  'zh-CN': () => import('./locales/zh-CN.json'),
  'zh-TW': () => import('./locales/zh-TW.json'),
  en: null,
  ja: () => import('./locales/ja.json'),
  ko: () => import('./locales/ko.json'),
  de: () => import('./locales/de.json'),
  es: () => import('./locales/es.json'),
  fr: () => import('./locales/fr.json'),
  ru: () => import('./locales/ru.json'),
  pt: () => import('./locales/pt.json'),
  vi: () => import('./locales/vi.json'),
  tr: () => import('./locales/tr.json'),
}

const inflightLoads = new Map<Locale, Promise<void>>()
// Bumped when a locale chunk finishes loading so reactive templates that
// called t() re-render with the newly available messages.
const messagesRevision = ref(0)
let localeRequestId = 0

const currentLocale = ref<Locale>('en')

export const locale = computed(() => currentLocale.value)

const localePrefixMap: Record<string, Locale> = Object.fromEntries(
  SUPPORTED_LOCALES.filter((loc) => loc !== 'zh-CN' && loc !== 'zh-TW').map((loc) => [loc, loc])
)

function resolveLocale(lang: Language): Locale {
  if (lang !== 'system') {
    if (SUPPORTED_LOCALES.includes(lang as Locale)) return lang as Locale
    return 'en'
  }

  if (typeof navigator === 'undefined' || !navigator.language) return 'en'

  const nav = navigator.language.toLowerCase()

  if (nav.startsWith('zh')) {
    if (nav.includes('tw') || nav.includes('hk') || nav.includes('mo')) return 'zh-TW'
    return 'zh-CN'
  }

  for (const [prefix, loc] of Object.entries(localePrefixMap)) {
    if (nav.startsWith(prefix)) return loc
  }

  return 'en'
}

function loadLocale(loc: Locale): Promise<void> {
  if (messages[loc]) return Promise.resolve()
  const loader = localeLoaders[loc]
  if (!loader) return Promise.resolve()

  let pending = inflightLoads.get(loc)
  if (!pending) {
    pending = loader()
      .then((mod) => {
        messages[loc] = mod.default
        messagesRevision.value++
      })
      .catch((err) => {
        // Keep the previous locale / English fallback; a later setLocale()
        // retries because the failed load is not cached.
        console.error(`[i18n] failed to load locale "${loc}"`, err)
      })
      .finally(() => {
        inflightLoads.delete(loc)
      })
    inflightLoads.set(loc, pending)
  }
  return pending
}

export async function setLocale(lang: Language): Promise<void> {
  const requestId = ++localeRequestId
  const next = resolveLocale(lang)
  await loadLocale(next)
  // Ignore stale requests (user changed language again while this chunk loaded).
  if (requestId === localeRequestId) {
    currentLocale.value = next
  }
}

function translate(loc: Locale, key: string, params?: Record<string, string | number>): string {
  // Read the revision so components re-render when an async locale arrives.
  void messagesRevision.value
  const msg = messages[loc]?.[key] ?? messages.en?.[key] ?? key
  if (!params) return msg
  return msg.replace(/\{(\w+)\}/g, (_, k) => String(params[k] ?? `{${k}}`))
}

export function useI18n() {
  function t(key: string, params?: Record<string, string | number>): string {
    return translate(currentLocale.value, key, params)
  }
  return { t, locale }
}

export function t(key: string, params?: Record<string, string | number>): string {
  return translate(currentLocale.value, key, params)
}
