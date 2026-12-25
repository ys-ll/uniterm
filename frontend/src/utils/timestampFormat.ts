// Pure helpers for the timestamp workbench. No Vue / Element Plus imports here
// so the parsing and formatting rules can be unit-tested in isolation.

export type TimestampPrecision = 's' | 'ms' | 'us' | 'ns'

export interface TimestampValue {
  /** Milliseconds since the Unix epoch, suitable for `new Date(ms)`. */
  ms: number
  /** Exact nanoseconds since the epoch when derivable from the input. */
  nanos: bigint
}

const UNIT_NS: Record<TimestampPrecision, bigint> = {
  s: 1_000_000_000n,
  ms: 1_000_000n,
  us: 1_000n,
  ns: 1n,
}

// BigInt division truncates toward zero; Unix timestamps need floor division
// so that e.g. -1 ms is -1 s rather than 0 s.
function floorDiv(a: bigint, b: bigint): bigint {
  const q = a / b
  return a % b !== 0n && a < 0n ? q - 1n : q
}

const MAX_DATE_MS = 8_640_000_000_000_000

/**
 * Parse a bare Unix timestamp (auto-detected by digit count) or a date string.
 * Timezone-less dates are parsed in local time: the native parser treats
 * date-only strings as UTC and "YYYY-MM-DD HH:mm:ss" is not standardized.
 */
export function parseDateInput(raw: string): Date | null {
  const s = raw.trim()
  if (!s) return null
  if (/^-?\d+$/.test(s)) {
    const value = parseTimestampInput(s, 'ms')
    return value ? new Date(value.ms) : null
  }
  if (/[zZ]$/.test(s) || /[+-]\d{2}:?\d{2}$/.test(s)) {
    const d = new Date(s)
    return Number.isNaN(d.getTime()) ? null : d
  }
  const m = s.match(/^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[T ](\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d{1,9}))?)?)?$/)
  if (m) {
    const [, y, mo, d, h = '0', mi = '0', sec = '0', frac = ''] = m
    const ms = frac ? Number(frac.slice(0, 3).padEnd(3, '0')) : 0
    const date = new Date(Number(y), Number(mo) - 1, Number(d), Number(h), Number(mi), Number(sec), ms)
    // Reject rolled-over fields such as month 13, February 30 or second 60.
    if (
      Number.isNaN(date.getTime()) ||
      date.getDate() !== Number(d) ||
      date.getMonth() !== Number(mo) - 1 ||
      date.getHours() !== Number(h) ||
      date.getMinutes() !== Number(mi) ||
      date.getSeconds() !== Number(sec)
    ) return null
    return date
  }
  const d = new Date(s)
  return Number.isNaN(d.getTime()) ? null : d
}

/**
 * Parse a Unix timestamp. The unit is inferred from the digit count:
 * 1-10 → seconds, 11-13 → milliseconds, 14-16 → microseconds, 17-19 →
 * nanoseconds. The `precision` argument controls *output* precision only.
 */
export function parseTimestampInput(raw: string, precision: TimestampPrecision): TimestampValue | null {
  const s = raw.trim()
  if (!/^-?\d+$/.test(s)) return null
  const digits = s.replace(/^[+-]/, '')
  if (digits.length > 19) return null
  const unit: TimestampPrecision = digits.length <= 10 ? 's' : digits.length <= 13 ? 'ms' : digits.length <= 16 ? 'us' : 'ns'
  let nanos: bigint
  try {
    nanos = BigInt(s) * UNIT_NS[unit]
  } catch {
    return null
  }
  // `precision` is intentionally not used for parsing; validate it here so a
  // typo cannot silently fall through to a different unit.
  if (!(precision in UNIT_NS)) return null
  const ms = Number(floorDiv(nanos, UNIT_NS.ms))
  if (!Number.isFinite(ms) || Math.abs(ms) > MAX_DATE_MS) return null
  return { ms, nanos }
}

/** Parse either input form into the shared value representation. */
export function parseTimestampValue(raw: string, precision: TimestampPrecision): TimestampValue | null {
  const s = raw.trim()
  if (!s) return null
  if (/^-?\d+$/.test(s)) return parseTimestampInput(s, precision)
  const d = parseDateInput(s)
  return d ? { ms: d.getTime(), nanos: BigInt(d.getTime()) * UNIT_NS.ms } : null
}

export interface ZonedParts {
  year: string
  month: string
  day: string
  hour: string
  minute: string
  second: string
  weekday: string
}

/** Resolve the calendar fields of `ms` in an IANA zone (or local time). */
export function getZonedParts(ms: number, zone: string): ZonedParts | null {
  const date = new Date(ms)
  if (Number.isNaN(date.getTime())) return null
  let formatter: Intl.DateTimeFormat
  try {
    formatter = new Intl.DateTimeFormat('en-US', {
      timeZone: zone === 'local' ? undefined : zone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hourCycle: 'h23',
      weekday: 'short',
    })
  } catch {
    return null
  }
  const parts: Record<string, string> = {}
  for (const p of formatter.formatToParts(date)) {
    if (p.type !== 'literal') parts[p.type] = p.value
  }
  // Some engines emit 24 for midnight even with hourCycle h23.
  const hour = parts.hour === '24' ? '00' : parts.hour
  return {
    year: parts.year,
    month: parts.month,
    day: parts.day,
    hour,
    minute: parts.minute,
    second: parts.second,
    weekday: parts.weekday,
  }
}

export const DEFAULT_PATTERN = 'YYYY-MM-DD HH:mm:ss'

/** Format a timestamp with YYYY/MM/DD/HH/mm/ss/SSS/ddd tokens. */
export function formatTimestamp(ms: number, zone: string, pattern: string = DEFAULT_PATTERN): string {
  const p = getZonedParts(ms, zone)
  if (!p) return ''
  const millis = String(new Date(ms).getUTCMilliseconds()).padStart(3, '0')
  const tokens: Record<string, string> = {
    YYYY: p.year,
    MM: p.month,
    DD: p.day,
    HH: p.hour,
    mm: p.minute,
    ss: p.second,
    SSS: millis,
    ddd: p.weekday,
  }
  return pattern.replace(/YYYY|MM|DD|HH|mm|ss|SSS|ddd/g, token => tokens[token])
}

export interface TimestampRows {
  formatted: string
  utc: string
  iso: string
  seconds: string
  millis: string
  micros: string
  nanos: string
  custom: string
}

/** Build the complete result set for one parsed value. */
export function buildTimestampRows(value: TimestampValue, zone: string, pattern: string = DEFAULT_PATTERN): TimestampRows {
  const { ms, nanos } = value
  return {
    formatted: formatTimestamp(ms, zone),
    utc: formatTimestamp(ms, 'UTC'),
    iso: new Date(ms).toISOString(),
    seconds: floorDiv(nanos, UNIT_NS.s).toString(),
    millis: floorDiv(nanos, UNIT_NS.ms).toString(),
    micros: floorDiv(nanos, UNIT_NS.us).toString(),
    nanos: nanos.toString(),
    custom: formatTimestamp(ms, zone, pattern),
  }
}

export type TimestampRowKey = 'formatted' | 'utc' | 'iso' | 's' | 'ms' | 'us' | 'ns' | 'custom'

/**
 * Value to feed back into the input so a round trip keeps the same instant.
 * Zone-dependent text rows (formatted/utc/custom) have no offset attached and
 * would be re-parsed in local time, so they reuse the ISO form instead.
 */
export function timestampRowReuse(key: TimestampRowKey, rows: TimestampRows): string {
  switch (key) {
    case 'formatted':
    case 'utc':
    case 'iso':
    case 'custom':
      return rows.iso
    case 's':
      return rows.seconds
    case 'ms':
      return rows.millis
    case 'us':
      return rows.micros
    case 'ns':
      return rows.nanos
  }
}

export interface TimeDelta {
  days: number
  hours: number
  minutes: number
  seconds: number
}

/** Add (or subtract, via a negative delta) a duration to a millisecond base. */
export function addDuration(baseMs: number, delta: TimeDelta, sign: 1 | -1 = 1): number {
  const total =
    ((delta.days * 24 + delta.hours) * 60 + delta.minutes) * 60 + delta.seconds
  const result = baseMs + sign * total * 1000
  return Number.isFinite(result) ? Math.max(-MAX_DATE_MS, Math.min(MAX_DATE_MS, result)) : baseMs
}

export interface TimeZoneOption {
  value: string
  label: string
  /** Localized display name, e.g. "中国标准时间" / "Central European Time". */
  name: string
  /** Current offset east of UTC in minutes (e.g. 480 for UTC+08:00). */
  offsetMinutes: number
}

const FALLBACK_TIMEZONES = [
  'Asia/Shanghai',
  'Asia/Tokyo',
  'Europe/London',
  'America/New_York',
  'America/Los_Angeles',
]

/**
 * Every IANA zone the runtime knows about, plus UTC. Sourced from
 * `Intl.supportedValuesOf` so no timezone table is bundled; falls back to a
 * short static list on runtimes without it.
 */
export function listTimeZones(): string[] {
  const supportedValuesOf = (Intl as unknown as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf
  let zones: string[]
  try {
    zones = supportedValuesOf ? supportedValuesOf.call(Intl, 'timeZone') : FALLBACK_TIMEZONES
  } catch {
    zones = FALLBACK_TIMEZONES
  }
  const unique = new Set(zones)
  unique.add('UTC')
  return [...unique].sort((a, b) => a.localeCompare(b, 'en'))
}

/** Current offset of `zone` (or local time) at `ms`, in minutes east of UTC. */
export function getUtcOffsetMinutes(ms: number, zone: string): number {
  try {
    const name = new Intl.DateTimeFormat('en-US', {
      timeZone: zone === 'local' ? undefined : zone,
      timeZoneName: 'longOffset',
    }).formatToParts(ms).find(part => part.type === 'timeZoneName')?.value
    const m = /^GMT([+-])(\d{2}):(\d{2})$/.exec(name ?? '')
    if (!m) return 0
    const minutes = Number(m[2]) * 60 + Number(m[3])
    return m[1] === '-' ? -minutes : minutes
  } catch {
    return 0
  }
}

/** Format an offset in minutes as "UTC", "UTC+08:00" or "UTC-03:30". */
export function formatUtcOffset(offsetMinutes: number): string {
  if (offsetMinutes === 0) return 'UTC'
  const sign = offsetMinutes < 0 ? '-' : '+'
  const abs = Math.abs(offsetMinutes)
  return `UTC${sign}${String(Math.floor(abs / 60)).padStart(2, '0')}:${String(abs % 60).padStart(2, '0')}`
}

function localizedZoneName(ms: number, zone: string, locale: string): string {
  for (const style of ['longGeneric', 'long'] as const) {
    try {
      const name = new Intl.DateTimeFormat(locale, {
        timeZone: zone,
        timeZoneName: style,
      }).formatToParts(ms).find(part => part.type === 'timeZoneName')?.value
      // Some zones (e.g. UTC) only resolve to a raw "GMT+00:00" placeholder.
      if (name && !/^(GMT|UTC)[+-−]?\d/.test(name)) return name
    } catch {
      // try next style
    }
  }
  return zone
}

/** Parse a search query like "+8", "utc+8", "gmt+8" or "+08:00" into minutes. */
function offsetQueryMinutes(query: string): number | null {
  const m = /^(?:(?:utc|gmt))?([+-])(\d{1,2})(?::?(\d{2}))?$/.exec(query)
  if (!m) return null
  const minutes = Number(m[2]) * 60 + Number(m[3] ?? 0)
  return m[1] === '-' ? -minutes : minutes
}

/**
 * Zone picker entries in the Windows style: "(UTC+08:00) 中国标准时间 (Asia/Shanghai)",
 * sorted by offset. `local` is pinned first. Every localized zone is tagged
 * with its full IANA id so the list stays unambiguous.
 */
export function buildTimeZoneOptions(nowMs: number, localLabel: string, locale: string = 'en'): TimeZoneOption[] {
  const localOffset = getUtcOffsetMinutes(nowMs, 'local')
  const entries = listTimeZones().map(zone => ({
    zone,
    offsetMinutes: getUtcOffsetMinutes(nowMs, zone),
    name: localizedZoneName(nowMs, zone, locale),
  }))
  const zones = entries
    .sort((a, b) =>
      a.offsetMinutes - b.offsetMinutes
      || a.name.localeCompare(b.name, locale)
      || a.zone.localeCompare(b.zone, 'en')
    )
    .map(entry => {
      const display = entry.zone.includes('/') && entry.name !== entry.zone
        ? `${entry.name} (${entry.zone})`
        : entry.name
      return {
        value: entry.zone,
        label: `(${formatUtcOffset(entry.offsetMinutes)}) ${display}`,
        name: entry.name,
        offsetMinutes: entry.offsetMinutes,
      }
    })
  return [
    {
      value: 'local',
      label: `(${formatUtcOffset(localOffset)}) ${localLabel}`,
      name: localLabel,
      offsetMinutes: localOffset,
    },
    ...zones,
  ]
}

/**
 * Picker search: matches IANA id and localized name; offset queries such as
 * "+8", "+08:00", "utc+8" or "gmt-5" match numerically. A bare "utc" matches
 * only the UTC entry.
 */
export function matchesTimeZoneQuery(option: TimeZoneOption, query: string): boolean {
  const normalize = (s: string) => s.toLowerCase().replace(/[\s_]+/g, '')
  const q = normalize(query)
  if (!q) return true
  const offsetQuery = offsetQueryMinutes(q)
  if (offsetQuery !== null) return option.offsetMinutes === offsetQuery
  const labelText = option.label.replace(/^\([^)]*\)\s*/, '')
  return normalize(`${option.value} ${option.name} ${labelText}`).includes(q)
}
