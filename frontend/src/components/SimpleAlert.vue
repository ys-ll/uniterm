<template>
  <div class="simple-alert" :class="`is-${type}`" role="alert">
    <span v-if="showIcon" class="simple-alert__icon" aria-hidden="true">{{ iconChar }}</span>
    <div class="simple-alert__content">
      <div v-if="title" class="simple-alert__title">{{ title }}</div>
      <div v-if="$slots.default" class="simple-alert__description"><slot /></div>
    </div>
    <button v-if="closable" type="button" class="simple-alert__close" @click="emit('close')">×</button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  title?: string
  type?: 'info' | 'success' | 'warning' | 'error'
  closable?: boolean
  showIcon?: boolean
}>(), {
  type: 'info',
  closable: false,
  showIcon: false,
})

const emit = defineEmits<{
  (e: 'close'): void
}>()

const iconChar = computed(() => {
  if (props.type === 'success') return '✓'
  if (props.type === 'error') return '×'
  if (props.type === 'warning') return '!'
  return 'i'
})
</script>

<style scoped>
.simple-alert {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  border: 1px solid var(--_alert-border, transparent);
  border-radius: var(--el-border-radius-base, 4px);
  background: var(--el-alert-bg-color, var(--_alert-bg));
  color: var(--text-primary);
  font-size: 0.8125rem;
  line-height: 1.45;
}
.simple-alert.is-info {
  --_alert-bg: var(--bg-elevated);
  --_alert-border: var(--border-subtle);
  --_alert-icon: var(--accent);
}
.simple-alert.is-success {
  --_alert-bg: var(--success-subtle);
  --_alert-icon: var(--success);
}
.simple-alert.is-warning {
  --_alert-bg: var(--warning-subtle);
  --_alert-icon: var(--warning);
}
.simple-alert.is-error {
  --_alert-bg: var(--error-subtle);
  --_alert-icon: var(--error);
}
.simple-alert__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 0.0625rem;
  border-radius: 50%;
  background: var(--_alert-icon);
  color: #fff;
  font-size: 0.6875rem;
  font-weight: 700;
  line-height: 1;
}
.simple-alert__content {
  flex: 1;
  min-width: 0;
}
.simple-alert__title {
  font-weight: 600;
}
.simple-alert__close {
  flex-shrink: 0;
  border: none;
  background: transparent;
  color: var(--_alert-icon, var(--text-muted));
  cursor: pointer;
  font-size: 0.875rem;
  line-height: 1;
  padding: 0 0.125rem;
}
</style>
