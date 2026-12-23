<template>
  <div class="settings-section">
    <h2 v-if="title !== undefined" class="section-title">{{ title }}</h2>
    <p v-if="description !== undefined" class="section-desc">{{ description }}</p>
    <slot />
  </div>
</template>

<script setup lang="ts">
defineProps<{
  title?: string
  description?: string
}>()
</script>

<style scoped>
.settings-section {
  min-width: min(25rem, 100%);
  max-width: 1000px;
  margin: 0 auto;
}

.section-title {
  font-size: 1.125rem;
  font-weight: 600;
  font-family: var(--font-ui);
  margin: 1.25rem 0 1.25rem 0;
  color: var(--text-primary);
}

.section-desc {
  font-size: 0.8125rem;
  color: var(--text-secondary);
  margin: 0.75rem 0;
  line-height: 1.5;
}
</style>
