// Pure helpers for the URL workbench. Kept free of Vue / Element Plus so the
// parsing and encoding rules can be unit-tested in isolation.

export type UrlMode = 'encode' | 'decode'
export type UrlScope = 'uri' | 'component'

export interface ConversionResult {
  value: string
  error: boolean
}

export function convertUrl(raw: string, mode: UrlMode, scope: UrlScope): ConversionResult {
  if (!raw) return { value: '', error: false }
  try {
    const value = mode === 'encode'
      ? (scope === 'uri' ? encodeURI(raw) : encodeURIComponent(raw))
      : (scope === 'uri' ? decodeURI(raw) : decodeURIComponent(raw))
    return { value, error: false }
  } catch {
    return { value: raw, error: true }
  }
}

export interface UrlView {
  protocol: string
  host: string
  hostname: string
  port: string
  origin: string
  pathname: string
  search: string
  hash: string
  username: string
  password: string
  decodedPath: string
  decodedQuery: string
}

export interface UrlInspectResult {
  ok: boolean
  view: UrlView | null
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

function hasScheme(value: string): boolean {
  return /^[a-z][a-z0-9+.-]*:\/\//i.test(value)
}

export function inspectUrl(raw: string): UrlInspectResult {
  const value = raw.trim()
  if (!value || !hasScheme(value)) return { ok: false, view: null }
  try {
    const u = new URL(value)
    return {
      ok: true,
      view: {
        protocol: u.protocol,
        host: u.host,
        hostname: u.hostname,
        port: u.port,
        origin: u.origin,
        pathname: u.pathname,
        search: u.search,
        hash: u.hash,
        username: u.username,
        password: u.password,
        decodedPath: safeDecode(u.pathname),
        decodedQuery: safeDecode(u.search.replace(/^\?/, '')),
      },
    }
  } catch {
    return { ok: false, view: null }
  }
}

export interface QueryParam {
  key: string
  value: string
}

export interface ParamsResult {
  ok: boolean
  params: QueryParam[]
}

export function parseQueryParams(raw: string): ParamsResult {
  const inspected = inspectUrl(raw)
  if (!inspected.ok || !inspected.view) return { ok: false, params: [] }
  try {
    const u = new URL(raw.trim())
    return {
      ok: true,
      params: Array.from(u.searchParams.entries()).map(([key, value]) => ({ key, value })),
    }
  } catch {
    return { ok: false, params: [] }
  }
}

export function buildQueryString(params: QueryParam[]): string {
  const pairs = params
    .filter(p => p.key.length > 0)
    .map(p => `${encodeURIComponent(p.key)}=${encodeURIComponent(p.value)}`)
  return pairs.length ? `?${pairs.join('&')}` : ''
}

export interface BuildFields {
  protocol: string
  host: string
  port: string
  path: string
  query: string
  hash: string
}

export function buildUrl(fields: BuildFields): string {
  const host = fields.host.trim()
  if (!host) return ''
  const protocol = (fields.protocol.trim().replace(/:$/, '') || 'https').toLowerCase()
  const port = fields.port.trim().replace(/[^\d]/g, '')
  let path = fields.path.trim()
  if (!path.startsWith('/')) path = `/${path}`
  const query = fields.query.trim().replace(/^\?/, '')
  const hash = fields.hash.trim().replace(/^#/, '')
  return `${protocol}://${host}${port ? `:${port}` : ''}${path}${query ? `?${query}` : ''}${hash ? `#${hash}` : ''}`
}

export function applyParamsToUrl(raw: string, params: QueryParam[]): string {
  const value = raw.trim()
  if (!value || !hasScheme(value)) return ''
  try {
    const u = new URL(value)
    u.search = buildQueryString(params)
    return u.toString()
  } catch {
    return ''
  }
}
