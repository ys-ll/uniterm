import { describe, expect, it } from 'vitest'
import {
  addDuration,
  buildTimeZoneOptions,
  buildTimestampRows,
  formatTimestamp,
  formatUtcOffset,
  getUtcOffsetMinutes,
  getZonedParts,
  listTimeZones,
  matchesTimeZoneQuery,
  parseDateInput,
  parseTimestampInput,
  parseTimestampValue,
  timestampRowReuse,
} from './timestampFormat'

describe('parseTimestampInput', () => {
  it('detects seconds, milliseconds, microseconds and nanoseconds by digit count', () => {
    expect(parseTimestampInput('1764828655', 's')?.ms).toBe(1764828655000)
    expect(parseTimestampInput('1764828655123', 'ms')?.ms).toBe(1764828655123)
    expect(parseTimestampInput('1764828655123456', 'us')?.nanos.toString()).toBe('1764828655123456000')
    expect(parseTimestampInput('1764828655123456789', 'ns')?.nanos.toString()).toBe('1764828655123456789')
  })

  it('floors sub-millisecond values and handles negatives', () => {
    expect(parseTimestampInput('1764828655123456789', 'ns')?.ms).toBe(1764828655123)
    expect(parseTimestampInput('-1', 's')?.nanos.toString()).toBe('-1000000000')
    expect(parseTimestampInput('-1', 's')?.ms).toBe(-1000)
  })

  it('rejects malformed, oversized and out-of-range values', () => {
    expect(parseTimestampInput('12ab', 's')).toBeNull()
    expect(parseTimestampInput('12345678901234567890', 'ns')).toBeNull()
  })
})

describe('parseDateInput', () => {
  it('parses timezone-less dates in local time', () => {
    const d = parseDateInput('2026-12-04 15:00:00')
    expect(d).not.toBeNull()
    expect(d?.getHours()).toBe(15)
  })

  it('accepts explicit timezone strings and fractional seconds', () => {
    expect(parseDateInput('2026-12-04T15:00:00Z')?.toISOString()).toBe('2026-12-04T15:00:00.000Z')
    expect(parseDateInput('2026-12-04 15:00:00.250')?.getMilliseconds()).toBe(250)
  })

  it('rejects rolled-over fields', () => {
    expect(parseDateInput('2026-13-01')).toBeNull()
    expect(parseDateInput('2026-02-30')).toBeNull()
    expect(parseDateInput('2026-12-04 15:00:60')).toBeNull()
    expect(parseDateInput('not a date')).toBeNull()
  })

  it('routes numeric input through the timestamp parser', () => {
    expect(parseDateInput('1764828655')?.getTime()).toBe(1764828655000)
    expect(parseTimestampValue('2026-12-04 15:00:00', 's')?.ms).toBe(parseDateInput('2026-12-04 15:00:00')?.getTime())
  })
})

describe('formatting', () => {
  const ms = Date.UTC(2026, 11, 4, 7, 5, 3, 42)

  it('formats in UTC and named zones', () => {
    expect(formatTimestamp(ms, 'UTC')).toBe('2026-12-04 07:05:03')
    expect(formatTimestamp(ms, 'Asia/Shanghai')).toBe('2026-12-04 15:05:03')
    expect(getZonedParts(ms, 'UTC')?.weekday).toBe('Fri')
  })

  it('supports custom tokens and falls back on invalid zones', () => {
    expect(formatTimestamp(ms, 'UTC', 'ddd YYYY/MM/DD HH:mm:ss.SSS')).toBe('Fri 2026/12/04 07:05:03.042')
    expect(formatTimestamp(ms, 'Not/AZone')).toBe('')
  })

  it('exposes exact sub-millisecond values in the result rows', () => {
    const value = parseTimestampInput('1764828655123456789', 'ns')!
    const rows = buildTimestampRows(value, 'UTC')
    expect(rows.millis).toBe('1764828655123')
    expect(rows.micros).toBe('1764828655123456')
    expect(rows.nanos).toBe('1764828655123456789')
    expect(rows.iso).toBe('2025-12-04T06:10:55.123Z')
  })

  it('round-trips every row through its reuse value in a non-local zone', () => {
    const value = parseTimestampInput('1764828655', 's')!
    const rows = buildTimestampRows(value, 'Asia/Shanghai')
    const keys = ['formatted', 'utc', 'iso', 's', 'ms', 'us', 'ns', 'custom'] as const
    for (const key of keys) {
      const reparsed = parseTimestampValue(timestampRowReuse(key, rows), 'ms')
      expect(reparsed?.ms, key).toBe(value.ms)
    }
    expect(timestampRowReuse('utc', rows)).toBe(rows.iso)
  })
})

describe('addDuration', () => {
  it('adds and subtracts compound durations', () => {
    const base = Date.UTC(2026, 0, 1, 0, 0, 0)
    expect(addDuration(base, { days: 1, hours: 2, minutes: 3, seconds: 4 })).toBe(base + 93784000)
    expect(addDuration(base, { days: 1, hours: 2, minutes: 3, seconds: 4 }, -1)).toBe(base - 93784000)
  })
})

describe('time zone picker', () => {
  const dec = Date.UTC(2026, 11, 4, 12, 0, 0)

  it('computes and formats UTC offsets in Windows style', () => {
    expect(getUtcOffsetMinutes(dec, 'Asia/Shanghai')).toBe(480)
    expect(getUtcOffsetMinutes(dec, 'Asia/Kolkata')).toBe(330)
    expect(getUtcOffsetMinutes(dec, 'America/New_York')).toBe(-300)
    expect(formatUtcOffset(0)).toBe('UTC')
    expect(formatUtcOffset(480)).toBe('UTC+08:00')
    expect(formatUtcOffset(330)).toBe('UTC+05:30')
    expect(formatUtcOffset(-300)).toBe('UTC-05:00')
  })

  it('lists the full IANA set with Windows-style localized labels sorted by offset', () => {
    const zones = listTimeZones()
    expect(zones).toContain('UTC')
    expect(zones).toContain('Asia/Shanghai')
    expect(zones.length).toBeGreaterThan(50)

    const options = buildTimeZoneOptions(dec, '本地', 'zh-CN')
    expect(options[0].value).toBe('local')
    expect(options[0].label.startsWith('(UTC')).toBe(true)
    expect(options[0].label.endsWith('本地')).toBe(true)
    expect(options.find(o => o.value === 'Asia/Shanghai')?.label).toBe('(UTC+08:00) 中国标准时间 (Asia/Shanghai)')
    expect(options.find(o => o.value === 'UTC')?.label).toBe('(UTC) 协调世界时')

    const offsets = options.slice(1).map(o => o.offsetMinutes)
    expect(offsets).toEqual([...offsets].sort((a, b) => a - b))
    // Every localized zone carries its full IANA id, continent included.
    expect(options.find(o => o.value === 'Europe/Berlin')?.label).toBe('(UTC+01:00) 中欧时间 (Europe/Berlin)')
    expect(options.find(o => o.value === 'Pacific/Auckland')?.label).toBe('(UTC+13:00) 新西兰时间 (Pacific/Auckland)')
    expect(options.find(o => o.value === 'Antarctica/McMurdo')?.label).toBe('(UTC+13:00) 新西兰时间 (Antarctica/McMurdo)')
  })

  it('matches IANA ids, localized names, spaced names and offsets', () => {
    const options = buildTimeZoneOptions(dec, '本地', 'zh-CN')
    const byValue = (value: string) => options.find(o => o.value === value)!
    const shanghai = byValue('Asia/Shanghai')
    const kolkata = byValue('Asia/Calcutta')
    const tokyo = byValue('Asia/Tokyo')

    expect(matchesTimeZoneQuery(shanghai, 'shanghai')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, '中国')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, '  ')).toBe(true)
    expect(matchesTimeZoneQuery(byValue('America/New_York'), 'new york')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, '+8')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, '+08:00')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, 'utc+8')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, 'gmt+8')).toBe(true)
    expect(matchesTimeZoneQuery(kolkata, '+5:30')).toBe(true)
    expect(matchesTimeZoneQuery(tokyo, '+8')).toBe(false)
    expect(matchesTimeZoneQuery(byValue('UTC'), 'utc')).toBe(true)
    expect(matchesTimeZoneQuery(shanghai, 'utc')).toBe(false)
  })
})
