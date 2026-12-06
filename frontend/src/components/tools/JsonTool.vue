<template>
  <div class="pane">
    <div class="pane-toolbar">
      <el-radio-group v-model="jsonIndent" size="small">
        <el-radio-button value="2">2 {{ t('tools.spaces') }}</el-radio-button>
        <el-radio-button value="4">4 {{ t('tools.spaces') }}</el-radio-button>
        <el-radio-button value="tab">Tab</el-radio-button>
        <el-radio-button value="min">{{ t('tools.minify') }}</el-radio-button>
      </el-radio-group>
      <div class="toolbar-actions">
        <el-button size="small" :disabled="!jsonInput.trim()" @click="onFormatJSON">{{ t('tools.format') }}</el-button>
        <el-button size="small" :disabled="!jsonInput.trim()" @click="onPasteAndFormat">{{ t('tools.pasteAndFormat') }}</el-button>
      </div>
    </div>
    <div class="json-panes" :class="{ single: !jsonOutput }">
      <div class="json-pane">
        <div class="pane-subtoolbar">
          <span class="pane-label">{{ t('tools.input') }}</span>
        </div>
        <el-input
          v-model="jsonInput"
          type="textarea"
          class="mono-input"
          :rows="12"
          resize="vertical"
          :placeholder="t('tools.jsonInputPlaceholder')"
        />
        <div v-if="jsonError" class="error-line">{{ jsonError }}</div>
      </div>
      <div v-if="jsonOutput" class="json-pane">
        <div class="pane-subtoolbar">
          <span class="pane-label">{{ t('tools.output') }}</span>
          <div class="toolbar-actions">
            <template v-if="useTreeView">
              <el-button size="small" @click="collapseAll">{{ t('tools.collapseAll') }}</el-button>
              <el-button size="small" @click="expandAll">{{ t('tools.expandAll') }}</el-button>
            </template>
            <el-button size="small" @click="copy(jsonOutput)">{{ t('common.copy') }}</el-button>
          </div>
        </div>
        <div v-if="useTreeView && parsedJson !== undefined" class="json-output json-tree">
          <JsonTreeNode
            :name="null"
            :value="parsedJson"
            path="$"
            :is-last="true"
            :collapsed="collapsedPaths"
          />
        </div>
        <pre v-else class="json-output" v-html="highlightedJson"></pre>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from '../../i18n'
import { FormatJSON } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { useCopyText } from '../../composables/useCopyText'
import { highlightJSON } from '../../utils/jsonHighlight'
import JsonTreeNode from './JsonTreeNode.vue'

const { t } = useI18n()
const copy = useCopyText()

const jsonInput = ref('')
const jsonIndent = ref<'2' | '4' | 'tab' | 'min'>('2')
const jsonOutput = ref('')
const jsonError = ref('')

const highlightedJson = computed(() => highlightJSON(jsonOutput.value))

// Collapsible tree view of the formatted output. Paths recorded in
// collapsedPaths mark container nodes (objects/arrays) that are folded;
// the set is reactive so nested nodes update without event plumbing.
const parsedJson = computed<unknown>(() => {
  try {
    return JSON.parse(jsonOutput.value)
  } catch {
    return undefined
  }
})
const collapsedPaths = reactive(new Set<string>())

// Very large documents would render thousands of recursive components; fall
// back to the plain highlighted text view above a sane node budget.
const NODE_BUDGET = 8000
const useTreeView = computed(() => parsedJson.value !== undefined && countNodes(parsedJson.value) <= NODE_BUDGET)

function countNodes(value: unknown): number {
  if (Array.isArray(value)) return 1 + value.reduce((sum, v) => sum + countNodes(v), 0)
  if (value !== null && typeof value === 'object') return 1 + Object.values(value).reduce((sum, v) => sum + countNodes(v), 0)
  return 1
}

function collapseAll() {
  collapsedPaths.clear()
  if (parsedJson.value !== undefined) {
    for (const p of collectCollapsible(parsedJson.value, '$')) collapsedPaths.add(p)
  }
}

function expandAll() {
  collapsedPaths.clear()
}

function collectCollapsible(value: unknown, path: string, out: string[] = []): string[] {
  if (Array.isArray(value)) {
    if (value.length > 0) out.push(path)
    value.forEach((v, i) => collectCollapsible(v, `${path}[${i}]`, out))
  } else if (value !== null && typeof value === 'object') {
    const entries = Object.entries(value)
    if (entries.length > 0) out.push(path)
    for (const [k, v] of entries) collectCollapsible(v, `${path}.${k}`, out)
  }
  return out
}

async function onFormatJSON() {
  const input = jsonInput.value
  if (!input.trim()) return
  try {
    jsonOutput.value = await FormatJSON(input, jsonIndent.value)
    jsonError.value = ''
    collapsedPaths.clear()
  } catch (err: any) {
    jsonOutput.value = ''
    jsonError.value = String(err?.message ?? err)
  }
}

async function onPasteAndFormat() {
  const { readClipboardText } = await import('../../composables/useClipboardWrite')
  const text = await readClipboardText()
  if (!text.trim()) return
  jsonInput.value = text
  await onFormatJSON()
}
</script>

<style scoped>
/* Side-by-side layout: input on the left, collapsible output on the right so
   they can be compared without scrolling. Falls back to a single column on
   narrow panes. */
.json-panes {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0.75rem;
  align-items: start;
}

.json-pane {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  min-width: 0;
}

/* Without output (fresh or error state) the input spans the full row. */
.json-panes.single {
  grid-template-columns: 1fr;
}

@media (max-width: 860px) {
  .json-panes {
    grid-template-columns: 1fr;
  }
}

/* Tree view tweaks; the frame, fonts and token colours come from the shared
   .json-output rules in ToolsTabContent. */
.json-panes :deep(.json-tree) {
  white-space: normal;
}

.json-panes :deep(.jt-line) {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  padding: 0 0.3rem;
  border-radius: 4px;
}

.json-panes :deep(.jt-line.is-clickable) {
  cursor: pointer;
}

.json-panes :deep(.jt-line.is-clickable:hover) {
  background: var(--bg-raised, rgba(144, 147, 153, 0.12));
}

.json-panes :deep(.jt-caret) {
  flex: 0 0 auto;
  width: 0.85rem;
  margin-right: 0.2rem;
  font-size: 0.7rem;
  color: var(--text-secondary, #909399);
  text-align: center;
}

.json-panes :deep(.jt-caret-empty) {
  visibility: hidden;
}

.json-panes :deep(.jt-colon) {
  margin: 0 0.3rem;
}

.json-panes :deep(.jt-children) {
  padding-left: 1.15rem;
}

.json-panes :deep(.jt-summary) {
  margin-left: 0.45rem;
  font-size: 0.75rem;
  color: var(--text-secondary, #909399);
}

.json-panes :deep(.jt-value) {
  word-break: break-all;
}
</style>
