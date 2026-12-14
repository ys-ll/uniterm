<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('sftp.share.title')"
    width="28rem"
    :close-on-click-modal="false"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
    @closed="onClosed"
  >
    <div class="share-file-info">{{ fileName }}</div>

    <div class="share-section-label">{{ t('sftp.share.expiry') }}</div>
    <el-radio-group v-model="preset" class="share-presets">
      <el-radio value="15m">{{ t('sftp.share.expiry15m') }}</el-radio>
      <el-radio value="1h">{{ t('sftp.share.expiry1h') }}</el-radio>
      <el-radio value="1d">{{ t('sftp.share.expiry1d') }}</el-radio>
      <el-radio value="7d">{{ t('sftp.share.expiry7d') }}</el-radio>
      <el-radio value="custom">{{ t('sftp.share.custom') }}</el-radio>
    </el-radio-group>
    <div v-if="preset === 'custom'" class="share-custom-row">
      <el-input-number v-model="customValue" :min="1" :max="99999" controls-position="right" class="share-custom-value" />
      <el-select v-model="customUnit" class="share-custom-unit">
        <el-option :label="t('sftp.share.minutes')" value="minutes" />
        <el-option :label="t('sftp.share.hours')" value="hours" />
        <el-option :label="t('sftp.share.days')" value="days" />
      </el-select>
    </div>

    <!-- Generated link: readonly input (selectable) + copy button, shown in
         place of the expiry picker once a link exists. Regenerating keeps the
         picker visible so the user can pick another expiry and re-generate. -->
    <template v-if="link">
      <div class="share-section-label">{{ t('sftp.share.linkLabel') }}</div>
      <div class="share-result-row">
        <el-input :model-value="link" readonly class="share-link-input" />
        <el-button class="share-copy-btn" @click="copyLink">
          <el-icon size="0.875rem"><Copy /></el-icon>
        </el-button>
      </div>
      <div class="share-expires-hint">{{ t('sftp.share.expiresAt', { time: expiresAtText }) }}</div>
    </template>

    <template #footer>
      <el-button @click="close">{{ link ? t('common.close') : t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="generating" @click="generate">{{ t('sftp.share.generate') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Copy } from '@lucide/vue'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'
import { SftpGetShareLink } from '../../bindings/github.com/ys-ll/uniterm/app'

const { t } = useI18n()

// Controlled component: visibility lives on the parent (v-model:visible);
// open() only fills in the file data and flips the prop via the event.
defineProps<{
  visible?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
}>()

const sessionId = ref('')
const fileName = ref('')
const remotePath = ref('')

const preset = ref<'15m' | '1h' | '1d' | '7d' | 'custom'>('1h')
const customValue = ref(30)
const customUnit = ref<'minutes' | 'hours' | 'days'>('minutes')
const generating = ref(false)
const link = ref('')

// Preset expiries in seconds. 7 days is the SigV4 ceiling; the backend clamps
// anything beyond it, so the picker never offers more than it can deliver.
const PRESET_SECONDS: Record<string, number> = {
  '15m': 15 * 60,
  '1h': 60 * 60,
  '1d': 24 * 60 * 60,
  '7d': 7 * 24 * 60 * 60,
}
const UNIT_SECONDS: Record<string, number> = {
  minutes: 60,
  hours: 60 * 60,
  days: 24 * 60 * 60,
}

const expirySeconds = computed(() => {
  if (preset.value === 'custom') return Math.max(1, customValue.value) * UNIT_SECONDS[customUnit.value]
  return PRESET_SECONDS[preset.value]
})

const expiresAtText = computed(() => {
  if (!link.value) return ''
  return new Date(Date.now() + expirySeconds.value * 1000).toLocaleString()
})

// Re-open with a fresh file: clear the previous link so the dialog always
// starts at the expiry-picker stage.
function open(sid: string, path: string) {
  sessionId.value = sid
  remotePath.value = path
  fileName.value = path.split('/').pop() || path
  link.value = ''
  generating.value = false
  emit('update:visible', true)
}

watch(preset, (v) => {
  // Switching to custom: seed a sensible default (30 minutes).
  if (v === 'custom' && !customValue.value) customValue.value = 30
})

async function generate() {
  if (!sessionId.value || generating.value) return
  generating.value = true
  try {
    link.value = await SftpGetShareLink(sessionId.value, remotePath.value, expirySeconds.value)
  } catch (e) {
    msg.error(backendErrorText(e))
  } finally {
    generating.value = false
  }
}

async function copyLink() {
  if (!link.value) return
  await navigator.clipboard.writeText(link.value).catch(() => {})
  msg.success(t('sftp.pathCopied'))
}

function close() {
  emit('update:visible', false)
}

function onClosed() {
  /* state resets on the next open() */
}

defineExpose({ open })
</script>

<style scoped>
.share-file-info {
  text-align: center;
  margin-bottom: 0.75rem;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--text-primary);
  font-family: var(--font-mono, monospace);
  word-break: break-all;
}
.share-section-label {
  font-size: 0.75rem;
  color: var(--text-secondary);
  margin: 0.5rem 0 0.375rem;
}
.share-presets {
  display: flex;
  flex-wrap: wrap;
  row-gap: 0.25rem;
}
.share-custom-row {
  display: flex;
  gap: 0.5rem;
  margin-top: 0.375rem;
}
.share-custom-value {
  width: 8rem;
}
.share-custom-unit {
  width: 7rem;
}
.share-result-row {
  display: flex;
  gap: 0.375rem;
}
.share-link-input :deep(.el-input__inner) {
  font-family: var(--font-mono, monospace);
  font-size: 0.75rem;
}
.share-copy-btn {
  padding: 0.375rem 0.625rem;
}
.share-expires-hint {
  margin-top: 0.375rem;
  font-size: 0.6875rem;
  color: var(--text-muted);
}
</style>
