import { describe, expect, it } from 'vitest'
import {
  clampQuality,
  formatBytes,
  formatExtension,
  isSupportedImage,
  outputFileName,
  qualityToRatio,
  resizeDimensions,
  savingsPercent,
  scaledDimensions,
} from './imageTool'

describe('imageTool', () => {
  describe('formatExtension / outputFileName', () => {
    it('maps mime types to extensions', () => {
      expect(formatExtension('image/jpeg')).toBe('jpg')
      expect(formatExtension('image/png')).toBe('png')
      expect(formatExtension('image/webp')).toBe('webp')
    })

    it('replaces the original extension and appends a suffix', () => {
      expect(outputFileName('photo.PNG', 'image/webp')).toBe('photo-compressed.webp')
      expect(outputFileName('archive.tar.gz', 'image/jpeg')).toBe('archive.tar-compressed.jpg')
      expect(outputFileName('', 'image/png')).toBe('image-compressed.png')
    })
  })

  describe('formatBytes', () => {
    it('formats bytes in human readable units', () => {
      expect(formatBytes(0)).toBe('0 B')
      expect(formatBytes(-5)).toBe('0 B')
      expect(formatBytes(512)).toBe('512 B')
      expect(formatBytes(2048)).toBe('2 KB')
      expect(formatBytes(3 * 1024 * 1024)).toBe('3.00 MB')
    })
  })

  describe('scaledDimensions', () => {
    it('keeps the original size when it fits', () => {
      expect(scaledDimensions(800, 600, 1920)).toEqual({ width: 800, height: 600 })
    })

    it('scales down proportionally and never upscales', () => {
      expect(scaledDimensions(3840, 2160, 1920)).toEqual({ width: 1920, height: 1080 })
      expect(scaledDimensions(100, 50, 0)).toEqual({ width: 100, height: 50 })
      expect(scaledDimensions(0, 0, 1920)).toEqual({ width: 0, height: 0 })
    })

    it('rounds small dimensions to at least one pixel', () => {
      expect(scaledDimensions(10000, 10, 1)).toEqual({ width: 1, height: 1 })
    })
  })

  describe('resizeDimensions', () => {
    const size = { width: 3840, height: 2160 }

    it('resizes by max edge', () => {
      expect(resizeDimensions(size.width, size.height, { mode: 'maxEdge', value: 1920, keepAspect: true }))
        .toEqual({ width: 1920, height: 1080 })
    })

    it('resizes by width and height keeping aspect', () => {
      expect(resizeDimensions(size.width, size.height, { mode: 'width', value: 1280, keepAspect: true }))
        .toEqual({ width: 1280, height: 720 })
      expect(resizeDimensions(size.width, size.height, { mode: 'height', value: 540, keepAspect: true }))
        .toEqual({ width: 960, height: 540 })
    })

    it('resizes without keeping aspect', () => {
      expect(resizeDimensions(size.width, size.height, {
        mode: 'width', value: 800, keepAspect: false, targetHeight: 600,
      })).toEqual({ width: 800, height: 600 })
    })

    it('resizes by scale percentage', () => {
      expect(resizeDimensions(200, 100, { mode: 'scale', value: 50, keepAspect: true }))
        .toEqual({ width: 100, height: 50 })
    })

    it('clamps invalid values and never returns zero', () => {
      expect(resizeDimensions(200, 100, { mode: 'scale', value: 0, keepAspect: true }))
        .toEqual({ width: 200, height: 100 })
      expect(resizeDimensions(10, 5, { mode: 'scale', value: 1, keepAspect: true }))
        .toEqual({ width: 1, height: 1 })
    })
  })

  describe('quality helpers', () => {
    it('clamps quality into the supported range', () => {
      expect(clampQuality(75)).toBe(75)
      expect(clampQuality(1)).toBe(10)
      expect(clampQuality(200)).toBe(95)
      expect(clampQuality(NaN)).toBe(75)
    })

    it('converts percent quality to a 0..1 ratio', () => {
      expect(qualityToRatio(80)).toBeCloseTo(0.8)
      expect(qualityToRatio(10)).toBeCloseTo(0.1)
    })
  })

  describe('savingsPercent', () => {
    it('computes the saved percentage', () => {
      expect(savingsPercent(1000, 250)).toBe(75)
      expect(savingsPercent(1000, 1200)).toBe(0)
      expect(savingsPercent(0, 100)).toBe(0)
    })
  })

  describe('isSupportedImage', () => {
    it('accepts common image types', () => {
      expect(isSupportedImage('image/jpeg')).toBe(true)
      expect(isSupportedImage('image/png')).toBe(true)
      expect(isSupportedImage('image/webp')).toBe(true)
    })

    it('rejects non-image types', () => {
      expect(isSupportedImage('text/plain')).toBe(false)
      expect(isSupportedImage('')).toBe(false)
    })
  })
})
