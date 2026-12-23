<template>
  <div class="dtp-root" :class="{ 'has-value': !!modelValue }">
    <button
      ref="triggerEl"
      type="button"
      class="dtp-trigger"
      :class="{ 'is-empty': !modelValue }"
      :title="modelValue || placeholder"
      @click.stop="togglePicker"
    >
      <CalendarDays class="dtp-icon" size="0.8125rem" />
      <span class="dtp-text">{{ modelValue || placeholder }}</span>
    </button>
    <button
      v-if="modelValue"
      type="button"
      class="dtp-clear"
      :aria-label="t('common.close')"
      @click.stop="clearValue"
    >
      <X size="0.6875rem" />
    </button>

    <Menu ref="menuRef" v-model:visible="menuVisible" align="start">
      <div class="dtp-panel">
        <div class="dtp-header">
          <template v-if="viewMode === 'day'">
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Previous year" @click="shiftYear(-1)">
                <ChevronsLeft size="0.875rem" />
              </button>
              <button type="button" class="dtp-nav-btn" aria-label="Previous month" @click="shiftMonth(-1)">
                <ChevronLeft size="0.875rem" />
              </button>
            </div>
            <button type="button" class="dtp-title dtp-title-btn" @click.stop="viewMode = 'month'">
              {{ monthTitle }}
            </button>
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Next month" @click="shiftMonth(1)">
                <ChevronRight size="0.875rem" />
              </button>
              <button type="button" class="dtp-nav-btn" aria-label="Next year" @click="shiftYear(1)">
                <ChevronsRight size="0.875rem" />
              </button>
            </div>
          </template>
          <template v-else-if="viewMode === 'month'">
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Previous year" @click="shiftYear(-1)">
                <ChevronsLeft size="0.875rem" />
              </button>
            </div>
            <button type="button" class="dtp-title dtp-title-btn" @click.stop="viewMode = 'year'">
              {{ yearTitle }}
            </button>
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Next year" @click="shiftYear(1)">
                <ChevronsRight size="0.875rem" />
              </button>
            </div>
          </template>
          <template v-else>
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Previous decade" @click="shiftDecade(-1)">
                <ChevronsLeft size="0.875rem" />
              </button>
            </div>
            <span class="dtp-title">{{ decadeTitle }}</span>
            <div class="dtp-nav-group">
              <button type="button" class="dtp-nav-btn" aria-label="Next decade" @click="shiftDecade(1)">
                <ChevronsRight size="0.875rem" />
              </button>
            </div>
          </template>
        </div>

        <template v-if="viewMode === 'day'">
          <div class="dtp-weekdays">
            <span v-for="(label, index) in weekdayLabels" :key="index">{{ label }}</span>
          </div>
          <div class="dtp-days">
            <button
              v-for="cell in days"
              :key="cell.key"
              type="button"
              class="dtp-day"
              :class="{
                'is-other': !cell.inMonth,
                'is-today': cell.isToday,
                'is-selected': cell.isSelected,
              }"
              @click="selectDay(cell)"
            >
              {{ cell.day }}
            </button>
          </div>
        </template>
        <div v-else-if="viewMode === 'month'" class="dtp-grid dtp-months">
          <button
            v-for="(label, index) in monthLabels"
            :key="index"
            type="button"
            class="dtp-cell"
            :class="{ 'is-today': isTodayMonth(index), 'is-selected': index === viewMonth }"
            @click.stop="selectMonth(index)"
          >
            {{ label }}
          </button>
        </div>
        <div v-else class="dtp-grid dtp-years">
          <button
            v-for="year in years"
            :key="year"
            type="button"
            class="dtp-cell"
            :class="{ 'is-today': year === currentYear, 'is-selected': year === viewYear }"
            @click.stop="selectYear(year)"
          >
            {{ year }}
          </button>
        </div>

        <div class="dtp-time">
          <input
            class="dtp-time-input"
            type="text"
            inputmode="numeric"
            maxlength="2"
            :value="pad2(draft.hour)"
            :aria-label="t('tools.tsHours')"
            @focus="selectInput"
            @change="setTimePart('hour', $event)"
            @keydown.up.prevent="stepTime('hour', 1)"
            @keydown.down.prevent="stepTime('hour', -1)"
            @keydown.enter.prevent="commitTime('hour', $event)"
          />
          <span class="dtp-time-sep">:</span>
          <input
            class="dtp-time-input"
            type="text"
            inputmode="numeric"
            maxlength="2"
            :value="pad2(draft.minute)"
            :aria-label="t('tools.tsMinutes')"
            @focus="selectInput"
            @change="setTimePart('minute', $event)"
            @keydown.up.prevent="stepTime('minute', 1)"
            @keydown.down.prevent="stepTime('minute', -1)"
            @keydown.enter.prevent="commitTime('minute', $event)"
          />
          <span class="dtp-time-sep">:</span>
          <input
            class="dtp-time-input"
            type="text"
            inputmode="numeric"
            maxlength="2"
            :value="pad2(draft.second)"
            :aria-label="t('tools.tsSeconds')"
            @focus="selectInput"
            @change="setTimePart('second', $event)"
            @keydown.up.prevent="stepTime('second', 1)"
            @keydown.down.prevent="stepTime('second', -1)"
            @keydown.enter.prevent="commitTime('second', $event)"
          />
        </div>

        <div class="dtp-footer">
          <button type="button" class="dtp-link" @click="pickNow">{{ t('tools.now') }}</button>
          <button type="button" class="dtp-btn" @click="cancel">{{ t('common.cancel') }}</button>
          <button type="button" class="dtp-btn dtp-btn-primary" @click="confirm">{{ t('common.confirm') }}</button>
        </div>
      </div>
    </Menu>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
  X,
} from '@lucide/vue'
import Menu from './Menu.vue'
import { useI18n } from '../i18n'

// Lightweight datetime picker for the single date-picker use in the app.
// Emits the same `YYYY-MM-DD HH:mm:ss` string the old Element Plus picker
// produced, but renders its own calendar/time panel inside the shared Menu so
// it inherits the app theme and adds no extra component library to the bundle.
const props = withDefaults(defineProps<{
  modelValue?: string
  placeholder?: string
}>(), {
  modelValue: '',
  placeholder: '',
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'change', value: string): void
}>()

const { t, locale } = useI18n()

type TimePart = 'hour' | 'minute' | 'second'
type ViewMode = 'day' | 'month' | 'year'
interface Draft {
  year: number
  month: number
  day: number
  hour: number
  minute: number
  second: number
}
interface DayCell {
  key: string
  year: number
  month: number
  day: number
  inMonth: boolean
  isToday: boolean
  isSelected: boolean
}

const triggerEl = ref<HTMLButtonElement | null>(null)
const menuRef = ref<InstanceType<typeof Menu> | null>(null)
const menuVisible = ref(false)

const viewMode = ref<ViewMode>('day')
const viewYear = ref(new Date().getFullYear())
const viewMonth = ref(new Date().getMonth())
const draft = reactive<Draft>({
  year: new Date().getFullYear(),
  month: new Date().getMonth(),
  day: new Date().getDate(),
  hour: 0,
  minute: 0,
  second: 0,
})

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function parseModel(value: string): Draft | null {
  const match = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})$/.exec(value.trim())
  if (!match) return null
  const [year, month, day, hour, minute, second] = match.slice(1).map(Number)
  if (month < 1 || month > 12 || hour > 23 || minute > 59 || second > 59) return null
  if (day < 1 || day > new Date(year, month, 0).getDate()) return null
  return { year, month: month - 1, day, hour, minute, second }
}

function loadDraft() {
  const now = new Date()
  const parsed = parseModel(props.modelValue)
  const next: Draft = parsed ?? {
    year: now.getFullYear(),
    month: now.getMonth(),
    day: now.getDate(),
    hour: now.getHours(),
    minute: now.getMinutes(),
    second: now.getSeconds(),
  }
  Object.assign(draft, next)
  viewYear.value = next.year
  viewMonth.value = next.month
  viewMode.value = 'day'
}

const weekdayLabels = computed(() => {
  const formatter = new Intl.DateTimeFormat(locale.value, { weekday: 'narrow' })
  // 2024-01-01 is a Monday; labels follow the Monday-first calendar grid.
  return Array.from({ length: 7 }, (_, index) => formatter.format(new Date(2024, 0, 1 + index)))
})

const monthTitle = computed(() =>
  new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: 'long' })
    .format(new Date(viewYear.value, viewMonth.value, 1))
)

const yearTitle = computed(() =>
  new Intl.DateTimeFormat(locale.value, { year: 'numeric' })
    .format(new Date(viewYear.value, 0, 1))
)

const monthLabels = computed(() => {
  const formatter = new Intl.DateTimeFormat(locale.value, { month: 'short' })
  return Array.from({ length: 12 }, (_, month) => formatter.format(new Date(2024, month, 1)))
})

const decadeStart = computed(() => Math.floor(viewYear.value / 10) * 10)
const decadeTitle = computed(() => `${decadeStart.value} – ${decadeStart.value + 9}`)
const years = computed(() =>
  Array.from({ length: 10 }, (_, index) => decadeStart.value + index)
)
const currentYear = new Date().getFullYear()

function isTodayMonth(month: number): boolean {
  const today = new Date()
  return today.getFullYear() === viewYear.value && today.getMonth() === month
}

const days = computed<DayCell[]>(() => {
  const first = new Date(viewYear.value, viewMonth.value, 1)
  const offset = (first.getDay() + 6) % 7
  const today = new Date()
  const cells: DayCell[] = []
  for (let index = 0; index < 42; index++) {
    const date = new Date(viewYear.value, viewMonth.value, 1 - offset + index)
    const year = date.getFullYear()
    const month = date.getMonth()
    const day = date.getDate()
    cells.push({
      key: `${year}-${month}-${day}`,
      year,
      month,
      day,
      inMonth: year === viewYear.value && month === viewMonth.value,
      isToday: year === today.getFullYear() && month === today.getMonth() && day === today.getDate(),
      isSelected: year === draft.year && month === draft.month && day === draft.day,
    })
  }
  return cells
})

function shiftMonth(delta: number) {
  const total = viewYear.value * 12 + viewMonth.value + delta
  viewYear.value = Math.floor(total / 12)
  viewMonth.value = ((total % 12) + 12) % 12
}

function shiftYear(delta: number) {
  viewYear.value += delta
}

function shiftDecade(delta: number) {
  viewYear.value += delta * 10
}

function clampDraftDay() {
  const max = new Date(draft.year, draft.month + 1, 0).getDate()
  if (draft.day > max) draft.day = max
}

function selectMonth(month: number) {
  viewMonth.value = month
  draft.month = month
  draft.year = viewYear.value
  clampDraftDay()
  viewMode.value = 'day'
}

function selectYear(year: number) {
  viewYear.value = year
  draft.year = year
  clampDraftDay()
  viewMode.value = 'month'
}

function selectDay(cell: DayCell) {
  draft.year = cell.year
  draft.month = cell.month
  draft.day = cell.day
  if (!cell.inMonth) {
    viewYear.value = cell.year
    viewMonth.value = cell.month
  }
}

function maxFor(part: TimePart): number {
  return part === 'hour' ? 23 : 59
}

function normalizeTimePart(part: TimePart, raw: string): number {
  const digits = raw.replace(/\D/g, '')
  if (!digits) return 0
  return Math.min(maxFor(part), Math.max(0, Number.parseInt(digits, 10)))
}

function setTimePart(part: TimePart, event: Event) {
  const input = event.target as HTMLInputElement
  const value = normalizeTimePart(part, input.value)
  draft[part] = value
  input.value = pad2(value)
}

function stepTime(part: TimePart, delta: number) {
  const max = maxFor(part)
  draft[part] = (draft[part] + delta + max + 1) % (max + 1)
}

function commitTime(part: TimePart, event: KeyboardEvent) {
  setTimePart(part, event)
  confirm()
}

function selectInput(event: FocusEvent) {
  const input = event.target as HTMLInputElement
  input.select()
}

function formattedDraft(): string {
  return `${draft.year}-${pad2(draft.month + 1)}-${pad2(draft.day)} `
    + `${pad2(draft.hour)}:${pad2(draft.minute)}:${pad2(draft.second)}`
}

function commit(value: string) {
  emit('update:modelValue', value)
  emit('change', value)
  menuVisible.value = false
}

function confirm() {
  commit(formattedDraft())
}

function pickNow() {
  const now = new Date()
  Object.assign(draft, {
    year: now.getFullYear(),
    month: now.getMonth(),
    day: now.getDate(),
    hour: now.getHours(),
    minute: now.getMinutes(),
    second: now.getSeconds(),
  })
  commit(formattedDraft())
}

function cancel() {
  menuVisible.value = false
}

function clearValue() {
  emit('update:modelValue', '')
  emit('change', '')
  menuVisible.value = false
}

function togglePicker() {
  if (!menuVisible.value) loadDraft()
  if (triggerEl.value) menuRef.value?.toggle(triggerEl.value)
}
</script>

<style scoped>
.dtp-root {
  position: relative;
  display: inline-flex;
  align-items: center;
  min-width: 0;
  width: 100%;
}
.dtp-trigger {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  width: 100%;
  min-width: 0;
  height: 1.5rem;
  padding: 0 0.5rem;
  border: 1px solid var(--el-border-color, var(--border-subtle));
  border-radius: var(--radius-sm);
  background: var(--el-fill-color-blank, var(--bg-elevated));
  color: var(--text-primary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  text-align: left;
  cursor: pointer;
  outline: none;
}
.dtp-root.has-value .dtp-trigger {
  padding-right: 1.375rem;
}
.dtp-trigger:hover {
  border-color: var(--border-hover);
}
.dtp-trigger:focus-visible {
  border-color: var(--accent);
}
.dtp-trigger.is-empty {
  color: var(--text-disabled);
}
.dtp-icon {
  flex: none;
  color: var(--text-muted);
}
.dtp-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dtp-clear {
  position: absolute;
  right: 0.25rem;
  top: 50%;
  transform: translateY(-50%);
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1rem;
  height: 1rem;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}
.dtp-clear:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.dtp-panel {
  width: 15.5rem;
  padding: 0.25rem;
  color: var(--text-primary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  user-select: none;
}
.dtp-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.25rem;
  height: 1.75rem;
}
.dtp-nav-group {
  display: flex;
  align-items: center;
  gap: 0.0625rem;
}
.dtp-nav-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.375rem;
  height: 1.375rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
}
.dtp-nav-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.dtp-title {
  flex: 1;
  text-align: center;
  color: var(--text-primary);
  font-size: 0.75rem;
  font-weight: 500;
  white-space: nowrap;
}
.dtp-title-btn {
  padding: 0.125rem 0.375rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  font-family: var(--font-ui);
  cursor: pointer;
}
.dtp-title-btn:hover {
  background: var(--bg-hover);
}
.dtp-grid {
  display: grid;
  gap: 0.125rem;
  margin-top: 0.5rem;
}
.dtp-months {
  grid-template-columns: repeat(3, 1fr);
}
.dtp-years {
  grid-template-columns: repeat(5, 1fr);
}
.dtp-cell {
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  cursor: pointer;
}
.dtp-cell:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.dtp-cell.is-today {
  color: var(--accent);
  font-weight: 600;
}
.dtp-cell.is-selected,
.dtp-cell.is-selected:hover {
  background: var(--accent);
  color: var(--on-accent);
  font-weight: 600;
}
.dtp-weekdays,
.dtp-days {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  gap: 0.0625rem;
}
.dtp-weekdays {
  margin-top: 0.25rem;
  height: 1.375rem;
  align-items: center;
  color: var(--text-muted);
  font-size: 0.6875rem;
  text-align: center;
}
.dtp-days {
  margin-top: 0.125rem;
}
.dtp-day {
  height: 1.625rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  cursor: pointer;
}
.dtp-day:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.dtp-day.is-other {
  color: var(--text-disabled);
}
.dtp-day.is-today {
  color: var(--accent);
  font-weight: 600;
}
.dtp-day.is-selected,
.dtp-day.is-selected:hover {
  background: var(--accent);
  color: var(--on-accent);
  font-weight: 600;
}
.dtp-time {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
  margin-top: 0.5rem;
  padding-top: 0.5rem;
  border-top: 1px solid var(--border-subtle);
}
.dtp-time-input {
  width: 2rem;
  height: 1.5rem;
  padding: 0;
  border: 1px solid var(--el-border-color, var(--border-subtle));
  border-radius: var(--radius-sm);
  background: var(--el-fill-color-blank, var(--bg-elevated));
  color: var(--text-primary);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  text-align: center;
  outline: none;
}
.dtp-time-input:focus {
  border-color: var(--accent);
}
.dtp-time-sep {
  color: var(--text-muted);
  font-family: var(--font-mono);
}
.dtp-footer {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  margin-top: 0.5rem;
}
.dtp-link {
  margin-right: auto;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--accent);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  cursor: pointer;
}
.dtp-link:hover {
  text-decoration: underline;
}
.dtp-btn {
  height: 1.5rem;
  padding: 0 0.625rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  cursor: pointer;
}
.dtp-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.dtp-btn-primary {
  border-color: var(--accent);
  background: var(--accent);
  color: var(--on-accent);
}
.dtp-btn-primary:hover {
  background: var(--accent);
  color: var(--on-accent);
  filter: brightness(1.08);
}
</style>
