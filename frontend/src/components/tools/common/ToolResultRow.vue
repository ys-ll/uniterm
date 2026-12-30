<template>
  <div class="hash-row" :class="{ single: !hasLabel }">
    <span v-if="hasLabel" class="hash-name">{{ label }}</span>
    <slot>
      <span v-if="html" class="hash-value" :class="{ 'is-error': error }" v-html="value"></span>
      <span v-else class="hash-value" :class="{ 'is-error': error }">{{ value }}</span>
    </slot>
    <slot name="actions" />
    <el-button v-if="copyable" size="small" :disabled="!copyText" @click="copy(copyText)">
      {{ t('common.copy') }}
    </el-button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import { useCopyText } from '../../../composables/useCopyText'

const props = withDefaults(defineProps<{
  label?: string
  value?: string
  copyable?: boolean
  copyValue?: string
  error?: boolean
  html?: boolean
}>(), {
  label: '',
  value: '',
  copyable: true,
  copyValue: undefined,
  error: false,
  html: false,
})

const { t } = useI18n()
const copy = useCopyText()

const hasLabel = computed(() => !!props.label)
const copyText = computed(() => props.copyValue ?? props.value ?? '')
</script>
