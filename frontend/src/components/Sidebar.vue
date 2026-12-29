<template>
  <div
    ref="panelEl"
    class="dock-panel"
    :class="[legacyClass, { resizing: isResizing, 'drag-over': stripDragOver }]"
    v-show="dockVisible"
    :style="dockStyle"
  >
    <div class="resize-handle" :class="{ hint: resizeHint }" @mousedown="onResizeStart" />

    <!-- Tab strip: one icon button per view docked here. Icon-only by
         default; the active tab spells its panel name out (all do with the
         tab-names preference on; the bottom strip always labels). Tooltip
         adds the toggle shortcut. -->
    <div
      ref="stripHeaderEl"
      class="dock-strip"
      @contextmenu.prevent="onTabStripContextMenu"
      @dragover="onStripDragOver"
      @drop.prevent="onStripDrop"
    >
      <button
        v-for="key in stripVisibleKeys"
        :key="key"
        class="dock-tab"
        :data-strip-tab="key"
        :class="{ active: activeView === key, labeled: showTabLabel(key), 'drop-before': tabDropIndicator?.key === key && tabDropIndicator?.position === 'before', 'drop-after': tabDropIndicator?.key === key && tabDropIndicator?.position === 'after' }"
        :title="tabTooltip(key)"
        draggable="true"
        @dragstart="onTabDragStart($event, key)"
        @dragend="onTabDragEnd"
        @dragover="onTabDragOver($event, key)"
        @drop.prevent.stop="onTabDrop($event, key)"
        @contextmenu.prevent.stop="onTabContextMenu($event, key)"
        @click="onTabClick(key)"
      >
        <el-icon :size="iconSize"><component :is="PANEL_VIEW_ICONS[key]" /></el-icon>
        <span v-if="showTabLabel(key)" class="dock-tab-label">{{ t(tabTitleKey(key)) }}</span>
      </button>
      <span class="dock-strip-spacer" />
      <!-- More menu of the active panel (move to dock / hide), left of the
           collapse button. Overflowed tabs fold into the same menu when the
           strip runs out of width; picking one pins it onto the strip's
           last visible slot (useStripOverflow rules ②/③, display-only). -->
      <div ref="stripActionsEl" class="strip-actions">
        <button
          v-if="activeView"
          class="panel-more-btn"
          :title="t('common.more')"
          @click.stop="toggleMoreMenu($event)"
        >
          <el-icon size="0.875rem"><MoreHorizontal /></el-icon>
        </button>
        <Menu ref="moreMenuRef" v-model:visible="moreMenuVisible">
          <!-- ① Folded-out tabs (rule ②③): icon + name, same as clicking
               their strip tab. -->
          <template v-if="stripOverflowKeys.length">
            <MenuItem
              v-for="key in stripOverflowKeys"
              :key="key"
              iconic
              :icon="PANEL_VIEW_ICONS[key]"
              @click="onOverflowSelect(key); moreMenuVisible = false"
            >{{ t(tabTitleKey(key)) }}</MenuItem>
            <MenuDivider />
          </template>
          <!-- ② Panel-specific items, keyed by view, then the common
               移动到 / 隐藏面板 pair. Each section ends with its own divider
               so it separates cleanly from the common pair. -->
          <template v-if="activeView === 'connections'">
            <MenuSubmenu :label="t('sidebar.displayMode')" :icon="Network">
              <MenuItem
                iconic
                :icon="settingsStore.settings.connectionsDisplayMode === 'full' ? Check : undefined"
                @click="settingsStore.settings.connectionsDisplayMode = 'full'; settingsStore.save()"
              >{{ t('sidebar.displayModeFull') }}</MenuItem>
              <MenuItem
                iconic
                :icon="settingsStore.settings.connectionsDisplayMode === 'compact' ? Check : undefined"
                @click="settingsStore.settings.connectionsDisplayMode = 'compact'; settingsStore.save()"
              >{{ t('sidebar.displayModeCompact') }}</MenuItem>
            </MenuSubmenu>
            <!-- Host rows show the hover star/⋯ buttons unless the menu style
                 is 'rightclick' (same rule as the connection list). -->
            <MenuItem
              iconic
              :icon="settingsStore.settings.hostListMenuStyle !== 'rightclick' ? Check : undefined"
              @click="settingsStore.settings.hostListMenuStyle = settingsStore.settings.hostListMenuStyle === 'rightclick' ? 'button' : 'rightclick'; settingsStore.save()"
            >{{ t('sidebar.showFloatingButtons') }}</MenuItem>
            <MenuDivider />
          </template>

          <template v-else-if="activeView === 'quickCommands'">
            <MenuSubmenu :label="t('sidebar.displayMode')" :icon="SquareTerminal">
              <MenuItem
                iconic
                :icon="settingsStore.settings.quickCommandsDisplayMode === 'list' ? Check : undefined"
                @click="settingsStore.settings.quickCommandsDisplayMode = 'list'; settingsStore.save()"
              >{{ t('sidebar.displayStyleList') }}</MenuItem>
              <MenuItem
                iconic
                :icon="settingsStore.settings.quickCommandsDisplayMode === 'buttons' ? Check : undefined"
                @click="settingsStore.settings.quickCommandsDisplayMode = 'buttons'; settingsStore.save()"
              >{{ t('sidebar.displayStyleButtons') }}</MenuItem>
            </MenuSubmenu>
            <MenuDivider />
          </template>

          <template v-else-if="activeView === 'monitor'">
            <!-- Open the full monitor tab for this connection (the sidebar's
                 pinned button was removed in favour of this menu item). -->
            <MenuItem iconic :icon="Activity" @click="openFullMonitor">{{ t('companion.openFullMonitor') }}</MenuItem>
            <MenuDivider />
            <MenuSubmenu :label="t('monitor.sectionConfig')" :icon="Activity">
              <template v-for="sec in MONITOR_SECTIONS" :key="sec.key">
                <!-- Sub-sections (per-core / per-disk / per-NIC) stay listed
                     even when their parent section is off — the check
                     reflects the effective state (parent off ⇒ unchecked). -->
                <MenuItem
                  iconic
                  :icon="monitorSectionOn(sec.key) ? Check : undefined"
                  @click="toggleMonitorSection(sec.key)"
                >{{ t(sec.labelKey) }}</MenuItem>
              </template>
            </MenuSubmenu>
            <MenuDivider />
          </template>
          <MenuSubmenu v-if="!uiLayout.narrowLayout" :label="t('sidebar.moveTo')" :icon="ArrowRightLeft">
            <MenuItem
              v-for="loc in DOCKS"
              :key="loc"
              iconic
              :icon="activeView && uiLayout.effectiveLocation(activeView) === loc ? Check : undefined"
              @click="moveToDock(loc)"
            >{{ t(LOCATION_LABELS[loc]) }}</MenuItem>
          </MenuSubmenu>
          <MenuItem iconic :icon="X" @click="hideActivePanel">{{ t('sidebar.hidePanel') }}</MenuItem>
        </Menu>
        <button class="icon-btn" @click="emit('collapse')" :title="t('common.collapse')">
          <el-icon size="0.875rem"><X /></el-icon>
        </button>
      </div>
    </div>

    <!-- Teleport target for views docked to this panel (bottom/right only;
         the left dock's bodies live in the slot). Always in the DOM (the
         panel root only v-shows) so conditional <Teleport>s can resolve it
         at any time. -->
    <div v-if="bodyId" :id="bodyId" class="dock-panel-body">
      <!-- Empty panel: the toggle button opens it even with nothing docked;
           offer one-click docking for the views living elsewhere. -->
      <div v-if="tabKeys.length === 0" class="dock-panel-empty">
        <div class="empty-hint">{{ t('sidebar.sidebarEmpty') }}</div>
        <div class="empty-actions">
          <button
            v-for="key in dockableViews"
            :key="key"
            class="empty-chip"
            @click="uiLayout.movePanel(key, dock, Number.MAX_SAFE_INTEGER)"
          >
            <el-icon size="0.75rem"><component :is="PANEL_VIEW_ICONS[key]" /></el-icon>
            {{ t(tabTitleKey(key)) }}
          </button>
        </div>
      </div>
    </div>

    <!-- Left-dock instance: the view bodies (DockHost tree) come from the slot. -->
    <template v-else>
      <!-- Empty sidebar: dockable-panel chips (same look as the bottom
           panel's empty state). -->
      <div v-if="tabKeys.length === 0" class="dock-panel-empty">
        <div class="empty-hint">{{ t('sidebar.sidebarEmpty') }}</div>
        <div class="empty-actions">
          <button
            v-for="key in dockableViews"
            :key="key"
            class="empty-chip"
            @click="uiLayout.movePanel(key, dock, Number.MAX_SAFE_INTEGER)"
          >
            <el-icon size="0.75rem"><component :is="PANEL_VIEW_ICONS[key]" /></el-icon>
            {{ t(tabTitleKey(key)) }}
          </button>
        </div>
      </div>
      <slot />
    </template>

    <!-- Tab-strip context menu — identical actions on every dock (visibility
         toggles + 面板位置). -->
    <PanelStripMenu ref="tabStripMenuRef" @show="onPanelShown" />

    <!-- Hidden label-text probe: one span per tab rendered with the real
         .dock-tab-label styles, so useStripOverflow can check rule ① (do the
         labels fit?) before any label is rendered. -->
    <div ref="probeEl" class="dock-tab-probe" aria-hidden="true">
      <span v-for="key in tabKeys" :key="key" class="dock-tab-label" :data-probe-tab="key">{{ t(tabTitleKey(key)) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { Check, MoreHorizontal, X, Network, FolderTree, Activity, ArrowRightLeft, Zap, Clock, Send, NotebookPen, Sparkles, SquareTerminal, CircleDot } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useUiLayoutStore, DOCK_MIN_SIZE, type PanelLocation, type SidebarView } from '../stores/uiLayoutStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useLocalStateStore } from '../stores/localStateStore'
import { useCompanionStore } from '../stores/companionStore'
import { SIDEBAR_TAB_DEFAULTS, SIDEBAR_TAB_ORDER, monitorSectionEnabled } from '../types/settings'
import { usePanelStore } from '../stores/panelStore'
import { usePanelStripDrag } from '../composables/usePanelStripDrag'
import { useStripOverflow } from '../composables/useStripOverflow'
import { shortcutSuffix, PANEL_VIEW_ACTIONS } from '../composables/shortcutHint'
import { isWebServerMode } from '../services/webSftpBridge'
import PanelStripMenu from './PanelStripMenu.vue'
import Menu from './Menu.vue'
import MenuDivider from './MenuDivider.vue'
import MenuItem from './MenuItem.vue'
import MenuSubmenu from './MenuSubmenu.vue'

/**
 * Sidebar — the reusable dockable-panel shell ("sidebar 上面放不同的
 * panel"). App.vue instantiates it three times: dock="sidebar" (left, view
 * bodies via slot), dock="bottom" and dock="right" (bodies teleport into
 * the #id target). Each instance owns one dock's tab strip (with overflow
 * folding + drag & drop), its resize handle and its collapse button.
 */
const props = defineProps<{
  /** Which dock this instance renders: 'sidebar' (left) | 'bottom' | 'right'. */
  dock: 'sidebar' | 'bottom' | 'right'
  /** Teleport-target id for the body div (bottom: bottom-panel-body, right:
   *  right-panel-body). The left dock has none — bodies come from the slot. */
  bodyId?: string
  /** Left dock only: App-owned strip visibility (sidebarVisible). The
   *  bottom/right docks derive their visibility from uiLayout. */
  visible?: boolean
}>()

const emit = defineEmits<{
  (e: 'collapse'): void
  /** A view was activated from this strip (tab click / overflow menu). */
  (e: 'select', view: string): void
  /** Ask the host to reveal the left dock (App-owned sidebarVisible). */
  (e: 'reveal'): void
}>()

const { t, locale } = useI18n()
const uiLayout = useUiLayoutStore()
const settingsStore = useSettingsStore()
const localState = useLocalStateStore()
const companionStore = useCompanionStore()
const panelStore = usePanelStore()

// Legacy class names kept so global CSS (App.vue's glass blur etc.) keeps
// matching the roots it styled before the merge.
const legacyClass = computed(() =>
  props.dock === 'sidebar' ? 'sidebar' : props.dock === 'bottom' ? 'bottom-panel' : 'right-panel'
)

// Tunnels are desktop-only (forward ports bind on the worker host); the
// strip tab and the docking chips stay hidden in web deployments on every
// dock (the old right rail missed this filter — unified here).
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
const notWebOnlyView = (key: string) => !(webServerMode.value && key === 'tunnels')

function tabVisible(key: string): boolean {
  return settingsStore.settings.sidebarTabs?.[key] ?? SIDEBAR_TAB_DEFAULTS[key] ?? true
}

// Icon per dockable panel view, used by this shell's tab strip and the
// "..." overflow menu. Keyed by the view ids of SIDEBAR_TAB_ORDER.
const PANEL_VIEW_ICONS: Record<string, any> = {
  connections: Network,
  files: FolderTree,
  monitor: Activity,
  tunnels: ArrowRightLeft,
  quickCommands: Zap,
  macros: CircleDot,
  history: Clock,
  commandSend: Send,
  notes: NotebookPen,
  ai: Sparkles,
  tmux: SquareTerminal,
}

// This dock's tabs: visible views effectively docked here, in persisted
// order (none in narrow layout — everything merges into the left sidebar).
const tabKeys = computed(() =>
  uiLayout.orderedViews.filter(key =>
    notWebOnlyView(key) && tabVisible(key) && uiLayout.effectiveLocation(key) === props.dock
  )
)

// Empty-panel chips: views still docked elsewhere (one click docks them
// here). Fixed SIDEBAR_TAB_ORDER — the hint list must not jump around as
// the user reorders tabs.
const dockableViews = computed(() =>
  SIDEBAR_TAB_ORDER.map(tab => tab.key)
    .filter(key => notWebOnlyView(key) && tabVisible(key) && uiLayout.panelLocation(key) !== props.dock)
)

// ── Active view (each dock keeps its own) ──
const activeView = computed<string | null>(() =>
  props.dock === 'sidebar' ? uiLayout.sidebarActiveView
    : props.dock === 'bottom' ? uiLayout.bottomActiveView
    : uiLayout.rightActiveView
)

function setDockActive(view: SidebarView) {
  if (props.dock === 'sidebar') uiLayout.sidebarActiveView = view
  else if (props.dock === 'bottom') uiLayout.bottomActiveView = view
  else uiLayout.rightActiveView = view
}

// ── View activation ──
// Activate a view in the dock it currently lives in; files/monitor also
// (re)establish their companion session. Used by this strip's tab clicks
// (the tab only renders when docked here) and exposed as openView for the
// App.vue shortcuts, which target a view regardless of its dock. Slot
// hosts listen to 'select' for extras (the left dock focuses its search).
function openView(view: string) {
  const loc = uiLayout.effectiveLocation(view)
  if (loc === 'bottom') uiLayout.bottomActiveView = view as SidebarView
  else if (loc === 'right') uiLayout.rightActiveView = view as SidebarView
  else uiLayout.sidebarActiveView = view as SidebarView
  if (view === 'files') {
    const pid = companionStore.getActiveFilesPanelId()
    if (pid) companionStore.ensureSftp(pid).catch(() => {})
  }
  if (view === 'monitor') {
    const pid = companionStore.getActiveSshPanelId()
    if (pid) companionStore.ensureMonitor(pid).catch(() => {})
  }
  emit('select', view)
}

function onTabClick(key: string) {
  openView(key)
}

// A hidden view was re-shown from the strip context menu: it is already
// visible and active in its dock (see PanelStripMenu), so only surface the
// left dock if it lives there and run the normal open path (companion setup +
// select). Bottom/right docks were opened by uiLayout.showView().
function onPanelShown(view: string) {
  if (uiLayout.effectiveLocation(view) === 'sidebar') emit('reveal')
  openView(view)
}

// Keep this dock's active view valid: when the active view leaves the dock
// (moved elsewhere / hidden / none docked yet), fall back to the first tab
// so the panel never shows an empty body. The left dock keeps
// 'connections' as its last resort.
watch(
  () => [tabKeys.value, activeView.value] as const,
  ([keys, active]) => {
    if (keys.length > 0 && !(active && keys.includes(active))) {
      setDockActive((props.dock === 'sidebar' ? keys.includes('connections') ? 'connections' : keys[0] : keys[0]) as SidebarView)
    }
  },
  { immediate: true },
)

// ── Strip labels / tooltips ──
function tabTitleKey(key: string): string {
  const entry = SIDEBAR_TAB_ORDER.find(tab => tab.key === key)
  return entry ? entry.labelKey : key
}

// Requested label level (the ceiling for the fit degradation): the bottom
// strip always asks for 'all'; the sidebar/right rail follow the tab-names
// mode. Rule ① of useStripOverflow degrades from here: all → active → none.
const preferredLabelMode = computed(() =>
  props.dock === 'bottom' ? 'all' as const : uiLayout.panelTabLabels
)

// Whether a tab actually renders its label, at the strip's current level.
function showTabLabel(key: string): boolean {
  const mode = stripLabelMode.value
  return mode === 'all' || (mode === 'active' && activeView.value === key)
}

// Tab tooltip: panel name plus the bound toggle shortcut, e.g. "命令 (Alt+Q)".
// '' suffix when unbound / on mobile.
function tabTooltip(key: string): string {
  const action = PANEL_VIEW_ACTIONS[key]
  return t(tabTitleKey(key)) + (action ? shortcutSuffix(action) : '')
}

const iconSize = computed(() => (props.dock === 'bottom' ? '0.75rem' : '0.875rem'))

// ── Strip overflow ──
// Rules (see useStripOverflow): ① labels degrade all → active-only → none
// while the strip overflows; ② icon-only tabs that still don't fit fold
// into the "..." menu; ③ the active tab is always kept on the strip at the
// last visible slot, re-derived on every fit change (display-only).
const stripHeaderEl = ref<HTMLElement | null>(null)
const stripActionsEl = ref<HTMLElement | null>(null)
const probeEl = ref<HTMLElement | null>(null)
const {
  visibleKeys: stripVisibleKeys,
  overflowKeys: stripOverflowKeys,
  labelMode: stripLabelMode,
  recompute: stripRecompute,
} = useStripOverflow(stripHeaderEl, stripActionsEl, tabKeys, {
  getActive: () => activeView.value,
  preferredLabelMode: () => preferredLabelMode.value,
  labelFor: (key) => t(tabTitleKey(key)),
  probeEl,
  labelExtra: props.dock === 'bottom' ? 32 : 34, // padding 16 + icon 12/14 + gap 4
})

// "..." menu select: activating the view is all that's needed — rule ③
// pins it onto the strip (last visible slot) via the active-view watch.
function onOverflowSelect(key: string) {
  openView(key)
}

// ── Active panel's "..." menu (was PanelTitleBar button-mode; merged in —
//    the shell was its only consumer, and the full title-bar mode was dead) ──
const DOCKS: PanelLocation[] = ['sidebar', 'right', 'bottom']

const LOCATION_LABELS: Record<PanelLocation, string> = {
  sidebar: 'sidebar.locSidebar',
  right: 'sidebar.locRight',
  bottom: 'sidebar.locBottom',
}

const moreMenuVisible = ref(false)
const moreMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// Toggle: clicking the more button while its menu is open closes it.
function toggleMoreMenu(e: MouseEvent) {
  if (moreMenuVisible.value) {
    moreMenuVisible.value = false
    return
  }
  const el = (e.currentTarget as HTMLElement).getBoundingClientRect()
  moreMenuRef.value?.openAt(el.left, el.bottom + 4)
}

// One-shot actions — close the menu once done.
function moveToDock(loc: PanelLocation) {
  if (!activeView.value) return
  if (uiLayout.effectiveLocation(activeView.value) !== loc) {
    uiLayout.movePanel(activeView.value, loc, Number.MAX_SAFE_INTEGER)
  }
  moreMenuVisible.value = false
}

function hideActivePanel() {
  if (activeView.value) uiLayout.setViewVisible(activeView.value, false)
  moreMenuVisible.value = false
}

// ── Monitor menu items (was PanelMenuExtras; merged in — the shell is its
//    only consumer) ──
// Order mirrors the monitor panel's card layout (top to bottom).
const MONITOR_SECTIONS: { key: string; labelKey: string }[] = [
  { key: 'basic', labelKey: 'monitor.secBasic' },
  { key: 'cpu', labelKey: 'monitor.secCpu' },
  { key: 'allCpu', labelKey: 'monitor.secAllCpu' },
  { key: 'memory', labelKey: 'monitor.secMemory' },
  { key: 'network', labelKey: 'monitor.secNetwork' },
  { key: 'allNet', labelKey: 'monitor.secAllNet' },
  { key: 'disk', labelKey: 'monitor.secDisk' },
  { key: 'allDisk', labelKey: 'monitor.secAllDisk' },
  { key: 'clock', labelKey: 'monitor.secClock' },
]

function monitorSectionOn(key: string): boolean {
  return monitorSectionEnabled(settingsStore.settings.monitorSections, key)
}

function toggleMonitorSection(key: string) {
  settingsStore.settings.monitorSections = {
    ...(settingsStore.settings.monitorSections || {}),
    [key]: !monitorSectionOn(key),
  }
  settingsStore.save()
}

// Same action as the monitor sidebar's removed pinned button: open the full
// monitor tab beside the owning terminal tab.
function openFullMonitor() {
  const pid = companionStore.activeSshPanelId
  const panel = pid ? panelStore.getPanel(pid) : null
  if (!panel?.config) return
  window.dispatchEvent(new CustomEvent('app:connect-monitor', { detail: { ...panel, sourceTabId: panel.tabId } }))
}

// Locale relabels the probe texts — re-run the fit after they re-render.
watch(locale, async () => {
  await nextTick()
  stripRecompute()
  await nextTick()
  stripRecompute()
})

// ── Tab-strip drag & drop (reorder / move between docks) ──
const { dropIndicator: tabDropIndicator, stripDragOver, onDragStart: onTabDragStart, onDragEnd: onTabDragEnd, onTabDragOver, onStripDragOver, onTabDrop, onStripDrop } = usePanelStripDrag(props.dock)

// ── Tab-strip context menu (visibility toggles + move between docks) ──
const tabStripMenuRef = ref<InstanceType<typeof PanelStripMenu> | null>(null)

function onTabStripContextMenu(e: MouseEvent) {
  // Right-click on the strip's empty area: visibility toggles only.
  tabStripMenuRef.value?.openAt(e.clientX, e.clientY)
}

// Right-click on a specific tab: the "move to" submenu acts on that tab.
function onTabContextMenu(e: MouseEvent, key: string) {
  tabStripMenuRef.value?.openAt(e.clientX, e.clientY, key)
}

// ── Visibility ──
// Left dock: App-owned `visible` prop (revealed during strip drags).
// Bottom/right: uiLayout's panel flags; hidden entirely in narrow layout
// (everything merges into the left sidebar there).
const dockVisible = computed(() => {
  if (props.dock === 'sidebar') return !!props.visible || !!uiLayout.draggingPanel
  if (uiLayout.narrowLayout) return false
  if (props.dock === 'bottom') return uiLayout.bottomPanelVisible || !!uiLayout.draggingPanel
  return uiLayout.rightPanelVisible || !!uiLayout.draggingPanel
})

// Live size while a resize drag is in progress. The :style binding reads
// this during a drag so a mid-drag re-render (strip overflow recompute,
// ResizeObserver) re-applies the dragged size instead of snapping back to
// the persisted store value — the drag would otherwise fight the binding
// and feel like it moves in chunks.
const liveSize = ref<number | null>(null)

const dockStyle = computed(() => {
  if (props.dock === 'sidebar') return { width: (liveSize.value ?? sidebarWidth.value) + 'px' }
  if (props.dock === 'bottom') return { height: (liveSize.value ?? uiLayout.bottomPanelHeight) + 'px' }
  return { width: (liveSize.value ?? uiLayout.rightPanelWidth) + 'px' }
})

// ── Collapse ──
// The strip's X button always emits 'collapse'; the parent decides (App
// toggles the left sidebar, hides the bottom panel / the right rail).
// Drag-past-the-edge collapse hides the dock directly (VS Code-style),
// persisting a sane size so the next open doesn't restore 0.

// ── Resize (per-dock edge: sidebar right / bottom top / right left) ──
const panelEl = ref<HTMLElement | null>(null)
const isResizing = ref(false)
/* Lit from App.vue while a crossing-grip corner is hovered, so both dragged
   edges show their indicator bars during a corner gesture */
const resizeHint = ref(false)

// Sidebar width persists in device-local state; bottom height / right width
// persist through the uiLayout store. All three share DOCK_MIN_SIZE (180)
// and keep the VS Code-style drag-past-the-edge collapse.
const SIDEBAR_MAX_WIDTH = 400
const SIDEBAR_COLLAPSE_AT = 90
const BOTTOM_PANEL_COLLAPSE_AT = 60
/* Dragging the panel height below this hides it; the same drag pulling back
   up restores it at the min height */
const RIGHT_PANEL_COLLAPSE_AT = 60

const sidebarWidth = ref(DOCK_MIN_SIZE)

// Restore the persisted sidebar width once LocalState is loaded (App.vue
// awaits init() on mount; children mount first, so re-init here — it is
// idempotent).
onMounted(async () => {
  if (props.dock !== 'sidebar') return
  try {
    const ls = localState
    if (!ls.loaded) await ls.init()
    const w = ls.state.sidebarWidth
    if (w > 0) sidebarWidth.value = Math.min(Math.max(w, DOCK_MIN_SIZE), SIDEBAR_MAX_WIDTH)
  } catch {
    // keep the default width
  }
})

function onResizeStart(e: MouseEvent) {
  // Block the mousedown default action so a resize drag can never promote
  // into a text selection / native drag.
  e.preventDefault()
  isResizing.value = true
  const el = panelEl.value
  if (!el) return

  window.dispatchEvent(new CustomEvent('split:resize-start'))

  const horizontal = props.dock !== 'bottom'
  const startPos = horizontal ? e.clientX : e.clientY
  const startSize = horizontal ? el.offsetWidth : el.offsetHeight
  // The sidebar grows rightward; the bottom panel (top edge) and the right
  // rail (left edge) grow toward the window origin.
  const growForward = props.dock === 'sidebar'
  const collapseAt = props.dock === 'sidebar' ? SIDEBAR_COLLAPSE_AT
    : props.dock === 'bottom' ? BOTTOM_PANEL_COLLAPSE_AT
    : RIGHT_PANEL_COLLAPSE_AT

  let collapsedDuringDrag = false

  function onMouseMove(ev: MouseEvent) {
    if (!isResizing.value) return
    const cur = horizontal ? ev.clientX : ev.clientY
    const delta = cur - startPos
    const raw = growForward ? startSize + delta : startSize - delta
    /* Dragged past the collapse point: hide the panel, but keep tracking the
       drag — pulling back reopens it at the min size */
    if (raw <= collapseAt) {
      collapsedDuringDrag = true
      el!.style[horizontal ? 'width' : 'height'] = '0px'
      liveSize.value = 0
      return
    }
    collapsedDuringDrag = false
    const maxSize = props.dock === 'sidebar' ? SIDEBAR_MAX_WIDTH
      : props.dock === 'bottom' ? window.innerHeight - 160
      : Math.min(720, window.innerWidth - 320)
    const minSize = DOCK_MIN_SIZE
    const newSize = Math.min(Math.max(raw, minSize), maxSize)
    el!.style[horizontal ? 'width' : 'height'] = newSize + 'px'
    /* Keep the :style binding in sync (liveSize): any re-render mid-drag
       re-applies this binding and would otherwise snap the size back to the
       persisted value — the drag would fight it and move in chunks */
    liveSize.value = newSize
    if (props.dock === 'sidebar') sidebarWidth.value = newSize
  }

  function onMouseUp() {
    isResizing.value = false
    if (collapsedDuringDrag) {
      if (props.dock === 'sidebar') {
        sidebarWidth.value = DOCK_MIN_SIZE
        localState.update({ sidebarWidth: sidebarWidth.value })
        emit('collapse')
      } else if (props.dock === 'bottom') {
        uiLayout.setBottomPanelHeight(DOCK_MIN_SIZE)
        uiLayout.setBottomPanelVisible(false)
      } else {
        uiLayout.setRightPanelWidth(DOCK_MIN_SIZE)
        uiLayout.setRightPanelVisible(false)
      }
    } else if (props.dock === 'sidebar') {
      sidebarWidth.value = el!.offsetWidth
      localState.update({ sidebarWidth: sidebarWidth.value })
    } else if (props.dock === 'bottom') {
      uiLayout.setBottomPanelHeight(el!.offsetHeight)
    } else {
      uiLayout.setRightPanelWidth(el!.offsetWidth)
    }
    document.removeEventListener('mousemove', onMouseMove)
    document.removeEventListener('mouseup', onMouseUp)
    // Hand the size back to the persisted binding (liveSize → store value).
    liveSize.value = null
    window.dispatchEvent(new CustomEvent('split:resize-end'))
  }

  document.addEventListener('mousemove', onMouseMove)
  document.addEventListener('mouseup', onMouseUp)
}

// #bottom-panel-body / #right-panel-body exist from now on — DockHost
// teleports may engage (bottom/right instances only).
onMounted(() => {
  if (props.dock === 'bottom') uiLayout.bottomPanelBodyReady = true
  if (props.dock === 'right') uiLayout.rightPanelBodyReady = true
})

defineExpose({
  // Activate a view no matter which dock it lives in (App.vue shortcuts).
  openView,
  startResize: onResizeStart,
  setResizeHint: (v: boolean) => { resizeHint.value = v },
})
</script>

<style scoped>
.dock-panel {
  position: relative;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  background: var(--bg-elevated);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  /* No overflow:hidden on the root: the resize handle lives OUTSIDE the
     panel's box (in the gutter) and clipping would hide it */
}

.dock-panel.resizing {
  transition: none;
}

.resize-handle {
  position: absolute;
  z-index: 10;
  background: transparent;
}

/* Per-dock handle placement: centered in the 4px gutter along the dragged
   edge (the -1px compensates the panel's own 1px border). */
.dock-panel[class*="sidebar"] .resize-handle {
  right: calc(-0.25rem - 1px);
  top: 0;
  bottom: 0;
  width: 0.25rem;
  cursor: col-resize;
  user-select: none;
  -webkit-user-drag: none;
}

.dock-panel[class*="bottom-panel"] .resize-handle {
  left: 0;
  right: 0;
  top: calc(-0.25rem - 1px);
  height: 0.25rem;
  cursor: row-resize;
}

.dock-panel[class*="right-panel"] .resize-handle {
  left: calc(-0.25rem - 1px);
  top: 0;
  bottom: 0;
  width: 0.25rem;
  cursor: col-resize;
}

/* Hover or crossing-grip hint: accent bar filling the 4px gutter. The bar
   is always in the DOM but transparent: both hover and the grip-driven
   hint fade it in after a short delay (VS Code-style) so sweeping the
   pointer across the gutter lights nothing; unhover fades out immediately.
   The hint path is safe to delay because SplitterCrossings applies its
   hint classes with a minimal diff — no per-frame class churn to restart
   the transition. */
.resize-handle::after {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  right: 0;
  background: var(--accent);
  box-shadow: 0 0 0.375rem var(--accent-glow);
  opacity: 0;
  transition: opacity 0.15s ease;
}
.resize-handle:hover::after,
.resize-handle.hint::after {
  opacity: 1;
  transition-delay: 0.2s;
}

/* ── Tab strip (shared look; per-dock padding/label tweaks below) ── */
.dock-strip {
  display: flex;
  align-items: center;
  gap: 0.125rem;
  flex-shrink: 0;
  /* Overflow folds into the "..." menu; hidden keeps the one pre-measure
     frame from spilling past the panel edge. Menus teleport, so clipping
     here is safe. */
  overflow: hidden;
}

.dock-panel[class*="sidebar"] .dock-strip {
  /* No bottom padding: the panel content starts right below the strip */
  padding: 0.375rem 0.375rem 0;
}

.dock-panel[class*="bottom-panel"] .dock-strip {
  padding: 0.375rem 0.375rem;
  border-bottom: 1px solid var(--border-subtle);
}

.dock-panel[class*="right-panel"] .dock-strip {
  padding: 0.375rem 0.375rem 0;
  /* No border-bottom: the active panel's title bar below is the separator */
}

.dock-strip.drag-over {
  background: var(--bg-hover);
}

.dock-tab {
  height: 1.625rem;
  display: flex;
  align-items: center;
  justify-content: center;
  /* Min size: tabs never squeeze — an overfull strip folds its tail into
     the "..." menu instead (useStripOverflow). */
  flex-shrink: 0;
  padding: 0;
  color: var(--text-muted);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  transition: all 0.15s;
  position: relative;
  white-space: nowrap;
}

/* Sidebar/right-rail tabs are icon-only squares; bottom tabs are labeled. */
.dock-panel:not([class*="bottom-panel"]) .dock-tab:not(.labeled) {
  font-size: 0.875rem;
  width: 1.625rem;
  min-width: 1.625rem;
}

.dock-panel[class*="bottom-panel"] .dock-tab {
  font-size: 0.75rem;
  gap: 0.25rem;
  padding: 0 0.5rem;
}

/* Active tab spells its panel name out: grow from a square icon button into
   an icon+label pill. */
.dock-tab.labeled {
  width: auto;
  min-width: 0;
  padding: 0 0.5rem;
  gap: 0.25rem;
}

/* Bottom tabs squared up when their labels are hidden (rule ① fallback) */
.dock-panel[class*="bottom-panel"] .dock-tab:not(.labeled) {
  width: 1.625rem;
  min-width: 1.625rem;
  padding: 0;
}

.dock-tab-label {
  font-size: 0.75rem;
  font-family: var(--font-ui);
  white-space: nowrap;
  /* Long locales (fr "Envoi de commandes" = 18 chars) must not push the
     strip's action buttons out — clip with an ellipsis instead. */
  max-width: 10rem;
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Hidden label-text probe (rule ① measurement): same label styles, kept
   off-screen; display:none would zero the offsetWidths. */
.dock-tab-probe {
  position: absolute;
  top: 0;
  left: -9999px;
  visibility: hidden;
  pointer-events: none;
}

.dock-tab-probe .dock-tab-label {
  display: inline-block;
}

.dock-tab:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.dock-tab.active {
  /* Activity-bar tab: neutral gray rounded highlight, bright label */
  color: var(--text-primary);
  background: var(--bg-active);
}

/* Drag & drop insertion line (tab reorder / cross-dock move) */
.dock-tab.drop-before::before,
.dock-tab.drop-after::after {
  content: '';
  position: absolute;
  top: 0.125rem;
  bottom: 0.125rem;
  width: 2px;
  border-radius: 1px;
  background: var(--accent);
}

.dock-tab.drop-before::before { left: -1px; }
.dock-tab.drop-after::after { right: -1px; }

.dock-strip-spacer {
  flex: 1;
}

.strip-actions {
  display: flex;
  align-items: center;
  gap: 0.125rem;
  flex-shrink: 0;
}

.icon-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  padding: 0;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  transition: all 0.12s ease;
}

.icon-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.panel-more-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  padding: 0;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  transition: all 0.12s ease;
  flex-shrink: 0;
}

.panel-more-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.dock-panel-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* Empty panel placeholder: dockable-panel chips */
.dock-panel-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  padding: 0.75rem;
}

.empty-hint {
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
}

.empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.375rem;
}

.empty-chip {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.25rem 0.375rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-secondary);
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: all 0.12s ease;
}

.empty-chip:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
  border-color: var(--accent);
}
</style>
