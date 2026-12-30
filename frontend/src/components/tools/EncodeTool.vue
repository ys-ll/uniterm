<template>
  <div class="pane">
    <ToolTabs v-model="tab" :options="tabOptions" />

    <div v-show="tab === 'text'" class="hash-section">
      <span class="pane-label">{{ t('tools.input') }}</span>
      <el-input
        v-model="input"
        type="textarea"
        class="mono-input"
        :rows="5"
        resize="vertical"
        :placeholder="t('tools.encodeInputPlaceholder')"
      />

      <div class="encode-header">
        <span class="pane-label">{{ t('tools.encodeDecode') }}</span>
        <el-radio-group v-model="mode" size="small">
          <el-radio-button value="encode">{{ t('tools.encode') }}</el-radio-button>
          <el-radio-button value="decode">{{ t('tools.decode') }}</el-radio-button>
        </el-radio-group>
        <el-select v-model="kind" size="small" class="encode-kind">
          <el-option label="Base64" value="base64" />
          <el-option label="Hex" value="hex" />
        </el-select>
      </div>
      <ToolResultRow :value="error || result || '—'" :error="!!error" :copy-value="result" />
    </div>

    <KeepAlive>
      <FileEncodePanel v-if="tab === 'file'" />
    </KeepAlive>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { EncodeString } from '../../../bindings/github.com/ys-ll/uniterm/app'
import ToolTabs from './common/ToolTabs.vue'
import ToolResultRow from './common/ToolResultRow.vue'
import FileEncodePanel from './FileEncodePanel.vue'

const { t } = useI18n()

const tab = ref('text')
const tabOptions = computed(() => [
  { value: 'text', label: t('tools.tabText') },
  { value: 'file', label: t('tools.tabFile') },
])

const input = ref('')
const mode = ref<'encode' | 'decode'>('encode')
const kind = ref<'base64' | 'hex'>('base64')
const result = ref('')
const error = ref('')

watch([input, mode, kind], ([value, currentMode, currentKind]) => {
  result.value = ''
  error.value = ''
  if (!value) return
  EncodeString(value, currentKind, currentMode === 'decode')
    .then((out: string) => { result.value = out })
    .catch((err: any) => { error.value = String(err?.message ?? err) })
})
</script>
