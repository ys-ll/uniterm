<template>
  <div ref="rootRef" class="db-query-editor">
    <div v-if="loading" class="loading-overlay">
      <div class="loading-box">
        <div class="spinner" />
        <span class="loading-text">{{ t('db.loading') }}</span>
        <button class="btn btn-default" @click="onCancelQuery">{{ t('common.cancel') }}</button>
      </div>
    </div>
    <div class="editor-top" :style="editorCollapsed ? {} : { height: topHeight + 'px' }">
      <div class="editor-toolbar">
        <input
          v-model="nlInput"
          class="nl-input"
          :placeholder="t('mongodb.aiPlaceholder')"
          @keydown.enter="generateSQL"
        />
        <button class="btn btn-default btn-sm" @click="generateSQL" :disabled="aiGenerating || !nlInput.trim()">
          <Sparkles :size="'0.875rem'" :class="{ 'ai-pulse': aiGenerating }" />
          {{ aiGenerating ? '...' : 'AI' }}
        </button>
        <button class="btn btn-default btn-sm" @click="historyOpen = !historyOpen">
          <History :size="'0.875rem'" />
          {{ t('db.queryHistory') }}
        </button>
        <button class="btn btn-ghost btn-icon btn-sm" :title="t('db.runSqlFile')" @click="onOpenScriptFile">
          <FolderOpen :size="'0.875rem'" />
        </button>
        <button class="btn btn-primary btn-sm" title="Ctrl+Enter" @click="onExecute">{{ t('db.execute') }}</button>
        <button
          class="btn btn-ghost btn-icon btn-sm editor-collapse-btn"
          :title="editorCollapsed ? t('common.expand') : t('common.collapse')"
          @click="editorCollapsed = !editorCollapsed"
        >
          <ChevronDown v-if="editorCollapsed" :size="'0.875rem'" />
          <ChevronUp v-else :size="'0.875rem'" />
        </button>
      </div>
      <div v-if="historyOpen" class="history-panel">
        <div v-if="history.length === 0" class="history-empty">{{ t('db.noHistory') }}</div>
        <button
          v-for="item in history"
          :key="item.id"
          class="history-item"
          @click="applyHistory(item)"
        >
          <span class="history-sql">{{ item.sql }}</span>
          <span class="history-meta">
            <span v-if="item.error" class="history-err">err</span>
            <span v-else>{{ item.rowCount ?? 0 }} {{ t('db.rows') }}</span>
            ? {{ item.durationMs }}ms
          </span>
        </button>
      </div>
      <div v-show="!editorCollapsed" class="sql-editor-wrap">
        <SyntaxEditor
          ref="editorRef"
          v-model="sql"
          file-path="query.sql"
          compact
          @execute="onExecute"
        />
      </div>
    </div>
    <div v-show="!editorCollapsed" class="editor-resizer" @mousedown="onResizeStart" />
    <div class="editor-bottom">
      <div v-if="error" class="error-msg" @contextmenu="onErrorContextMenu">
        <span class="error-msg-text">{{ error }}</span>
        <button class="error-msg-close" :title="t('common.close')" :aria-label="t('common.close')" @click="error = ''">
          <X :size="14" />
        </button>
      </div>
      <div v-if="scriptResult" class="script-result" :class="{ 'has-error': scriptResult.failedLine }">
        <template v-if="scriptResult.failedLine">
          <div class="script-error-head">{{ t('db.scriptFailedLine', { line: scriptResult.failedLine }) }}</div>
          <div class="script-error-detail">{{ scriptResult.error }}</div>
          <pre class="script-error-sql">{{ scriptResult.failedSql }}</pre>
        </template>
        <template v-else>
          <span class="script-ok">{{ t('db.scriptExecuted', { n: scriptResult.executed }) }}</span>
          <span class="script-affected">{{ t('db.affectedRowsTotal') }}: {{ scriptResult.affectedTotal }}</span>
        </template>
      </div>
      <div v-if="execResult" class="result-info">
        {{ t('db.affectedRows') }}: {{ execResult.affected }}
        <span v-if="lastDurationMs != null" class="result-duration"> · {{ lastDurationMs }}ms</span>
      </div>

      <div v-if="queryResult" class="result-toolbar">
        <button v-if="tableName" class="btn btn-default btn-sm" @click="onToggleBrowseControls">
          <ListFilter :size="14" /> {{ t('db.filterSort') }}<span v-if="browseMode && (appliedFilters.length || appliedSorts.length)"> ({{ appliedFilters.length + appliedSorts.length }})</span>
        </button>
        <input
          v-model="resultFilter"
          class="result-filter"
          :placeholder="t('db.filterResults')"
        />
        <div class="result-toolbar-right">
          <button
            v-if="tableName && !isView"
            class="btn btn-default btn-sm"
            @click="startInsertRow"
          ><Plus :size="'0.875rem'" /> {{ t('db.insertRow') }}</button>
          <button
            v-if="tableName && !isView"
            ref="importBtnRef"
            class="btn btn-default btn-sm"
            @click.stop="importMenuRef?.toggle($event.currentTarget)"
          >
            <Download :size="14" /> {{ t('db.import') }}
          </button>
          <Menu
            v-if="tableName && !isView"
            ref="importMenuRef"
            v-model:visible="importMenuVisible"
            align="end"
          >
            <MenuItem iconic :icon="Upload" @click="openCSVImport">CSV</MenuItem>
          </Menu>
          <button
            ref="exportBtnRef"
            class="btn btn-default btn-sm"
            :title="t('db.exportResults')"
            @click.stop="exportMenuRef?.toggle($event.currentTarget)"
          >
            <Upload :size="14" /> {{ t('db.export') }}
          </button>
          <Menu
            ref="exportMenuRef"
            v-model:visible="exportMenuVisible"
            align="end"
          >
            <MenuItem iconic :icon="Download" @click="onExportResults('csv')">CSV</MenuItem>
            <MenuItem iconic :icon="Download" @click="onExportResults('txt')">TXT</MenuItem>
            <MenuItem iconic :icon="Download" @click="onExportResults('json')">JSON</MenuItem>
          </Menu>
        </div>
      </div>

      <div v-if="queryResult && browseMode && browseControlsOpen" class="browse-controls">
        <div class="browse-rule-title">{{ t('db.filters') }}</div>
        <div v-for="(rule, i) in filterDrafts" :key="i" class="browse-rule">
          <select v-model="rule.column" class="browse-select">
            <option value="">{{ t('db.chooseColumn') }}</option>
            <option v-for="col in browseColumns" :key="col" :value="col">{{ col }}</option>
          </select>
          <select v-model="rule.op" class="browse-select">
            <option value="contains">{{ t('db.contains') }}</option>
            <option value="equals">{{ t('db.equals') }}</option>
            <option value="startsWith">{{ t('db.startsWith') }}</option>
            <option value="isNull">{{ t('db.isNull') }}</option>
            <option value="isNotNull">{{ t('db.isNotNull') }}</option>
          </select>
          <input v-if="rule.op !== 'isNull' && rule.op !== 'isNotNull'" v-model="rule.value" class="browse-value" :placeholder="t('db.filterValue')" @keydown.enter="applyBrowseControls" />
          <span v-else class="browse-value" />
          <button class="btn btn-ghost btn-icon btn-sm" :title="t('common.delete')" @click="filterDrafts.splice(i, 1)"><X :size="14" /></button>
        </div>
        <button class="btn btn-ghost btn-sm" @click="filterDrafts.push({ column: '', op: 'contains', value: '' })">{{ t('db.addFilter') }}</button>
        <div class="browse-rule-title">{{ t('db.sortRules') }}</div>
        <div v-for="(rule, i) in sortDrafts" :key="i" class="browse-rule">
          <select v-model="rule.column" class="browse-select">
            <option value="">{{ t('db.chooseColumn') }}</option>
            <option v-for="col in browseColumns" :key="col" :value="col">{{ col }}</option>
          </select>
          <select v-model="rule.desc" class="browse-select">
            <option :value="false">{{ t('db.ascending') }}</option>
            <option :value="true">{{ t('db.descending') }}</option>
          </select>
          <span class="browse-value" />
          <button class="btn btn-ghost btn-icon btn-sm" :title="t('common.delete')" @click="sortDrafts.splice(i, 1)"><X :size="14" /></button>
        </div>
        <div class="browse-actions">
          <button class="btn btn-ghost btn-sm" @click="sortDrafts.push({ column: '', desc: false })">{{ t('db.addSort') }}</button>
          <button class="btn btn-default btn-sm" @click="resetBrowseControls">{{ t('db.clearFilters') }}</button>
          <button class="btn btn-primary btn-sm" @click="applyBrowseControls">{{ t('db.applyFilterSort') }}</button>
        </div>
      </div>

      <div v-if="queryResult" class="result-grid">
        <DBResultGrid
          ref="resultGridRef"
          :key="`grid-${canEditRows ? 1 : 0}-${queryResult.columns.map(c => c.name).join('|')}`"
          :rows="displayRows"
          :columns="queryResult.columns"
          :can-edit="canEditRows"
          :primary-keys="resolvedPrimaryKeys"
          :table-columns="tableColumns"
          :empty-text="t('db.noData')"
          :actions-label="t('db.actions')"
          :edit-label="t('common.edit')"
          :duplicate-label="t('db.duplicateRow')"
          :delete-label="t('common.delete')"
          @pending-change="onPendingChange"
          @edit-row="startEditRowByRow"
          @duplicate-row="onDuplicateRowByRow"
          @delete-row="onDeleteRowByRow"
          @editing-change="onEditingChange"
          @insert-row="startInsertRow"
          @delete-rows="onDeleteRows"
        />
      </div>

      <div v-if="queryResult && canEditRows && pendingCount > 0" class="save-bar">
        <span class="save-hint">{{ pendingCount }} {{ t('db.unsavedChanges') }}</span>
        <button class="btn btn-default btn-sm" :disabled="savingRows" @click="onUndoEdits">{{ t('common.undo') }}</button>
        <button class="btn btn-primary btn-sm" :disabled="savingRows" @click="onSaveEdits">{{ t('common.save') }}</button>
      </div>

      <div v-if="queryResult" class="result-footer">
        <span class="result-count">
          {{ displayRows.length }}{{ resultFilter ? ` / ${queryResult.rows.length}` : '' }} {{ t('db.rows') }}
          <span v-if="lastDurationMs != null"> · {{ lastDurationMs }}ms</span>
        </span>
        <el-pagination
          v-if="browseMode"
          size="small"
          background
          layout="sizes, prev, pager, next"
          :total="browsePageTotal"
          :page-size="pageSize"
          :current-page="page + 1"
          :page-sizes="[100, 200, 500]"
          @current-change="onPageChange"
          @size-change="onPageSizeChange"
        />
      </div>

      <el-dialog
        v-model="insertingRow"
        :title="t('db.insertRow')"
        width="40rem"
        append-to-body
        destroy-on-close
      >
        <div class="row-form">
          <div v-for="col in insertColumns" :key="col" class="row-form-row">
            <span class="field-name" :title="col">{{ col }}</span>
            <span class="field-type" :title="getColumnType(col)">{{ getColumnType(col) }}</span>
            <input v-model="insertValues[col]" class="field-input" :disabled="insertNulls[col] || insertAutoIncrement[col]" :placeholder="getColumnPlaceholder(col)" />
            <label v-if="isColumnAuto(col)" class="field-toggle"><input type="checkbox" v-model="insertAutoIncrement[col]" /> {{ t('db.autoIncrement') }}</label>
            <label v-else-if="!isColumnPrimary(col) && getColumnNullable(col)" class="field-toggle"><input type="checkbox" v-model="insertNulls[col]" /> NULL</label>
            <span v-else class="field-toggle"></span>
          </div>
        </div>
        <template #footer>
          <el-button @click="onInsertCancel">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="onInsertConfirm">{{ t('common.confirm') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="csvDialogOpen" :title="t('db.importCSV')" width="48rem" append-to-body destroy-on-close>
        <p class="csv-path">{{ csvPath }}</p>
        <p class="csv-hint">{{ t('db.csvMappingHint') }}</p>
        <p v-if="error" class="csv-error">{{ error }}</p>
        <div class="csv-mapping">
          <div v-for="(header, i) in csvPreview?.headers || []" :key="i" class="csv-mapping-row">
            <span :title="header">{{ header }}</span>
            <span>{{ csvPreview?.rows?.[0]?.[i] ?? '' }}</span>
            <select v-model="csvTargetColumns[i]" class="browse-select">
              <option value="">{{ t('db.skipColumn') }}</option>
              <option v-for="col in csvColumnOptions" :key="col" :value="col">{{ col }}</option>
            </select>
          </div>
        </div>
        <p class="csv-hint">{{ t('db.csvPreviewCount', { count: csvPreview?.rows?.length || 0 }) }}</p>
        <div class="csv-sample">
          <table>
            <thead><tr><th v-for="(header, i) in csvPreview?.headers || []" :key="i">{{ header }}</th></tr></thead>
            <tbody><tr v-for="(row, i) in csvPreview?.rows || []" :key="i"><td v-for="(cell, j) in row" :key="j">{{ cell }}</td></tr></tbody>
          </table>
        </div>
        <template #footer>
          <el-button @click="csvDialogOpen = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="importingCsv" @click="onImportCSV">{{ t('db.importCSV') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog
        v-model="editingRow"
        :title="t('common.edit')"
        width="40rem"
        append-to-body
        destroy-on-close
      >
        <div class="row-form">
          <div v-for="col in editRowColumns" :key="col" class="row-form-row">
            <span class="field-name" :title="col">{{ col }}</span>
            <span class="field-type" :title="getColumnType(col)">{{ getColumnType(col) }}</span>
            <input v-model="editRowValues[col]" class="field-input" :disabled="editNulls[col]" />
            <label v-if="!isColumnPrimary(col) && getColumnNullable(col)" class="field-toggle"><input type="checkbox" v-model="editNulls[col]" /> NULL</label>
            <span v-else class="field-toggle"></span>
          </div>
        </div>
        <template #footer>
          <el-button @click="onEditRowCancel">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="onEditRowConfirm">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </div>
    <Menu ref="errorCopyMenuRef" v-model:visible="errorCopyMenuVisible">
      <MenuItem iconic :icon="Copy" @click="onErrorCopyMenu">{{ t('common.copy') }}</MenuItem>
    </Menu>
  </div>
</template>

<script setup lang="ts">
import { ref, shallowRef, computed, watch, nextTick, onMounted } from 'vue'
import { Sparkles, History, FolderOpen, Download, Upload, Plus, ChevronUp, ChevronDown, ListFilter, X, Copy } from '@lucide/vue'
import { isNarrowScreen } from '../utils/platform'
import { ElMessageBox } from 'element-plus'
import { useI18n } from '../i18n'
import SyntaxEditor from './SyntaxEditor.vue'
import DBResultGrid from './DBResultGrid.vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import { ExecuteQuery, ExecuteStatement, GetTables, GetTableSchema, DBDefaultTableQuery, DBBrowseTable, DBUpdateRowsAtomic, DBPreviewCSV, DBImportCSV, DBInsertRow, DBUpdateRow, DBDeleteRow, ExecuteSQLScript, OpenFileDialogFiltered, ReadFileBase64, SaveFileDialogFiltered, WriteFileBase64, LogMessage } from '../../bindings/github.com/ys-ll/uniterm/app'
import { chat } from '../services/llm'
import { msg } from '../services/message'
import { isWebServerMode, pickAndStageLocalFileInBrowser, pickBrowserFiles, readBrowserFileAsText, saveBase64InWebServerMode } from '../services/webSftpBridge'
import { Clipboard } from '@wailsio/runtime'
import { loadSqlHistory, pushSqlHistory } from '../composables/useDbSqlHistory'
import type { QueryResult, ExecResult, ColumnInfo, HistoryEntry } from '../types/database'
import { ScriptResult } from '../../bindings/github.com/ys-ll/uniterm/backend/database/models'
import { tryAndroidSave } from '../utils/androidSave'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  sessionId: string
  tableName?: string
  dbName?: string
  dbType?: string
  primaryKeys?: string[]
  tableColumns?: ColumnInfo[]
  isView?: boolean
  autoRun?: boolean
}>(), {
  autoRun: true,
})

const emit = defineEmits<{
  cellUpdated: []
  'pending-change': [pending: boolean]
  'operation-busy': [busy: boolean]
}>()

const sql = ref('')
const nlInput = ref('')
const errorCopyMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const errorCopyMenuVisible = ref(false)

// Right-click on the inline error area offers a copy action for the selected
// text (the message itself is selectable but has no default context menu).
function onErrorContextMenu(e: MouseEvent) {
  if (!window.getSelection()?.toString()) return
  e.preventDefault()
  e.stopPropagation()
  errorCopyMenuRef.value?.openAt(e.clientX, e.clientY)
}

async function onErrorCopyMenu() {
  const sel = window.getSelection()?.toString() || ''
  if (sel) {
    try { await Clipboard.SetText(sel) } catch { try { await navigator.clipboard.writeText(sel) } catch { /* ignore */ } }
  }
  errorCopyMenuVisible.value = false
}
const aiGenerating = ref(false)
const queryResult = shallowRef<QueryResult | null>(null)
const execResult = ref<ExecResult | null>(null)
const error = ref('')
const loading = ref(false)
const lastDurationMs = ref<number | null>(null)
const editorRef = ref<InstanceType<typeof SyntaxEditor> | null>(null)
let cancelled = false

const page = ref(0)
const pageSize = ref(100)
const browseMode = ref(false)
const browseHasMore = ref(false)
const browseSql = ref('')
type FilterRule = { column: string; op: 'contains' | 'equals' | 'startsWith' | 'isNull' | 'isNotNull'; value: string }
type SortRule = { column: string; desc: boolean }
const browseControlsOpen = ref(false)
const filterDrafts = ref<FilterRule[]>([])
const sortDrafts = ref<SortRule[]>([])
const appliedSorts = ref<SortRule[]>([])
const appliedFilters = ref<FilterRule[]>([])
const browseColumns = computed(() => props.tableColumns?.length ? props.tableColumns.map(c => c.name) : (queryResult.value?.columns.map(c => c.name) || []))
const resultFilter = ref('')

const historyOpen = ref(false)
const history = ref<HistoryEntry[]>([])

async function executeBrowse() {
  if (!props.tableName) return
  error.value = ''
  loading.value = true
  const started = performance.now()
  try {
    const result = await DBBrowseTable(props.sessionId, props.dbName || '', props.tableName, {
      filters: appliedFilters.value.map(f => ({ ...f })),
      sorts: appliedSorts.value.map(s => ({ ...s })),
      limit: pageSize.value,
      offset: page.value * pageSize.value,
    })
    queryResult.value = result
    browseHasMore.value = result.hasMore === true
    lastDurationMs.value = Math.round(performance.now() - started)
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

/** Toggle the filter/sort panel; from a custom query, jump back to the
 *  table browse view first — applied filters survive the round trip. */
async function onToggleBrowseControls() {
  if (browseMode.value) {
    browseControlsOpen.value = !browseControlsOpen.value
    return
  }
  if (!(await confirmDiscardEdits())) return
  browseControlsOpen.value = true
  await loadBrowseSql(0)
  await executeBrowse()
}

async function applyBrowseControls() {
  const filters = filterDrafts.value.filter(f => f.column).map(f => ({ ...f }))
  const sorts = sortDrafts.value.filter(s => s.column).map(s => ({ ...s }))
  if (new Set(sorts.map(s => s.column)).size !== sorts.length) {
    error.value = t('db.duplicateSortColumn')
    return
  }
  if (!(await confirmDiscardEdits())) return
  appliedFilters.value = filters
  appliedSorts.value = sorts
  page.value = 0
  await loadBrowseSql(0)
  await executeBrowse()
}

async function resetBrowseControls() {
  if (!(await confirmDiscardEdits())) return
  filterDrafts.value = []
  sortDrafts.value = []
  appliedFilters.value = []
  appliedSorts.value = []
  page.value = 0
  await loadBrowseSql(0)
  await executeBrowse()
}

const resolvedPrimaryKeys = computed(() => {
  if (!props.tableName || props.isView || !props.primaryKeys?.length || !queryResult.value) return [] as string[]
  const colMap = new Map(queryResult.value.columns.map(c => [c.name.toLowerCase(), c.name]))
  const resolved: string[] = []
  for (const pk of props.primaryKeys) {
    const actual = colMap.get(pk.toLowerCase())
    if (!actual) return []
    resolved.push(actual)
  }
  return resolved
})

// Editable whenever the result carries primary keys, browse mode or not
// (matches the pre-atomic-save behavior; changing LIMIT must not lock the grid).
const canEditRows = computed(() => resolvedPrimaryKeys.value.length > 0)

async function onDuplicateRowByRow(row: Record<string, any>) {
  if (!(await startInsertRow())) return
  for (const col of insertColumns.value) {
    if (insertAutoIncrement.value[col]) continue
    insertNulls.value[col] = row[col] == null
    insertValues.value[col] = row[col] == null ? '' : String(row[col])
  }
}

const displayRows = computed(() => {
  let rows = queryResult.value?.rows || []
  // Quick filter always applies to the loaded page; in browse mode the
  // database-side filter/sort coexists with it instead of replacing it.
  const q = resultFilter.value.trim().toLowerCase()
  if (q) {
    rows = rows.filter(row =>
      Object.values(row).some(v => v != null && String(v).toLowerCase().includes(q))
    )
  }
  if (browseMode.value) return rows
  return rows
})

const browsePageTotal = computed(() => {
  const rows = queryResult.value?.rows.length ?? 0
  if (browseHasMore.value) return (page.value + 1) * pageSize.value + 1
  return page.value * pageSize.value + rows
})

// ── Export result rows as CSV / TXT / JSON ──

const exportMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const exportMenuVisible = ref(false)
const importMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const importMenuVisible = ref(false)
const csvDialogOpen = ref(false)
const csvPath = ref('')
const csvPreview = shallowRef<{ headers: string[]; rows: string[][] } | null>(null)
const csvTargetColumns = ref<string[]>([])
const csvColumnOptions = ref<string[]>([])
const importingCsv = ref(false)

async function openCSVImport() {
  if (!props.tableName || !(await confirmDiscardEdits())) return
  try {
    // Web mode: stage the CSV into the worker; preview/import read the
    // container path on the Go side.
    let path = ''
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('.csv')
      if (!staged) return
      path = staged.stagedPath
    } else {
      path = await OpenFileDialogFiltered(t('db.importCSV'), 'CSV File', '*.csv')
    }
    if (!path) return
    const [preview, schema] = await Promise.all([
      DBPreviewCSV(path),
      GetTableSchema(props.sessionId, props.dbName || '', props.tableName),
    ])
    csvPath.value = path
    csvPreview.value = preview
    csvColumnOptions.value = schema.columns.map((c: ColumnInfo) => c.name)
    csvTargetColumns.value = preview.headers.map((header: string) => csvColumnOptions.value.find(col => col.toLowerCase() === header.toLowerCase()) || '')
    csvDialogOpen.value = true
    error.value = ''
  } catch (e: any) {
    if (!isDialogCancel(e)) error.value = e?.message || String(e)
  }
}

async function onImportCSV() {
  if (!props.tableName || !csvPreview.value || importingCsv.value) return
  const mapping = csvTargetColumns.value.flatMap((target, sourceIndex) => target ? [{ sourceIndex, target }] : [])
  if (!mapping.length || new Set(mapping.map(m => m.target)).size !== mapping.length) {
    error.value = t('db.invalidCSVMapping')
    return
  }
  importingCsv.value = true
  emit('operation-busy', true)
  try {
    const count = await DBImportCSV(props.sessionId, props.dbName || '', props.tableName, csvPath.value, mapping)
    csvDialogOpen.value = false
    error.value = ''
    msg.success(t('db.csvImported', { count }))
    emit('cellUpdated')
    page.value = 0
    await loadBrowseSql(0)
    await executeBrowse()
  } catch (e: any) {
    error.value = e?.message || String(e)
  } finally {
    importingCsv.value = false
    emit('operation-busy', false)
  }
}

function csvCell(v: unknown): string {
  if (v == null) return ''
  const s = String(v)
  return /[",\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s
}

function fmtCell(v: unknown): string {
  if (v == null) return 'NULL'
  if (typeof v === 'object') return JSON.stringify(v)
  return String(v)
}

function buildExportText(format: 'csv' | 'txt' | 'json'): string {
  const cols = queryResult.value?.columns.map(c => c.name) || []
  const rows = displayRows.value
  if (format === 'json') {
    return JSON.stringify(rows.map(r => Object.fromEntries(cols.map(c => [c, r[c] ?? null]))), null, 2)
  }
  if (format === 'txt') {
    // Tab-separated with a header line; matches what spreadsheet tools paste back.
    return [cols.join('\t'), ...rows.map(r => cols.map(c => fmtCell(r[c])).join('\t'))].join('\n')
  }
  // BOM so Excel detects UTF-8; CRLF per RFC 4180.
  return '﻿' + [cols.map(csvCell).join(','), ...rows.map(r => cols.map(c => csvCell(r[c])).join(','))].join('\r\n')
}

async function onExportResults(format: 'csv' | 'txt' | 'json') {
  exportMenuVisible.value = false
  if (!queryResult.value?.rows.length) return
  try {
    const ext = format === 'json' ? 'json' : format === 'txt' ? 'txt' : 'csv'
    const label = format === 'json' ? 'JSON File' : format === 'txt' ? 'Text File' : 'CSV File'
    const mime = format === 'json' ? 'application/json' : format === 'csv' ? 'text/csv' : 'text/plain'
    const defaultName = `${props.tableName || 'query_result'}_${new Date().toISOString().slice(0, 10)}.${ext}`
    const b64 = encodeBase64(buildExportText(format))
    // Android: save through the system "save to" picker instead of the
    // (unsupported) native save dialog.
    const androidOutcome = await tryAndroidSave(defaultName, mime, b64)
    if (androidOutcome !== 'fallback') {
      if (androidOutcome === 'saved') msg.success(t('db.exportDone', { name: defaultName }))
      return
    }
    // Web-server mode: no native save dialog — hand the payload to the
    // browser's download manager instead.
    if (await saveBase64InWebServerMode(defaultName, mime, b64)) return
    const path = await SaveFileDialogFiltered(t('db.exportResults'), defaultName, label, `*.${ext}`)
    if (!path) return
    await WriteFileBase64(path, b64)
    msg.success(t('db.exportDone', { name: path.split('/').pop() || defaultName }))
  } catch (e: any) {
    msg.error(e?.message || String(e))
  }
}

function encodeBase64(text: string): string {
  const bytes = new TextEncoder().encode(text)
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin)
}

function refreshHistory() {
  history.value = loadSqlHistory(props.sessionId)
}

function applyHistory(item: HistoryEntry) {
  sql.value = item.sql
  browseMode.value = false
  historyOpen.value = false
}

function firstStatement(text: string): string {
  const trimmed = text.trim()
  if (!trimmed) return ''
  const parts = trimmed.split(';').map(s => s.trim()).filter(Boolean)
  return parts[0] || trimmed
}

function isQuerySql(text: string): boolean {
  const stmt = firstStatement(text)
  return /^\s*(WITH|SELECT|SHOW|DESCRIBE|DESC|EXPLAIN|PRAGMA)\b/i.test(stmt)
}

function hasMultipleStatements(text: string): boolean {
  return SplitScriptLike(text).length > 1
}

// Lightweight statement count: respects quotes and line comments so a `;`
// inside a literal doesn't count as a separator. Block comments/DELIMITER
// don't matter for the >1 check in practice.
function SplitScriptLike(text: string): string[] {
  const parts: string[] = []
  let cur = ''
  let inSingle = false
  let inDouble = false
  let inBacktick = false
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    const prev = i > 0 ? text[i - 1] : ''
    if (c === "'" && !inDouble && !inBacktick && prev !== '\\') inSingle = !inSingle
    else if (c === '"' && !inSingle && !inBacktick && prev !== '\\') inDouble = !inDouble
    else if (c === '`' && !inSingle && !inDouble) inBacktick = !inBacktick
    else if (c === ';' && !inSingle && !inDouble && !inBacktick) {
      if (cur.trim()) parts.push(cur)
      cur = ''
      continue
    }
    cur += c
  }
  if (cur.trim()) parts.push(cur)
  return parts
}

function normalizeSql(s: string): string {
  return s.replace(/\s+/g, ' ').trim()
}

async function loadBrowseSql(offset = 0) {
  void LogMessage(`Q1 loadBrowseSql table=${props.tableName} offset=${offset}`)
  if (!props.tableName) return
  browseSql.value = await DBDefaultTableQuery(
    props.sessionId,
    props.dbName || '',
    props.tableName,
    pageSize.value,
    offset,
  )
  void LogMessage(`Q2 browseSql set ${offset}`)
  sql.value = browseSql.value
  browseMode.value = true
}

watch(() => props.tableName, async (name) => {
  insertingRow.value = false
  editingRow.value = false
  if (!name) return
  page.value = 0
  await loadBrowseSql(0)
  if (props.autoRun) await onExecute()
})

onMounted(async () => {
  void LogMessage(`Q0 onMounted table=${props.tableName}`)
  refreshHistory()
  if (!props.tableName) return
  page.value = 0
  await loadBrowseSql(0)
  void LogMessage(`Q3 onMounted-lb-done table=${props.tableName}`)
  if (props.autoRun) await onExecute()
})

async function generateSQL() {
  const input = nlInput.value.trim()
  if (!input) return
  aiGenerating.value = true
  error.value = ''
  try {
    const dbType = props.dbType || 'MySQL'
    const dbName = props.dbName || 'unknown'

    let tables: Array<{ name: string; type?: string }> = []
    try {
      tables = await GetTables(props.sessionId, dbName)
    } catch { /* ignore */ }

    // Pick relevant tables: current table, names mentioned in the prompt, else first 12.
    const lower = input.toLowerCase()
    const mentioned = tables.filter(t => lower.includes(t.name.toLowerCase())).map(t => t.name)
    const preferred: string[] = []
    if (props.tableName) preferred.push(props.tableName)
    for (const n of mentioned) {
      if (!preferred.includes(n)) preferred.push(n)
    }
    if (preferred.length === 0) {
      preferred.push(...tables.slice(0, 12).map(t => t.name))
    }

    const schemas: Record<string, unknown> = {}
    // Prefer already-loaded columns for the active table.
    if (props.tableName && props.tableColumns?.length) {
      schemas[props.tableName] = props.tableColumns.map(c => ({
        name: c.name,
        type: c.type,
        nullable: c.nullable,
        comment: c.comment || undefined,
      }))
    }
    for (const name of preferred.slice(0, 12)) {
      if (schemas[name]) continue
      try {
        const schema = await GetTableSchema(props.sessionId, dbName, name)
        schemas[name] = schema.columns?.map(c => ({
          name: c.name,
          type: c.type,
          nullable: c.nullable,
          comment: c.comment || undefined,
        })) || []
      } catch {
        schemas[name] = []
      }
    }

    const tableList = tables.map(t => t.name).join(', ')
    let result = ''
    await chat({
      system: `You are a SQL assistant for ${dbType}. Convert the user's natural language into ONE executable ${dbType} SQL statement.
Rules:
- Output ONLY raw SQL. No markdown fences, no explanation, no comments.
- Use ${dbType}-specific syntax and identifier quoting.
- For SELECT queries, always include LIMIT 100 (or dialect equivalent such as FETCH/TOP) unless the user asks otherwise.
- Prefer the provided schema. If unsure about a column, pick the closest match from schema.`,
      messages: [
        {
          role: 'user',
          content: `Database: ${dbName}
All tables: ${tableList || '(unknown)'}
Schema JSON: ${JSON.stringify(schemas)}
${props.tableName ? `Current table: ${props.tableName}\n` : ''}
Request: ${input}`,
        },
      ],
      onChunk: (chunk: string) => { result += chunk },
    })

    const cleaned = result.trim()
      .replace(/^```[\w]*\n?/i, '')
      .replace(/\n?```$/i, '')
      .trim()
    if (!cleaned) {
      throw new Error(t('db.aiEmptyResult'))
    }
    sql.value = cleaned
    browseMode.value = false
    await nextTick()
    editorRef.value?.focus?.()
  } catch (e: any) {
    const message = e?.message || String(e)
    error.value = message
  } finally {
    aiGenerating.value = false
  }
}

async function onExecute() {
  const selected = editorRef.value?.getSelectedOrAll?.() ?? sql.value
  const toRun = selected.trim()
  if (!toRun) return
  if (!(await confirmDiscardEdits())) return
  if (browseMode.value && normalizeSql(sql.value) === normalizeSql(browseSql.value) && normalizeSql(toRun) === normalizeSql(browseSql.value)) {
    await executeBrowse()
    return
  }
  browseMode.value = false
  error.value = ''
  queryResult.value = null
  execResult.value = null
  scriptResult.value = null
  loading.value = true
  cancelled = false
  resultFilter.value = ''
  const started = performance.now()

  try {
    // Multi-statement scripts must run as a script: ExecuteQuery/Statement
    // would only send the first statement (multiStatements is off in the DSN).
    if (hasMultipleStatements(toRun)) {
      const result = await ExecuteSQLScript(props.sessionId, props.dbName || '', toRun)
      if (!cancelled) {
        scriptResult.value = result
        if (result?.failedLine) emit('cellUpdated')
      }
    } else if (isQuerySql(toRun)) {
      const result = await ExecuteQuery(props.sessionId, props.dbName || '', firstStatement(toRun))
      if (!cancelled) {
        queryResult.value = result
        browseHasMore.value = browseMode.value && result.rows.length >= pageSize.value
        lastDurationMs.value = Math.round(performance.now() - started)
        history.value = pushSqlHistory(props.sessionId, {
          sql: toRun,
          executedAt: new Date().toISOString(),
          durationMs: lastDurationMs.value,
          rowCount: result.rows.length,
        })
      }
    } else {
      const result = await ExecuteStatement(props.sessionId, props.dbName || '', toRun)
      if (!cancelled) {
        execResult.value = result
        lastDurationMs.value = Math.round(performance.now() - started)
        history.value = pushSqlHistory(props.sessionId, {
          sql: toRun,
          executedAt: new Date().toISOString(),
          durationMs: lastDurationMs.value,
          rowCount: result.affected,
        })
      }
    }
  } catch (e: any) {
    if (!cancelled) {
      error.value = e?.message || String(e)
      lastDurationMs.value = Math.round(performance.now() - started)
      history.value = pushSqlHistory(props.sessionId, {
        sql: toRun,
        executedAt: new Date().toISOString(),
        durationMs: lastDurationMs.value,
        error: error.value,
      })
    }
  } finally {
    loading.value = false
  }
}

function onCancelQuery() {
  cancelled = true
  loading.value = false
}

const scriptResult = shallowRef<ScriptResult | null>(null)

// Wails v3 rejects the picker promise with "cancelled by user" when the
// dialog is dismissed, instead of resolving with an empty path.
function isDialogCancel(e: unknown): boolean {
  return String(e).toLowerCase().includes('cancel')
}

// Only load files up to 1MB into the editor; larger ones run without display.
const sqlFileEditorLimit = 1 << 20

async function onOpenScriptFile() {
  if (!(await confirmDiscardEdits())) return
  let text = ''
  try {
    // Web mode: read the script content in the browser, no Go-side file IO.
    if (await isWebServerMode()) {
      const [file] = await pickBrowserFiles({ accept: '.sql' })
      if (!file) return
      text = await readBrowserFileAsText(file)
    } else {
      const path = await OpenFileDialogFiltered(t('db.runSqlFile'), 'SQL File', '*.sql')
      if (!path) return
      const b64 = await ReadFileBase64(path)
      text = decodeBase64(b64)
    }
  } catch (e) {
    if (!isDialogCancel(e)) error.value = (e as any)?.message || String(e)
    return
  }
  try {
    error.value = ''
    queryResult.value = null
    execResult.value = null
    scriptResult.value = null
    if (text.length <= sqlFileEditorLimit) sql.value = text
    loading.value = true
    cancelled = false
    const result = await ExecuteSQLScript(props.sessionId, props.dbName || '', text)
    if (!cancelled) {
      scriptResult.value = result
      if (result?.failedLine) emit('cellUpdated')
    }
  } catch (e: any) {
    if (!cancelled) error.value = e?.message || String(e)
  } finally {
    loading.value = false
  }
}

function decodeBase64(b64: string): string {
  try {
    const bin = atob(b64)
    const bytes = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
    return new TextDecoder('utf-8').decode(bytes)
  } catch {
    return ''
  }
}

async function onPageChange(p: number) {
  if (!(await confirmDiscardEdits())) return
  page.value = Math.max(0, p - 1)
  await loadBrowseSql(page.value * pageSize.value)
  await executeBrowse()
}

async function onPageSizeChange(size: number) {
  if (!(await confirmDiscardEdits())) return
  pageSize.value = size
  page.value = 0
  await loadBrowseSql(0)
  await executeBrowse()
}

const resultGridRef = ref<InstanceType<typeof DBResultGrid> | null>(null)

/** Number of unsaved inline cell edits staged in the result grid. */
const pendingCount = ref(0)
const savingRows = ref(false)
const editingCell = ref(false)

function onEditingChange(editing: boolean) {
  editingCell.value = editing
  emit('pending-change', editing || pendingCount.value > 0)
}

async function confirmDiscardEdits(): Promise<boolean> {
  if (savingRows.value || importingCsv.value) return false
  resultGridRef.value?.clearEdit()
  if (!pendingCount.value) return true
  try {
    await ElMessageBox.confirm(t('db.discardEditsConfirm'), t('db.unsavedChanges'), {
      confirmButtonText: t('db.discardEdits'),
      cancelButtonText: t('common.cancel'),
      type: 'warning',
    })
    resultGridRef.value?.revertAll()
    return true
  } catch {
    return false
  }
}

function onPendingChange(count: number) {
  pendingCount.value = count
  emit('pending-change', editingCell.value || count > 0)
}

/** Persist every staged cell edit via UPDATE ... WHERE original primary keys. */
async function onSaveEdits() {
  resultGridRef.value?.clearEdit()
  const edits = resultGridRef.value?.getPendingEdits() || []
  if (!edits.length || savingRows.value) return
  savingRows.value = true
  emit('operation-busy', true)
  try {
    await DBUpdateRowsAtomic(props.sessionId, props.dbName || '', props.tableName || '', edits.map(ed => ({ set: ed.set, where: ed.where })))
    for (const ed of edits) resultGridRef.value?.markCommittedRow(ed.row)
    error.value = ''
    emit('cellUpdated')
  } catch (e: any) {
    const m = e?.message || String(e)
    // Shown inline in the error area already — no extra toast on top.
    error.value = `${t('db.batchRolledBack')}: ${m}`
  } finally {
    savingRows.value = false
    emit('operation-busy', false)
  }
}

function onUndoEdits() {
  resultGridRef.value?.revertAll()
}

function rowIndexOf(row: Record<string, any>): number {
  const rows = queryResult.value?.rows
  if (!rows?.length) return -1
  const direct = rows.indexOf(row)
  if (direct >= 0) return direct
  const pks = resolvedPrimaryKeys.value
  if (pks.length > 0) {
    const byPk = rows.findIndex(r => pks.every(pk => r?.[pk] === row?.[pk]))
    if (byPk >= 0) return byPk
  }
  const cols = queryResult.value?.columns?.map(c => c.name) || Object.keys(row)
  return rows.findIndex(r => cols.every(c => r?.[c] === row?.[c]))
}

async function startEditRowByRow(row: Record<string, any>) {
  if (!(await confirmDiscardEdits())) return
  const idx = rowIndexOf(row)
  if (idx < 0) {
    error.value = t('db.noPrimaryKey')
    return
  }
  startEditRow(idx)
}

async function onDeleteRowByRow(row: Record<string, any>) {
  const idx = rowIndexOf(row)
  if (idx < 0) {
    error.value = t('db.noPrimaryKey')
    return
  }
  await onDeleteRow(idx)
}

/** 右键「删除选中行」：批量删除选区覆盖的行。二次确认提示行数，逐行
 *  按主键删除，全部成功后一次性从结果集中移除。 */
async function onDeleteRows(rows: Record<string, any>[]) {
  const pks = resolvedPrimaryKeys.value
  if (!rows.length) return
  if (!props.tableName || !pks.length) {
    error.value = t('db.noPrimaryKey')
    return
  }
  try {
    await ElMessageBox.confirm(t('db.deleteRowsConfirm', { count: rows.length }), t('common.confirm'), {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
      type: 'warning',
    })
  } catch {
    return
  }
  if (!(await confirmDiscardEdits())) return

  const allRows = queryResult.value!.rows
  const targets: number[] = []
  for (const row of rows) {
    const idx = rowIndexOf(row)
    if (idx >= 0) targets.push(idx)
  }
  const failed = new Set<number>()
  for (const idx of targets) {
    const row = allRows[idx]
    const where: Record<string, any> = {}
    for (const pk of pks) {
      where[pk] = row[pk] ?? null
    }
    try {
      await DBDeleteRow(props.sessionId, props.dbName || '', props.tableName, where)
    } catch (e: any) {
      failed.add(idx)
      error.value = e?.toString?.() || 'Failed to delete row'
    }
  }
  if (targets.length) {
    const deleted = new Set(targets.filter(i => !failed.has(i)))
    queryResult.value = {
      ...queryResult.value!,
      rows: allRows.filter((_, i) => !deleted.has(i))
    }
    emit('cellUpdated')
  }
  if (!failed.size) error.value = ''
}

// ?? Resize splitter ??

const rootRef = ref<HTMLElement | null>(null)
// Collapsed shows only the toolbar so the result grid gets the height; on
// narrow screens (phone or small window) start collapsed. All platforms
// get the toggle button.
const editorCollapsed = ref(isNarrowScreen.value)
const topHeight = ref(isNarrowScreen.value ? 90 : 130)
let resizeStartY = 0
let resizeStartHeight = 0

function onResizeStart(e: MouseEvent) {
  // Block the mousedown default action so the drag cannot promote into a text
  // selection / native drag (see AISidebar.onResizeStart for the full story).
  e.preventDefault()
  resizeStartY = e.clientY
  resizeStartHeight = topHeight.value
  document.addEventListener('mousemove', onResizeMove)
  document.addEventListener('mouseup', onResizeEnd)
}

function onResizeMove(e: MouseEvent) {
  const dy = e.clientY - resizeStartY
  const el = rootRef.value
  const maxTop = el ? el.clientHeight - 100 : 600
  topHeight.value = Math.max(60, Math.min(maxTop, resizeStartHeight + dy))
}

function onResizeEnd() {
  document.removeEventListener('mousemove', onResizeMove)
  document.removeEventListener('mouseup', onResizeEnd)
}

async function onDeleteRow(rowIndex: number) {
  const pks = resolvedPrimaryKeys.value
  if (rowIndex < 0 || !props.tableName || !pks.length) return

  try {
    await ElMessageBox.confirm(t('db.deleteRowConfirm'), t('common.confirm'), {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
      type: 'warning',
    })
  } catch {
    return
  }

  if (!(await confirmDiscardEdits())) return

  const row = queryResult.value!.rows[rowIndex]
  const where: Record<string, any> = {}
  for (const pk of pks) {
    where[pk] = row[pk] ?? null
  }

  try {
    await DBDeleteRow(props.sessionId, props.dbName || '', props.tableName, where)
    queryResult.value = {
      ...queryResult.value!,
      rows: queryResult.value!.rows.filter((_, i) => i !== rowIndex)
    }
    error.value = ''
    emit('cellUpdated')
  } catch (e: any) {
    error.value = e?.message || String(e)
  }
}

const insertingRow = ref(false)
const insertValues = ref<Record<string, string>>({})
const insertNulls = ref<Record<string, boolean>>({})
const insertAutoIncrement = ref<Record<string, boolean>>({})
const insertExpression = ref<Record<string, boolean>>({})
const insertColumns = ref<string[]>([])

async function startInsertRow() {
  if (!(await confirmDiscardEdits())) return false
  let cols: ColumnInfo[]
  try {
    const schema = await GetTableSchema(props.sessionId, props.dbName || '', props.tableName || '')
    cols = schema.columns
  } catch {
    cols = queryResult.value!.columns.map(c => ({ name: c.name, type: c.type, nullable: true, defaultVal: '', defaultType: 'none', isPrimary: false, collation: '', comment: '', onUpdate: false }))
  }
  insertColumns.value = cols.map(c => c.name)
  insertNulls.value = {}
  insertAutoIncrement.value = {}
  insertExpression.value = {}
  insertValues.value = {}
  for (const col of cols) {
    if (col.defaultType === 'auto') {
      insertAutoIncrement.value[col.name] = true
      insertNulls.value[col.name] = false
      insertValues.value[col.name] = ''
    } else {
      const isNullDefault = col.defaultType === 'null' || (col.nullable && col.defaultType === 'none')
      insertNulls.value[col.name] = isNullDefault
      const rawDefault = col.defaultType === 'value' ? (col.defaultVal ?? '') : ''
      insertValues.value[col.name] = rawDefault === "''" ? '' : defaultInputValue(rawDefault)
      insertExpression.value[col.name] = rawDefault !== '' && isExpressionDefault(rawDefault)
    }
  }
  editingRow.value = false
  insertingRow.value = true
  return true
}

async function onInsertConfirm() {
  if (!props.tableName) return

  const includedCols = insertColumns.value.filter(c => {
    if (insertAutoIncrement.value[c]) return false
    // Server-side expression defaults (CURRENT_TIMESTAMP, SYSDATE, getdate()…)
    // cannot be sent as bound values — omit them untouched so the server
    // default applies; include only when the user typed a value or set NULL.
    if (insertExpression.value[c]) {
      return (insertValues.value[c] ?? '') !== '' || insertNulls.value[c]
    }
    return true
  })
  const values: Record<string, any> = {}
  for (const col of includedCols) {
    values[col] = insertNulls.value[col] ? null : (insertValues.value[col] ?? '')
  }

  try {
    await DBInsertRow(props.sessionId, props.dbName || '', props.tableName, values)
    error.value = ''
    insertingRow.value = false
    emit('cellUpdated')
    await onExecute()
  } catch (e: any) {
    error.value = e?.message || String(e)
  }
}

function onInsertCancel() {
  insertingRow.value = false
}

function getColumnType(colName: string): string {
  return props.tableColumns?.find(c => c.name === colName)?.type ?? ''
}

function isColumnPrimary(colName: string): boolean {
  return props.tableColumns?.find(c => c.name === colName)?.isPrimary ?? false
}

function isColumnAuto(colName: string): boolean {
  if (props.tableColumns) {
    const col = props.tableColumns.find(c => c.name === colName)
    if (col) return col.defaultType === 'auto'
  }
  return insertAutoIncrement.value[colName] === true
}

function getColumnNullable(colName: string): boolean {
  return props.tableColumns?.find(c => c.name === colName)?.nullable ?? true
}

function getColumnPlaceholder(colName: string): string {
  const val = props.tableColumns?.find(c => c.name === colName)?.defaultVal ?? ''
  return val === "''" ? '' : val
}

// Providers report defaults in raw dictionary form. A quoted literal (plus an
// optional PG ::cast suffix, e.g. 'pending'::character varying) unwraps to the
// plain value; expression defaults (CURRENT_TIMESTAMP, SYSDATE, getdate()…)
// cannot be bound as text and are handled via insertExpression instead.
function defaultInputValue(def: string): string {
  const m = /^'(.*)'\s*(::[A-Za-z0-9_ ()]+)?$/.exec(def.trim())
  if (m) return m[1]
  return def.trim()
}

function isExpressionDefault(def: string): boolean {
  const d = def.trim()
  if (!d) return false
  if (/^[A-Za-z_][A-Za-z0-9_]*\(.*\)$/.test(d)) return true // function call
  return /^(CURRENT_(DATE|TIME|TIMESTAMP)|SYSDATE|SYSTIMESTAMP|UTC_TIMESTAMP|SQLSRV_)/i.test(d)
}

const editingRow = ref(false)
const editingRowIndex = ref(-1)
const editRowValues = ref<Record<string, string>>({})
const editNulls = ref<Record<string, boolean>>({})
const editRowColumns = ref<string[]>([])

function startEditRow(rowIndex: number) {
  if (rowIndex < 0 || !queryResult.value) return
  editingRowIndex.value = rowIndex
  const row = queryResult.value.rows[rowIndex]
  if (!row) return
  editRowColumns.value = queryResult.value.columns.map(c => c.name)
  editRowValues.value = {}
  editNulls.value = {}
  for (const col of editRowColumns.value) {
    if (row[col] === null) {
      editRowValues.value[col] = ''
      editNulls.value[col] = true
    } else {
      editRowValues.value[col] = String(row[col] ?? '')
      editNulls.value[col] = false
    }
  }
  insertingRow.value = false
  editingRow.value = true
}

async function onEditRowConfirm() {
  if (!props.tableName) return
  const pks = resolvedPrimaryKeys.value
  if (!pks.length) {
    error.value = t('db.noPrimaryKey')
    return
  }
  if (editingRowIndex.value < 0) return

  const row = queryResult.value!.rows[editingRowIndex.value]
  const set: Record<string, any> = {}
  for (const col of editRowColumns.value) {
    if (editNulls.value[col]) {
      if (row[col] !== null) set[col] = null
    } else {
      const newVal = editRowValues.value[col] ?? ''
      const oldVal = String(row[col] ?? '')
      if (newVal !== oldVal) set[col] = newVal
    }
  }
  if (Object.keys(set).length === 0) {
    editingRow.value = false
    return
  }

  const where: Record<string, any> = {}
  for (const pk of pks) {
    where[pk] = row[pk] ?? null
  }

  try {
    await DBUpdateRow(props.sessionId, props.dbName || '', props.tableName, set, where)
    const idx = editingRowIndex.value
    const updatedRow = { ...queryResult.value!.rows[idx] }
    for (const col of editRowColumns.value) {
      updatedRow[col] = editNulls.value[col] ? null : editRowValues.value[col]
    }
    queryResult.value = {
      ...queryResult.value!,
      rows: queryResult.value!.rows.map((r, i) => i === idx ? updatedRow : r)
    }
    error.value = ''
    editingRow.value = false
    emit('cellUpdated')
  } catch (e: any) {
    error.value = e?.message || String(e)
  }
}

function onEditRowCancel() {
  editingRow.value = false
}
</script>

<style scoped>
.db-query-editor {
  height: 100%;
  width: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  position: relative;
}
.loading-overlay {
  position: absolute;
  inset: 0;
  background: var(--scrim);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 10;
}
.loading-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.75rem;
}
.spinner {
  width: 1.75rem;
  height: 1.75rem;
  border: 0.1875rem solid var(--border-subtle);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to { transform: rotate(360deg); }
}
.loading-text {
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  color: var(--text-primary);
}
.editor-top {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  padding: 0.5rem 0.5rem 0;
  min-height: 0;
  min-width: 0;
  width: 100%;
  overflow: hidden;
}
.editor-toolbar {
  display: flex;
  gap: 0.375rem;
  margin-bottom: 0.375rem;
  align-items: center;
  flex-shrink: 0;
}
.sql-editor-wrap {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  min-width: 0;
  width: 100%;
  align-self: stretch;
  overflow: hidden;
}
.nl-input {
  flex: 1;
  min-width: 0;
  padding: 0.25rem 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-base);
  color: var(--text-primary);
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  outline: none;
}
.nl-input:focus { border-color: var(--accent); }
.nl-input::placeholder { color: var(--text-muted); }
.ai-pulse { animation: fade-pulse 1.2s ease-in-out infinite; }
@keyframes fade-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.3; }
}
.history-panel {
  max-height: 8.75rem;
  overflow: auto;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-base);
  margin-bottom: 0.375rem;
  flex-shrink: 0;
}
.history-empty {
  padding: 0.5rem 0.625rem;
  font-size: 0.75rem;
  color: var(--text-muted);
}
.history-item {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  width: 100%;
  text-align: left;
  padding: 0.375rem 0.625rem;
  border: none;
  border-bottom: 1px solid var(--border-subtle);
  background: transparent;
  color: var(--text-primary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
}
.history-item:hover { background: var(--bg-hover); }
.history-sql {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history-meta {
  font-family: var(--font-ui);
  font-size: 0.6875rem;
  color: var(--text-muted);
}
.history-err { color: var(--error); }
.editor-resizer {
  /* Hover accent floats over the editor's bottom edge (negative margin)
     so it takes no layout height when idle - matches the tree resizers. */
  height: 0.25rem;
  margin-top: -0.25rem;
  position: relative;
  z-index: 1;
  cursor: row-resize;
  background: transparent;
  flex-shrink: 0;
}
.editor-bottom {
  flex: 1;
  padding: 0 0.5rem 0.5rem;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.error-msg {
  color: var(--error);
  padding: 0.5rem;
  background: var(--error-subtle);
  border-radius: var(--radius-sm);
  margin-bottom: 0.5rem;
  user-select: text;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  flex-shrink: 0;
  /* Long provider errors must not push the result grid off screen. */
  max-height: 5.5rem;
  display: flex;
  align-items: flex-start;
  gap: 0.375rem;
}

.error-msg-text {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
}

.error-msg-close {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.25rem;
  height: 1.25rem;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--error);
  cursor: pointer;
  border-radius: var(--radius-sm);
}

.error-msg-close:hover {
  background: var(--error-subtle);
  filter: brightness(1.2);
}
.result-info {
  padding: 0.25rem 0;
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  color: var(--text-secondary);
  flex-shrink: 0;
}
.script-result {
  padding: 0.375rem 0.5rem;
  margin-bottom: 0.5rem;
  border-radius: var(--radius-sm);
  background: var(--bg-elevated);
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  color: var(--text-secondary);
  flex-shrink: 0;
}
.script-result.has-error {
  background: var(--error-subtle);
  color: var(--error);
}
.script-ok { color: var(--text-primary); }
.script-affected { margin-left: 0.75rem; }
.script-error-head { font-weight: 600; }
.script-error-detail { margin-top: 0.25rem; font-family: var(--font-mono); font-size: 0.75rem; word-break: break-word; }
.script-error-sql {
  margin: 0.25rem 0 0;
  padding: 0.375rem;
  background: var(--bg-base);
  border-radius: var(--radius-sm);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--text-primary);
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 10rem;
  overflow: auto;
}
.result-duration { color: var(--text-muted); }
.result-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  padding: 0.25rem 0;
  flex-shrink: 0;
}
.result-filter {
  width: 12.5rem;
  padding: 0.1875rem 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-base);
  color: var(--text-primary);
  font-size: 0.75rem;
  outline: none;
}
.result-filter:focus { border-color: var(--accent); }
.result-toolbar-right {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 0.375rem;
  margin-left: auto;
  min-width: 0;
}
.result-toolbar-right .danger { color: var(--error); }
.browse-controls {
  max-height: 15rem;
  overflow: auto;
  flex-shrink: 0;
  padding: 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-elevated);
}
.browse-rule-title { font-size: 0.75rem; font-weight: 600; margin: 0.375rem 0; }
.browse-rule { display: flex; gap: 0.375rem; align-items: center; margin-bottom: 0.375rem; }
.browse-select, .browse-value {
  min-width: 0;
  padding: 0.25rem 0.375rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-base);
  color: var(--text-primary);
  font-size: 0.75rem;
}
.browse-select { flex: 0 1 10rem; }
.browse-value { flex: 1; }
span.browse-value { border: 0; background: none; }
.browse-actions { display: flex; flex-wrap: wrap; gap: 0.375rem; }
/* Clear button sits right next to the apply button, pushed away from add-sort. */
.browse-actions .btn-default { margin-left: auto; }
.csv-path, .csv-hint { font-size: 0.75rem; color: var(--text-secondary); overflow-wrap: anywhere; }
.csv-error { color: var(--error); font-size: 0.75rem; overflow-wrap: anywhere; }
.csv-mapping { max-height: 18rem; overflow: auto; border: 1px solid var(--border-subtle); border-radius: var(--radius-sm); }
.csv-mapping-row {
  display: grid;
  grid-template-columns: minmax(5rem, 1fr) minmax(5rem, 1fr) minmax(8rem, 1fr);
  gap: 0.5rem;
  align-items: center;
  padding: 0.375rem;
  border-bottom: 1px solid var(--border-subtle);
  font-size: 0.75rem;
}
.csv-mapping-row > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.csv-mapping-row .browse-select { width: 100%; }
.csv-sample { max-height: 12rem; overflow: auto; border: 1px solid var(--border-subtle); border-radius: var(--radius-sm); }
.csv-sample table { border-collapse: collapse; font-size: 0.75rem; min-width: 100%; }
.csv-sample th, .csv-sample td { border: 1px solid var(--border-subtle); padding: 0.25rem 0.5rem; text-align: left; white-space: nowrap; }
.csv-sample th { background: var(--bg-elevated); }
.result-grid { flex: 1; overflow: hidden; display: flex; flex-direction: column; min-height: 0; }
.result-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.25rem 0;
  flex-shrink: 0;
}
.result-count {
  font-family: var(--font-ui);
  font-size: 0.75rem;
  color: var(--text-secondary);
  white-space: nowrap;
}
.save-bar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.375rem 0;
  flex-shrink: 0;
}
.save-hint {
  color: var(--text-secondary);
  font-size: 0.75rem;
  margin-right: auto;
}
.insert-row-form {
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  padding: 0.5rem;
  margin-top: 0.25rem;
  flex-shrink: 0;
  overflow: auto;
  max-height: 40%;
}
.row-form {
  /* One shared grid so every row's column tracks resolve together: the
     max-content toggle column (NULL / auto-increment / empty spacer) gets a
     single uniform width across all rows instead of per-row sizes. */
  display: grid;
  /* Name/type shrink toward their min when the dialog narrows (small screens
     force the dialog to 100vw - 1rem); the value input keeps a usable floor
     (minmax(10rem, 1fr)) and the NULL toggle takes only its content width
     instead of a fixed 6.75rem. */
  grid-template-columns: minmax(4rem, 10rem) minmax(2.5rem, 5.625rem) minmax(10rem, 1fr) max-content;
  gap: 0 0.625rem;
  max-height: 60vh;
  /* Both axes: below ~440px viewports the track mins stop shrinking, so let
     the form scroll horizontally instead of clipping. */
  overflow: auto;
}
.row-form-row {
  /* Each row spans the shared tracks via subgrid, so cells stay aligned and
     rows without a toggle still reserve the same column width. */
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: subgrid;
  align-items: center;
  padding: 0.3125rem 0;
  border-bottom: 1px solid var(--border-subtle);
}
.row-form-row:last-child { border-bottom: none; }
.field-name {
  font-family: var(--font-ui);
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.field-type {
  font-family: var(--font-ui);
  font-size: 0.625rem;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.field-toggle {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.25rem;
  font-size: 0.625rem;
  color: var(--text-muted);
  white-space: nowrap;
}
.field-toggle input { margin: 0; }
.field-input {
  width: 100%;
  box-sizing: border-box;
  padding: 0.25rem 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  background: var(--bg-base);
  color: var(--text-primary);
}
.field-input:disabled {
  background: var(--bg-elevated);
  color: var(--text-muted);
  cursor: not-allowed;
}
</style>
