<template>
  <el-table-column :width="uiPx(40)" align="center" fixed="left">
    <template #header>
      <el-checkbox :model-value="!!batch.total && batch.count === batch.total"
        :indeterminate="batch.count > 0 && batch.count < batch.total"
        :aria-label="t('batch.selectAll')" :disabled="batch.busy || !batch.total"
        @click.stop @change="batch.toggleAll" />
    </template>
    <template #default="{ row }">
      <el-checkbox :model-value="batch.checked(row)" :aria-label="batch.label(row)"
        :disabled="batch.busy || !batch.selectable(row)" @click.stop @change="batch.toggle(row)" />
    </template>
  </el-table-column>
</template>

<script setup lang="ts">
import type { ContainerBatch } from '../composables/useContainerBatch'
import { useI18n } from '../i18n'
import { uiPx } from '../utils/uiScale'
defineProps<{ batch: ContainerBatch }>()
const { t } = useI18n()
</script>

<style scoped>
.el-checkbox { height: 1.25rem; vertical-align: middle; }
</style>
