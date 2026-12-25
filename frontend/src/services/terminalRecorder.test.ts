import { describe, it, expect } from 'vitest'
import { parseCastContent } from './terminalRecorder'

// parseCastContent parses asciinema cast v2 file content into a replayable
// event sequence. These tests cover header parsing, event extraction,
// duration calculation, tolerance for invalid lines and edge cases; it is a
// pure function with no Wails binding dependency.

// Build a standard cast v2 header line.
function headerLine(width = 80, height = 24, timestamp = 1700000000): string {
  return JSON.stringify({ version: 2, width, height, timestamp, env: { SHELL: '/bin/bash', TERM: 'xterm-256color' } })
}

// Build an event line [elapsed, type, data].
function eventLine(time: number, type: 'o' | 'i', data: string): string {
  return JSON.stringify([time, type, data])
}

describe('parseCastContent', () => {
  it('parses standard cast v2 content: header + multiple output events', () => {
    const content = [
      headerLine(120, 40),
      eventLine(0.5, 'o', 'Hello'),
      eventLine(1.2, 'o', ' World\n'),
      eventLine(2.0, 'o', '$ '),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.header).not.toBeNull()
    expect(result.header!.version).toBe(2)
    expect(result.header!.width).toBe(120)
    expect(result.header!.height).toBe(40)
    expect(result.header!.timestamp).toBe(1700000000)
    expect(result.header!.env?.SHELL).toBe('/bin/bash')
    expect(result.header!.env?.TERM).toBe('xterm-256color')

    expect(result.events).toHaveLength(3)
    expect(result.events[0]).toEqual({ time: 0.5, type: 'o', data: 'Hello' })
    expect(result.events[1]).toEqual({ time: 1.2, type: 'o', data: ' World\n' })
    expect(result.events[2]).toEqual({ time: 2.0, type: 'o', data: '$ ' })

    // Duration is the last frame (maximum time).
    expect(result.duration).toBe(2.0)
  })

  it('parses content containing input events ("i" type)', () => {
    const content = [
      headerLine(),
      eventLine(0.1, 'o', 'prompt$ '),
      eventLine(0.3, 'i', 'ls'),
      eventLine(0.35, 'i', '\r'),
      eventLine(0.5, 'o', 'file.txt\n'),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.events).toHaveLength(4)
    expect(result.events[1].type).toBe('i')
    expect(result.events[1].data).toBe('ls')
    expect(result.events[2].type).toBe('i')
    expect(result.events[2].data).toBe('\r')
    expect(result.duration).toBe(0.5)
  })

  it('returns an empty result for an empty string', () => {
    const result = parseCastContent('')
    expect(result.header).toBeNull()
    expect(result.events).toHaveLength(0)
    expect(result.duration).toBe(0)
  })

  it('parses content with only a header and no events', () => {
    const content = headerLine(80, 24)
    const result = parseCastContent(content)
    expect(result.header).not.toBeNull()
    expect(result.header!.width).toBe(80)
    expect(result.events).toHaveLength(0)
    expect(result.duration).toBe(0)
  })

  it('skips invalid lines that cannot be parsed and keeps valid events', () => {
    const content = [
      headerLine(),
      eventLine(0.5, 'o', 'valid'),
      'this is not json',
      '{"not":"an array"}',
      '[1.0, "o"]', // missing data field (length < 3)
      '["not_number", "o", "data"]', // first element is not a number
      eventLine(1.5, 'o', 'also valid'),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.events).toHaveLength(2)
    expect(result.events[0].data).toBe('valid')
    expect(result.events[1].data).toBe('also valid')
    expect(result.duration).toBe(1.5)
  })

  it('takes duration from the maximum event time (not the last line)', () => {
    const content = [
      headerLine(),
      eventLine(5.0, 'o', 'late'),
      eventLine(1.0, 'o', 'early'),
      eventLine(3.0, 'o', 'middle'),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.duration).toBe(5.0)
    // Events stay in encounter order (not sorted).
    expect(result.events[0].time).toBe(5.0)
    expect(result.events[1].time).toBe(1.0)
    expect(result.events[2].time).toBe(3.0)
  })

  it('handles content with blank lines and leading/trailing whitespace', () => {
    const content = [
      '',
      headerLine(100, 30),
      '',
      eventLine(0.2, 'o', 'data'),
      '',
      '',
    ].join('\n')
    const result = parseCastContent(content)

    // First line is empty; the header is on the first non-empty line starting with '{'.
    expect(result.header).not.toBeNull()
    expect(result.header!.width).toBe(100)
    expect(result.events).toHaveLength(1)
    expect(result.events[0].data).toBe('data')
    expect(result.duration).toBe(0.2)
  })

  it('handles a non-JSON header line (skips it and keeps parsing events)', () => {
    const content = [
      'not a json header',
      eventLine(0.5, 'o', 'event without header'),
    ].join('\n')
    const result = parseCastContent(content)

    // First line is not JSON, so header is null.
    expect(result.header).toBeNull()
    // Events are still parsed after the first line fails as a header.
    expect(result.events).toHaveLength(1)
    expect(result.events[0].data).toBe('event without header')
  })

  it('handles terminal output data containing special characters', () => {
    const specialData = '\x1b[31mred text\x1b[0m\t\n\r\\'
    const content = [
      headerLine(),
      eventLine(0.1, 'o', specialData),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.events).toHaveLength(1)
    expect(result.events[0].data).toBe(specialData)
  })

  it('parses a header with an empty env object', () => {
    const content = [
      JSON.stringify({ version: 2, width: 80, height: 24, timestamp: 0, env: {} }),
      eventLine(1.0, 'o', 'test'),
    ].join('\n')
    const result = parseCastContent(content)

    expect(result.header).not.toBeNull()
    expect(result.header!.env).toEqual({})
    expect(result.events).toHaveLength(1)
  })

  it('accumulates duration correctly across many frames', () => {
    const lines = [headerLine()]
    const count = 100
    for (let i = 1; i <= count; i++) {
      lines.push(eventLine(i * 0.1, 'o', `frame ${i}`))
    }
    const result = parseCastContent(lines.join('\n'))

    expect(result.events).toHaveLength(count)
    expect(result.duration).toBeCloseTo(count * 0.1, 5)
  })
})
