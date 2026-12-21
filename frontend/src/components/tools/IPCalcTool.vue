<template>
  <div class="pane">
    <div class="pane-toolbar">
      <span class="pane-label">{{ t('tools.ipcalc') }}</span>
    </div>

    <div class="pane-toolbar">
      <div class="toolbar-actions">
        <el-input
          v-model="ipInput"
          size="small"
          :placeholder="t('tools.ipcalcIp')"
          class="ipcalc-input ipcalc-ip"
          spellcheck="false"
        />
        <el-input
          v-model="maskInput"
          size="small"
          :placeholder="t('tools.ipcalcMask')"
          class="ipcalc-input ipcalc-mask"
          spellcheck="false"
        />
      </div>
    </div>

    <div v-if="error" class="error-line">{{ error }}</div>

    <template v-else>
      <template v-if="result">
        <span class="pane-label">{{ t('tools.ipcalcIpInfo') }}</span>
        <div class="hash-list">
          <div v-for="row in ipRows" :key="row.key" class="hash-row">
            <span class="hash-name">{{ row.label }}</span>
            <span class="hash-value">{{ row.value }}</span>
            <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
          </div>
        </div>

        <span class="pane-label">{{ t('tools.ipcalcMaskInfo') }}</span>
        <div class="hash-list">
          <div v-for="row in maskRows" :key="row.key" class="hash-row">
            <span class="hash-name">{{ row.label }}</span>
            <span class="hash-value">{{ row.value }}</span>
            <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
          </div>
        </div>

        <span class="pane-label">{{ t('tools.ipcalcNetworkInfo') }}</span>
        <div class="hash-list">
          <div v-for="row in networkRows" :key="row.key" class="hash-row">
            <span class="hash-name">{{ row.label }}</span>
            <span class="hash-value">{{ row.value }}</span>
            <el-button size="small" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'

const { t } = useI18n()
const copy = useCopyText()

const ipInput = ref('192.168.1.1')
const maskInput = ref('24')

interface CalcResult {
  ipLong: number
  prefix: number
  maskLong: number
  baseLong: number
  broadcastLong: number
  firstLong: number
  lastLong: number
  size: number
}

function ipv4ToLong(ip: string): number | null {
  const parts = ip.trim().split('.')
  if (parts.length !== 4) return null
  let value = 0
  for (const part of parts) {
    if (!/^\d{1,3}$/.test(part)) return null
    const n = Number(part)
    if (n < 0 || n > 255) return null
    value = (value << 8) | n
  }
  return value >>> 0
}

function longToIpv4(v: number): string {
  return `${(v >>> 24) & 0xff}.${(v >>> 16) & 0xff}.${(v >>> 8) & 0xff}.${v & 0xff}`
}

// Render a 32-bit value as a "dotted" representation with per-octet radix
// prefixes, matching the ctool style (e.g. 0x80.0x80.0x80.0x00 / 0b1000...).
function longToDotted(v: number, base: number, prefix: string, width: number): string {
  const octets: string[] = []
  for (let i = 3; i >= 0; i--) {
    const octet = (v >>> (i * 8)) & 0xff
    octets.push(prefix + octet.toString(base).padStart(width, '0'))
  }
  return octets.join('.')
}

function countLeadingOnes(v: number): number {
  let count = 0
  for (let i = 31; i >= 0; i--) {
    if ((v >>> i) & 1) count++
    else break
  }
  return count
}

// Parse a mask which may be a CIDR prefix (0-32), a dotted decimal mask, or a
// dotted octal/hex/binary representation. Returns the prefix length or null.
function maskToPrefix(mask: string): number | null {
  const m = mask.trim()
  if (/^\d{1,2}$/.test(m)) {
    const n = Number(m)
    return n >= 0 && n <= 32 ? n : null
  }
  if (m.includes('.')) {
    // Try dotted decimal / octal / hex / binary octets, each independently.
    const octets = m.split('.')
    if (octets.length !== 4) return null
    let maskLong = 0
    for (const oct of octets) {
      let n: number | null = null
      if (oct.startsWith('0b')) {
        n = parseInt(oct.slice(2), 2)
      } else if (oct.startsWith('0x')) {
        n = parseInt(oct.slice(2), 16)
      } else if (oct.startsWith('0') && oct.length > 1) {
        n = parseInt(oct.slice(1), 8)
      } else {
        n = Number(oct)
      }
      if (n === null || Number.isNaN(n) || n < 0 || n > 255) return null
      maskLong = (maskLong << 8) | n
    }
    maskLong >>>= 0
    // A valid mask is a run of 1s followed by 0s (e.g. 255.255.255.0).
    const p = countLeadingOnes(maskLong)
    const expected = (p === 0 ? 0 : (0xffffffff << (32 - p))) >>> 0
    if (expected !== maskLong) return null
    return p
  }
  return null
}

const parsedIp = computed<number | null>(() => ipv4ToLong(ipInput.value))
const parsedPrefix = computed<number | null>(() => maskToPrefix(maskInput.value))

const error = computed<string>(() => {
  if (parsedIp.value === null) return t('tools.ipcalcInvalidIp')
  if (parsedPrefix.value === null) return t('tools.ipcalcInvalidMask')
  return ''
})

const result = computed<CalcResult | null>(() => {
  const ipLong = parsedIp.value
  const prefix = parsedPrefix.value
  if (ipLong === null || prefix === null) return null
  const maskLong = (prefix === 0 ? 0 : (0xffffffff << (32 - prefix)) >>> 0)
  const baseLong = (ipLong & maskLong) >>> 0
  const broadcastLong = (ipLong | (~maskLong >>> 0)) >>> 0
  const size = Math.pow(2, 32 - prefix)
  const firstLong = prefix >= 31 ? baseLong : ((baseLong + 1) >>> 0)
  const lastLong = prefix >= 31 ? broadcastLong : ((broadcastLong - 1) >>> 0)
  return {
    ipLong,
    prefix,
    maskLong,
    baseLong,
    broadcastLong,
    firstLong,
    lastLong,
    size,
  }
})

const ipRows = computed(() => {
  const r = result.value
  if (!r) return []
  return [
    { key: 'dec', label: t('tools.ipcalcDecimal'), value: longToIpv4(r.ipLong) },
    { key: 'int', label: t('tools.ipcalcInt'), value: String(r.ipLong) },
    { key: 'hex', label: t('tools.ipcalcHex'), value: longToDotted(r.ipLong, 16, '0x', 2) },
    { key: 'bin', label: t('tools.ipcalcBinary'), value: longToDotted(r.ipLong, 2, '0b', 8) },
  ]
})

const maskRows = computed(() => {
  const r = result.value
  if (!r) return []
  return [
    { key: 'cidr', label: t('tools.ipcalcCidr'), value: String(r.prefix) },
    { key: 'dec', label: t('tools.ipcalcMaskDecimal'), value: longToIpv4(r.maskLong) },
    { key: 'int', label: t('tools.ipcalcMaskInt'), value: String(r.maskLong) },
    { key: 'hex', label: t('tools.ipcalcHex'), value: longToDotted(r.maskLong, 16, '0x', 2) },
    { key: 'bin', label: t('tools.ipcalcBinary'), value: longToDotted(r.maskLong, 2, '0b', 8) },
    { key: 'inv', label: t('tools.ipcalcInverseMask'), value: longToIpv4((~r.maskLong) >>> 0) },
  ]
})

const networkRows = computed(() => {
  const r = result.value
  if (!r) return []
  const usable = Math.max(r.size - 2, 0)
  return [
    { key: 'network', label: t('tools.ipcalcNetwork'), value: longToIpv4(r.baseLong) },
    { key: 'broadcast', label: t('tools.ipcalcBroadcast'), value: longToIpv4(r.broadcastLong) },
    { key: 'total', label: t('tools.ipcalcTotalHosts'), value: String(r.size) },
    { key: 'usable', label: t('tools.ipcalcUsableHosts'), value: String(usable) },
    { key: 'first', label: t('tools.ipcalcFirstHost'), value: longToIpv4(r.firstLong) },
    { key: 'last', label: t('tools.ipcalcLastHost'), value: longToIpv4(r.lastLong) },
  ]
})
</script>

<style scoped>
.ipcalc-input :deep(input) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.8125rem;
}

.ipcalc-ip {
  width: 11rem;
}

.ipcalc-mask {
  width: 11rem;
}

.ipcalc-input :deep(.el-input__wrapper) {
  background: var(--bg-raised, var(--bg-elevated, rgba(144, 147, 153, 0.08)));
}
</style>
