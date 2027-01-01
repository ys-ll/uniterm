<template>
  <button class="serial-status" :disabled="!connected" :title="t('serial.settings')" @click="open">
    <span>{{ config.serialPort }}</span>
    <span>{{ live.serialBaudRate }} {{ live.serialDataBits }}{{ parity }}{{ live.serialStopBits }}</span>
    <span>{{ flow }}</span>
    <span>{{ (config.encoding || 'utf-8').toUpperCase() }}</span>
    <span>TX {{ (config.newlineMode || 'cr').toUpperCase() }}</span>
    <span>RX {{ receiveLabel }}</span>
    <Settings2 :size="14" />
  </button>
  <el-dialog append-to-body v-model="visible" :title="t('serial.settings')" width="min(38rem, 90vw)">
    <el-form label-position="top" :disabled="busy">
      <SerialFields :form="draft" />
    </el-form>
    <template #footer>
      <el-button v-if="profile" :loading="busy && saving" :disabled="busy || !connected" @click="apply(true)">
        {{ t('serial.saveProfile') }}
      </el-button>
      <el-button :disabled="busy" @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy && !saving" :disabled="busy || !connected" @click="apply(false)">{{ t('serial.apply') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Settings2 } from '@lucide/vue'
import { SerialBreak, SerialConfigure } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useConnectionStore } from '../stores/connectionStore'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import type { ConnectionConfig } from '../types/session'
import SerialFields from './SerialFields.vue'

const props = defineProps<{ sessionId: string; config: ConnectionConfig; connected: boolean }>()
const emit = defineEmits<{ saved: [settings: Partial<ConnectionConfig>] }>()
const store = useConnectionStore()
const profile = computed(() => props.config.id && store.connections.find(c =>
  c.type === 'serial' && c.id === props.config.id,
))
const { t } = useI18n()
const visible = ref(false)
const busy = ref(false)
const saving = ref(false)
const live = ref({
  serialBaudRate: props.config.serialBaudRate || 115200,
  serialDataBits: props.config.serialDataBits || 8,
  serialStopBits: props.config.serialStopBits || 1,
  serialParity: props.config.serialParity || 'none',
  serialFlowControl: props.config.serialFlowControl,
  serialDTR: props.config.serialDTR,
  serialRTS: props.config.serialRTS,
})
const draft = ref({ ...live.value })
const receiveLabel = computed(() => {
  const mode = props.config.serialReceiveMode || 'auto'
  if (mode === 'auto') return t('serial.autoShort')
  return mode === 'raw' ? t('serial.raw') : mode.toUpperCase()
})
const parity = computed(() => live.value.serialParity[0].toUpperCase())
const flow = computed(() => ({ rtscts: 'RTS/CTS', xonxoff: 'XON/XOFF', none: t('serial.parityNone') })[live.value.serialFlowControl || 'none'])

function open() {
  if (!props.connected || busy.value) return
  draft.value = { ...live.value }
  visible.value = true
}

async function apply(save: boolean) {
  if (busy.value || !props.connected || (save && !profile.value)) return
  const settings = { ...draft.value }
  const id = props.config.id
  saving.value = save
  busy.value = true
  try {
    await SerialConfigure(props.sessionId, settings as Parameters<typeof SerialConfigure>[1])
    live.value = settings
    if (save) {
      if (!profile.value || profile.value.id !== id || !await store.update(id, settings)) {
        msg.error(t('serial.notSaved'))
        return
      }
      emit('saved', settings)
    }
    visible.value = false
  } catch (e) {
    msg.error(String(e))
  } finally {
    busy.value = false
  }
}

async function sendBreak() {
  if (!props.connected) return
  try {
    await SerialBreak(props.sessionId)
  } catch (e) {
    msg.error(String(e))
  }
}

defineExpose({ open, sendBreak })
</script>

<style scoped>
.serial-status {
  display: flex;
  flex: none;
  align-items: center;
  gap: 0.9rem;
  padding: 0.25rem 0.75rem;
  border: 0;
  border-top: 1px solid var(--el-border-color-lighter);
  color: var(--el-text-color-secondary);
  background: var(--el-bg-color);
  font-size: 0.75rem;
  overflow: hidden;
  white-space: nowrap;
  cursor: pointer;
}
.serial-status:hover:enabled { color: var(--el-color-primary); }
.serial-status:disabled { cursor: default; }
</style>
