<template>
  <pre class="tool-code-block" :class="`is-${variant}`"><slot>{{ text }}</slot></pre>
</template>

<script setup lang="ts">
withDefaults(defineProps<{
  text?: string
  variant?: 'code' | 'help'
}>(), {
  text: '',
  variant: 'code',
})
</script>
