<template>
  <div ref="anchor" class="sync-button">
    <button type="button" class="btn btn-primary" :disabled="busy" @click="run('auto')">
      <LoaderCircle v-if="syncing" class="sync-spinner" :size="14" />
      {{ t('settings.syncNow') }}
    </button>
    <button
      type="button"
      class="btn btn-primary btn-icon"
      :disabled="busy"
      :aria-label="t('common.more')"
      :aria-expanded="visible"
      aria-haspopup="menu"
      @click.stop="anchor && menu?.toggle(anchor)"
    >
      <ChevronDown :size="15" />
    </button>
    <Menu ref="menu" v-model:visible="visible">
      <div role="menu">
        <MenuItem
          v-for="option in options"
          :key="option.direction"
          iconic
          :icon="option.icon"
          role="menuitem"
          tabindex="0"
          @click="run(option.direction)"
          @keydown.enter.prevent="run(option.direction)"
          @keydown.space.prevent="run(option.direction)"
        >
          {{ t(option.label) }}
        </MenuItem>
      </div>
    </Menu>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowRightLeft, ArrowUp, ChevronDown, LoaderCircle } from '@lucide/vue'
import { useI18n } from '../i18n'
import type { SyncDirection } from '../stores/syncStore'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'

const props = defineProps<{ syncing: boolean; disabled: boolean }>()
const emit = defineEmits<{ sync: [direction: SyncDirection] }>()
const { t } = useI18n()
const anchor = ref<HTMLElement>()
const menu = ref<InstanceType<typeof Menu>>()
const visible = ref(false)
const busy = computed(() => props.syncing || props.disabled)
const options = [
  { direction: 'auto', label: 'settings.syncDetect', icon: ArrowRightLeft },
  { direction: 'push', label: 'settings.syncPush', icon: ArrowUp },
  { direction: 'pull', label: 'settings.syncPull', icon: ArrowDown },
] as const

watch(busy, value => {
  if (value) visible.value = false
})

function run(direction: SyncDirection) {
  visible.value = false
  if (!busy.value) emit('sync', direction)
}
</script>

<style scoped>
.sync-button {
  display: inline-flex;
  vertical-align: middle;
}

.sync-button > .btn:first-child {
  border-radius: var(--radius-sm) 0 0 var(--radius-sm);
}

.sync-button > .btn-icon {
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
  border-left-color: color-mix(in srgb, var(--on-accent) 35%, transparent);
}

.sync-button > .btn-icon[aria-expanded="true"] {
  filter: brightness(0.9);
}

.sync-spinner {
  animation: spin 0.8s linear infinite;
}
</style>
