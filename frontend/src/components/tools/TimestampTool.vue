<template>
  <div class="pane">
    <div class="pane-toolbar">
      <el-input
        v-model="timeInput"
        class="mono-input"
        style="flex: 1"
        :placeholder="t('tools.timestampInputPlaceholder')"
        clearable
      />
      <el-date-picker
        v-model="pickedDate"
        type="datetime"
        size="small"
        style="width: 180px"
        :placeholder="t('tools.pickDate')"
        value-format="YYYY-MM-DD HH:mm:ss"
        @change="onPickDate"
      />
      <el-button size="small" @click="fillNow">{{ t('tools.now') }}</el-button>
    </div>
    <div v-if="error" class="error-line">{{ error }}</div>
    <template v-else-if="rows">
      <div class="hash-list">
        <div v-for="row in rows" :key="row.name" class="hash-row">
          <span class="hash-name">{{ row.name }}</span>
          <span class="hash-value">{{ row.value }}</span>
          <el-button size="small" :title="t('tools.reuse')" @click="timeInput = row.reuse">{{ t('tools.reuse') }}</el-button>
          <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'

const { t } = useI18n()
const copy = useCopyText()

const timeInput = ref('')
const pickedDate = ref('')

function fillNow() {
  timeInput.value = String(Math.floor(Date.now() / 1000))
}

function onPickDate(v: string | null) {
  if (v) timeInput.value = v
}

// Two-way input: bare Unix timestamps (s/ms, auto-detected by length) or date
// strings. Timezone-less dates are parsed in local time — the native Date
// parser would treat date-only strings as UTC and "YYYY-MM-DD HH:mm:ss" is
// not standardized across engines. Strings with an explicit timezone are
// standard ISO and safe to delegate to the native parser.
function parseDateInput(s: string): Date | null {
  if (/^\d+$/.test(s)) {
    if (/^\d{12}$/.test(s) || /^\d{13}$/.test(s)) return new Date(Number(s))
    if (/^\d{1,10}$/.test(s)) return new Date(Number(s) * 1000)
    return null
  }
  if (/[zZ]$/.test(s) || /[+-]\d{2}:?\d{2}$/.test(s)) {
    const tz = new Date(s)
    return Number.isNaN(tz.getTime()) ? null : tz
  }
  const m = s.match(/^(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[T ](\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d{1,3}))?)?)?$/)
  if (m) {
    const [, y, mo, d, h = '0', mi = '0', sec = '0', ms = ''] = m
    const date = new Date(Number(y), Number(mo) - 1, Number(d), Number(h), Number(mi), Number(sec), ms ? Number(ms.padEnd(3, '0')) : 0)
    // Reject rolled-over fields (e.g. month 13, Feb 30) as unparsable.
    if (Number.isNaN(date.getTime()) || date.getDate() !== Number(d) || date.getMonth() !== Number(mo) - 1) return null
    return date
  }
  const d = new Date(s)
  return Number.isNaN(d.getTime()) ? null : d
}

const parsedDate = computed<Date | null>(() => {
  const s = timeInput.value.trim()
  if (!s) return null
  return parseDateInput(s)
})

const error = computed(() => {
  if (!timeInput.value.trim()) return ''
  return parsedDate.value ? '' : t('tools.invalidDate')
})

const rows = computed(() => {
  const d = parsedDate.value
  if (!d) return null
  const pad = (n: number) => String(n).padStart(2, '0')
  const local = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
  const utc = `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`
  return [
    // "reuse" is the value fed back into the input for the reverse
    // conversion; the UTC row reuses its ISO form so the timezone is kept.
    { name: t('tools.localTime'), value: local, reuse: local },
    { name: t('tools.utcTime'), value: utc, reuse: d.toISOString() },
    { name: 'ISO 8601', value: d.toISOString(), reuse: d.toISOString() },
    { name: t('tools.unixSeconds'), value: String(Math.floor(d.getTime() / 1000)), reuse: String(Math.floor(d.getTime() / 1000)) },
    { name: t('tools.unixMillis'), value: String(d.getTime()), reuse: String(d.getTime()) },
  ]
})
</script>
