<template>
  <div class="pane">
    <ToolTabs v-model="tab" :options="tabOptions" />

    <div v-show="tab === 'text'" class="hash-section">
      <span class="pane-label">{{ t('tools.input') }}</span>
      <el-input
        v-model="hashInput"
        type="textarea"
        class="mono-input"
        :rows="5"
        resize="vertical"
        :placeholder="t('tools.hashInputPlaceholder')"
      />

      <span class="pane-label">{{ t('tools.hashResults') }}</span>
      <div class="hash-list">
        <ToolResultRow v-for="row in hashRows" :key="row.key" :label="row.label" :value="row.value" />
      </div>
    </div>

    <KeepAlive>
      <FileHashPanel v-if="tab === 'file'" />
    </KeepAlive>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { HashString } from '../../../bindings/github.com/ys-ll/uniterm/app'
import ToolTabs from './common/ToolTabs.vue'
import ToolResultRow from './common/ToolResultRow.vue'
import FileHashPanel from './FileHashPanel.vue'

const { t } = useI18n()

const tab = ref('text')
const tabOptions = computed(() => [
  { value: 'text', label: t('tools.tabText') },
  { value: 'file', label: t('tools.tabFile') },
])

const hashInput = ref('')
const hashResults = ref<Record<string, string>>({})

const HASH_ALGOS: Array<{ key: string; label: string }> = [
  { key: 'md5', label: 'MD5' },
  { key: 'sha1', label: 'SHA-1' },
  { key: 'sha256', label: 'SHA-256' },
  { key: 'sha512', label: 'SHA-512' },
  { key: 'crc32', label: 'CRC32' },
]

const hashRows = computed(() => HASH_ALGOS.map(a => ({
  key: a.key,
  label: a.label,
  value: hashResults.value[a.key] ?? '',
})))

let hashTimer: ReturnType<typeof setTimeout> | null = null
watch(hashInput, (value) => {
  if (hashTimer) clearTimeout(hashTimer)
  hashTimer = setTimeout(async () => {
    if (!value) {
      hashResults.value = {}
      return
    }
    try {
      hashResults.value = await HashString(value)
    } catch {
      hashResults.value = {}
    }
  }, 300)
})
</script>
