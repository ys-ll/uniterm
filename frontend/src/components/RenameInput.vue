<template>
  <!-- Inline rename input (issue #1732): replaces a tree row's name label.
       File-explorer behavior — Enter commits, Esc cancels, blur commits.
       All row-level gestures are stopped so editing never toggles a group,
       starts a drag or (double-)connects. -->
  <input
    ref="inputEl"
    class="rename-input"
    :value="draft"
    spellcheck="false"
    autocomplete="off"
    @input="draft = ($event.target as HTMLInputElement).value"
    @keydown.enter.stop.prevent="commit"
    @keydown.esc.stop.prevent="cancel"
    @keydown.stop
    @mousedown.stop
    @click.stop
    @dblclick.stop
    @dragstart.stop
    @blur="commit"
  />
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'

const props = defineProps<{
  initial: string
}>()

const emit = defineEmits<{
  (e: 'commit', value: string): void
  (e: 'cancel'): void
}>()

const inputEl = ref<HTMLInputElement | null>(null)
const draft = ref(props.initial)

// Focus + select on mount, like a file-rename field. A commit/cancel flag
// keeps the blur handler from firing a second time after Enter/Esc.
let finished = false

function commit() {
  if (finished) return
  finished = true
  emit('commit', draft.value.trim())
}

function cancel() {
  if (finished) return
  finished = true
  emit('cancel')
}

onMounted(() => {
  inputEl.value?.focus()
  inputEl.value?.select()
})
</script>

<style scoped>
.rename-input {
  /* Row templates put their own name classes (.name / .group-name) on the
     root, which carry font/size/color; this rule only adds the field chrome.
     font: inherit is required: the UA stylesheet gives <input> its own font,
     which would otherwise break the row's inherited size (and .group-name
     relies on inheritance — it only pins the weight itself). */
  font: inherit;
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  background: var(--bg-elevated);
  padding: 0 0.25rem;
  outline: none;
  caret-color: var(--accent);
}
</style>
