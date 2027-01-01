<template>
  <span v-if="!rows">—</span>
  <button v-else type="button" class="related-link" :disabled="!rows.length"
    :title="t('container.running') + ' / ' + t('container.fTotal')"
    @click.stop="open">{{ running }} / {{ rows.length }}</button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type { ContainerInfo } from '../types/container'
import type { RelatedFilter } from '../utils/containerRelations'

const props = defineProps<{ kind: RelatedFilter['kind']; name: string; rows?: ContainerInfo[] }>()
const emit = defineEmits<{ (e: 'open', filter: RelatedFilter): void }>()
const { t } = useI18n()
const running = computed(() => props.rows?.filter(c => c.state === 'running').length ?? 0)
function open() {
  if (props.rows?.length) emit('open', { kind: props.kind, name: props.name, ids: new Set(props.rows.map(c => c.id)) })
}
</script>

<style scoped>
.related-link {
  padding: 0;
  border: 0;
  background: none;
  font: inherit;
  font-variant-numeric: tabular-nums;
  color: var(--el-color-primary);
  cursor: pointer;
}
.related-link:hover { color: var(--el-color-primary-light-3); }
.related-link:disabled { color: var(--text-muted); cursor: default; }
</style>
