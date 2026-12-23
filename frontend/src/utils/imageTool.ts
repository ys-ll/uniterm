// Pure helpers shared by the image compression workbench. No DOM or Wails
// dependencies here so the sizing / formatting rules stay unit-testable.

export type ImageMime = 'image/jpeg' | 'image/png' | 'image/webp'

export interface FormatOption {
  mime: ImageMime
  label: string
  ext: string
}

export const FORMAT_OPTIONS: FormatOption[] = [
  { mime: 'image/jpeg', label: 'JPEG', ext: 'jpg' },
  { mime: 'image/webp', label: 'WebP', ext: 'webp' },
  { mime: 'image/png', label: 'PNG', ext: 'png' },
]

export type ResizeMode = 'maxEdge' | 'width' | 'height' | 'scale'

export interface ResizeOptions {
  mode: ResizeMode
  value: number
  keepAspect: boolean
  targetHeight?: number
  targetWidth?: number
}

export interface Dimensions {
  width: number
  height: number
}

export function formatExtension(mime: ImageMime): string {
  return FORMAT_OPTIONS.find(option => option.mime === mime)?.ext ?? 'jpg'
}

export function outputFileName(name: string, mime: ImageMime): string {
  const base = name.replace(/\.[^.]+$/, '') || 'image'
  return `${base}-compressed.${formatExtension(mime)}`
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${Math.round(bytes)} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

// Scale down to fit maxWidth while preserving aspect ratio. Never upscale.
export function scaledDimensions(width: number, height: number, maxWidth: number): Dimensions {
  if (!(width > 0) || !(height > 0)) return { width: 0, height: 0 }
  if (!(maxWidth > 0) || maxWidth >= width) return { width, height }
  const scale = maxWidth / width
  return { width: Math.round(maxWidth), height: Math.max(1, Math.round(height * scale)) }
}

export function resizeDimensions(width: number, height: number, options: ResizeOptions): Dimensions {
  if (!(width > 0) || !(height > 0)) return { width: 0, height: 0 }
  const value = options.value
  if (!(value > 0)) return { width, height }

  if (options.mode === 'scale') {
    const scale = value / 100
    return {
      width: Math.max(1, Math.round(width * scale)),
      height: Math.max(1, Math.round(height * scale)),
    }
  }

  if (options.mode === 'width') {
    const w = Math.max(1, Math.round(value))
    if (!options.keepAspect) {
      return { width: w, height: Math.max(1, Math.round(options.targetHeight || height)) }
    }
    return { width: w, height: Math.max(1, Math.round(height * w / width)) }
  }

  if (options.mode === 'height') {
    const h = Math.max(1, Math.round(value))
    if (!options.keepAspect) {
      return { width: Math.max(1, Math.round(options.targetWidth || width)), height: h }
    }
    return { width: Math.max(1, Math.round(width * h / height)), height: h }
  }

  // maxEdge
  const scale = Math.min(1, value / Math.max(width, height))
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  }
}

export function clampQuality(value: number, min = 10, max = 95): number {
  if (!Number.isFinite(value)) return 75
  return Math.min(max, Math.max(min, Math.round(value)))
}

export function qualityToRatio(value: number): number {
  return clampQuality(value) / 100
}

export function savingsPercent(original: number, compressed: number): number {
  if (!(original > 0) || !(compressed >= 0)) return 0
  return Math.max(0, Math.round((1 - compressed / original) * 100))
}

// GIF/AVIF decode support is browser-dependent; they are accepted as inputs
// but the UI explains that only the first frame is kept.
export function isSupportedImage(type: string): boolean {
  return /^image\/(jpeg|png|webp|gif|bmp|avif)$/i.test(type || '')
}

export function bytesToBase64(bytes: Uint8Array): string {
  let binary = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}
