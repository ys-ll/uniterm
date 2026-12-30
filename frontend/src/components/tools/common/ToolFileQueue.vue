<template>
  <div class="pane file-hash-pane">
    <slot name="options" />

    <div
      class="file-drop-zone"
      :class="{ 'is-dragover': dragOver, 'is-disabled': busy }"
      :id="dropId"
      data-file-drop-target
      @dragenter.prevent="handleDragEnter"
      @dragleave.prevent="onDragLeave"
      @dragover.prevent="onDragOver"
      @drop.prevent="clearDragState"
      @click="onDropZoneClick"
    >
      <el-icon class="file-drop-icon"><Upload /></el-icon>
      <span>{{ busy ? t('tools.fileDropDisabled') : t('tools.fileDropHint') }}</span>
    </div>

    <div class="pane-toolbar">
      <div class="toolbar-actions">
        <el-button size="small" :disabled="busy" @click="chooseFiles">{{ t('tools.fileSelect') }}</el-button>
        <el-button size="small" :disabled="busy || !entries.length" @click="emit('clear')">
          {{ t('tools.fileClear') }}
        </el-button>
      </div>
      <div class="toolbar-actions">
        <el-button v-if="!busy" type="primary" size="small" :disabled="!canCompute" @click="emit('compute')">
          {{ t('tools.fileCompute') }}
        </el-button>
        <el-button v-else type="danger" plain size="small" :disabled="cancelling" @click="emit('cancel')">
          {{ cancelling ? t('tools.fileCancelling') : t('common.cancel') }}
        </el-button>
      </div>
    </div>

    <div v-if="entries.length" class="file-list">
      <div v-for="entry in entries" :key="entry.path" class="hash-row file-row">
        <div class="file-row-head">
          <span class="file-name" :title="entry.name">{{ entry.name }}</span>
          <span v-if="entry.size > 0" class="file-size">{{ formatFileSize(entry.size) }}</span>
          <span class="file-status" :class="entry.status === 'saving' ? 'status-running' : `status-${entry.status}`">
            {{ statusLabel(entry.status) }}
          </span>
          <span class="file-row-actions">
            <el-button
              v-if="(entry.status === 'error' || entry.status === 'cancelled') && !busy"
              size="small"
              @click="emit('retry', entry)"
            >{{ t('tools.fileRetry') }}</el-button>
            <el-button v-if="!busy" size="small" text @click="emit('remove', entry)">
              {{ t('tools.fileRemove') }}
            </el-button>
          </span>
        </div>
        <div class="file-path" :title="entry.path">{{ entry.path }}</div>
        <div v-if="entry.status === 'running' || entry.status === 'saving'" class="file-progress">
          <el-progress :percentage="fileProgressPercent(entry)" :stroke-width="4" :show-text="false" />
          <span class="file-progress-text">{{ fileProgressPercent(entry) }}%</span>
        </div>
        <div v-if="entry.error" class="error-line">{{ entry.error }}</div>
        <slot name="result" :entry="entry" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts" generic="T extends ToolFileEntry">
import { onActivated, onDeactivated, onMounted, onUnmounted } from 'vue'
import { Upload } from '@lucide/vue'
import { useI18n } from '../../../i18n'
import { OpenMultipleFilesDialog } from '../../../../bindings/github.com/ys-ll/uniterm/app'
import { useDragOver, useNativeFileDrop } from '../../../composables/useFilePanel'
import { fileProgressPercent, formatFileSize, type ToolFileEntry, type ToolFileStatus } from './fileQueue'

const props = defineProps<{
  entries: T[]
  busy: boolean
  cancelling: boolean
  canCompute: boolean
  dropId: string
}>()

const emit = defineEmits<{
  'add-files': [paths: string[]]
  clear: []
  compute: []
  cancel: []
  remove: [entry: T]
  retry: [entry: T]
}>()

defineSlots<{
  options?(): unknown
  result?(props: { entry: T }): unknown
}>()

const { t } = useI18n()

function statusLabel(status: ToolFileStatus): string {
  switch (status) {
    case 'running': return t('tools.fileStatusRunning')
    case 'saving': return t('tools.fileEncodeSaving')
    case 'done': return t('tools.fileStatusDone')
    case 'cancelled': return t('tools.fileStatusCancelled')
    case 'error': return t('tools.fileStatusError')
    default: return t('tools.fileStatusPending')
  }
}

// --- Drag-hover + native (OS) file-drop routing ---
const { dragOver, onDragEnter, onDragLeave, onDragOver, clearDragState } = useDragOver()
let active = false
const nativeDrop = useNativeFileDrop({
  elementId: props.dropId,
  isActive: () => active,
  upload: (paths) => { clearDragState(); emit('add-files', paths) },
})

function handleDragEnter(e: DragEvent) {
  if (!props.busy) onDragEnter(e)
}

async function chooseFiles() {
  if (props.busy) return
  try {
    const paths = await OpenMultipleFilesDialog()
    if (paths?.length) emit('add-files', paths)
  } catch (err) {
    console.error('[tool-file-queue] select files failed', err)
  }
}

function onDropZoneClick() {
  if (!props.busy) void chooseFiles()
}

onMounted(() => {
  active = true
  nativeDrop.bind()
})

onActivated(() => {
  active = true
})

onDeactivated(() => {
  active = false
  clearDragState()
})

onUnmounted(() => {
  active = false
  nativeDrop.unbind()
})
</script>
