<template>
  <el-dialog
    append-to-body
    :model-value="true"
    :title="t('sftp.properties')"
    width="min(29rem, 92vw)"
    @close="emit('close')"
  >
    <dl class="properties">
      <dt>{{ t('sftp.name') }}</dt>
      <dd><strong>{{ item.name }}</strong></dd>
      <dt>{{ t('sftp.propertyPath') }}</dt>
      <dd>{{ path }}</dd>
      <dt>{{ t('sftp.type') }}</dt>
      <dd>{{ typeLabel === '-' ? t('sftp.regularFile') : typeLabel }}</dd>
      <dt>{{ t('sftp.size') }}</dt>
      <dd aria-live="polite">
        <template v-if="size != null">
          {{ formatSize(size) }}
          <span v-if="size >= 1024">({{ size.toLocaleString() }} B)</span>
        </template>
        <template v-else-if="active">
          {{ t('sftp.calculatingSize') }}
          <el-button link type="primary" @click="cancel">{{ t('common.cancel') }}</el-button>
        </template>
        <template v-else>
          <el-button link type="primary" @click="calculate">{{ t('sftp.calculateSize') }}</el-button>
          <div v-if="error" role="alert">{{ error }}</div>
        </template>
      </dd>
      <template v-if="item.modTime && !item.modTime.startsWith('0001-')">
        <dt>{{ t('sftp.modified') }}</dt>
        <dd>{{ new Date(item.modTime).toLocaleString() }}</dd>
      </template>
      <template v-if="item.mode">
        <dt>{{ t('sftp.permission') }}</dt>
        <dd>
          <code>{{ currentMode }}</code>
          <el-button v-if="mode === 'remote'" link type="primary" @click="openChmod">
            {{ t('sftp.changePermission') }}
          </el-button>
          <div v-if="chmodError" role="alert">{{ chmodError }}</div>
        </dd>
      </template>
      <template v-if="item.owner">
        <dt>{{ t('sftp.owner') }}</dt>
        <dd>{{ item.owner }}</dd>
      </template>
      <template v-if="item.group">
        <dt>{{ t('sftp.group') }}</dt>
        <dd>{{ item.group }}</dd>
      </template>
    </dl>
    <template #footer>
      <el-button @click="emit('close')">{{ t('common.close') }}</el-button>
    </template>
  </el-dialog>
  <FileChmodDialog
    v-model:visible="chmodVisible"
    :name="item.name"
    :owner="item.owner"
    :group="item.group"
    :mode="currentMode"
    @confirm="onChmodConfirm"
  />
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import {
  SftpCancelDirectorySize, SftpChmod, SftpLocalDirectorySize, SftpRemoteDirectorySize,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import { useI18n } from '../i18n'
import { formatSize } from '../utils/fileSize'
import FileChmodDialog from './FileChmodDialog.vue'
import type { FileItem } from './FileList.vue'

const props = defineProps<{
  item: FileItem
  path: string
  typeLabel: string
  sessionId: string
  mode: 'local' | 'remote'
}>()
const emit = defineEmits<{ close: [], refresh: [] }>()
const { t } = useI18n()
const size = ref(props.item.isDir && !/^[Ll]/.test(props.item.mode) ? null : props.item.size)
const active = ref('')
const error = ref('')
const currentMode = ref(props.item.mode || '')
const chmodVisible = ref(false)
const chmodError = ref('')

watch(() => props.item.mode, (mode) => { currentMode.value = mode || '' })

async function calculate() {
  if (active.value) return
  const id = crypto.getRandomValues(new Uint32Array(4)).join('-')
  active.value = id
  error.value = ''
  const scan = props.mode === 'local' ? SftpLocalDirectorySize : SftpRemoteDirectorySize
  try {
    const bytes = await scan(props.sessionId, id, props.path)
    if (active.value === id) size.value = bytes
  } catch (e) {
    if (active.value === id) error.value = String(e)
  } finally {
    if (active.value === id) active.value = ''
  }
}

function cancel() {
  if (!active.value) return
  const id = active.value
  active.value = ''
  SftpCancelDirectorySize(props.sessionId, id).catch(console.error)
}

function openChmod() {
  chmodError.value = ''
  chmodVisible.value = true
}

function modeFromOctal(octal: string, like: string): string {
  if (!/^[0-7]{3}$/.test(octal)) return like
  const prefix = /^[dlbcps-]/i.test(like) ? like[0] : '-'
  const bits = ['r', 'w', 'x']
  const body = octal.split('').map((d) => bits.map((ch, i) => (Number(d) & (4 >> i)) ? ch : '-').join('')).join('')
  return prefix + body
}

async function onChmodConfirm(octal: string) {
  if (props.mode !== 'remote') return
  chmodError.value = ''
  try {
    await SftpChmod(props.sessionId, props.path, octal)
    currentMode.value = modeFromOctal(octal, currentMode.value)
    emit('refresh')
  } catch (e) {
    chmodError.value = String(e)
  }
}

onBeforeUnmount(cancel)
</script>

<style scoped>
.properties {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 0.75rem 1.25rem;
  line-height: 1.5;
  margin: 0;
  user-select: text;
}
dt { color: var(--el-text-color-secondary); }
dd { margin: 0; overflow-wrap: anywhere; }
dd span { color: var(--el-text-color-secondary); }
dd code + .el-button { margin-left: 0.5rem; }
[role="alert"] { color: var(--el-color-danger); }
</style>
