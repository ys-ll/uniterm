<template>
  <div class="pane">
    <span class="pane-label">{{ t('tools.input') }}</span>
    <el-input
      v-model="input"
      type="textarea"
      class="mono-input"
      :rows="5"
      resize="vertical"
      :placeholder="t('tools.translatePlaceholder')"
    />

    <div class="encode-header">
      <el-radio-group v-model="direction" size="small">
        <el-radio-button value="auto">{{ t('tools.translateAuto') }}</el-radio-button>
        <el-radio-button value="zh2en">中 → EN</el-radio-button>
        <el-radio-button value="en2zh">EN → 中</el-radio-button>
      </el-radio-group>
      <span v-if="loading" class="pane-label">{{ t('tools.translateTranslating') }}</span>
    </div>

    <div v-if="error" class="error-line">{{ error }}</div>
    <template v-else-if="result">
      <span class="pane-label">
        {{ detectedLabel ? `${t('tools.translateDetected')} ${detectedLabel}` : t('tools.translateResult') }}
      </span>
      <div class="hash-row single">
        <span class="hash-value">{{ result }}</span>
        <button class="tools-btn small" @click="copy(result)">{{ t('common.copy') }}</button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'
import { TranslateText } from '../../../bindings/github.com/ys-ll/uniterm/app'

const { t } = useI18n()
const copy = useCopyText()

const input = ref('')
const direction = ref<'auto' | 'zh2en' | 'en2zh'>('auto')
const result = ref('')
const detected = ref('')
const loading = ref(false)
const error = ref('')

let timer: ReturnType<typeof setTimeout> | null = null
let seq = 0

const detectedLabel = computed(() => {
  if (!detected.value) return ''
  return detected.value.toLowerCase().startsWith('zh') ? '中文' : 'English'
})

watch([input, direction], ([value]) => {
  if (timer) clearTimeout(timer)
  const trimmed = value.trim()
  if (!trimmed) {
    result.value = ''
    detected.value = ''
    error.value = ''
    loading.value = false
    return
  }
  loading.value = true
  timer = setTimeout(async () => {
    const id = ++seq
    try {
      const res = await TranslateText(trimmed, direction.value)
      if (id !== seq) return
      result.value = res.translation
      detected.value = res.detected
      error.value = ''
    } catch (e) {
      if (id !== seq) return
      result.value = ''
      detected.value = ''
      error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (id === seq) loading.value = false
    }
  }, 600)
})
</script>
