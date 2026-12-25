import { describe, expect, it } from 'vitest'
import {
  applyParamsToUrl,
  buildQueryString,
  buildUrl,
  convertUrl,
  inspectUrl,
  parseQueryParams,
} from './urlTool'

describe('convertUrl', () => {
  it('encodes with both URI scopes', () => {
    const raw = 'https://example.com/a b?q=hello world#x'
    expect(convertUrl(raw, 'encode', 'uri').value).toBe('https://example.com/a%20b?q=hello%20world#x')
    expect(convertUrl(raw, 'encode', 'component').value).toBe('https%3A%2F%2Fexample.com%2Fa%20b%3Fq%3Dhello%20world%23x')
  })

  it('decodes with both URI scopes and reports invalid input', () => {
    expect(convertUrl('hello%20world', 'decode', 'component').value).toBe('hello world')
    expect(convertUrl('https://example.com/a%20b', 'decode', 'uri').value).toBe('https://example.com/a b')
    const bad = convertUrl('%E0%A4%A', 'decode', 'component')
    expect(bad.error).toBe(true)
    expect(bad.value).toBe('%E0%A4%A')
  })

  it('returns empty input unchanged', () => {
    expect(convertUrl('', 'encode', 'uri')).toEqual({ value: '', error: false })
  })
})

describe('inspectUrl', () => {
  const url = 'https://user@example.com:8443/a%20b?q=hello%20world&page=2#top'

  it('exposes all fields and decoded values', () => {
    const result = inspectUrl(url)
    expect(result.ok).toBe(true)
    expect(result.view?.protocol).toBe('https:')
    expect(result.view?.host).toBe('example.com:8443')
    expect(result.view?.hostname).toBe('example.com')
    expect(result.view?.port).toBe('8443')
    expect(result.view?.origin).toBe('https://example.com:8443')
    expect(result.view?.pathname).toBe('/a%20b')
    expect(result.view?.decodedPath).toBe('/a b')
    expect(result.view?.decodedQuery).toBe('q=hello world&page=2')
    expect(result.view?.username).toBe('user')
  })

  it('rejects missing scheme and malformed URLs', () => {
    expect(inspectUrl('example.com/path').ok).toBe(false)
    expect(inspectUrl('https://').ok).toBe(false)
    expect(inspectUrl('').ok).toBe(false)
  })
})

describe('query params', () => {
  it('keeps repeated keys and decodes values', () => {
    const result = parseQueryParams('https://example.com/search?q=uniterm&tag=vue&tag=ssh&empty=')
    expect(result.ok).toBe(true)
    expect(result.params).toEqual([
      { key: 'q', value: 'uniterm' },
      { key: 'tag', value: 'vue' },
      { key: 'tag', value: 'ssh' },
      { key: 'empty', value: '' },
    ])
  })

  it('rejects invalid URLs', () => {
    expect(parseQueryParams('not a url').ok).toBe(false)
  })

  it('builds an encoded query string and skips empty keys', () => {
    expect(buildQueryString([{ key: 'q', value: 'hello world' }, { key: '', value: 'x' }])).toBe('?q=hello%20world')
    expect(buildQueryString([])).toBe('')
  })

  it('applies edited params back to the URL', () => {
    const result = applyParamsToUrl('https://example.com/search?q=old#top', [{ key: 'q', value: 'new value' }])
    expect(result).toBe('https://example.com/search?q=new%20value#top')
  })

  it('clears all params from the URL', () => {
    expect(applyParamsToUrl('https://example.com/search?q=old#top', []))
      .toBe('https://example.com/search#top')
  })
})

describe('buildUrl', () => {
  it('assembles all fields', () => {
    expect(buildUrl({
      protocol: 'https:', host: 'example.com', port: '8443', path: 'path/to/page',
      query: '?q=uniterm', hash: '#top',
    })).toBe('https://example.com:8443/path/to/page?q=uniterm#top')
  })

  it('omits optional fields and defaults the protocol', () => {
    expect(buildUrl({ protocol: '', host: 'example.com', port: '', path: '', query: '', hash: '' }))
      .toBe('https://example.com/')
  })

  it('returns empty when host is missing', () => {
    expect(buildUrl({ protocol: 'https', host: '', port: '', path: '/', query: '', hash: '' })).toBe('')
  })
})
