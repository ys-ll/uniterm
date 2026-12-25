<template>
  <div class="simple-pagination">
    <select
      v-if="pageSizes?.length"
      class="simple-pagination__size"
      :value="String(selectedSize)"
      @change="onSizeChange"
    >
      <option v-for="s in pageSizes" :key="s" :value="String(s)">{{ s }}</option>
    </select>
    <button
      type="button"
      class="simple-pagination__btn simple-pagination__nav"
      :disabled="currentPage <= 1"
      aria-label="Previous page"
      @click="go(currentPage - 1)"
    ><ChevronLeft size="0.875rem" /></button>
    <template v-for="(item, idx) in items" :key="`${item}-${idx}`">
      <button
        v-if="typeof item === 'number'"
        type="button"
        class="simple-pagination__btn"
        :class="{ active: item === currentPage }"
        @click="go(item)"
      >{{ item }}</button>
      <button
        v-else
        type="button"
        class="simple-pagination__btn simple-pagination__ellipsis"
        @click="jumpMore(item)"
      >…</button>
    </template>
    <button
      type="button"
      class="simple-pagination__btn simple-pagination__nav"
      :disabled="currentPage >= totalPages"
      aria-label="Next page"
      @click="go(currentPage + 1)"
    ><ChevronRight size="0.875rem" /></button>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight } from '@lucide/vue'

const props = withDefaults(defineProps<{
  total: number
  pageSize: number
  currentPage: number
  pageSizes?: number[]
  pagerCount?: number
}>(), {
  pagerCount: 7,
})

const emit = defineEmits<{
  (e: 'current-change', page: number): void
  (e: 'size-change', size: number): void
}>()

const totalPages = computed(() => Math.max(1, Math.ceil((props.total || 0) / Math.max(1, props.pageSize))))

type PageItem = number | 'prev-more' | 'next-more'

const items = computed<PageItem[]>(() => {
  const total = totalPages.value
  const count = Math.max(5, Math.min(props.pagerCount, total))
  if (total <= count) {
    return Array.from({ length: total }, (_, i) => i + 1)
  }
  const current = Math.min(total, Math.max(1, props.currentPage))
  const half = Math.floor(count / 2)
  let start = Math.max(1, current - half)
  let end = start + count - 1
  if (end > total) {
    end = total
    start = Math.max(1, end - count + 1)
  }
  const result: PageItem[] = []
  if (start > 1) {
    result.push(1)
    if (start > 2) result.push('prev-more')
  }
  for (let p = start; p <= end; p++) result.push(p)
  if (end < total) {
    if (end < total - 1) result.push('next-more')
    result.push(total)
  }
  return result
})

const selectedSize = ref(props.pageSize)
watch(() => props.pageSize, (v) => {
  selectedSize.value = v
})

function go(page: number) {
  const target = Math.min(totalPages.value, Math.max(1, page))
  if (target === props.currentPage) return
  emit('current-change', target)
}

function jumpMore(kind: 'prev-more' | 'next-more') {
  const step = Math.max(1, props.pagerCount - 2)
  go(kind === 'prev-more' ? props.currentPage - step : props.currentPage + step)
}

async function onSizeChange(e: Event) {
  const size = Number((e.target as HTMLSelectElement).value)
  if (!Number.isFinite(size) || size === props.pageSize) return
  selectedSize.value = size
  emit('size-change', size)
  await nextTick()
  if (props.pageSize !== size) selectedSize.value = props.pageSize
}
</script>

<style scoped>
.simple-pagination {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-size: 0.75rem;
  color: var(--text-secondary);
}
.simple-pagination__size {
  height: 1.5rem;
  padding: 0 0.25rem;
  margin-right: 0.25rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 4px);
  background: var(--bg-elevated);
  color: var(--text-primary);
  font-size: 0.75rem;
  outline: none;
}
.simple-pagination__size:focus {
  border-color: var(--accent);
}
.simple-pagination__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.5rem;
  height: 1.5rem;
  padding: 0 0.375rem;
  border: none;
  border-radius: var(--radius-sm, 4px);
  background: transparent;
  color: var(--text-secondary);
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}
.simple-pagination__btn:hover:not(:disabled) {
  color: var(--accent);
  background: var(--bg-hover);
}
.simple-pagination__btn.active {
  background: var(--accent);
  color: var(--on-accent, #fff);
}
.simple-pagination__btn.active:hover:not(:disabled) {
  color: var(--on-accent, #fff);
  background: var(--accent);
}
.simple-pagination__btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.simple-pagination__ellipsis {
  color: var(--text-muted);
}
.simple-pagination__nav {
  font-size: 0.875rem;
}
</style>
