import { describe, expect, it } from 'vitest'
import {
  DEFAULT_SETTINGS,
  normalizeTabCloseButton,
  resolveTabCloseButtonPosition,
} from './settings'

describe('tabCloseButton settings', () => {
  it('defaults to auto', () => {
    expect(DEFAULT_SETTINGS.tabCloseButton).toBe('auto')
  })

  it('normalizes valid values and falls back to auto for empty or unknown values', () => {
    expect(normalizeTabCloseButton('auto')).toBe('auto')
    expect(normalizeTabCloseButton('left')).toBe('left')
    expect(normalizeTabCloseButton('right')).toBe('right')
    expect(normalizeTabCloseButton('')).toBe('auto')
    expect(normalizeTabCloseButton(undefined)).toBe('auto')
    expect(normalizeTabCloseButton(null)).toBe('auto')
    expect(normalizeTabCloseButton('center')).toBe('auto')
  })

  it('resolves auto to left on macOS and right on Windows, Linux, and mobile', () => {
    expect(resolveTabCloseButtonPosition('auto', 'darwin')).toBe('left')
    expect(resolveTabCloseButtonPosition('auto', 'windows')).toBe('right')
    expect(resolveTabCloseButtonPosition('auto', 'linux')).toBe('right')
    expect(resolveTabCloseButtonPosition('auto', 'android')).toBe('right')
    expect(resolveTabCloseButtonPosition('auto', 'ios')).toBe('right')
    expect(resolveTabCloseButtonPosition('', 'windows')).toBe('right')
    expect(resolveTabCloseButtonPosition(undefined, 'darwin')).toBe('left')
  })

  it('preserves explicit left or right choices regardless of platform', () => {
    expect(resolveTabCloseButtonPosition('left', 'windows')).toBe('left')
    expect(resolveTabCloseButtonPosition('left', 'linux')).toBe('left')
    expect(resolveTabCloseButtonPosition('right', 'darwin')).toBe('right')
    expect(resolveTabCloseButtonPosition('right', 'windows')).toBe('right')
  })
})
