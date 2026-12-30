<template>
  <SyntaxEditorCore
    ref="coreRef"
    :model-value="modelValue"
    :file-path="filePath"
    :compact="compact"
    :lang="lang"
    :wrap="wrap"
    :readonly="readonly"
    :show-search-button="showSearchButton"
    :selection-copy-menu="selectionCopyMenu"
    :font-size="fontSize"
    :error-line="errorLine"
    @update:model-value="emit('update:modelValue', $event)"
    @execute="emit('execute')"
    @search-open="emit('search-open', $event)"
    @selection-contextmenu="(event, text) => emit('selection-contextmenu', event, text)"
    @scroll="emit('scroll', $event)"
  />
</template>

<script setup lang="ts">
import { defineAsyncComponent, ref } from 'vue'
import type SyntaxEditorCoreComponent from './SyntaxEditorCore.vue'

// CodeMirror and its base packages are only fetched when a screen actually
// renders an editor, keeping them out of the initial app bundle.
const SyntaxEditorCore = defineAsyncComponent(() => import('./SyntaxEditorCore.vue'))

const props = withDefaults(defineProps<{
  modelValue: string
  filePath?: string
  compact?: boolean
  lang?: string
  wrap?: boolean
  readonly?: boolean
  showSearchButton?: boolean
  selectionCopyMenu?: boolean
  fontSize?: number
  errorLine?: number
}>(), { wrap: true })

const emit = defineEmits<{
  'update:modelValue': [value: string]
  execute: []
  'search-open': [open: boolean]
  'selection-contextmenu': [event: MouseEvent, text: string]
  scroll: [ratio: number]
}>()

const coreRef = ref<InstanceType<typeof SyntaxEditorCoreComponent> | null>(null)

defineExpose({
  focus: () => { coreRef.value?.focus() },
  getValue: (): string => coreRef.value?.getValue() ?? props.modelValue,
  flush: () => { coreRef.value?.flush() },
  undo: () => coreRef.value?.undo(),
  redo: () => coreRef.value?.redo(),
  toggleSearch: (): boolean => coreRef.value?.toggleSearch() ?? false,
  locateLine: (line: number) => { coreRef.value?.locateLine(line) },
  selectAll: () => { coreRef.value?.selectAll() },
  copy: async (): Promise<boolean> => coreRef.value?.copy() ?? false,
  cut: async (): Promise<boolean> => coreRef.value?.cut() ?? false,
  paste: async (): Promise<boolean> => coreRef.value?.paste() ?? false,
  getSelectedOrAll: (): string => coreRef.value?.getSelectedOrAll() ?? props.modelValue,
  getScrollRatio: (): number => coreRef.value?.getScrollRatio() ?? 0,
  setScrollRatio: (ratio: number) => { coreRef.value?.setScrollRatio(ratio) },
})
</script>
