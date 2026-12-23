<template>
  <div class="settings-group">
    <slot />
  </div>
</template>

<script setup lang="ts">
</script>

<style scoped>
/* One bordered surface per logical group; rows inside are separated by
   hairline dividers instead of each carrying its own box. */
.settings-group {
  display: flex;
  flex-direction: column;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  overflow: hidden;
  backdrop-filter: blur(0.5rem);
}

.settings-group > * + * {
  border-top: 1px solid var(--border-subtle);
}
</style>
