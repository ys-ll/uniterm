<template>
  <el-dialog
    v-model="visible"
    :title="t('session.hostKeyChangedTitle')"
    width="560px"
    :close-on-click-modal="false"
    :close-on-press-escape="accepting === ''"
    align-center
  >
    <div class="hk-warning">
      <el-icon class="hk-warning-icon" :size="20"><TriangleAlert /></el-icon>
      <span>{{ t('session.hostKeyChangedBody', { host: current?.host ?? '' }) }}</span>
    </div>

    <div class="hk-rows">
      <div class="hk-row">
        <span class="hk-label">{{ t('session.hostKeyHost') }}</span>
        <span class="hk-value">{{ hostPort }}</span>
      </div>
      <div class="hk-row">
        <span class="hk-label">{{ t('session.hostKeyType') }}</span>
        <span class="hk-value mono">{{ current?.keyType }}</span>
      </div>
      <div class="hk-row">
        <span class="hk-label">{{ t('session.hostKeyOldFp') }}</span>
        <span class="hk-value mono hk-fp" :title="t('common.copy')" @click="copy(current?.oldFp)">{{ current?.oldFp }}</span>
      </div>
      <div class="hk-row">
        <span class="hk-label">{{ t('session.hostKeyNewFp') }}</span>
        <span class="hk-value mono hk-fp" :title="t('common.copy')" @click="copy(current?.newFp)">{{ current?.newFp }}</span>
      </div>
    </div>

    <template #footer>
      <el-button @click="emit('cancel')">{{ t('common.cancel') }}</el-button>
      <el-button :loading="accepting === 'once'" @click="emit('accept', 'once')">
        {{ t('session.hostKeyConnectOnce') }}
      </el-button>
      <el-button type="primary" :loading="accepting === 'save'" @click="emit('accept', 'save')">
        {{ t('session.hostKeyAcceptReconnect') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { TriangleAlert } from '@lucide/vue'
import { useI18n } from '../i18n'
import { writeClipboard } from '../composables/useClipboardWrite'
import { msg } from '../services/message'

interface HostKeyChange {
  host: string
  port: string
  sessionId?: string
  panelId?: string
  keyType: string
  oldFp: string
  newFp: string
  newKeyB64: string
}

const props = defineProps<{
  request: HostKeyChange
  accepting: '' | 'save' | 'once'
}>()

const emit = defineEmits<{
  cancel: []
  accept: [mode: 'save' | 'once']
}>()

const { t } = useI18n()

const current = computed(() => props.request)
const visible = computed({
  get: () => true,
  set: (v: boolean) => { if (!v) emit('cancel') },
})
const hostPort = computed(() => {
  const c = current.value
  if (!c) return ''
  return c.port && c.port !== '22' ? `[${c.host}]:${c.port}` : c.host
})

async function copy(text?: string) {
  if (!text) return
  try {
    await writeClipboard(text)
    msg.success(t('common.copied'))
  } catch (_) {
    // clipboard unavailable — the fingerprint is still fully visible
  }
}
</script>

<style scoped>
.hk-warning {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  margin-bottom: 1rem;
  line-height: 1.5;
  color: var(--text-primary);
}
.hk-warning-icon {
  flex-shrink: 0;
  margin-top: 0.125rem;
  color: var(--warning, #e6a23c);
}
.hk-rows {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.75rem 1rem;
  background: var(--bg-hover, var(--bg-base));
  border-radius: 6px;
}
.hk-row {
  display: flex;
  align-items: baseline;
  gap: 1rem;
}
.hk-label {
  flex-shrink: 0;
  width: 6.5rem;
  text-align: right;
  color: var(--text-secondary);
  font-size: 0.8125rem;
}
.hk-value {
  font-size: 0.8125rem;
  word-break: break-all;
}
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.hk-fp {
  cursor: copy;
}
</style>
