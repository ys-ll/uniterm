import { describe, expect, it } from 'vitest'
import {
  analyzeJson,
  collectContainerPaths,
  formatByteSize,
  jsonPrimitiveText,
  markMatchHtml,
  parseFormatErrorLocation,
  searchJson,
  sortJsonKeys,
  stringifyJson,
  utf8ByteLength,
} from './jsonFormat'

describe('jsonFormat helpers', () => {
  it('sorts object keys recursively while keeping array order', () => {
    const input = { b: 1, a: { z: true, y: [{ d: 1, c: 2 }, 3] } }
    const sorted = sortJsonKeys(input) as Record<string, unknown>
    expect(Object.keys(sorted)).toEqual(['a', 'b'])
    const nested = sorted.a as Record<string, unknown>
    expect(Object.keys(nested)).toEqual(['y', 'z'])
    const list = nested.y as unknown[]
    expect(Array.isArray(list)).toBe(true)
    expect(Object.keys(list[0] as Record<string, unknown>)).toEqual(['c', 'd'])
    expect(list[1]).toBe(3)
  })

  it('leaves primitives untouched when sorting', () => {
    expect(sortJsonKeys('x')).toBe('x')
    expect(sortJsonKeys(null)).toBeNull()
    expect(sortJsonKeys(42)).toBe(42)
  })

  it('stringifies with 2/4 spaces, tabs and minified mode', () => {
    const value = { a: [1, 2] }
    expect(stringifyJson(value, false, '2')).toBe('{\n  "a": [\n    1,\n    2\n  ]\n}')
    expect(stringifyJson(value, false, '4')).toContain('    "a"')
    expect(stringifyJson(value, false, 'tab')).toContain('\t"a"')
    expect(stringifyJson(value, true, '4')).toBe('{"a":[1,2]}')
  })

  it('counts node types for a mixed document', () => {
    const stats = analyzeJson({
      id: 1,
      ok: true,
      name: 'demo',
      nothing: null,
      tags: ['a', 'b'],
      child: { score: 1.5 },
    })
    expect(stats).toEqual({
      nodes: 10,
      objects: 2,
      arrays: 1,
      strings: 3,
      numbers: 2,
      booleans: 1,
      nulls: 1,
    })
  })

  it('collects paths of non-empty containers only', () => {
    const paths = collectContainerPaths({
      emptyObject: {},
      emptyArray: [],
      list: [{ nested: { value: 1 } }],
    })
    expect(paths).toEqual(['$', '$.list', '$.list[0]', '$.list[0].nested'])
  })

  it('parses Go formatter error positions', () => {
    expect(
      parseFormatErrorLocation('JSON syntax error at line 4, column 12: unexpected end of JSON input'),
    ).toEqual({ line: 4, column: 12 })
    expect(parseFormatErrorLocation('invalid JSON: boom')).toBeNull()
    expect(parseFormatErrorLocation('JSON syntax error at line 0, column 0: x')).toEqual({ line: 0, column: 0 })
  })

  it('formats primitive display text like JSON', () => {
    expect(jsonPrimitiveText('a"b')).toBe('"a\\"b"')
    expect(jsonPrimitiveText(null)).toBe('null')
    expect(jsonPrimitiveText(false)).toBe('false')
    expect(jsonPrimitiveText(12)).toBe('12')
  })

  it('finds matched paths in document order with expandable ancestors', () => {
    const data = {
      orderId: 'INS-1',
      customer: { name: '张三', tags: ['老客户', 'VIP'] },
      items: [
        { sku: 'A-100', amount: 299 },
        { sku: 'B-220', amount: 599 },
      ],
    }

    const byKey = searchJson(data, 'SKU')
    expect(byKey.hitPaths).toEqual(['$.items[0].sku', '$.items[1].sku'])
    expect(byKey.matchedPaths).toEqual(new Set(['$.items[0].sku', '$.items[1].sku']))
    expect(byKey.expandPaths).toEqual(new Set(['$', '$.items', '$.items[0]', '$.items[1]']))

    const byValue = searchJson(data, 'vip')
    expect(byValue.hitPaths).toEqual(['$.customer.tags[1]'])
    expect(byValue.expandPaths.has('$.customer.tags')).toBe(true)
    expect(byValue.matchedPaths.has('$.customer')).toBe(false)

    const byContainerKey = searchJson(data, 'customer')
    expect(byContainerKey.hitPaths).toEqual(['$.customer'])
    expect(byContainerKey.expandPaths).toEqual(new Set(['$']))
    expect(byContainerKey.matchedPaths.has('$.customer.tags')).toBe(false)

    expect(searchJson(data, '  ').hitPaths).toEqual([])
    expect(searchJson(data, 'missing').hitPaths).toEqual([])
  })

  it('matches a root primitive and array values', () => {
    expect(searchJson('hello', 'ell').hitPaths).toEqual(['$'])
    const arr = ['first', { deep: 'needle' }]
    const res = searchJson(arr, 'needle')
    expect(res.hitPaths).toEqual(['$[1].deep'])
    expect(res.expandPaths).toEqual(new Set(['$', '$[1]']))
  })

  it('wraps query occurrences in escaped mark tags', () => {
    expect(markMatchHtml('"orderId"', 'order')).toBe(
      '&quot;<mark class="json-hit">order</mark>Id&quot;',
    )
    expect(markMatchHtml('a-b-a', 'a')).toBe(
      '<mark class="json-hit">a</mark>-b-<mark class="json-hit">a</mark>',
    )
    expect(markMatchHtml('a-b-a', 'a', true)).toBe(
      '<mark class="json-hit current">a</mark>-b-<mark class="json-hit current">a</mark>',
    )
    expect(markMatchHtml('<script>', 'script')).toBe(
      '&lt;<mark class="json-hit">script</mark>&gt;',
    )
    // Regex metacharacters in the query are treated literally.
    expect(markMatchHtml('a.b', '.')).toBe('a<mark class="json-hit">.</mark>b')
    expect(markMatchHtml('plain', '')).toBe('plain')
  })

  it('formats byte sizes', () => {
    expect(formatByteSize(0)).toBe('0 B')
    expect(formatByteSize(1023)).toBe('1023 B')
    expect(formatByteSize(1536)).toBe('1.5 KB')
    expect(formatByteSize(1024 * 1024 * 2)).toBe('2.0 MB')
  })

  it('counts UTF-8 bytes', () => {
    expect(utf8ByteLength('abc')).toBe(3)
    expect(utf8ByteLength('中文')).toBe(6)
  })
})
