<template>
  <div class="serial-fields">
    <template v-if="section !== 'protocol'">
      <el-form-item class="baud-rate" :label="t('serial.baudRate')">
        <el-select v-model="baud" filterable allow-create default-first-option>
          <el-option v-for="b in rates" :key="b" :label="String(b)" :value="b" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('serial.dataBits')">
        <el-select v-model="form.serialDataBits">
          <el-option v-for="b in [5,6,7,8]" :key="b" :label="String(b)" :value="b" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('serial.stopBits')">
        <el-select v-model="form.serialStopBits">
          <el-option v-for="b in [1,1.5,2]" :key="b" :label="String(b)" :value="b" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('serial.parity')">
        <el-select v-model="form.serialParity">
          <el-option v-for="p in ['None','Odd','Even','Mark','Space']" :key="p"
            :label="t('serial.parity' + p)" :value="p.toLowerCase()" />
        </el-select>
      </el-form-item>
    </template>
    <template v-if="section !== 'basic'">
      <el-form-item :label="t('serial.flow')">
        <el-select v-model="form.serialFlowControl" :placeholder="t('serial.parityNone')">
          <el-option :label="t('serial.parityNone')" value="none" />
          <el-option label="RTS/CTS" value="rtscts" />
          <el-option label="XON/XOFF" value="xonxoff" />
        </el-select>
      </el-form-item>
      <el-form-item v-for="key in signals" :key="key" :label="key.slice(6)">
        <el-select v-if="key === 'serialRTS' && form.serialFlowControl === 'rtscts'" disabled placeholder="RTS/CTS" />
        <el-select v-else v-model="form[key]" :placeholder="t('serial.default')">
          <el-option :label="t('serial.default')" value="default" />
          <el-option :label="t('serial.on')" value="on" />
          <el-option :label="t('serial.off')" value="off" />
        </el-select>
      </el-form-item>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import type { ConnectionConfig } from '../types/session'

const { form, section } = defineProps<{
  form: Partial<ConnectionConfig>
  section?: 'basic' | 'protocol'
}>()
const { t } = useI18n()
const signals = ['serialDTR', 'serialRTS'] as const
const rates = [300,1200,2400,4800,9600,14400,19200,38400,57600,115200,230400,460800,921600,1000000,1500000,2000000,3000000,4000000]
const baud = computed({
  get: () => form.serialBaudRate ?? 115200,
  set: (value: number | string) => {
    const n = Number(value)
    if (!Number.isInteger(n) || n < 1 || n > 2147483647) {
      msg.error(t('serial.invalidBaud'))
      return
    }
    form.serialBaudRate = n
  },
})
</script>

<style scoped>
.serial-fields {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0 0.75rem;
}
.baud-rate {
  grid-column: 1 / -1;
}
</style>
