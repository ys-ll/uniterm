<template>
  <div
    class="app-header"
    :class="`platform-${platform}`"
    @dblclick="onDblClick"
    @contextmenu="onHeaderContextMenu"
  >
    <!-- macOS: custom traffic lights (Wails frameless hides the native ones) -->
    <WindowControls
      v-if="showWindowControls && platform === 'darwin'"
      variant="mac"
      :is-maximised="isMaximised"
      @minimise="onMinimise"
      @maximise="onMaximise"
      @close="onClose"
    />

    <!-- Brand mark anchors the tab strip; the panel toggles share the right
         side unless the split layout is picked (sidebar toggle on the left). -->
    <div v-if="showBrandMark" class="brand-mark" role="img" aria-label="uniTerm" title="uniTerm">
      <img src="/favicon.svg" alt="" draggable="false" />
    </div>

    <!-- Split toggle layout: the sidebar toggle sits at the header's left
         edge (the pre-v2 position); the bottom/right toggles stay on the
         right. Selected via the header's right-click menu. -->
    <div v-if="togglesSplit" class="panel-toggles panel-toggles-left">
      <button
        class="header-btn"
        @click="emit('toggle-sidebar')"
        :title="t('sidebar.locSidebar')"
        :aria-label="t('sidebar.locSidebar')"
        :aria-pressed="!!sidebarVisible"
      >
        <PanelToggleIcon side="left" :active="!!sidebarVisible" />
      </button>
    </div>

    <!-- Tabs list -->
    <div class="header-tabs">
      <TabsList
        @close-tab="(id: string) => emit('close-tab', id)"
        @close-tab-batch="(ids: string[]) => emit('close-tab-batch', ids)"
        @tab-dragstart="(e: DragEvent, tabId: string) => emit('tab-dragstart', e, tabId)"
        @new-local-terminal="emit('new-local-terminal')"
      />
    </div>

    <!-- Online MCP sessions only. Disconnected entries are removed at the
         source (see mcpSessionStore), so this list can never pile up. -->
    <button
      v-if="mcpSessions.length"
      class="header-btn mcp-sessions-btn"
      :aria-expanded="mcpSessionsVisible"
      :title="t('mcp.sessions.title')"
      @click.stop="mcpSessionsMenu?.toggle($event.currentTarget as HTMLElement)"
    >
      {{ t('mcp.sessions.title') }} ({{ mcpSessions.length }})
    </button>
    <Menu ref="mcpSessionsMenu" v-model:visible="mcpSessionsVisible" align="end">
      <div class="mcp-status-row" :class="mcpStatusDotClass">
        <span class="mcp-status-dot"></span>
        <span class="mcp-status-text">{{ mcpStatusText }}</span>
        <button
          class="mcp-status-refresh"
          :title="t('mcp.sessions.refresh')"
          @click.stop="loadMcpStatus"
        >
          <RefreshCw :size="12" />
        </button>
      </div>
      <MenuSubmenu
        v-for="session in mcpSessions"
        :key="session.sessionId"
        class="mcp-session-row"
        :class="session.status"
        :label="mcpSessionRowLabel(session)"
        :icon="Plug"
      >
        <MenuItem
          iconic
          :icon="Unplug"
          :class="{ disabled: session.status === 'connecting' }"
          :aria-disabled="session.status === 'connecting'"
          @click="disconnectMcpSession(session.tabId, session.status)"
        >
          {{ t('mcp.sessions.disconnect') }}
        </MenuItem>
      </MenuSubmenu>
    </Menu>

    <div class="panel-toggles">
      <button
        v-if="!togglesSplit"
        class="header-btn"
        @click="emit('toggle-sidebar')"
        :title="t('sidebar.locSidebar')"
        :aria-label="t('sidebar.locSidebar')"
        :aria-pressed="!!sidebarVisible"
      >
        <PanelToggleIcon side="left" :active="!!sidebarVisible" />
      </button>

      <!-- In narrow layout these views merge into the left sidebar. -->
      <button
        v-if="!uiLayout.narrowLayout"
        class="header-btn"
        @click="emit('toggle-bottom-panel')"
        :title="t('sidebar.locBottom')"
        :aria-label="t('sidebar.locBottom')"
        :aria-pressed="bottomPanelShown"
      >
        <PanelToggleIcon side="bottom" :active="bottomPanelShown" />
      </button>

      <!-- Right rail toggle: shows/hides the whole dock (like the left
           sidebar and bottom panel buttons), not a single panel's. -->
      <button
        v-if="!uiLayout.narrowLayout"
        class="header-btn"
        @click="emit('toggle-right-panel')"
        :title="t('sidebar.locRight')"
        :aria-label="t('sidebar.locRight')"
        :aria-pressed="rightPanelShown"
      >
        <PanelToggleIcon side="right" :active="rightPanelShown" />
      </button>
    </div>

    <!-- Header right-click menu: quick access to the Tabs settings; also the
         context menu for the panel toggle buttons and the tab strip's empty
         area. Tab items show their own tab menu instead. -->
    <Menu ref="headerMenuRef" v-model:visible="showHeaderMenu">
      <MenuSubmenu :label="t('settings.panelToggleLayout')" :icon="LayoutPanelLeft">
        <MenuItem
          iconic
          :icon="!togglesSplit ? Check : undefined"
          @click="setToggleLayout('right')"
        >{{ t('sidebar.togglesAllRight') }}</MenuItem>
        <MenuItem
          iconic
          :icon="togglesSplit ? Check : undefined"
          @click="setToggleLayout('split')"
        >{{ t('sidebar.togglesSplit') }}</MenuItem>
      </MenuSubmenu>
      <MenuSubmenu :label="t('settings.tabCloseButton')" :icon="CircleX">
        <MenuItem
          iconic
          :icon="settingsStore.settings.tabCloseButton === 'auto' ? Check : undefined"
          @click="setTabCloseButton('auto')"
        >{{ t('settings.tabCloseButtonAuto') }}</MenuItem>
        <MenuItem
          iconic
          :icon="settingsStore.settings.tabCloseButton === 'left' ? Check : undefined"
          @click="setTabCloseButton('left')"
        >{{ t('settings.tabCloseButtonLeft') }}</MenuItem>
        <MenuItem
          iconic
          :icon="settingsStore.settings.tabCloseButton === 'right' ? Check : undefined"
          @click="setTabCloseButton('right')"
        >{{ t('settings.tabCloseButtonRight') }}</MenuItem>
      </MenuSubmenu>
      <MenuSubmenu :label="t('settings.newTabAction')" :icon="SquarePlus">
        <MenuItem
          iconic
          :icon="settingsStore.settings.newTabAction === 'startPage' ? Check : undefined"
          @click="setNewTabAction('startPage')"
        >{{ t('settings.newTabActionStartPage') }}</MenuItem>
        <MenuItem
          iconic
          :icon="settingsStore.settings.newTabAction === 'localTerminal' ? Check : undefined"
          @click="setNewTabAction('localTerminal')"
        >{{ t('settings.newTabActionLocalTerminal') }}</MenuItem>
      </MenuSubmenu>
      <!-- Shortcut hints are hidden on mobile (no hardware keyboard), same as
           the settings card. -->
      <MenuItem
        v-if="!isMobilePlatform(platform)"
        iconic
        :icon="settingsStore.settings.showTabShortcutHints ? Check : undefined"
        @click="setShowTabShortcutHints(!settingsStore.settings.showTabShortcutHints)"
      >{{ t('settings.showTabShortcutHints') }}</MenuItem>
    </Menu>

    <!-- Settings button opens a dropdown menu with common settings items -->
    <div class="settings-wrap">
      <button ref="settingsBtnRef" class="header-btn" @click.stop="toggleSettingsMenu" :title="t('header.menu')">
        <el-icon><MenuIcon class="header-icon" /></el-icon>
      </button>

      <!-- Settings dropdown (theme / language / ai / identities / proxies / settings / check update) -->
      <Menu ref="settingsMenuRef" align="end" v-model:visible="showSettingsMenu">
        <!-- 主题（上方：主题模式；下方：主题配色） -->
        <MenuSubmenu :label="t('settings.theme')" :icon="Palette">
          <MenuItem
            v-for="opt in themeOptions"
            :key="opt.value"
            iconic
            :icon="opt.icon"
            :class="{ active: settingsStore.settings.theme === opt.value }"
            @click="applyTheme(opt.value)"
          >{{ opt.label }}</MenuItem>
          <MenuDivider />
          <MenuItem
            v-for="preset in THEME_COLOR_PRESETS"
            :key="preset.id"
            :class="{ active: settingsStore.settings.themeColorPreset === preset.id }"
            @click="applyThemeColorPreset(preset.id)"
          >
            <span class="theme-menu-dot" :style="{ background: themeMenuDotColor(preset.id) }"></span>{{ t(preset.labelKey) }}
          </MenuItem>
          <MenuItem
            class="theme-custom-menu-item"
            :class="{ active: settingsStore.settings.themeColorPreset === 'custom' }"
            @click="applyThemeColorPreset('custom')"
          >
            <span class="theme-menu-dot" :style="{ background: settingsStore.settings.themeCustomColor }"></span>{{ t('settings.themeColorCustom') }}
            <input
              class="hue-range hue-range--menu"
              type="range"
              min="0"
              max="359"
              step="1"
              :value="customThemeHue"
              :title="t('settings.themeColorCustom')"
              @click.stop
              @input="onCustomHueInput"
              @change="onCustomHueChange"
            />
          </MenuItem>
        </MenuSubmenu>

        <!-- 终端主题 -->
        <MenuSubmenu :label="t('settings.terminalTheme')" :icon="Terminal" class="terminal-theme-submenu">
          <MenuItem
            iconic
            :icon="Monitor"
            :class="{ active: settingsStore.settings.terminal.theme === FOLLOW_APP_THEME }"
            @click="applyTerminalTheme(FOLLOW_APP_THEME)"
          >{{ t('settings.followAppTheme') }}</MenuItem>
          <MenuDivider />
          <MenuItem
            v-for="entry in darkTerminalThemes"
            :key="entry.value"
            iconic
            :icon="Moon"
            :class="{ active: settingsStore.settings.terminal.theme === entry.value }"
            @click="applyTerminalTheme(entry.value)"
          >{{ entry.label }}</MenuItem>
          <MenuDivider />
          <MenuItem
            v-for="entry in lightTerminalThemes"
            :key="entry.value"
            iconic
            :icon="Sun"
            :class="{ active: settingsStore.settings.terminal.theme === entry.value }"
            @click="applyTerminalTheme(entry.value)"
          >{{ entry.label }}</MenuItem>
          <template v-if="settingsStore.settings.customTerminalThemes.length > 0">
            <MenuDivider />
            <MenuItem
              v-for="custom in settingsStore.settings.customTerminalThemes"
              :key="custom.id"
              iconic
              :icon="Palette"
              :class="{ active: settingsStore.settings.terminal.theme === custom.id }"
              @click="applyTerminalTheme(custom.id)"
            >{{ custom.name }}</MenuItem>
          </template>
        </MenuSubmenu>

        <!-- 语言 -->
        <MenuSubmenu :label="t('settings.language')" :icon="Languages">
          <MenuItem
            iconic
            :icon="Monitor"
            :class="{ active: settingsStore.settings.language === 'system' }"
            @click="applyLanguage('system')"
          >{{ t('settings.langSystem') }}</MenuItem>
          <MenuDivider />
          <MenuItem
            v-for="lang in LANGUAGE_OPTIONS"
            :key="lang.value"
            iconic
            :class="{ active: settingsStore.settings.language === lang.value }"
            @click="applyLanguage(lang.value)"
          ><LanguageGlyph :lang="lang.value" :size="18" />{{ lang.native }}</MenuItem>
        </MenuSubmenu>

        <MenuDivider />

        <!-- 连接：新建连接 + 连接的安全与通道配置（密钥库 / 代理） -->
        <MenuSubmenu :label="t('menu.connectionToolbox')" :icon="Plug">
          <MenuItem iconic :icon="Plus" @click="openNewConnection">{{ t('header.newConnection') }}</MenuItem>
          <MenuItem iconic :icon="KeyRound" @click="openCategory('identities')">{{ t('settings.identities') }}</MenuItem>
          <MenuItem iconic :icon="Route" @click="openCategory('proxies')">{{ t('settings.proxies') }}</MenuItem>
          <MenuItem iconic :icon="Network" @click="openCategory('jump-chains')">{{ t('settings.jumpChains') }}</MenuItem>
        </MenuSubmenu>

        <!-- 网络工具箱子菜单：网络扫描 / 本地服务 / SSH隧道。Server deployments
             hide local services: the servers bind inside the container and
             share its filesystem, so "local" files/fports are not the browser
             user's machine. -->
        <MenuSubmenu :label="t('menu.networkToolbox')" :icon="Network">
          <MenuItem iconic :icon="Radar" @click="openNetscan">{{ t('netscan.title') }}</MenuItem>
          <MenuItem iconic :icon="Activity" @click="emit('open-group-ping'); closeSettingsMenu()">{{ t('groupPing.title') }}</MenuItem>
          <MenuItem v-if="features.enabled('localServices')" iconic :icon="Server" @click="openLocalServices">{{ t('localsrv.title') }}</MenuItem>
          <MenuItem v-if="features.enabled('packetCapture')" iconic :icon="RadioTower" @click="openPacketcap">{{ t('packetcap.title') }}</MenuItem>
          <MenuItem v-if="features.enabled('firewall')" iconic :icon="Shield" @click="openFirewall">{{ t('firewall.title') }}</MenuItem>
          <!-- Tunnels bind their forward ports on the worker host, which a
               browser user cannot reach — desktop-only. -->
          <MenuItem v-if="!webServerMode" iconic :icon="ArrowRightLeft" @click="openCategory('tunnels')">{{ t('settings.tunnels') }}</MenuItem>
        </MenuSubmenu>

        <!-- 开发者工具箱：JSON 格式化 / 哈希与编码 -->
        <MenuItem iconic :icon="Wrench" @click="openTools">{{ t('tools.title') }}</MenuItem>

        <!-- AI 子菜单（与设置页 AI 分组一致） -->
        <MenuSubmenu :label="t('menu.ai')" :icon="Sparkles">
          <MenuItem iconic :icon="Bot" @click="openCategory('ai')">{{ t('settings.ai') }}</MenuItem>
          <MenuItem iconic :icon="WandSparkles" @click="openCategory('skills')">{{ t('settings.skills') }}</MenuItem>
          <MenuItem iconic :icon="SquareSlash" @click="openCategory('commands')">{{ t('settings.commands') }}</MenuItem>
          <!-- MCP features have no mobile backend; the built-in MCP server is
               also hidden in server deployments (binds a worker loopback port). -->
          <MenuItem v-if="!isMobilePlatform(platform.value) && features.enabled('mcpClientProcess')" iconic :icon="Plug" @click="openCategory('mcp-client')">{{ t('settings.mcpClient') }}</MenuItem>
          <MenuItem v-if="!isMobilePlatform(platform.value) && features.enabled('mcpServer')" iconic :icon="ServerCog" @click="openCategory('mcp')">{{ t('settings.mcp') }}</MenuItem>
        </MenuSubmenu>

        <MenuDivider />

        <!-- 导入 / 导出连接 -->
        <MenuItem iconic :icon="FolderInput" @click="openImport">{{ t('importExport.import') }}</MenuItem>
        <MenuItem iconic :icon="FolderOutput" @click="openExport">{{ t('importExport.export') }}</MenuItem>

        <MenuDivider />

        <!-- 设置 / 云同步 / 关于 / 检查更新 -->
        <MenuItem v-if="!webServerMode && !isMobilePlatform(platform)" iconic :icon="LockKeyhole" :shortcut="menuShortcut('lockApp')" @click="closeSettingsMenu(); lockNow()">{{ t('appLock.now') }}</MenuItem>
        <MenuItem iconic :icon="Settings" :shortcut="menuShortcut('openSettings')" @click="openCategory('basic')">{{ t('settings.title') }}</MenuItem>
        <MenuItem iconic :icon="Cloud" @click="openCategory('sync')">{{ t('settings.sync') }}</MenuItem>
        <MenuItem iconic :icon="Info" @click="openCategory('about')">{{ t('settings.about') }}</MenuItem>
        <!-- In-app update download is desktop-only; server deployments update
             by pulling a new image and the backend refuses the call. -->
        <MenuItem v-if="!isMobilePlatform(platform.value) && features.enabled('update')" iconic :icon="RefreshCw" @click="checkUpdate">{{ t('settings.checkUpdate') }}</MenuItem>
      </Menu>

      <ImportDialog v-if="importDialogMounted" v-model:visible="showImportDialog" />
      <ExportDialog v-if="exportDialogMounted" v-model:visible="showExportDialog" />
    </div>

    <!-- Web edition account menu: renders nothing unless /api/web/mode reports
         server mode, so the desktop header is unchanged. -->
    <WebAccountMenu />

    <!-- Windows/Linux: window controls right -->
    <WindowControls
      v-if="showWindowControls && platform !== 'darwin'"
      :is-maximised="isMaximised"
      @minimise="onMinimise"
      @maximise="onMaximise"
      @close="onClose"
    />
    <!-- Server mode: the web account widget takes the window-controls spot
         (those buttons are hidden — there is no OS window to control). -->
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted, h, defineAsyncComponent } from 'vue'
import { Menu as MenuIcon, Check, CircleX, Monitor, Moon, Sun, Palette, Terminal, Languages, LayoutPanelLeft, SquarePlus, Plug, Network, Wrench, Sparkles, FolderInput, FolderOutput, Settings, Cloud, Info, RefreshCw, LockKeyhole, KeyRound, Activity, Route, Radar, Server, RadioTower, Shield, ArrowRightLeft, Bot, WandSparkles, SquareSlash, ServerCog, Plus, Unplug } from '@lucide/vue'
import { lockNow } from '../stores/appLock'
import LanguageGlyph from './icons/LanguageGlyph.vue'
import { ElMessageBox, ElCheckbox } from 'element-plus'
import { useI18n } from '../i18n'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { useMcpSessionStore } from '../stores/mcpSessionStore'
import { useSettingsStore } from '../stores/settingsStore'
import { formatKeyBinding } from '../composables/useKeyboardShortcuts'
import { isWebServerMode } from '../services/webSftpBridge'
import { useFeaturesStore } from '../stores/featuresStore'
import { useLocalStateStore } from '../stores/localStateStore'
import { useUiLayoutStore } from '../stores/uiLayoutStore'
import { useUpdateCheck } from '../composables/useUpdateCheck'
import { LANGUAGE_OPTIONS, TERMINAL_THEMES, FOLLOW_APP_THEME } from '../types/settings'
import type { AppSettings, ShortcutAction, TabCloseButtonPosition, ThemeColorPreset } from '../types/settings'
import { THEME_COLOR_PRESETS, getPresetSwatchColor, colorToHue, hueToColor } from '../utils/themePresets'
import { detectPlatformSync, isMobilePlatform, isPhoneLayout } from '../utils/platform'
import WindowControls from './WindowControls.vue'
import PanelToggleIcon from './icons/PanelToggleIcon.vue'
import TabsList from './TabsList.vue'
import { useLazyMount } from '../composables/useLazyMount'
import { useWindowMaximised } from '../composables/useWindowMaximised'

const ImportDialog = defineAsyncComponent(() => import('./ImportDialog.vue'))
const ExportDialog = defineAsyncComponent(() => import('./ExportDialog.vue'))
import WebAccountMenu from './WebAccountMenu.vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import MenuDivider from './MenuDivider.vue'
import { Screens, System, Window } from '@wailsio/runtime'
import { GetMCPStatus, SaveWindowState } from '../../bindings/github.com/ys-ll/uniterm/app'
import type { MCPStatus } from '../types/mcp'

const { t } = useI18n()
const tabStore = useTabStore()
const panelStore = usePanelStore()
const sessionStore = useSessionStore()
const mcpSessionStore = useMcpSessionStore()
const mcpSessionsMenu = ref<InstanceType<typeof Menu> | null>(null)
const mcpSessionsVisible = ref(false)
const mcpSessions = computed(() => mcpSessionStore.sessions)
// Skip the host when the connection name already carries it, so rows like
// "prod-db · prod-db · ssh" stay compact.
function mcpSessionLabel(session: { name: string; host?: string; type: string }): string {
  const host = session.host && !session.name.toLowerCase().includes(session.host.toLowerCase())
    ? ` · ${session.host}`
    : ''
  return `${session.name}${host}`
}
function mcpSessionStatusText(status: string): string {
  return status === 'connecting' ? t('mcp.sessions.connecting') : t('mcp.sessions.connected')
}
function mcpSessionRowLabel(session: { name: string; host?: string; type: string; status: string }): string {
  return `${mcpSessionLabel(session)} · ${session.type} · ${mcpSessionStatusText(session.status)}`
}
const settingsStore = useSettingsStore()
const localStateStore = useLocalStateStore()

// MCP server status shown at the top of the existing header sessions menu.
const mcpStatus = ref<MCPStatus>({ running: false, port: 0 })
const mcpEnabled = computed(() => !!localStateStore.state.mcp?.enabled)
const mcpBindHost = computed(() =>
  mcpStatus.value.bindHost
  || ((mcpStatus.value.allowRemote ?? localStateStore.state.mcp?.allowRemote ?? false) ? '0.0.0.0' : '127.0.0.1')
)
const mcpStatusDotClass = computed(() => {
  if (mcpStatus.value.running) return 'running'
  return mcpEnabled.value && mcpStatus.value.lastError ? 'error' : ''
})
const mcpStatusText = computed(() => {
  if (mcpStatus.value.running) {
    return t('settings.mcpRunningOn', { host: mcpBindHost.value, port: mcpStatus.value.port })
  }
  if (mcpEnabled.value && mcpStatus.value.lastError) {
    return t('settings.mcpStartFailed', { error: mcpStatus.value.lastError })
  }
  return t('settings.mcpNotRunning')
})

async function loadMcpStatus() {
  try {
    mcpStatus.value = await GetMCPStatus()
  } catch {
    mcpStatus.value = { running: false, port: 0 }
  }
}

let mcpStatusTimer: ReturnType<typeof setInterval> | null = null
watch(mcpSessionsVisible, (visible) => {
  if (mcpStatusTimer) {
    clearInterval(mcpStatusTimer)
    mcpStatusTimer = null
  }
  if (!visible) return
  void loadMcpStatus()
  mcpStatusTimer = setInterval(() => { void loadMcpStatus() }, 5000)
})

// Right-click anywhere on the header opens the quick-settings menu; tab
// items stop propagation to show their own tab menu instead. Device-local
// toggle layout and the Tabs settings share this menu.
const headerMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const showHeaderMenu = ref(false)
function onHeaderContextMenu(e: MouseEvent) {
  e.preventDefault()
  openHeaderMenu(e)
}
function openHeaderMenu(e: MouseEvent) {
  showHeaderMenu.value = false
  headerMenuRef.value?.openAt(e.clientX, e.clientY)
}
// Panel toggle button placement: "right" (default) keeps all toggle buttons
// on the header's right edge, "split" moves the sidebar toggle to the left
// edge (the pre-v2 position). Device-local preference, configured here or in
// Settings → Appearance.
const togglesSplit = computed(() => localStateStore.state.panelToggleLayout === 'split')
function setToggleLayout(v: 'right' | 'split') {
  localStateStore.update({ panelToggleLayout: v })
}
function setTabCloseButton(v: TabCloseButtonPosition) {
  if (settingsStore.settings.tabCloseButton === v) return
  settingsStore.settings.tabCloseButton = v
  settingsStore.save()
}
function setNewTabAction(v: 'startPage' | 'localTerminal') {
  if (settingsStore.settings.newTabAction === v) return
  settingsStore.settings.newTabAction = v
  settingsStore.save()
}
function setShowTabShortcutHints(v: boolean) {
  if (settingsStore.settings.showTabShortcutHints === v) return
  settingsStore.settings.showTabShortcutHints = v
  settingsStore.save()
}
// Window frame is fixed at startup (Wails limitation): the OS title bar only
// appears after a relaunch. Snapshot the choice once the persisted local
// state has loaded (reads before that would only see the default, since
// LocalState loads via async IPC), then stop following the store — so
// toggling it in settings doesn't strip our own window controls
// (close/min/max) before the restart takes effect (issue #935).
const systemTitleBarAtStartup = ref<boolean | null>(null)
watch(
  () => localStateStore.loaded,
  (loaded) => {
    if (loaded && systemTitleBarAtStartup.value === null) {
      systemTitleBarAtStartup.value = localStateStore.state.systemTitleBar
    }
  },
  { immediate: true }
)

// ── Settings dropdown menu ──
const updateCheck = useUpdateCheck()
const showSettingsMenu = ref(false)
const settingsBtnRef = ref<HTMLElement | null>(null)
const settingsMenuRef = ref<InstanceType<typeof Menu> | null>(null)

const themeOptions = computed(() => [
  { value: 'system' as const, label: t('settings.themeSystem'), icon: Monitor },
  { value: 'dark' as const, label: t('settings.themeDark'), icon: Moon },
  { value: 'light' as const, label: t('settings.themeLight'), icon: Sun },
])

// Terminal theme submenu: built-ins split into dark / light sections.
const darkTerminalThemes = TERMINAL_THEMES.filter(t => t.type === 'dark')
const lightTerminalThemes = TERMINAL_THEMES.filter(t => t.type === 'light')

function toggleSettingsMenu() {
  settingsMenuRef.value?.toggle(settingsBtnRef.value!)
}

function closeSettingsMenu() {
  showSettingsMenu.value = false
}

// ── 导入 / 导出（对话框自包含，菜单关闭后由对话框接管） ──
const showImportDialog = ref(false)
const showExportDialog = ref(false)
const importDialogMounted = useLazyMount(showImportDialog)
const exportDialogMounted = useLazyMount(showExportDialog)

function openImport() {
  closeSettingsMenu()
  showImportDialog.value = true
}

function openExport() {
  closeSettingsMenu()
  showExportDialog.value = true
}

// Theme / language / terminal-theme picks stay open on click so the user can
// flip through options and preview live; the menu closes on outside click or
// Escape (standard Menu behavior).

function applyTheme(value: AppSettings['theme']) {
  settingsStore.updateTheme(value)
}

// Theme-color presets in the header menu. Dots preview the palette for the
// current resolved dark/light base, matching the settings-page swatches.
const themeMenuDotMode = computed<'dark' | 'light'>(() =>
  settingsStore.resolvedAppTheme === 'light' ? 'light' : 'dark'
)
function themeMenuDotColor(id: ThemeColorPreset) {
  return id === 'default'
    ? 'linear-gradient(135deg, var(--bg-surface) 0 45%, var(--accent) 45% 100%)'
    : getPresetSwatchColor(id, themeMenuDotMode.value)
}
function applyThemeColorPreset(id: ThemeColorPreset) {
  if (settingsStore.settings.themeColorPreset === id) return
  settingsStore.settings.themeColorPreset = id
  settingsStore.save()
}

// Custom theme color row in the header menu: the inline hue slider previews
// live; change (drag end) persists.
const customThemeHue = computed(() => colorToHue(settingsStore.settings.themeCustomColor))
function onCustomHueInput(e: Event) {
  settingsStore.settings.themeCustomColor = hueToColor(Number((e.target as HTMLInputElement).value))
  settingsStore.settings.themeColorPreset = 'custom'
}
function onCustomHueChange() {
  settingsStore.save()
}

function applyLanguage(value: AppSettings['language']) {
  settingsStore.updateLanguage(value)
}

function applyTerminalTheme(value: string) {
  settingsStore.settings.terminal.theme = value
  settingsStore.save()
}

function openCategory(category?: string) {
  emit('open-settings', category)
  closeSettingsMenu()
}

function openNetscan() {
  emit('open-netscan')
  closeSettingsMenu()
}

function openTools() {
  emit('open-tools')
  closeSettingsMenu()
}

function openPacketcap() {
  emit('open-packetcap')
  closeSettingsMenu()
}

function openFirewall() {
  emit('open-firewall')
  closeSettingsMenu()
}

function openLocalServices() {
  emit('open-local-services')
  closeSettingsMenu()
}

function openNewConnection() {
  emit('open-new-connection')
  closeSettingsMenu()
}

function checkUpdate() {
  updateCheck.checkForUpdate(true)
  closeSettingsMenu()
}

const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent)

// Right-aligned keybinding hint for a menu item, '' when unset. Reactive via
// settingsStore, so hints follow the user's rebinds.
function menuShortcut(action: ShortcutAction): string {
  if (isMobilePlatform(platform.value)) return ''
  const b = settingsStore.settings.keyboard[action]
  if (!b) return ''
  return formatKeyBinding(b, isMac)
}

const hasActiveConnections = computed(() =>
  tabStore.tabs.some(t => {
    if (t.type === 'start' || t.type === 'settings' || t.type === 'tools' || t.type === 'netscan' || t.type === 'note') return false
    const panelIds = t.type === 'workspace' ? t.panelIds : 'panelId' in t ? [t.panelId] : []
    return panelIds.some(pid => {
      const p = panelStore.getPanel(pid)
      if (!p?.sessionId) return false
      return sessionStore.getStatus(p.sessionId) === 'connected'
    })
  })
)

// Bottom panel button active state — the toggle opens the panel even when
// it has no tabs (empty panel offers dockable options). Read straight from
// the layout store (no prop drilling).
const uiLayout = useUiLayoutStore()
const bottomPanelShown = computed(() => uiLayout.bottomPanelVisible)
const rightPanelShown = computed(() => uiLayout.rightPanelVisible)

// Sidebar/right-rail/bottom-panel toggle icons fill the corresponding region when open.
defineProps<{
  sidebarVisible?: boolean
}>()

const emit = defineEmits<{
  'toggle-right-panel': []
  'toggle-bottom-panel': []
  'toggle-sidebar': []
  'open-settings': [category?: string]
  'open-group-ping': []
  'open-netscan': []
  'open-tools': []
  'open-packetcap': []
  'open-firewall': []
  'open-local-services': []
  'open-new-connection': []
  'close-tab': [id: string]
  'close-tab-batch': [ids: string[]]
  'disconnect-mcp-session': [id: string]
  'tab-dragstart': [e: DragEvent, tabId: string]
  'new-local-terminal': []
}>()

function disconnectMcpSession(id: string, status: string) {
  if (status === 'connecting') return
  mcpSessionsVisible.value = false
  emit('disconnect-mcp-session', id)
}

const platform = ref(detectPlatformSync())
const { isMaximised, updateMaximisedState } = useWindowMaximised()

// The app draws its own window controls on every platform — but not when the
// user opted into the OS native title bar at startup, which already provides
// them, and never on mobile (no OS window to minimise/maximise/close). On
// macOS they render as traffic lights on the left (see template). Before the
// snapshot lands, fall back to the live store value (the frameless default).
// In headless server mode the UI runs in a browser tab — there is no OS
// window to minimise/maximise/close, so the buttons are hidden entirely.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })

// Menu entries for policy-gated feature groups: shown only when the backend
// bound the group (desktop binds everything; a default-deny web deployment
// hides them until the operator enables the group in UNITERM_SERVER_POLICY).
const features = useFeaturesStore()

const showWindowControls = computed(
  () =>
    !(systemTitleBarAtStartup.value ?? localStateStore.state.systemTitleBar) &&
    !isMobilePlatform(platform.value) &&
    !webServerMode.value
)

// The OS title bar already carries the app icon. Wait for the persisted frame
// choice so the custom logo cannot flash briefly over a native title bar.
// Phone layouts hide it too: the strip is narrow there and the tabs need the room.
const showBrandMark = computed(() =>
  platform.value !== 'darwin' &&
  localStateStore.loaded &&
  !isPhoneLayout.value &&
  !(systemTitleBarAtStartup.value ?? localStateStore.state.systemTitleBar)
)

function onMinimise() {
  // Minimize-to-tray (issue #1556): hide the window instead of minimising so
  // it leaves the taskbar. Tabs and sessions keep running either way — only
  // the window is hidden; restore via the tray icon (forced on while this
  // setting is enabled).
  if (settingsStore.settings.minimizeToTray) {
    Window.Hide()
    return
  }
  Window.Minimise()
}

async function onMaximise() {
  if (platform.value === 'linux') {
    await linuxMaximise()
  } else {
    Window.ToggleMaximise()
  }
  setTimeout(() => {
    updateMaximisedState()
    saveWindowState()
  }, 100)
}

async function linuxMaximise() {
  const maximised = await Window.IsMaximised()
  if (maximised) {
    // Restore: use native unmaximise, then clear max size constraint
    Window.UnMaximise()
    Window.SetMaxSize(0, 0)
  } else {
    // Before native maximise, set max size to current screen dimensions
    // to prevent GTK from clamping to the wrong monitor's size.
    try {
      const screens = await Screens.GetAll()
      const current = screens.find((s: { isCurrent: boolean }) => s.isCurrent) || screens[0]
      if (current) {
        Window.SetMaxSize(current.Size.Width, current.Size.Height)
      }
    } catch {
      // Fallback: set large max size to disable any constraint
      Window.SetMaxSize(9999, 9999)
    }
    Window.Maximise()
  }
}

let saveTimer: ReturnType<typeof setTimeout> | null = null

async function saveWindowState() {
  try {
    // Do not save geometry when minimised — the position is off-screen
    // and the size is the tiny taskbar thumbnail.
    if (await Window.IsMinimised()) return
    const maxed = await Window.IsMaximised()
    const { x, y } = await Window.Position()
    const { width, height } = await Window.Size()
    SaveWindowState(x, y, width, height, maxed)
  } catch {
    // ignore
  }
}

async function onClose() {
  if (platform.value === 'windows' && settingsStore.settings.closeToTray) {
    await saveWindowState()
    Window.Hide()
    return
  }

  if (hasActiveConnections.value) {
    if (!settingsStore.settings.closeAppPrompt) {
      // skip dialog, proceed to quit
    } else {
      const dontShowAgain = ref(false)

      try {
        await ElMessageBox.confirm(
          h('div', { style: 'display:flex;flex-direction:column;gap:0.625rem' }, [
            h('span', t('app.closeConfirm')),
            h(ElCheckbox, {
              'onUpdate:modelValue': (v: boolean) => { dontShowAgain.value = v }
            }, () => t('app.dontShowAgain'))
          ]),
          t('app.closeTitle'),
          { confirmButtonText: t('common.close'), cancelButtonText: t('common.cancel'), type: 'warning' }
        )
      } catch {
        return // user cancelled
      }
      if (dontShowAgain.value) {
        settingsStore.settings.closeAppPrompt = false
        settingsStore.save()
      }
    }
  }
  await saveWindowState()
  window.dispatchEvent(new Event('uniterm:flush-quit'))
}

function onDblClick(e: MouseEvent) {
  const target = e.target as HTMLElement
  if (target.closest('button, input, textarea, select, a, [role="button"], .tab-item, .tab-more, .window-controls')) return
  onMaximise()
}

function onWindowResize() {
  // Debounce save to avoid frequent writes during drag-resize
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = setTimeout(saveWindowState, 500)
}

onMounted(async () => {
  try {
    const env = await System.Environment()
    const p = env.OS.toLowerCase()
    if (p === 'darwin') platform.value = 'darwin'
    else if (p === 'linux') platform.value = 'linux'
    else if (p === 'android') platform.value = 'android'
    else if (p === 'ios') platform.value = 'ios'
    else platform.value = 'windows'
  } catch {
    platform.value = 'windows'
  }
  window.addEventListener('resize', onWindowResize)
})

onUnmounted(() => {
  window.removeEventListener('resize', onWindowResize)
  if (mcpStatusTimer) clearInterval(mcpStatusTimer)
})
</script>

<style scoped>
.theme-custom-menu-item {
  display: flex;
  align-items: center;
}

.hue-range--menu {
  width: 5rem;
  flex-shrink: 0;
  margin-left: 0.5rem;
}

.theme-menu-dot {
  display: inline-block;
  width: 0.75rem;
  height: 0.75rem;
  margin-right: 0.5rem;
  vertical-align: -0.125rem;
  border: 1px solid var(--border-subtle);
  border-radius: 50%;
  box-sizing: border-box;
}

.app-header {
  display: flex;
  /* Content sits flush to the bottom (tight seam to the panels below) and
     the leftover space goes to the top edge, which needs more air than the
     bottom. 42px = 8px top + 1.75rem row + 6px bottom. */
  align-items: flex-end;
  height: 2.625rem;
  padding: 0 0.5rem 0.375rem;
  gap: 0.125rem;
  background: var(--bg-titlebar);
  flex-shrink: 0;
  position: relative;
  z-index: 10;
  --wails-draggable: drag;
}

.header-tabs {
  display: flex;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  justify-content: flex-start;
  align-items: center;
}

.brand-mark {
  width: 1.5rem;
  height: 1.5rem;
  flex: none;
  overflow: hidden;
  border-radius: 0.375rem;
  position: relative;
  margin-right: 0.25rem;
  /* The header row is bottom-aligned; the 1.5rem logo box is 0.25rem shorter
     than the 1.75rem tabs, so lift it 2px to re-center on the tab row. */
  margin-bottom: 0.125rem;
}

.brand-mark img {
  width: 1.75rem;
  height: 1.75rem;
  max-width: none;
  max-height: none;
  position: absolute;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
  pointer-events: none;
}

.app-header.platform-darwin :deep(.window-controls.mac) {
  margin-right: 0.75rem;
}

.panel-toggles {
  display: flex;
  align-items: center;
  gap: 0.125rem;
  flex-shrink: 0;
  margin-left: 0.375rem;
}

/* Split layout: the left-edge container (sidebar toggle) sits before the
   tab strip, so the margin goes on its right side instead. */
.panel-toggles-left {
  margin-left: 0;
  margin-right: 0.375rem;
}

.header-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 1.75rem;
  padding: 0.3125rem 0.375rem;
  font-family: var(--font-ui);
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--text-secondary);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  transition: all 0.15s ease;
  white-space: nowrap;
  flex-shrink: 0;
  --wails-draggable: no-drag;
}

.header-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

/* Other active header actions use an accent icon; panel toggles indicate
   their state by filling the corresponding region of their icon. */
.header-btn.active {
  background: transparent;
  color: var(--accent);
}

.header-btn.active:hover {
  background: var(--bg-hover);
  color: var(--accent);
}

.header-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.header-btn:disabled:hover {
  background: transparent;
  color: var(--text-secondary);
}

.header-btn .el-icon {
  font-size: 0.875rem;
}

.header-btn :deep(.header-icon) {
  width: 0.875rem;
  height: 0.875rem;
}

.mcp-sessions-btn {
  width: auto;
  padding-inline: 0.5rem;
  white-space: nowrap;
}

.app-header :deep(.window-controls) {
  --wails-draggable: no-drag;
}

/* ── Settings dropdown menu ── */
.settings-wrap {
  position: relative;
  flex-shrink: 0;
  --wails-draggable: no-drag;
}

</style>

<!-- The MCP menu is teleported to <body>, so its status dots cannot be
     reached from the scoped block above. Class names are unique to this menu. -->
<style>
.conn-context-menu .menu-item.mcp-session-row::before {
  content: '';
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink: 0;
}
.conn-context-menu .menu-item.mcp-session-row.connected::before {
  background: var(--success);
}
.conn-context-menu .menu-item.mcp-session-row.connecting::before {
  background: var(--warning);
}
.conn-context-menu .mcp-status-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  border-bottom: 1px solid var(--border);
  font-size: 0.6875rem;
  color: var(--text-muted);
  max-width: 18rem;
}
.conn-context-menu .mcp-status-dot {
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 50%;
  background: var(--text-muted);
  flex-shrink: 0;
}
.conn-context-menu .mcp-status-row.running .mcp-status-dot {
  background: var(--success);
}
.conn-context-menu .mcp-status-row.error .mcp-status-dot {
  background: var(--el-color-danger);
}
.conn-context-menu .mcp-status-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.conn-context-menu .mcp-status-row.error .mcp-status-text {
  color: var(--el-color-danger);
}
.conn-context-menu .mcp-status-refresh {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  padding: 0;
  border: 0;
  border-radius: 0.25rem;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  flex-shrink: 0;
}
.conn-context-menu .mcp-status-refresh:hover {
  background: var(--bg-hover);
  color: var(--text);
}
</style>
