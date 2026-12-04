import { describe, it, expect } from 'vitest'
import { matchesSearchText, warmPinyinCache } from './pinyinSearch'

describe('matchesSearchText', () => {
  it('matches raw substring (existing behavior)', () => {
    expect(matchesSearchText('控制节点', '控制')).toBe(true)
    expect(matchesSearchText('Web Server 10.71.1.5', '10.71')).toBe(true)
    expect(matchesSearchText('prod ssh gateway', 'SSH')).toBe(true)
    expect(matchesSearchText('控制节点', '节点控')).toBe(false)
  })

  it('returns true on empty query', () => {
    expect(matchesSearchText('控制节点', '')).toBe(true)
  })

  it('matches full pinyin without tones', () => {
    expect(matchesSearchText('控制节点', 'kongzhijiedian')).toBe(true)
    expect(matchesSearchText('研发环境', 'yanfahuanjing')).toBe(true)
  })

  it('matches initials', () => {
    expect(matchesSearchText('控制节点', 'kzjd')).toBe(true)
    expect(matchesSearchText('研发环境 RDP', 'yfhj')).toBe(true)
  })

  it('matches subsequences of initials', () => {
    expect(matchesSearchText('控制节点', 'kz')).toBe(true)
    expect(matchesSearchText('控制节点', 'kjd')).toBe(true)
    expect(matchesSearchText('控制节点', 'dz')).toBe(false)
  })

  it('matches mixed Chinese and non-Chinese text', () => {
    expect(matchesSearchText('控制节点-10.71.1.5', 'kzjd-10.71')).toBe(true)
    expect(matchesSearchText('研发环境 ssh', 'yfhjssh')).toBe(true)
    expect(matchesSearchText('控制节点-10.71.1.5', '10.71')).toBe(true)
  })

  it('does not match when query has characters outside pinyin scope', () => {
    expect(matchesSearchText('控制节点', 'kzjd!')).toBe(false)
  })

  it('does not run pinyin matching on pure-number queries', () => {
    expect(matchesSearchText('控制节点-10.71.1.5', '11')).toBe(false)
  })

  it('does not run pinyin matching on non-CJK text', () => {
    // "wskjl" is not a substring of "Web Server"; without CJK there is no
    // pinyin fallback so this stays a plain substring test.
    expect(matchesSearchText('Web Server', 'wskjl')).toBe(false)
  })

  it('is case-insensitive', () => {
    expect(matchesSearchText('控制节点', 'KZJD')).toBe(true)
    expect(matchesSearchText('Web Server', 'WEB')).toBe(true)
  })
})

describe('warmPinyinCache', () => {
  it('pre-warms forms so matching works after warming', () => {
    warmPinyinCache(['生产数据库', 'Web Server 10.1'])
    expect(matchesSearchText('生产数据库', 'scsjk')).toBe(true)
    expect(matchesSearchText('Web Server 10.1', '10.1')).toBe(true)
  })

  it('is idempotent and tolerates repeated calls', () => {
    warmPinyinCache(['研发环境'])
    warmPinyinCache(['研发环境'])
    expect(matchesSearchText('研发环境', 'yfhj')).toBe(true)
  })
})
