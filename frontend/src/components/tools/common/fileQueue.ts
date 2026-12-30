export type ToolFileStatus = 'pending' | 'running' | 'saving' | 'done' | 'cancelled' | 'error'

export interface ToolFileEntry {
  path: string
  name: string
  size: number
  status: ToolFileStatus
  loaded: number
  error: string
}

export interface ToolFileProgress {
  jobId?: string
  path?: string
  loaded?: number
  total?: number
}

export function fileBaseName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '')
  const idx = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'))
  const name = idx >= 0 ? trimmed.slice(idx + 1) : trimmed
  return name || path
}

export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export function fileProgressPercent(entry: ToolFileEntry): number {
  if (entry.size <= 0) return 0
  return Math.min(100, Math.floor((entry.loaded / entry.size) * 100))
}
