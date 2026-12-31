<template>
  <el-config-provider :locale="elLocale">
  <div class="app-container" :class="{ 'has-bg': bgVisible }">
    <div v-if="bgVisible" class="app-bg" :style="bgStyle"></div>
    <AppHeader
      ref="fluidHeader"
      :sidebar-visible="sidebarVisible"
      @toggle-right-panel="onToggleRightPanel"
      @toggle-sidebar="sidebarVisible = !sidebarVisible"
      @open-settings="openSettings"
      @open-netscan="openNetscan"
      @open-tools="openTools"
      @open-packetcap="openPacketcap"
      @open-firewall="openFirewall"
      @open-local-services="openLocalServices"
      @open-new-connection="onNewConnectionFromStart"
      @close-tab="closeTab"
      @close-tab-batch="closeTabBatch"
      @disconnect-mcp-session="disconnectMcpSession"
      @toggle-bottom-panel="onToggleBottomPanel"
      @tab-dragstart="onTabDragStart"
      @new-local-terminal="createNewTab"
    />
    <div class="main-content">
      <!-- Left dock: the Sidebar shell (dock="sidebar") hosting the panel
           bodies (SidebarPanels) in its slot. -->
      <Sidebar ref="sidebarRef" dock="sidebar" :visible="sidebarVisible" @collapse="sidebarVisible = !sidebarVisible" @reveal="sidebarVisible = true" @select="onSidebarStripSelect">
        <SidebarPanels ref="sidebarPanelsRef" @connect="onSidebarConnect" @connect-to-workspace="onSidebarConnectToWorkspace" @create-workspace="(configs: any) => onCreateWorkspaceFromConfigs(configs)" @connect-only="onConnectOnly" @open-netscan="openNetscan" @open-settings="openSettings" />
      </Sidebar>
      <div class="center-column">
      <div class="tab-area" :class="{ frameless: tabAreaFrameless }">
        <template v-if="activeTab">
          <KeepAlive :include="keepAliveInclude">
            <component :is="getTabComponent(TerminalTabContent, activeTab.id)"
              v-if="activeTab.type === 'terminal'"
              :key="activeTab.id"
              :tab="activeTab"
              @close="closeTab"
            />
            <component :is="getTabComponent(SettingsTabContent, activeTab.id)"
              :key="activeTab.id"
              v-else-if="activeTab.type === 'settings'"
            />
            <component :is="getTabComponent(ToolsTabContent, activeTab.id)"
              :key="activeTab.id"
              v-else-if="activeTab.type === 'tools'"
            />
            <component :is="getTabComponent(NoteTabContent, activeTab.id)"
              :key="activeTab.id"
              v-else-if="activeTab.type === 'note'"
              :note-id="activeTab.noteId"
            />
            <component :is="getTabComponent(WorkspaceContent, activeTab.id)"
              :key="activeTab.id"
              v-else-if="activeTab.type === 'workspace'"
              :tab="activeTab"
            />
            <component :is="getTabComponent(FileTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'sftp'"
              :key="activeTab.id"
              :panel-id="activeTab.panelId"
            />
            <component :is="getTabComponent(RDPTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'rdp'"
              :key="activeTab.id"
              :panel-id="activeTab.panelId"
              :config="getPanelConfig(activeTab.panelId)"
              :session-id="getPanelSessionId(activeTab.panelId)"
            />
            <component :is="getTabComponent(VNCTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'vnc'"
              :key="activeTab.id"
              :panel-id="activeTab.panelId"
              :config="getPanelConfig(activeTab.panelId)"
              :session-id="getPanelSessionId(activeTab.panelId)"
            />
            <component :is="getTabComponent(SPICETabContent, activeTab.id)"
              v-else-if="activeTab.type === 'spice'"
              :key="activeTab.id"
              :panel-id="activeTab.panelId"
              :config="getPanelConfig(activeTab.panelId)"
              :session-id="getPanelSessionId(activeTab.panelId)"
            />
            <component :is="getTabComponent(X11DesktopTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'x11-desktop'"
              :key="activeTab.id"
              :panel-id="activeTab.panelId"
              :config="getPanelConfig(activeTab.panelId)"
              :session-id="getPanelSessionId(activeTab.panelId)"
            />
            <!-- Browser tabs do NOT render here: see webBrowserTabs below. -->
            <component :is="getTabComponent(DBTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'database'"
              :key="activeTab.id"
              :session-id="getPanelSessionId(activeTab.panelId) || ''"
              :host-name="getPanelConfig(activeTab.panelId)?.host || ''"
              :default-db-name="getPanelConfig(activeTab.panelId)?.dbName"
              :db-type="getPanelConfig(activeTab.panelId)?.dbType || ''"
            />
            <component :is="getTabComponent(RedisTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'redis' || activeTab.type === 'valkey'"
              :key="activeTab.id"
              :session-id="getPanelSessionId(activeTab.panelId) || ''"
              :key-separator="getPanelConfig(activeTab.panelId)?.redisKeySeparator ?? ''"
            />
            <component :is="getTabComponent(MongoDBTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'mongodb'"
              :key="activeTab.id"
              :session-id="getPanelSessionId(activeTab.panelId) || ''"
            />
            <component :is="getTabComponent(ElasticsearchTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'elasticsearch' || activeTab.type === 'opensearch'"
              :key="activeTab.id"
              :session-id="getPanelSessionId(activeTab.panelId) || ''"
            />
            <component :is="getTabComponent(MonitorTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'monitor'"
              :key="activeTab.id"
              :session-id="getPanelSessionId(activeTab.panelId) || ''"
            />
            <component :is="getTabComponent(K8sTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'k8s'"
              :key="activeTab.id"
              :tab="activeTab"
              :connection="k8sConnectionForTab(activeTab)"
            />
            <component :is="getTabComponent(ContainerTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'container'"
              :key="activeTab.id"
              :tab="activeTab"
            />
            <component :is="getTabComponent(StartTabContent, activeTab.id)"
              v-else-if="activeTab.type === 'start'"
              :key="activeTab.id"
              :tab="activeTab"
              @connect="onConnect"
              @connect-to-workspace="({ configs, workspaceId }: any) => { for (const c of configs) onConnect(c, undefined, undefined, true, workspaceId) }"
              @create-workspace="(configs: any) => onCreateWorkspaceFromConfigs(configs)"
              @new-workspace="onNewWorkspace"
              @new-connection="onNewConnectionFromStart"
              @local-terminal="createLocalTerminalWithShell"
              @close-self="(tabId: string) => closeTab(tabId)"
              @edit-connection="onEditConnection"
              @change-group="onChangeGroupFromStart"
              @change-group-ids="onChangeGroupFromStartIds"
              @change-group-parent="onChangeGroupParentFromStart"
            />
          </KeepAlive>
        </template>
        <!-- Embedded browser tabs live OUTSIDE the KeepAlive switch.
             Detaching and re-inserting an iframe destroys its browsing
             context, so KeepAlive caching still reloads the page on every
             tab switch. Instead every open browser tab stays permanently
             mounted here and visibility is toggled with v-show — the iframe
             never moves in the DOM, so the page (and its login session)
             survives tab switches untouched. -->
        <div
          v-for="tab in webBrowserTabs"
          :key="tab.id"
          class="browser-tab-slot"
          v-show="activeTab && activeTab.id === tab.id"
        >
          <BrowserTabContent
            :panel-id="tab.panelId"
            :config="getPanelConfig(tab.panelId)"
          />
        </div>
      </div>
      <!-- Bottom + right docks: the same Sidebar shell as the left dock,
           hosting the views docked there. Tab clicks route inside the shell
           (active view + companion sessions); collapse hides the dock. -->
      <Sidebar dock="bottom" body-id="bottom-panel-body" @collapse="uiLayout.setBottomPanelVisible(false)" @reveal="sidebarVisible = true" />
      </div>
      <Sidebar dock="right" body-id="right-panel-body" @collapse="uiLayout.setRightPanelVisible(false)" @reveal="sidebarVisible = true" />
    </div>
    <!-- Universal ＋ junctions: four-way grips wherever a vertical drag bar
         (workspace splitter / sidebar / AI sidebar handle) crosses a
         horizontal one (row splitter / bottom panel handle) -->
    <SplitterCrossings />
    <ConnectionForm v-if="connectionFormMounted" v-model="showConnectionForm" :edit-config="editConfig" :default-group-id="pendingGroupId" @save="onSaveOnly" @connect="(c: ConnectionConfig, ko?: boolean) => { const wasEdit = !!editConfig?.id; editConfig = null; onConnect(c, ko, wasEdit) }" @connect-only="onConnectOnly" @cancel="editConfig = null" />

    <CredentialPrompt
      v-if="credentialPromptMounted"
      v-model:visible="credentialVisible"
      :title="credentialTitle"
      :subtitle="credentialSubtitle"
      :fields="credentialFields"
      :initial-user="credentialInitialUser"
      :initial-password="credentialInitialPassword"
      @resolve="onCredentialResolve"
    />

    <Menu ref="inputMenuRef" v-model:visible="inputMenuVisible">
      <MenuItem v-if="!inputMenuReadonly" iconic :icon="Scissors" @click="inputMenuCut">{{ t('common.cut') }}</MenuItem>
      <MenuItem iconic :icon="Copy" @click="inputMenuCopy">{{ t('common.copy') }}</MenuItem>
      <MenuItem v-if="!inputMenuReadonly" iconic :icon="ClipboardPaste" @click="inputMenuPaste">{{ t('common.paste') }}</MenuItem>
      <MenuItem iconic :icon="ListChecks" @click="inputMenuSelectAll">{{ t('input.selectAll') }}</MenuItem>
    </Menu>

    <MCPApprovalDialog
      v-if="mcpApprovalMounted"
      :visible="mcpApprovalVisible"
      :request="mcpApprovalRequest"
      @resolve="onMcpApprovalResolve"
    />

    <SyncConflictDialog v-if="syncConflictMounted" />
    <UpdateNotice v-if="updateNoticeMounted" />
    <UpdateDialog v-if="updateDialogMounted" />
    <WorkspaceSaveDialog v-if="workspaceDialogMounted" />
    <MultilinePasteDialog v-if="pasteDialogMounted" />
    <DataDirDialog v-if="dataDirMounted" v-model:visible="dataDirVisible" :first-run="credStore.firstRun || credStore.dataDirInfo.firstRun" @done="onDataDirDone" />
    <EncryptionModeDialog v-if="encryptMounted" v-model:visible="encryptVisible" :existing-secrets="credStore.status.existingSecrets" @done="onEncryptDone" />
    <CredentialUnlockDialog v-if="unlockMounted" v-model:visible="unlockVisible" @done="onUnlockDone" @reset="onReset" />
    <MobileKeyBar v-if="keyBarSessionId" :key="keyBarSessionId" :session-id="keyBarSessionId" />
    <NetworkScanTabContent v-if="netscanMounted" v-model:visible="netscanVisible" @new-connection="onNetscanNewConnection" />
    <!-- Policy-gated panels: mounted only when the server policy bound their
         feature group, so a default-deny web deployment never calls an
         unbound method (the capture panel fetches interfaces on mount). -->
    <PacketCaptureTabContent v-if="features.enabled('packetCapture') && packetcapMounted" v-model:visible="packetcapVisible" />
    <FirewallTabContent v-if="features.enabled('firewall') && firewallMounted" v-model:visible="firewallVisible" />
    <LocalServices v-if="features.enabled('localServices') && localServicesMounted" v-model:visible="localServicesVisible" />
    <HostKeyChangedDialog />
    <!-- Single teleported connection hover tooltip for every view. -->
    <ConnHoverTip />
  </div>
  </el-config-provider>
</template>

<script setup lang="ts">
import { isTerminalOnlyShortcutKey } from './composables/useKeyboardShortcuts'
import { updateWinRMVersion } from './services/panelShell'
import { ref, computed, watch, nextTick, onMounted, onUnmounted, provide, h, defineAsyncComponent, type Component } from 'vue'
import { Scissors, Copy, ClipboardPaste, ListChecks } from '@lucide/vue'
import { remoteDesktopOwnsKey } from './utils/remoteKeyboard'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import zhTw from 'element-plus/es/locale/lang/zh-tw'
import enUs from 'element-plus/es/locale/lang/en'
import ja from 'element-plus/es/locale/lang/ja'
import ko from 'element-plus/es/locale/lang/ko'
import de from 'element-plus/es/locale/lang/de'
import es from 'element-plus/es/locale/lang/es'
import fr from 'element-plus/es/locale/lang/fr'
import ru from 'element-plus/es/locale/lang/ru'
import tr from 'element-plus/es/locale/lang/tr'
import AppHeader from './components/AppHeader.vue'
import Sidebar from './components/Sidebar.vue'
import MobileKeyBar from './components/MobileKeyBar.vue'
import { isMobilePlatform } from './utils/platform'
import { mergeMcpApprovalQueue, removeMcpApprovalFromQueue } from './utils/mcpApprovalQueue'
import { shouldAutoSwitchToFiles } from './utils/autoSwitchFiles'
import { createNamedTabComponent, type TabComponent } from './utils/tabComponent'
import { noteDisplayTitle } from './utils/noteTitle'
import { startAndroidKeepAlive, stopAndroidKeepAlive } from './utils/androidKeepAlive'
import { writeClipboard } from './composables/useClipboardWrite'
import HostKeyChangedDialog from './components/HostKeyChangedDialog.vue'
import ConnHoverTip from './components/ConnHoverTip.vue'
import BrowserTabContent from './components/BrowserTabContent.vue'
import StartTabContent from './components/StartTabContent.vue'
import SidebarPanels from './components/SidebarPanels.vue'
import SplitterCrossings from './components/SplitterCrossings.vue'
import type { CredentialResult } from './components/CredentialPrompt.vue'
import type { MCPApprovalRequest } from './types/mcp'
import Menu from './components/Menu.vue'
import MenuItem from './components/MenuItem.vue'
import { useLazyMount } from './composables/useLazyMount'
import { useWorkspaceNameDialogState } from './composables/workspaceNameDialog'
import { useMultilinePasteDialogState } from './composables/multilinePasteDialog'

const TerminalTabContent = defineAsyncComponent(() => import('./components/TerminalTabContent.vue'))
const SettingsTabContent = defineAsyncComponent(() => import('./components/SettingsTabContent.vue'))
const ToolsTabContent = defineAsyncComponent(() => import('./components/ToolsTabContent.vue'))
const NoteTabContent = defineAsyncComponent(() => import('./components/NoteTabContent.vue'))
const WorkspaceContent = defineAsyncComponent(() => import('./components/WorkspaceContent.vue'))
const FileTabContent = defineAsyncComponent(() => import('./components/FileTabContent.vue'))
const RDPTabContent = defineAsyncComponent(() => import('./components/RDPTabContent.vue'))
const VNCTabContent = defineAsyncComponent(() => import('./components/VNCTabContent.vue'))
const SPICETabContent = defineAsyncComponent(() => import('./components/SPICETabContent.vue'))
const X11DesktopTabContent = defineAsyncComponent(() => import('./components/X11DesktopTabContent.vue'))
const DBTabContent = defineAsyncComponent(() => import('./components/DBTabContent.vue'))
const RedisTabContent = defineAsyncComponent(() => import('./components/RedisTabContent.vue'))
const MongoDBTabContent = defineAsyncComponent(() => import('./components/MongoDBTabContent.vue'))
const ElasticsearchTabContent = defineAsyncComponent(() => import('./components/ElasticsearchTabContent.vue'))
const MonitorTabContent = defineAsyncComponent(() => import('./components/MonitorTabContent.vue'))
const K8sTabContent = defineAsyncComponent(() => import('./components/K8sTabContent.vue'))
const ContainerTabContent = defineAsyncComponent(() => import('./components/ContainerTabContent.vue'))
const NetworkScanTabContent = defineAsyncComponent(() => import('./components/netscan/NetworkScanTabContent.vue'))
const PacketCaptureTabContent = defineAsyncComponent(() => import('./components/packetcap/PacketCaptureTabContent.vue'))
const FirewallTabContent = defineAsyncComponent(() => import('./components/firewall/FirewallTabContent.vue'))
const LocalServices = defineAsyncComponent(() => import('./components/localsrv/LocalServices.vue'))
const ConnectionForm = defineAsyncComponent(() => import('./components/ConnectionForm.vue'))
const SyncConflictDialog = defineAsyncComponent(() => import('./components/SyncConflictDialog.vue'))
const WorkspaceSaveDialog = defineAsyncComponent(() => import('./components/WorkspaceSaveDialog.vue'))
const MultilinePasteDialog = defineAsyncComponent(() => import('./components/MultilinePasteDialog.vue'))
const UpdateDialog = defineAsyncComponent(() => import('./components/UpdateDialog.vue'))
const UpdateNotice = defineAsyncComponent(() => import('./components/UpdateNotice.vue'))
const DataDirDialog = defineAsyncComponent(() => import('./components/DataDirDialog.vue'))
const EncryptionModeDialog = defineAsyncComponent(() => import('./components/EncryptionModeDialog.vue'))
const CredentialUnlockDialog = defineAsyncComponent(() => import('./components/CredentialUnlockDialog.vue'))
const CredentialPrompt = defineAsyncComponent(() => import('./components/CredentialPrompt.vue'))
const MCPApprovalDialog = defineAsyncComponent(() => import('./components/MCPApprovalDialog.vue'))
import { ElMessage, ElMessageBox, ElCheckbox } from 'element-plus'
import { useConnectionStore } from './stores/connectionStore'
import { useIdentityStore } from './stores/identityStore'
import { useTabStore } from './stores/tabStore'
import { usePanelStore } from './stores/panelStore'
import { useSessionStore } from './stores/sessionStore'
import { useMcpSessionStore } from './stores/mcpSessionStore'
import { useAIStore } from './stores/aiStore'
import { useCompanionStore } from './stores/companionStore'
import { useSettingsStore } from './stores/settingsStore'
import { deferToIdle } from './utils/deferToIdle'
import { useQuickCommandStore } from './stores/quickCommandStore'
import { useMacroStore } from './stores/macroStore'
import { useNotesStore } from './stores/notesStore'
import { useSkillStore } from './stores/skillStore'
import { useCommandStore } from './stores/commandStore'
import { useTunnelStore } from './stores/tunnelStore'
import { useLocalStateStore } from './stores/localStateStore'
import { useUiLayoutStore } from './stores/uiLayoutStore'
import { useFeaturesStore } from './stores/featuresStore'
import type { SidebarView } from './stores/uiLayoutStore'
import { useContainerStore } from './stores/containerStore'
import { useSyncStore } from './stores/syncStore'
import { useCredentialStore } from './stores/credentialStore'
import { disposeSessionStore } from './stores/sessionStore'
import { useUpdateCheck } from './composables/useUpdateCheck'
import { loadKeybindings, installGlobalListener, uninstallGlobalListener, matchDigitShortcut, matchTabCycleShortcut, isRebinding, isTabRenameShortcut } from './composables/useKeyboardShortcuts'
import { focusPanelTerminal, installTerminalFocusRestore } from './composables/useFocusTerminal'
import { useDuplicateSession } from './composables/useDuplicateSession'
import { useTunnelCredentials } from './composables/useTunnelCredentials'
import type { ShortcutAction } from './types/settings'
import { useI18n } from './i18n'
import { flushAIForExit } from './services/quitGuard'
import { CreateSession, CloseSession, RecordRecentConnection, GetPlatform, GetBackgroundImage, SessionStart, RelaunchApp, ResolveMCPApproval, GetPendingMCPApprovals, SessionGetCwd } from '../bindings/github.com/ys-ll/uniterm/app'
import { waitForTerminalSize, followRemoteTitle, disposeTerminal } from './services/terminalManager'
import { msg } from './services/message'
import { unregisterTransferRoute } from './services/transferTaskCenter'
import { clearForegroundCursor } from './services/terminalAgent'
import type { ConnectionConfig, SessionStatus } from './types/session'
import type { PanelType } from './types/workspace'
import { Application, Clipboard, Events } from '@wailsio/runtime'
import { parseQuickConnect } from './utils/quickConnect'
import { getShellLabel as getShellLabelBase, parseWslFromShell } from './utils/shellLabel'
import { reconnectFileTransferPanel } from './composables/usePanelReconnect'
import { launchConnection, launchFileBrowser, launchMonitor, launchWslFileBrowser, launchLocalFileBrowser, launchContainerFileBrowser, persistConnection, configureLauncher } from './composables/connectionLauncher'
import { isWebServerMode, logoutWebUser } from './services/webSftpBridge'

// Headless server deployments hide OS-bound chrome; resolve once at startup.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
import { openSavedWorkspace } from './composables/savedWorkspace'
import { installTabSnapshotSaver, maybeRestoreLastTabs } from './composables/tabSnapshot'
import { createWorkspaceFromSelection } from './composables/createWorkspace'

const bgDataUrl = ref('')

async function loadBackgroundImage() {
  const ls = localStateStore.state
  if (ls.backgroundEnabled && ls.backgroundImage) {
    try {
      bgDataUrl.value = await GetBackgroundImage(ls.backgroundImage)
    } catch {
      bgDataUrl.value = ''
    }
  } else {
    bgDataUrl.value = ''
  }
}

const bgVisible = computed(
  () => localStateStore.state.backgroundEnabled && !!bgDataUrl.value
)

const bgStyle = computed(() => {
  const ls = localStateStore.state
  const fit = ls.backgroundFit || 'cover'
  const style: Record<string, string> = {
    backgroundImage: `url("${bgDataUrl.value}")`,
    filter: ls.backgroundBlur ? `blur(${ls.backgroundBlur}px)` : 'none',
  }
  if (fit === 'cover') {
    style.backgroundSize = 'cover'; style.backgroundPosition = 'center'; style.backgroundRepeat = 'no-repeat'
  } else if (fit === 'contain') {
    style.backgroundSize = 'contain'; style.backgroundPosition = 'center'; style.backgroundRepeat = 'no-repeat'
  } else if (fit === 'center') {
    style.backgroundSize = 'auto'; style.backgroundPosition = 'center'; style.backgroundRepeat = 'no-repeat'
  } else {
    style.backgroundSize = 'auto'; style.backgroundRepeat = 'repeat'
  }
  style['--bg-mask-opacity'] = String((ls.backgroundOpacity ?? 60) / 100)
  return style
})

const connectionStore = useConnectionStore()
const identityStore = useIdentityStore()
const tabStore = useTabStore()
const notesStore = useNotesStore()
// Note tabs follow their note: the tab name mirrors the note title, and a
// deleted note closes its tab (the note itself is only removed by the store).
watch(
  () => notesStore.notes.map(n => `${n.id}:${n.title || ''}:${(n.content || '').slice(0, 80)}`),
  () => {
    for (const tab of [...tabStore.tabs]) {
      if (tab.type !== 'note') continue
      const note = notesStore.get(tab.noteId)
      if (!note) {
        void closeTab(tab.id, { skipConfirm: true })
        continue
      }
      const name = noteDisplayTitle(note) || t('notes.untitled')
      if (tab.name !== name) tabStore.renameTab(tab.id, name)
    }
  }
)
const activeTab = computed(() => tabStore.activeTab)
// Open embedded-browser tabs, kept permanently mounted in the tab area
// (see the browser-tab-slot markup in the template for why).
const webBrowserTabs = computed(() => tabStore.tabs.filter(t => t.type === 'web'))

// KeepAlive caches by vnode key but evicts by component *name* through
// `include`. Give every tab its own wrapper component whose name embeds the
// tab id, and only include currently-open tab ids: closing a tab drops its
// name from `include`, so Vue prunes the cached instance and runs its
// unmount hooks instead of retaining it for the whole app lifetime.
const tabComponentCache = new Map<string, { base: Component; named: TabComponent }>()
function tabCacheName(tabId: string): string {
  return `tab-${tabId}`
}
function getTabComponent(base: Component, tabId: string): TabComponent {
  const cached = tabComponentCache.get(tabId)
  if (cached && cached.base === base) return cached.named
  const named = createNamedTabComponent(base, tabCacheName(tabId))
  tabComponentCache.set(tabId, { base, named })
  return named
}
const keepAliveInclude = computed(() =>
  tabStore.tabs.filter(t => t.type !== 'web').map(t => tabCacheName(t.id))
)
watch(
  () => tabStore.tabs.map(t => t.id),
  (ids) => {
    const live = new Set(ids)
    for (const id of tabComponentCache.keys()) {
      if (!live.has(id)) tabComponentCache.delete(id)
    }
  }
)

/* Tabs whose content draws its own island panels (left tree + right pane,
   or a multi-panel workspace grid): the tab-area frame would be a second
   ring around them, so it hides. */
const FRAMELESS_TAB_TYPES = new Set(['database', 'elasticsearch', 'opensearch', 'mongodb', 'redis', 'valkey', 'k8s', 'container', 'sftp'])
const tabAreaFrameless = computed(() => {
  const tab = activeTab.value
  if (!tab) return false
  if (tab.type === 'workspace') return 'panelIds' in tab && tab.panelIds.length > 1
  return FRAMELESS_TAB_TYPES.has(tab.type)
})
const panelStore = usePanelStore()
const sessionStore = useSessionStore()
const mcpSessionStore = useMcpSessionStore()

// ── Mobile key bar (app-level) ──
// Soft keyboards lack Esc/Tab/arrows/Ctrl combos. The bar floats at the bottom
// of .app-container — directly above the soft keyboard, because MainActivity
// pads the app root by the IME inset. It shows only while the keyboard is up
// from a terminal textarea focus and its session is connected.
const isMobile = isMobilePlatform()
const focusedTerminalSessionId = ref<string | null>(null)

function updateFocusedTerminal(el: HTMLElement | null) {
  focusedTerminalSessionId.value = el?.classList?.contains('xterm-helper-textarea')
    ? el.closest<HTMLElement>('[data-terminal-session-id]')?.dataset.terminalSessionId || null
    : null
}

function onDocFocusIn(e: FocusEvent) {
  updateFocusedTerminal(e.target as HTMLElement | null)
}
function onDocFocusOut() {
  // Focus may move between xterm instances or to nothing; re-check after the
  // focusin/focusout pair settles.
  requestAnimationFrame(() => {
    updateFocusedTerminal(document.activeElement as HTMLElement | null)
  })
}
if (isMobile) {
  document.addEventListener('focusin', onDocFocusIn)
  document.addEventListener('focusout', onDocFocusOut)
}

// ── Background keep-alive (Android) ──
// Without a foreground service, Android freezes the cached process shortly
// after the app is switched away — timers stop and network is suspended,
// which drops live SSH/SFTP sessions. While the app is hidden with live
// sessions, run the keep-alive foreground service (notification appears);
// stop it when the app is visible again.
function hasLiveSessions(): boolean {
  for (const s of sessionStore.sessions.values()) {
    if (s.status === 'connected' || s.status === 'connecting') return true
  }
  return false
}

function onVisibilityChange() {
  if (document.visibilityState === 'hidden') {
    if (hasLiveSessions()) {
      startAndroidKeepAlive('uniTerm', t('app.backgroundKeepAlive'))
    }
  } else {
    stopAndroidKeepAlive()
  }
}
onUnmounted(() => {
  if (isMobile) {
    document.removeEventListener('focusin', onDocFocusIn)
    document.removeEventListener('focusout', onDocFocusOut)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  }
  stopAndroidKeepAlive()
})

const keyBarSessionId = computed(() => {
  const sessionId = focusedTerminalSessionId.value
  if (!isMobile || !sessionId) return null
  if (sessionStore.getStatus(sessionId) !== 'connected') return null
  return sessionId
})
const { duplicateSession } = useDuplicateSession()
const aiStore = useAIStore()
watch(() => aiStore.saveFailed, failed => {
  if (failed) ElMessage.error(t('ai.historySaveFailed'))
})
let flushingQuit = false
async function flushAndQuit() {
  if (flushingQuit) return
  flushingQuit = true
  try {
    if (await flushAIForExit()) Application.Quit()
  } finally {
    flushingQuit = false
  }
}
const unsubFlushQuit = Events.On('app:flush-quit', () => { void flushAndQuit() })
window.addEventListener('uniterm:flush-quit', flushAndQuit)
onUnmounted(() => {
  unsubFlushQuit()
  window.removeEventListener('uniterm:flush-quit', flushAndQuit)
})
const companionStore = useCompanionStore()
const settingsStore = useSettingsStore()
const localStateStore = useLocalStateStore()

// Mirror the background-mode flag onto <body> so teleported menus (children of
// body, outside .app-container) can switch to the blurred translucent skin.
watch(bgVisible, (visible) => {
  document.body.classList.toggle('has-bg', visible)
}, { immediate: true })
const uiLayout = useUiLayoutStore()
const containerStore = useContainerStore()
const syncStore = useSyncStore()
const tunnelStore = useTunnelStore()
const features = useFeaturesStore()
const updateCheck = useUpdateCheck()
let uninstallFocusRestore: (() => void) | null = null
// Unsubscribers for module-level Wails EventsOn listeners (FE-03).
// Tray menu → open the settings tab (Go shows the window first).
let unsubTrayOpenSettings: (() => void) | null = null
let unsubTrayOpenAbout: (() => void) | null = null
let unsubTrayOpenNetscan: (() => void) | null = null
let unsubTrayOpenPacketcap: (() => void) | null = null
let unsubDeepLink: (() => void) | null = null
// Records every terminal's cwd reports app-wide (see companionStore.sessionCwd).
let unsubTerminalCwd: (() => void) | null = null
const { t, locale } = useI18n()
const EL_LOCALE_MAP: Record<string, typeof enUs> = {
  'zh-CN': zhCn, 'zh-TW': zhTw, en: enUs, ja, ko, de, es, fr, ru, tr,
}
const elLocale = computed(() => EL_LOCALE_MAP[locale.value] || enUs)

// ── Credential / first-run flow ─────────────────────────────────
const credStore = useCredentialStore()
const dataDirVisible = ref(false)
const encryptVisible = ref(false)
const unlockVisible = ref(false)
const netscanVisible = ref(false)
const packetcapVisible = ref(false)
const firewallVisible = ref(false)
const localServicesVisible = ref(false)

// Determine which credential dialog (recovery-unlock / setup) to show based
// on the current store status. Shared by startup and by the first-run
// data-dir selection path so that pointing at a directory that already holds
// master-password config correctly prompts for the password.
//
// Mode selection is a first-run (and post-reset) decision only: any state
// with existing local data — a lost keychain key on a copied dir, a failed
// decrypt, missing meta over surviving ciphertext — lands in the unlock
// dialog, whose reset button is the only path that may clear credentials
// before a new mode is chosen. resolveCredentialDialog must never route
// straight to EncryptionModeDialog over existing secrets.
function resolveCredentialDialog() {
  const st = credStore.status
  // Server mode never shows the encryption-mode picker: the master password
  // is the gateway login password and the worker auto-setups on spawn. A
  // NeedsSetup state here means the gateway lost its cached password
  // (restart) — re-login refreshes it, so force a logout instead of showing
  // the dialog.
  if (webServerMode.value && st.needsSetup && !st.existingSecrets) {
    void logoutWebUser()
    return
  }
  if (st.needsSetup && !st.existingSecrets) { encryptVisible.value = true; return }
  if (!st.unlocked) { unlockVisible.value = true }
}

function onDataDirDone(restart: boolean) {
  if (restart) {
    ElMessageBox.confirm(t('dataDir.restartMsg'), t('dataDir.restartTitle'),
      { confirmButtonText: t('settings.restartNow'), cancelButtonText: t('common.cancel'), type: 'warning' })
      .then(async () => { if (await flushAIForExit()) await RelaunchApp() }).catch(() => {})
    return
  }
  // Backend just initialized the stores for the newly selected data dir. Reload
  // so the frontend reflects existing connections/settings/quick-commands/tunnels.
  // When credentials are still locked the loads come back empty and onUnlockDone
  // re-loads after unlock.
  connectionStore.load()
  settingsStore.reload()
  useQuickCommandStore().load()
  useMacroStore().load()
  useNotesStore().reload()
  useSkillStore().reload()
  useCommandStore().reload()
  tunnelStore.load()
  resolveCredentialDialog()
}
const fluidHeader = ref<InstanceType<typeof AppHeader> | null>(null)
const fluidCompanion = new URLSearchParams(location.search).has('fluidCompanion')
function notifyNativeReady() {
  if (fluidCompanion && credStore.status.unlocked) void Events.Emit('fluid:ready')
}
function onEncryptDone() { connectionStore.load(); notifyNativeReady() }
function onUnlockDone() {
  notifyNativeReady()
  connectionStore.load()
  settingsStore.reload()
}
async function onReset() {
  try {
    await ElMessageBox.confirm(t('unlock.resetConfirm'), t('unlock.reset'), { type: 'warning' })
    await credStore.reset()
    encryptVisible.value = true
    unlockVisible.value = false
  } catch { /* cancelled */ }
}

async function checkCredentials() {
  credStore.watchEvents()
  await credStore.loadDataDir()
  await credStore.loadStatus()
  // Backend unreachable (wails3 dev browser preview): every binding call
  // rejects and the placeholder status would wrongly pop the encryption
  // dialog. Skip the whole credential flow so the UI renders for debugging.
  if (!credStore.backendAvailable) {
    console.warn('[uniTerm] Backend unreachable — browser debug mode: credential flow skipped')
    return
  }
  if (credStore.firstRun || credStore.dataDirInfo.firstRun) {
    // Server mode: the gateway already pins each worker to its own isolated
    // default directory, and the alternatives (exe-relative portable, global
    // custom path) would break per-user isolation. Take the default silently.
    if (await isWebServerMode()) {
      await credStore.selectDataDir('default', '', false)
    } else {
      dataDirVisible.value = true
      return
    }
  }
  resolveCredentialDialog()
}
const showConnectionForm = ref(false)
const sidebarVisible = ref(false)
const sidebarRef = ref<any>(null)
// The left dock's panel bodies (connection tree, view hosts, dialogs) —
// mounted inside the Sidebar shell's slot.
const sidebarPanelsRef = ref<any>(null)

// Sidebar strip click: opening the connections view focuses its search box.
function onSidebarStripSelect(view: string) {
  if (view === 'connections') sidebarPanelsRef.value?.focusSearch()
}


// Input context menu state
const inputMenuVisible = ref(false)
const inputMenuReadonly = ref(false)
const inputMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// ── Credential prompt ──────────────────────────────────────────
const credentialVisible = ref(false)
const credentialTitle = ref('')
const credentialSubtitle = ref('')
const credentialFields = ref<('user' | 'password')[]>([])
const credentialResolve = ref<((result: CredentialResult | null) => void) | null>(null)

const credentialInitialUser = ref('')
const credentialInitialPassword = ref('')

function showCredentialDialog(
  title: string,
  subtitle: string,
  fields: ('user' | 'password')[],
  initialUser = '',
  initialPassword = ''
): Promise<CredentialResult | null> {
  return new Promise((resolve) => {
    credentialTitle.value = title
    credentialSubtitle.value = subtitle
    credentialFields.value = fields
    credentialInitialUser.value = initialUser
    credentialInitialPassword.value = initialPassword
    credentialResolve.value = resolve
    credentialVisible.value = true
  })
}

provide('showCredentialDialog', showCredentialDialog)

function onCredentialResolve(result: CredentialResult | null) {
  credentialVisible.value = false
  if (credentialResolve.value) {
    credentialResolve.value(result)
    credentialResolve.value = null
  }
}

// ── MCP approval bridge (external AI agents) ──────────────────────
// backend mcp:approval-request event → queue → dialog → ResolveMCPApproval.
// Concurrent approvals queue up instead of overwriting each other; the
// backend's mcp:approval-cancelled closes items that timed out or were
// cancelled elsewhere.
const pendingMcpApprovals = ref<MCPApprovalRequest[]>([])
// Tracks ids resolved locally or cancelled by the backend so a startup
// snapshot arriving late cannot re-add a dialog the user already closed.
const dismissedMcpApprovalIds = new Set<string>()
const mcpApprovalVisible = computed(() => pendingMcpApprovals.value.length > 0)
const mcpApprovalRequest = computed(() => pendingMcpApprovals.value[0] ?? null)
let unsubMcpApproval: (() => void) | null = null
let unsubMcpApprovalCancelled: (() => void) | null = null
let unsubMcpSessionControl: (() => void) | null = null
let unsubMcpSessionCreated: (() => void) | null = null
let unsubMcpSessionStatus: (() => void) | null = null

// Subscribe during setup, before any awaited startup work: the backend can
// emit mcp:session-created / session:status while the shell is still loading,
// and a late subscriber silently loses the header MCP sessions entry.
// Subscribe to approval events during setup as well: requests emitted while
// onMounted is awaiting startup stores would otherwise be missed forever
// (backend emits once), leaving a Windows toast with no in-app dialog.
unsubMcpApproval = Events.On('mcp:approval-request', (ev) => {
  const item = ev.data as MCPApprovalRequest | null
  if (!item?.id) return
  dismissedMcpApprovalIds.delete(item.id)
  pendingMcpApprovals.value = mergeMcpApprovalQueue(pendingMcpApprovals.value, [item])
})
unsubMcpApprovalCancelled = Events.On('mcp:approval-cancelled', (ev) => {
  dismissMcpApprovalById(ev?.data?.id)
})

function dismissMcpApprovalById(id: unknown) {
  if (typeof id !== 'string' || !id) return
  if (!dismissedMcpApprovalIds.has(id)) {
    dismissedMcpApprovalIds.add(id)
    if (dismissedMcpApprovalIds.size > 500) {
      const oldest = dismissedMcpApprovalIds.values().next().value
      if (oldest !== undefined) dismissedMcpApprovalIds.delete(oldest)
    }
  }
  pendingMcpApprovals.value = removeMcpApprovalFromQueue(pendingMcpApprovals.value, id)
}

async function syncPendingMcpApprovals() {
  try {
    const list = await GetPendingMCPApprovals()
    if (!Array.isArray(list)) return
    pendingMcpApprovals.value = mergeMcpApprovalQueue(
      pendingMcpApprovals.value,
      list as MCPApprovalRequest[],
      id => dismissedMcpApprovalIds.has(id)
    )
  } catch { /* non-Wails environment or binding unavailable */ }
}

unsubMcpSessionCreated = Events.On('mcp:session-created', (ev) => {
  void onMcpSessionCreated(ev.data)
})
unsubMcpSessionControl = Events.On('mcp:session-control', (ev) => {
  if (ev?.data) mcpSessionStore.onControl(ev.data)
})
// Status can arrive before mcp:session-created; onCreated reconciles that
// case, so an unknown id here is simply not a tracked MCP session.
const unsubWinRMVersion = Events.On('session:winrm-version', ev => {
  const { id, version } = ev.data || {}
  if (typeof id === 'string') updateWinRMVersion(id, version)
})
unsubMcpSessionStatus = Events.On('session:status', (ev) => {
  const payload: { id?: string; status?: SessionStatus } = ev.data || {}
  if (!payload.id || !payload.status) return
  mcpSessionStore.onStatus(payload.id, payload.status)
  if (payload.status === 'disconnected' || payload.status === 'error') {
    updateWinRMVersion(payload.id)
    void autoCleanupMcpSession(payload.id)
  }
  if (payload.status === 'disconnected') {
    onExitWhenDoneSessionEnded(payload.id)
  }
})

function onMcpApprovalResolve(approved: boolean, always: boolean, reason: string) {
  const req = mcpApprovalRequest.value
  if (!req) return
  dismissMcpApprovalById(req.id)
  ResolveMCPApproval(req.id, approved, always, reason).catch(() => {
    // Backend no longer has this request (timeout or cancelled elsewhere);
    // never fail silently as if the click had taken effect.
    ElMessage.warning(t('mcp.approvalNoLongerPending'))
  })
}

const connectionFormMounted = useLazyMount(showConnectionForm)
const credentialPromptMounted = useLazyMount(credentialVisible)
const mcpApprovalMounted = useLazyMount(mcpApprovalVisible)
const dataDirMounted = useLazyMount(dataDirVisible)
const encryptMounted = useLazyMount(encryptVisible)
const unlockMounted = useLazyMount(unlockVisible)
const netscanMounted = useLazyMount(netscanVisible)
const packetcapMounted = useLazyMount(packetcapVisible)
const firewallMounted = useLazyMount(firewallVisible)
const localServicesMounted = useLazyMount(localServicesVisible)
const syncConflictMounted = useLazyMount(() => syncStore.conflict !== null)
const updateNoticeMounted = useLazyMount(() => updateCheck.updateNoticeVisible && !!updateCheck.updateInfo)
const updateDialogMounted = useLazyMount(() => updateCheck.updateDialogVisible)
const workspaceDialogState = useWorkspaceNameDialogState()
const workspaceDialogMounted = useLazyMount(() => workspaceDialogState.visible)
const pasteDialogState = useMultilinePasteDialogState()
const pasteDialogMounted = useLazyMount(() => pasteDialogState.visible)

async function onMcpSessionCreated(payload: {
  sessionId: string
  type: string
  name?: string
  host?: string
  config: ConnectionConfig
  background?: boolean
  focus?: boolean
  started?: boolean
}) {
  const cfg = payload.config
  const panel = panelStore.createPanel(cfg, payload.type as PanelType)
  const title = payload.name || payload.host || payload.type
  panelStore.updateTitle(panel.id, title)
  panelStore.bindSession(panel.id, payload.sessionId)
  if (payload.background) {
    // The backend has already started this connection. Preserve any status
    // or output that arrived before the creation event.
    if (!sessionStore.sessions.has(payload.sessionId)) sessionStore.initSession(payload.sessionId)
    const tab = tabStore.createMcpTab(panel.title, panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)
    const status = sessionStore.getStatus(payload.sessionId)
    mcpSessionStore.onCreated({
      sessionId: payload.sessionId,
      tabId: tab.id,
      name: title,
      host: payload.host,
      type: payload.type,
      status
    })
    // A fast disconnect can beat the creation event. Reconcile here so the
    // just-created hidden tab is reclaimed instead of leaking forever.
    if (status === 'disconnected' || status === 'error') {
      void autoCleanupMcpSession(payload.sessionId)
    }
    return
  }

  // Preserve any status or output that arrived before mcp:session-created when
  // the backend already started the session (silent foreground tabs and TCP).
  if (payload.started || payload.type === 'tcp') {
    if (!sessionStore.sessions.has(payload.sessionId)) sessionStore.initSession(payload.sessionId)
  } else {
    sessionStore.initSession(payload.sessionId)
    sessionStore.updateStatus(payload.sessionId, 'connecting')
  }

  const focus = payload.focus ?? false
  const tab = focus
    ? (tabStore.activeTab?.type === 'start'
        ? tabStore.replaceStartTab(tabStore.activeTab.id, title, panel.id)
        : tabStore.createTerminalTab(title, panel.id))
    : tabStore.createTerminalTab(title, panel.id, undefined, { activate: false })
  panelStore.movePanelToTab(panel.id, tab.id)
  // Silent foreground sessions already started in the backend, and TCP sessions
  // connect during CreateSession; only focused non-TCP terminals wait for
  // measured dimensions before starting their PTY.
  if (payload.started || payload.type === 'tcp') return
  try {
    const size = await waitForTerminalSize(payload.sessionId)
    cfg.initialCols = size.cols
    cfg.initialRows = size.rows
    await SessionStart(payload.sessionId, cfg)
  } catch (e) {
    console.error('Failed to start MCP terminal:', e)
    CloseSession(payload.sessionId).catch(() => {})
  }
}


// 凭据补全统一在 composables/useTunnelCredentials.ts：终端连接、容器、K8s 等
// 入口共用同一实现。App.vue 自身的 showCredentialDialog 无法被本组件
// inject 到，需显式传入。
const { ensureConnectionCredentials: ensureCredentials } = useTunnelCredentials(showCredentialDialog)

let inputMenuTarget: HTMLInputElement | HTMLTextAreaElement | HTMLElement | null = null
interface InputMenuSelection {
  text: string
  range?: Range
  start?: number | null
  end?: number | null
}
let inputMenuSelection: InputMenuSelection | null = null

function closeInputMenu() {
  inputMenuVisible.value = false
  inputMenuTarget = null
  inputMenuSelection = null
}

function onInputContextMenu(e: Event) {
  const { x, y, target, readonly } = (e as CustomEvent).detail as {
    x: number; y: number; target: HTMLElement; readonly?: boolean
  }
  inputMenuTarget = target
  inputMenuReadonly.value = !!readonly
  inputMenuSelection = captureInputMenuSelection(target, !!readonly)
  inputMenuRef.value?.openAt(x, y)
}

function captureInputMenuSelection(target: HTMLElement, readonly: boolean): InputMenuSelection {
  if (readonly) {
    return { text: window.getSelection()?.toString() || target.textContent || '' }
  }
  if (target.isContentEditable) {
    const selection = window.getSelection()
    if (selection && selection.rangeCount > 0) {
      const range = selection.getRangeAt(0)
      if (target.contains(range.commonAncestorContainer)) {
        return { text: selection.toString(), range: range.cloneRange() }
      }
    }
    const range = document.createRange()
    range.selectNodeContents(target)
    range.collapse(false)
    return { text: '', range }
  }
  const input = target as HTMLInputElement | HTMLTextAreaElement
  return {
    text: input.value.substring(input.selectionStart ?? 0, input.selectionEnd ?? 0),
    start: input.selectionStart,
    end: input.selectionEnd,
  }
}

function restoreInputMenuSelection(el: HTMLElement, selection: InputMenuSelection) {
  if (el.isContentEditable) {
    el.focus()
    const current = window.getSelection()
    current?.removeAllRanges()
    current?.addRange(selection.range!.cloneRange())
    return
  }
  if (typeof selection.start === 'number' && typeof selection.end === 'number') {
    const input = el as HTMLInputElement | HTMLTextAreaElement
    input.focus()
    input.setSelectionRange(selection.start, selection.end)
  }
}

async function inputMenuCut() {
  const el = inputMenuTarget
  const selection = inputMenuSelection
  closeInputMenu()
  if (!el || !selection) return
  if (!selection.text) return
  const copied = await writeClipboard(selection.text)
  if (!copied) return
  if (el.isContentEditable) {
    restoreInputMenuSelection(el, selection)
    const s = window.getSelection()
    if (s && s.rangeCount > 0) { s.getRangeAt(0).deleteContents() }
  } else {
    setInputSelection(el as HTMLInputElement | HTMLTextAreaElement, '')
  }
  el.dispatchEvent(new Event('input', { bubbles: true }))
}

function inputMenuCopy() {
  const el = inputMenuTarget
  const selection = inputMenuSelection
  closeInputMenu()
  if (!el || !selection) return
  if (!selection.text) return
  void writeClipboard(selection.text)
}

function inputMenuPaste() {
  const el = inputMenuTarget
  const selection = inputMenuSelection
  closeInputMenu()
  if (!el || !selection) return
  // AI input (contenteditable .ai-editable): its attachment list lives in
  // AISidebar, so let it try a clipboard image first — the same
  // `navigator.clipboard.read()` path Ctrl+V uses — then fall back to plain
  // text so right-click "Paste" behaves like Ctrl+V without ever dropping input.
  if (el.isContentEditable && el.classList.contains('ai-editable')) {
    restoreInputMenuSelection(el, selection)
    const hook = (window as any).__aiSidebarPasteFromClipboard
    if (typeof hook === 'function') {
      void hook().then((handled: boolean) => {
        if (handled) return
        Clipboard.Text().then(text => {
          restoreInputMenuSelection(el, selection)
          insertTextAtContentEditable(el, text)
          el.dispatchEvent(new Event('input', { bubbles: true }))
        }).catch(() => {})
      })
      return
    }
  }
  Clipboard.Text().then(text => {
    if (el.isContentEditable) {
      restoreInputMenuSelection(el, selection)
      insertTextAtContentEditable(el, text)
    } else {
      restoreInputMenuSelection(el, selection)
      setInputSelection(el as HTMLInputElement | HTMLTextAreaElement, text)
    }
    el.dispatchEvent(new Event('input', { bubbles: true }))
  }).catch(() => {})
}

function inputMenuSelectAll() {
  const el = inputMenuTarget
  const readonly = inputMenuReadonly.value
  if (el && readonly) {
    const range = document.createRange()
    range.selectNodeContents(el)
    const sel = window.getSelection()
    sel?.removeAllRanges()
    sel?.addRange(range)
  } else if (el && 'select' in el) {
    (el as HTMLInputElement | HTMLTextAreaElement).select()
  }
  closeInputMenu()
}

function setInputSelection(el: HTMLInputElement | HTMLTextAreaElement, text: string) {
  // <input type="number"> (e.g. the port field) doesn't expose a text selection, so
  // selectionStart/End are null. Falling the offsets back to 0 would prepend the pasted
  // text instead of replacing it. Treat the unreadable selection as select-all so paste
  // overwrites the whole value (issue #555).
  const start = el.selectionStart
  const end = el.selectionEnd
  if (start === null || end === null) {
    el.value = text
    el.setSelectionRange(text.length, text.length)
    el.focus()
    return
  }
  el.value = el.value.substring(0, start) + text + el.value.substring(end)
  const pos = start + text.length
  el.setSelectionRange(pos, pos)
  el.focus()
}

function insertTextAtContentEditable(el: HTMLElement, text: string) {
  el.focus()
  const sel = window.getSelection()
  if (sel && sel.rangeCount > 0) {
    const range = sel.getRangeAt(0)
    range.deleteContents()
    range.insertNode(document.createTextNode(text))
    range.collapse(false)
    sel.removeAllRanges()
    sel.addRange(range)
  } else {
    el.textContent += text
  }
}

// Adjust the terminal font size, clamped to the valid range. Shared by the
// Ctrl/Cmd+wheel zoom and the zoom-font-in/out shortcuts.
function adjustFontSize(delta: number) {
  const ts = settingsStore.settings.terminal
  const next = Math.max(8, Math.min(32, ts.fontSize + delta))
  if (next !== ts.fontSize) {
    ts.fontSize = next
    settingsStore.save()
  }
}

function onWheel(e: WheelEvent) {
  // Ctrl/Cmd + wheel zooms the terminal font — macOS (Cmd) and Windows/Linux
  // (Ctrl) alike. Skipped when the user disables it (issue #671, e.g. for
  // scroll-sensitive Mac mice); without preventDefault the wheel then scrolls
  // normally.
  if ((e.ctrlKey || e.metaKey) && settingsStore.settings.terminal.ctrlWheelZoom !== false) {
    e.preventDefault()
    adjustFontSize(e.deltaY < 0 ? 1 : -1)
  }
}

// Platform digit shortcuts: macOS uses Cmd/Option, Windows and Linux use
// Ctrl/Alt. Cmd/Ctrl+1…9 switches tabs, Alt/Option+1…9 switches workspace
// panels. Both digit families are user-configurable
// (keyboard.tabSwitchModifier / keyboard.panelSwitchModifier); when they
// resolve to the same combo the panel shortcuts step aside and their badges
// hide. Panel maximizing moved to the configurable keyboard settings
// (maximizePanel action).
let isMac = false

// Mirror the AI view's on-screen state into aiStore.visible so the AI
// internals (timers, auto-open paths, collapsed styling) keep their single
// source of truth without reaching into the dock layout.
watch(() => uiLayout.aiShown, (shown) => { aiStore.visible = shown }, { immediate: true })

// Toggle the AI panel with the same dock contract as every other panel
// (sidebarViewShortcut): foreground → collapse its dock; otherwise open its
// dock and bring AI to the front. Terminal focus returns on hide, the chat
// input takes it on show. Shared by the keyboard action and double-Ctrl.
function toggleAISidebar() {
  const showing = !uiLayout.aiShown
  sidebarViewShortcut('ai')
  if (showing) {
    nextTick(() => sidebarPanelsRef.value?.focusAIInput())
  } else {
    const pid = tabStore.getActivePanelId()
    if (pid) nextTick(() => focusPanelTerminal(pid))
  }
}

// Double-Ctrl (double-Cmd on macOS, both bound there) opens/closes the AI
// sidebar: two plain keydowns of the SAME modifier within the window, with no
// other key pressed in between (a chord like Ctrl+1 breaks the pair) and no
// auto-repeat (holding the key must not trigger it).
const DOUBLE_CTRL_WINDOW_MS = 400
let lastModKey = ''
let lastModDownAt = 0
let modPairBroken = false

function onPlatformSystemShortcut(e: KeyboardEvent) {
  // Keep configured digit switching local in BBS panes, but leave other
  // terminal-only scenes and all other shortcut combinations untouched.
  if (isTerminalOnlyShortcutKey(e) && !(e.target instanceof Element &&
      e.target.closest('.bbs-host') && /^Digit[1-9]$/.test(e.code))) return
  // Stand down while the settings page captures a rebind — otherwise
  // recording e.g. Ctrl+1 would switch tabs (and Cmd+Q would quit on mac).
  if (e.defaultPrevented || isRebinding() || remoteDesktopOwnsKey(e)) return
  if (e.key === 'Control' || e.key === 'Meta') {
    if (e.repeat) return
    const now = Date.now()
    if (!modPairBroken && e.key === lastModKey && now - lastModDownAt <= DOUBLE_CTRL_WINDOW_MS) {
      lastModKey = ''
      lastModDownAt = 0
      modPairBroken = false
      e.preventDefault()
      e.stopImmediatePropagation()
      toggleAISidebar()
      return
    }
    lastModKey = e.key
    lastModDownAt = now
    modPairBroken = false
    return
  }
  // Any other key (chords included — their modifier keydown already ran above)
  // breaks a forming double-modifier pair.
  modPairBroken = true
  // F2 opens the active tab's rename box (issue #1336 补充说明). Renaming
  // start/settings/netscan tabs is meaningless but harmless, same as dblclick.
  // Stand-down for the sidebar connection list (issue #1732): when the focus
  // is there, F2 renames the selected connection inline instead — the list's
  // own keydown handler takes it from here.
  if (isTabRenameShortcut(e)) {
    if ((e.target as HTMLElement | null)?.closest?.('.connection-list, .search-box')) return
    const tab = tabStore.activeTab
    if (!tab) return
    e.preventDefault()
    e.stopImmediatePropagation()
    tabStore.beginTabRename(tab.id)
    return
  }
  const digitMatch = e.code.match(/^Digit([1-9])$/)
  if (digitMatch) {
    const kb = settingsStore.settings.keyboard
    const active = tabStore.activeTab
    const bbsPanel = e.target instanceof Element && e.target.closest('.bbs-host') &&
      active?.type === 'workspace' && active.panelIds.length > 1 &&
      kb.tabSwitchModifier === undefined && kb.panelSwitchModifier === undefined &&
      e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey
    const target = bbsPanel ? 'panel' : matchDigitShortcut(e, isMac, kb.tabSwitchModifier, kb.panelSwitchModifier)
    if (target === 'panel') {
      const tab = tabStore.activeTab
      if (!tab || tab.type !== 'workspace') return
      const panelId = tab.panelIds[Number(digitMatch[1]) - 1]
      if (!panelId) return
      e.preventDefault()
      e.stopImmediatePropagation()
      tabStore.setActivePanel(tab.id, panelId)
      nextTick(() => focusPanelTerminal(panelId))
      return
    }
    if (target === 'tab') {
      const tab = tabStore.tabs[Number(digitMatch[1]) - 1]
      if (!tab) return
      e.preventDefault()
      e.stopImmediatePropagation()
      tabStore.setActiveTab(tab.id)
      return
    }
  }
  // Platform tab-cycling convention: Cmd+Shift+] / Cmd+Shift+[ on macOS,
  // Ctrl+PageDown / Ctrl+PageUp on Windows/Linux. Fixed aliases, so a user
  // binding for the same combo (handled by the window-level listener first)
  // and the configurable nextTab/prevTab actions are left untouched.
  const cycle = matchTabCycleShortcut(e, isMac)
  if (cycle) {
    e.preventDefault()
    e.stopImmediatePropagation()
    if (cycle === 'next') tabStore.nextTab()
    else tabStore.prevTab()
    return
  }
  if (!isMac || !e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return
  const key = e.key.toLowerCase()
  if (key === 'q') {
    e.preventDefault()
    void flushAndQuit()
  } else if (key === 'w') {
    e.preventDefault()
    const t = tabStore.activeTab
    if (t) closeTab(t.id)
  }
}

onMounted(async () => {
  // Feature flags come from the backend's server policy; load them first so
  // policy-gated panels (capture/firewall/local services) know whether to
  // mount at all.
  features.load()
  connectionStore.load()
  aiStore.init()
  // Register JDBC plugin display names for filter menus/triggers; idle so it
  // never delays first paint (the labels are only shown in menus).
  deferToIdle(async () => {
    try {
      const { JdbcGetPlugins } = await import('../bindings/github.com/ys-ll/uniterm/app')
      const { setJDBCPluginLabels } = await import('./utils/connectionTypes')
      setJDBCPluginLabels((await JdbcGetPlugins()) || [])
    } catch { /* older backend without the binding */ }
  })
  // Update check does an IPC roundtrip (GetAppInfo/isWebServerMode) and
  // schedules network requests — nothing on screen depends on it, so keep it
  // off the startup critical path.
  deferToIdle(() => updateCheck.initAutoCheck())

  // Load local-only state (sidebar visibility, background image, etc.)
  await localStateStore.init()
  // Panel dock layout (sidebar/bottom locations, bottom panel size)
  await uiLayout.init()
  await loadBackgroundImage()
  // Mobile always opens with both sidebars closed, regardless of the
  // persisted desktop state — screen space is too tight to restore panels.
  sidebarVisible.value = isMobilePlatform()
    ? false
    : (localStateStore.state.sidebarVisible ?? false)
  // Pre-load quick commands so suggestions can read them immediately
  useQuickCommandStore().load()
  // Pre-load macros so recording and hotkeys are available immediately
  useMacroStore().load()
  // Pre-load notes so the panel opens instantly
  useNotesStore().load()
  // Pre-load tunnels so auto-start state and the panel are ready
  useTunnelStore().load()
  // Auto-open start tab if no tabs are open
  if (tabStore.tabs.length === 0) {
    tabStore.createStartTab()
  }
  // Reopen-last-session prompt (issue #937): ask before touching tabs, then
  // start recording so the snapshot always mirrors what's open. Not awaited —
  // the dialog must not block the rest of the mount sequence.
  if (!fluidCompanion) maybeRestoreLastTabs(
    count => ElMessageBox.confirm(
      t('start.restoreTabsMessage', { count }),
      t('start.restoreTabsTitle'),
      {
        confirmButtonText: t('start.restoreTabsConfirm'),
        cancelButtonText: t('common.cancel'),
        type: 'info'
      }
    ),
    {
      connectTerminal: (c, p) => connectTerminalSession(c, p, undefined),
      connectMember: workspaceConnectMember
    }
  )
  if (!fluidCompanion) installTabSnapshotSaver()
  window.addEventListener('input:contextmenu', onInputContextMenu)
  // Capture phase: xterm v6's viewport stopPropagation()s wheel events it
  // scrolls, but bails on defaultPrevented — so we must preempt it.
  document.addEventListener('wheel', onWheel, { passive: false, capture: true })
  // macOS system shortcuts (Cmd+Q / Cmd+W) — the digit shortcuts in
  // onPlatformSystemShortcut are armed on every platform.
  try {
    const platform = await GetPlatform()
    isMac = platform === 'darwin'
    // Expose for platform-specific CSS (e.g. dialog close-button styles)
    document.documentElement.dataset.platform = platform
  } catch {
    isMac = false
  }
  document.addEventListener('keydown', onPlatformSystemShortcut, true)
  // Keyboard shortcuts — load once on mount, watch for settings changes
  applyKeybindings()
  installGlobalListener()

  // Restore terminal focus after window drags and sidebar scrollbar clicks
  // (issue #285) — see composables/useFocusTerminal.ts for the policy.
  uninstallFocusRestore = installTerminalFocusRestore()

  // Tray menu: "Settings" / "About" show the window (Go side) then land here.
  unsubTrayOpenSettings = Events.On('app:open-settings', () => openSettings())
  unsubTrayOpenAbout = Events.On('app:open-about', () => openSettings('about'))
  unsubTrayOpenNetscan = Events.On('app:open-netscan', () => openNetscan())
  unsubTrayOpenPacketcap = Events.On('app:open-packetcap', () => openPacketcap())
  unsubDeepLink = Events.On('app:deeplink', (ev) => {
    const p = ev?.data as {
      action?: string
      connectionId?: string
      bookmarkName?: string
      section?: string
      exitWhenDone?: boolean
      telnet?: { host?: unknown; port?: unknown; name?: unknown }
      connection?: { type?: string; host?: string; port?: number; user?: string; name?: string; identity?: string; group?: string }
      ssh?: { host?: unknown; port?: unknown; user?: unknown; keyPath?: unknown; remoteCommand?: unknown; enableX11?: unknown }
      local?: { command?: unknown }
    } | undefined
    if (!p?.action) return
    if (p.action === 'settings') {
      openSettings(p.section || undefined)
    } else if (p.action === 'open' && p.connectionId) {
      void (async () => {
        if (connectionStore.connections.length === 0) {
          await connectionStore.load()
        }
        const conn = connectionStore.connections.find(c => c.id === p.connectionId)
        if (conn) await onConnect(conn)
      })()
    } else if (p.action === 'bookmark' && p.bookmarkName) {
      void openCLIBookmark(p.bookmarkName, !!p.exitWhenDone)
    } else if (p.action === 'telnet-open') {
      enqueueTelnetConsole(p.telnet, !!p.exitWhenDone)
    } else if (p.action === 'quick-connect' && p.connection) {
      void openDeepLinkQuickConnect(p.connection)
    } else if (p.action === 'new-connection' && p.connection) {
      void openDeepLinkNewConnection(p.connection)
    } else if (p.action === 'cli-ssh') {
      void openCLISSH(p.ssh, !!p.exitWhenDone)
    } else if (p.action === 'cli-local') {
      void openCLILocal(p.local, !!p.exitWhenDone)
    }
  })
  try {
    // Only the primary Vue window owns the quit handshake and cold-start links.
    if (!fluidCompanion) {
      Events.Emit('app:ui-ready')
      Events.Emit('app:deeplink-ready')
    }
  } catch { /* non-Wails test environment */ }
  // MCP (external AI agents): approval events are subscribed in setup above;
  // pull the authoritative pending snapshot now that the UI is up so any
  // request emitted before mount is surfaced too.
  void syncPendingMcpApprovals()
  // Remember every terminal session's last reported cwd (OSC 7) regardless of
  // the file sidebar's follow toggle — enabling follow or opening an SFTP view
  // jumps straight to this directory.
  unsubTerminalCwd = Events.On('terminal:cwd', (ev) => {
    const p = ev?.data as { sessionId?: string; cwd?: string } | undefined
    if (p?.sessionId && p.cwd) companionStore.recordSessionCwd(p.sessionId, p.cwd)
  })
  // Panel/Tab/StartTab menu actions
  // Sidebar connection dropped onto a workspace panel: connect it and split
  // in at the drop position (see WorkspaceContent.onPanelDrop Case 0).
  window.addEventListener('app:connect-workspace-panel', ((e: CustomEvent) => {
    const { config, workspaceTabId, targetPanelId, direction, insertBefore } = e.detail || {}
    if (config && workspaceTabId) {
      connectTerminalSession(config, true, undefined, workspaceTabId, { targetPanelId, direction, insertBefore })
    }
  }) as EventListener)
  window.addEventListener('app:open-connection-at', ((e: CustomEvent) => {
    const { connId, index } = e.detail || {}
    const c = connId ? connectionStore.connections.find(x => x.id === connId) : undefined
    if (c) void openConnectionAtIndex(c, typeof index === 'number' ? index : tabStore.tabs.length)
  }) as EventListener)
  window.addEventListener('app:connect-sftp', (async (e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d
    if (c) {
      const prev = tabStore.activeTab
      // Explicit initialPath (sidebar "open standalone tab") wins; otherwise
      // fall back to the terminal's last recorded cwd (right-click "open SFTP").
      let initialPath = d?.initialPath || (d?.sessionId ? companionStore.sessionCwd[d.sessionId] : '')
      if (!d?.initialPath && d?.sessionId) {
        try {
          const current = await SessionGetCwd(d.sessionId)
          if (current) {
            initialPath = current
            companionStore.recordSessionCwd(d.sessionId, current)
          }
        } catch { /* The recorded directory remains the fallback. */ }
      }
      openFileBrowser(c, prev?.type === 'start' ? prev : undefined, d?.sourceTabId, initialPath)
    }
  }) as EventListener)
  window.addEventListener('app:connect-terminal', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) onConnect(c)
  }) as EventListener)
  window.addEventListener('app:connect-wsl-file', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchWslFileBrowser(c, { prevStart: prev?.type === 'start' ? prev : undefined, afterTabId: d?.sourceTabId, initialPath: d?.initialPath }) }
  }) as EventListener)
  window.addEventListener('app:connect-local-file', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchLocalFileBrowser(c, { prevStart: prev?.type === 'start' ? prev : undefined, afterTabId: d?.sourceTabId, initialPath: d?.initialPath }) }
  }) as EventListener)
  window.addEventListener('app:connect-container-file', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchContainerFileBrowser(c, { prevStart: prev?.type === 'start' ? prev : undefined, afterTabId: d?.sourceTabId, initialPath: d?.initialPath }) }
  }) as EventListener)
  window.addEventListener('app:connect-monitor', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; openMonitorPanel(c, prev?.type === 'start' ? prev : undefined, d?.sourceTabId) }
  }) as EventListener)
  // Context-menu "built-in browser" (tunneled quick access): persist=false so
  // SSH-tunneled ephemeral configs stay out of the connection list.
  window.addEventListener('app:connect-web', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) onConnectOnly(c)
  }) as EventListener)
  window.addEventListener('app:connect-rdp', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-vnc', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-spice', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-x11-desktop', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-db', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-k8s', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-ftp', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-smb', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-webdav', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)
  window.addEventListener('app:connect-s3', ((e: CustomEvent) => {
    const d = e.detail; const c = d?.config || d; if (c) { const prev = tabStore.activeTab; launchConnection(c, { prevStart: prev?.type === 'start' ? prev : undefined }) }
  }) as EventListener)

  // DB/Redis/Mongo tabs create their connection via connectionLauncher (runSpec),
  // not in a content component, so their right-click 「重连」(Reconnect) is handled here.
  // Terminal and desktop-protocol panels handle the same event themselves.
  window.addEventListener('panel:reconnect', onPanelReconnectEvent)

  if (fluidCompanion) {
    Events.On('fluid:header', ev => {
      if (ev.data === 'import') fluidHeader.value?.openImport()
      if (ev.data === 'export') fluidHeader.value?.openExport()
      if (ev.data === 'update') fluidHeader.value?.checkUpdate()
    })
    Events.On('fluid:edit', ev => onEditConnection(ev.data as ConnectionConfig))
    Events.On('fluid:connect', ev => {
      const config = ev.data as ConnectionConfig
      if (config?.type) void onConnect(config, false, false, false)
    })
  }
  await checkCredentials()
  notifyNativeReady()
})

function navigatePanel(dir: number) {
  const t = tabStore.activeTab
  if (!t || t.type !== 'workspace') return
  if (t.panelIds.length <= 1) return
  const current = t.activePanelId || t.panelIds[0]
  const idx = t.panelIds.indexOf(current)
  if (idx < 0) return
  const next = t.panelIds[(idx + dir + t.panelIds.length) % t.panelIds.length]
  tabStore.setActivePanel(t.id, next)
}

// What the tab bar "+" button (relayed from TabsList) and the newConnection
// shortcut open (issue #1043): the start page by default, or a local terminal
// with the default shell when newTabAction says so. No shell available ->
// fall back to the start page.
function createNewTab() {
  if (settingsStore.settings.newTabAction === 'localTerminal') {
    const shells = settingsStore.availableShells
    const preferred = settingsStore.settings.defaultLocalShell
    const shell = preferred && shells.includes(preferred) ? preferred : shells[0]
    if (shell) {
      createLocalTerminalWithShell(shell)
      return
    }
  }
  tabStore.createStartTab()
}

// ── Keyboard shortcut handlers (module-level so watch can access them) ──

// Shared semantics for the three sidebar shortcuts (connections/files/monitor):
// when the target view is not in the foreground (sidebar hidden, or open on a
// different view) open the sidebar on it; when it already is, collapse the
// whole sidebar and hand focus back to the terminal. Foreground detection
// reads the sidebar's real activeView, not the companionStore flags — those
// only control whether the files/monitor content is loaded and can drift from
// the view actually shown.
// Collapse the left sidebar and hand focus back to the current panel's
// terminal. The files/monitor load flags are left to Sidebar's own view logic.
function closeSidebar() {
  sidebarVisible.value = false
  const pid = tabStore.getActivePanelId()
  if (pid) nextTick(() => focusPanelTerminal(pid))
}

// Toggle a view on whichever dock it currently lives in (left sidebar, right
// rail or bottom panel): not in the foreground → open it there; already in
// the foreground → collapse its dock and hand focus back to the terminal.
function sidebarViewShortcut(view: SidebarView, usePanelOpener = false) {
  const loc = uiLayout.effectiveLocation(view)
  const isForeground =
    loc === 'bottom'
      ? uiLayout.bottomPanelVisible && uiLayout.bottomActiveView === view
      : loc === 'right'
        ? uiLayout.rightPanelVisible && uiLayout.rightActiveView === view
        : sidebarVisible.value && sidebarPanelsRef.value?.activeView === view
  if (isForeground) {
    if (loc === 'bottom') uiLayout.setBottomPanelVisible(false)
    else if (loc === 'right') uiLayout.setRightPanelVisible(false)
    else closeSidebar()
    return
  }
  // Re-show a view hidden via the panel menu, then surface its dock.
  uiLayout.setViewVisible(view, true)
  if (loc === 'bottom') {
    if (!uiLayout.bottomPanelVisible) uiLayout.setBottomPanelVisible(true)
  } else if (loc === 'right') {
    if (!uiLayout.rightPanelVisible) uiLayout.setRightPanelVisible(true)
  } else {
    sidebarVisible.value = true
  }
  nextTick(() => {
    if (usePanelOpener) sidebarPanelsRef.value?.openQuickCommands()
    else sidebarPanelsRef.value?.openTab(view)
  })
}

// ── Bottom panel (docked panel under the tab area) ──

function onToggleBottomPanel() {
  uiLayout.setBottomPanelVisible(!uiLayout.bottomPanelVisible)
}

// Header right-rail button: show/hide the whole dock (same as the left
// sidebar and bottom panel toggles). The AI panel itself is toggled by the
// keyboard action / double-Ctrl gesture, not here.
function onToggleRightPanel() {
  uiLayout.setRightPanelVisible(!uiLayout.rightPanelVisible)
}

// Bottom-panel tab click: route through Sidebar.openTab so files/monitor
// tabs keep their companion-session open logic; activeView lives in the
// shared uiLayout store, so both strips highlight the same view.
// Bottom/right dock tab clicks route inside the Sidebar shell (active
// view + companion sessions), so the old select handlers that bounced
// through sidebarRef.openTab are gone.

const actionHandlers: Record<ShortcutAction, () => void> = {
  nextTab: () => tabStore.nextTab(),
  prevTab: () => tabStore.prevTab(),
  newConnection: () => { createNewTab() },
  toggleSidebar: () => sidebarViewShortcut('connections'),
  toggleFilePanel: () => sidebarViewShortcut('files'),
  toggleMonitor: () => sidebarViewShortcut('monitor'),
  openQuickCommands: () => sidebarViewShortcut('quickCommands', true),
  toggleNotes: () => sidebarViewShortcut('notes'),
  // Tunnels UI is desktop-only; the shortcut is a no-op in web deployments.
  toggleTunnels: () => { if (!webServerMode.value) sidebarViewShortcut('tunnels') },
  toggleHistory: () => sidebarViewShortcut('history'),
  toggleCommandSend: () => sidebarViewShortcut('commandSend'),
  focusTerminal: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) focusPanelTerminal(pid)
  },
  maximizePanel: () => {
    const tab = tabStore.activeTab
    if (!tab || tab.type !== 'workspace' || !tab.activePanelId) return
    const panelId = tab.activePanelId
    tabStore.toggleWorkspacePanelMaximize(tab.id)
    nextTick(() => focusPanelTerminal(panelId))
  },
  focusAI: () => toggleAISidebar(),
  closePanel: () => {
    const t = tabStore.activeTab
    if (!t) return
    if (t.locked) return
    if (t.type === 'workspace' && t.panelIds.length > 0) {
      const panelId = t.panelIds.length > 1
        ? (t.activePanelId || t.panelIds[t.panelIds.length - 1])
        : t.panelIds[0]
      const sid = panelStore.getPanel(panelId)?.sessionId
      if (sid) CloseSession(sid).catch(() => {})
      companionStore.disposeForPanel(panelId).catch(() => {})
      if (sid) unregisterTransferRoute(sid)
      panelStore.removeTransferTasks(panelId)
      tabStore.removePanelFromWorkspaceTab(t.id, panelId)
      panelStore.removePanel(panelId)
      if (sid) {
        disposeTerminal(sid)
        clearForegroundCursor(sid)
        sessionStore.removeSession(sid)
      }
    } else {
      closeTab(t.id)
    }
  },
  terminalSearch: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:open-search', { detail: { panelId: pid } }))
  },
  copy: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:copy', { detail: { panelId: pid } }))
  },
  toggleLineNumbers: () => {
    // Line numbers / timestamps are global terminal settings, so these toggle
    // them directly rather than dispatching a per-panel event.
    const cur = settingsStore.settings.terminal.showLineNumbers ?? false
    settingsStore.updateTerminal({ showLineNumbers: !cur })
  },
  toggleTimestamps: () => {
    const cur = settingsStore.settings.terminal.showTimestamps ?? false
    settingsStore.updateTerminal({ showTimestamps: !cur })
  },
  zoomFontIn: () => adjustFontSize(1),
  zoomFontOut: () => adjustFontSize(-1),
  paste: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:paste', { detail: { panelId: pid } }))
  },
  resetOutput: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:reset-output', { detail: { panelId: pid } }))
  },
  clearScrollback: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:clear-scrollback', { detail: { panelId: pid } }))
  },
  interrupt: () => {
    const pid = tabStore.getActivePanelId()
    if (pid) window.dispatchEvent(new CustomEvent('terminal:interrupt', { detail: { panelId: pid } }))
  },
  navigatePrev: () => navigatePanel(-1),
  navigateNext: () => navigatePanel(1),
  openSettings: () => openSettings(),
  duplicateSession: () => {
    // Same logic as the tab context menu's "复制会话": delegate to the shared
    // duplicate routine so both entry points behave identically.
    const tab = tabStore.activeTab
    if (!tab) return
    if (tab.type === 'workspace') {
      // A workspace holds several panels; the shortcut duplicates the focused
      // one and keeps the duplicate beside it in the same workspace.
      const pid = tabStore.getActivePanelId()
      const panel = pid ? panelStore.getPanel(pid) : undefined
      if (panel) {
        duplicateSession(
          { type: 'terminal', panelId: pid, title: panel.title },
          { workspaceId: tab.id, targetPanelId: pid },
        )
      }
      return
    }
    duplicateSession(tab)
  },
}

function applyKeybindings() {
  // Digit shortcuts (Ctrl/Cmd+digit → tab, Alt/Option+digit → workspace
  // panel) are fixed platform bindings handled by onPlatformSystemShortcut.
  loadKeybindings(settingsStore.settings.keyboard, actionHandlers)
}

onUnmounted(() => {
  uninstallGlobalListener()
  uninstallFocusRestore?.()
  updateCheck.dispose()
  window.removeEventListener('input:contextmenu', onInputContextMenu)
  document.removeEventListener('wheel', onWheel, { capture: true })
  document.removeEventListener('keydown', onPlatformSystemShortcut, true)
  window.removeEventListener('panel:reconnect', onPanelReconnectEvent)
  // Wails EventsOn teardown (FE-03)
  unsubTrayOpenSettings?.()
  unsubTrayOpenAbout?.()
  unsubTrayOpenNetscan?.()
  unsubTrayOpenPacketcap?.()
  unsubDeepLink?.()
  unsubMcpApproval?.()
  unsubMcpApprovalCancelled?.()
  unsubMcpSessionControl?.()
  unsubMcpSessionCreated?.()
  unsubWinRMVersion()
  unsubMcpSessionStatus?.()
  unsubTerminalCwd?.()
  settingsStore.dispose?.()
  connectionStore.dispose?.()
  syncStore.dispose?.()
  tunnelStore.dispose?.()
  useSkillStore().dispose?.()
  useCommandStore().dispose?.()
  disposeSessionStore?.()
  credStore.dispose()
})

function openSettings(category?: string) {
  // Check if settings tab already exists
  const existingTab = tabStore.tabs.find(t => t.type === 'settings')
  if (existingTab) {
    tabStore.setActiveTab(existingTab.id)
  } else {
    const panel = panelStore.createPanel(null, 'settings')
    panelStore.updateTitle(panel.id, t('settings.title'))
    const tab = tabStore.createTab('settings', t('settings.title'), panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)
  }
  // Jump to the requested category (e.g. ai / identities / proxies)
  if (category) {
    settingsStore.activeCategory = category
  }
}

function openTools() {
  // Check if tools tab already exists
  const existingTab = tabStore.tabs.find(t => t.type === 'tools')
  if (existingTab) {
    tabStore.setActiveTab(existingTab.id)
  } else {
    const panel = panelStore.createPanel(null, 'tools')
    panelStore.updateTitle(panel.id, t('tools.title'))
    const tab = tabStore.createTab('tools', t('tools.title'), panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)
  }
}

function openNetscan() {
  netscanVisible.value = true
}

function openPacketcap() {
  packetcapVisible.value = true
}

function openFirewall() {
  firewallVisible.value = true
}

// Open the shared connection form prefilled with a network-scan result.
// editConfig without an id means "new connection, prefilled" in ConnectionForm;
// the type is mapped from the service port when it is a known one, otherwise
// the form's default type applies and the user picks it themselves.
function onNetscanNewConnection(d: { host: string; port?: number; type?: string }) {
  const cfg: any = { host: d.host, port: d.port ?? 22 }
  if (d.type) cfg.type = d.type
  editConfig.value = cfg as ConnectionConfig
  showConnectionForm.value = true
}

function openLocalServices() {
  localServicesVisible.value = true
}

async function closeTab(tabId: string, opts: { skipConfirm?: boolean } = {}) {
  // Close session before removing panel to clean up Go-side resources
  const tab = tabStore.tabs.find(t => t.id === tabId)
  if (tab?.locked) return
  if (tab && tab.type === 'start') {
    tabStore.closeTab(tabId)
    nextTick(() => {
      if (tabStore.tabs.length === 0) {
        tabStore.createStartTab()
      }
    })
    return
  }
  // Confirm before closing connected sessions to prevent accidental disconnect
  if (tab && tab.type !== 'settings' && tab.type !== 'netscan' && tab.type !== 'note' && !opts.skipConfirm) {
    const panelIds = tab.type === 'workspace' ? tab.panelIds : 'panelId' in tab ? [tab.panelId] : []
    const hasConnected = panelIds.some(pid => {
      const p = panelStore.getPanel(pid)
      if (!p?.sessionId) return false
      return sessionStore.getStatus(p.sessionId) === 'connected'
    })
    if (hasConnected) {
      if (!settingsStore.settings.closeTabPrompt) {
        // skip dialog, proceed to close
      } else {
        const dontShowAgain = ref(false)
        try {
          await ElMessageBox.confirm(
            h('div', { style: 'display:flex;flex-direction:column;gap:0.625rem' }, [
              h('span', t('tab.closeConnectedConfirm')),
              h(ElCheckbox, {
                'onUpdate:modelValue': (v: boolean) => { dontShowAgain.value = v }
              }, () => t('tab.dontShowAgain'))
            ]),
            t('tab.closeConfirmTitle'),
            { confirmButtonText: t('common.close'), cancelButtonText: t('common.cancel'), type: 'warning' }
          )
        } catch {
          return
        }
        if (dontShowAgain.value) {
          settingsStore.settings.closeTabPrompt = false
          settingsStore.save()
        }
      }
    }
  }
  // Re-check after confirmation in case the tab was already closed while the dialog was open.
  const currentTab = tabStore.tabs.find(t => t.id === tabId)
  if (!currentTab || currentTab.locked) return

  // Tear down remote desktop clients and collect backend session IDs BEFORE
  // removing the tab/panel so KeepAlive-cached components dispose cleanly and
  // closing the backend WebSocket proxy can never flash a "connection failed"
  // error overlay while the tab is closing (#1818).
  const sessionIdsToClose: string[] = []
  const collectSession = (pid: string) => {
    const sid = panelStore.getPanel(pid)?.sessionId
    if (sid) sessionIdsToClose.push(sid)
  }

  if (currentTab.type === 'rdp') {
    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId: currentTab.panelId } }))
    collectSession(currentTab.panelId)
  } else if (currentTab.type === 'vnc') {
    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId: currentTab.panelId } }))
    collectSession(currentTab.panelId)
    panelStore.disconnectVNCCache(currentTab.panelId)
    panelStore.removeVNCCache(currentTab.panelId)
  } else if (currentTab.type === 'spice') {
    window.dispatchEvent(new CustomEvent('panel:close', { detail: { panelId: currentTab.panelId } }))
    collectSession(currentTab.panelId)
    panelStore.disconnectSPICECache(currentTab.panelId)
    panelStore.removeSPICECache(currentTab.panelId)
  } else if (currentTab.type === 'container') {
    // KeepAlive may keep the component mounted, so the poll timer + backend
    // connection in containerStore must be closed explicitly.
    containerStore.close(currentTab.id)
  } else if (currentTab.type === 'workspace') {
    for (const pid of currentTab.panelIds) {
      collectSession(pid)
    }
  } else if (
    currentTab.type === 'database' ||
    currentTab.type === 'redis' ||
    currentTab.type === 'mongodb' ||
    currentTab.type === 'elasticsearch' ||
    currentTab.type === 'opensearch' ||
    currentTab.type === 'valkey' ||
    currentTab.type === 'monitor' ||
    currentTab.type === 'terminal' ||
    currentTab.type === 'x11-desktop'
  ) {
    collectSession(currentTab.panelId)
  }

  const panelIds = tabStore.closeTab(tabId)
  // Dispose SSH companion sidebars (sftp/monitor) bound to these panels
  companionStore.disposeForPanels(panelIds).catch(() => {})
  panelIds.forEach(pid => {
    // Drop transfer-event routing and the panel's task list at close time —
    // KeepAlive may keep the tab component cached, so its onUnmounted (if any)
    // can run much later or never.
    const p = panelStore.getPanel(pid)
    if (p?.sessionId) unregisterTransferRoute(p.sessionId)
    panelStore.removeTransferTasks(pid)
  })
  panelIds.forEach(pid => { tabStore.releaseAIPanelLock(pid); panelStore.removePanel(pid) })
  nextTick(() => {
    if (tabStore.tabs.length === 0) {
      tabStore.createStartTab()
    }
  })

  // Close Go-side sessions after the UI tab is gone and clients have torn down,
  // so backend socket/TLS shutdown never stalls or flashes errors on the tab.
  // Release frontend session-scoped resources immediately as well instead of
  // waiting for component unmount ordering.
  for (const sid of sessionIdsToClose) {
    disposeTerminal(sid)
    clearForegroundCursor(sid)
    sessionStore.removeSession(sid)
    CloseSession(sid).catch(() => {})
  }
}

async function disconnectMcpSession(tabId: string) {
  const tab = tabStore.mcpTabs.find(tab => tab.id === tabId)
  if (!tab) return
  const sessionId = panelStore.getPanel(tab.panelId)?.sessionId
  const status = sessionId ? sessionStore.getStatus(sessionId) : 'disconnected'
  if (status === 'connecting') return
  if (status === 'connected') {
    try {
      await ElMessageBox.confirm(t('mcp.sessions.disconnectConfirm'), t('mcp.sessions.disconnect'), {
        confirmButtonText: t('mcp.sessions.disconnect'),
        cancelButtonText: t('common.cancel'),
        type: 'warning',
      })
    } catch {
      return
    }
  }
  if (panelStore.getPanel(tab.panelId)?.sessionId !== sessionId || !tabStore.removeMcpTab(tabId)) return
  await releaseMcpSession(tab.panelId, sessionId)
}

// Shared teardown for a background MCP session: close the backend session and
// release its companion/transfer/panel state. The header status entry is
// dropped explicitly so it cannot linger if no status event follows.
async function releaseMcpSession(panelId: string, sessionId?: string | null) {
  if (sessionId) {
    mcpSessionStore.remove(sessionId)
    await CloseSession(sessionId).catch(() => {})
  }
  await companionStore.disposeForPanel(panelId).catch(() => {})
  if (sessionId) {
    unregisterTransferRoute(sessionId)
    disposeTerminal(sessionId)
    clearForegroundCursor(sessionId)
    sessionStore.removeSession(sessionId)
  }
  panelStore.removeTransferTasks(panelId)
  panelStore.removePanel(panelId)
}

// A background MCP session is invisible once it disconnects: its tab has no
// renderable output and the agent can no longer use it. Reclaim the panel and
// buffered data automatically so the header status list cannot accumulate
// dead entries. This mirrors the manual teardown without the confirm prompt.
async function autoCleanupMcpSession(sessionId: string) {
  const tab = [...tabStore.mcpTabs].find(t => panelStore.getPanel(t.panelId)?.sessionId === sessionId)
  if (!tab) return
  if (panelStore.getPanel(tab.panelId)?.sessionId !== sessionId) return
  if (!tabStore.removeMcpTab(tab.id)) return
  await releaseMcpSession(tab.panelId, sessionId)
}

// Batch close (close left/right/others). Consolidate the "has connected
// sessions" confirmation into a single dialog so users don't get one prompt
// per tab, and honor "don't show again" for the current batch too.
async function closeTabBatch(tabIds: string[]) {
  if (!tabIds.length) return
  const targets = tabIds
    .map(id => tabStore.tabs.find(t => t.id === id))
    .filter((t): t is NonNullable<typeof t> => !!t && !t.locked)
  if (!targets.length) return

  const connectedCount = targets.reduce((n, tab) => {
    if (tab.type === 'settings' || tab.type === 'tools' || tab.type === 'start' || tab.type === 'netscan' || tab.type === 'note') return n
    const panelIds = tab.type === 'workspace' ? tab.panelIds : 'panelId' in tab ? [tab.panelId] : []
    const hit = panelIds.some(pid => {
      const p = panelStore.getPanel(pid)
      if (!p?.sessionId) return false
      return sessionStore.getStatus(p.sessionId) === 'connected'
    })
    return hit ? n + 1 : n
  }, 0)

  if (connectedCount > 0 && settingsStore.settings.closeTabPrompt) {
    const dontShowAgain = ref(false)
    try {
      await ElMessageBox.confirm(
        h('div', { style: 'display:flex;flex-direction:column;gap:0.625rem' }, [
          h('span', t('tab.closeConnectedBatchConfirm', { count: connectedCount })),
          h(ElCheckbox, {
            'onUpdate:modelValue': (v: boolean) => { dontShowAgain.value = v }
          }, () => t('tab.dontShowAgain'))
        ]),
        t('tab.closeConfirmTitle'),
        { confirmButtonText: t('common.close'), cancelButtonText: t('common.cancel'), type: 'warning' }
      )
    } catch {
      return
    }
    if (dontShowAgain.value) {
      settingsStore.settings.closeTabPrompt = false
      settingsStore.save()
    }
  }

  for (const tab of targets) {
    await closeTab(tab.id, { skipConfirm: true })
  }
}

function getPanelConfig(panelId: string): ConnectionConfig | null {
  return panelStore.getPanel(panelId)?.config || null
}

function getPanelSessionId(panelId: string): string | null {
  return panelStore.getPanel(panelId)?.sessionId || null
}

function k8sConnectionForTab(tab: any): ConnectionConfig {
  const conn = connectionStore.connections.find((c: ConnectionConfig) => c.id === tab.connectionId)
  return conn || ({
    id: tab.connectionId,
    name: tab.name,
    type: 'k8s',
    host: '',
    port: 0,
    user: '',
    authType: 'password',
    k8sConfigPath: '',
    k8sConfigInline: '',
    k8sContext: '',
    k8sNamespace: '',
  } as ConnectionConfig)
}

function onSaveOnly(saveOnlyConfig: ConnectionConfig) {
  persistConnection(saveOnlyConfig, !!editConfig.value?.id)
  RecordRecentConnection(saveOnlyConfig.id)
}

// Transient connection ("connect only"): connect a new form config without
// persisting it to the connection list. Reuses onConnect with persist=false.
function onConnectOnly(config: ConnectionConfig) {
  if (uiLayout.narrowLayout) sidebarVisible.value = false
  editConfig.value = null
  onConnect(config, undefined, false, false)
}

// Companion entries that force a spec regardless of config.type (used by the
// sidebar's `kind` routing and the app:connect-sftp / app:connect-monitor
// window events).
function onSidebarConnect(config: ConnectionConfig, kind?: 'file' | 'wsl-file' | 'monitor') {
  // Narrow layout: the sidebar overlays the whole screen — get it out of the
  // way as soon as a connect is triggered so the new tab stays visible.
  if (uiLayout.narrowLayout) sidebarVisible.value = false
  const prev = tabStore.activeTab
  const prevStart = prev?.type === 'start' ? prev : undefined
  if (kind === 'file') return void openFileBrowser(config, prevStart)
  if (kind === 'monitor') return void openMonitorPanel(config, prevStart)
  if (kind === 'wsl-file') return void launchWslFileBrowser(config, { prevStart })
  return onConnect(config)
}

// Sidebar "connect to workspace" entry: same narrow-layout panel close as
// onSidebarConnect before the members start connecting.
function onSidebarConnectToWorkspace(payload: { config: ConnectionConfig; workspaceId: string }) {
  if (uiLayout.narrowLayout) sidebarVisible.value = false
  onConnect(payload.config, undefined, undefined, true, payload.workspaceId)
}

function openFileBrowser(config: ConnectionConfig, prevStart?: any, afterTabId?: string, initialPath?: string) {
  return launchFileBrowser(config, { prevStart, afterTabId, initialPath })
}

function openMonitorPanel(config: ConnectionConfig, prevStart?: any, afterTabId?: string) {
  return launchMonitor(config, { prevStart, afterTabId })
}

// Atomically remove a start tab and place a newly-created tab in its position.
// Returns a cleanup function: call it AFTER creating the tab to reposition it.
function closeStartAndReposition(prevTab: any): (newTabId: string) => void {
  const idx = tabStore.tabs.indexOf(prevTab)
  if (idx >= 0) tabStore.tabs.splice(idx, 1)
  return (newTabId: string) => {
    if (idx < 0) return
    const newIdx = tabStore.tabs.findIndex((t: any) => t.id === newTabId)
    if (newIdx < 0 || newIdx === idx) return
    const [moved] = tabStore.tabs.splice(newIdx, 1)
    tabStore.tabs.splice(Math.min(idx, tabStore.tabs.length), 0, moved)
  }
}

configureLauncher({ ensureCredentials, closeStartAndReposition })

async function onConnect(config: ConnectionConfig, keepOpen?: boolean, wasEdit?: boolean, persist = true, targetWorkspaceId?: string) {
  // Saved workspace connection: open it as a live workspace instead of the
  // per-type launch flow (no spec exists — and must not exist — for this type).
  if (config.type === 'workspace') {
    await openSavedWorkspace(config, { connectMember: workspaceConnectMember })
    return
  }
  const prev = tabStore.activeTab
  const prevStart = (prev?.type === 'start' && !keepOpen) ? prev : undefined
  await launchConnection(config, {
    persist,
    wasEdit,
    prevStart,
    connectTerminal: (c, p) => connectTerminalSession(c, p, prev, targetWorkspaceId),
  })
}

// Generic terminal connect path (ssh/telnet/mosh/local/wsl/tcp/serial).
// Persistence bookkeeping happened in launchConnection. The type-specific
// non-terminal specs live in connectionLauncher.ts.
// Returns the created panel id so workspace orchestration (create/restore)
// can remap layouts; status distinguishes credential-cancel from failure.
// placement (workspace targets only): where the new panel splits in relative
// to targetPanelId — used by the sidebar-connection-onto-workspace-panel drop.
interface WorkspacePlacement {
  targetPanelId: string
  direction: 'horizontal' | 'vertical'
  insertBefore: boolean
}
async function connectTerminalSession(config: ConnectionConfig, persist: boolean, prev: any, targetWorkspaceId?: string, placement?: WorkspacePlacement): Promise<{ status: 'ok' | 'cancelled' | 'failed'; panelId?: string }> {
  // Credential check
  const resolved = await ensureCredentials(config)
  if (!resolved) return { status: 'cancelled' }
  config = resolved

  // Create session BEFORE panel so the terminal has a sessionId when it first
  // fires SessionResize. Otherwise the resize is silently dropped because the
  // terminal calls getSessionId() too early and never retries.
  //
  // Defer the actual Connect until BaseTerminal has mounted, fitAddon has
  // measured the real xterm cols/rows, and we can write that into
  // config.initialCols/Rows — otherwise the SSH/local PTY starts at the
  // default 80x24 and Claude Code draws its first batch of tables at that
  // width, drifting relative to later output that wraps at the real cols.
  let sessionId = ''
  try {
    const info = await CreateSession(config.type, {
      ...config,
      initialCols: 0,
      initialRows: 0,
    })
    sessionId = info.id
  } catch (e) {
    console.error('Failed to create session:', e)
    return { status: 'failed' }
  }

  const panel = panelStore.createPanel(config, config.type)
  const displayTitle = config.name || (config.type === 'local' || config.type === 'wsl'
    ? getShellLabel(config.shellPath)
    : config.type === 'serial'
    ? `${config.serialPort || 'Serial'} (${config.serialBaudRate || 115200})`
    : config.type === 'telnet'
    ? `${config.host}:${config.port}`
    : `${config.user}@${config.host}`)
  panelStore.updateTitle(panel.id, displayTitle)
  panelStore.bindSession(panel.id, sessionId)
  sessionStore.initSession(sessionId)
  const addedToWorkspace = targetWorkspaceId
    ? tabStore.addNewPanelToWorkspace(
        targetWorkspaceId,
        panel.id,
        placement?.targetPanelId,
        placement?.direction ?? 'horizontal',
        placement?.insertBefore ?? false
      )
    : false
  const tab = addedToWorkspace
    ? tabStore.tabs.find(t => t.id === targetWorkspaceId)!
    : prev?.type === 'start'
      ? tabStore.replaceStartTab(prev.id, panel.title, panel.id)
      : tabStore.createTerminalTab(panel.title, panel.id)
  panelStore.movePanelToTab(panel.id, tab.id)
  if (persist) RecordRecentConnection(config.id)
  if (shouldAutoSwitchToFiles({
    enabled: settingsStore.settings.autoSwitchToFilesOnConnect,
    config,
    filesTabVisible: settingsStore.settings.sidebarTabs?.files !== false,
    filesDockLocation: uiLayout.effectiveLocation('files'),
    sidebarVisible: sidebarVisible.value,
    narrowLayout: uiLayout.narrowLayout,
  })) {
    sidebarRef.value?.openView('files')
  }

  // Wait for BaseTerminal to mount + fitAddon.fit() to compute the real
  // xterm cols/rows (which itself waits for document.fonts.ready + 2 rAFs
  // to ensure the actually-loaded font is being measured). Then start the
  // session with those dimensions so the remote PTY matches from byte 0.
  const size = await waitForTerminalSize(sessionId)
  if (size.cols > 0 && size.rows > 0) {
    config.initialCols = size.cols
    config.initialRows = size.rows
  }
  try {
    await SessionStart(sessionId, config)
  } catch (e) {
    console.error('Failed to start session:', e)
    // Session is registered in the backend but never connected — close it
    // so it doesn't leak until app shutdown. UI rollback is the caller's
    // responsibility (this helper is reused across connect / duplicate).
    CloseSession(sessionId).catch(() => {})
  }
  return { status: 'ok', panelId: panel.id }
}

// ── CLI -exitwhendone lifecycle tracking (issue #1831) ──
const exitWhenDoneSessionIds = new Set<string>()
let exitWhenDonePendingCount = 0

function onExitWhenDoneSessionEnded(sessionId: string) {
  if (!exitWhenDoneSessionIds.delete(sessionId)) return
  if (exitWhenDoneSessionIds.size === 0 && exitWhenDonePendingCount === 0) {
    try {
      Events.Emit('app:cli-exit-when-done')
    } catch { /* non-Wails test environment */ }
  }
}

function trackExitWhenDonePanel(panelId: string | undefined) {
  if (!panelId) return
  const sid = panelStore.getPanel(panelId)?.sessionId
  if (sid) exitWhenDoneSessionIds.add(sid)
}

// ── MobaXterm-compatible CLI actions (-newtab / -exec / -bookmark) ──
function findBookmarkConnection(name: string): ConnectionConfig | undefined {
  const trimmed = name.trim()
  if (!trimmed) return undefined
  const lower = trimmed.toLowerCase()
  const conns = connectionStore.connections
  return (
    conns.find(c => !c.groupId && c.name === trimmed) ||
    conns.find(c => c.name === trimmed) ||
    conns.find(c => !c.groupId && c.name.toLowerCase() === lower) ||
    conns.find(c => c.name.toLowerCase() === lower)
  )
}

async function openCLIBookmark(name: string, exitWhenDone: boolean) {
  if (exitWhenDone) exitWhenDonePendingCount++
  try {
    if (connectionStore.connections.length === 0) {
      await connectionStore.load()
    }
    const conn = findBookmarkConnection(name)
    if (!conn) {
      const msg = `Bookmark not found: ${name}`
      console.error(msg)
      ElMessage.error(msg)
      try {
        Events.Emit('app:cli-error', msg)
      } catch { /* non-Wails test environment */ }
      return
    }
    const beforePanelIds = new Set(panelStore.panels.keys())
    await onConnect(conn)
    if (exitWhenDone) {
      for (const [id, panel] of panelStore.panels.entries()) {
        if (!beforePanelIds.has(id) && panel.sessionId) {
          exitWhenDoneSessionIds.add(panel.sessionId)
        }
      }
    }
  } finally {
    if (exitWhenDone) exitWhenDonePendingCount = Math.max(0, exitWhenDonePendingCount - 1)
  }
}

async function openCLISSH(target: unknown, exitWhenDone: boolean) {
  const s = (target ?? {}) as {
    host?: unknown
    port?: unknown
    user?: unknown
    keyPath?: unknown
    remoteCommand?: unknown
    enableX11?: unknown
  }
  const host = typeof s.host === 'string' ? s.host.trim() : ''
  const port = Number(s.port) || 22
  if (!host || !Number.isInteger(port) || port < 1 || port > 65535) return
  const user = typeof s.user === 'string' ? s.user.trim() : ''
  const keyPath = typeof s.keyPath === 'string' ? s.keyPath.trim() : ''
  const remoteCommand = typeof s.remoteCommand === 'string' ? s.remoteCommand.trim() : ''
  const enableX11 = s.enableX11 === true

  const label = user ? `${user}@${host}` : host
  const config: ConnectionConfig = {
    id: `cli-ssh-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: port !== 22 ? `${label}:${port}` : label,
    type: 'ssh',
    host,
    port,
    user,
    authType: keyPath ? 'key' : 'password',
    ...(keyPath ? { keyPath } : {}),
    ...(remoteCommand ? { postLoginScript: remoteCommand } : {}),
    ...(enableX11 ? { enableX11: true } : {}),
  }
  if (exitWhenDone) exitWhenDonePendingCount++
  try {
    const res = await connectTerminalSession(config, false, undefined)
    if (exitWhenDone) {
      if (res.status === 'ok') {
        trackExitWhenDonePanel(res.panelId)
      } else if (res.status === 'cancelled' && exitWhenDoneSessionIds.size === 0 && exitWhenDonePendingCount <= 1) {
        try {
          Events.Emit('app:cli-exit-when-done')
        } catch { /* non-Wails test environment */ }
      }
    }
  } finally {
    if (exitWhenDone) exitWhenDonePendingCount = Math.max(0, exitWhenDonePendingCount - 1)
  }
}

async function openCLILocal(target: unknown, exitWhenDone: boolean) {
  const l = (target ?? {}) as { command?: unknown }
  const command = typeof l.command === 'string' ? l.command.trim() : ''
  if (!command) return
  const label = command.length > 32 ? `${command.slice(0, 32)}…` : command
  const config: ConnectionConfig = {
    id: `cli-local-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: label,
    type: 'local',
    host: '',
    port: 0,
    user: '',
    authType: 'password',
    postLoginScript: command,
  }
  if (exitWhenDone) exitWhenDonePendingCount++
  try {
    const res = await connectTerminalSession(config, false, undefined)
    if (exitWhenDone && res.status === 'ok') {
      trackExitWhenDonePanel(res.panelId)
    }
  } finally {
    if (exitWhenDone) exitWhenDonePendingCount = Math.max(0, exitWhenDonePendingCount - 1)
  }
}

// ── telnet:// console links (EVE-NG / GNS3) ──
// The backend validates the URL and hands over only { host, port, name }
// through the same app:deeplink event used by uniterm:// actions. Links open
// as transient telnet tabs (persist=false keeps them out of the connection
// list and recent history) in arrival order; each step is capped so an
// unreachable device cannot hold back the tabs queued behind it.
let telnetConsoleChain: Promise<unknown> = Promise.resolve()

function enqueueTelnetConsole(target: unknown, exitWhenDone = false) {
  telnetConsoleChain = telnetConsoleChain
    .then(() => Promise.race([
      openTelnetConsole(target, exitWhenDone),
      new Promise(r => setTimeout(r, 3000)),
    ]))
    .catch((e) => console.error('Failed to open telnet link:', e))
}

async function resolveDeepLinkIdentity(ref?: string) {
  const key = (ref || '').trim()
  if (!key) return null
  if (identityStore.identities.length === 0) {
    await identityStore.load()
  }
  const exactId = identityStore.identities.find(i => i.id === key)
  if (exactId) return exactId
  const exactName = identityStore.identities.find(i => i.name === key)
  if (exactName) return exactName
  const lower = key.toLowerCase()
  return identityStore.identities.find(i => i.name.toLowerCase() === lower) || null
}

async function openDeepLinkQuickConnect(c: {
  type?: string; host?: string; port?: number; user?: string; name?: string; identity?: string
}) {
  const host = (c.host || '').trim()
  if (!host) return
  const type = (c.type || 'ssh') as ConnectionConfig['type']
  const port = Number(c.port) || 22
  const identity = await resolveDeepLinkIdentity(c.identity)
  const label = (c.name || '').trim() || (host.includes(':') ? `[${host}]:${port}` : `${host}:${port}`)
  const config: ConnectionConfig = {
    id: `deeplink-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: label,
    type,
    host,
    port,
    user: (c.user || '').trim() || identity?.username || '',
    authType: identity ? 'identity' : 'password',
    ...(identity ? { identityId: identity.id } : {}),
  }
  onConnectOnly(config)
}

async function openDeepLinkNewConnection(c: {
  type?: string; host?: string; port?: number; user?: string; name?: string; identity?: string; group?: string
}) {
  const identity = await resolveDeepLinkIdentity(c.identity)
  let groupId: string | undefined
  if (c.group) {
    if (connectionStore.groups.length === 0) {
      await connectionStore.load()
    }
    const gKey = c.group.trim()
    const matched = connectionStore.groups.find(g => g.id === gKey)
      || connectionStore.groups.find(g => g.name === gKey)
      || connectionStore.groups.find(g => g.name.toLowerCase() === gKey.toLowerCase())
    groupId = matched?.id
  }
  pendingGroupId.value = groupId
  editConfig.value = {
    id: '',
    name: (c.name || '').trim() || (c.host || '').trim(),
    type: (c.type || 'ssh') as ConnectionConfig['type'],
    host: (c.host || '').trim(),
    port: Number(c.port) || 22,
    user: (c.user || '').trim() || identity?.username || '',
    authType: identity ? 'identity' : 'password',
    ...(identity ? { identityId: identity.id } : {}),
    ...(groupId ? { groupId } : {}),
  } as ConnectionConfig
  showConnectionForm.value = true
}

async function openTelnetConsole(target: unknown, exitWhenDone = false) {
  const t = (target ?? {}) as { host?: unknown; port?: unknown; name?: unknown }
  const host = typeof t.host === 'string' ? t.host : ''
  const port = Number(t.port)
  if (!host || !Number.isInteger(port) || port < 1 || port > 65535) return
  const name = typeof t.name === 'string' ? t.name.trim() : ''
  const label = name || (host.includes(':') ? `[${host}]:${port}` : `${host}:${port}`)
  const config: ConnectionConfig = {
    id: `telnet-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: label,
    type: 'telnet',
    host,
    port,
    user: '',
    authType: 'password',
  }
  // No name in the link (EVE-NG): let the console server's OSC title (it
  // sends the node name on connect) retitle the tab, the way terminal
  // emulators do.
  if (!name) followRemoteTitle(config.id)
  if (exitWhenDone) exitWhenDonePendingCount++
  try {
    const res = await connectTerminalSession(config, false, undefined)
    if (exitWhenDone && res.status === 'ok') {
      trackExitWhenDonePanel(res.panelId)
    }
  } finally {
    if (exitWhenDone) exitWhenDonePendingCount = Math.max(0, exitWhenDonePendingCount - 1)
  }
}

// ── Workspace orchestration ──
// One connect Member primitive shared by create-from-selection and open-saved;
// wraps the generic terminal path with workspace targeting.

function workspaceConnectMember(config: ConnectionConfig, workspaceTabId: string, persist: boolean) {
  return connectTerminalSession(config, persist, undefined, workspaceTabId)
}

// Sidebar connection dropped onto the tab bar: open it as a new tab at the
// requested position. Works for every connection type — the connect flow is
// the same as clicking the connection (workspace type opens as a workspace).
// The new tab is created wherever the flow puts it, then moved into place.
async function openConnectionAtIndex(config: ConnectionConfig, index: number) {
  const before = new Set(tabStore.tabs.map(t => t.id))
  await onConnect(config)
  const newTab = tabStore.tabs.find(t => !before.has(t.id))
  if (!newTab) return // nothing opened (credential cancelled / connect failed)
  const fromIdx = tabStore.tabs.findIndex(t => t.id === newTab.id)
  const toIdx = Math.max(0, Math.min(index, tabStore.tabs.length - 1))
  if (fromIdx !== toIdx) tabStore.moveTab(fromIdx, toIdx)
}

// Entry: 「在工作区打开 → 新建工作区」 from the sidebar/start-page context
// menu (targets = the multi-selection or the right-clicked connection).
async function onCreateWorkspaceFromConfigs(configs: ConnectionConfig[]) {
  await createWorkspaceFromSelection('', [], configs, { connectMember: workspaceConnectMember })
}

// Entry: 新建工作区 button (start page) — opens an empty workspace tab the
// user fills by dragging connections / terminal tabs in. Point-and-click
// creation from a selection lives in the「在工作区打开」context menu.
function onNewWorkspace() {
  tabStore.createWorkspaceTab(tabStore.generateWorkspaceName(tabStore.tabs), [], { root: { type: 'leaf', panelId: '' } })
}

// Force-reconnect a database-family panel (database/redis/mongodb/
// elasticsearch) from the tab's right-click 「重连」(Reconnect) menu. These
// sessions are created in connectionLauncher (runSpec), so — unlike terminal/
// desktop panels — no content component owns the lifecycle: close the old
// session, then create a fresh one and rebind the same panel.
async function reconnectDatabasePanel(panel: { id: string; sessionId: string | null; config: ConnectionConfig | null }) {
  const oldId = panel.sessionId
  if (oldId) {
    try { await CloseSession(oldId) } catch (_) {}
  }
  const cfg = panel.config
  if (!cfg) return
  // Standalone NoSQL types carry their session type in config.type; the SQL
  // family stays on the generic 'database' session.
  const sessionType = cfg.type === 'redis' || cfg.type === 'mongodb' || cfg.type === 'elasticsearch' || cfg.type === 'opensearch' || cfg.type === 'valkey'
    ? cfg.type
    : 'database'
  try {
    const info = await CreateSession(sessionType, cfg)
    panelStore.bindSession(panel.id, info.id)
    sessionStore.initSession(info.id)
  } catch (e: any) {
    panelStore.updateStatus(panel.id, 'error')
    msg.error(`${t('db.connectFailed')}: ${e?.message || String(e)}`)
  }
}

// Force-reconnect a monitor panel. The session is created in
// connectionLauncher (runSpec), so it's re-initiated here like the database panels.
async function reconnectMonitorPanel(panel: { id: string; sessionId: string | null; config: ConnectionConfig | null }) {
  const oldId = panel.sessionId
  if (oldId) {
    try { await CloseSession(oldId) } catch (_) {}
  }
  const cfg = panel.config
  if (!cfg) return
  try {
    const info = await CreateSession('monitor', cfg)
    panelStore.bindSession(panel.id, info.id)
    sessionStore.initSession(info.id)
  } catch (e: any) {
    panelStore.updateStatus(panel.id, 'error')
    msg.error(`${t('tab.reconnectFailed')}: ${e?.message || String(e)}`)
  }
}

// Force-reconnect a file-transfer panel (sftp/ftp/smb/webdav/s3). The actual
// close→create→rebind orchestration lives in usePanelReconnect, shared with
// the refresh-triggered auto-reconnect in the file tab content.
async function reconnectSftpPanel(panel: { id: string; sessionId: string | null; config: ConnectionConfig | null }) {
  try {
    const newId = await reconnectFileTransferPanel(panel.id)
    if (!newId) panelStore.updateStatus(panel.id, 'error')
  } catch (e: any) {
    panelStore.updateStatus(panel.id, 'error')
    msg.error(`${t('tab.reconnectFailed')}: ${e?.message || String(e)}`)
  }
}

// Panel kinds whose sessions are created in connectionLauncher's database
// family spec (shared 'database' panel type + own session kind).
const DB_FAMILY_PANEL_TYPES = ['database', 'redis', 'mongodb', 'elasticsearch', 'opensearch', 'valkey']

function onPanelReconnectEvent(e: Event) {
  const panelId = (e as CustomEvent)?.detail?.panelId
  if (!panelId) return
  const panel = panelStore.getPanel(panelId)
  if (!panel) return
  // These session types are created in connectionLauncher (not in a content
  // component), so their right-click 「重连」(Reconnect) is handled here.
  // Terminal and desktop-protocol panels handle the same event themselves.
  if (DB_FAMILY_PANEL_TYPES.includes(panel.type)) reconnectDatabasePanel(panel)
  else if (panel.type === 'monitor') reconnectMonitorPanel(panel)
  else if (panel.type === 'sftp') reconnectSftpPanel(panel)
}

function getShellLabel(path: string): string {
  return getShellLabelBase(path, 'Local')
}

async function createLocalTerminalWithShell(shellPath: string, keepOpen?: boolean) {
  // A `wsl://<distro>` shell opens a dedicated WSL terminal (own session type),
  // everything else stays a normal local terminal.
  const distro = parseWslFromShell(shellPath)
  if (distro) return createWslTerminal(distro, keepOpen)
  await createLocalTerminal(shellPath, keepOpen)
}

const pendingGroupId = ref<string | undefined>(undefined)

function onNewConnectionFromStart(payload?: { host?: string; groupId?: string; type?: string }) {
  pendingGroupId.value = payload?.groupId
  if (payload?.host) {
    const parsed = parseQuickConnect(payload.host)
    editConfig.value = (parsed || { host: payload.host }) as ConnectionConfig
  } else if (payload?.type) {
    editConfig.value = { type: payload.type } as ConnectionConfig
  } else {
    editConfig.value = null
  }
  showConnectionForm.value = true
}

const editConfig = ref<ConnectionConfig | null>(null)

function onEditConnection(config: ConnectionConfig) {
  editConfig.value = config
  showConnectionForm.value = true
}

function onChangeGroupFromStart(config: ConnectionConfig) {
  sidebarPanelsRef.value?.openChangeGroupFor([config.id])
}

function onChangeGroupFromStartIds(ids: string[]) {
  sidebarPanelsRef.value?.openChangeGroupFor(ids)
}

function onChangeGroupParentFromStart(groupId: string) {
  sidebarPanelsRef.value?.openChangeGroupForGroup(groupId)
}

function onTabDragStart(_e: DragEvent, _tabId: string) {
  // Data is set in TabItem
}

async function createLocalTerminal(shellPath?: string, keepOpen?: boolean) {
  const panel = panelStore.createPanel(null, 'local')
  const shellName = getShellLabel(shellPath)
  panelStore.updateTitle(panel.id, shellName)

  try {
    // Use a stable ID based on shell type so repeated local terminals
    // merge into one recent-history entry instead of creating a new one
    // every time.
    const stableId = `local-terminal:${shellName.toLowerCase().replace(/\s+/g, '-')}`
    const config: ConnectionConfig = {
      id: stableId,
      name: shellName,
      type: 'local' as any,
      host: '',
      port: 0,
      user: '',
      authType: 'password' as any,
      shellPath: shellPath || undefined,
      initialCols: 0,
      initialRows: 0,
    }
    panel.config = config
    connectionStore.add(config)
    // Local terminal sessions are temporary — don't record in history
    const info = await CreateSession('local', config)
    panelStore.bindSession(panel.id, info.id)
    sessionStore.initSession(info.id)
    // Create tab AFTER session is bound so BaseTerminal mounts with valid sessionId
    const prev = tabStore.activeTab
    const tab = prev?.type === 'start' && !keepOpen
      ? tabStore.replaceStartTab(prev.id, panel.title, panel.id)
      : tabStore.createTerminalTab(panel.title, panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)

    // Same as onConnect: measure the real xterm size, then start the PTY
    // at those dimensions.
    const size = await waitForTerminalSize(info.id)
    if (size.cols > 0 && size.rows > 0) {
      config.initialCols = size.cols
      config.initialRows = size.rows
    }
    try {
      await SessionStart(info.id, config)
    } catch (e) {
      console.error('Failed to start local session:', e)
      CloseSession(info.id).catch(() => {})
    }
  } catch (e) {
    console.error('Failed to create local terminal:', e)
    panelStore.removePanel(panel.id)
  }
}

// WSL terminal: a dedicated session type (`wsl`) that launches wsl.exe inside
// the distro and supports the file sidebar via its companion WSL file session.
async function createWslTerminal(distro: string, keepOpen?: boolean) {
  const shellPath = 'wsl://' + distro
  const panel = panelStore.createPanel(null, 'wsl')
  const shellName = getShellLabel(shellPath)
  panelStore.updateTitle(panel.id, shellName)

  try {
    const stableId = `wsl-terminal:${distro.toLowerCase().replace(/\s+/g, '-')}`
    const config: ConnectionConfig = {
      id: stableId,
      name: shellName,
      type: 'wsl' as any,
      host: '',
      port: 0,
      user: '',
      authType: 'password' as any,
      shellPath,
      initialCols: 0,
      initialRows: 0,
    }
    panel.config = config
    connectionStore.add(config)
    // WSL terminal sessions are temporary — don't record in history
    const info = await CreateSession('wsl', config)
    panelStore.bindSession(panel.id, info.id)
    sessionStore.initSession(info.id)
    const prev = tabStore.activeTab
    const tab = prev?.type === 'start' && !keepOpen
      ? tabStore.replaceStartTab(prev.id, panel.title, panel.id)
      : tabStore.createTerminalTab(panel.title, panel.id)
    panelStore.movePanelToTab(panel.id, tab.id)

    const size = await waitForTerminalSize(info.id)
    if (size.cols > 0 && size.rows > 0) {
      config.initialCols = size.cols
      config.initialRows = size.rows
    }
    try {
      await SessionStart(info.id, config)
    } catch (e) {
      console.error('Failed to start wsl session:', e)
      CloseSession(info.id).catch(() => {})
    }
  } catch (e) {
    console.error('Failed to create wsl terminal:', e)
    panelStore.removePanel(panel.id)
  }
}

watch(() => activeTab.value, (newTab) => {
  // Auto-focus terminal on tab switch (including new connections)
  if (newTab) {
    const pid = tabStore.getActivePanelId()
    if (pid) nextTick(() => focusPanelTerminal(pid))
  }
})

watch(sidebarVisible, async () => {
  localStateStore.update({ sidebarVisible: sidebarVisible.value })
})

watch(() => settingsStore.settings.keyboard, () => {
  applyKeybindings()
}, { deep: true })

watch(
  () => [localStateStore.state.backgroundEnabled, localStateStore.state.backgroundImage],
  () => loadBackgroundImage()
)
</script>

<style scoped>
.app-container {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  /* The gutters between floating panels show this color — same tier as the
     title bar so the chrome (bar + gutters) reads as one plane */
  background: var(--bg-titlebar);
  position: relative;
}
.main-content {
  display: flex;
  flex: 1;
  overflow: hidden;
  /* VS Code-style floating panels: 4px gutters between and around the
     sidebar / center column / AI sidebar so each reads as its own island.
     Top gutter is tighter so the title bar doesn't drift too far from
     the content. */
  gap: 0.25rem;
  /* Outer frame margin, same width as the inner gutters */
  padding: 0 0.25rem 0.25rem;
  position: relative;
  z-index: 1;
}

.tab-area {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--bg-base);
  border-radius: var(--radius-md);
  border: 1px solid var(--border-subtle);
}

/* Permanently-mounted embedded-browser tabs (see the template comment at the
   browser-tab-slot markup): each slot fills the tab area; v-show hides the
   inactive ones so their iframes are never detached from the DOM. */
.browser-tab-slot {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
/* Multi-panel workspace: the panels carry their own island borders, so the
   enclosing frame would read as a second ring around them. Border goes away;
   the tab-area radius still clips the grid's outer corners. */
.tab-area.frameless {
  /* Remove the border entirely: transparent-color kept a 1px empty ring
     around self-framing views (workspace/sftp/db/container/...) */
  border: none;
  /* Keep the plain content floor here — only the gutter elements themselves
     are tinted chrome (see the per-view gutter rules) */
}

/* Center column between the left sidebar and the AI sidebar: active tab
   content on top, optional docked bottom panel underneath. */
.center-column {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  /* Gutter between the tab area and the docked bottom panel */
  gap: 0.25rem;
}

.group-list {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}
.group-list .group-item {
  padding: 0.625rem 0.875rem;
  border-radius: var(--radius-sm);
  transition: background .15s;
}
.group-list .group-item:hover {
  background: var(--bg-hover);
}

.app-bg {
  position: absolute;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background-color: transparent;
}
.app-bg::after {
  content: '';
  position: absolute;
  inset: 0;
  background: var(--bg-base);
  opacity: var(--bg-mask-opacity, 0.6);
}
.app-container.has-bg .main-content,
.app-container.has-bg .main-content :deep(*:not(:where(.xterm-cursor, [class*="xterm-bg-"], .xterm-selection, .xterm-selection *, .cm-selectionBackground, .cm-selectionLayer .cm-selectionBackground, .simple-progress__bar, .perf-nav-bar-inner, .theme-swatch, .theme-swatch *, .theme-custom-dot, .theme-menu-dot))),
.app-container.has-bg .app-header,
.app-container.has-bg :deep(.app-header *) {
  background-color: transparent !important;
}
/* 排除 xterm 自身着色的单元格与选区层：否则通配透明规则会抹掉 vim 可视模式
   (Ctrl-V/Shift-V)、ls 配色、鼠标选区等由终端渲染的背景色。
   用 :where() 包住，避免 :not 提升特异性把下面对话框/下拉/开关/滑杆
   的不透明例外规则压过去。 */
/* 开背景时 AI 输入(IN)标签底色被抹透明，深色文字会糊在图上；
   改用与输出(OUT)标签一致的白字，保证在背景图上清晰可读 */
.app-container.has-bg .main-content :deep(.in-box .tool-box-label) {
  color: var(--on-accent) !important;
}
/* 标签栏毛玻璃 */
.app-container.has-bg :deep(.app-header) {
  backdrop-filter: blur(0.5rem);
}
/* 对话框、下拉保持不透明背景（覆盖全局 * 透明规则）*/
.app-container.has-bg .main-content :deep(.el-dialog),
.app-container.has-bg .main-content :deep(.el-message-box),
.app-container.has-bg .main-content :deep(.el-select-dropdown),
.app-container.has-bg .main-content :deep(.hash-dropdown),
.app-container.has-bg .main-content :deep(.skill-dropdown) {
  background-color: var(--bg-surface) !important;
}
/* 背景模式下菜单改为毛玻璃半透明（body 下 teleport 的菜单见 style.css） */
.app-container.has-bg .main-content :deep(.conn-context-menu),
.app-container.has-bg .main-content :deep(.menu-submenu) {
  background-color: color-mix(in srgb, var(--bg-surface) 55%, transparent) !important;
  backdrop-filter: blur(0.75rem) saturate(1.15) !important;
  -webkit-backdrop-filter: blur(0.75rem) saturate(1.15) !important;
}
/* CodeMirror 选区：覆盖 has-bg 通配透明，保证 SQL/语法编辑器选中可见 */
.app-container.has-bg .main-content :deep(.cm-selectionBackground),
.app-container.has-bg .main-content :deep(.cm-focused .cm-selectionBackground) {
  background-color: rgba(64, 158, 255, 0.45) !important;
}
/* Teleport 到 body 的菜单不在 .main-content 内：非背景模式保持不透明 */
body > .conn-context-menu {
  background-color: var(--bg-surface) !important;
  opacity: 1 !important;
}
/* 设置左侧选中分类：保留强调色高亮（* 规则会清掉）*/
.app-container.has-bg .main-content :deep(.settings-category.active) {
  background-color: var(--accent-subtle) !important;
}
.app-container.has-bg .main-content :deep(.el-switch__core) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.el-switch.is-checked .el-switch__core) {
  background-color: var(--accent) !important;
}
.app-container.has-bg .main-content :deep(.el-switch__core .el-switch__action) {
  background-color: #ffffff !important;
}
.app-container.has-bg .main-content :deep(.el-slider__runway) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.el-slider__bar) {
  background-color: var(--accent) !important;
}
.app-container.has-bg .main-content :deep(.el-slider__button) {
  background-color: #ffffff !important;
}
/* 进度条/传输面板：背景图下保持可见（通配透明会把进度条轨道和
   传输面板容器一并抹掉，只剩淡灰小字浮在背景上）。填充色(.simple-progress__bar)
   按状态着色，不能一刀切，已在上方 :where 排除列表里整体豁免 */
.app-container.has-bg .main-content :deep(.transfer-panel),
.app-container.has-bg .main-content :deep(.transfer-progress-bar),
.app-container.has-bg .main-content :deep(.simple-progress__track) {
  background-color: var(--bg-elevated) !important;
}
.app-container.has-bg .main-content :deep(.zmodem-transfer-panel) {
  background-color: var(--bg-surface) !important;
}
.app-container.has-bg .main-content :deep(.zmodem-transfer-panel .progress-bar) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.zmodem-transfer-panel .progress-fill) {
  background-color: var(--accent) !important;
}
/* K8s 总览用量条：轨道底色是 color-mix、填充按 ok/warn/danger 着色，
   不能一刀切，逐级恢复 */
.app-container.has-bg .main-content :deep(.ov-meter.m-ok) {
  background-color: color-mix(in srgb, var(--el-color-primary) 16%, var(--bg-elevated)) !important;
}
.app-container.has-bg .main-content :deep(.ov-meter.m-warn) {
  background-color: color-mix(in srgb, var(--warning) 16%, var(--bg-elevated)) !important;
}
.app-container.has-bg .main-content :deep(.ov-meter.m-danger) {
  background-color: color-mix(in srgb, var(--el-color-danger) 16%, var(--bg-elevated)) !important;
}
.app-container.has-bg .main-content :deep(.ov-meter-fill.ok) {
  background-color: var(--el-color-primary) !important;
}
.app-container.has-bg .main-content :deep(.ov-meter-fill.warn) {
  background-color: var(--warning) !important;
}
.app-container.has-bg .main-content :deep(.ov-meter-fill.danger) {
  background-color: var(--el-color-danger) !important;
}
/* 容器镜像页拉取/推送进度条 */
.app-container.has-bg .main-content :deep(.task-bar) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.task-bar-fill) {
  background-color: var(--accent) !important;
}
/* K8s 总览：可点行 hover（纯毛玻璃，不改底色）与 pod 状态点着色 */
.app-container.has-bg .main-content :deep(.ov-clickable:hover) {
  backdrop-filter: blur(0.875rem);
}
.app-container.has-bg .main-content :deep(.state-dot) {
  background-color: var(--text-muted) !important;
}
.app-container.has-bg .main-content :deep(.state-dot[data-state='running']) {
  background-color: var(--el-color-success) !important;
}
.app-container.has-bg .main-content :deep(.state-dot[data-state='pending']) {
  background-color: var(--warning) !important;
}
.app-container.has-bg .main-content :deep(.state-dot[data-state='failed']) {
  background-color: var(--el-color-danger) !important;
}
/* 树形结构选中项（K8s / 容器 / 数据库 / Mongo）：纯毛玻璃高亮，
   否则背景图下看不出选中了哪一项 */
.app-container.has-bg .main-content :deep(.table-item.selected),
.app-container.has-bg .main-content :deep(.db-header.selected) {
  backdrop-filter: blur(0.875rem);
}
/* 监控-性能左侧导航选中项 */
.app-container.has-bg .main-content :deep(.perf-nav-item.active) {
  backdrop-filter: blur(0.875rem);
}
/* 监控-性能：CPU/磁盘等展开行的百分比条与左侧导航迷你条
   （.perf-nav-bar-inner 的颜色是行内样式，已在上方 :where 排除）*/
.app-container.has-bg .main-content :deep(.sub-bar),
.app-container.has-bg .main-content :deep(.perf-nav-bar) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.sub-fill) {
  background: linear-gradient(90deg, var(--accent), var(--accent-glow)) !important;
}
/* 监控边栏：CPU/内存/磁盘百分比条（填充是各资源专属渐变，逐个恢复）*/
.app-container.has-bg .main-content :deep(.mem-bar),
.app-container.has-bg .main-content :deep(.detail-bar) {
  background-color: var(--bg-hover) !important;
}
.app-container.has-bg .main-content :deep(.mem-fill.cpu) {
  background: linear-gradient(90deg, #6366f1, #818cf8) !important;
}
.app-container.has-bg .main-content :deep(.mem-fill.phys) {
  background: linear-gradient(90deg, #3b82f6, #60a5fa) !important;
}
.app-container.has-bg .main-content :deep(.mem-fill.swap) {
  background: linear-gradient(90deg, #14b8a6, #2dd4bf) !important;
}
.app-container.has-bg .main-content :deep(.mem-fill.disk) {
  background: linear-gradient(90deg, #8b5cf6, #a78bfa) !important;
}
.app-container.has-bg .main-content :deep(.detail-fill) {
  background: linear-gradient(90deg, var(--accent), var(--accent-glow)) !important;
}
/* 开背景时，开始页「新建连接」主按钮改用普通按钮样式（透明+blur 与其它按钮一致），
   仅修正文字/边框颜色，避免深色文字糊在图上 */
.app-container.has-bg .main-content :deep(.start-action-btn.primary) {
  border-color: var(--border-subtle) !important;
  color: var(--text-secondary) !important;
}
/* 恢复终端选区高亮（全局透明规则会清掉 xterm 内联选区色）*/
.app-container.has-bg .main-content :deep(.xterm-selection div) {
  background-color: rgba(120, 150, 200, 0.4) !important;
}
/* 终端滚动条（xterm v6 自绘 div）在 style.css 里统一处理：轨道本身已是透明，
   开背景图时无需再开例外。 */
/* el-table（el-scrollbar）横/纵滚动条：滑块是 div，被全局 * 透明规则抹掉了，
   这里恢复半透明滑块，背景图下仍可见。 */
.app-container.has-bg .main-content :deep(.el-scrollbar__thumb) {
  background-color: var(--scrollbar-thumb) !important;
}
/* 表格 body 若走原生滚动条也一并恢复 */
.app-container.has-bg .main-content :deep(.el-table__body-wrapper::-webkit-scrollbar-thumb),
.app-container.has-bg .main-content :deep(.el-scrollbar__wrap::-webkit-scrollbar-thumb) {
  background: var(--scrollbar-thumb) !important;
}
/* 边栏毛玻璃 */
.app-container.has-bg .main-content :deep(.sidebar),
.app-container.has-bg .main-content :deep(.ai-sidebar),
.app-container.has-bg .main-content :deep(.right-panel),
.app-container.has-bg .main-content :deep(.companion-sidebar) {
  backdrop-filter: blur(0.5rem);
}
/* 开始页卡片、按钮毛玻璃 */
.app-container.has-bg .main-content :deep(.start-card),
.app-container.has-bg .main-content :deep(.start-action-btn),
.app-container.has-bg .main-content :deep(.start-action-btn-dropdown-arrow) {
  backdrop-filter: blur(0.5rem);
}
/* 各类输入框毛玻璃 */
.app-container.has-bg .main-content :deep(.el-input__wrapper),
.app-container.has-bg .main-content :deep(.el-textarea__inner),
.app-container.has-bg .main-content :deep(.el-input-number),
.app-container.has-bg .main-content :deep(.el-select__wrapper) {
  backdrop-filter: blur(0.5rem);
}
/* 表格固定列（el-table fixed right/left）：背景图模式下被透明规则抹掉背景，
   固定列会和下方内容重叠 → 用毛玻璃遮住滚动内容（透明底 + blur）。
   旧版用 .el-table__fixed 容器，新版(2.5+)用 sticky 单元格 .el-table-fixed-column--*，两种都覆盖。 */
.app-container.has-bg .main-content :deep(.el-table__fixed-right),
.app-container.has-bg .main-content :deep(.el-table__fixed),
.app-container.has-bg .main-content :deep(.el-table-fixed-column--right),
.app-container.has-bg .main-content :deep(.el-table-fixed-column--left),
.app-container.has-bg .main-content :deep(.k8s-action-cell),
.app-container.has-bg .main-content :deep(.db-action-cell) {
  backdrop-filter: blur(0.875rem);
  pointer-events: auto !important;
  z-index: 3 !important;
}
/* 划出面板（K8sDetailDrawer / MonitorTabContent 等）：背景图模式下同样被透明规则抹掉背景，
   加毛玻璃保证内容在背景图上清晰。 */
.app-container.has-bg .main-content :deep(.detail-drawer) {
  backdrop-filter: blur(0.5rem);
}
/* 拖拽/等待遮罩：全局透明规则会抹掉底色，这里给几处遮罩恢复颜色，
   保证背景图下 SFTP 拖入、终端拖文件、分屏落位提示、loading 蒙层仍清晰可见 */
.app-container.has-bg .main-content :deep(.drop-overlay),
.app-container.has-bg .main-content :deep(.loading-overlay) {
  background-color: var(--scrim) !important;
}
.app-container.has-bg .main-content :deep(.drop-zone-overlay .dz) {
  background-color: var(--accent-subtle) !important;
}
.app-container.has-bg .main-content :deep(.drop-zone-overlay .dz.active) {
  background-color: var(--accent-glow) !important;
}

</style>
