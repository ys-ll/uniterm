<template>
  <button
    v-if="compact"
    type="button"
    class="rdp-keys-trigger-icon"
    :aria-label="t('remoteDesktop.sendKeys')"
    :title="t('remoteDesktop.sendKeys')"
    :disabled="disabled"
    @click.stop="toggleMenu"
  >
    <Keyboard :size="16" />
  </button>
  <button
    v-else
    type="button"
    class="rdp-keys-trigger-text"
    :disabled="disabled"
    @click.stop="toggleMenu"
  >
    {{ t('remoteDesktop.sendKeys') }}
  </button>
  <Menu
    ref="menuRef"
    v-model:visible="menuVisible"
    :teleported="teleported"
    align="end"
  >
    <MenuItem
      v-for="item in items"
      :key="item.id"
      :class="{ disabled }"
      @click="choose(item.id)"
    >{{ item.label }}</MenuItem>
  </Menu>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { Keyboard } from '@lucide/vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import { useI18n } from '../i18n'

const { t } = useI18n()

// Shortcut menu shared by the remote-desktop status bar and fullscreen
// toolbar. Carries only combos the local OS reserves before they can reach
// the webview (Ctrl+Alt+Del, Win+L) plus a few conveniences; ordinary keys
// pass through the keyboard capture already.
// `teleported` must stay false inside the fullscreen toolbar: a body portal
// is invisible there (same constraint as the toolbar selects). Menu renders
// in place in that mode and compensates for the toolbar's transform.
const props = withDefaults(defineProps<{
  // Icon-only trigger matching the fullscreen toolbar buttons; the default
  // text trigger matches the status bar's fullscreen button.
  compact?: boolean
  disabled?: boolean
  teleported?: boolean
}>(), { compact: false, disabled: false, teleported: true })

const emit = defineEmits<{
  send: [id: string]
  closed: []
}>()

const items = [
  { id: 'cad', label: 'Ctrl+Alt+Del' },
  { id: 'ctrlShiftEsc', label: 'Ctrl+Shift+Esc' },
  { id: 'win', label: 'Win' },
  { id: 'winL', label: 'Win+L' },
  { id: 'altTab', label: 'Alt+Tab' },
  { id: 'altF4', label: 'Alt+F4' },
] as const

const menuRef = ref<InstanceType<typeof Menu> | null>(null)
const menuVisible = ref(false)

function toggleMenu(e: MouseEvent) {
  if (props.disabled) return
  const anchor = e.currentTarget as HTMLElement | null
  if (anchor) menuRef.value?.toggle(anchor)
}

function choose(id: string) {
  if (props.disabled) return
  menuVisible.value = false
  emit('send', id)
}

watch(menuVisible, (visible) => {
  if (!visible) emit('closed')
})
watch(() => props.disabled, (disabled) => {
  if (disabled) menuVisible.value = false
})
</script>

<style scoped>
/* Text trigger mirrors the status bar's fullscreen button. */
.rdp-keys-trigger-text {
  border: 1px solid var(--border-default);
  background: transparent;
  color: var(--text-muted);
  font-size: 0.75rem;
  padding: 1px 0.625rem;
  border-radius: var(--radius-sm);
}
.rdp-keys-trigger-text:hover:not(:disabled) {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.rdp-keys-trigger-text:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
/* Icon trigger mirrors the fullscreen toolbar buttons. */
.rdp-keys-trigger-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 1.875rem;
  height: 1.875rem;
  padding: 0;
  border: 0;
  border-radius: 0.25rem;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  outline: none;
}
.rdp-keys-trigger-icon:hover:not(:disabled),
.rdp-keys-trigger-icon:focus-visible {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.rdp-keys-trigger-icon:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}
</style>
