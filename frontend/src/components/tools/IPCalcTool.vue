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
          :disabled="cidrPrefix !== null"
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
          <ToolResultRow v-for="row in ipRows" :key="row.key" :label="row.label" :value="row.value" />
        </div>

        <span class="pane-label">{{ t('tools.ipcalcMaskInfo') }}</span>
        <div class="hash-list">
          <ToolResultRow v-for="row in maskRows" :key="row.key" :label="row.label" :value="row.value" />
        </div>

        <span class="pane-label">{{ t('tools.ipcalcNetworkInfo') }}</span>
        <div class="hash-list">
          <ToolResultRow v-for="row in networkRows" :key="row.key" :label="row.label" :value="row.value" />
        </div>
      </template>
    </template>

    <!-- IPv6 results -->
    <template v-else>
      <template v-if="ip6">
        <span class="pane-label">{{ t('tools.ipcalcIpInfo') }}</span>
        <div class="hash-list">
          <ToolResultRow :label="t('tools.ipcalcFullAddress')" :value="ip6.normalize" />
          <ToolResultRow :label="t('tools.ipcalcShortAddress')" :value="ip6.abbreviate" />
        </div>

        <span class="pane-label">{{ t('tools.ipcalcNetworkInfo') }}</span>
        <div class="hash-list">
          <ToolResultRow :label="t('tools.ipcalcTotalHosts')" :value="ip6.size" />
          <ToolResultRow :label="t('tools.ipcalcRangeFirst')" :value="ip6.first" />
          <ToolResultRow :label="t('tools.ipcalcRangeLast')" :value="ip6.last" />
        </div>

        <span class="pane-label">{{ t('tools.ipcalcPtr') }}</span>
        <ToolResultRow :value="ip6.ptr" />
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from '../../i18n'
import ToolResultRow from './common/ToolResultRow.vue'
import {
  calculateIpv4,
  calculateIpv6,
  longToDotted,
  longToIpv4,
  maskToPrefix,
  normalizeIp6,
  parseIpv4Input,
  type Ipv6CalcResult,
} from '../../utils/ipcalc'

const { t } = useI18n()

const version = ref<'ipv4' | 'ipv6'>('ipv4')

const ipInput = ref('192.168.1.1')
const maskInput = ref('24')

const parsedIpInput = computed(() => parseIpv4Input(ipInput.value))
const cidrPrefix = computed(() => parsedIpInput.value?.cidrPrefix ?? null)
const parsedMaskPrefix = computed(() => maskToPrefix(maskInput.value))
const parsedPrefix = computed(() => cidrPrefix.value ?? parsedMaskPrefix.value)

const result = computed(() => {
  const parsed = parsedIpInput.value
  const prefix = parsedPrefix.value
  if (!parsed || prefix === null) return null
  return calculateIpv4(parsed.ipLong, prefix)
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
  return [
    { key: 'network', label: t('tools.ipcalcNetwork'), value: longToIpv4(r.baseLong) },
    { key: 'broadcast', label: t('tools.ipcalcBroadcast'), value: longToIpv4(r.broadcastLong) },
    { key: 'total', label: t('tools.ipcalcTotalHosts'), value: String(r.size) },
    { key: 'usable', label: t('tools.ipcalcUsableHosts'), value: String(r.usable) },
    { key: 'first', label: t('tools.ipcalcFirstHost'), value: longToIpv4(r.firstLong) },
    { key: 'last', label: t('tools.ipcalcLastHost'), value: longToIpv4(r.lastLong) },
  ]
})

const ip6Input = ref('2404:68::')
const ip6Prefix = ref(64)

const ip6Prefixes = computed(() => {
  const list: number[] = []
  for (let i = 0; i <= 128; i++) list.push(i)
  return list
})

const ip6 = computed<Ipv6CalcResult | null>(() => calculateIpv6(ip6Input.value, ip6Prefix.value))

const error = computed<string>(() => {
  if (version.value === 'ipv4') {
    if (parsedIpInput.value === null) return t('tools.ipcalcInvalidIp')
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
