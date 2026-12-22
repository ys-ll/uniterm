import { describe, expect, it } from 'vitest'
import {
  addDuration,
  buildTimestampRows,
  formatTimestamp,
  getZonedParts,
  parseDateInput,
  parseTimestampInput,
  parseTimestampValue,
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
})

describe('addDuration', () => {
  it('adds and subtracts compound durations', () => {
    const base = Date.UTC(2026, 0, 1, 0, 0, 0)
    expect(addDuration(base, { days: 1, hours: 2, minutes: 3, seconds: 4 })).toBe(base + 93784000)
    expect(addDuration(base, { days: 1, hours: 2, minutes: 3, seconds: 4 }, -1)).toBe(base - 93784000)
  })
})
