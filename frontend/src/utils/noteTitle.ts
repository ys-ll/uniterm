import type { Note } from '../stores/notesStore'

// List-title fallback: an untitled note shows its first non-empty content
// line (light markdown markers stripped). Nothing is written back — the
// stored title stays empty until the user names it.
export function noteDisplayTitle(n: Note): string {
  const title = (n.title || '').trim()
  if (title) return title
  const line = (n.content || '')
    .split(/\r?\n/)
    .map(l => l.trim())
    .find(l => !!l) || ''
  return line.replace(/^(#{1,6}\s+|[-*]\s+|>\s+|\d+\.\s+|`+)/, '').trim()
}
