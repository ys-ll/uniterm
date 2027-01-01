<template>
  <el-dialog
    v-model="visible"
    append-to-body
    :title="t('sftp.configureExternalEditor')"
    width="min(34rem, 92vw)"
    :close-on-click-modal="false"
    @closed="emit('close')"
  >
    <ExternalEditorInput v-model="draft" />
    <p class="hint">{{ t('settings.externalEditorDesc') }}</p>
    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from '../i18n'
import { useLocalStateStore } from '../stores/localStateStore'
import { msg } from '../services/message'
import ExternalEditorInput from './ExternalEditorInput.vue'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const localState = useLocalStateStore()
const visible = ref(true)
const draft = ref(localState.state.externalEditor)
const saving = ref(false)

async function save() {
  saving.value = true
  const saved = await localState.update({ externalEditor: draft.value.trim() })
  saving.value = false
  if (saved) visible.value = false
  else msg.error(t('settings.updateFailed'))
}
</script>

<style scoped>
.hint { margin: 0.5rem 0 0; color: var(--el-text-color-secondary); font-size: 0.8125rem; }
</style>
