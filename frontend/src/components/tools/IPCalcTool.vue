<template>
  <div class="pane">
    <div class="pane-toolbar">
      <span class="pane-label">{{ t('tools.ipcalc') }}</span>
      <el-radio-group v-model="version" size="small">
        <el-radio-button value="ipv4">IPv4</el-radio-button>
        <el-radio-button value="ipv6">IPv6</el-radio-button>
      </el-radio-group>
    </div>

    <!-- IPv4 inputs -->
    <div v-if="version === 'ipv4'" class="ipcalc-fields">
      <div class="ipcalc-field">
        <span class="pane-label">{{ t('tools.ipcalcIp') }}</span>
        <el-input
          v-model="ipInput"
          size="small"
          class="ipcalc-input"
          spellcheck="false"
        />
      </div>
      <div class="ipcalc-field">
        <span class="pane-label">{{ t('tools.ipcalcMask') }}</span>
        <el-input
          v-model="maskInput"
          size="small"
          class="ipcalc-input"
          spellcheck="false"
        />
      </div>
    </div>

    <!-- IPv6 inputs -->
    <div v-else class="ipcalc-fields">
      <div class="ipcalc-field">
        <span class="pane-label">{{ t('tools.ipcalcIp') }}</span>
        <el-input
          v-model="ip6Input"
          size="small"
          class="ipcalc-input ipcalc-ip6"
          spellcheck="false"
        />
      </div>
      <div class="ipcalc-field">
        <span class="pane-label">{{ t('tools.ipcalcCidr') }}</span>
        <el-select v-model="ip6Prefix" size="small" class="ipcalc-input ipcalc-prefix">
          <el-option v-for="p in ip6Prefixes" :key="p" :label="`/${p}`" :value="p" />
        </el-select>
      </div>
    </div>

    <div v-if="error" class="error-line">{{ error }}</div>

    <!-- IPv4 results -->
    <template v-else-if="version === 'ipv4'">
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

    <!-- IPv6 results -->
    <template v-else>
      <template v-if="ip6">
        <span class="pane-label">{{ t('tools.ipcalcIpInfo') }}</span>
        <div class="hash-list">
          <div class="hash-row">
            <span class="hash-name">{{ t('tools.ipcalcFullAddress') }}</span>
            <span class="hash-value">{{ ip6.normalize }}</span>
            <el-button size="small" @click="copy(ip6.normalize)">{{ t('common.copy') }}</el-button>
          </div>
          <div class="hash-row">
            <span class="hash-name">{{ t('tools.ipcalcShortAddress') }}</span>
            <span class="hash-value">{{ ip6.abbreviate }}</span>
            <el-button size="small" @click="copy(ip6.abbreviate)">{{ t('common.copy') }}</el-button>
          </div>
        </div>

        <span class="pane-label">{{ t('tools.ipcalcNetworkInfo') }}</span>
        <div class="hash-list">
          <div class="hash-row">
            <span class="hash-name">{{ t('tools.ipcalcTotalHosts') }}</span>
            <span class="hash-value">{{ ip6.size }}</span>
            <el-button size="small" @click="copy(ip6.size)">{{ t('common.copy') }}</el-button>
          </div>
          <div class="hash-row">
            <span class="hash-name">{{ t('tools.ipcalcRangeFirst') }}</span>
            <span class="hash-value">{{ ip6.first }}</span>
            <el-button size="small" @click="copy(ip6.first)">{{ t('common.copy') }}</el-button>
          </div>
          <div class="hash-row">
            <span class="hash-name">{{ t('tools.ipcalcRangeLast') }}</span>
            <span class="hash-value">{{ ip6.last }}</span>
            <el-button size="small" @click="copy(ip6.last)">{{ t('common.copy') }}</el-button>
          </div>
        </div>

        <span class="pane-label">{{ t('tools.ipcalcPtr') }}</span>
        <div class="hash-row single">
          <span class="hash-value">{{ ip6.ptr }}</span>
          <el-button size="small" @click="copy(ip6.ptr)">{{ t('common.copy') }}</el-button>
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

const version = ref<'ipv4' | 'ipv6'>('ipv4')

/* ---------------- IPv4 ---------------- */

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

function maskToPrefix(mask: string): number | null {
  const m = mask.trim()
  if (/^\d{1,2}$/.test(m)) {
    const n = Number(m)
    return n >= 0 && n <= 32 ? n : null
  }
  if (m.includes('.')) {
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
    const p = countLeadingOnes(maskLong)
    const expected = (p === 0 ? 0 : (0xffffffff << (32 - p))) >>> 0
    if (expected !== maskLong) return null
    return p
  }
  return null
}

const parsedIp = computed<number | null>(() => ipv4ToLong(ipInput.value))
const parsedPrefix = computed<number | null>(() => maskToPrefix(maskInput.value))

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
  return { ipLong, prefix, maskLong, baseLong, broadcastLong, firstLong, lastLong, size }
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

/* ---------------- IPv6 ---------------- */

const ip6Input = ref('2404:68::')
const ip6Prefix = ref(64)

const ip6Prefixes = computed(() => {
  const list: number[] = []
  for (let i = 0; i <= 128; i++) list.push(i)
  return list
})

const ip6 = computed<{ normalize: string; abbreviate: string; first: string; last: string; size: string; ptr: string } | null>(() => {
  const src = ip6Input.value.trim()
  if (!src) return null
  const full = normalizeIp6(src)
  if (!full) return null
  const group16 = full.split(':').map(h => parseInt(h, 16))
  const prefix = ip6Prefix.value
  const addrBits = group16.flatMap(g => [
    (g >> 8) & 0xff,
    g & 0xff,
  ])
  const addrBig = bytesToBigInt(addrBits)

  const hostBits = 128 - prefix
  const maskBig = (BigInt(1) << BigInt(hostBits)) - BigInt(1)
  const baseBig = addrBig & ~maskBig
  const endBig = baseBig | maskBig
  const sizeBig = maskBig + BigInt(1)

  return {
    normalize: full,
    abbreviate: abbreviateIp6(full),
    first: bigToIp6(baseBig),
    last: bigToIp6(endBig),
    size: sizeBig.toString(),
    ptr: ptrIp6(full),
  }
})

function bytesToBigInt(bytes: number[]): bigint {
  let v = 0n
  for (const b of bytes) v = (v << 8n) | BigInt(b)
  return v
}

function bigToIp6(v: bigint): string {
  const groups: string[] = []
  for (let i = 7; i >= 0; i--) {
    groups.push(((v >> BigInt(i * 16)) & 0xffffn).toString(16))
  }
  return abbreviateIp6(groups.join(':'))
}

// Expand an IPv6 address to full 8-hextet form with leading zeros.
// Returns null when the input is not a valid IPv6 address (either form).
function normalizeIp6(addr: string): string | null {
  const a = addr.trim()
  if (!a) return null
  let head = a
  let tail: string[] = []
  let headParts: string[]
  let doubleColon = false
  if (a.includes('::')) {
    if (a.split('::').length > 2) return null
    doubleColon = true
    const [h, tl] = a.split('::')
    head = h
    if (tl && tl.length) tail = tl.toLowerCase().split(':')
    else tail = []
  }
  headParts = head ? head.toLowerCase().split(':') : []
  // Reject empty parts unless it was the double colon.
  for (const p of headParts) if (p === '') return null
  for (const p of tail) if (p === '') return null
  const parts = [...headParts, ...tail]
  if (parts.length > 8) return null
  const groups: string[] = []
  for (const p of parts) {
    if (!/^[0-9a-f]{1,4}$/.test(p)) return null
    groups.push(p.padStart(4, '0'))
  }
  if (doubleColon) {
    const missing = 8 - groups.length
    if (missing < 1) return null
    // Refuse ambiguous shorthand that expands to 0 groups (e.g. "::" alone is 0 missing is invalid here)
    const fill = Array(missing).fill('0000')
    return [...groups.slice(0, headParts.length), ...fill, ...groups.slice(headParts.length)].join(':')
  } else {
    if (groups.length !== 8) return null
    return groups.join(':')
  }
}

// Compress an already-normalized full address to its shortest "::" form.
function abbreviateIp6(full: string): string {
  const groups = full.split(':')
  let bestStart = -1
  let bestLen = 0
  let curStart = -1
  let curLen = 0
  for (let i = 0; i < groups.length; i++) {
    if (groups[i] === '0000' || groups[i] === '0') {
      if (curStart === -1) { curStart = i; curLen = 1 }
      else curLen++
    } else {
      if (curLen > bestLen || (curLen === bestLen && curStart > bestStart)) {
        bestLen = curLen; bestStart = curStart
      }
      curStart = -1; curLen = 0
    }
  }
  if (curLen > bestLen || (curLen === bestLen && curStart > bestStart)) {
    bestLen = curLen; bestStart = curStart
  }
  const trimmed = groups.map(g => (parseInt(g, 16) === 0 ? '0' : g.replace(/^0+/, '')))
  if (bestLen < 2) return trimmed.join(':')
  const left = trimmed.slice(0, bestStart)
  const right = trimmed.slice(bestStart + bestLen)
  const leftStr = left.length ? left.join(':') : ''
  const rightStr = right.length ? right.join(':') : ''
  return `${leftStr}::${rightStr}`
}

// Reverse-DNS pointer record: nibbles reversed + ".ip6.arpa"
function ptrIp6(full: string): string {
  // full is 8 groups of 4 hex chars
  const hex = full.replace(/:/g, '')
  const reversed = hex.split('').reverse().join('.')
  return `${reversed}.ip6.arpa`
}

/* ---------------- validation ---------------- */

const error = computed<string>(() => {
  if (version.value === 'ipv4') {
    if (parsedIp.value === null) return t('tools.ipcalcInvalidIp')
    if (parsedPrefix.value === null) return t('tools.ipcalcInvalidMask')
    return ''
  }
  if (version.value === 'ipv6') {
    if (!ip6Input.value.trim()) return ''
    if (!normalizeIp6(ip6Input.value)) return t('tools.ipcalcIpv6Invalid')
    return ''
  }
  return ''
})
</script>

<style scoped>
.ipcalc-fields {
  display: flex;
  gap: 1rem;
  flex-wrap: wrap;
}

.ipcalc-field {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.ipcalc-input {
  width: 12rem;
}

.ipcalc-ip6 {
  width: 16rem;
}

.ipcalc-prefix {
  width: 6rem;
}

.ipcalc-input :deep(.el-input__wrapper) {
  background: var(--bg-raised, var(--bg-elevated, rgba(144, 147, 153, 0.08)));
}

.ipcalc-input :deep(input) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.8125rem;
}
</style>
