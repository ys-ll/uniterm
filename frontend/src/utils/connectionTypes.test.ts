// Regression tests for the connection-type registry lookups: every entry
// resolves an icon, label and color, the group (directory) entry exposes the
// closed/open folder pair, and the string-based lookup used by TabItem stays
// type-correct (a bare string must not be treated as a {type} object).
import { describe, it, expect } from 'vitest'
import { CONNECTION_TYPES, connectionTypeInfo, connectionTypeIcon, connectionTypeIconOfKind, connectionTypeLabel, connectionTypeColorOfKind, connectionGroupIcon } from './connectionTypes'

describe('connectionTypes registry', () => {
  it('gives every entry an icon and label', () => {
    for (const info of CONNECTION_TYPES) {
      expect(info.icon, info.type).toBeTruthy()
      expect(info.label, info.type).toBeTruthy()
      expect(connectionTypeInfo(info.type), info.type).toBeTruthy()
      expect(connectionTypeIconOfKind(info.type), info.type).toBeTruthy()
    }
  })

  it('resolves icons from config objects and bare type strings', () => {
    expect(connectionTypeIcon({ type: 'ssh' })).toBeTruthy()
    expect(connectionTypeIcon(null)).toBeUndefined()
    // the object helper must not silently resolve for a bare string
    expect(connectionTypeIcon('ssh' as never)).toBeUndefined()
  })

  it('labels filter keys for discriminated subtypes', () => {
    expect(connectionTypeLabel('database:mysql')).toBe('MySQL')
    expect(connectionTypeLabel('container:docker')).toBe('Docker')
    expect(connectionTypeLabel('redis')).toBe('Redis')
  })

  it('resolves icon colors from dedicated per-category variables', () => {
    expect(connectionTypeColorOfKind('ssh')).toBe('var(--cat-terminal)')
    expect(connectionTypeColorOfKind('sftp')).toBe('var(--cat-filetransfer)')
    expect(connectionTypeColorOfKind('database')).toBe('var(--cat-sql)')
    expect(connectionTypeColorOfKind('redis')).toBe('var(--cat-nosql)')
    expect(connectionTypeColorOfKind('k8s')).toBe('var(--cat-container)')
    expect(connectionTypeColorOfKind('group')).toBe('var(--cat-group)')
    expect(connectionTypeColorOfKind('nonexistent')).toBeUndefined()
  })

  it('exposes the closed/open folder pair for groups', () => {
    const info = connectionTypeInfo('group')!
    expect(info.icon).toBeTruthy()
    expect(info.iconOpen).toBeTruthy()
    expect(connectionGroupIcon(false)).toBe(info.icon)
    expect(connectionGroupIcon(true)).toBe(info.iconOpen)
  })
})
