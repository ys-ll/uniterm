<template>
  <el-dialog append-to-body :model-value="true" :title="t('groupPing.title')"
    width="min(54rem, 94vw)" top="6vh" :close-on-click-modal="false"
    :close-on-press-escape="false" destroy-on-close @close="stop(); emit('close')">
    <div v-loading="loading">
      <div class="scan-controls">
        <span class="ctl-label">{{ t('groupPing.location') }}</span>
        <el-select v-model="location" class="remote-host-select" filterable :disabled="running">
          <el-option value="local" :label="webServerMode ? t('groupPing.server') : t('packetcap.modeLocal')" />
          <el-option v-for="conn in connections" :key="conn.id" :value="conn.id"
            :label="conn.name + ' (' + conn.user + '@' + conn.host + ')'" />
        </el-select>
        <div class="address">
          <div class="host-input">
            <el-autocomplete v-model="input" :disabled="running" placeholder="192.168.1"
              :fetch-suggestions="suggest" :debounce="0" clearable @select="selectRange">
              <template #default="{ item }">{{ item.base }}</template>
            </el-autocomplete>
          </div>
          <span>.</span>
          <el-input-number class="octet-range" v-model="first" :min="range.first" :max="last || range.last"
            :disabled="running" controls-position="right" :precision="0" />
          <span>–</span>
          <el-input-number class="octet-range" v-model="last" :min="first || range.first" :max="range.last"
            :disabled="running" controls-position="right" :precision="0" />
        </div>
        <el-button v-if="running" type="danger" @click="stop">
          <LoaderCircle class="ping-spinner" :size="14" aria-hidden="true" />
          {{ t('netscan.common.stop') }}
        </el-button>
        <el-button v-else type="primary" :disabled="!cells.length" @click="start">Ping</el-button>
      </div>
      <div v-if="!validBase" class="form-hint">{{ t('netscan.ipScan.invalidBase') }}</div>
      <div v-else-if="!remote && !privateBase" class="form-hint">{{ t('groupPing.private') }}</div>
      <div class="scan-controls">
        <el-radio-group v-model="view" size="small">
          <el-radio-button value="grid">{{ t('groupPing.grid') }}</el-radio-button>
          <el-radio-button value="table">{{ t('groupPing.table') }}</el-radio-button>
        </el-radio-group>
        <el-button :disabled="!results.length" @click="exportCsv">{{ t('packetcap.exportCsv') }}</el-button>
        <span v-for="state in states" :key="state" class="ctl-label">
          {{ t('groupPing.' + state) }} ({{ cells.filter(c => c.state === state).length }})
        </span>
      </div>
      <div v-if="view === 'grid'" class="grid">
        <el-button v-for="cell in cells" :key="cell.ip" :class="cell.tone"
          :style="{ gridColumnStart: (cell.octet - 1) % columns + 1 }"
          :title="cell.title" @click="copy(cell.ip)">{{ cell.octet }}</el-button>
      </div>
      <div v-else class="ping-table">
        <ElAutoResizer v-slot="{ width, height }">
          <ElTableV2 v-if="width && height" class="el-table el-table--small" :columns="tableColumns"
            :data="sortedRows" row-key="ip" :width="width" :height="height"
            :row-height="uiPx(32)" :header-height="uiPx(32)" :sort-by="sortBy"
            @column-sort="setSort">
            <template #cell="{ column, rowData: row }">
              <template v-if="column.key === 'ip' || column.key === 'mac'">
                <span v-if="row[column.key]" class="host-ip clickable" role="button" tabindex="0"
                  :title="column.key === 'ip' ? row.title : t('common.copy')"
                  @click.stop="copy(row[column.key])" @keydown.enter.prevent="copy(row[column.key])"
                  @keydown.space.prevent="copy(row[column.key])">{{ row[column.key] }}</span>
                <span v-else>-</span>
              </template>
              <template v-else-if="column.key === 'state'">
                <span v-if="row.state === 'pending'" class="ctl-label">{{ t('groupPing.pending') }}</span>
                <el-tag v-else disable-transitions size="small" class="ping-status" :class="row.tone">
                  {{ t('groupPing.' + row.state) }}
                </el-tag>
              </template>
              <el-tag v-else-if="row.delay" disable-transitions size="small" class="latency" :class="row.tone">{{ row.delay }}</el-tag>
              <span v-else>-</span>
            </template>
          </ElTableV2>
        </ElAutoResizer>
      </div>
      <div class="legend">
        <span v-for="item in legend" :key="item.tone" class="ctl-label">
          <i :class="item.tone"></i>{{ item.label }}
        </span>
        <el-button link type="primary" @click="editThresholds">{{ t('groupPing.thresholds') }}</el-button>
      </div>
      <div v-if="draft" class="thresholds legend" @keydown.esc.stop="draft = null">
        <span class="ctl-label"><i class="warn"></i> ≥</span>
        <el-input-number v-model="draft.warning" :min="1" :precision="0" controls-position="right"
          :aria-label="t('groupPing.warning')" /> ms
        <span class="ctl-label"><i class="slow"></i> &gt;</span>
        <el-input-number v-model="draft.slow" :min="2" :precision="0" controls-position="right"
          :aria-label="t('groupPing.slow')" /> ms
        <el-button @click="draft = { ...defaults }">{{ t('settings.highlightColorsReset') }}</el-button>
        <el-button @click="draft = null">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :disabled="!validThresholds(draft)" @click="saveThresholds">{{ t('common.save') }}</el-button>
        <span v-if="!validThresholds(draft)" class="form-hint warning">{{ t('groupPing.thresholdOrder') }}</span>
      </div>
      <div class="form-hint">{{ t('groupPing.hint') }}</div>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { LoaderCircle } from '@lucide/vue'
import { ElAutoResizer, ElTableV2, TableV2SortOrder, type Column, type SortBy } from 'element-plus'
import { LocalPingRanges, Ping } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { writeClipboard } from '../../composables/useClipboardWrite'
import { useI18n } from '../../i18n'
import { useConnectionStore } from '../../stores/connectionStore'
import { useRemoteCaptureCredentials } from '../../composables/useRemoteCaptureCredentials'
import { saveScanCsv } from './saveScanCsv'
import { uiPx } from '../../utils/uiScale'
import { msg } from '../../services/message'

defineProps<{ webServerMode?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const connectionStore = useConnectionStore()
const connections = computed(() => connectionStore.connections.filter(c => c.type === 'ssh'))
const { resolveRemoteCaptureCredentials, invalidRemoteCaptureCredentials } = useRemoteCaptureCredentials()
const location = ref('local')
const remote = computed(() => location.value !== 'local')

type Range = { base: string, first: number, last: number }
const ranges = ref<Range[]>([])
const input = ref('')
const base = computed(() => input.value.trim().replace(/\.0\/24$/, ''))
function validOctets(value: string, count: number) {
  const parts = value.split('.')
  return parts.length === count && parts.every(p => /^(0|[1-9]\d{0,2})$/.test(p) && Number(p) <= 255)
}
const validBase = computed(() => validOctets(base.value, 3))
const privateBase = computed(() => {
  const [a, b] = base.value.split('.').map(Number)
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168)
})
const range = computed(() => remote.value ? { first: 1, last: 254 } :
  ranges.value.find(r => r.base === base.value &&
    first.value >= r.first && last.value <= r.last) ?? { first: 1, last: 254 })
function suggest(_: string, done: (items: (Range & { value: string })[]) => void) {
  done(remote.value ? [] : ranges.value.map(r => ({ ...r, value: r.base })))
}
function selectRange(item: Record<string, any>) {
  input.value = item.base
  first.value = item.first
  last.value = item.last
}
const loading = ref(true)
const running = ref(false)
const first = ref(1)
const last = ref(254)
const columns = 15
const states = ['reply', 'silent', 'error', 'pending']
type Result = { state: string, latencyMs?: number, mac?: string }
const view = ref('grid')
const localResults = ref<Result[]>([])
const sshResults = ref<Result[]>([])
const results = computed(() => remote.value ? sshResults.value : localResults.value)
const headers = computed(() => [
  t('netscan.ipScan.columns.ip'), t('netscan.ipScan.columns.mac'),
  t('netscan.portScan.columns.state'), t('groupPing.latency') + ' (ms)',
])
const tableColumns = computed<Column[]>(() => ['ip', 'mac', 'state', 'ms'].map((key, index) => ({
  key, dataKey: key, title: headers.value[index], align: 'center',
  width: uiPx([150, 160, 120, 120][index]), flexGrow: 1,
  sortable: key === 'ip' || key === 'ms',
})))
const sortBy = ref<SortBy>({ key: 'ip', order: TableV2SortOrder.ASC })
function setSort({ key, order }: SortBy) {
  sortBy.value = { key, order }
}

const defaults = { warning: 100, slow: 200 }
const storageKey = 'groupPing.thresholds'
type Thresholds = typeof defaults
function validThresholds(value: Thresholds) {
  return Number.isSafeInteger(value?.warning) && Number.isSafeInteger(value?.slow) &&
    value.warning > 0 && value.slow > value.warning
}
function loadThresholds(): Thresholds {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || 'null')
    if (validThresholds(saved)) return saved
  } catch { /* Storage may be disabled. */ }
  return { ...defaults }
}
const thresholds = ref(loadThresholds())
const draft = ref<Thresholds | null>(null)
function editThresholds() {
  draft.value = { ...thresholds.value }
}
function saveThresholds() {
  if (!draft.value || !validThresholds(draft.value)) return
  thresholds.value = draft.value
  draft.value = null
  try {
    localStorage.setItem(storageKey, JSON.stringify(thresholds.value))
  } catch {
    msg.warning(t('groupPing.notStored'))
  }
}
const legend = computed(() => [
  { tone: 'reply', label: `< ${thresholds.value.warning} ms` },
  { tone: 'warn', label: `${thresholds.value.warning}–${thresholds.value.slow} ms` },
  { tone: 'slow', label: `> ${thresholds.value.slow} ms` },
  { tone: 'silent', label: t('groupPing.silent') },
  { tone: 'error', label: t('groupPing.error') },
])
function latencyTone(ms: number) {
  return ms > thresholds.value.slow ? 'slow' : ms >= thresholds.value.warning ? 'warn' : 'reply'
}
const cells = computed(() => {
  if (!validBase.value || (!remote.value && !privateBase.value)) return []
  const from = first.value
  const to = last.value
  if (!from || !to) return []
  return Array.from({ length: to - from + 1 }, (_, i) => {
    const octet = from + i
    const ip = base.value + '.' + octet
    const result = results.value[i]
    const state = result?.state ?? 'pending'
    const ms = result?.latencyMs
    const delay = ms == null ? '' : ms < 1 ? '<1' : String(Number(ms.toFixed(2)))
    const tone = ms == null ? state : latencyTone(ms)
    const title = [ip, t('groupPing.' + state), delay && delay + ' ms', t('common.copy')].filter(Boolean).join(' · ')
    return { octet, ip, state, ms, delay, tone, title, mac: result?.mac ?? '' }
  })
})

const sortedRows = computed(() => {
  const { key, order } = sortBy.value
  const direction = order === TableV2SortOrder.ASC ? 1 : -1
  if (key === 'ip') return direction === 1 ? cells.value : cells.value.slice().reverse()
  return cells.value.slice().sort((a, b) => {
    if (a.ms == null || b.ms == null) return Number(a.ms == null) - Number(b.ms == null)
    return direction * (a.ms - b.ms)
  })
})

watch([base, first, last], () => { localResults.value = [] })
watch([location, base, first, last], () => { sshResults.value = [] })

onMounted(async () => {
  try {
    ranges.value = await LocalPingRanges()
    if (ranges.value.length) selectRange(ranges.value[0])
  } catch (err) {
    msg.error(String(err))
  } finally {
    loading.value = false
  }
})

// Ignore a late batch after stop, including when another run already started.
let generation = 0
// Keep the original Wails promise so cancellation reaches the Go call context.
let activeCall: ReturnType<typeof Ping> | undefined
function stop() {
  generation++
  const call = activeCall
  activeCall = undefined
  running.value = false
  void call?.cancel?.()
}
onUnmounted(stop)

async function start() {
  if (running.value || !cells.value.length) return
  const run = ++generation
  const connId = location.value
  running.value = true
  try {
    if (remote.value) {
      const cred = await resolveRemoteCaptureCredentials(connId)
      if (!cred || run !== generation) return
      sshResults.value = []
      for (let n = first.value; n <= last.value; n += 32) {
        activeCall = Ping(connId, base.value, n, Math.min(n + 31, last.value), cred.user, cred.password)
        const batch = await activeCall
        if (run !== generation) return
        sshResults.value.push(...batch)
      }
      return
    }
    localResults.value = []
    for (let n = first.value; n <= last.value; n += 32) {
      activeCall = Ping(connId, base.value, n, Math.min(n + 31, last.value), '', '')
      const batch = await activeCall
      if (run !== generation) return
      localResults.value.push(...batch)
    }
  } catch (err) {
    if (run !== generation) return
    if (remote.value) {
      sshResults.value = [{ state: 'error' }]
      if (/unable to authenticate|authentication failed|no supported methods/i.test(String(err))) {
        invalidRemoteCaptureCredentials(connId)
      }
    }
    msg.error(String(err))
  } finally {
    if (run === generation) {
      activeCall = undefined
      running.value = false
    }
  }
}

async function exportCsv() {
  const rows = cells.value.map(c => [c.ip, c.mac, t('groupPing.' + c.state), c.delay])
  const csv = [headers.value, ...rows].map(row =>
    row.map(value => '"' + value.replace(/"/g, '""') + '"').join(',')
  ).join('\r\n')
  await saveScanCsv('ping_' + base.value + '_' + Date.now() + '.csv', '\uFEFF' + csv, t)
}

async function copy(value: string) {
  if (await writeClipboard(value)) msg.success(t('common.copied'))
  else msg.error(t('tools.copyFailed'))
}
</script>

<style scoped src="./scanControls.css"></style>
<style scoped>
.ping-spinner { animation: spin 1s linear infinite; margin-right: 0.375rem; }
.ping-table { height: 50vh; }
.ping-table :deep(.el-table-v2) {
  --el-table-border: 1px solid var(--border-subtle);
  border: var(--el-table-border);
  font-size: 0.75rem;
}
.ping-table :deep(.el-table-v2__row-cell),
.ping-table :deep(.el-table-v2__header-cell) { border-right: 1px solid var(--border-subtle); }
.ping-table :deep(.el-tag), .ping-table :deep(.el-table-v2__row) { transition: none; }
.thresholds .el-input-number { width: 6rem; }
.thresholds .el-button + .el-button { margin-left: 0; }
.remote-host-select { width: 12.5rem; }
.address { display: flex; align-items: center; gap: 0.375rem; max-width: 100%; }
.host-input { width: 10rem; min-width: 0; }
.host-input :deep(.el-autocomplete) { width: 100%; }
.address .octet-range { flex: 0 0 5.5rem; }
.host-input :deep(.el-input__inner), .grid .el-button { font-family: var(--font-mono); }
.form-hint { margin: 0.5rem 0.75rem; }
.legend { display: flex; flex-wrap: wrap; gap: 0.75rem; padding: 0.5rem 0.75rem; }
.legend span { display: inline-flex; align-items: center; gap: 0.375rem; }
.legend i { width: 0.75rem; height: 0.75rem; border-radius: var(--radius-sm); }
.grid {
  display: grid;
  grid-template-columns: repeat(v-bind(columns), minmax(2.25rem, 1fr));
  gap: 0.25rem;
  padding: 0.5rem 0.75rem;
  max-height: 56vh;
  overflow: auto;
}
.grid .el-button { margin: 0; padding-inline: 0 !important; }
.reply { --ping-color: var(--success); --ping-text: var(--bg-base); }
.warn { --ping-color: #facc15; --ping-text: #101010; }
.slow { --ping-color: var(--error); --ping-text: var(--bg-base); }
.silent { --ping-color: var(--bg-active); --ping-text: var(--text-secondary); }
.error { --ping-color: var(--error-subtle); --ping-text: var(--error); --ping-border: var(--error); }
.pending { --ping-color: transparent; }
.grid .el-button, .legend i, .ping-status, .latency {
  background-color: var(--ping-color);
  color: var(--ping-text, var(--text-secondary));
  border: 1px solid var(--ping-border, var(--ping-color));
}
.grid .pending, .ping-status.pending { border-color: var(--border-subtle); }
.grid .el-button:hover, .grid .el-button:focus-visible { outline: 2px solid var(--accent); }
.latency { font-family: var(--font-mono); }
</style>
