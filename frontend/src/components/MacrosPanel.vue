<template>
  <div class="macros-panel">
    <div class="mac-toolbar">
      <el-input
        ref="searchInputRef"
        v-model="searchQuery"
        :placeholder="t('macros.searchPlaceholder')"
        clearable
        class="mac-search-input"
        @keydown="onListKeydown"
      />
      <button
        class="mac-icon-btn record"
        :class="{ recording: !!recordingSessionId }"
        :title="recordingSessionId ? t('macros.stopRecording') : t('macros.recordNew')"
        @click="onRecordClick"
      >
        <CircleStop v-if="recordingSessionId" :size="'0.9375rem'" />
        <CircleDot v-else :size="'0.9375rem'" />
      </button>
      <button class="mac-icon-btn" :title="t('macros.addMacro')" @click="openAdd">
        <Plus :size="'0.9375rem'" />
      </button>
    </div>

    <div v-if="recordingSessionId" class="mac-banner recording">
      <div class="mac-banner-text">
        <span class="mac-banner-title">{{ t('macros.recording') }}</span>
        <span class="mac-banner-sub">{{ t('macros.recordingHint') }}</span>
      </div>
      <span class="mac-banner-count">{{ t('macros.stepCount', { count: String(recordingStepCount) }) }}</span>
      <button class="mac-banner-btn" @click="stopAndSaveRecording">
        {{ t('macros.stopRecording') }}
      </button>
    </div>

    <div v-if="store.runningMacro" class="mac-banner running">
      <div class="mac-banner-text">
        <span class="mac-banner-title">{{ t('macros.running', { name: store.runningMacro.name }) }}</span>
        <span class="mac-banner-sub">
          {{ store.runningMacro.stepIndex + 1 }} / {{ store.runningMacro.totalSteps }}
        </span>
      </div>
      <button class="mac-banner-btn" @click="store.stopRunningMacro()">
        {{ t('macros.stop') }}
      </button>
    </div>

    <div ref="listRef" class="mac-list" tabindex="0" @keydown="onListKeydown">
      <div
        v-for="macro in filteredMacros"
        :key="macro.id"
        class="mac-item"
        :class="{
          active: selectedId === macro.id,
          running: store.runningMacro?.macroId === macro.id,
        }"
        @click="selectMacro(macro.id)"
        @dblclick="runMacro(macro)"
        @contextmenu.prevent="onContextMenu($event, macro)"
        @mouseenter="hoveredId = macro.id"
        @mouseleave="hoveredId = null"
      >
        <div class="mac-item-content">
          <div class="mac-item-name">{{ macro.name }}</div>
          <div class="mac-item-meta">
            <span>{{ t('macros.stepCount', { count: String(macro.steps.length) }) }}</span>
            <kbd v-if="macro.shortcut?.key" class="mac-shortcut">{{ formatShortcut(macro.shortcut) }}</kbd>
          </div>
        </div>
        <div v-if="selectedId === macro.id || hoveredId === macro.id" class="mac-item-actions">
          <button class="btn btn-ghost btn-icon mac-action-btn" :title="t('macros.run')" @click.stop="runMacro(macro)">
            <Play :size="'1rem'" />
          </button>
          <button class="btn btn-ghost btn-icon mac-action-btn" :title="t('common.edit')" @click.stop="editMacro(macro)">
            <Pencil :size="'1rem'" />
          </button>
          <button class="btn btn-ghost btn-icon mac-action-btn" :title="t('common.delete')" @click.stop="deleteMacro(macro)">
            <Trash2 :size="'1rem'" />
          </button>
        </div>
      </div>

      <div v-if="store.macros.length === 0" class="mac-empty">
        {{ t('macros.empty') }}
      </div>
      <div v-else-if="filteredMacros.length === 0" class="mac-empty">
        {{ t('sidebar.noSearchResults') }}
      </div>
    </div>

    <Menu ref="ctxMenuRef" v-model:visible="ctxMenuVisible" v-slot="{ current }">
      <template v-if="current">
        <MenuItem iconic :icon="Play" @click="runMacro(current as Macro); ctxMenuVisible = false">
          {{ t('macros.run') }}
        </MenuItem>
        <MenuItem iconic :icon="Copy" @click="duplicateMacro(current as Macro)">
          {{ t('macros.duplicate') }}
        </MenuItem>
        <MenuDivider />
        <MenuItem iconic :icon="Pencil" @click="editMacro(current as Macro)">
          {{ t('common.edit') }}
        </MenuItem>
        <MenuItem iconic :icon="Trash2" class="danger" @click="deleteMacro(current as Macro)">
          {{ t('common.delete') }}
        </MenuItem>
      </template>
    </Menu>

    <MacroEditDialog
      v-model="editDialogVisible"
      :editing-id="editingId"
      :initial-name="editInitialName"
      :initial-remark="editInitialRemark"
      :initial-steps="editInitialSteps"
      :initial-shortcut="editInitialShortcut"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { CircleDot, CircleStop, Plus, Play, Pencil, Trash2, Copy } from '@lucide/vue'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { matchesSearchText } from '../utils/pinyinSearch'
import { focusActivePanelTerminal } from '../composables/useFocusTerminal'
import { formatKeyBinding } from '../composables/useKeyboardShortcuts'
import { detectPlatformSync } from '../utils/platform'
import {
  useMacroStore,
  type Macro,
  type MacroShortcut,
  type MacroStep,
} from '../stores/macroStore'
import {
  recordingSessionId,
  recordingStepCount,
  startRecording,
  stopRecording,
  ensureMacroOutputListener,
  resolveActiveTerminalSessionId,
} from '../services/macroRuntime'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuDivider from './MenuDivider.vue'
import MacroEditDialog from './MacroEditDialog.vue'

const { t } = useI18n()
const store = useMacroStore()
const isMac = computed(() => detectPlatformSync() === 'darwin')

const searchQuery = ref('')
const searchInputRef = ref<any>(null)
const listRef = ref<HTMLDivElement | null>(null)
const selectedId = ref<string | null>(null)
const focusedId = ref<string | null>(null)
const hoveredId = ref<string | null>(null)

const ctxMenuVisible = ref(false)
const ctxMenuRef = ref<InstanceType<typeof Menu> | null>(null)

const editDialogVisible = ref(false)
const editingId = ref<string | undefined>(undefined)
const editInitialName = ref<string | undefined>(undefined)
const editInitialRemark = ref<string | undefined>(undefined)
const editInitialSteps = ref<MacroStep[] | undefined>(undefined)
const editInitialShortcut = ref<MacroShortcut | undefined>(undefined)

let sensitiveWarned = false
function maybeWarnSensitive() {
  if (sensitiveWarned) return
  try {
    if (localStorage.getItem('macros.sensitiveWarningShown')) {
      sensitiveWarned = true
      return
    }
    localStorage.setItem('macros.sensitiveWarningShown', '1')
  } catch {
    return
  }
  sensitiveWarned = true
  msg.warning(t('macros.sensitiveWarning'))
}

onMounted(() => {
  ensureMacroOutputListener()
})

function focusSearch() {
  const input = searchInputRef.value?.$el?.querySelector('input')
  if (input instanceof HTMLInputElement) {
    input.focus()
    input.select()
  }
}

defineExpose({ focusSearch })

const filteredMacros = computed(() => {
  const q = searchQuery.value.trim()
  if (!q) return store.macros
  return store.macros.filter(
    (m) => matchesSearchText(m.name, q) || matchesSearchText(m.remark || '', q),
  )
})

function formatShortcut(b: MacroShortcut): string {
  return formatKeyBinding(b, isMac.value)
}

function selectMacro(id: string) {
  selectedId.value = id
  focusedId.value = id
}

function onRecordClick() {
  if (recordingSessionId.value) {
    stopAndSaveRecording()
    return
  }
  const sid = resolveActiveTerminalSessionId()
  if (!sid) {
    msg.warning(t('macros.noActiveSession'))
    return
  }
  maybeWarnSensitive()
  startRecording(sid)
  focusActivePanelTerminal()
}

function defaultMacroName(steps: MacroStep[]): string {
  for (const step of steps) {
    if (step.type === 'text' && step.text) {
      const name = step.text.replace(/[\r\n]+/g, ' ').trim()
      if (name) return name.length > 60 ? name.slice(0, 60) : name
    }
  }
  return ''
}

function stopAndSaveRecording() {
  const steps = stopRecording()
  editingId.value = undefined
  editInitialName.value = defaultMacroName(steps)
  editInitialRemark.value = ''
  editInitialSteps.value = steps
  editInitialShortcut.value = undefined
  editDialogVisible.value = true
}

function openAdd() {
  editingId.value = undefined
  editInitialName.value = ''
  editInitialRemark.value = ''
  editInitialSteps.value = [{ type: 'text', text: '' }]
  editInitialShortcut.value = undefined
  editDialogVisible.value = true
}

function editMacro(macro: Macro) {
  ctxMenuVisible.value = false
  editingId.value = macro.id
  editInitialName.value = macro.name
  editInitialRemark.value = macro.remark
  editInitialSteps.value = macro.steps.map((s) => ({ ...s }))
  editInitialShortcut.value = macro.shortcut ? { ...macro.shortcut } : undefined
  editDialogVisible.value = true
}

function runMacro(macro: Macro) {
  ctxMenuVisible.value = false
  void store.runMacroById(macro.id)
}

function duplicateMacro(macro: Macro) {
  ctxMenuVisible.value = false
  store.duplicateMacro(macro.id)
}

async function deleteMacro(macro: Macro) {
  ctxMenuVisible.value = false
  try {
    await ElMessageBox.confirm(
      t('macros.deleteConfirm', { name: macro.name }),
      t('common.delete'),
      {
        type: 'warning',
        confirmButtonText: t('common.delete'),
        cancelButtonText: t('common.cancel'),
      },
    )
  } catch {
    return
  }
  store.deleteMacro(macro.id)
  if (selectedId.value === macro.id) selectedId.value = null
  if (focusedId.value === macro.id) focusedId.value = null
}

function onContextMenu(e: MouseEvent, macro: Macro) {
  e.stopPropagation()
  selectMacro(macro.id)
  ctxMenuRef.value?.openAt(e.clientX, e.clientY, macro)
}

function onListKeydown(e: KeyboardEvent) {
  const list = filteredMacros.value
  if (list.length === 0) return
  const idx = list.findIndex((m) => m.id === focusedId.value)
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    const next = idx >= 0 && idx < list.length - 1 ? idx + 1 : 0
    selectMacro(list[next].id)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    const prev = idx > 0 ? idx - 1 : list.length - 1
    selectMacro(list[prev].id)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    const m = list.find((x) => x.id === focusedId.value)
    if (m) runMacro(m)
  } else if (e.key === 'Delete') {
    e.preventDefault()
    const m = list.find((x) => x.id === focusedId.value)
    if (m) void deleteMacro(m)
  }
}

watch(searchQuery, () => {
  const first = filteredMacros.value[0]
  focusedId.value = first ? first.id : null
  selectedId.value = first ? first.id : null
})
</script>

<style scoped>
.macros-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}

.mac-toolbar {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.375rem;
  flex-shrink: 0;
}

.mac-search-input {
  flex: 1;
  min-width: 0;
}

.mac-icon-btn {
  width: 1.625rem;
  height: 1.625rem;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  flex-shrink: 0;
}

.mac-icon-btn:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.mac-icon-btn.record {
  color: var(--error);
}

.mac-icon-btn.record.recording {
  color: #fff;
  background: var(--error);
}

.mac-banner {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0 0.375rem 0.375rem;
  padding: 0.375rem 0.5rem;
  border-radius: var(--radius-sm);
  font-size: 0.75rem;
  flex-shrink: 0;
}

.mac-banner.recording {
  background: var(--error-subtle, rgba(229, 96, 77, 0.12));
  color: var(--error);
}

.mac-banner.running {
  background: var(--accent-subtle);
  color: var(--accent);
}

.mac-banner-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}

.mac-banner-title {
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mac-banner-sub {
  color: var(--text-secondary);
  font-size: 0.6875rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mac-banner-count {
  flex-shrink: 0;
  font-size: 0.6875rem;
  color: var(--text-secondary);
}

.mac-banner-btn {
  flex-shrink: 0;
  border: none;
  border-radius: var(--radius-sm);
  padding: 0.1875rem 0.5rem;
  font-size: 0.75rem;
  background: var(--bg-elevated, var(--bg-hover));
  color: var(--text-primary);
}

.mac-banner-btn:hover {
  background: var(--bg-active);
}

.mac-list {
  flex: 1;
  overflow-y: auto;
  padding: 0 0.5rem 0.5rem;
}

.mac-item {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding: 0.375rem;
  min-height: 2.5rem;
  border-radius: var(--radius-sm);
  transition: all 0.12s ease;
  margin-bottom: 0.125rem;
  user-select: none;
}

.mac-item:hover {
  background: var(--bg-hover);
}

.mac-item.active {
  background: var(--accent-subtle);
  box-shadow: inset 0 0 0 1px var(--accent);
}

.mac-item.active .mac-item-name {
  color: var(--accent);
}

.mac-item.running .mac-item-name {
  color: var(--accent);
}

.mac-item-content {
  flex: 1;
  min-width: 0;
  line-height: 1.4;
}

.mac-item-name {
  font-size: 0.75rem;
  color: var(--text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mac-item-meta {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  font-size: 0.6875rem;
  color: var(--text-muted);
}

.mac-shortcut {
  font-family: var(--font-mono, 'Consolas', 'Courier New', monospace);
  font-size: 0.625rem;
  padding: 0 0.25rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--bg-elevated, var(--bg-hover));
  color: var(--text-secondary);
}

.mac-item-actions {
  display: flex;
  gap: 0.125rem;
  flex-shrink: 0;
}

.mac-action-btn {
  width: 1.875rem;
  height: 1.875rem;
}

.mac-empty {
  padding: 1.5rem 0.75rem;
  text-align: center;
  color: var(--text-muted);
  font-size: 0.75rem;
}
</style>
