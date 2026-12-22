<template>
  <div class="pane ts-root">
    <div class="pane-toolbar ts-toolbar">
      <el-radio-group v-model="mode" size="small">
        <el-radio-button value="convert">{{ t('tools.tsModeConvert') }}</el-radio-button>
        <el-radio-button value="now">{{ t('tools.tsModeNow') }}</el-radio-button>
        <el-radio-button value="calc">{{ t('tools.tsModeCalc') }}</el-radio-button>
        <el-radio-button value="format">{{ t('tools.tsModeFormat') }}</el-radio-button>
      </el-radio-group>
      <span class="ts-spacer"></span>
      <span class="ts-field-label">{{ t('tools.tsTimeZone') }}</span>
      <el-select
        v-model="zone"
        size="small"
        class="ts-zone"
        filterable
        :fit-input-width="false"
        :filter-method="onZoneFilter"
        @visible-change="onZoneVisibleChange"
      >
        <el-option v-for="opt in filteredZoneOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
      </el-select>
      <span class="ts-field-label">{{ t('tools.tsPrecision') }}</span>
      <el-radio-group v-model="precision" size="small">
        <el-radio-button v-for="opt in precisionOptions" :key="opt.value" :value="opt.value">
          {{ opt.label }}
        </el-radio-button>
      </el-radio-group>
      <el-button size="small" :disabled="!copyText" @click="copy(copyText)">{{ t('tools.copyAll') }}</el-button>
    </div>

    <!-- Convert: timestamp or date in, all representations out. -->
    <template v-if="mode === 'convert'">
      <div class="pane-subtoolbar ts-input-bar">
        <el-input
          v-model="convertInput"
          class="mono-input"
          style="flex: 1"
          :placeholder="t('tools.timestampInputPlaceholder')"
          clearable
        />
        <el-date-picker
          v-model="pickedDate"
          type="datetime"
          size="small"
          class="ts-date-picker"
          :placeholder="t('tools.pickDate')"
          value-format="YYYY-MM-DD HH:mm:ss"
          @change="onPickDate"
        />
        <el-button size="small" @click="fillNow">{{ t('tools.now') }}</el-button>
      </div>
      <div v-if="convertError" class="error-line">{{ convertError }}</div>
      <div v-else-if="resultRows.length" class="hash-list ts-rows">
        <div v-for="row in resultRows" :key="row.label" class="hash-row" :class="{ 'ts-primary': row.key === precision }">
          <span class="hash-name">{{ row.label }}</span>
          <span class="hash-value">{{ row.value }}</span>
          <el-button size="small" :title="t('tools.reuse')" @click="reuse(row.reuse)">{{ t('tools.reuse') }}</el-button>
          <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
        </div>
      </div>
      <div v-else class="ts-empty">{{ t('tools.tsEmptyHint') }}</div>
    </template>

    <!-- Now: a live clock with the same output set. -->
    <template v-else-if="mode === 'now'">
      <div class="ts-clock-card">
        <div class="ts-clock-caption">
          <span class="ts-live-dot"></span>
          {{ t('tools.tsLiveClock') }}
        </div>
        <div class="ts-clock mono">{{ nowRows.formatted }}</div>
        <div class="ts-clock-meta">{{ nowRows.utc }} · {{ zoneLabel }}</div>
      </div>
      <div class="hash-list ts-rows">
        <div v-for="row in rowsFor(nowRows)" :key="row.label" class="hash-row" :class="{ 'ts-primary': row.key === precision }">
          <span class="hash-name">{{ row.label }}</span>
          <span class="hash-value">{{ row.value }}</span>
          <el-button size="small" :title="t('tools.tsUseAsInput')" @click="reuse(row.reuse)">{{ t('tools.tsUseAsInput') }}</el-button>
          <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
        </div>
      </div>
    </template>

    <!-- Calc: base time plus/minus a compound duration. -->
    <template v-else-if="mode === 'calc'">
      <div class="pane-subtoolbar ts-input-bar">
        <el-input
          v-model="calcInput"
          class="mono-input"
          style="flex: 1"
          :placeholder="t('tools.tsBaseInput')"
          clearable
        />
        <el-radio-group v-model="sign" size="small">
          <el-radio-button :value="-1">−</el-radio-button>
          <el-radio-button :value="1">+</el-radio-button>
        </el-radio-group>
        <el-input-number v-model="delta.days" :min="0" :max="999999" size="small" class="ts-delta-field" />
        <span class="ts-field-label">{{ t('tools.tsDays') }}</span>
        <el-input-number v-model="delta.hours" :min="0" :max="999999" size="small" class="ts-delta-field" />
        <span class="ts-field-label">{{ t('tools.tsHours') }}</span>
        <el-input-number v-model="delta.minutes" :min="0" :max="999999" size="small" class="ts-delta-field" />
        <span class="ts-field-label">{{ t('tools.tsMinutes') }}</span>
        <el-input-number v-model="delta.seconds" :min="0" :max="999999" size="small" class="ts-delta-field" />
        <span class="ts-field-label">{{ t('tools.tsSeconds') }}</span>
      </div>
      <div v-if="calcError" class="error-line">{{ calcError }}</div>
      <div v-else class="hash-list ts-rows">
        <div v-for="row in rowsFor(calcRows)" :key="row.label" class="hash-row" :class="{ 'ts-primary': row.key === precision }">
          <span class="hash-name">{{ row.label }}</span>
          <span class="hash-value">{{ row.value }}</span>
          <el-button size="small" :title="t('tools.tsUseAsInput')" @click="reuse(row.reuse)">{{ t('tools.tsUseAsInput') }}</el-button>
          <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
        </div>
      </div>
    </template>

    <!-- Format: custom template preview. -->
    <template v-else>
      <div class="pane-subtoolbar ts-input-bar">
        <el-input
          v-model="formatInput"
          class="mono-input"
          style="flex: 1"
          :placeholder="t('tools.timestampInputPlaceholder')"
          clearable
        />
        <el-button size="small" @click="fillNow">{{ t('tools.now') }}</el-button>
      </div>
      <div class="ts-pattern-bar">
        <span class="ts-field-label">{{ t('tools.tsPattern') }}</span>
        <el-input v-model="pattern" class="mono-input ts-pattern-input" size="small" :placeholder="DEFAULT_PATTERN" />
        <span class="ts-token-hint">YYYY · MM · DD · HH · mm · ss · SSS · ddd</span>
      </div>
      <div v-if="formatError" class="error-line">{{ formatError }}</div>
      <div v-else class="ts-format-preview">
        <span class="pane-label">{{ t('tools.tsFormatted') }}</span>
        <span class="ts-preview-value mono" :title="formatRows.custom">{{ formatRows.custom }}</span>
        <el-button size="small" @click="copy(formatRows.custom)">{{ t('common.copy') }}</el-button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'
import {
  addDuration,
  buildTimeZoneOptions,
  buildTimestampRows,
  DEFAULT_PATTERN,
  matchesTimeZoneQuery,
  parseTimestampValue,
  timestampRowReuse,
  type TimestampPrecision,
  type TimestampRowKey,
  type TimestampRows,
  type TimestampValue,
} from '../../utils/timestampFormat'

const { t, locale } = useI18n()
const copy = useCopyText()

type WorkbenchMode = 'convert' | 'now' | 'calc' | 'format'

const mode = ref<WorkbenchMode>('convert')
const zone = ref<string>('local')
const precision = ref<TimestampPrecision>('ms')
const convertInput = ref('')
const calcInput = ref('')
const formatInput = ref('')
const pickedDate = ref('')
const pattern = ref(DEFAULT_PATTERN)
const sign = ref<1 | -1>(1)
const delta = reactive({ days: 0, hours: 0, minutes: 0, seconds: 0 })
const nowMs = ref(Date.now())
let timer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  timer = setInterval(() => { nowMs.value = Date.now() }, 1000)
})
onUnmounted(() => {
  if (timer !== null) clearInterval(timer)
})

// Offsets are resolved against the moment the tool was opened; recomputing
// every second for ~400 zones would be wasteful and DST flips mid-session
// are not worth chasing.
const zoneOffsetBase = Date.now()
const zoneOptions = computed(() => buildTimeZoneOptions(zoneOffsetBase, t('tools.tsZoneLocal'), locale.value))
const zoneQuery = ref('')
const filteredZoneOptions = computed(() =>
  zoneQuery.value
    ? zoneOptions.value.filter(o => matchesTimeZoneQuery(o, zoneQuery.value))
    : zoneOptions.value
)
function onZoneFilter(query: string) {
  zoneQuery.value = query
}
function onZoneVisibleChange(visible: boolean) {
  if (!visible) zoneQuery.value = ''
}
const zoneLabel = computed(() => zoneOptions.value.find(o => o.value === zone.value)?.label ?? zone.value)
const precisionOptions = computed<{ value: TimestampPrecision; label: string }[]>(() => [
  { value: 's', label: t('tools.tsPrecisionSecond') },
  { value: 'ms', label: t('tools.tsPrecisionMilli') },
  { value: 'us', label: t('tools.tsPrecisionMicro') },
  { value: 'ns', label: t('tools.tsPrecisionNano') },
])

function valueOf(raw: string): TimestampValue | null {
  return parseTimestampValue(raw, precision.value)
}

const convertValue = computed(() => valueOf(convertInput.value))
const calcValue = computed(() => valueOf(calcInput.value))
const formatValue = computed(() => valueOf(formatInput.value))
const nowValue = computed<TimestampValue>(() => ({
  ms: nowMs.value,
  nanos: BigInt(nowMs.value) * 1_000_000n,
}))

function errorFor(raw: string): string {
  return raw.trim() && !valueOf(raw) ? t('tools.invalidDate') : ''
}
const convertError = computed(() => errorFor(convertInput.value))
const calcError = computed(() => errorFor(calcInput.value))
const formatError = computed(() => errorFor(formatInput.value))

const convertRows = computed<TimestampRows>(() => buildTimestampRows(convertValue.value ?? nowValue.value, zone.value, pattern.value))
const calcRows = computed<TimestampRows>(() => {
  const base = calcValue.value ?? nowValue.value
  const ms = addDuration(base.ms, delta, sign.value)
  return buildTimestampRows({ ms, nanos: BigInt(ms) * 1_000_000n }, zone.value, pattern.value)
})
const nowRows = computed<TimestampRows>(() => buildTimestampRows(nowValue.value, zone.value, pattern.value))
const formatRows = computed<TimestampRows>(() => buildTimestampRows(formatValue.value ?? nowValue.value, zone.value, pattern.value))

interface ResultRow {
  key: TimestampRowKey
  label: string
  value: string
  reuse: string
}
function rowsFor(rows: TimestampRows): ResultRow[] {
  const row = (key: TimestampRowKey, label: string, value: string): ResultRow => ({
    key, label, value, reuse: timestampRowReuse(key, rows),
  })
  return [
    row('formatted', t('tools.tsFormatted'), rows.formatted),
    row('utc', t('tools.utcTime'), rows.utc),
    row('iso', 'ISO 8601', rows.iso),
    row('s', t('tools.unixSeconds'), rows.seconds),
    row('ms', t('tools.unixMillis'), rows.millis),
    row('us', t('tools.unixMicros'), rows.micros),
    row('ns', t('tools.unixNanos'), rows.nanos),
    row('custom', t('tools.tsCustom'), rows.custom),
  ]
}
const resultRows = computed(() => (convertValue.value ? rowsFor(convertRows.value) : []))

const activeRows = computed(() => {
  switch (mode.value) {
    case 'convert': return convertValue.value ? resultRows.value : []
    case 'now': return rowsFor(nowRows.value)
    case 'calc': return calcValue.value ? rowsFor(calcRows.value) : []
    case 'format': return formatValue.value ? rowsFor(formatRows.value).filter(r => r.key === 'custom') : []
  }
})
const copyText = computed(() => activeRows.value.map(r => `${r.label}: ${r.value}`).join('\n'))

function reuse(value: string) {
  convertInput.value = value
  pickedDate.value = ''
  mode.value = 'convert'
}

function nowText(): string {
  const ms = Date.now()
  switch (precision.value) {
    case 's': return String(Math.floor(ms / 1000))
    case 'us': return (BigInt(ms) * 1000n).toString()
    case 'ns': return (BigInt(ms) * 1_000_000n).toString()
    default: return String(ms)
  }
}
function fillNow() {
  if (mode.value === 'calc') calcInput.value = nowText()
  else if (mode.value === 'format') formatInput.value = nowText()
  else {
    convertInput.value = nowText()
    pickedDate.value = ''
  }
}
function onPickDate(v: string | null) {
  if (v) convertInput.value = v
}
</script>

<style scoped>
.ts-root {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  min-height: 0;
  overflow: auto;
}
.ts-toolbar {
  flex-wrap: wrap;
  row-gap: 0.375rem;
}
.ts-spacer {
  flex: 1;
}
.ts-field-label {
  color: var(--text-muted, #888);
  font-size: 0.75rem;
  white-space: nowrap;
}
.ts-zone {
  width: 14rem;
}
.ts-input-bar {
  flex-wrap: wrap;
  row-gap: 0.375rem;
}
.ts-date-picker {
  width: 11.5rem;
}
.ts-delta-field {
  width: 5.5rem;
}
.ts-rows {
  overflow: auto;
}
.ts-primary .hash-value {
  color: var(--accent, #409eff);
  font-weight: 600;
}
.ts-empty {
  color: var(--text-muted, #888);
  font-size: 0.8rem;
  padding: 0.75rem 0.25rem;
}
.ts-clock-card {
  border: 1px solid var(--border, #e4e7ed);
  border-radius: 0.5rem;
  padding: 0.75rem 1rem;
}
.ts-clock-caption {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  color: var(--text-muted, #888);
  font-size: 0.75rem;
}
.ts-live-dot {
  width: 0.4rem;
  height: 0.4rem;
  border-radius: 50%;
  background: var(--success, #67c23a);
}
.ts-clock {
  font-size: 1.5rem;
  margin-top: 0.25rem;
}
.ts-clock-meta {
  color: var(--text-muted, #888);
  font-size: 0.75rem;
  margin-top: 0.25rem;
}
.ts-pattern-bar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.ts-pattern-input {
  width: 18rem;
}
.ts-token-hint {
  color: var(--text-muted, #888);
  font-size: 0.75rem;
}
.ts-format-preview {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  border: 1px solid var(--border, #e4e7ed);
  border-radius: 0.5rem;
  padding: 0.625rem 0.75rem;
}
.ts-preview-value {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
