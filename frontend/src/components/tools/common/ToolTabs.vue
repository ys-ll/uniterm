<template>
  <div class="hash-tab-bar">
    <el-radio-group :model-value="modelValue" size="small" @update:model-value="onUpdate">
      <el-radio-button v-for="opt in options" :key="opt.value" :value="opt.value">
        {{ opt.label }}
      </el-radio-button>
    </el-radio-group>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  modelValue: string
  options: Array<{ value: string; label: string }>
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

function onUpdate(value: string | number | boolean | undefined) {
  emit('update:modelValue', String(value ?? ''))
}
</script>
