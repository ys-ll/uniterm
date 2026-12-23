<template>
  <div
    class="simple-progress"
    :class="[status ? `is-${status}` : '', { 'is-indeterminate': indeterminate }]"
  >
    <div
      class="simple-progress__track"
      :style="{ height: `${strokeWidth}px`, borderRadius: `${strokeWidth / 2}px` }"
    >
      <div
        class="simple-progress__bar"
        :style="indeterminate ? undefined : { width: `${clamped}%` }"
      />
    </div>
    <span v-if="showText" class="simple-progress__text">{{ Math.round(clamped) }}%</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  percentage: number
  status?: 'success' | 'warning' | 'exception'
  strokeWidth?: number
  indeterminate?: boolean
  showText?: boolean
}>(), {
  strokeWidth: 6,
  indeterminate: false,
  showText: true,
})

const clamped = computed(() => Math.min(100, Math.max(0, Number(props.percentage) || 0)))
</script>

<style scoped>
.simple-progress {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  min-width: 0;
}
.simple-progress__track {
  flex: 1;
  min-width: 0;
  background: var(--bg-hover);
  overflow: hidden;
  position: relative;
}
.simple-progress__bar {
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
  transition: width 0.2s ease;
}
.simple-progress.is-success .simple-progress__bar {
  background: var(--success);
}
.simple-progress.is-warning .simple-progress__bar {
  background: var(--warning);
}
.simple-progress.is-exception .simple-progress__bar {
  background: var(--error);
}
.simple-progress.is-indeterminate .simple-progress__bar {
  width: 40%;
  animation: simple-progress-slide 1.2s ease-in-out infinite;
}
.simple-progress__text {
  flex-shrink: 0;
  min-width: 2.5rem;
  font-size: 0.75rem;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}
@keyframes simple-progress-slide {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(250%); }
}
</style>
