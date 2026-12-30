import { nextTick, watch, type Ref } from 'vue'

export interface ScrollSyncEditor {
  getScrollRatio: () => number
  setScrollRatio: (ratio: number) => void
}

// Link the markdown editor's and preview's scrollbars in split view. Both
// directions sync by scroll ratio; a short lock suppresses the echo event
// fired by the programmatic scroll we just applied to the opposite pane.
export function useNoteScrollSync(options: {
  active: () => boolean
  editor: Ref<ScrollSyncEditor | null>
  preview: Ref<HTMLElement | null>
}) {
  let lock: 'editor' | 'preview' | null = null
  let lockTimer: ReturnType<typeof setTimeout> | null = null
  let disposed = false

  function lockFor(source: 'editor' | 'preview') {
    lock = source
    if (lockTimer) clearTimeout(lockTimer)
    lockTimer = setTimeout(() => {
      lock = null
      lockTimer = null
    }, 80)
  }

  function previewMaxScroll(): number {
    const el = options.preview.value
    if (!el) return 0
    return Math.max(0, el.scrollHeight - el.clientHeight)
  }

  function syncEditorToPreview(ratio: number) {
    const el = options.preview.value
    const max = previewMaxScroll()
    if (!el || max <= 0) return
    lockFor('editor')
    el.scrollTop = Math.min(1, Math.max(0, ratio)) * max
  }

  function onEditorScroll(ratio: number) {
    if (disposed || !options.active() || lock === 'preview') return
    syncEditorToPreview(ratio)
  }

  function onPreviewScroll() {
    if (disposed || !options.active() || lock === 'editor') return
    const ed = options.editor.value
    const el = options.preview.value
    if (!ed || !el) return
    const max = previewMaxScroll()
    const ratio = max > 0 ? Math.min(1, Math.max(0, el.scrollTop / max)) : 0
    lockFor('preview')
    ed.setScrollRatio(ratio)
  }

  // Entering split view starts from the editor's current position.
  watch(options.active, (on) => {
    if (!on) return
    nextTick(() => {
      const ed = options.editor.value
      if (ed) syncEditorToPreview(ed.getScrollRatio())
    })
  })

  function dispose() {
    disposed = true
    if (lockTimer) {
      clearTimeout(lockTimer)
      lockTimer = null
    }
  }

  return { onEditorScroll, onPreviewScroll, dispose }
}
