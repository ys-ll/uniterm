<template>
  <div class="note-tab">
    <template v-if="note">
      <div class="note-tab-header">
        <el-input v-model="editTitle" class="title-input" :placeholder="t('notes.titlePlaceholder')" />
        <div class="view-toggle">
          <button class="toggle-btn" :class="{ active: editorMode.mode.value === 'edit' }" :title="t('common.edit')" @click="editorMode.setMode('edit')">
            <Pencil :size="'0.75rem'" />
          </button>
          <button class="toggle-btn" :class="{ active: editorMode.mode.value === 'preview' }" :title="t('notes.preview')" @click="editorMode.setMode('preview')">
            <Eye :size="'0.75rem'" />
          </button>
          <button class="toggle-btn" :class="{ active: editorMode.mode.value === 'split' }" :title="t('notes.splitView')" @click="editorMode.setMode('split')">
            <Columns2 :size="'0.75rem'" />
          </button>
        </div>
      </div>
      <div class="note-tab-body" :class="{ split: editorMode.mode.value === 'split' }">
        <SyntaxEditor ref="editorRef" v-show="editorMode.mode.value !== 'preview'" v-model="editContent" class="notes-editor" lang="md" compact @scroll="onEditorScroll" />
        <!-- Markdown preview (shared renderer, same as AI messages); selectable
             + right-click copy via the global .copyable-text menu -->
        <div v-show="editorMode.mode.value !== 'edit'" ref="previewRef" class="notes-preview markdown-body copyable-text" v-html="previewHtml" @click="onPreviewClick" @scroll.passive="onPreviewScroll" />
      </div>
    </template>
    <div v-else class="empty-state">{{ t('notes.noteNotFound') }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue'
import { Columns2, Eye, Pencil } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useNotesStore } from '../stores/notesStore'
import { useNoteViewMode } from '../composables/useNoteViewMode'
import { useNoteScrollSync, type ScrollSyncEditor } from '../composables/useNoteScrollSync'
import { sanitizeRenderedHtml, renderMarkdownHtml, codeCopyTarget, COPY_ICON, CHECK_ICON } from '../utils/markdown'
import { writeClipboard } from '../composables/useClipboardWrite'
import SyntaxEditor from './SyntaxEditor.vue'

const props = defineProps<{ noteId: string }>()

const { t } = useI18n()
const notesStore = useNotesStore()
const editorMode = useNoteViewMode()
// Split-view scroll sync: editor <-> markdown preview.
const editorRef = ref<ScrollSyncEditor | null>(null)
const previewRef = ref<HTMLElement | null>(null)
const { onEditorScroll, onPreviewScroll, dispose: disposeScrollSync } = useNoteScrollSync({
  active: () => editorMode.mode.value === 'split',
  editor: editorRef,
  preview: previewRef,
})

const note = computed(() => notesStore.get(props.noteId))

// Local mirrors of the note's fields, flushed back to the store debounced
// (same pattern as the notes panel editor).
const editTitle = ref('')
const editContent = ref('')

const previewHtml = computed(() =>
  sanitizeRenderedHtml(renderMarkdownHtml(editContent.value, { copyButtonTitle: t('notes.copyCode') }))
)

async function onPreviewClick(event: MouseEvent) {
  const code = codeCopyTarget(event)
  if (!code) return
  const btn = (event.target as HTMLElement).closest('.code-copy-btn') as HTMLElement | null
  if (btn && await writeClipboard(code)) {
    btn.innerHTML = CHECK_ICON
    setTimeout(() => { btn.innerHTML = COPY_ICON }, 2000)
  }
}

let syncing = false
let dirty = false
let pendingTimer: ReturnType<typeof setTimeout> | null = null

function loadCurrent() {
  const n = note.value
  syncing = true
  editTitle.value = n?.title || ''
  editContent.value = n?.content || ''
  nextTick(() => { syncing = false })
}

function onFieldChange() {
  if (syncing) return
  dirty = true
  if (pendingTimer) clearTimeout(pendingTimer)
  pendingTimer = setTimeout(flushPending, 400)
}

function flushPending() {
  if (pendingTimer) {
    clearTimeout(pendingTimer)
    pendingTimer = null
  }
  if (!dirty) return
  dirty = false
  if (!notesStore.get(props.noteId)) return
  notesStore.update(props.noteId, {
    title: editTitle.value,
    content: editContent.value,
  })
}

watch([editTitle, editContent], onFieldChange)

// Reload when switching notes, or when the same note changed elsewhere while
// this editor has no unsaved local edits.
watch(() => props.noteId, () => {
  flushPending()
  loadCurrent()
}, { immediate: true })

watch(() => note.value?.updatedAt, () => {
  if (dirty || !note.value) return
  if ((note.value.title || '') === editTitle.value && (note.value.content || '') === editContent.value) return
  loadCurrent()
})

onMounted(() => {
  void notesStore.load()
  void editorMode.restore()
})

onDeactivated(flushPending)
onBeforeUnmount(flushPending)
onBeforeUnmount(disposeScrollSync)
</script>

<style scoped>
.note-tab {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.note-tab-header {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.5rem 0.625rem;
  flex-shrink: 0;
}

.title-input {
  flex: 1;
  min-width: 0;
}

.view-toggle {
  display: flex;
  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.toggle-btn {
  width: 1.625rem;
  height: 1.625rem;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--text-muted);
  transition: all 0.12s ease;
}

.toggle-btn:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.toggle-btn.active {
  color: var(--accent);
  background: var(--accent-subtle);
}

.note-tab-body {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.note-tab-body .notes-editor,
.note-tab-body .notes-preview {
  flex: 1;
}

/* Split view: editor left, markdown preview right, side by side. */
.note-tab-body.split {
  flex-direction: row;
}

.note-tab-body.split .notes-editor,
.note-tab-body.split .notes-preview {
  flex: 1 1 0;
  min-width: 0;
}

.note-tab-body.split .notes-preview {
  border-left: 1px solid var(--border-subtle);
}

.notes-editor {
  flex: 1;
  min-height: 0;
  border: none;
  border-radius: 0;
}

.notes-preview {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0.75rem 1rem;
  font-size: 0.8125rem;
  line-height: 1.6;
  word-break: break-word;
  font-family: var(--font-ui);
  /* Body disables selection globally (style.css) — the preview is reading
     surface and must be selectable; right-click offers the shared
     .copyable-text copy menu (main.ts). */
  user-select: text;
  -webkit-user-select: text;
  cursor: text;
  --wails-draggable: no-drag;
}

.empty-state {
  padding: 2rem 1rem;
  text-align: center;
  font-size: 0.75rem;
  color: var(--text-disabled);
  font-family: var(--font-ui);
}

/* Markdown preview typography — mirrors NotesPanel.vue's scoped rules. */
.markdown-body :deep(h1) { font-size: 1rem; margin: 0.5rem 0 0.25rem; }
.markdown-body :deep(h2) { font-size: 0.875rem; margin: 0.5rem 0 0.25rem; }
.markdown-body :deep(h3) { font-size: 0.875rem; margin: 0.375rem 0 0.25rem; }
.markdown-body :deep(h4) { font-size: 0.8125rem; margin: 0.375rem 0 0.25rem; }
.markdown-body :deep(h5) { font-size: 0.75rem; margin: 0.25rem 0 0.125rem; }
.markdown-body :deep(h6) { font-size: 0.75rem; margin: 0.25rem 0 0.125rem; color: var(--text-muted); }

.markdown-body :deep(p) {
  margin: 0.3125rem 0;
}

.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  padding-left: 0;
  margin: 0.25rem 0;
  list-style-position: inside;
}

.markdown-body :deep(li) {
  margin: 0.125rem 0;
}

.markdown-body :deep(li ul),
.markdown-body :deep(li ol) {
  padding-left: 0.75rem;
}

.markdown-body :deep(ol ol) { list-style-type: lower-alpha; }
.markdown-body :deep(ol ol ol) { list-style-type: lower-roman; }
.markdown-body :deep(ul ul) { list-style-type: circle; }
.markdown-body :deep(ul ul ul) { list-style-type: square; }

.markdown-body :deep(.task-check) {
  display: inline-flex;
  vertical-align: middle;
  margin-right: 0.25rem;
  color: var(--text-muted);
}

.markdown-body :deep(.task-check.checked) {
  color: var(--success);
}

.markdown-body :deep(del) {
  text-decoration: line-through;
  color: var(--text-muted);
}

.markdown-body :deep(blockquote) {
  margin: 0.5rem 0;
  padding: 0.375rem 0.5rem 0.375rem 0.75rem;
  border-left: 0.1875rem solid var(--accent);
  background: var(--bg-overlay);
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  color: var(--text-secondary);
}

.markdown-body :deep(hr) {
  margin: 0.875rem 0;
  border: none;
  border-top: 1px solid var(--border-hover);
}

.markdown-body :deep(table) {
  border-collapse: collapse;
  margin: 0.25rem 0;
  font-size: 0.75rem;
}

.markdown-body :deep(th),
.markdown-body :deep(td) {
  border: 1px solid var(--border-hover);
  padding: 0.25rem 0.5rem;
  text-align: left;
}

.markdown-body :deep(th) {
  background: var(--bg-overlay);
  font-weight: bold;
}

.markdown-body :deep(code) {
  background: var(--bg-base);
  padding: 0.125rem 0.3125rem;
  border-radius: var(--radius-sm);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  color: var(--accent);
}

.markdown-body :deep(pre) {
  background: var(--bg-base);
  padding: 0.625rem 0.75rem;
  border-radius: var(--radius-sm);
  overflow-x: auto;
  margin: 0.375rem 0;
  border: 1px solid var(--border-subtle);
}

.markdown-body :deep(pre code) {
  background: transparent;
  padding: 0;
}

.markdown-body :deep(.code-block-wrapper) {
  margin: 0.5rem 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
}

.markdown-body :deep(.code-block-header) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.1875rem 0.5rem;
  background: var(--bg-overlay);
  border-bottom: 1px solid var(--border-subtle);
}

.markdown-body :deep(.code-lang-tag) {
  font-size: 0.625rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
}

.markdown-body :deep(.code-block-wrapper pre) {
  margin: 0;
  border: none;
  border-radius: 0;
  background: var(--bg-base);
}

.markdown-body :deep(.code-block-wrapper code) {
  padding: 0;
  background: transparent;
  color: var(--text-primary);
}

.markdown-body :deep(.code-block-header .tool-copy-btn) {
  background: none;
  border: none;
  padding: 0 0.125rem;
  opacity: 0.4;
  transition: opacity 0.15s;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
}

.markdown-body :deep(.code-block-header .tool-copy-btn:hover) {
  opacity: 1;
}

.markdown-body :deep(a) {
  color: var(--info);
}

.markdown-body :deep(a:hover) {
  color: var(--info);
}
</style>
