<template>
  <!-- Tab-strip context menu shared by the sidebar and the bottom panel, so
       both strips offer exactly the same actions. Owns its <Menu> instance
       (like ConnectionContextMenu) instead of filling a host slot — the host
       only keeps a ref and calls openAt(). Top section: move the
       right-clicked tab to the other dock (its current dock is checked;
       hidden when the menu was opened from the strip's empty area). Bottom
       section: toggle which views are visible at all (same
       AppSettings.sidebarTabs as the Settings card), including "connections"
       itself. -->
  <Menu ref="menuRef" v-model:visible="visible">
    <template v-if="targetView">
      <MenuSubmenu v-if="!uiLayout.narrowLayout" :label="t('sidebar.moveTo')" :icon="ArrowLeftRight">
        <MenuItem
          v-for="loc in DOCKS"
          :key="loc"
          iconic
          :icon="LOCATION_ICONS[loc]"
          @click="moveTo(loc)"
        >
          {{ t(LOCATION_LABELS[loc]) }}
          <span v-if="currentLocation === loc" class="panel-tab-check">✓</span>
        </MenuItem>
      </MenuSubmenu>
      <MenuDivider v-if="!uiLayout.narrowLayout" />
    </template>
    <!-- Tab visibility toggles collapsed into a "面板" submenu (shared by the
         sidebar and the bottom panel strips). -->
    <MenuSubmenu :label="t('sidebar.panelsMenu')" :icon="LayoutGrid">
      <MenuItem
        v-for="tab in stripTabs"
        :key="tab.key"
        iconic
        :icon="tabIcon(tab.key)"
        @click="onTabVisibilityClick(tab.key)"
      >
        {{ t(tab.labelKey) }}
        <span v-if="tabVisible(tab.key)" class="panel-tab-check">✓</span>
      </MenuItem>
    </MenuSubmenu>
    <!-- Tab-name display mode: icon-only / active tab only / all tabs
         (device-local preference). -->
    <MenuSubmenu :label="t('sidebar.tabNames')" :icon="Type">
      <MenuItem
        v-for="mode in TAB_NAME_MODES"
        :key="mode.value"
        iconic
        :icon="mode.icon"
        @click="uiLayout.setPanelTabLabels(mode.value)"
      >
        {{ t(mode.labelKey) }}
        <span v-if="uiLayout.panelTabLabels === mode.value" class="panel-tab-check">✓</span>
      </MenuItem>
    </MenuSubmenu>
  </Menu>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Component } from 'vue'
import { ArrowLeftRight, LayoutGrid, Type, PanelLeft, PanelRight, PanelBottom, EyeOff, CircleDot, List, Plug, FolderOpen, Activity, Waypoints, SquareSlash, Clock, Send, StickyNote, Sparkles, SquareTerminal } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useUiLayoutStore, type PanelLocation, type SidebarView } from '../stores/uiLayoutStore'
import { useSettingsStore } from '../stores/settingsStore'
import { SIDEBAR_TAB_DEFAULTS, SIDEBAR_TAB_ORDER } from '../types/settings'
import { isWebServerMode } from '../services/webSftpBridge'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import MenuDivider from './MenuDivider.vue'

const { t } = useI18n()
const uiLayout = useUiLayoutStore()
const settingsStore = useSettingsStore()
// Tunnels are desktop-only; keep them out of the visibility menu on the web.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
const stripTabs = computed(() =>
  SIDEBAR_TAB_ORDER.filter(tab => !(webServerMode.value && tab.key === 'tunnels'))
)

const DOCKS: PanelLocation[] = ['sidebar', 'right', 'bottom']

// Leading icons for the dock destinations of the "move to" submenu.
const LOCATION_ICONS: Record<PanelLocation, Component> = {
  sidebar: PanelLeft,
  right: PanelRight,
  bottom: PanelBottom,
}

// Per-view icons for the sidebar/bottom-panel tab visibility toggles.
const TAB_ICONS: Record<string, Component> = {
  connections: Plug,
  files: FolderOpen,
  monitor: Activity,
  tunnels: Waypoints,
  quickCommands: SquareSlash,
  macros: CircleDot,
  history: Clock,
  commandSend: Send,
  notes: StickyNote,
  ai: Sparkles,
  tmux: SquareTerminal,
}
function tabIcon(key: string): Component {
  return TAB_ICONS[key] || LayoutGrid
}

// Tab-name display modes (device-local uiLayout preference).
const TAB_NAME_MODES: { value: 'none' | 'active' | 'all'; labelKey: string; icon: Component }[] = [
  { value: 'none', labelKey: 'sidebar.tabNamesNone', icon: EyeOff },
  { value: 'active', labelKey: 'sidebar.tabNamesActive', icon: CircleDot },
  { value: 'all', labelKey: 'sidebar.tabNamesAll', icon: List },
]

const LOCATION_LABELS: Record<PanelLocation, string> = {
  sidebar: 'sidebar.locSidebar',
  right: 'sidebar.locRight',
  bottom: 'sidebar.locBottom',
}

const visible = ref(false)
const menuRef = ref<InstanceType<typeof Menu> | null>(null)
const emit = defineEmits<{
  /** A previously hidden view was re-shown and brought to the foreground. */
  (e: 'show', view: string): void
}>()

// The tab the menu's "move to" acts on: set by the host when the user
// right-clicks a specific tab button (undefined → submenu hidden, e.g.
// right-click on the strip's empty area).
const targetView = ref<string | undefined>(undefined)

const currentLocation = computed(() => (targetView.value ? uiLayout.panelLocation(targetView.value) : null))

function openAt(x: number, y: number, view?: string) {
  targetView.value = view
  menuRef.value?.openAt(x, y)
}

function moveTo(loc: PanelLocation) {
  if (!targetView.value || currentLocation.value === loc) return
  uiLayout.movePanel(targetView.value, loc, Number.MAX_SAFE_INTEGER)
  // The move is a one-shot action — close the menu once done.
  visible.value = false
}

function tabVisible(key: string): boolean {
  return settingsStore.settings.sidebarTabs?.[key] ?? SIDEBAR_TAB_DEFAULTS[key] ?? true
}

// Show/hide the view's tab everywhere; the store handles active-view
// fallbacks when hiding. Re-showing a hidden view brings it to the foreground:
// showView() marks it visible, activates it in its dock and opens that dock;
// the host then reveals the left sidebar if needed and runs companion setup.
function onTabVisibilityClick(key: string) {
  if (tabVisible(key)) {
    uiLayout.setViewVisible(key, false)
    return
  }
  uiLayout.showView(key as SidebarView)
  emit('show', key)
}

defineExpose({ openAt })
</script>

<style scoped>
.panel-tab-check {
  margin-left: auto;
  padding-left: 0.75rem;
  font-size: 0.6875rem;
  color: var(--accent);
}
</style>
