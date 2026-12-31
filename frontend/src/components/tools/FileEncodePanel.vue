<template>
  <ToolFileQueue
    :entries="entries"
    :busy="busy"
    :cancelling="cancelling"
    :can-compute="canCompute"
    drop-id="tools-file-encode-drop"
    @add-files="addFiles"
    @clear="clearFiles"
    @compute="computeAll"
    @cancel="cancelActive"
    @remove="removeEntry"
    @retry="retryEntry"
  >
    <template #options>
      <div class="encode-header">
        <span class="pane-label">{{ t('tools.encodeDecode') }}</span>
        <el-radio-group v-model="mode" size="small" :disabled="busy">
          <el-radio-button value="encode">{{ t('tools.encode') }}</el-radio-button>
          <el-radio-button value="decode">{{ t('tools.decode') }}</el-radio-button>
        </el-radio-group>
        <el-select v-model="kind" size="small" class="encode-kind" :disabled="busy">
          <el-option label="Base64" value="base64" />
          <el-option label="Hex" value="hex" />
        </el-select>
      </div>
    </template>

    <template #result="{ entry }">
      <template v-if="entry.status === 'done'">
        <template v-if="!entry.computedDecode">
          <div v-if="entry.tooLarge" class="file-hint-line">
            <span>{{ t('tools.fileEncodeTooLarge', { size: formatFileSize(entry.outputSize) }) }}</span>
            <el-button size="small" :disabled="busy" @click="saveEntry(entry)">
              {{ t('tools.fileEncodeSave') }}
            </el-button>
          </div>
          <div v-else class="file-result">
            <div class="file-result-head">
              <span class="hash-name">{{ entry.computedEncoding === 'base64' ? 'Base64' : 'Hex' }}</span>
              <span class="file-result-actions">
                <el-button
                  size="small"
                  :disabled="!entry.output"
                  @click="copy(entry.output)"
                >{{ t('common.copy') }}</el-button>
              </span>
            </div>
            <ToolCodeBlock>{{ entry.output || '—' }}</ToolCodeBlock>
          </div>
        </template>
        <div v-else class="file-hint-line">
          <span>{{ t('tools.fileDecodeReady', { size: formatFileSize(entry.outputSize) }) }}</span>
          <el-button size="small" :disabled="busy" @click="saveEntry(entry)">
            {{ t('tools.fileEncodeSave') }}
          </el-button>
        </div>
        <div v-if="entry.savedPath" class="file-saved">
          {{ t('tools.fileEncodeSaved', { path: entry.savedPath }) }}
        </div>
      </template>
    </template>
  </ToolFileQueue>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { useI18n } from '../../i18n'
import {
  CancelFileEncode,
  ComputeFileEncode,
  SaveFileDialogFiltered,
  SaveFileEncode,
} from '../../../bindings/github.com/ys-ll/uniterm/app'
import { useCopyText } from '../../composables/useCopyText'
import ToolFileQueue from './common/ToolFileQueue.vue'
import ToolCodeBlock from './common/ToolCodeBlock.vue'
import { fileBaseName, formatFileSize, type ToolFileEntry, type ToolFileProgress } from './common/fileQueue'

const { t } = useI18n()
const copy = useCopyText()

interface FileEncodeEntry extends ToolFileEntry {
  output: string
  outputSize: number
  tooLarge: boolean
  computedEncoding: string
  computedDecode: boolean
  savedPath: string
}

interface FileEncodeResult {
  path: string
  name: string
  size: number
  outputSize: number
  output: string
  tooLarge: boolean
  error: string
  cancelled: boolean
}

const mode = ref<'encode' | 'decode'>('encode')
const kind = ref<'base64' | 'hex'>('base64')
const entries = ref<FileEncodeEntry[]>([])
const running = ref(false)
const cancelling = ref(false)
const savingPath = ref('')
let computeJobId = ''
let saveJobId = ''

const busy = computed(() => running.value || !!savingPath.value)
const canCompute = computed(() => !busy.value && entries.value.length > 0)

function defaultSaveName(entry: FileEncodeEntry): string {
  const encoding = entry.computedEncoding
  if (!entry.computedDecode) {
    return `${entry.name}.${encoding === 'base64' ? 'b64' : 'hex'}`
  }
  const lower = entry.name.toLowerCase()
  const suffixes = encoding === 'base64' ? ['.b64', '.base64'] : ['.hex']
  for (const suffix of suffixes) {
    if (lower.endsWith(suffix) && entry.name.length > suffix.length) {
      return entry.name.slice(0, -suffix.length)
    }
  }
  return `${entry.name}.decoded`
}

function addFiles(paths: string[]) {
  if (busy.value) return
  const existing = new Set(entries.value.map(e => e.path))
  for (const raw of paths) {
    const path = String(raw ?? '').trim()
    if (!path || existing.has(path)) continue
    existing.add(path)
    entries.value.push({
      path,
      name: fileBaseName(path),
      size: 0,
      status: 'pending',
      loaded: 0,
      output: '',
      outputSize: 0,
      tooLarge: false,
      error: '',
      computedEncoding: kind.value,
      computedDecode: mode.value === 'decode',
      savedPath: '',
    })
  }
}

function clearFiles() {
  if (busy.value) return
  entries.value = []
}

function removeEntry(entry: FileEncodeEntry) {
  if (busy.value) return
  entries.value = entries.value.filter(e => e.path !== entry.path)
}

// --- Job execution ---
function newJobId(): string {
  try {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
      return crypto.randomUUID()
    }
  } catch {
    // fall through
  }
  return `file-encode-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

async function runEntries(targets: FileEncodeEntry[]) {
  if (busy.value || !targets.length) return
  const encoding = kind.value
  const decode = mode.value === 'decode'
  const jobId = newJobId()
  computeJobId = jobId
  cancelling.value = false
  running.value = true
  for (const entry of targets) {
    entry.status = 'running'
    entry.loaded = 0
    entry.output = ''
    entry.outputSize = 0
    entry.tooLarge = false
    entry.error = ''
    entry.computedEncoding = encoding
    entry.computedDecode = decode
    entry.savedPath = ''
  }
  try {
    const results = await ComputeFileEncode(jobId, targets.map(e => e.path), encoding, decode) as FileEncodeResult[]
    const byPath = new Map(targets.map(e => [e.path, e]))
    for (const res of results ?? []) {
      const entry = byPath.get(res.path)
      if (!entry) continue
      if (typeof res.size === 'number') entry.size = res.size
      if (res.cancelled) {
        entry.status = 'cancelled'
      } else if (res.error) {
        entry.status = 'error'
        entry.error = res.error
      } else {
        entry.status = 'done'
        entry.output = res.output ?? ''
        entry.outputSize = res.outputSize ?? 0
        entry.tooLarge = !!res.tooLarge
        entry.loaded = entry.size
      }
    }
    for (const entry of targets) {
      if (entry.status === 'running') entry.status = 'pending'
    }
  } catch (err: any) {
    const message = String(err?.message ?? err)
    for (const entry of targets) {
      if (entry.status === 'running') {
        entry.status = 'error'
        entry.error = message
      }
    }
  } finally {
    running.value = false
    cancelling.value = false
    computeJobId = ''
  }
}

function computeAll() {
  void runEntries([...entries.value])
}

function retryEntry(entry: FileEncodeEntry) {
  void runEntries([entry])
}

async function cancelActive() {
  const jobId = running.value ? computeJobId : saveJobId
  if (!jobId || cancelling.value) return
  cancelling.value = true
  try {
    await CancelFileEncode(jobId)
  } catch {
    cancelling.value = false
  }
}

async function saveEntry(entry: FileEncodeEntry) {
  if (busy.value || entry.status !== 'done') return
  let dest = ''
  try {
    dest = await SaveFileDialogFiltered(t('tools.fileEncodeSave'), defaultSaveName(entry), 'All Files', '*.*')
  } catch {
    return
  }
  if (!dest) return
  const jobId = newJobId()
  saveJobId = jobId
  savingPath.value = entry.path
  cancelling.value = false
  entry.status = 'saving'
  entry.loaded = 0
  entry.error = ''
  entry.savedPath = ''
  try {
    await SaveFileEncode(jobId, entry.path, entry.computedEncoding, entry.computedDecode, dest)
    entry.savedPath = dest
  } catch (err: any) {
    const message = String(err?.message ?? err)
    if (!/cancel/i.test(message)) entry.error = message
  } finally {
    if (entry.status === 'saving') entry.status = 'done'
    entry.loaded = 0
    savingPath.value = ''
    saveJobId = ''
    cancelling.value = false
  }
}

// --- Lifecycle ---
let unsubProgress: (() => void) | null = null

onMounted(() => {
  try {
    unsubProgress = Events.On('tools:file-encode-progress', (ev) => {
      const data = ev?.data as ToolFileProgress | undefined
      const activeJobId = running.value ? computeJobId : (savingPath.value ? saveJobId : '')
      if (!activeJobId || !data || data.jobId !== activeJobId) return
      const entry = entries.value.find(e => e.path === data.path)
      if (!entry) return
      if (typeof data.total === 'number' && data.total >= 0 && entry.status !== 'saving') entry.size = data.total
      if (typeof data.loaded === 'number') entry.loaded = data.loaded
    })
  } catch {
    // runtime may be unavailable in browser preview
  }
})

onUnmounted(() => {
  try { unsubProgress?.() } catch { /* ignore */ }
  unsubProgress = null
})
</script>
