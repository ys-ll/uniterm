<template>
  <div
    class="tab-item"
    :class="{ active: isActive, 'ai-locked': isAILocked, 'tab-colored': !!tabTintRgb }"
    :style="tabTintRgb ? { '--tab-tint-rgb': tabTintRgb } : undefined"
    :data-tab-id="tab.id"
    @click="$emit('activate', tab.id)"
    @mousedown.middle.prevent
    @auxclick.middle.prevent="$emit('close', tab.id)"
    @mouseenter="hovered = true"
    @mouseleave="hovered = false"
    draggable="true"
    @dragstart="onDragStart"
    @dragend="onDragEnd"
    @contextmenu="onContextMenu"
  >
    <button
      v-if="!tabCloseRight && (hovered || isTouch) && !tab.locked"
      class="tab-close"
      @click.stop="$emit('close', tab.id)"
    ><X /></button>
    <span
      v-if="tabCloseRight || (!hovered && !isTouch) || tab.locked"
      class="tab-icon-wrapper"
    >
      <component
        :is="tab.locked ? Lock : tabIcon"
        class="tab-type-icon"
        :class="{ 'ai-locked-icon': isAILocked }"
        :style="tab.locked || isAILocked ? undefined : { color: tabIconColor }"
      />
      <span
        v-if="isOutputLogOn"
        class="tab-log-dot"
        :title="t('session.recording', { path: outputLogPath })"
      />
      <span v-else-if="!isActive && hasNotification && !tab.locked" class="tab-notification-dot" />
    </span>
    <span v-if="!editing" class="tab-name" :class="{ 'tab-disconnected': isDisconnected }" :title="tab.name + (tabShortcut ? ` (${tabShortcut})` : '')" @dblclick.stop="startEdit">
      <ArrowDownUp v-if="hasActiveTransfers" class="transfer-indicator" :size="'1rem'" title="Transferring..." />
      <span class="tab-name-text">{{ tab.name }}</span>
    </span>
    <input
      v-else
      ref="editInputRef"
      v-model="editName"
      class="tab-name-input"
      @keydown.enter="confirmEdit"
      @keydown.escape="cancelEdit"
      @blur="confirmEdit"
      @click.stop
    />
    <span v-if="tabShortcut && settingsStore.settings.showTabShortcutHints" class="tab-shortcut">{{ tabShortcut }}</span>
    <!-- OSC 9;4 progress indicator: a 2px bar along the tab's bottom edge.
         state 1 = normal (accent), 2 = error (red), 3 = indeterminate
         (animated), 4 = paused/warning (orange). -->
    <span
      v-if="activeProgress"
      class="tab-progress"
      :class="`tab-progress-${activeProgress.state}`"
      :style="activeProgress.state === 3 ? undefined : { width: `${Math.max(2, Math.min(100, activeProgress.value))}%` }"
    />
    <Radio
      v-if="showBroadcastIcon"
      class="tab-broadcast-icon"
      :size="'1rem'"
      :title="t('tab.unbroadcast')"
    />
    <button
      v-if="tabCloseRight && !showBroadcastIcon"
      class="tab-close tab-close-right"
      :class="{ 'tab-close-right-ghost': (!hovered && !isTouch) || tab.locked }"
      @click.stop="$emit('close', tab.id)"
    ><X /></button>
    <Menu ref="ctxMenuRef" v-model:visible="ctxMenuVisible">
      <!-- ⓪ 工作区操作 -->
      <MenuItem v-if="tab.type === 'workspace'" iconic :icon="Save" @click="onSaveWorkspace">
        {{ t('workspace.save') }}
      </MenuItem>
      <MenuItem v-if="tab.type === 'workspace'" iconic :icon="Unlink" :class="{ disabled: tab.locked }" @click="tab.locked ? null : onDissolveWorkspace()">
        {{ t('workspace.dissolve') }}
      </MenuItem>
      <MenuDivider v-if="tab.type === 'workspace'" />

      <!-- ① 标签类操作 -->
      <MenuItem v-if="canDuplicate" iconic :icon="Copy" :shortcut="menuShortcut('duplicateSession')" @click="onDuplicate">
        {{ t('tab.duplicate') }}
      </MenuItem>
      <MenuItem v-if="canDuplicateChannel" iconic :icon="CopyPlus" @click="onDuplicateChannel">
        {{ t('tab.duplicateChannel') }}
      </MenuItem>
      <MenuSubmenu v-if="canSplit" :label="t('tab.duplicateAndSplit')" :icon="SplitSquareHorizontal">
        <MenuItem iconic :icon="Columns2" @click="onSplit('horizontal')">
          {{ t('workspace.splitRight') }}
        </MenuItem>
        <MenuItem iconic :icon="Rows2" @click="onSplit('vertical')">
          {{ t('workspace.splitDown') }}
        </MenuItem>
      </MenuSubmenu>
      <MenuItem v-if="canReconnect" iconic :icon="RefreshCw" @click="onReconnect">{{ t('tab.reconnect') }}</MenuItem>
      <MenuItem v-if="canBroadcast" iconic :icon="Radio" @click="toggleBroadcastTarget">
        {{ isBroadcastTarget ? t('tab.unbroadcast') : t('tab.broadcast') }}
      </MenuItem>
      <!-- Tab-management items collapsed into a "标签" submenu to keep the
           top-level menu short; hidden entirely when every child is hidden. -->
      <MenuSubmenu v-if="hasTabMenu" :label="t('tab.tabMenu')" :icon="PanelTop">
        <MenuItem v-if="hasServerHost" iconic :icon="Copy" @click="copyHostAddress">{{ t('tab.copyHostAddress') }}</MenuItem>
        <MenuItem v-if="tab.type === 'terminal'" iconic :icon="Lock" :shortcut="menuShortcut('lockAI')" @click="toggleAiLock">
          {{ isAILocked ? t('terminal.aiLocked') : t('terminal.lockAI') }}
        </MenuItem>
        <MenuItem v-if="tab.type !== 'start' && tab.type !== 'settings' && tab.type !== 'netscan'" iconic :icon="Pencil" @click="startEdit">{{ t('tab.rename') }}</MenuItem>
        <MenuItem v-if="hasLocatableConnection" iconic :icon="LocateFixed" @click="locateHost">{{ t('tab.locate') }}</MenuItem>
        <MenuItem v-if="tab.type !== 'start' && tab.type !== 'settings' && tab.type !== 'netscan'" iconic :icon="tab.locked ? Unlock : Lock" @click="toggleLock">
          {{ tab.locked ? t('tab.unlock') : t('tab.lock') }}
        </MenuItem>
      </MenuSubmenu>
      <!-- Tab tint: one flyout with a "none" row plus the palette, each row
           led by a dot in its colour. ✓ marks the current tint. -->
      <MenuSubmenu v-if="canSetColor" :label="t('conn.tabColor')" :icon="Palette">
        <MenuItem iconic @click="setTabColor('')">
          <span class="menu-color-dot none" />
          {{ t('conn.colorNone') }}
          <span v-if="!currentTabColor" class="menu-shortcut">✓</span>
        </MenuItem>
        <MenuItem v-for="opt in TAB_COLOR_OPTIONS" :key="opt.key" iconic @click="setTabColor(opt.key)">
          <span class="menu-color-dot" :style="{ background: `rgb(${opt.rgb})` }" />
          {{ t(opt.i18nKey) }}
          <span v-if="currentTabColor === opt.key" class="menu-shortcut">✓</span>
        </MenuItem>
      </MenuSubmenu>

      <!-- ② 会话文本操作 -->
      <MenuDivider />
      <MenuItem v-if="tab.type === 'terminal'" iconic :icon="Search" :shortcut="menuShortcut('terminalSearch')" @click="triggerSearch">
        {{ t('terminal.searchText') }}
      </MenuItem>
      <MenuSubmenu v-if="tab.type === 'terminal'" :label="t('terminal.display')" :icon="Eye">
        <MenuItem iconic :icon="ListOrdered" @click="toggleTabLineNumbers">
          {{ settingsStore.settings.terminal.showLineNumbers ? t('settings.hideLineNumbers') : t('settings.showLineNumbers') }}
        </MenuItem>
        <MenuItem iconic :icon="Clock" @click="toggleTabTimestamps">
          {{ settingsStore.settings.terminal.showTimestamps ? t('settings.hideTimestamps') : t('settings.showTimestamps') }}
        </MenuItem>
      </MenuSubmenu>
      <MenuSubmenu v-if="tab.type === 'terminal'" :label="t('terminal.clearScreen')" :icon="Eraser">
        <MenuItem iconic :icon="RotateCcw" @click="triggerResetOutput">{{ t('terminal.resetOutput') }}</MenuItem>
        <MenuItem iconic :icon="Trash2" @click="triggerClearScrollback">{{ t('terminal.clearScrollback') }}</MenuItem>
      </MenuSubmenu>
      <!-- Web keeps only export from the group below (worker-disk features). -->
      <MenuItem v-if="webServerMode && tab.type === 'terminal'" iconic :icon="Download" @click="triggerExport">{{ t('terminal.export') }}</MenuItem>
      <MenuSubmenu v-if="!webServerMode && tab.type === 'terminal'" :label="t('session.logRecordMenu')" :icon="FileText">
        <MenuItem v-if="supportsOutputLog" iconic :icon="isOutputLogOn ? CircleStop : CirclePlay" @click="closeContextMenu(); toggleOutputLog()">
          {{ isOutputLogOn ? t('session.stopLog') : t('session.startLog') }}
        </MenuItem>
        <MenuItem v-if="supportsOutputLog" iconic :icon="FolderOpen" @click="closeContextMenu(); openLogDir()">
          {{ t('session.openLogDir') }}
        </MenuItem>
        <MenuDivider />
        <MenuItem iconic :icon="Download" @click="triggerExport">{{ t('terminal.export') }}</MenuItem>
        <MenuDivider />
        <MenuItem iconic :icon="isTabRecording() ? CircleStop : CirclePlay" @click="toggleTabRecording">
          {{ isTabRecording() ? t('record.stop') : t('record.start') }}
        </MenuItem>
        <MenuItem iconic :icon="ListVideo" @click="openRecordListEvent">{{ t('record.openList') }}</MenuItem>
      </MenuSubmenu>

      <!-- ③ 连接功能（ssh / rdp） -->
      <MenuDivider />
      <MenuItem v-if="tab.type === 'rdp' || tab.type === 'vnc' || tab.type === 'spice'" iconic :icon="Maximize" @click="enterDesktopFullScreen">{{ t('remoteDesktop.fullscreen') }}</MenuItem>
      <MenuSubmenu v-if="isSsh && fileMenuKey" :label="t('terminal.transfer')" :icon="ArrowLeftRight">
        <MenuItem iconic :icon="FolderOpen" @click="openSftp">{{ t(fileMenuKey) }}</MenuItem>
        <MenuItem iconic :icon="Upload" @click="uploadFileRz">{{ t('terminal.uploadFileRz') }}</MenuItem>
      </MenuSubmenu>
      <MenuItem v-if="isSsh" iconic :icon="Activity" @click="openMonitor">{{ t('sidebar.connectMonitor') }}</MenuItem>
      <MenuItem v-if="isSftpOverSsh" iconic :icon="Terminal" @click="openTerminal">{{ t('tab.openTerminal') }}</MenuItem>

      <!-- ④ 关闭标签操作 -->
      <MenuDivider />
      <MenuItem iconic :icon="X" :class="{ disabled: tab.locked }" :shortcut="menuShortcut('closePanel')" @click="tab.locked ? null : closeTab()">
        {{ t('common.close') }}
      </MenuItem>
      <MenuItem iconic :icon="ListX" @click="closeOther">{{ t('tab.closeOther') }}</MenuItem>
      <MenuItem iconic :icon="PanelRightClose" @click="closeRight">{{ t('tab.closeRight') }}</MenuItem>
    </Menu>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, nextTick } from 'vue'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useCompanionStore } from '../stores/companionStore'
import { formatKeyBinding, tabDigitShortcutPrefix, formatDigitShortcut } from '../composables/useKeyboardShortcuts'
import type { ShortcutAction } from '../types/settings'
import { useK8sConnStatusStore } from '../stores/k8sConnStatusStore'
import { useContainerStore } from '../stores/containerStore'
import { useI18n } from '../i18n'
import { useOutputLog } from '../composables/useOutputLog'
import { msg } from '../services/message'
import { ElMessageBox } from 'element-plus'
import { saveWorkspaceToConnections } from '../composables/savedWorkspace'
import type { TerminalTab, SettingsTab, NetscanTab, SFTPTab, RDPTab, VNCTab, SPICETab, DBTab, MonitorTab, WorkspaceTab } from '../types/workspace'
import { connectFileMenuKey, fileTransferProto, canOpenSshTerminal, asSshTerminalConfig } from '../utils/fileTransferUtils'
import { connectionTypeIcon, connectionTypeIconOfKind, connectionDisplayIcon, connectionTypeColor, connectionTypeColorOfKind } from '../utils/connectionTypes'
import { tabColorRgb, TAB_COLOR_OPTIONS } from '../utils/tabColors'
import { useConnectionStore } from '../stores/connectionStore'
import { useDuplicateSession } from '../composables/useDuplicateSession'
import { isWorkspaceHostType } from '../composables/createWorkspace'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuDivider from './MenuDivider.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import { getSessionRecorder, maybeWarnSensitive } from '../services/terminalRecorder'
import { getManagedTerminal } from '../services/terminalManager'
import { Clipboard } from '@wailsio/runtime'
import { isMobilePlatform } from '../utils/platform'
import { SquareTerminal, FolderUp, X, ArrowDownUp, Lock, Radio, Save, Unlink, Copy, CopyPlus, SplitSquareHorizontal, Columns2, Rows2, RefreshCw, PanelTop, Pencil, LocateFixed, Palette, Search, Eye, ListOrdered, Clock, Eraser, RotateCcw, Trash2, Download, FileText, FolderOpen, Upload, ArrowLeftRight, Activity, Terminal, ListX, PanelRightClose, CirclePlay, CircleStop, ListVideo, Maximize, Unlock } from '@lucide/vue'

const props = defineProps<{
  tab: TerminalTab | SettingsTab | NetscanTab | SFTPTab | RDPTab | VNCTab | SPICETab | DBTab | MonitorTab | WorkspaceTab
  shortcutIndex?: number
  isActive: boolean
  hasNotification?: boolean
  showClose?: boolean
  /** OSC 9;4 progress state (null/absent = no active progress). */
  progress?: { state: 0 | 1 | 2 | 3 | 4; value: number } | null
}>()

const emit = defineEmits<{
  activate: [id: string]
  close: [id: string]
  closeBatch: [ids: string[]]
  toggleAiLock: [panelId: string]
}>()

const tabStore = useTabStore()
const panelStore = usePanelStore()
const sessionStore = useSessionStore()
const k8sConnStatusStore = useK8sConnStatusStore()

// OSC 9;4 progress (state 0 = "no progress", rendered as nothing).
const activeProgress = computed(() => {
  const p = props.progress
  return p && p.state !== 0 ? p : null
})
const containerStore = useContainerStore()
const settingsStore = useSettingsStore()
const companionStore = useCompanionStore()
const { duplicateSession, duplicateChannel, splitTerminal } = useDuplicateSession()
const { t } = useI18n()
// Session logs and recordings live on the worker's disk — hide the
// 日志与录制 menu group in web deployments.
import { isWebServerMode } from '../services/webSftpBridge'
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })

const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent)
const tabShortcut = computed(() => {
  // No hardware keyboard on mobile — the badge would advertise a dead binding.
  if (isMobilePlatform()) return ''
  if (!props.shortcutIndex || props.shortcutIndex > 9) return ''
  // Cmd+N on macOS / Ctrl+N elsewhere by default, or the user-configured
  // keyboard.tabSwitchModifier combo — always the real binding.
  const prefix = tabDigitShortcutPrefix(isMac, settingsStore.settings.keyboard.tabSwitchModifier)
  return formatDigitShortcut(prefix, props.shortcutIndex, isMac)
})

// Human-readable keybinding for a shortcut action ('' when unset), shown as a
// hint in the tab right-click context menu. Reactive via settingsStore, so the
// hint updates automatically when the user rebinds keys.
function menuShortcut(action: ShortcutAction): string {
  const b = settingsStore.settings.keyboard[action]
  if (!b) return ''
  return formatKeyBinding(b, isMac)
}

// Touch (coarse pointer) devices have no hover: the tab is treated as hovered
// so the close button stays reachable.
const isTouch =
  typeof window !== 'undefined' &&
  window.matchMedia('(pointer: coarse)').matches

const hovered = ref(false)
const ctxMenuVisible = ref(false)
const ctxMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// Whether the tab close (X) button sits on the right of the tab name,
// per the appearance setting ("tab close button position").
const tabCloseRight = computed(() => settingsStore.settings.tabCloseButton === 'right')

const editing = ref(false)
const editName = ref('')
const editInputRef = ref<HTMLInputElement>()

// Optional per-connection tab tint. The colour is stored on the backing
// panel's config snapshot (set when the connection was opened). For a
// workspace tab with multiple panels, use the first panel that carries a
// tint so the whole tab reads as one environment.
function tabPanelIds(): string[] {
  const t = props.tab
  return t.type === 'workspace' ? [...t.panelIds] : 'panelId' in t ? [t.panelId] : []
}

const tabTintRgb = computed(() => {
  for (const pid of tabPanelIds()) {
    const rgb = tabColorRgb(panelStore.getPanel(pid)?.config?.color)
    if (rgb) return rgb
  }
  return null
})

// Tab context menu → 颜色: change the tint of the tab's backing panel(s).
// The colour persists on the backing connection when there is one, and the
// panel snapshots are patched so the tint applies immediately.
const connectionStore = useConnectionStore()
const canSetColor = computed(() => tabPanelIds().some(pid => !!panelStore.getPanel(pid)?.config))
const currentTabColor = computed(() => {
  for (const pid of tabPanelIds()) {
    const c = panelStore.getPanel(pid)?.config?.color
    if (c) return c
  }
  return ''
})

function setTabColor(color: string) {
  for (const pid of tabPanelIds()) {
    const cfg = panelStore.getPanel(pid)?.config
    if (!cfg) continue
    if (cfg.id) connectionStore.update(cfg.id, { color })
    panelStore.updatePanelConfig(pid, { color })
  }
  closeContextMenu()
}

const tabIcon = computed(() => {
  const t = props.tab
  // Terminal/sftp tabs resolve the backing connection's icon: SSH shows the
  // detected/live remote-OS mark, every other type its registry icon (which
  // carries the brand glyph directly). An SSH connection's companion SFTP
  // panel honors the SFTP/SCP protocol preference when no OS mark is known.
  if (t.type === 'terminal' || t.type === 'sftp') {
    const panel = panelStore.getPanel(t.panelId)
    const live = panel?.sessionId ? sessionStore.getRemoteDistro(panel.sessionId) : undefined
    const cfgIcon = connectionDisplayIcon(panel?.config, live)
    if (cfgIcon) return cfgIcon
    if (t.type === 'sftp') return connectionTypeIconOfKind(fileTransferProto(panel?.config)) || FolderUp
    return connectionTypeIconOfKind(panel?.type) || SquareTerminal
  }
  // Connection tabs with a backing panel resolve the connection's icon (its
  // dbType/containerRuntime picks the brand glyph); UI tab kinds fall back
  // to the registry entry for the tab kind itself.
  if (t.panelId) {
    const panel = panelStore.getPanel(t.panelId)
    const cfgIcon = panel?.config ? connectionTypeIcon(panel.config) : undefined
    if (cfgIcon) return cfgIcon
  }
  return connectionTypeIconOfKind(t.type)
})

// Tab icon tint: the connection registry's category color (--cat-* per
// theme), same hue the sidebar tree uses for the same connection kind —
// active and inactive tabs share it instead of accent/grey state colors.
// Mirrors tabIcon()'s resolution order exactly.
const tabIconColor = computed(() => {
  const t = props.tab
  if (t.type === 'terminal' || t.type === 'sftp') {
    const panel = panelStore.getPanel(t.panelId)
    if (t.type === 'sftp') return connectionTypeColorOfKind(fileTransferProto(panel?.config)) || connectionTypeColorOfKind('filetransfer')
    return connectionTypeColorOfKind(panel?.type) || connectionTypeColorOfKind('terminal')
  }
  if (t.panelId) {
    const panel = panelStore.getPanel(t.panelId)
    const color = panel?.config ? connectionTypeColor(panel.config) : undefined
    if (color) return color
  }
  return connectionTypeColorOfKind(t.type)
})

const isAILocked = computed(() => {
  if (props.tab.type === 'workspace') {
    if (tabStore.aiLockedPanelIds.size === 0) return false
    return props.tab.panelIds.some(id => tabStore.isPanelAILocked(id))
  }
  if (props.tab.type !== 'terminal') return false
  return tabStore.isPanelAILocked(props.tab.panelId)
})

// Whether the tab can be a broadcast target / driver. ssh/local/wsl terminal
// tabs (broadcast routes those sessions) and workspace tabs. WSL is a local-run
// terminal, so it broadcasts like local.
const canBroadcast = computed(() => {
  if (props.tab.type === 'workspace') return true
  if (props.tab.type === 'terminal') {
    const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
    return !!p && (p.type === 'ssh' || p.type === 'local' || p.type === 'wsl')
  }
  return false
})

// Tab-level broadcast status — derived from broadcastPanelIds, so it stays in
// sync with each panel's broadcast button.
const isBroadcastTarget = computed(() =>
  tabStore.isTabBroadcastTarget(props.tab.id)
)

// The broadcast icon and the right close button share one far-right slot,
// so they are mutually exclusive: show the icon only while actually
// broadcasting, and while the right X would be visible (right-close setting +
// hover + not locked) show the X instead — the template v-if's out whichever
// one isn't shown so they never coexist. In the default (left-close) layout
// there is no right X, so the icon is always shown.
const showBroadcastIcon = computed(() =>
  canBroadcast.value &&
  isBroadcastTarget.value &&
  !(tabCloseRight.value && (hovered.value || isTouch) && !props.tab.locked)
)


const hasActiveTransfers = computed(() => {
  if (props.tab.type === 'workspace') return false
  const keys = [props.tab.panelId]
  // Terminal tabs also surface their companion file panel's transfers.
  if (props.tab.type === 'terminal') {
    const companionKey = companionStore.sftpTransferKeyOf(props.tab.panelId)
    if (companionKey) keys.push(companionKey)
  }
  return keys.some(k =>
    panelStore.peekTransferTasks(k).some(t => t.status === 'running' || t.status === 'paused'))
})

const isDisconnected = computed(() => {
  if (props.tab.type === 'start' || props.tab.type === 'settings' || props.tab.type === 'netscan') return false
  // Tools likewise: a pure UI tab whose backing panel has no session, so the
  // session lookup below would permanently flag it "disconnected" (half-gray
  // tab label). (string compare: TabType's union predates the tools tab.)
  if ((props.tab.type as string) === 'tools') return false
  // Web (embedded browser) tabs have no backend session; their status is the
  // panel status maintained by BrowserTabContent — connected immediately when
  // no SSH tunnel is configured, once the proxy launched otherwise.
  if ((props.tab.type as string) === 'web') {
    const p = panelStore.getPanel(props.tab.panelId)
    return !p || p.status === 'error' || p.status === 'disconnected'
  }
  // k8s main tab has no session; its connect status comes from the k8s store
  // (grey while connecting / on error).
  if (props.tab.type === 'k8s') {
    const s = k8sConnStatusStore.getConnStatus((props.tab as any).connectionId)
    return s === 'connecting' || s === 'error'
  }
  // container tab likewise has no panel session; its status lives in containerStore
  if (props.tab.type === 'container') {
    const s = containerStore.sessions[(props.tab as any).id]
    return !s || s.loading || !!s.error
  }
  const panelIds: string[] = props.tab.type === 'workspace' ? props.tab.panelIds : 'panelId' in props.tab ? [props.tab.panelId] : []
  if (panelIds.length === 0) return false
  return panelIds.every(pid => {
    const p = panelStore.getPanel(pid)
    if (!p?.sessionId) return true
    const s = sessionStore.getStatus(p.sessionId)
    return s === 'disconnected' || s === 'error'
  })
})

// Session output log state + menu operations, shared with BaseTerminal /
// Panel via the useOutputLog composable. Refreshed lazily when the
// right-click menu opens; also written after enable/disable so the REC
// badge stays in sync without an extra round-trip.
const { isOutputLogOn, outputLogPath, refreshOutputLogState, toggleOutputLog, openLogDir } =
  useOutputLog({ getPanelId: () => (props.tab as TerminalTab)?.panelId })
const supportsOutputLog = computed(() => {
  if (props.tab.type !== 'terminal') return false
  const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return !!p && ['ssh', 'telnet', 'serial', 'mosh', 'local'].includes(p.type)
})

// Duplicate is supported for tabs backed by a reproducible connection:
// terminals, file transfer, database (incl. mongodb/redis variants), k8s, and
// web (embedded browser — a fresh panel/tab re-launches the proxy).
const canDuplicate = computed(() => {
  const type = props.tab.type
  return type === 'terminal' || type === 'sftp' || type === 'database' || type === 'mongodb' || type === 'redis' || type === 'elasticsearch' || type === 'opensearch' || type === 'valkey' || type === 'k8s' || type === 'web'
})

// Channel clone (issue #983): SSH terminal tabs with a live session — the
// backend re-validates, this gate only hides the menu item early.
const canDuplicateChannel = computed(() => {
  if (props.tab.type !== 'terminal') return false
  const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return !!p && p.type === 'ssh' && !!p.sessionId && sessionStore.getStatus(p.sessionId) === 'connected'
})

// Split panes: terminal tabs backed by a connection that can live in a
// workspace panel (the split turns the tab into a workspace).
const canSplit = computed(() => {
  if (props.tab.type !== 'terminal') return false
  const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return !!p && !!p.config && isWorkspaceHostType(p.type)
})

// Reconnectable panels — terminal types that Panel.vue can re-initiate.
const TTY_RECONNECT_TYPES: readonly string[] = ['ssh', 'telnet', 'serial', 'mosh', 'local', 'tcp', 'container-exec']

// Whether the tab has a right-click 「重连」(Reconnect). Terminal panels are
// re-initiated by Panel.vue via the 'panel:reconnect' event; desktop-protocol
// tabs (rdp/vnc/spice/x11) run their own reconnect inside their content component.
const canReconnect = computed(() => {
  const type = props.tab.type
  if (type === 'rdp' || type === 'vnc' || type === 'spice' || type === 'x11-desktop') return true
  if (type === 'database' || type === 'redis' || type === 'mongodb' || type === 'elasticsearch' || type === 'opensearch' || type === 'valkey' || type === 'sftp' || type === 'monitor') {
    return 'panelId' in props.tab && !!panelStore.getPanel(props.tab.panelId)
  }
  if (type === 'k8s' || type === 'container') {
    return 'panelId' in props.tab
  }
  if (type === 'terminal' && 'panelId' in props.tab) {
    const p = panelStore.getPanel(props.tab.panelId)
    return !!p && TTY_RECONNECT_TYPES.includes(p.type)
  }
  return false
})

// SSH connection only — used to show the "连接功能" group of menu items.
const isSsh = computed(() => {
  if (props.tab.type !== 'terminal') return false
  const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return p?.type === 'ssh'
})

// SSH-backed file tabs — used to show the reverse action: open a terminal for
// the same host. Covers the ssh companion (sftp/scp per fileTransferProto) and
// standalone sftp/scp connections; non-SSH file protocols are excluded.
const isSftpOverSsh = computed(() => {
  if (props.tab.type !== 'sftp') return false
  const p = panelStore.getPanel((props.tab as SFTPTab).panelId)
  return canOpenSshTerminal(p?.config)
})

// Menu label for the file-transfer action follows the connection's protocol
// preference (Connect SFTP / Connect SCP).
const fileMenuKey = computed(() => {
  if (props.tab.type !== 'terminal') return 'sidebar.connectSftp'
  const p = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return connectFileMenuKey(p?.config)
})

// Visibility of each menu group, used to place dividers strictly between
// Group-enable flags moved into MenuDivider's own sibling detection, so no
// longer needed here.

// True when the tab's panel is backed by a saved connection (has a config id),
// so the "定位到连接" item can locate it in the sidebar's connection list.
const hasLocatableConnection = computed(() => {
  if (!('panelId' in props.tab)) return false
  return !!panelStore.getPanel(props.tab.panelId)?.config?.id
})

// Connection host (IP or hostname) of the tab's panel. Empty for tab types
// without a remote endpoint (local, k8s, container, start, settings…).
const serverHost = computed(() => {
  if (!('panelId' in props.tab)) return ''
  return panelStore.getPanel(props.tab.panelId)?.config?.host || ''
})
const hasServerHost = computed(() => !!serverHost.value)

// "标签" submenu visibility: true when at least one of its children (copy
// host, lock AI, rename, locate, lock) is shown. The rename/lock pair covers
// every tab except the fixed start/settings/netscan pages, so those are
// exactly the tabs where the submenu disappears (broadcast stays top-level
// and is not counted here).
const hasTabMenu = computed(() => {
  if (props.tab.type !== 'start' && props.tab.type !== 'settings' && props.tab.type !== 'netscan') return true
  return props.tab.type === 'terminal' || hasLocatableConnection.value || hasServerHost.value
})

function onDragStart(e: DragEvent) {
  e.dataTransfer?.setData('application/tab-id', props.tab.id)
  e.dataTransfer?.setData('application/tab-type', props.tab.type)
  if (props.isActive) {
    e.dataTransfer?.setData('application/is-active-tab', '1')
  }
  e.dataTransfer!.effectAllowed = 'move'

  // Expose the dragged tab id for dragover handlers (dataTransfer.getData is
  // only readable during drop). TerminalTabContent uses it to detect the
  // active tab hovering its own content and only then switches to the
  // adjacent tab to offer the workspace-merge drop target — so a plain
  // tab-bar reorder never steals the selection.
  tabStore.setDraggingTabId(props.tab.id)
}

function onDragEnd() {
  tabStore.setDraggingTabId(null)
  // The drag ended without consuming the tab (tab-bar reorder, cancelled
  // drag, rejected drop): restore the selection the dragstart-adjacent
  // switch may have moved. A successful workspace merge removes the tab, so
  // there is nothing to restore (and this element no longer exists).
  if (tabStore.activeTabId !== props.tab.id && tabStore.tabs.some(t => t.id === props.tab.id)) {
    tabStore.setActiveTab(props.tab.id)
  }
}

function onContextMenu(e: MouseEvent) {
  e.preventDefault()
  e.stopPropagation()
  ctxMenuRef.value?.openAt(e.clientX, e.clientY, props.tab)
  if (supportsOutputLog.value) {
    refreshOutputLogState()
  }
}

function closeContextMenu() {
  ctxMenuVisible.value = false
}


function startEdit() {
  closeContextMenu()
  editName.value = props.tab.name
  editing.value = true
  nextTick(() => {
    editInputRef.value?.focus()
    editInputRef.value?.select()
  })
}

function confirmEdit() {
  if (!editing.value) return
  editing.value = false
  tabStore.endTabRename()
  const newName = editName.value.trim()
  if (newName && newName !== props.tab.name) {
    tabStore.renameTab(props.tab.id, newName)
  }
}

function cancelEdit() {
  editing.value = false
  tabStore.endTabRename()
}

// F2 (issue #1336): the store asks the active tab to open its rename box.
watch(() => tabStore.renamingTabId, id => {
  if (id === props.tab.id && !editing.value) startEdit()
})

function toggleLock() {
  tabStore.toggleTabLock(props.tab.id)
  closeContextMenu()
}

function toggleBroadcastTarget() {
  if (isBroadcastTarget.value) {
    tabStore.disableBroadcastForTab(props.tab.id)
  } else {
    tabStore.enableBroadcastForTab(props.tab.id)
  }
  closeContextMenu()
}

function toggleAiLock() {
  if (props.tab.type === 'terminal') {
    emit('toggleAiLock', props.tab.panelId)
  }
  closeContextMenu()
}

function closeTab() {
  emit('close', props.tab.id)
  closeContextMenu()
}

function closeOther() {
  const allTabs = tabStore.tabs
  const currentIdx = allTabs.findIndex(t => t.id === props.tab.id)
  const ids = allTabs.filter((t, i) => i !== currentIdx && !t.locked).map(t => t.id)
  if (ids.length) emit('closeBatch', ids)
  closeContextMenu()
}

function closeRight() {
  const allTabs = tabStore.tabs
  const currentIdx = allTabs.findIndex(t => t.id === props.tab.id)
  const ids = allTabs.slice(currentIdx + 1).filter(t => !t.locked).map(t => t.id)
  if (ids.length) emit('closeBatch', ids)
  closeContextMenu()
}

async function copyHostAddress() {
  const host = serverHost.value
  if (!host) return
  // Wails clipboard, falling back to the browser API when the runtime is
  // absent (plain dev in a browser) or the call fails.
  let ok = false
  try { ok = await Clipboard.SetText(host) } catch { ok = false }
  if (!ok) {
    try { await navigator.clipboard.writeText(host) } catch { /* no clipboard */ }
  }
  msg.success(t('tab.hostCopied', { host }))
  closeContextMenu()
}

function onDuplicate() {
  closeContextMenu()
  duplicateSession(props.tab)
}

function onDuplicateChannel() {
  closeContextMenu()
  duplicateChannel(props.tab)
}

function onSplit(direction: 'horizontal' | 'vertical') {
  closeContextMenu()
  splitTerminal(props.tab, direction)
}

// Dissolve: every member panel returns to the tab bar as a live terminal tab
// (sessions stay alive, broadcast cleared). NOT routed through closeTab —
// that would close the sessions.
async function onDissolveWorkspace() {
  closeContextMenu()
  const wsTab = props.tab as WorkspaceTab
  try {
    await ElMessageBox.confirm(
      t('workspace.dissolveConfirm', { name: wsTab.name, count: wsTab.panelIds.length }),
      t('workspace.dissolve'),
      { confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel'), type: 'warning' }
    )
  } catch {
    return
  }
  const created = tabStore.dissolveWorkspace(wsTab.id)
  if (created.length > 0) msg.success(t('workspace.dissolvedToast', { count: created.length }))
}

// Save: create/overwrite the `type: "workspace"` connection record backing
// this tab (see composables/savedWorkspace.ts for the upsert semantics).
async function onSaveWorkspace() {
  closeContextMenu()
  await saveWorkspaceToConnections(props.tab as WorkspaceTab)
}

// Dispatch a 'panel:reconnect' event so the owning content (Panel.vue for
// terminals, the desktop tab-content components for rdp/vnc/spice/x11) can
// force-disconnect and re-initiate the connection.
function onReconnect() {
  closeContextMenu()
  const panelId = 'panelId' in props.tab ? props.tab.panelId : ''
  if (!panelId) return
  window.dispatchEvent(new CustomEvent('panel:reconnect', { detail: { panelId } }))
}

function openSftp() {
  const panel = panelStore.getPanel((props.tab as TerminalTab).panelId)
  if (panel) {
    // sourceTabId anchors the new SFTP tab beside this tab (not the active one)
    window.dispatchEvent(new CustomEvent('app:connect-sftp', { detail: { ...panel, sourceTabId: props.tab.id } }))
  }
  closeContextMenu()
}

function uploadFileRz() {
  window.dispatchEvent(new CustomEvent('terminal:send-rz', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

function openMonitor() {
  const panel = panelStore.getPanel((props.tab as TerminalTab).panelId)
  if (panel) {
    // sourceTabId anchors the new monitor tab beside this tab (not the active one)
    window.dispatchEvent(new CustomEvent('app:connect-monitor', { detail: { ...panel, sourceTabId: props.tab.id } }))
  }
  closeContextMenu()
}

function openTerminal() {
  const panel = panelStore.getPanel((props.tab as SFTPTab).panelId)
  if (panel?.config) {
    // Rewrite standalone sftp/scp configs to 'ssh' so onConnect opens a
    // terminal instead of following their file-browser spec.
    window.dispatchEvent(new CustomEvent('app:connect-terminal', { detail: { ...panel, config: asSshTerminalConfig(panel.config) } }))
  }
  closeContextMenu()
}

function locateHost() {
  const panel = panelStore.getPanel((props.tab as TerminalTab).panelId)
  if (panel?.config?.id) {
    window.dispatchEvent(new CustomEvent('app:locate-connection', { detail: { id: panel.config.id } }))
  }
  closeContextMenu()
}

function enterDesktopFullScreen() {
  closeContextMenu()
  tabStore.setActiveTab(props.tab.id)
  nextTick(() => {
    window.dispatchEvent(new CustomEvent(`${props.tab.type}:fullscreen`, { detail: { panelId: (props.tab as RDPTab | VNCTab | SPICETab).panelId } }))
  })
}

// Cast v2 recording controls (same session-keyed recorder the terminal uses).
function terminalSessionId(): string {
  if (props.tab.type !== 'terminal') return ''
  const panel = panelStore.getPanel((props.tab as TerminalTab).panelId)
  return panel?.sessionId || ''
}

function isTabRecording(): boolean {
  const sid = terminalSessionId()
  return !!sid && getSessionRecorder(sid).isRecording()
}

async function toggleTabRecording() {
  closeContextMenu()
  const sid = terminalSessionId()
  if (!sid) return
  const recorder = getSessionRecorder(sid)
  try {
    if (recorder.isRecording()) {
      const path = await recorder.stop()
      msg.copyable(t('record.stopped', { path }), 'info')
    } else {
      const managed = getManagedTerminal(sid)
      const panel = panelStore.getPanel((props.tab as TerminalTab).panelId)
      const path = await recorder.start(sid, managed?.terminal.cols || 80, managed?.terminal.rows || 24, panel?.config?.name || sid)
      maybeWarnSensitive(t('record.sensitiveWarning'))
      msg.copyable(t('record.started', { path }), 'success')
    }
  } catch (e: any) {
    msg.error(t('record.startFailed', { error: String(e?.message ?? e) }))
  }
}

// One RecordList instance lives in BaseTerminal; reuse the event pattern the
// export/reset actions already use.
function openRecordListEvent() {
  window.dispatchEvent(new CustomEvent('terminal:record-list', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

function toggleTabLineNumbers() {
  closeContextMenu()
  settingsStore.updateTerminal({ showLineNumbers: !settingsStore.settings.terminal.showLineNumbers })
}

function toggleTabTimestamps() {
  closeContextMenu()
  settingsStore.updateTerminal({ showTimestamps: !settingsStore.settings.terminal.showTimestamps })
}

function triggerSearch() {
  window.dispatchEvent(new CustomEvent('terminal:open-search', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

function triggerExport() {
  window.dispatchEvent(new CustomEvent('terminal:export', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

function triggerResetOutput() {
  window.dispatchEvent(new CustomEvent('terminal:reset-output', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

function triggerClearScrollback() {
  window.dispatchEvent(new CustomEvent('terminal:clear-scrollback', { detail: { panelId: (props.tab as TerminalTab).panelId } }))
  closeContextMenu()
}

onMounted(async () => {
  if (supportsOutputLog.value) {
    await refreshOutputLogState()
  }
})
</script>

<style scoped>
.tab-item {
  display: flex;
  align-items: center;
  gap: 0.125rem;
  height: 1.75rem;
  min-width: 9rem;
  padding: 0 0.75rem;
  margin: 0 1px;
  user-select: none;
  border-radius: var(--radius-sm);
  position: relative;
  color: var(--text-secondary);
  font-size: 0.75rem;
  transition: background 0.15s ease, color 0.15s ease;
  flex-shrink: 0;
  --wails-draggable: no-drag;
}
.tab-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.tab-item.active {
  background: var(--bg-active);
  color: var(--text-primary);
}
/* Per-connection tab tint. Low alpha over the theme background keeps text
   legible in both light and dark themes; increasing alpha on hover/active
   preserves the same state feedback as untinted tabs. Status indicators
   (notification dot, progress bar, recording dot) are separate elements and
   remain fully visible. */
.tab-item.tab-colored {
  background: rgba(var(--tab-tint-rgb), 0.16);
}
.tab-item.tab-colored:hover {
  background: rgba(var(--tab-tint-rgb), 0.28);
}
.tab-item.tab-colored.active {
  background: rgba(var(--tab-tint-rgb), 0.38);
}
/* Colour rows in the tab context menu's tint flyout: a leading dot in the
   row's colour. Slot content keeps this component's scope id even inside the
   teleported flyout, so the scoped rule applies. */
.menu-color-dot {
  display: inline-block;
  width: 0.875rem;
  height: 0.875rem;
  border-radius: 50%;
  flex-shrink: 0;
  margin-right: 0.375rem;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.18);
}
.menu-color-dot.none {
  background: transparent;
  box-shadow: inset 0 0 0 1px var(--text-disabled);
}
/* AI-locked tabs are signalled by the tab icon alone: a solid warning-coloured
   icon with a soft glow. No surface tint — low-alpha warning colour over the
   dark background turns muddy (issue #928), and at higher alpha it reads as a
   flat orange block. */
.tab-type-icon.ai-locked-icon {
  color: var(--warning);
}
.tab-name {
  font-size: 0.75rem;
  white-space: nowrap;
  overflow: hidden;
  /* Keep a full IPv6 address visible; longer custom names still use ellipsis. */
  max-width: 18.75rem;
  display: flex;
  align-items: center;
  gap: 0.375rem;
}
.tab-name-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tab-shortcut {
  flex-shrink: 0;
  margin-left: 0.25rem;
  color: var(--text-muted);
  font-size: 0.625rem;
  font-weight: 500;
  /* UI font so macOS modifier symbols (⌘⌥⇧) render with their native
     system-font shapes instead of a mono fallback. */
  font-family: var(--font-ui);
}
.tab-disconnected {
  opacity: 0.5;
}
.tab-icon-wrapper {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  margin-right: 0.25rem;
}
.tab-type-icon {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1rem;
  height: 1rem;
  color: var(--text-muted);
}
/* Broadcast status icon occupies the exact same far-right slot as the right
   close button: with margin-left:auto it pushes to the edge, and the right X
   is v-if'd out of the DOM (see template) whenever the icon is shown, so the
   two are never siblings — the icon sits precisely where the X would. In the
   default (left-close) layout there is no right X, so the icon always takes
   the slot. Reserving real layout space (not absolute positioning) means it
   never overlaps the tab name. */
.tab-broadcast-icon {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  margin-left: auto;
  color: var(--accent);
}
.tab-notification-dot {
  position: absolute;
  top: -0.125rem;
  right: -0.25rem;
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 1px var(--bg-base);
}
/* OSC 9;4 progress bar along the tab's bottom edge (see template). */
.tab-progress {
  position: absolute;
  left: 0;
  bottom: 0;
  height: 2px;
  min-width: 2px;
  background: var(--accent);
  border-radius: var(--radius-sm);
  pointer-events: none;
  transition: width 0.2s ease;
}
.tab-progress-2 {
  background: #e5484d;
}
.tab-progress-4 {
  background: var(--warning-tab, #f5a623);
}
.tab-progress-3 {
  width: 40%;
  animation: tab-progress-indeterminate 1.4s linear infinite;
}
@keyframes tab-progress-indeterminate {
  from { left: -40%; }
  to { left: 100%; }
}
.tab-log-dot {
  position: absolute;
  right: -0.125rem;
  bottom: -0.125rem;
  width: 0.375rem;
  height: 0.375rem;
  background: #e5484d;
  border-radius: 50%;
  pointer-events: auto;
}
.tab-item.active .tab-type-icon {
  color: var(--accent);
}
/* Semibold the active tab's title so it reads at a glance; the strip's
   9rem min-width + ellipsis keep any width shift contained. */
.tab-item.active .tab-name {
  font-weight: 600;
}
/* Locked wins over the active accent: the AI state must stay visible when the
   tab is selected. */
.tab-item.active .tab-type-icon.ai-locked-icon {
  color: var(--warning);
}
.transfer-indicator {
  color: var(--accent);
  flex-shrink: 0;
  line-height: 1;
}
.tab-name-input {
  font-size: 0.75rem;
  font-family: inherit;
  color: var(--text-primary);
  background: var(--bg-base);
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  padding: 0.125rem 0.375rem;
  width: 7.5rem;
  outline: none;
}
.tab-close {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1rem;
  height: 1rem;
  margin-right: 0.25rem;
  padding: 0;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  font-size: 1rem;
  transition: all 0.12s ease;
}
.tab-close:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
/* Close button on the right side of the tab (appearance setting).
   margin-left:auto pushes it flush to the far right edge of the tab
   (inside the 0.75rem horizontal padding), instead of hugging the name.

   The button is always present in the layout when the right-side setting is on
   — ghosted (visibility:hidden) while not hovered OR the tab is locked — so its
   slot is always reserved; showing the X only toggles visibility instead of
   inserting/removing an element, which would otherwise re-truncate long names
   and cause jitter (including the instant the tab is locked). */
.tab-close.tab-close-right {
  margin-left: auto;
  margin-right: 0;
}
.tab-close-right-ghost {
  visibility: hidden;
  /* Hide instantly on mouse-leave: `.tab-close` carries transition:all, and
     visibility is a transitionable property, so a visible→hidden ghost would
     otherwise linger for the transition duration. */
  transition: visibility 0s;
}
</style>
