<template>
  <el-dialog
    v-if="count"
    v-model="visible"
    append-to-body
    width="min(26rem, 92vw)"
    :title="t('start.restoreTabsTitle')"
    :before-close="() => choose(false)"
    @closed="onClosed"
  >
    {{ t('start.restoreTabsMessage', { count }) }}
    <template #footer>
      <el-button @click="choose(false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="choose(true)">{{ t('start.restoreTabsConfirm') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useI18n } from '../i18n'

const { t } = useI18n()
const count = ref(0)
const visible = ref(false)
let accepted = false
let finish: ((result: boolean) => void) | undefined

function confirm(tabCount: number): Promise<boolean> {
  if (finish) return Promise.reject(new Error('Tab restore prompt already open'))
  count.value = tabCount
  visible.value = true
  accepted = false
  return new Promise(resolve => { finish = resolve })
}

function choose(result: boolean) {
  if (!visible.value) return
  accepted = result
  visible.value = false
}

async function onClosed() {
  // Remove the teleported overlay before a restored connection can request credentials (#1802).
  count.value = 0
  await nextTick()
  finish?.(accepted)
  finish = undefined
}

defineExpose({ confirm })
</script>
