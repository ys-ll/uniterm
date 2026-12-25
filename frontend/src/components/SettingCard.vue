<template>
  <div class="setting-card">
    <div class="setting-info">
      <div v-if="title !== undefined" class="setting-title">{{ title }}</div>
      <div v-if="description !== undefined" class="setting-desc">{{ description }}</div>
      <slot name="info" />
    </div>
    <div class="setting-control" :class="controlClass">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  title?: string
  description?: string
  controlClass?: string
}>()
</script>

<style scoped>
.setting-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.875rem 1.125rem;
  background: transparent;
  transition: background-color 0.12s ease;
}

.setting-card:hover {
  background: var(--bg-hover);
}

.setting-info {
  flex: 1;
  min-width: 0;
}

.setting-title {
  font-size: 0.8125rem;
  font-weight: 500;
  font-family: var(--font-ui);
  color: var(--text-primary);
  margin-bottom: 0.125rem;
}

.setting-desc {
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
  line-height: 1.4;
}

.setting-control {
  flex-shrink: 0;
  min-width: 13.125rem;
}

.setting-control.action-control {
  min-width: 0;
  display: flex;
  justify-content: flex-end;
}
</style>
