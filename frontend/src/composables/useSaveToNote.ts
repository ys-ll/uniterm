import { useNotesStore } from '../stores/notesStore'
import { useUiLayoutStore } from '../stores/uiLayoutStore'

// Create a new note holding `content`, mark it for opening and surface the
// notes panel. Shared by the terminal context menu and AI message actions.
export async function saveTextToNote(content: string, title?: string): Promise<void> {
  const text = content || ''
  if (!text) return
  const notesStore = useNotesStore()
  await notesStore.load()
  const note = notesStore.add()
  notesStore.update(note.id, title ? { content: text, title } : { content: text })
  notesStore.pendingOpenNoteId = note.id
  useUiLayoutStore().showView('notes')
}
