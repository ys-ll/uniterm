<template>
  <div class="pane json-root">
    <div class="pane-toolbar json-toolbar">
      <div class="json-toolbar-left">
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
            <el-radio-group v-model="inputFormat" size="small">
              <el-radio-button value="json">JSON</el-radio-button>
              <el-radio-button value="yaml">YAML</el-radio-button>
            </el-radio-group>
            <span class="json-meta">{{ inputMeta }}</span>
          </div>
        </div>
        <div class="json-editor-shell">
          <SyntaxEditor
            ref="editorRef"
            v-model="jsonInput"
            class="json-editor"
            :lang="inputFormat === 'yaml' ? 'yaml' : 'json'"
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
            <el-radio-group v-model="outputView" size="small">
              <el-radio-button value="json-tree">{{ t('tools.jsonViewJsonTree') }}</el-radio-button>
              <el-radio-button value="json-text">{{ t('tools.jsonViewJsonText') }}</el-radio-button>
              <el-radio-button value="yaml-text">{{ t('tools.jsonViewYamlText') }}</el-radio-button>
            </el-radio-group>
          </div>
          <div class="toolbar-actions json-output-actions">
            <el-button size="small" :disabled="!jsonOutput" @click="copy(jsonOutput)">
              {{ t('common.copy') }}
            </el-button>
          </div>
        </div>

        <div v-if="outputView === 'json-text'" class="json-out-tools">
          <el-radio-group v-model="mode" size="small">
            <el-radio-button value="format">{{ t('tools.format') }}</el-radio-button>
            <el-radio-button value="minify">{{ t('tools.minify') }}</el-radio-button>
          </el-radio-group>
          <el-radio-group v-model="indent" size="small" :disabled="mode === 'minify'">
            <el-radio-button value="2">2 {{ t('tools.spaces') }}</el-radio-button>
            <el-radio-button value="4">4 {{ t('tools.spaces') }}</el-radio-button>
            <el-radio-button value="tab">Tab</el-radio-button>
          </el-radio-group>
        </div>

        <div v-if="outputView === 'json-tree'" class="json-out-tools">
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

        <div v-if="outputView === 'json-tree' && statsChips.length > 0" class="json-stats">
          <span v-for="chip in statsChips" :key="chip.label" class="json-chip">
            {{ chip.label }}<b>{{ chip.count }}</b>
          </span>
        </div>

        <div class="json-output-body" :class="{ 'is-editor': outputView !== 'json-tree' }">
          <div
            v-if="parsedJson !== undefined && outputView === 'json-tree' && !showEmpty"
            ref="treeRef"
            class="json-tree"
            @contextmenu="onTreeContextMenu"
          >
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
          <div v-else-if="parsedJson !== undefined" class="json-editor-shell" @contextmenu="onEditorAreaContextMenu">
            <SyntaxEditor
              ref="outputEditorRef"
              :model-value="jsonOutput"
              class="json-editor"
              :lang="outputView === 'json-text' ? 'json' : 'yaml'"
              readonly
              compact
              show-search-button
              selection-copy-menu
              @selection-contextmenu="onEditorCopyContextMenu"
            />
          </div>
          <div v-else class="json-empty">
            <Search v-if="parsedJson !== undefined && searchActive" :size="26" class="json-empty-icon" />
            <FileBraces v-else :size="28" class="json-empty-icon" />
            <div class="json-empty-title">{{ emptyTitle }}</div>
            <div v-if="emptySub" class="json-empty-sub">{{ emptySub }}</div>
          </div>
        </div>
      </section>
    </div>

    <Menu ref="copyMenuRef" v-model:visible="copyMenuVisible">
      <MenuItem iconic :icon="ListChecks" @click="onSelectAllMenu">{{ t('input.selectAll') }}</MenuItem>
      <MenuItem iconic :icon="Copy" @click="onCopyMenu">{{ t('common.copy') }}</MenuItem>
    </Menu>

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
import { ChevronDown, ChevronUp, CircleAlert, Copy, FileBraces, FoldVertical, ListChecks, Search, UnfoldVertical } from '@lucide/vue'
import { useI18n } from '../../i18n'
import { FormatJSON, JsonToYaml, YamlToJson } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { useCopyText } from '../../composables/useCopyText'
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
import Menu from '../Menu.vue'
import MenuItem from '../MenuItem.vue'

type FormatKind = 'json' | 'yaml'
type JsonMode = 'format' | 'minify'
type JsonIndent = '2' | '4' | 'tab'
type JsonOutputView = 'json-tree' | 'json-text' | 'yaml-text'

interface EditorHandle {
  locateLine?: (line: number) => void
}

const { t } = useI18n()
const copy = useCopyText()

const jsonInput = ref('')
const inputFormat = ref<FormatKind>('json')
const outputView = ref<JsonOutputView>('json-tree')
const mode = ref<JsonMode>('format')
const indent = ref<JsonIndent>('2')
const sortKeys = ref(false)
const searchQuery = ref('')
const hitIndex = ref(0)

const jsonOutput = ref('')
const jsonError = ref('')
const parsedJson = ref<unknown>(undefined)
const stats = ref<JsonStats | null>(null)
const outputBytes = ref(0)
const minifiedBytes = ref(0)

const collapsedPaths = reactive(new Set<string>())
const copyMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const copyMenuVisible = ref(false)
const copyMenuText = ref('')
const copyMenuSource = ref<'editor' | 'tree'>('editor')
const outputEditorRef = ref<InstanceType<typeof SyntaxEditor> | null>(null)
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
  const outputIsYaml = outputView.value === 'yaml-text'
  const indentArg = !outputIsYaml && mode.value === 'minify' ? 'min' : (!outputIsYaml ? indent.value : '2')
  try {
    let formatted = ''
    if (inputFormat.value === 'yaml') {
      formatted = await YamlToJson(raw)
    } else {
      formatted = await FormatJSON(raw, indentArg)
    }
    if (seq !== requestSeq) return
    const data = JSON.parse(formatted) as unknown
    const treeData = sortKeys.value ? sortJsonKeys(data) : data
    let output: string
    if (outputIsYaml) {
      output = await JsonToYaml(JSON.stringify(treeData))
      if (seq !== requestSeq) return
    } else if (inputFormat.value === 'yaml' || sortKeys.value) {
      output = stringifyJson(treeData, mode.value === 'minify', indent.value)
    } else {
      output = formatted
    }
    jsonOutput.value = output
    parsedJson.value = treeData
    jsonError.value = ''
    stats.value = analyzeJson(treeData)
    outputBytes.value = utf8ByteLength(output)
    minifiedBytes.value = utf8ByteLength(JSON.stringify(treeData))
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

watch([jsonInput, inputFormat, outputView, mode, indent, sortKeys], scheduleFormat)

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

const treeReady = computed(() => parsedJson.value !== undefined && outputView.value === 'json-tree')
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
  if (outputView.value !== 'json-tree') return false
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

const statusClass = computed(() => (jsonError.value ? 'error' : stats.value ? 'ok' : ''))
const statusText = computed(() => {
  if (jsonError.value) {
    const loc = errorLocation.value
    if (loc) {
      return `${t('tools.jsonErrorLoc', { line: loc.line, column: loc.column })} · ${t('tools.jsonStatusError')}`
    }
    return t('tools.jsonStatusError')
  }
  if (stats.value) return inputFormat.value === 'yaml' ? t('tools.yamlValid') : t('tools.jsonValid')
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

function openCopyMenu(e: MouseEvent, text: string, source: 'editor' | 'tree') {
  e.preventDefault()
  e.stopPropagation()
  copyMenuText.value = text
  copyMenuSource.value = source
  copyMenuRef.value?.openAt(e.clientX, e.clientY)
}

function onEditorCopyContextMenu(e: MouseEvent, text: string) {
  openCopyMenu(e, text, 'editor')
}

function onEditorAreaContextMenu(e: MouseEvent) {
  // Reached when the editor has no selection (the core handler only intercepts
  // non-empty selections and lets empty ones bubble up to this wrapper).
  openCopyMenu(e, '', 'editor')
}

function onTreeContextMenu(e: MouseEvent) {
  let text = ''
  const tree = treeRef.value
  const selection = window.getSelection?.()
  if (tree && selection && !selection.isCollapsed && selection.rangeCount > 0) {
    const range = selection.getRangeAt(0)
    if (tree.contains(range.commonAncestorContainer)) text = selection.toString()
  }
  openCopyMenu(e, text, 'tree')
}

function onSelectAllMenu() {
  copyMenuVisible.value = false
  if (copyMenuSource.value === 'tree') {
    const tree = treeRef.value
    const selection = window.getSelection?.()
    if (!tree || !selection) return
    const range = document.createRange()
    range.selectNodeContents(tree)
    selection.removeAllRanges()
    selection.addRange(range)
    return
  }
  outputEditorRef.value?.selectAll?.()
}

async function onCopyMenu() {
  const text = copyMenuText.value || jsonOutput.value
  copyMenuVisible.value = false
  copyMenuText.value = ''
  if (text) await copy(text)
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
