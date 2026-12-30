<template>
  <ToolFileQueue
    :entries="entries"
    :busy="running"
    :cancelling="cancelling"
    :can-compute="canCompute"
    drop-id="tools-file-hash-drop"
    @add-files="addFiles"
    @clear="clearFiles"
    @compute="computeAll"
    @cancel="cancelCompute"
    @remove="removeEntry"
    @retry="retryEntry"
  >
    <template #options>
      <div class="encode-header">
        <span class="pane-label">{{ t('tools.fileAlgorithms') }}</span>
        <el-checkbox-group v-model="selectedAlgos" size="small" :disabled="running">
          <el-checkbox v-for="algo in HASH_ALGOS" :key="algo.key" :value="algo.key">
            {{ algo.label }}
          </el-checkbox>
        </el-checkbox-group>
      </div>
      <div v-if="!selectedAlgos.length" class="pane-label">{{ t('tools.fileNoAlgo') }}</div>
    </template>

    <template #result="{ entry }">
      <div v-if="entry.status === 'done'" class="file-hashes">
        <ToolResultRow
          v-for="algo in entryAlgos(entry)"
          :key="algo.key"
          class="nested"
          :label="algo.label"
          :value="entry.hashes[algo.key] || ''"
        />
      </div>
    </template>
  </ToolFileQueue>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { useI18n } from '../../i18n'
import { CancelFileHash, ComputeFileHashes } from '../../../bindings/github.com/ys-ll/uniterm/app'
import ToolFileQueue from './common/ToolFileQueue.vue'
import ToolResultRow from './common/ToolResultRow.vue'
import { fileBaseName, type ToolFileEntry, type ToolFileProgress } from './common/fileQueue'

const { t } = useI18n()

const HASH_ALGOS: Array<{ key: string; label: string }> = [
  { key: 'md5', label: 'MD5' },
  { key: 'sha1', label: 'SHA-1' },
  { key: 'sha256', label: 'SHA-256' },
  { key: 'sha512', label: 'SHA-512' },
  { key: 'crc32', label: 'CRC32' },
]

interface FileEntry extends ToolFileEntry {
  hashes: Record<string, string>
  computedAlgos: string[]
}

interface FileHashResult {
  path: string
  name: string
  size: number
  hashes: Record<string, string>
  error: string
  cancelled: boolean
}

const selectedAlgos = ref<string[]>(['md5'])
const entries = ref<FileEntry[]>([])
const running = ref(false)
const cancelling = ref(false)
let currentJobId = ''

function entryAlgos(entry: FileEntry) {
  return HASH_ALGOS.filter(a => entry.computedAlgos.includes(a.key))
}

const canCompute = computed(() =>
  !running.value &&
  selectedAlgos.value.length > 0 &&
  entries.value.length > 0,
)

function addFiles(paths: string[]) {
  if (running.value) return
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
      hashes: {},
      computedAlgos: [],
      error: '',
    })
  }
}

function clearFiles() {
  if (running.value) return
  entries.value = []
}

function removeEntry(entry: FileEntry) {
  if (running.value) return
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
  return `file-hash-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

async function runEntries(targets: FileEntry[]) {
  if (running.value || !targets.length || !selectedAlgos.value.length) return
  const algos = [...selectedAlgos.value]
  const jobId = newJobId()
  currentJobId = jobId
  cancelling.value = false
  running.value = true
  for (const entry of targets) {
    entry.status = 'running'
    entry.loaded = 0
    entry.hashes = {}
    entry.computedAlgos = []
    entry.error = ''
  }
  try {
    const results = await ComputeFileHashes(jobId, targets.map(e => e.path), algos) as FileHashResult[]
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
        entry.hashes = res.hashes ?? {}
        entry.computedAlgos = [...algos]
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
    currentJobId = ''
  }
}

function computeAll() {
  void runEntries([...entries.value])
}

function retryEntry(entry: FileEntry) {
  void runEntries([entry])
}

async function cancelCompute() {
  if (!currentJobId || cancelling.value) return
  cancelling.value = true
  const jobId = currentJobId
  try {
    await CancelFileHash(jobId)
  } catch {
    cancelling.value = false
  }
}

// --- Lifecycle ---
let unsubProgress: (() => void) | null = null

onMounted(() => {
  try {
    unsubProgress = Events.On('tools:file-hash-progress', (ev) => {
      const data = ev?.data as ToolFileProgress | undefined
      if (!running.value || !data || data.jobId !== currentJobId) return
      const entry = entries.value.find(e => e.path === data.path)
      if (!entry) return
      if (typeof data.total === 'number' && data.total >= 0) entry.size = data.total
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
