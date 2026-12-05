<template>
  <div class="db-tab-content">
    <div class="db-main" :class="{ 'm-tree-host': isNarrowScreen }">
      <div v-if="isNarrowScreen && treeOpen" class="m-tree-overlay" @click="treeOpen = false" />
      <div
        v-show="isNarrowScreen || treeOpen"
        class="db-left"
        :class="{ 'm-tree': isNarrowScreen, 'm-tree-open': isNarrowScreen && treeOpen }"
        :style="isNarrowScreen ? {} : { width: leftWidth + 'px' }"
      >
        <DBTreePanel
          ref="treeRef"
          :session-id="sessionId"
          :default-db-name="defaultDbName"
          :db-type="dbType"
          :active-db="activeDb"
          :active-table="activeTable"
          @select-table="onSelectTable"
          @open-database="onOpenDatabase"
          @view-structure="onViewStructure"
          @new-query="onNewQuery"
          @object-removed="onObjectRemoved"
        />
      </div>
      <div v-if="!isNarrowScreen && treeOpen" class="db-resizer" @mousedown="onResizeStart" />
      <div class="db-right">
        <div v-if="docs.length === 0" class="db-placeholder">
          <button
            class="btn btn-ghost btn-icon btn-sm m-tree-toggle"
            :title="treeOpen ? t('common.collapse') : t('common.expand')"
            @click="treeOpen = !treeOpen"
          >
            <PanelLeft style="width: 0.875rem; height: 0.875rem" />
          </button>
          <span>{{ t('db.selectTableHint') }}</span>
        </div>
        <template v-else>
          <div class="doc-tabs">
            <button
              class="btn btn-ghost btn-icon btn-sm m-tree-toggle"
              :title="treeOpen ? t('common.collapse') : t('common.expand')"
              @click="treeOpen = !treeOpen"
            >
              <PanelLeft style="width: 0.875rem; height: 0.875rem" />
            </button>
            <div ref="docTabsScrollRef" class="doc-tabs-scroll" @wheel="onTabsWheel">
              <template v-for="(doc, index) in docs" :key="doc.id">
                <div
                  v-if="dragOverIndex === index && dragInsertAfter"
                  class="doc-tab-indicator"
                />
                <button
                  class="doc-tab"
                  :class="{ active: doc.id === activeDocId }"
                  :data-doc-id="doc.id"
                  draggable="true"
                  @click="activateDoc(doc.id)"
                  @auxclick.middle.prevent="closeDoc(doc.id)"
                  @contextmenu.prevent="onDocTabContextMenu($event, doc.id)"
                  @dragstart="onDocDragStart($event, doc.id)"
                  @dragover.prevent="onDocDragOver($event, index)"
                  @dragend="clearDragState"
                  @drop.prevent="onDocDrop($event, index)"
                >
                  <Table v-if="doc.kind === 'table' && !doc.isView" style="width: 0.75rem; height: 0.75rem" class="doc-tab-icon" />
                  <Eye v-else-if="doc.kind === 'table'" style="width: 0.75rem; height: 0.75rem" class="doc-tab-icon" />
                  <Database v-else-if="doc.kind === 'db-objects'" style="width: 0.75rem; height: 0.75rem" class="doc-tab-icon" />
                  <Code2 v-else style="width: 0.75rem; height: 0.75rem" class="doc-tab-icon" />
                  <span class="doc-tab-title" :title="docTitle(doc)">{{ docTitle(doc) }}</span>
                  <span class="doc-tab-close" @click.stop="closeDoc(doc.id)">×</span>
                </button>
              </template>
              <div v-if="dragOverIndex === docs.length - 1 && dragInsertAfter" class="doc-tab-indicator" />
            </div>
            <button
              v-if="docTabsShowMore"
              class="doc-tab-more"
              :title="t('tab.more')"
              @click.stop="docMoreMenuRef?.toggle($event.currentTarget as HTMLElement)"
            >
              <MoreHorizontal style="width: 0.875rem; height: 0.875rem" />
            </button>
            <Menu ref="docMoreMenuRef" v-model:visible="docMoreMenuVisible" align="end">
              <MenuItem
                v-for="d in docs"
                :key="d.id"
                :class="{ active: d.id === activeDocId }"
                @click="onDocMoreSelect(d.id)"
              >{{ docTitle(d) }}</MenuItem>
            </Menu>
            <button class="doc-tab-new" :title="t('db.newQuery')" @click="onNewQuery()">+</button>
          </div>

          <Menu ref="ctxMenuRef" v-model:visible="ctxMenuVisible" v-slot="{ current }">
            <template v-if="typeof current === 'string'">
              <MenuItem @click="onCtxClose(current)">{{ t('tab.close') }}</MenuItem>
              <MenuItem :class="{ disabled: !canCloseOthersOf() }" @click="onCtxCloseOthers(current)">{{ t('tab.closeOther') }}</MenuItem>
              <MenuItem :class="{ disabled: !canCloseLeftOf(current) }" @click="onCtxCloseLeft(current)">{{ t('tab.closeLeft') }}</MenuItem>
              <MenuItem :class="{ disabled: !canCloseRightOf(current) }" @click="onCtxCloseRight(current)">{{ t('tab.closeRight') }}</MenuItem>
              <MenuDivider />
              <MenuItem @click="onCtxCloseAll">{{ t('tab.closeAll') }}</MenuItem>
            </template>
          </Menu>

          <div
            v-for="doc in docs"
            v-show="doc.id === activeDocId"
            :key="doc.id"
            class="doc-pane"
          >
            <!-- Table document: data | structure -->
            <template v-if="doc.kind === 'table'">
              <div class="db-subtabs">
                <button
                  class="db-tab"
                  :class="{ active: doc.subTab === 'data' }"
                  @click="doc.subTab = 'data'"
                >
                  {{ t('db.dataQuery') }}
                </button>
                <button
                  v-if="!doc.isView"
                  class="db-tab"
                  :class="{ active: doc.subTab === 'structure' }"
                  @click="openStructureSub(doc)"
                >
                  {{ t('db.tableStructure') }}
                </button>
              </div>
              <div class="db-right-top-content">
                <DBQueryEditor
                  v-show="doc.subTab === 'data'"
                  :session-id="sessionId"
                  :table-name="doc.tableName"
                  :db-name="doc.dbName"
                  :db-type="dbType"
                  :primary-keys="doc.primaryKeys"
                  :table-columns="doc.tableColumns"
                  :is-view="doc.isView"
                  @pending-change="(pending) => onDocPendingChange(doc.id, pending)"
                  @operation-busy="(busy) => onDocBusyChange(doc.id, busy)"
                />
                <DBTableStructure
                  v-show="doc.subTab === 'structure' && !doc.isView"
                  :session-id="sessionId"
                  :db-name="doc.dbName"
                  :table-name="doc.tableName"
                  :load-trigger="doc.structureLoadTrigger"
                  @schema-loaded="(pks) => onSchemaLoaded(doc, pks)"
                />
              </div>
            </template>

            <!-- Database query -->
            <template v-else-if="doc.kind === 'db-query'">
              <div class="db-subtabs db-subtabs-actions">
                <span class="db-subtabs-label">{{ doc.dbName || t('db.newQuery') }}</span>
                <div class="db-subtabs-right">
                  <button
                    v-if="doc.dbName"
                    class="btn btn-ghost btn-sm"
                    @click="onOpenDatabase(doc.dbName, 'objects')"
                  >
                    {{ t('db.tableList') }}
                  </button>
                  <button
                    v-if="doc.dbName"
                    class="btn btn-ghost btn-sm"
                    @click="treeRef?.refreshDb(doc.dbName)"
                  >
                    {{ t('db.refreshTables') }}
                  </button>
                </div>
              </div>
              <div class="db-right-top-content">
                <DBQueryEditor
                  :session-id="sessionId"
                  :db-name="doc.dbName"
                  :db-type="dbType"
                  :auto-run="false"
                />
              </div>
            </template>

            <!-- Database objects -->
            <template v-else-if="doc.kind === 'db-objects'">
              <div class="db-subtabs db-subtabs-actions">
                <span class="db-subtabs-label">{{ doc.dbName }} · {{ t('db.tableList') }}</span>
                <div class="db-subtabs-right">
                  <button class="btn btn-ghost btn-sm" @click="onOpenDatabase(doc.dbName, 'query')">
                    {{ t('db.dataQuery') }}
                  </button>
                </div>
              </div>
              <div class="db-right-top-content">
                <DBObjectList
                  :session-id="sessionId"
                  :db-name="doc.dbName"
                  :db-type="dbType"
                  @open="onSelectTable"
                  @changed="onObjectsChanged"
                  @object-removed="onObjectRemoved"
                />
              </div>
            </template>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { Table, Eye, Code2, Database, MoreHorizontal, PanelLeft } from '@lucide/vue'
import { isNarrowScreen } from '../utils/platform'
import { ElMessageBox } from 'element-plus'
import { useI18n } from '../i18n'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuDivider from './MenuDivider.vue'
import DBTreePanel from './DBTreePanel.vue'
import DBTableStructure from './DBTableStructure.vue'
import DBQueryEditor from './DBQueryEditor.vue'
import DBObjectList from './DBObjectList.vue'
import { GetTableSchema, LogMessage } from '../../bindings/github.com/ys-ll/uniterm/app'
import type { ColumnInfo, SchemaResult } from '../types/database'

defineOptions({ name: 'DBTabContent' })

const { t } = useI18n()

const props = defineProps<{
  sessionId: string
  hostName?: string
  defaultDbName?: string
  dbType?: string
}>()

type DocKind = 'table' | 'db-query' | 'db-objects'

interface DocTab {
  id: string
  kind: DocKind
  dbName: string
  tableName: string
  isView: boolean
  subTab: 'data' | 'structure'
  primaryKeys: string[]
  tableColumns: ColumnInfo[]
  structureLoadTrigger: number
}

const docs = ref<DocTab[]>([])
const activeDocId = ref('')
const dirtyDocs = ref(new Set<string>())
const busyDocs = ref(new Set<string>())

function onDocBusyChange(id: string, busy: boolean) {
  const next = new Set(busyDocs.value)
  if (busy) next.add(id)
  else next.delete(id)
  busyDocs.value = next
}

function onDocPendingChange(id: string, pending: boolean) {
  const next = new Set(dirtyDocs.value)
  if (pending) next.add(id)
  else next.delete(id)
  dirtyDocs.value = next
}

async function confirmCloseDocs(ids: string[]): Promise<boolean> {
  if (ids.some(id => busyDocs.value.has(id))) {
    await ElMessageBox.alert(t('db.operationInProgress'), t('db.loading'))
    return false
  }
  if (!ids.some(id => dirtyDocs.value.has(id))) return true
  try {
    await ElMessageBox.confirm(t('db.discardEditsConfirm'), t('db.unsavedChanges'), {
      confirmButtonText: t('db.discardEdits'),
      cancelButtonText: t('common.cancel'),
      type: 'warning',
    })
    const next = new Set(dirtyDocs.value)
    ids.forEach(id => next.delete(id))
    dirtyDocs.value = next
    return true
  } catch {
    return false
  }
}
const treeRef = ref<InstanceType<typeof DBTreePanel> | null>(null)
let docSeq = 0

const activeDoc = computed(() => docs.value.find(d => d.id === activeDocId.value) || null)
const activeDb = computed(() => activeDoc.value?.dbName || '')
const activeTable = computed(() => (activeDoc.value?.kind === 'table' ? activeDoc.value.tableName : '') || '')

const leftWidth = ref(220)
let resizeStartX = 0
let resizeStartWidth = 0

// Narrow screens turn the tree into an overlay drawer (closed by default);
// wide screens keep it inline and the toggle collapses it. Close the drawer
// once the user picks something so the content gets the full width back.
const treeOpen = ref(!isNarrowScreen.value)
function closeTree() {
  if (isNarrowScreen.value) treeOpen.value = false
}

function nextId(prefix: string) {
  docSeq += 1
  return `${prefix}-${docSeq}`
}

function docTitle(doc: DocTab): string {
  if (doc.kind === 'table') return doc.tableName
  if (doc.kind === 'db-objects') return `${doc.dbName} · ${t('db.tableList')}`
  if (doc.dbName) return `${doc.dbName} · ${t('db.dataQuery')}`
  return t('db.newQuery')
}

function activateDoc(id: string) {
  activeDocId.value = id
}

async function closeDoc(id: string) {
  const idx = docs.value.findIndex(d => d.id === id)
  if (idx < 0) return
  if (!(await confirmCloseDocs([id]))) return
  removeDoc(id)
}

function removeDoc(id: string) {
  const idx = docs.value.findIndex(d => d.id === id)
  if (idx < 0) return
  onDocPendingChange(id, false)
  onDocBusyChange(id, false)
  docs.value.splice(idx, 1)
  if (activeDocId.value === id) {
    const next = docs.value[Math.min(idx, docs.value.length - 1)]
    activeDocId.value = next?.id || ''
  }
}

const ctxMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const ctxMenuVisible = ref(false)

function ctxIndexFor(id: string) {
  return docs.value.findIndex(d => d.id === id)
}
function canCloseOthersOf() {
  return docs.value.length > 1
}
function canCloseLeftOf(id: string) {
  return ctxIndexFor(id) > 0
}
function canCloseRightOf(id: string) {
  const idx = ctxIndexFor(id)
  return idx >= 0 && idx < docs.value.length - 1
}

function onDocTabContextMenu(e: MouseEvent, id: string) {
  e.stopPropagation()
  const doc = docs.value.find(d => d.id === id)
  if (doc?.kind === 'table') {
    doc.subTab = 'data'
  }
  activateDoc(id)
  ctxMenuRef.value?.openAt(e.clientX, e.clientY, id)
}

function onCtxClose(id: string) {
  closeDoc(id)
  ctxMenuVisible.value = false
}

async function onCtxCloseOthers(id: string) {
  if (docs.value.length > 1) {
    if (!(await confirmCloseDocs(docs.value.filter(d => d.id !== id).map(d => d.id)))) return
    docs.value = docs.value.filter(d => d.id === id)
    activeDocId.value = id
  }
  ctxMenuVisible.value = false
}

async function onCtxCloseLeft(id: string) {
  const idx = ctxIndexFor(id)
  if (idx > 0) {
    if (!(await confirmCloseDocs(docs.value.slice(0, idx).map(d => d.id)))) return
    const keepId = activeDocId.value
    docs.value = docs.value.filter((_, i) => i >= idx)
    if (!docs.value.find(d => d.id === keepId)) {
      activeDocId.value = docs.value[0]?.id || ''
    }
  }
  ctxMenuVisible.value = false
}

async function onCtxCloseRight(id: string) {
  const idx = ctxIndexFor(id)
  if (idx >= 0 && idx < docs.value.length - 1) {
    if (!(await confirmCloseDocs(docs.value.slice(idx + 1).map(d => d.id)))) return
    const keepId = activeDocId.value
    docs.value = docs.value.filter((_, i) => i <= idx)
    if (!docs.value.find(d => d.id === keepId)) {
      activeDocId.value = docs.value[docs.value.length - 1]?.id || ''
    }
  }
  ctxMenuVisible.value = false
}

async function onCtxCloseAll() {
  if (!(await confirmCloseDocs(docs.value.map(d => d.id)))) return
  docs.value = []
  activeDocId.value = ''
  ctxMenuVisible.value = false
}

// ── Tab drag reorder (mirrors TabsList's insert-indicator pattern) ──

const dragId = ref('')
const dragOverIndex = ref(-1)
const dragInsertAfter = ref(false)

function onDocDragStart(e: DragEvent, id: string) {
  dragId.value = id
  e.dataTransfer?.setData('application/db-tab-id', id)
  e.dataTransfer!.effectAllowed = 'move'
}

function onDocDragOver(e: DragEvent, index: number) {
  if (!e.dataTransfer?.types.includes('application/db-tab-id')) return
  const el = e.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  dragOverIndex.value = index
  dragInsertAfter.value = e.clientX >= rect.left + rect.width / 2
  e.dataTransfer.dropEffect = 'move'
}

function onDocDrop(_e: DragEvent, index: number) {
  const from = docs.value.findIndex(d => d.id === dragId.value)
  const insertAfter = dragInsertAfter.value
  clearDragState()
  if (from < 0) return
  // Drop on the left half of a tab means "insert before it", i.e. target index.
  let to = insertAfter ? index + 1 : index
  // Moving right compacts the source slot out of the range first.
  if (from < to) to -= 1
  if (to === from) return
  const [moved] = docs.value.splice(from, 1)
  docs.value.splice(to, 0, moved)
}

function clearDragState() {
  dragId.value = ''
  dragOverIndex.value = -1
  dragInsertAfter.value = false
}

// ── Tab bar overflow: wheel scroll + "more" dropdown ──

const docTabsScrollRef = ref<HTMLElement | null>(null)
const docTabsShowMore = ref(false)
const docMoreMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const docMoreMenuVisible = ref(false)

function updateDocTabsOverflow() {
  const el = docTabsScrollRef.value
  if (!el) return
  docTabsShowMore.value = el.scrollWidth > el.clientWidth + 1
}

watch(() => docs.value.length, () => nextTick(updateDocTabsOverflow))
watch(activeDocId, () => nextTick(updateDocTabsOverflow))

let docTabsResize: ResizeObserver | null = null

onMounted(() => {
  docTabsResize = new ResizeObserver(updateDocTabsOverflow)
  if (docTabsScrollRef.value) docTabsResize.observe(docTabsScrollRef.value)
  nextTick(updateDocTabsOverflow)
})

onBeforeUnmount(() => {
  docTabsResize?.disconnect()
  docTabsResize = null
})

function onTabsWheel(e: WheelEvent) {
  if (docTabsScrollRef.value) docTabsScrollRef.value.scrollLeft += e.deltaY
}

function onDocMoreSelect(id: string) {
  docMoreMenuVisible.value = false
  activateDoc(id)
  scrollToDoc(id)
}

function scrollToDoc(id: string) {
  if (!docTabsScrollRef.value) return
  const el = docTabsScrollRef.value.querySelector(`[data-doc-id="${id}"]`) as HTMLElement | null
  el?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}

function findTableDoc(dbName: string, tableName: string) {
  return docs.value.find(d => d.kind === 'table' && d.dbName === dbName && d.tableName === tableName)
}

function findDbDoc(kind: 'db-query' | 'db-objects', dbName: string) {
  return docs.value.find(d => d.kind === kind && d.dbName === dbName)
}

async function loadSchema(doc: DocTab) {
  void LogMessage(`T1 loadSchema start table=${doc.tableName}`)
  try {
    const schema: SchemaResult = await GetTableSchema(props.sessionId, doc.dbName, doc.tableName)
    doc.tableColumns = schema.columns
    doc.primaryKeys = schema.columns.filter(c => c.isPrimary).map(c => c.name)
    void LogMessage(`T2 loadSchema done table=${doc.tableName} cols=${schema.columns.length}`)
  } catch { /* ignore */ }
}

async function onSelectTable(dbName: string, tableName: string, isView = false) {
  closeTree()
  const existing = findTableDoc(dbName, tableName)
  if (existing) {
    existing.subTab = 'data'
    if (!existing.primaryKeys.length) await loadSchema(existing)
    activateDoc(existing.id)
    return
  }
  const doc: DocTab = {
    id: nextId('table'),
    kind: 'table',
    dbName,
    tableName,
    isView,
    subTab: 'data',
    primaryKeys: [],
    tableColumns: [],
    structureLoadTrigger: 0,
  }
  // Load schema first so the result grid opens with canEdit already true
  await loadSchema(doc)
  // Re-check after the async gap: concurrent emits on the same table (e.g.
  // click + dblclick) may have already created a doc while we awaited the
  // schema. If so, reuse that one instead of pushing a duplicate, which would
  // otherwise mount an extra, permanent, expensive DBQueryEditor/CodeMirror
  // instance for the same table and eventually freeze the renderer.
  const dup = findTableDoc(dbName, tableName)
  if (dup) {
    if (!dup.tableColumns.length) {
      dup.tableColumns = doc.tableColumns
      dup.primaryKeys = doc.primaryKeys
    }
    activateDoc(dup.id)
    return
  }
  docs.value.push(doc)
  void LogMessage(`T3 after push docs`);
  activateDoc(doc.id)
  void LogMessage(`T4 after activateDoc`)
}

async function onViewStructure(dbName: string, tableName: string) {
  closeTree()
  const existing = findTableDoc(dbName, tableName)
  if (existing) {
    existing.isView = false
    openStructureSub(existing)
    activateDoc(existing.id)
    return
  }
  const doc: DocTab = {
    id: nextId('table'),
    kind: 'table',
    dbName,
    tableName,
    isView: false,
    subTab: 'structure',
    primaryKeys: [],
    tableColumns: [],
    structureLoadTrigger: 1,
  }
  docs.value.push(doc)
  activateDoc(doc.id)
  await loadSchema(doc)
}

function openStructureSub(doc: DocTab) {
  doc.subTab = 'structure'
  doc.structureLoadTrigger += 1
}

function onOpenDatabase(dbName: string, tab: 'query' | 'objects' = 'objects') {
  closeTree()
  // Prefer objects list when opening a database; only open query when explicitly requested.
  const kind: DocKind = tab === 'query' ? 'db-query' : 'db-objects'
  const existing = findDbDoc(kind, dbName)
  if (existing) {
    activateDoc(existing.id)
    return
  }
  // If opening objects while a query tab for same db is active, still create objects (do not reuse query).
  const doc: DocTab = {
    id: nextId(kind),
    kind,
    dbName,
    tableName: '',
    isView: false,
    subTab: 'data',
    primaryKeys: [],
    tableColumns: [],
    structureLoadTrigger: 0,
  }
  docs.value.push(doc)
  activateDoc(doc.id)
}

function onNewQuery(dbName?: string) {
  closeTree()
  const db = dbName || activeDb.value || props.defaultDbName || ''
  const doc: DocTab = {
    id: nextId('query'),
    kind: 'db-query',
    dbName: db,
    tableName: '',
    isView: false,
    subTab: 'data',
    primaryKeys: [],
    tableColumns: [],
    structureLoadTrigger: 0,
  }
  docs.value.push(doc)
  activateDoc(doc.id)
}

function onSchemaLoaded(doc: DocTab, pks: string[]) {
  doc.primaryKeys = pks
}

function onObjectsChanged(dbName: string) {
  treeRef.value?.refreshDb(dbName)
}

function onObjectRemoved(payload: { dbName: string; tableName?: string; kind: 'table' | 'view' | 'database' }) {
  treeRef.value?.refreshDb(payload.dbName)
  if (payload.kind === 'database') {
    for (const d of docs.value.filter(d => d.dbName === payload.dbName)) onDocPendingChange(d.id, false)
    docs.value = docs.value.filter(d => d.dbName !== payload.dbName)
    if (!docs.value.find(d => d.id === activeDocId.value)) {
      activeDocId.value = docs.value[0]?.id || ''
    }
    return
  }
  if (payload.tableName) {
    const toClose = docs.value.filter(
      d => d.kind === 'table' && d.dbName === payload.dbName && d.tableName === payload.tableName
    )
    for (const d of toClose) removeDoc(d.id)
  }
}

function onResizeStart(e: MouseEvent) {
  // Block the mousedown default action so the drag cannot promote into a text
  // selection / native drag (see AISidebar.onResizeStart for the full story).
  e.preventDefault()
  resizeStartX = e.clientX
  resizeStartWidth = leftWidth.value
  document.addEventListener('mousemove', onResizeMove)
  document.addEventListener('mouseup', onResizeEnd)
}

function onResizeMove(e: MouseEvent) {
  const dx = e.clientX - resizeStartX
  leftWidth.value = Math.max(150, Math.min(500, resizeStartWidth + dx))
}

function onResizeEnd() {
  document.removeEventListener('mousemove', onResizeMove)
  document.removeEventListener('mouseup', onResizeEnd)
}
</script>

<style scoped>
.db-tab-content {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.db-main {
  /* Chrome tier behind the islands: shows through their rounded corners */
  background: var(--bg-titlebar);

  flex: 1;
  display: flex;
  overflow: hidden;
}
.db-left {
  background: var(--bg-base);

  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  overflow: hidden;
}
.db-resizer {
  /* Occupies the gutter between the two islands */
  width: 0.25rem;
  position: relative;
  z-index: 1;
  cursor: col-resize;
  /* The resizer IS the gutter — tint it with the chrome tier */
  background: var(--bg-titlebar);
  flex-shrink: 0;
  transition: background 0.15s ease;
}
.db-resizer:hover::after,
.db-resizer.hint::after {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  right: 0;
  background: var(--accent);
  box-shadow: 0 0 0.375rem var(--accent-glow);
}
.db-right {
  background: var(--bg-base);

  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-width: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
}
.doc-tabs {
  display: flex;
  align-items: stretch;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--bg-elevated);
  flex-shrink: 0;
  min-height: 2rem;
}
.doc-tabs-scroll {
  display: flex;
  flex: 1;
  overflow-x: auto;
  min-width: 0;
}
.doc-tab {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  max-width: 11.25rem;
  padding: 0.375rem 0.5rem 0.375rem 0.75rem;
  border: none;
  border-right: 1px solid var(--border-subtle);
  background: transparent;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  flex-shrink: 0;
}
.doc-tab:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.doc-tab.active {
  background: var(--bg-base);
  color: var(--text-primary);
  box-shadow: inset 0 -0.125rem 0 var(--accent);
}
.doc-tab-icon {
  flex-shrink: 0;
  opacity: 0.8;
}
.doc-tab-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.doc-tab-close {
  width: 1rem;
  height: 1rem;
  line-height: 0.875rem;
  border-radius: var(--radius-sm);
  font-size: 0.875rem;
  color: var(--text-muted);
  flex-shrink: 0;
}
.doc-tab-close:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.doc-tab-indicator {
  width: 0.125rem;
  min-width: 0.125rem;
  align-self: stretch;
  background: var(--accent);
  opacity: 0.8;
  margin: 0.25rem 0;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}
.doc-tab-more {
  width: 1.75rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-left: 1px solid var(--border-subtle);
  background: transparent;
  color: var(--text-secondary);
  flex-shrink: 0;
}
.doc-tab-more:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.doc-tab-new {
  width: 2rem;
  border: none;
  border-left: 1px solid var(--border-subtle);
  background: transparent;
  color: var(--text-secondary);
  font-size: 1rem;
  flex-shrink: 0;
}
.doc-tab-new:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.doc-pane {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-height: 0;
}
.db-subtabs {
  display: flex;
  align-items: center;
  border-bottom: 1px solid var(--border-subtle);
  padding: 0 0.5rem;
  flex-shrink: 0;
  min-height: 2rem;
}
.db-subtabs-actions {
  justify-content: space-between;
}
.db-subtabs-label {
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--text-secondary);
  padding: 0 0.5rem;
}
.db-subtabs-right {
  display: flex;
  gap: 0.25rem;
}
.db-tab {
  padding: 0.375rem 1rem;
  border: none;
  background: none;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  border-bottom: 0.125rem solid transparent;
  transition: all 0.15s ease;
}
.db-tab:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}
.db-tab.active {
  color: var(--text-primary);
  border-bottom-color: var(--accent);
}
.db-right-top-content {
  flex: 1;
  overflow: hidden;
  min-height: 0;
  min-width: 0;
  width: 100%;
}
.db-placeholder {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.875rem;
  position: relative;
}
/* Empty-state keeps the tree toggle reachable at the same top-left spot
   the doc-tabs row occupies once tabs exist. */
.db-placeholder .m-tree-toggle {
  position: absolute;
  top: 0.25rem;
  left: 0.25rem;
  margin-right: 0;
}
</style>
