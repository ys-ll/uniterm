// Pure helpers behind the toolbox JSON formatter: key sorting, structural
// statistics, search-path computation, error-location parsing and match
// highlighting. Kept free of Vue/DOM so they can be unit tested in isolation.
import { escapeHtml } from './jsonHighlight'

export interface JsonStats {
  nodes: number
  objects: number
  arrays: number
  strings: number
  numbers: number
  booleans: number
  nulls: number
}

export interface JsonSearchResult {
  /** Paths of nodes whose key or value contains the query. */
  matchedPaths: Set<string>
  /** Strict ancestors of matched nodes — rendered expanded while searching. */
  expandPaths: Set<string>
  /** Matched node paths in document (pre-order) order. */
  hitPaths: string[]
}

export interface JsonErrorLocation {
  line: number
  column: number
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function isContainer(value: unknown): value is unknown[] | Record<string, unknown> {
  return Array.isArray(value) || isPlainObject(value)
}

/** JSON representation of a primitive, matching how the tree renders it. */
export function jsonPrimitiveText(value: unknown): string {
  if (value === null) return 'null'
  if (typeof value === 'string') return JSON.stringify(value)
  return String(value)
}

/** Recursively sort object keys alphabetically; array order is preserved. */
export function sortJsonKeys(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(sortJsonKeys)
  if (isPlainObject(value)) {
    const out: Record<string, unknown> = {}
    for (const key of Object.keys(value).sort((a, b) => a.localeCompare(b))) {
      out[key] = sortJsonKeys(value[key])
    }
    return out
  }
  return value
}

/** Serialize parsed JSON with the selected mode. `indent` is ignored on minify. */
export function stringifyJson(value: unknown, minify: boolean, indent: '2' | '4' | 'tab'): string {
  if (minify) return JSON.stringify(value)
  const indentStr = indent === 'tab' ? '\t' : indent === '4' ? '    ' : '  '
  return JSON.stringify(value, null, indentStr)
}

/**
 * Compute type counts for a parsed JSON value. Nodes counts every value
 * (containers and primitives) so the total is comparable across documents.
 */
export function analyzeJson(value: unknown): JsonStats {
  const stats: JsonStats = { nodes: 0, objects: 0, arrays: 0, strings: 0, numbers: 0, booleans: 0, nulls: 0 }
  const walk = (current: unknown) => {
    stats.nodes++
    if (Array.isArray(current)) {
      stats.arrays++
      current.forEach(walk)
    } else if (isPlainObject(current)) {
      stats.objects++
      for (const key of Object.keys(current)) walk(current[key])
    } else if (current === null) {
      stats.nulls++
    } else if (typeof current === 'string') {
      stats.strings++
    } else if (typeof current === 'number') {
      stats.numbers++
    } else if (typeof current === 'boolean') {
      stats.booleans++
    }
  }
  walk(value)
  return stats
}

/** Paths of non-empty containers, used by "collapse all". */
export function collectContainerPaths(value: unknown, path = '$'): string[] {
  const out: string[] = []
  const walk = (current: unknown, currentPath: string) => {
    if (Array.isArray(current)) {
      if (current.length > 0) out.push(currentPath)
      current.forEach((child, index) => walk(child, `${currentPath}[${index}]`))
    } else if (isPlainObject(current)) {
      const keys = Object.keys(current)
      if (keys.length > 0) out.push(currentPath)
      for (const key of keys) walk(current[key], `${currentPath}.${key}`)
    }
  }
  walk(value, path)
  return out
}

/**
 * Extract the line/column from the Go formatter's error text
 * ("JSON syntax error at line 4, column 3: ..."). Returns null for errors
 * without a position (e.g. "invalid JSON: ...").
 */
export function parseFormatErrorLocation(message: string): JsonErrorLocation | null {
  const match = /line (\d+),\s*column (\d+)/i.exec(message)
  if (!match) return null
  const line = Number(match[1])
  const column = Number(match[2])
  if (!Number.isFinite(line) || !Number.isFinite(column)) return null
  return { line, column }
}

/**
 * Locate every node whose key or primitive value contains the query
 * (case-insensitive), plus the ancestor paths that must stay expanded and
 * the matched paths in document order.
 */
export function searchJson(value: unknown, query: string): JsonSearchResult {
  const result: JsonSearchResult = { matchedPaths: new Set(), expandPaths: new Set(), hitPaths: [] }
  const needle = query.trim().toLowerCase()
  if (!needle) return result

  const addHit = (path: string, ancestors: string[]) => {
    result.matchedPaths.add(path)
    result.hitPaths.push(path)
    for (const ancestor of ancestors) result.expandPaths.add(ancestor)
  }

  const walk = (current: unknown, name: string | null, path: string, ancestors: string[]) => {
    let matched = false
    if (name !== null) {
      const keyText = JSON.stringify(name)
      if (keyText.toLowerCase().includes(needle)) matched = true
    }
    if (isContainer(current)) {
      if (matched) addHit(path, ancestors)
      const nextAncestors = [...ancestors, path]
      if (Array.isArray(current)) {
        current.forEach((child, index) => walk(child, null, `${path}[${index}]`, nextAncestors))
      } else {
        for (const key of Object.keys(current)) walk(current[key], key, `${path}.${key}`, nextAncestors)
      }
    } else {
      const text = jsonPrimitiveText(current)
      if (matched || text.toLowerCase().includes(needle)) addHit(path, ancestors)
    }
  }

  walk(value, null, '$', [])
  return result
}

/**
 * Escape `text` for v-html and wrap every occurrence of `query`
 * (case-insensitive) in a <mark class="json-hit">. `active` adds the current
 * match class used by search navigation.
 */
export function markMatchHtml(text: string, query: string, active = false): string {
  const needle = query.trim()
  if (!needle) return escapeHtml(text)
  const lowerText = text.toLowerCase()
  const lowerNeedle = needle.toLowerCase()
  let out = ''
  let from = 0
  let index = lowerText.indexOf(lowerNeedle, from)
  if (index === -1) return escapeHtml(text)
  const cls = active ? 'json-hit current' : 'json-hit'
  while (index !== -1) {
    out += escapeHtml(text.slice(from, index))
    out += `<mark class="${cls}">${escapeHtml(text.slice(index, index + lowerNeedle.length))}</mark>`
    from = index + lowerNeedle.length
    index = lowerText.indexOf(lowerNeedle, from)
  }
  out += escapeHtml(text.slice(from))
  return out
}

/** Human-readable byte size (B / KB / MB), matching the tool status bar. */
export function formatByteSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

/** UTF-8 byte length of a string (for size readouts). */
export function utf8ByteLength(text: string): number {
  return new TextEncoder().encode(text).length
}
