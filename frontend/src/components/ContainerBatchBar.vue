<template>
  <div v-if="batch.count" class="batch-bar">
    <span>{{ t('sftp.selectionStats', { count: batch.count }) }}</span>
    <el-button v-for="op in batch.actions" :key="op.action" size="small"
      :type="op.action === 'rm' ? 'danger' : 'default'" plain
      :disabled="batch.busy || !op.count" @click="batch.run(op.action)">
      {{ op.label }}{{ op.count && op.count !== batch.count ? ' (' + op.count + ')' : '' }}
    </el-button>
    <el-button link size="small" :disabled="batch.busy" @click="batch.clear">{{ t('common.cancel') }}</el-button>
    <el-icon v-if="batch.busy" class="is-loading"><Loading /></el-icon>
  </div>
</template>

<script setup lang="ts">
import { Loading } from '@element-plus/icons-vue'
import type { ContainerBatch } from '../composables/useContainerBatch'
import { useI18n } from '../i18n'
defineProps<{ batch: ContainerBatch }>()
const { t } = useI18n()
</script>

<style scoped>
.batch-bar {
  display: flex;
  flex-wrap: wrap;
  flex-shrink: 0;
  align-items: center;
  gap: .5rem;
  padding: .375rem .625rem;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--bg-elevated);
  font-size: .8125rem;
}
.batch-bar .el-button { margin: 0; }
</style>
