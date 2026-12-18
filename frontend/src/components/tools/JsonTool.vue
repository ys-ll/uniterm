<template>
  <div class="pane json-root">
    <div class="pane-toolbar json-toolbar">
      <div class="json-toolbar-left">
        <el-radio-group v-model="mode" size="small">
          <el-radio-button value="format">{{ t('tools.format') }}</el-radio-button>
          <el-radio-button value="minify">{{ t('tools.minify') }}</el-radio-button>
        </el-radio-group>
        <el-radio-group v-model="indent" size="small" :disabled="mode === 'minify'">
          <el-radio-button value="2">2 {{ t('tools.spaces') }}</el-radio-button>
          <el-radio-button value="4">4 {{ t('tools.spaces') }}</el-radio-button>
          <el-radio-button value="tab">Tab</el-radio-button>
        </el-radio-group>
        <el-checkbox v-model="sortKeys" size="small">{{ t('tools.jsonSortKeys') }}</el-checkbox>
      </div>
      <div class="toolbar-actions">
        <el-button size="small" :disabled="!jsonInput.trim()" @click="onPasteAndFormat">
          {{ t('tools.pasteAndFormat') }}
        </el-button>
        <el-button size="small" :disabled="!jsonInput && !jsonOutput" @click="onClear">
          {{ t('tools.jsonClear') }}
        </el-button>
      </div>
    </div>

    <div class="json-panes">
      <section class="json-pane">
        <div class="pane-subtoolbar json-pane-head">
          <div class="json-pane-title">
            <span class="pane-label">{{ t('tools.input') }}</span>
            <span class="json-meta">{{ inputMeta }}</span>
          </div>
        </div>
        <div class="json-editor-shell">
          <SyntaxEditor
            ref="editorRef"
            v-model="jsonInput"
            class="json-editor"
            lang="json"
            compact
            :error-line="errorLocation?.line"
            @execute="runFormatNow"
          />
        </div>
        <button v-if="jsonError" type="button" class="json-error-bar" role="alert" @click="locateError">
          <CircleAlert :size="14" />
          <span class="json-error-text">{{ jsonError }}</span>
        </button>
      </section>

      <section class="json-pane">
        <div class="pane-subtoolbar json-pane-head">
          <div class="json-pane-title">
            <span class="pane-label">{{ t('tools.output') }}</span>
            <span v-if="outputMeta" class="json-meta">{{ outputMeta }}</span>
          </div>
          <div class="toolbar-actions json-output-actions">
            <el-radio-group v-model="view" size="small">
              <el-radio-button value="tree">{{ t('tools.jsonViewTree') }}</el-radio-button>
              <el-radio-button value="text">{{ t('tools.jsonViewText') }}</el-radio-button>
            </el-radio-group>
            <el-button size="small" :disabled="!jsonOutput" @click="copy(jsonOutput)">
              {{ t('common.copy') }}
            </el-button>
          </div>
        </div>

        <div class="json-out-tools">
          <el-input
            v-model="searchQuery"
            size="small"
            clearable
            :disabled="!treeReady"
            :placeholder="t('tools.jsonSearchPlaceholder')"
            class="json-search-input"
          >
            <template #prefix><Search :size="13" /></template>
          </el-input>
          <span v-if="searchLabel" class="json-search-count" :class="{ none: treeReady && searchActive && searchResult.hitPaths.length === 0 }">
            {{ searchLabel }}
          </span>
          <el-button
            size="small"
            class="json-icon-btn"
            :title="t('tools.jsonPrevMatch')"
            :aria-label="t('tools.jsonPrevMatch')"
            :disabled="!treeReady || searchResult.hitPaths.length === 0"
            @click="prevHit"
          >
            <ChevronUp :size="14" />
          </el-button>
          <el-button
            size="small"
            class="json-icon-btn"
            :title="t('tools.jsonNextMatch')"
            :aria-label="t('tools.jsonNextMatch')"
            :disabled="!treeReady || searchResult.hitPaths.length === 0"
            @click="nextHit"
          >
            <ChevronDown :size="14" />
          </el-button>
          <span class="json-tools-spacer"></span>
          <el-button
            size="small"
            class="json-icon-btn"
            :title="t('tools.collapseAll')"
            :aria-label="t('tools.collapseAll')"
            :disabled="!treeReady"
            @click="collapseAll"
          >
            <FoldVertical :size="14" />
          </el-button>
          <el-button
            size="small"
            class="json-icon-btn"
            :title="t('tools.expandAll')"
            :aria-label="t('tools.expandAll')"
            :disabled="!treeReady"
            @click="expandAll"
          >
            <UnfoldVertical :size="14" />
          </el-button>
        </div>

        <div v-if="statsChips.length > 0" class="json-stats">
          <span v-for="chip in statsChips" :key="chip.label" class="json-chip">
            {{ chip.label }}<b>{{ chip.count }}</b>
          </span>
        </div>

        <div class="json-output-body">
          <div v-if="parsedJson !== undefined && view === 'tree' && !showEmpty" ref="treeRef" class="json-tree">
            <JsonTreeNode
              :name="null"
              :value="parsedJson"
              path="$"
              :is-last="true"
              :collapsed="collapsedPaths"
              :query="searchQuery"
              :matched-paths="searchResult.matchedPaths"
              :expand-paths="searchResult.expandPaths"
              :active-path="activeHitPath"
            />
          </div>
          <pre v-else-if="parsedJson !== undefined && view === 'text'" class="json-text" v-html="highlightedJson"></pre>
          <div v-else class="json-empty">
            <Search v-if="parsedJson !== undefined && searchActive" :size="26" class="json-empty-icon" />
            <FileBraces v-else :size="28" class="json-empty-icon" />
            <div class="json-empty-title">{{ emptyTitle }}</div>
            <div v-if="emptySub" class="json-empty-sub">{{ emptySub }}</div>
          </div>
        </div>
      </section>
    </div>

    <div class="json-statusbar" :class="statusClass">
      <div class="json-status-left">
        <span class="json-status-dot"></span>
        <span class="json-status-text" :title="statusText">{{ statusText }}</span>
      </div>
      <div v-if="statusMeta" class="json-status-right">{{ statusMeta }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ChevronDown, ChevronUp, CircleAlert, FileBraces, FoldVertical, Search, UnfoldVertical } from '@lucide/vue'
import { useI18n } from '../../i18n'
import { FormatJSON } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { useCopyText } from '../../composables/useCopyText'
import { highlightJSON } from '../../utils/jsonHighlight'
import {
  analyzeJson,
  collectContainerPaths,
  formatByteSize,
  parseFormatErrorLocation,
  searchJson,
  sortJsonKeys,
  stringifyJson,
  utf8ByteLength,
  type JsonSearchResult,
  type JsonStats,
} from '../../utils/jsonFormat'
import SyntaxEditor from '../SyntaxEditor.vue'
import JsonTreeNode from './JsonTreeNode.vue'

type JsonMode = 'format' | 'minify'
type JsonIndent = '2' | '4' | 'tab'
type JsonView = 'tree' | 'text'

interface EditorHandle {
  locateLine?: (line: number) => void
}

const { t } = useI18n()
const copy = useCopyText()

const jsonInput = ref('')
const mode = ref<JsonMode>('format')
const indent = ref<JsonIndent>('2')
const sortKeys = ref(false)
const view = ref<JsonView>('tree')
const searchQuery = ref('')
const hitIndex = ref(0)

const jsonOutput = ref('')
const jsonError = ref('')
const parsedJson = ref<unknown>(undefined)
const stats = ref<JsonStats | null>(null)
const outputBytes = ref(0)
const minifiedBytes = ref(0)

const collapsedPaths = reactive(new Set<string>())
const editorRef = ref<EditorHandle | null>(null)
const treeRef = ref<HTMLElement | null>(null)

const EMPTY_SEARCH: JsonSearchResult = {
  matchedPaths: new Set(),
  expandPaths: new Set(),
  hitPaths: [],
}

// ---------------------------------------------------------------------------
// Formatting pipeline: every input/config change is debounced, then validated
// and formatted by the backend. The backend supplies the authoritative error
// position; key sorting and statistics are computed client-side.
// ---------------------------------------------------------------------------
let formatTimer: ReturnType<typeof setTimeout> | null = null
let requestSeq = 0

function cancelPendingFormat() {
  if (formatTimer !== null) {
    clearTimeout(formatTimer)
    formatTimer = null
  }
}

function clearResult() {
  jsonOutput.value = ''
  parsedJson.value = undefined
  stats.value = null
  outputBytes.value = 0
  minifiedBytes.value = 0
}

async function runFormat() {
  const raw = jsonInput.value
  const seq = ++requestSeq
  if (!raw.trim()) {
    clearResult()
    jsonError.value = ''
    collapsedPaths.clear()
    searchQuery.value = ''
    hitIndex.value = 0
    return
  }
  const indentArg = mode.value === 'minify' ? 'min' : indent.value
  try {
    const formatted = await FormatJSON(raw, indentArg)
    if (seq !== requestSeq) return
    const data = JSON.parse(formatted) as unknown
    const treeData = sortKeys.value ? sortJsonKeys(data) : data
    const output = sortKeys.value ? stringifyJson(treeData, mode.value === 'minify', indent.value) : formatted
    jsonOutput.value = output
    parsedJson.value = treeData
    jsonError.value = ''
    stats.value = analyzeJson(treeData)
    outputBytes.value = utf8ByteLength(output)
    minifiedBytes.value = mode.value === 'minify' ? outputBytes.value : utf8ByteLength(JSON.stringify(treeData))
  } catch (err) {
    if (seq !== requestSeq) return
    clearResult()
    jsonError.value = String((err as { message?: string } | null)?.message ?? err)
  }
}

function scheduleFormat() {
  cancelPendingFormat()
  formatTimer = setTimeout(() => {
    formatTimer = null
    void runFormat()
  }, 250)
}

function runFormatNow() {
  cancelPendingFormat()
  void runFormat()
}

watch([jsonInput, mode, indent, sortKeys], scheduleFormat)

onBeforeUnmount(() => {
  cancelPendingFormat()
  requestSeq++
})

// ---------------------------------------------------------------------------
// Derived display state
// ---------------------------------------------------------------------------
const errorLocation = computed(() => parseFormatErrorLocation(jsonError.value))

const inputLineCount = computed(() => (jsonInput.value ? jsonInput.value.split('\n').length : 0))
const inputMeta = computed(() =>
  t('tools.jsonInputMeta', { lines: inputLineCount.value, chars: jsonInput.value.length }),
)

const outputMeta = computed(() => {
  if (parsedJson.value === undefined) return ''
  const parts: string[] = []
  if (mode.value === 'minify') parts.push(t('tools.minify'))
  else parts.push(indent.value === 'tab' ? 'Tab' : `${indent.value} ${t('tools.spaces')}`)
  if (sortKeys.value) parts.push(t('tools.jsonSortKeys'))
  return parts.join(' · ')
})

const statsChips = computed(() => {
  const s = stats.value
  if (!s) return []
  return [
    { label: t('tools.jsonObjects'), count: s.objects },
    { label: t('tools.jsonArrays'), count: s.arrays },
    { label: t('tools.jsonStrings'), count: s.strings },
    { label: t('tools.jsonNumbers'), count: s.numbers },
    { label: t('tools.jsonBooleans'), count: s.booleans },
    { label: t('tools.jsonNull'), count: s.nulls },
  ]
})

const treeReady = computed(() => parsedJson.value !== undefined && view.value === 'tree')
const searchActive = computed(() => searchQuery.value.trim().length > 0)
const searchResult = computed<JsonSearchResult>(() =>
  parsedJson.value === undefined ? EMPTY_SEARCH : searchJson(parsedJson.value, searchQuery.value),
)
const activeHitPath = computed(() => searchResult.value.hitPaths[hitIndex.value] ?? null)

const searchLabel = computed(() => {
  if (!treeReady.value || !searchActive.value) return ''
  const total = searchResult.value.hitPaths.length
  if (total === 0) return t('tools.jsonNoMatchShort')
  return t('tools.jsonSearchPosition', { current: Math.min(hitIndex.value, total - 1) + 1, total })
})

const showEmpty = computed(() => {
  if (parsedJson.value === undefined) return true
  if (view.value === 'text') return false
  return searchActive.value && searchResult.value.hitPaths.length === 0
})

const emptyTitle = computed(() => {
  if (jsonError.value) return t('tools.jsonErrorTitle')
  if (parsedJson.value === undefined) return t('tools.jsonEmptyTitle')
  return t('tools.jsonNoMatch')
})

const emptySub = computed(() => {
  if (jsonError.value) return t('tools.jsonErrorSub')
  if (parsedJson.value === undefined) return t('tools.jsonEmptySub')
  return ''
})

const highlightedJson = computed(() => highlightJSON(jsonOutput.value))

const statusClass = computed(() => (jsonError.value ? 'error' : stats.value ? 'ok' : ''))
const statusText = computed(() => {
  if (jsonError.value) {
    const loc = errorLocation.value
    if (loc) {
      return `${t('tools.jsonErrorLoc', { line: loc.line, column: loc.column })} · ${t('tools.jsonStatusError')}`
    }
    return t('tools.jsonStatusError')
  }
  if (stats.value) return t('tools.jsonValid')
  return t('tools.jsonWaiting')
})
const statusMeta = computed(() => {
  const s = stats.value
  if (!s) return ''
  const lineCount = jsonOutput.value ? jsonOutput.value.split('\n').length : 0
  return [
    t('tools.jsonNodes', { n: s.nodes }),
    t('tools.jsonOutputSize', { size: formatByteSize(outputBytes.value) }),
    t('tools.jsonMinifiedSize', { size: formatByteSize(minifiedBytes.value) }),
    t('tools.jsonLineCount', { n: lineCount }),
  ].join(' · ')
})

// ---------------------------------------------------------------------------
// Search navigation, collapse/expand, paste & clear
// ---------------------------------------------------------------------------
async function scrollToActiveHit() {
  await nextTick()
  const root = treeRef.value
  const path = activeHitPath.value
  if (!root || !path || !treeReady.value) return
  const nodes = Array.from(root.querySelectorAll<HTMLElement>('[data-json-path]'))
  const target = nodes.find(el => el.dataset.jsonPath === path)
  target?.scrollIntoView({ block: 'nearest' })
}

watch(searchQuery, () => {
  hitIndex.value = 0
  void scrollToActiveHit()
})

watch(hitIndex, () => {
  void scrollToActiveHit()
})

watch(
  () => searchResult.value.hitPaths.length,
  total => {
    if (hitIndex.value >= total) hitIndex.value = 0
  },
)

function prevHit() {
  const total = searchResult.value.hitPaths.length
  if (!total) return
  hitIndex.value = (hitIndex.value - 1 + total) % total
}

function nextHit() {
  const total = searchResult.value.hitPaths.length
  if (!total) return
  hitIndex.value = (hitIndex.value + 1) % total
}

function collapseAll() {
  if (parsedJson.value === undefined) return
  collapsedPaths.clear()
  for (const path of collectContainerPaths(parsedJson.value)) collapsedPaths.add(path)
}

function expandAll() {
  collapsedPaths.clear()
}

function locateError() {
  const loc = errorLocation.value
  if (loc) editorRef.value?.locateLine?.(loc.line)
}

async function onPasteAndFormat() {
  const { readClipboardText } = await import('../../composables/useClipboardWrite')
  const text = await readClipboardText()
  if (!text.trim()) return
  jsonInput.value = text
  collapsedPaths.clear()
  searchQuery.value = ''
  hitIndex.value = 0
  // Let the watcher queue its debounced pass, then replace it with an
  // immediate run so pasted text is rendered without waiting.
  await nextTick()
  runFormatNow()
}

function onClear() {
  cancelPendingFormat()
  requestSeq++
  jsonInput.value = ''
  jsonError.value = ''
  clearResult()
  collapsedPaths.clear()
  searchQuery.value = ''
  hitIndex.value = 0
}
</script>

<style scoped>
.json-toolbar {
  flex-wrap: wrap;
  row-gap: 0.5rem;
}
.json-toolbar-left {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.5rem;
}
.json-toolbar-left :deep(.el-checkbox) {
  margin-right: 0;
}

/* Fixed-height workbench: the editor and the result pane scroll inside their
   own frames instead of growing the tools tab page. */
.json-panes {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
  gap: 0.75rem;
  height: clamp(24rem, 54vh, 34rem);
}
.json-pane {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--bg-base);
  border: 1px solid var(--border-subtle);
  border-radius: 7px;
}
.json-pane-head {
  justify-content: space-between;
  flex-wrap: wrap;
  row-gap: 0.375rem;
  min-height: 2.25rem;
  padding: 0.375rem 0.625rem;
  border-bottom: 1px solid var(--border-subtle);
}
.json-pane-title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
}
.json-output-actions {
  align-items: center;
}
.json-meta {
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 0.6875rem;
  color: var(--text-secondary, #909399);
  white-space: nowrap;
}

.json-editor-shell {
  flex: 1;
  min-height: 0;
  display: flex;
  padding: 0.5rem;
}
.json-editor {
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.json-error-bar {
  display: flex;
  align-items: flex-start;
  gap: 0.4rem;
  width: 100%;
  margin: 0;
  padding: 0.5rem 0.625rem;
  border: 0;
  border-top: 1px solid var(--el-color-danger-light-7, rgba(245, 108, 108, 0.35));
  background: rgba(245, 108, 108, 0.08);
  color: var(--el-color-danger, #f56c6c);
  font-family: inherit;
  font-size: 0.75rem;
  line-height: 1.45;
  text-align: left;
  cursor: pointer;
}
.json-error-bar:hover {
  background: rgba(245, 108, 108, 0.14);
}
.json-error-bar svg {
  flex: 0 0 auto;
  margin-top: 0.1rem;
}
.json-error-text {
  min-width: 0;
  word-break: break-word;
}

.json-out-tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  row-gap: 0.375rem;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  border-bottom: 1px solid var(--border-subtle);
}
.json-search-input {
  flex: 1;
  min-width: 8rem;
  max-width: 16rem;
}
.json-search-count {
  min-width: 3.5rem;
  font-size: 0.6875rem;
  color: var(--text-secondary, #909399);
  white-space: nowrap;
}
.json-search-count.none {
  color: var(--text-secondary, #909399);
  opacity: 0.75;
}
.json-tools-spacer {
  flex: 1;
}
.json-icon-btn {
  padding-left: 0.4rem;
  padding-right: 0.4rem;
}

.json-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
  padding: 0.4rem 0.625rem;
  border-bottom: 1px solid var(--border-subtle);
}
.json-chip {
  padding: 0.0625rem 0.45rem;
  border: 1px solid var(--border-subtle);
  border-radius: 999px;
  background: var(--bg-raised, rgba(144, 147, 153, 0.1));
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 0.6875rem;
  color: var(--text-secondary, #909399);
}
.json-chip b {
  margin-left: 0.2rem;
  color: var(--text-primary);
  font-weight: 600;
}

.json-output-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0.4rem;
}
.json-tree {
  padding: 0.125rem 0;
}
.json-text {
  margin: 0;
  padding: 0.4rem 0.45rem;
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 0.8125rem;
  line-height: 1.55;
  white-space: pre;
  user-select: text;
}

/* Token colors for the tree (v-html) and the highlighted text view. */
.json-tree :deep(.tok-key),
.json-text :deep(.tok-key) { color: #79b8ff; }
.json-tree :deep(.tok-string),
.json-text :deep(.tok-string) { color: #9ece6a; }
.json-tree :deep(.tok-number),
.json-text :deep(.tok-number) { color: #d19a66; }
.json-tree :deep(.tok-bool),
.json-text :deep(.tok-bool) { color: #c678dd; }
.json-tree :deep(.tok-null),
.json-text :deep(.tok-null) { color: #56b6c2; }
[data-theme="light"] .json-tree :deep(.tok-key),
[data-theme="light"] .json-text :deep(.tok-key) { color: #0550ae; }
[data-theme="light"] .json-tree :deep(.tok-string),
[data-theme="light"] .json-text :deep(.tok-string) { color: #116329; }
[data-theme="light"] .json-tree :deep(.tok-number),
[data-theme="light"] .json-text :deep(.tok-number) { color: #953800; }
[data-theme="light"] .json-tree :deep(.tok-bool),
[data-theme="light"] .json-text :deep(.tok-bool) { color: #8250df; }
[data-theme="light"] .json-tree :deep(.tok-null),
[data-theme="light"] .json-text :deep(.tok-null) { color: #0f7d87; }

.json-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  height: 100%;
  min-height: 12rem;
  padding: 1.5rem 0.75rem;
  text-align: center;
}
.json-empty-icon {
  color: var(--text-secondary, #909399);
  opacity: 0.55;
}
.json-empty-title {
  font-size: 0.8125rem;
  color: var(--text-secondary, #909399);
}
.json-empty-sub {
  max-width: 22rem;
  font-size: 0.75rem;
  line-height: 1.5;
  color: var(--text-secondary, #909399);
  opacity: 0.75;
}

.json-statusbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.4rem 0.625rem;
  border: 1px solid var(--border-subtle);
  border-radius: 7px;
  background: var(--bg-base);
  font-size: 0.75rem;
  color: var(--text-secondary, #909399);
}
.json-status-left {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-width: 0;
}
.json-status-dot {
  flex: 0 0 auto;
  width: 0.45rem;
  height: 0.45rem;
  border-radius: 50%;
  background: var(--text-secondary, #909399);
}
.json-statusbar.ok .json-status-dot {
  background: #16a34a;
}
.json-statusbar.ok .json-status-left {
  color: #15803d;
}
.json-statusbar.error .json-status-dot {
  background: var(--el-color-danger, #f56c6c);
}
.json-statusbar.error .json-status-left {
  color: var(--el-color-danger, #f56c6c);
}
.json-status-text {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.json-status-right {
  flex: 0 0 auto;
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 0.6875rem;
  color: var(--text-secondary, #909399);
  white-space: nowrap;
}

@media (max-width: 860px) {
  .json-panes {
    grid-template-columns: 1fr;
    height: auto;
  }
  .json-pane {
    height: 24rem;
  }
}
</style>
