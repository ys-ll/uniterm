import { ref } from 'vue'
import { useLocalStateStore } from '../stores/localStateStore'

// Notes editor presentation: edit-only, preview-only, or side-by-side split.
export type NoteViewMode = 'edit' | 'preview' | 'split'

// Shared sticky view mode (persisted in LocalState) used by the notes panel
// editor and standalone note tabs. An empty notesViewMode on older configs
// falls back to the legacy notesPreviewMode boolean.
export function useNoteViewMode() {
  const mode = ref<NoteViewMode>('edit')

  async function restore() {
    try {
      const ls = useLocalStateStore()
      if (!ls.loaded) await ls.init()
      const saved = ls.state.notesViewMode
      if (saved === 'edit' || saved === 'preview' || saved === 'split') {
        mode.value = saved
      } else {
        mode.value = ls.state.notesPreviewMode ? 'preview' : 'edit'
      }
    } catch {
      // keep the default
    }
  }

  function setMode(m: NoteViewMode) {
    mode.value = m
    useLocalStateStore().update({
      notesViewMode: m,
      notesPreviewMode: m === 'preview',
    })
  }

  return { mode, restore, setMode }
}
