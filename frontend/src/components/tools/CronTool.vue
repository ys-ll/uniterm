<template>
  <div class="pane">
    <div class="pane-toolbar">
      <el-input
        v-model="expr"
        class="mono-input"
        style="flex: 1"
        :placeholder="t('tools.cronInputPlaceholder')"
        clearable
      />
      <el-button size="small" :disabled="!expr.trim()" @click="copy(expr.trim())">
        {{ t('common.copy') }}
      </el-button>
    </div>

    <div v-if="error" class="error-line">{{ error }}</div>
    <span class="pane-label">{{ t('tools.cronSchedule') }}</span>
    <div class="cron-fields">
      <div class="cron-field">
        <span class="pane-label">{{ t('tools.cronMinute') }}</span>
                <el-radio-group v-model="minute.mode" size="small" @change="syncFromForm">
          <el-radio-button value="any">{{ t('tools.cronAny') }}</el-radio-button>
          <el-radio-button value="step">{{ t('tools.cronStep') }}</el-radio-button>
          <el-radio-button value="specific">{{ t('tools.cronSpecific') }}</el-radio-button>
        </el-radio-group>
        <el-input-number
          v-if="minute.mode === 'step'"
          v-model="minute.step"
          :min="1"
          :max="59"
          size="small"
          @change="syncFromForm"
        />
        <el-select
          v-else-if="minute.mode === 'specific'"
          v-model="minute.values"
          multiple
          size="small"
          :placeholder="t('tools.cronSpecific')"
          @change="syncFromForm"
        >
          <el-option v-for="m in MINUTES" :key="m" :label="pad2(m)" :value="m" />
        </el-select>
      </div>

      <div class="cron-field">
        <span class="pane-label">{{ t('tools.cronHour') }}</span>
                <el-radio-group v-model="hour.mode" size="small" @change="syncFromForm">
          <el-radio-button value="any">{{ t('tools.cronAny') }}</el-radio-button>
          <el-radio-button value="step">{{ t('tools.cronStep') }}</el-radio-button>
          <el-radio-button value="specific">{{ t('tools.cronSpecific') }}</el-radio-button>
        </el-radio-group>
        <el-input-number
          v-if="hour.mode === 'step'"
          v-model="hour.step"
          :min="1"
          :max="23"
          size="small"
          @change="syncFromForm"
        />
        <el-select
          v-else-if="hour.mode === 'specific'"
          v-model="hour.values"
          multiple
          size="small"
          :placeholder="t('tools.cronSpecific')"
          @change="syncFromForm"
        >
          <el-option v-for="h in HOURS" :key="h" :label="pad2(h)" :value="h" />
        </el-select>
      </div>

      <div class="cron-field">
        <span class="pane-label">{{ t('tools.cronDay') }}</span>
                <el-radio-group v-model="day.mode" size="small" @change="syncFromForm">
          <el-radio-button value="any">{{ t('tools.cronAny') }}</el-radio-button>
          <el-radio-button value="step">{{ t('tools.cronStep') }}</el-radio-button>
          <el-radio-button value="specific">{{ t('tools.cronSpecific') }}</el-radio-button>
        </el-radio-group>
        <el-input-number
          v-if="day.mode === 'step'"
          v-model="day.step"
          :min="1"
          :max="31"
          size="small"
          @change="syncFromForm"
        />
        <el-select
          v-else-if="day.mode === 'specific'"
          v-model="day.values"
          multiple
          size="small"
          :placeholder="t('tools.cronSpecific')"
          @change="syncFromForm"
        >
          <el-option v-for="d in DAYS" :key="d" :label="String(d)" :value="d" />
        </el-select>
      </div>

      <div class="cron-field">
        <span class="pane-label">{{ t('tools.cronMonth') }}</span>
                <el-radio-group v-model="month.mode" size="small" @change="syncFromForm">
          <el-radio-button value="any">{{ t('tools.cronAny') }}</el-radio-button>
          <el-radio-button value="step">{{ t('tools.cronStep') }}</el-radio-button>
          <el-radio-button value="specific">{{ t('tools.cronSpecific') }}</el-radio-button>
        </el-radio-group>
        <el-input-number
          v-if="month.mode === 'step'"
          v-model="month.step"
          :min="1"
          :max="12"
          size="small"
          @change="syncFromForm"
        />
        <el-select
          v-else-if="month.mode === 'specific'"
          v-model="month.values"
          multiple
          size="small"
          :placeholder="t('tools.cronSpecific')"
          @change="syncFromForm"
        >
          <el-option v-for="m in MONTHS" :key="m" :label="String(m)" :value="m" />
        </el-select>
      </div>

      <div class="cron-field">
        <span class="pane-label">{{ t('tools.cronWeekdays') }}</span>
                <el-radio-group v-model="weekday.mode" size="small" @change="syncFromForm">
          <el-radio-button value="any">{{ t('tools.cronAny') }}</el-radio-button>
          <el-radio-button value="step">{{ t('tools.cronStep') }}</el-radio-button>
          <el-radio-button value="specific">{{ t('tools.cronSpecific') }}</el-radio-button>
        </el-radio-group>
        <el-input-number
          v-if="weekday.mode === 'step'"
          v-model="weekday.step"
          :min="1"
          :max="6"
          size="small"
          @change="syncFromForm"
        />
        <el-select
          v-if="weekday.mode === 'specific'"
          v-model="weekday.values"
          multiple
          size="small"
          :placeholder="t('tools.cronSpecific')"
          @change="syncFromForm"
        >
          <el-option v-for="d in WEEKDAY_ORDER" :key="d" :label="weekdayLabels[d]" :value="d" />
        </el-select>
      </div>
    </div>

    <template v-if="!error && expr.trim()">
      <span class="pane-label">{{ t('tools.cronDesc') }}</span>
      <ToolResultRow :value="description" :copyable="false" />
      <span class="pane-label">{{ t('tools.cronNextRuns') }}</span>
      <div class="hash-list">
        <ToolResultRow
          v-for="(run, i) in nextRuns"
          :key="i"
          :label="`#${i + 1}`"
          :value="run"
          :copyable="false"
        />
      </div>
    </template>

    <div class="cron-help">
      <span class="pane-label">{{ t('tools.cronExplainTitle') }}</span>
      <ToolCodeBlock variant="help">{{ t('tools.cronExplain') }}</ToolCodeBlock>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { CronNextRuns } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { useCopyText } from '../../composables/useCopyText'
import ToolResultRow from './common/ToolResultRow.vue'
import ToolCodeBlock from './common/ToolCodeBlock.vue'
import cronstrue from 'cronstrue'
import 'cronstrue/locales/zh_CN'

const { t, locale } = useI18n()
const copy = useCopyText()

// --- Generator state (five fields) ---
type FieldMode = 'any' | 'step' | 'specific'

interface CronFieldState {
  mode: FieldMode
  step: number
  values: number[]
}

const HOURS = Array.from({ length: 24 }, (_, i) => i)
const MINUTES = Array.from({ length: 60 }, (_, i) => i)
const DAYS = Array.from({ length: 31 }, (_, i) => i + 1)
const MONTHS = Array.from({ length: 12 }, (_, i) => i + 1)
// Monday first; 0 is Sunday to match standard cron weekday numbering.
const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0]

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

function clampInt(value: unknown, min: number, max: number, fallback: number): number {
  const n = Number(value)
  if (!Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, Math.round(n)))
}

const minute = reactive<CronFieldState>({ mode: 'any', step: 5, values: [0] })
const hour = reactive<CronFieldState>({ mode: 'any', step: 2, values: [0] })
const day = reactive<CronFieldState>({ mode: 'any', step: 2, values: [1] })
const month = reactive<CronFieldState>({ mode: 'any', step: 2, values: [1] })
const weekday = reactive<CronFieldState>({ mode: 'any', step: 2, values: [1] })

const weekdayLabels = computed(() => {
  const fallback = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
  try {
    const fmt = new Intl.DateTimeFormat(locale.value, { weekday: 'short' })
    // 2024-01-07 is a Sunday.
    return fallback.map((_, d) => fmt.format(new Date(2024, 0, 7 + d)))
  } catch {
    return fallback
  }
})

function fieldExpr(field: CronFieldState, max: number): string {
  if (field.mode === 'any') return '*'
  if (field.mode === 'step') return `*/${clampInt(field.step, 1, max, 1)}`
  const values = [...field.values]
    .filter(v => Number.isFinite(v))
    .sort((a, b) => a - b)
  if (!values.length) return '*'
  return values.join(',')
}

const generatedExpr = computed(() => [
  fieldExpr(minute, 59),
  fieldExpr(hour, 23),
  fieldExpr(day, 31),
  fieldExpr(month, 12),
  fieldExpr(weekday, 6),
].join(' '))

// --- Expression <-> form synchronization ---
interface ParsedField {
  mode: FieldMode
  step?: number
  values?: number[]
}

const MONTH_NAMES: Record<string, number> = {
  jan: 1, feb: 2, mar: 3, apr: 4, may: 5, jun: 6,
  jul: 7, aug: 8, sep: 9, oct: 10, nov: 11, dec: 12,
}
const DOW_NAMES: Record<string, number> = {
  sun: 0, mon: 1, tue: 2, wed: 3, thu: 4, fri: 5, sat: 6,
}

function parseCronValue(raw: string, names?: Record<string, number>): number | null {
  const text = raw.trim().toLowerCase()
  if (!text) return null
  if (names && text in names) return names[text]
  if (!/^\d+$/.test(text)) return null
  return Number(text)
}

function parseCronField(raw: string, min: number, max: number, allowStep: boolean, names?: Record<string, number>): ParsedField | null {
  const text = raw.trim().toLowerCase()
  if (!text) return null
  if (text === '*' || text === '?') return { mode: 'any' }
  if (allowStep) {
    const stepOnly = /^\*\/(\d+)$/.exec(text)
    if (stepOnly) {
      const n = Number(stepOnly[1])
      if (!Number.isInteger(n) || n < 1) return null
      if (n <= max) return { mode: 'step', step: n }
    }
  }
  const values = new Set<number>()
  for (const part of text.split(',')) {
    const item = part.trim()
    if (!item) return null
    const slash = item.split('/')
    if (slash.length > 2) return null
    let step = 1
    if (slash.length === 2) {
      if (!/^\d+$/.test(slash[1])) return null
      step = Number(slash[1])
      if (!Number.isInteger(step) || step < 1) return null
    }
    const base = slash[0]
    let from: number | null
    let to: number | null
    if (base === '*' || base === '?') {
      from = min
      to = max
    } else {
      const dash = base.split('-')
      if (dash.length > 2) return null
      from = parseCronValue(dash[0], names)
      if (from === null) return null
      if (dash.length === 2) {
        to = parseCronValue(dash[1], names)
        if (to === null) return null
      } else {
        // "N/step" means N..max/step, matching the standard cron parser.
        to = slash.length === 2 ? max : from
      }
    }
    if (from === null || to === null || from < min || to > max || from > to) return null
    for (let v = from; v <= to; v += step) values.add(v)
  }
  if (!values.size) return null
  const sorted = [...values].sort((a, b) => a - b)
  if (sorted.length === max - min + 1 && sorted[0] === min && sorted[sorted.length - 1] === max) {
    return { mode: 'any' }
  }
  return { mode: 'specific', values: sorted }
}

function applyParsedField(target: CronFieldState, parsed: ParsedField) {
  target.mode = parsed.mode
  if (parsed.step !== undefined) target.step = parsed.step
  if (parsed.values !== undefined) target.values = parsed.values
}

const expr = ref(generatedExpr.value)

function applyExpression(value: string): boolean {
  const parts = value.trim().split(/\s+/)
  if (parts.length !== 5) return false
  const m = parseCronField(parts[0], 0, 59, true)
  const h = parseCronField(parts[1], 0, 23, true)
  const d = parseCronField(parts[2], 1, 31, true)
  const mo = parseCronField(parts[3], 1, 12, true, MONTH_NAMES)
  const w = parseCronField(parts[4], 0, 6, true, DOW_NAMES)
  if (!m || !h || !d || !mo || !w) return false
  applyParsedField(minute, m)
  applyParsedField(hour, h)
  applyParsedField(day, d)
  applyParsedField(month, mo)
  applyParsedField(weekday, w)
  return true
}

function syncFromForm() {
  const next = generatedExpr.value
  if (expr.value !== next) expr.value = next
}

watch(expr, (value) => {
  applyExpression(value)
})

// --- Parse / preview ---
function describeCron(value: string): string {
  const trimmed = value.trim()
  if (!trimmed) return ''
  try {
    const zh = locale.value.toLowerCase().startsWith('zh')
    return cronstrue.toString(trimmed, zh ? { locale: 'zh_CN' } : undefined)
  } catch {
    return '—'
  }
}

const description = computed(() => describeCron(expr.value))

const error = computed(() => {
  if (!expr.value.trim()) return ''
  if (!description.value || description.value === '—') return t('tools.cronInvalid')
  return ''
})

const nextRuns = ref<string[]>([])
let timer: ReturnType<typeof setTimeout> | null = null
watch(expr, (value) => {
  if (timer) clearTimeout(timer)
  timer = setTimeout(async () => {
    const trimmed = value.trim()
    if (!trimmed || error.value) {
      nextRuns.value = []
      return
    }
    try {
      nextRuns.value = await CronNextRuns(trimmed, 5)
    } catch {
      nextRuns.value = []
    }
  }, 200)
}, { immediate: true })

onUnmounted(() => {
  if (timer) clearTimeout(timer)
})
</script>
