<template>
  <div
    ref="container"
    class="rdp-tab-content"
    tabindex="0"
    :data-remote-keyboard="(keyboardFocused && status === 'connected' && captureKeyboard) || mobileKbOpen ? 'true' : undefined"
    :data-remote-ime="keyboardFocused && status === 'connected' ? 'true' : undefined"
    @keydown="onKeyDown"
    @keyup="onKeyUp"
    @paste="onPaste"
    @focusout="onFocusOut"
    @focusin="onFocusIn"
  >
    <!-- Connecting state -->
    <div v-if="status === 'connecting'" class="rdp-overlay">
      <el-icon class="is-loading" :size="'2rem'"><Loader /></el-icon>
      <p>{{ t('rdp.connecting', { host: config?.host || '...' }) }}</p>
    </div>

    <!-- Error state -->
    <div v-else-if="status === 'error'" class="rdp-overlay">
      <p class="rdp-error-text">{{ t('rdp.error') }}</p>
      <p v-if="errorMessage" class="rdp-error-detail">{{ errorMessage }}</p>
      <p v-if="errorHint" class="rdp-error-hint">{{ t(errorHint) }}</p>
      <el-button type="primary" @click="retryConnection">{{ t('rdp.retry') }}</el-button>
    </div>

    <!-- Disconnected state -->
    <div v-else-if="status === 'disconnected'" class="rdp-overlay">
      <p>{{ t('rdp.disconnected') }}</p>
      <el-button type="primary" @click="retryConnection">{{ t('rdp.reconnect') }}</el-button>
    </div>

    <!-- Connected: the WASM client renders the remote desktop straight into
         this canvas — no native window overlay, no position sync needed. -->
    <div
      ref="viewportEl"
      class="rdp-viewport"
      :class="{ 'is-unscaled': !scaleCanvas }"
      @mouseenter="onViewportMouseEnter"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerCancel"
      @lostpointercapture="onLostPointerCapture"
      @mousedown="onMouseDown"
      @mousemove="onMouseMove"
      @wheel="onWheel"
      @dragstart.prevent
      @contextmenu.prevent
    >
      <canvas
        v-show="status === 'connected'"
        ref="canvasEl"
        class="rdp-area"
        draggable="false"
        :class="{ 'is-adaptive': isAdaptive(), 'is-unscaled': !scaleCanvas }"
        :style="canvasStyle"
      />
    </div>

    <!-- Status bar -->
    <div
      v-show="!isFullscreen"
      class="rdp-statusbar"
      :class="{ 'rdp-statusbar-hidden': status !== 'connected' }"
      :aria-hidden="status !== 'connected'"
    >
      <el-select
        v-model="activeResolution"
        class="rdp-quality-select"
        :disabled="status === 'connecting'"
        :aria-label="t('remoteDesktop.resolution')"
        @change="onResolutionChange"
      >
        <el-option v-for="r in resolutionOptions" :key="r.value" :value="r.value" :label="r.label" />
      </el-select>
      <RemoteDesktopZoomSelect
        v-model="zoom"
        :disabled="status === 'connecting'"
        :allow-fit="activeResolution !== 'adaptive'"
      />
      <el-select
        v-model="activeQuality"
        class="rdp-quality-select"
        :disabled="status === 'connecting'"
        :aria-label="t('conn.rdpQuality')"
        @change="onQualityChange"
      >
        <el-option v-for="q in RDP_QUALITY_OPTIONS" :key="q.value" :value="q.value" :label="t(q.label)" />
      </el-select>
      <span class="rdp-status-spacer" />
      <RemoteDesktopKeysMenu :disabled="status !== 'connected'" @send="onSendKeys" @closed="focusDesktop" />
      <button class="rdp-fullscreen-btn" @click="toggleFullscreen">{{ t('remoteDesktop.fullscreen') }}</button>
    </div>

    <RemoteDesktopToolbar
      v-if="isFullscreen"
      v-model:zoom="zoom"
      :allow-fit="activeResolution !== 'adaptive'"
      selects
      :host="config?.host || ''"
      :port="config?.port || 3389"
      :disabled="status !== 'connected'"
      @restore="toggleFullscreen"
      @focus-desktop="focusDesktop"
      @minimize="onFocusOut"
      @error="onToolbarError"
    >
      <template #displays>
        <el-select
          v-model="activeResolution"
          class="remote-desktop-toolbar-select"
          :teleported="false"
          :fit-input-width="false"
          :disabled="status === 'connecting'"
          :aria-label="t('remoteDesktop.resolution')"
          @change="onResolutionChange"
        >
          <el-option v-for="r in resolutionOptions" :key="r.value" :value="r.value" :label="r.label" />
        </el-select>
      </template>
      <template #keys>
        <RemoteDesktopKeysMenu
          compact
          :disabled="status !== 'connected'"
          :teleported="false"
          @send="onSendKeys"
          @closed="focusDesktop"
        />
      </template>
      <!-- Keep the toolbar order identical to the status bar: resolution, zoom, quality. -->
      <template #after-zoom>
        <el-select
          v-model="activeQuality"
          class="remote-desktop-toolbar-select"
          :teleported="false"
          :fit-input-width="false"
          :disabled="status === 'connecting'"
          :aria-label="t('conn.rdpQuality')"
          @change="onQualityChange"
        >
          <el-option v-for="q in RDP_QUALITY_OPTIONS" :key="q.value" :value="q.value" :label="t(q.label)" />
        </el-select>
      </template>
    </RemoteDesktopToolbar>

    <!-- Android/iOS: soft keyboard trigger + touch gestures (tap = left
         click, long-press = right click). -->
    <RemoteMobileControls
      v-model:open="mobileKbOpen"
      :active="status === 'connected'"
      :target="viewportEl"
      @tap="onMobileTap"
      @right="onMobileRight"
      @move="onMobileMove"
      @drag-start="onMobileDragStart"
      @drag-move="onMobileDragMove"
      @drag-end="onMobileDragEnd"
      @wheel="onMobileWheel"
      @text="onMobileText"
      @special="onMobileSpecial"
    />
    <CredentialPrompt
      :visible="credentials.prompt.visible"
      :title="t('credential.title')"
      :subtitle="[config?.name, config?.host].filter(Boolean).join(' · ')"
      :fields="['user', 'password']"
      :required-fields="['user', 'password']"
      :initial-user="credentials.prompt.user"
      :initial-password="credentials.prompt.password"
      :allow-save="credentials.prompt.allowSave"
      :busy="credentials.prompt.busy"
      @resolve="onCredentialResolve"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, onActivated, onDeactivated, nextTick } from 'vue'
import { Loader } from '@lucide/vue'
import RemoteDesktopToolbar from './RemoteDesktopToolbar.vue'
import RemoteDesktopKeysMenu from './RemoteDesktopKeysMenu.vue'
import RemoteMobileControls from './RemoteMobileControls.vue'
import CredentialPrompt from './CredentialPrompt.vue'
import type { CredentialResult } from './CredentialPrompt.vue'
import { useI18n } from '../i18n'
import type { ConnectionConfig } from '../types/session'
import { CreateSession, CloseSession, FrontendLog, ClipboardGetFiles, ClipboardReadFileChunkByID,
  ClipboardBeginFileTransfer, ClipboardWriteFileChunk, ClipboardFinishFileTransfer,
  ClipboardAbortFileTransfer, SetRDPKeyboardCapture } from '../../bindings/github.com/ys-ll/uniterm/app'
import { backendErrorText, backendErrorTextOf } from '../utils/backendError'
import { Events } from '@wailsio/runtime'
import { usePanelStore } from '../stores/panelStore'
import { writeClipboard, readClipboardText } from '../composables/useClipboardWrite'
import { useConnectionStore } from '../stores/connectionStore'
import { RdpClipboardSync, RdpInputQueue } from '../utils/rdpClipboard'
import { RdpFileTransfer } from '../utils/rdpFileTransfer'
import { adaptiveRdpSize, rdpPointerPosition } from '../utils/rdpGeometry'
import type { RdpDesktopSize } from '../utils/rdpGeometry'
import { normalizeRdpQuality, qualityExtensions } from '../utils/rdpQuality'
import type { RdpQuality } from '../utils/rdpQuality'
import { RDP_RESOLUTION_PRESETS, resolutionSentinels, seedResolutionChoice } from '../utils/rdpResolutions'
import type { RdpResolutionChoice } from '../utils/rdpResolutions'
import { proxyAuthToken, toWebSocketURL } from '../utils/webSocketUrl'
import { rdpErrorHintKey, sanitizeRdpError } from '../utils/rdpErrorHint'
import { observeRdpCanvas, observeRdpEngineLogs } from '../utils/rdpDiagnostics'
import { loadWasm } from '../utils/rdpWasm'
import type { RDPModule } from '../utils/rdpWasm'
import { adaptiveSizeRatio, zoomedCssSize } from '../utils/rdpZoom'
import { lastKnownViewport, rememberViewport, waitForViewport } from '../utils/rdpViewportMemory'
import RemoteDesktopZoomSelect from './RemoteDesktopZoomSelect.vue'
import { useRemoteDesktopPreferences } from '../composables/useRemoteDesktopPreferences'
import { queueRemoteKeyboardChange, isRdpPasteKey, REMOTE_KEY_COMBOS, REMOTE_KEY_SCANCODES as KEY_SCANCODES, RDP_LOCK_KEY_CODES, readLockKeys, lockKeysSignature, trackLockKeys, lastKnownLockKeys } from '../utils/remoteKeyboard'
import type { LockKeyState } from '../utils/remoteKeyboard'
import { detectPlatformSync } from '../utils/platform'
import type { NativeRdpKey } from '../utils/remoteKeyboard'
import { RdpKeyboard } from '../utils/rdpKeyboard'
import type { RdpKeyAction, RdpKeyInput } from '../utils/rdpKeyboard'
import { charToScancode } from '../utils/remoteCharInput'
import { useRdpCredentials } from '../composables/useRdpCredentials'

const { t } = useI18n()
const panelStore = usePanelStore()
const connectionStore = useConnectionStore()

const props = defineProps<{
  panelId: string
  config: ConnectionConfig | null
  sessionId: string | null
}>()

const credentials = useRdpCredentials(() => props.config)
const { effectiveUser, effectivePassword } = credentials

async function onCredentialResolve(result: CredentialResult | null) {
  try { await credentials.resolvePrompt(result) }
  catch (error) { rdpLog(`credentials save failed: ${backendErrorText(error)}`) }
}

const status = ref<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting')
// Graphics/network tier. Seed from the saved connection; the status bar
// selector overrides it for the next (re)connect and persists the choice.
const activeQuality = ref<RdpQuality>(normalizeRdpQuality(props.config?.rdpQuality))
// The tier the running session was actually started with — the select may
// hold a newer value until the reconnect it triggers completes.
const sessionQuality = ref<RdpQuality>(activeQuality.value)
// Resolution mode (adaptive / fullscreen / fixed WxH). Seeded from the saved
// connection; the status bar selector overrides it and persists the choice.
// Component state, not props.config — the panel holds a snapshot taken at
// creation and never sees later edits.
const activeResolution = ref<RdpResolutionChoice>(seedResolutionChoice(props.config))
const sessionResolution = ref<RdpResolutionChoice>(activeResolution.value)
const currentSessionId = ref<string | null>(props.sessionId)
const errorMessage = ref<string>('')
const errorHint = computed(() => rdpErrorHintKey(errorMessage.value))
const container = ref<HTMLDivElement | null>(null)
// Display zoom from the shared desktop preferences: a number scales the
// canvas to that factor (default 100%), 'adaptive' CSS-fits the pane — and
// with adaptive resolution a numeric factor drives the negotiated desktop
// size in place of devicePixelRatio.
const { zoom } = useRemoteDesktopPreferences(() => props.config)
const isFullscreen = ref(false)
const keyboardFocused = ref(false)
let keyboardCaptureId = ''
let keyboardEpoch = 0
const suppressedPasteKeys = new Set<number>()
const rdpKeyboard = new RdpKeyboard({ mac: detectPlatformSync() === 'darwin' })
// Lock-key state last sent to the server ('' = not yet synchronized). Only
// Windows WebView2 reliably reports NumLock via getModifierState; elsewhere
// lock keys keep being forwarded as plain key presses.
const lockKeySync = detectPlatformSync() === 'windows'
let syncedLockKeys = ''
let keyboardHeartbeat: ReturnType<typeof setInterval> | null = null
const viewportEl = ref<HTMLDivElement | null>(null)
const mobileKbOpen = ref(false)
const canvasEl = ref<HTMLCanvasElement | null>(null)
const displayPixelRatio = ref(window.devicePixelRatio || 1)
const framebufferSize = ref<RdpDesktopSize | null>(null)
const viewportSize = ref<RdpDesktopSize>({ width: 0, height: 0 })
const scaleCanvas = computed(() => {
  if (zoom.value === 'stretch') return true
  if (zoom.value !== 'adaptive') return false
  if (!isAdaptive() || !framebufferSize.value) return true
  const target = adaptiveRdpSize(viewportSize.value.width, viewportSize.value.height, adaptiveSizeRatio(zoom.value, displayPixelRatio.value))
  return framebufferSize.value.width !== target.width || framebufferSize.value.height !== target.height
})
const canvasStyle = computed<import('vue').CSSProperties | undefined>(() => {
  const fb = framebufferSize.value
  if (!fb) return undefined
  if (zoom.value === 'stretch') {
    // Ignore the aspect ratio: fill the pane edge to edge.
    return { width: '100%', height: '100%', objectFit: 'fill' }
  }
  if (typeof zoom.value !== 'number') return undefined
  // Physical zoom: 100% renders one framebuffer pixel per device pixel.
  return {
    width: `${zoomedCssSize(fb.width, zoom.value, displayPixelRatio.value)}px`,
    height: `${zoomedCssSize(fb.height, zoom.value, displayPixelRatio.value)}px`,
  }
})

const CONNECT_TIMEOUT = 30_000

const RDP_QUALITY_OPTIONS: { value: RdpQuality; label: string }[] = [
  { value: 'high', label: 'conn.rdpQualityHigh' },
  { value: 'balanced', label: 'conn.rdpQualityBalanced' },
  { value: 'low', label: 'conn.rdpQualityLow' },
]

const resolutionOptions = computed(() => [
  { value: 'adaptive' as const, label: t('remoteDesktop.resAdaptive') },
  { value: 'fullscreen' as const, label: t('remoteDesktop.fullscreen') },
  // Status-bar selects are narrow: drop the "(XGA)"-style suffix so the
  // closed select still shows the full resolution.
  ...RDP_RESOLUTION_PRESETS.map(r => ({ value: `${r.w}x${r.h}` as RdpResolutionChoice, label: r.label.replace(/\s*\(.*\)$/, '') })),
])

// Switching the tier needs a new session (connection_type and performance
// flags are negotiated at connect time). Persist the choice on the
// connection like the other status bar preferences. sessionQuality is the
// comparison baseline: v-model has already written the select's value into
// activeQuality by the time @change fires.
function onQualityChange(quality: RdpQuality) {
  if (quality === sessionQuality.value) return
  if (props.config?.id) void connectionStore.update(props.config.id, { rdpQuality: quality })
  if (status.value !== 'connecting') void reconnect()
}

// Same contract as the quality tier: new framebuffer geometry is negotiated
// at connect, so the switch persists and reconnects. Custom sizes stay in
// the connection form; the bar offers adaptive/fullscreen + presets.
function onResolutionChange(choice: RdpResolutionChoice) {
  if (choice === sessionResolution.value) return
  if (props.config?.id) {
    void connectionStore.update(props.config.id, resolutionSentinels(choice))
  }
  if (status.value !== 'connecting') void reconnect()
}

// Zoom applies live (CSS + Display Control resize for adaptive), no
// reconnect. The shared preferences hook persists the choice.


// Frontend log channel → app log file (~/.uniterm/uniterm.log), alongside the
// Go proxy's [IronRDPProxy] lines.
function rdpLog(message: string, generation = clientGeneration, sessionID = currentSessionId.value) {
  const detail = `session=${sessionID || '(pending)'} gen=${generation} ${message}`
  try { void FrontendLog('rdp', detail).catch(() => {}) } catch (_) { console.error(detail) }
}

// IronError objects from the WASM bridge carry no JS message — pull the
// kind / rdcleanpath details / backtrace accessors instead.
function describeError(e: any): string {
  if (e && typeof e?.backtrace === 'function') {
    const parts: string[] = []
    try { parts.push(`kind=${e.kind()}`) } catch (_) {}
    try {
      const d = e.rdcleanpathDetails?.()
      if (d) parts.push(`rdcleanpath(http=${d.httpStatusCode}, wsa=${d.wsaErrorCode}, tls=${d.tlsAlertCode})`)
    } catch (_) {}
    try { const bt = e.backtrace(); if (bt) parts.push(bt) } catch (_) {}
    return parts.join(' | ')
  }
  return String(e?.message ?? e ?? '')
}

// Set once this tab has connected; input handlers use it synchronously.
let wasmModule: RDPModule | null = null

// ── Session state ──

type RdpSecurityMode = NonNullable<ConnectionConfig['rdpSecurityMode']>

// The explicit mode field wins; connections saved before it existed map the
// legacy NLA boolean (false = TLS only, per the old retry-free behavior).
function resolveSecurityMode(config: ConnectionConfig | null): RdpSecurityMode {
  return config?.rdpSecurityMode ?? (config?.rdpEnableNLA === false ? 'tls' : 'nla-prefer')
}

let session: any = null
let canvasDiagnostics: ReturnType<typeof observeRdpCanvas> | null = null
let engineLogDiagnostics: ReturnType<typeof observeRdpEngineLogs> | null = null
let connectTimer: ReturnType<typeof setTimeout> | null = null
let started = false
let disposed = false
let clientGeneration = 0
let activeSecurityMode = resolveSecurityMode(props.config)
let securityFallbackAttempted = false
let pendingSecurityFallback = false
let clipboardSync: RdpClipboardSync | null = null
let fileTransfer: RdpFileTransfer | null = null
let clipboardAck: { resolve: () => void; reject: (error: Error) => void } | null = null
const inputQueue = new RdpInputQueue(error => rdpLog(`input/clipboard failed: ${describeError(error)}`))

function clearConnectTimer() {
  if (connectTimer !== null) {
    clearTimeout(connectTimer)
    connectTimer = null
  }
}

// Desktop size from the active resolution choice (fullscreen follows the
// primary monitor, adaptive follows the viewport, fixed is explicit),
// clamped to the u16 the protocol carries.
function resolveDesktopSize(): { width: number; height: number } {
  const choice = activeResolution.value
  let width = 1280
  let height = 720
  if (choice === 'fullscreen') {
    width = window.screen?.width || 1280
    height = window.screen?.height || 720
  } else if (choice === 'adaptive') {
    const size = adaptiveDesktopSize()
    if (size) return size
  } else {
    const { rdpFixedWidth: w, rdpFixedHeight: h } = resolutionSentinels(choice)
    width = w
    height = h
  }
  // Guard against a NaN leaking into the GCC desktop size: the server
  // answers the whole handshake with a disconnect.
  if (!Number.isFinite(width)) width = 1280
  if (!Number.isFinite(height)) height = 720
  return {
    width: Math.max(640, Math.min(0xffff, Math.round(width))),
    height: Math.max(480, Math.min(0xffff, Math.round(height))),
  }
}

// "DOMAIN\user" falls back to domain like mstsc accepts; rdpDomain wins.
function splitDomainUser(username: string, cfg: ConnectionConfig): { username: string; domain: string } {
  let domain = cfg.rdpDomain || ''
  const idx = username.indexOf('\\')
  if (idx > 0 && !domain) {
    domain = username.slice(0, idx)
    username = username.slice(idx + 1)
  }
  return { username, domain }
}

interface RdpRedirectOverride {
  hop?: number
  target?: string
  hasUsername?: boolean
  username?: string
  hasDomain?: boolean
  domain?: string
  hasPassword?: boolean
  password?: string
}

async function startClient(proxyUrl: string, desktopSizeOverride?: RdpDesktopSize, redirectOverride?: RdpRedirectOverride) {
  if (disposed || started || !props.config || !canvasEl.value) return
  if (clientGeneration === 0) activeSecurityMode = resolveSecurityMode(props.config)
  started = true
  const generation = ++clientGeneration
  const sessionID = currentSessionId.value
  const startedAt = performance.now()
  const clientLog = (message: string) => rdpLog(`elapsed=${Math.round(performance.now() - startedAt)}ms ${message}`, generation, sessionID || currentSessionId.value)
  engineLogDiagnostics?.dispose()
  engineLogDiagnostics = observeRdpEngineLogs(clientLog)
  let stage = 'credentials'
  status.value = 'connecting'
  errorMessage.value = ''
  framebufferSize.value = null

  clearConnectTimer()
  try {
    if (!redirectOverride) {
      const ready = await credentials.ensure(activeSecurityMode)
      if (disposed || generation !== clientGeneration) return
      if (!ready) {
        clientLog('credentials canceled')
        status.value = 'disconnected'
        teardownClient('credentials canceled')
        if (currentSessionId.value) {
          try { await CloseSession(currentSessionId.value) } catch (_) {}
        }
        return
      }
    }
    // Time spent entering credentials is not part of the network deadline.
    stage = 'wasm load'
    connectTimer = setTimeout(() => {
      if (disposed) return
      if (status.value === 'connecting') {
        clientLog(`connect timeout: stage=${stage}`)
        errorMessage.value = t('rdp.timeout')
        status.value = 'error'
        teardownClient('connect timeout')
      }
    }, CONNECT_TIMEOUT)
    clientLog(`environment: app=${import.meta.env.VITE_VERSION} userAgent=${navigator.userAgent} dpr=${displayPixelRatio.value} screen=${window.screen.width}x${window.screen.height} viewport=${Math.round(viewportSize.value.width)}x${Math.round(viewportSize.value.height)} page=${document.visibilityState}`)
    const mod = await loadWasm()
    wasmModule = mod
    if (disposed || generation !== clientGeneration) return
    clientLog('wasm ready')
    const baseCreds = splitDomainUser(effectiveUser.value, props.config)
    const username = redirectOverride?.hasUsername ? (redirectOverride.username || '') : baseCreds.username
    const domain = redirectOverride?.hasDomain ? (redirectOverride.domain || '') : baseCreds.domain
    const password = redirectOverride?.hasPassword ? (redirectOverride.password || '') : effectivePassword.value
    if (redirectOverride) {
      clientLog(`following server redirection: hop=${redirectOverride.hop ?? 1} target=${redirectOverride.target || '(same)'} userOverridden=${!!redirectOverride.hasUsername} domainOverridden=${!!redirectOverride.hasDomain} passwordOverridden=${!!redirectOverride.hasPassword}`)
    }
    const userForm = effectiveUser.value.includes('\\') ? 'domain-qualified' : effectiveUser.value.includes('@') ? 'upn' : 'bare'
    const domainSource = props.config.rdpDomain ? 'explicit' : domain ? 'username-prefix' : 'empty'
    clientLog(`authentication config: securityMode=${activeSecurityMode} authType=${props.config.authType} credentialSource=${credentials.credentialSource.value} userForm=${userForm} userPresent=${!!username} domainSource=${domainSource} domainPresent=${!!domain} passwordPresent=${!!password} adminSession=${!!props.config.rdpAdminSession}`)
    if (!desktopSizeOverride && isAdaptive() && !adaptiveDesktopSize()) {
      // Hidden tab started before any visible one measured the pane.
      await waitForViewport(500)
      if (disposed || generation !== clientGeneration) return
    }
    const size = desktopSizeOverride ?? resolveDesktopSize()
    lastResizeRequest = desktopSizeOverride ?? null
    lastScaleRequest = null
    scaleSyncAttempts = 0
    displayControlUsable = null
    clearScaleSync()
    rdpLog(`client start: tier=${activeQuality.value} res=${activeResolution.value} zoom=${zoom.value} size=${size.width}x${size.height} dpi=${localScalePercent()}% credssp=${activeSecurityMode !== 'tls' && activeSecurityMode !== 'unencrypted'} securityMode=${activeSecurityMode} gen=${generation}`)

    // proxyUrl: ws://127.0.0.1:<port>/<token> on desktop, or the same-origin
    // path /api/web/session-proxy/<token> in server mode — the token doubles
    // as the gateway auth token the RDCleanPath handshake must echo.
    const wsUrl = toWebSocketURL(proxyUrl)
    const authToken = proxyAuthToken(proxyUrl)

    const builder = new mod.SessionBuilder()
      .username(username)
      .password(password)
      .destination(props.config.host)
      .proxyAddress(wsUrl)
      .authToken(authToken)
      .desktopSize(new mod.DesktopSize(size.width, size.height))
      .renderCanvas(canvasEl.value)
    if (domain) builder.serverDomain(domain)
    builder.extension(new mod.Extension('enable_credssp', activeSecurityMode === 'nla-prefer' || activeSecurityMode === 'nla'))
    // Standard RDP Security (legacy RC4 or no encryption, level dictated by
    // the server's SC_SECURITY block) for legacy servers that reject TLS and
    // NLA outright. The engine disables TLS/CredSSP when this is set, so it
    // wins over the credssp extension above.
    builder.extension(new mod.Extension('enable_standard_rdp_security', activeSecurityMode === 'unencrypted'))
    // Auto-logon with the saved credentials (mstsc saved-creds equivalent) —
    // requires the autologon extension patch in the WASM build.
    builder.extension(new mod.Extension('autologon', !!password))
    // Low-bandwidth tiers negotiate a smaller connection_type and strip
    // server-side graphics features (wallpaper, theming, animations). The
    // selected tier is always sent, including the default `balanced`: the
    // engine's built-in values are LAN/high, so omitting it would silently
    // keep the server defaults instead of the tier shown in the UI.
    for (const ext of qualityExtensions(activeQuality.value)) {
      builder.extension(new mod.Extension(ext.name, ext.value))
    }
    sessionQuality.value = activeQuality.value
    sessionResolution.value = activeResolution.value
    // The Display Control channel carries adaptive resizes and the desktop
    // scale (DPI) sync for every resolution mode; servers without it just
    // drop the scale-only updates (bounded retries below), and the adaptive
    // fallback keeps its own probe.
    builder.extension(new mod.Extension('display_control', true))
    builder.setCursorStyleCallback(onCursorStyle)
    builder.setCursorStyleCallbackContext(null)
    builder.remoteClipboardChangedCallback((data: any) => {
      if (generation === clientGeneration) onRemoteClipboard(data)
      else data?.free?.()
    })
    builder.forceClipboardUpdateCallback(() => {
      if (generation !== clientGeneration) return
      clipboardSync?.requestFormatList().catch(error => rdpLog(`clipboard initialization failed: ${describeError(error)}`))
    })
    builder.extension(new mod.Extension('format_list_response_callback', (ok: boolean) => {
      if (generation !== clientGeneration) return
      if (ok) clipboardAck?.resolve()
      else clipboardAck?.reject(new Error('Remote rejected clipboard formats'))
    }))
    builder.extension(new mod.Extension('file_contents_request_callback', (request: any) => {
      if (generation === clientGeneration) fileTransfer?.onRequest(request)
    }))
    builder.extension(new mod.Extension('file_contents_response_callback', (response: any) => {
      if (generation === clientGeneration) fileTransfer?.onResponse(response)
    }))
    builder.extension(new mod.Extension('lock_callback', (id: number) => {
      if (generation === clientGeneration) fileTransfer?.lock(id)
    }))
    builder.extension(new mod.Extension('unlock_callback', (id: number) => {
      if (generation === clientGeneration) fileTransfer?.unlock(id)
    }))
    builder.extension(new mod.Extension('locks_expired_callback', (ids: number[]) => {
      if (generation === clientGeneration) ids.forEach(id => fileTransfer?.unlock(id))
    }))
    builder.extension(new mod.Extension('files_available_callback', (files: any[], clipDataId?: number) => {
      if (generation !== clientGeneration) return
      const transfer = fileTransfer
      if (!transfer) return
      transfer.cancelDownload()
      clipboardSync?.receiveFiles(() => transfer.download(files, clipDataId))
        .catch(error => rdpLog(`remote file copy failed: ${describeError(error)}`))
    }))

    stage = 'protocol connect'
    clientLog('protocol connect started')
    const connectedSession = await builder.connect()
    clientLog(`protocol connect completed: current=${!disposed && generation === clientGeneration}`)
    if (disposed || generation !== clientGeneration) {
      connectedSession.shutdown()
      connectedSession.free?.()
      return
    }
    stage = 'session initialization'
    session = connectedSession
    syncedLockKeys = ''
    try {
      const desktop = connectedSession.desktopSize()
      try { clientLog(`negotiated desktop: ${desktop.width}x${desktop.height}`) }
      finally { desktop.free?.() }
    } catch (error) { clientLog(`desktop size unavailable: ${describeError(error)}`) }
    clipboardSync = new RdpClipboardSync({
      read: async () => {
        // CF_HDROP takes precedence: Explorer may also expose a text path.
        const files = await ClipboardGetFiles()
        if (files.length) return { kind: 'files', files }
        const text = await readClipboardText()
        return text ? { kind: 'text', text } : null
      },
      publish: content => advertiseClipboard(connectedSession, async () => {
        if (content.kind === 'files') {
          fileTransfer?.setLocalFiles(content.files)
          await connectedSession.invokeExtension(new mod.Extension('initiate_file_copy', content.files))
        } else {
          fileTransfer?.setLocalFiles([])
          const data = new mod.ClipboardData()
          try {
            data.addText('text/plain', content.text)
            await connectedSession.onClipboardPaste(data)
          } finally { data.free() }
        }
      }),
      writeText: writeClipboard,
    })
    fileTransfer = new RdpFileTransfer({
      invoke: (name, value) => connectedSession.invokeExtension(new mod.Extension(name, value)),
      readChunk: ClipboardReadFileChunkByID,
      getFiles: ClipboardGetFiles,
      begin: ClipboardBeginFileTransfer,
      writeChunk: ClipboardWriteFileChunk,
      finish: ClipboardFinishFileTransfer,
      abort: ClipboardAbortFileTransfer,
      log: rdpLog,
    })
    status.value = 'connected'
    clearConnectTimer()
    startClipboardPoll()
    container.value?.focus()

    // run() resolves when the session terminates (cleanly or not).
    canvasDiagnostics = observeRdpCanvas(canvasEl.value!, clientLog)
    stage = 'session run'
    clientLog('session run started')
    connectedSession.run().then(
      (term: any) => {
        let reason = ''
        try {
          if (typeof term?.reason === 'function') {
            const r = term.reason()
            reason = typeof r === 'string' ? r : JSON.stringify(r)
          }
        } catch (error) { reason = `reason unavailable: ${describeError(error)}` }
        finally { term?.free?.() }
        // The proxy may have already triggered teardown. Retain the original
        // engine result even when it can no longer update this tab's state.
        clientLog(`session run ended: current=${session === connectedSession} reason=${reason || '(empty)'}`)
        if (disposed || session !== connectedSession) return
        runEnded(reason)
      },
      (e: any) => {
        clientLog(`session run rejected: current=${!disposed && session === connectedSession} ${describeError(e)}`)
        if (disposed || session !== connectedSession) return
        runEnded(describeError(e), true)
      },
    ).finally(() => connectedSession.free?.())
    nextTick(() => {
      if (!disposed && generation === clientGeneration) {
        canvasDiagnostics?.snapshot('connected layout')
        onContainerResize()
      }
    })
  } catch (e: any) {
    if (disposed || generation !== clientGeneration) return
    clearConnectTimer()
    const detail = sanitizeRdpError(describeError(e))
    clientLog(`connect failed: stage=${stage} ${detail}`)
    if (/STATUS_LOGON_FAILURE|STATUS_WRONG_PASSWORD|0xc000006d|0xc000006a/i.test(detail)) credentials.authenticationFailed()
    if (retryWithSecurityFallback(detail)) return
    errorMessage.value = detail
    status.value = 'error'
    teardownClient('connect failed')
  }
}

function runEnded(reason: string, isError = false) {
  if (disposed) return
  const safeReason = sanitizeRdpError(reason)
  if (retryWithSecurityFallback(safeReason)) return
  onFocusOut()
  stopClipboardPoll()
  clearResizeProbe()
  pressedMouseButtons.clear()
  if (isError) rdpLog(`session failed: ${safeReason || '(unknown)'}`)
  if (status.value === 'connecting') {
    // Never reached an active session.
    errorMessage.value = safeReason || t('rdp.error')
    status.value = 'error'
    teardownClient('session ended before connected')
    return
  }
  if (isError && safeReason) errorMessage.value = safeReason
  status.value = isError ? 'error' : 'disconnected'
  teardownClient(isError ? 'session run error' : 'session run ended')
}

function teardownClient(reason: string) {
  credentials.cancel()
  if (started || session) rdpLog(`client teardown: reason=${reason} status=${status.value}`)
  canvasDiagnostics?.dispose()
  canvasDiagnostics = null
  engineLogDiagnostics?.dispose()
  engineLogDiagnostics = null
  onFocusOut()
  resetKeyboardState()
  ++clientGeneration
  clearConnectTimer()
  stopClipboardPoll()
  clearResizeProbe()
  clearScaleSync()
  pressedMouseButtons.clear()
  if (session) {
    try { session.shutdown() } catch (error) { rdpLog(`session shutdown failed: ${describeError(error)}`) }
    session = null
  }
  started = false
}

async function connect() {
  if (disposed || !props.config) return
  status.value = 'connecting'
  errorMessage.value = ''
  try {
    const info = await CreateSession('rdp', {
      ...props.config,
      rdpSecurityMode: activeSecurityMode,
      rdpEnableNLA: activeSecurityMode !== 'tls',
    })
    if (disposed) {
      try { await CloseSession(info.id) } catch (_) {}
      return
    }
    currentSessionId.value = info.id
    panelStore.bindSession(props.panelId, info.id)
    if (info.proxyAddr) {
      panelStore.setProxyAddr(props.panelId, info.proxyAddr)
      await nextTick()
      if (disposed) return
      await startClient(info.proxyAddr)
    } else {
      errorMessage.value = 'missing proxy address'
      status.value = 'error'
    }
  } catch (e) {
    if (disposed) return
    rdpLog(`session create error: ${backendErrorText(e)}`)
    errorMessage.value = backendErrorText(e)
    status.value = 'error'
    clearConnectTimer()
  }
}

async function reconnect() {
  if (disposed || reconnecting) return
  reconnecting = true
  try {
    clearConnectTimer()
    teardownClient('reconnect')
    if (currentSessionId.value) {
      try { await CloseSession(currentSessionId.value) } catch (_) {}
      currentSessionId.value = null
    }
    if (disposed) return
    await connect()
  } finally {
    reconnecting = false
    if (!disposed && pendingSecurityFallback) {
      pendingSecurityFallback = false
      void reconnect()
    }
  }
}

// nla-prefer walks the security modes until one sticks: NLA → TLS when the
// server's CredSSP handshake breaks (TLS alert inside the NTLM exchange),
// then → unencrypted when the server reports it only accepts Standard RDP
// Security. Servers express that two ways: an engine connector error naming
// STANDARD_RDP_SECURITY (server picks PROTOCOL_RDP directly) or a NEG_FAILURE
// code=2 "server only supports Standard RDP Security" Display string — match
// both. The pinned modes stay as configured.
function retryWithSecurityFallback(reason: string): boolean {
  if ((activeSecurityMode !== 'nla-prefer' && !securityFallbackAttempted) || framebufferSize.value) return false
  if (activeSecurityMode === 'nla-prefer' && /remote error: tls: internal error/i.test(reason)) {
    securityFallbackAttempted = true
    activeSecurityMode = 'tls'
    status.value = 'connecting'
    errorMessage.value = ''
    rdpLog(`NLA handshake failed (${reason}); retrying with TLS login`)
    if (reconnecting) pendingSecurityFallback = true
    else void reconnect()
    return true
  }
  if (/STANDARD_RDP_SECURITY|Standard RDP Security/i.test(reason)) {
    securityFallbackAttempted = true
    activeSecurityMode = 'unencrypted'
    status.value = 'connecting'
    errorMessage.value = ''
    rdpLog(`server requires Standard RDP Security (${reason}); retrying unencrypted`)
    if (reconnecting) pendingSecurityFallback = true
    else void reconnect()
    return true
  }
  return false
}

function retryConnection() {
  if (reconnecting) return
  activeSecurityMode = resolveSecurityMode(props.config)
  securityFallbackAttempted = false
  void reconnect()
}

function onReconnectEvent(e: Event) {
  const panelId = (e as CustomEvent)?.detail?.panelId
  if (panelId && panelId === props.panelId) retryConnection()
}

function onCloseEvent(e: Event) {
  const panelId = (e as CustomEvent)?.detail?.panelId
  if (panelId && panelId === props.panelId) disposeComponent('tab closed')
}

// ── Cursor / clipboard callbacks ──

function onCursorStyle(kind: string, data: string | undefined, hotspotX: number | undefined, hotspotY: number | undefined) {
  const canvas = canvasEl.value
  if (!canvas) return
  if (kind === 'default') canvas.style.cursor = 'default'
  else if (kind === 'none') canvas.style.cursor = 'none'
  else if (kind === 'url' && data) {
    const hx = typeof hotspotX === 'number' ? hotspotX : 0
    const hy = typeof hotspotY === 'number' ? hotspotY : 0
    canvas.style.cursor = `url(${data}) ${hx} ${hy}, default`
  }
}

function onRemoteClipboard(clipboardData: any) {
  let items: any[] = []
  try {
    items = clipboardData?.items?.() ?? []
    for (const item of items) {
      if (item.mimeType() === 'text/plain') {
        const value = item.value()
        if (typeof value === 'string') {
          fileTransfer?.cancelDownload()
          clipboardSync?.receiveText(value).catch(error => rdpLog(`remote clipboard write failed: ${describeError(error)}`))
        }
        break
      }
    }
  } catch (e) {
    rdpLog(`clipboard read failed: ${String(e)}`)
  } finally {
    for (const item of items) item.free?.()
    clipboardData?.free?.()
  }
}

function onPaste(e: ClipboardEvent) {
  if (!session || !wasmModule) return
  const text = e.clipboardData?.getData('text') || ''
  const hasFiles = (e.clipboardData?.files?.length ?? 0) > 0
  if (!text && !hasFiles) return
  e.preventDefault()
  const epoch = keyboardEpoch
  const generation = clientGeneration
  inputQueue.enqueue(async () => {
    if (!keyDispatchAlive(epoch, generation)) return
    // Prefer copied files over Finder/Explorer's fallback filename text.
    const files = await ClipboardGetFiles()
    if (!keyDispatchAlive(epoch, generation)) return
    const sync = clipboardSync
    if (!sync) {
      rdpLog('paste clipboard sync unavailable')
      return
    }
    let ok = false
    try {
      ok = await sync.syncForPaste(files.length ? undefined : text)
    } catch (error) {
      rdpLog(`paste clipboard sync failed: ${describeError(error)}`)
      return
    }
    if (!keyDispatchAlive(epoch, generation)) return
    if (!ok) {
      rdpLog('paste clipboard sync not ready')
      return
    }
    sendKeyActions(rdpKeyboard.pasteShortcut())
  })
}

// ── Input ──

// F12 stays local for devtools. The Windows hook swallows keys before Windows
// or WebView handles shortcuts; ordinary DOM events provide the fallback.
function isLocalKey(e: KeyboardEvent): boolean {
  return e.code === 'F12'
}

function sendScancode(scancode: number, down: boolean) {
  if (!session || !wasmModule) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(down ? wasmModule.DeviceEvent.keyPressed(scancode) : wasmModule.DeviceEvent.keyReleased(scancode))
    session.applyInputs(tx)
  } catch (err) {
    rdpLog(`key send failed: ${String(err)}`)
  }
}

function sendKeyActions(actions: RdpKeyAction[]) {
  for (const action of actions) sendScancode(action.scancode, action.down)
}

function flushPendingCommandActions() {
  sendKeyActions(rdpKeyboard.flushPendingCommand())
}

function resetKeyboardState() {
  rdpKeyboard.reset()
  suppressedPasteKeys.clear()
}

function keyDispatchAlive(epoch: number, generation: number): boolean {
  return !disposed && generation === clientGeneration && epoch === keyboardEpoch &&
    status.value === 'connected' && ownsRemoteKeyboard()
}

// One queued task per key transition: RdpKeyboard stays ordered with any
// clipboard wait, and a failed paste drops the paste key (plus its repeats
// and release) while still honoring synthesized modifiers.
function dispatchKey(input: RdpKeyInput) {
  if (disposed) return
  const epoch = keyboardEpoch
  const generation = clientGeneration
  inputQueue.enqueue(async () => {
    if (!keyDispatchAlive(epoch, generation)) return
    let actions = rdpKeyboard.key(input)
    const scan = input.scancode
    if (suppressedPasteKeys.has(scan)) {
      actions = actions.filter(action => action.scancode !== scan)
      if (!input.down) suppressedPasteKeys.delete(scan)
    }
    if (!actions.length) return
    if (actions.some(action => action.paste)) {
      let ok = false
      try {
        ok = clipboardSync ? await clipboardSync.syncForPaste() : false
      } catch (error) {
        rdpLog(`paste clipboard sync failed: ${describeError(error)}`)
      }
      if (!keyDispatchAlive(epoch, generation)) return
      if (!ok) {
        const pasteKeys = actions.filter(action => action.paste).map(action => action.scancode)
        for (const key of pasteKeys) suppressedPasteKeys.add(key)
        actions = actions.filter(action => !action.paste && !pasteKeys.includes(action.scancode))
        rdpLog(`paste clipboard not ready; suppressing key ${pasteKeys.map(key => key.toString(16)).join(',')}`)
      }
    }
    if (!actions.length) return
    sendKeyActions(actions)
  })
}

// Push the local Num/Caps/Scroll lock state to the server whenever it differs
// from what was last sent. Queued so it lands before the following keys.
function syncLockKeys(e: KeyboardEvent | MouseEvent | LockKeyState | null) {
  if (!lockKeySync || !session || !wasmModule || !e) return
  const state = 'getModifierState' in e ? readLockKeys(e) : e
  const signature = lockKeysSignature(state)
  if (signature === syncedLockKeys) return
  syncedLockKeys = signature
  inputQueue.enqueue(() => {
    try {
      session?.synchronizeLockKeys(state.scroll, state.num, state.caps, false)
    } catch (err) {
      syncedLockKeys = ''
      rdpLog(`lock key sync failed: ${describeError(err)}`)
    }
  })
}

function onKeyDown(e: KeyboardEvent) {
  if (isLocalKey(e) || !ownsRemoteKeyboard()) return
  syncLockKeys(e)
  // Lock keys toggle locally; the sync above mirrors the new state.
  if (lockKeySync && RDP_LOCK_KEY_CODES.has(e.code)) return
  // All following key transitions stay queued until the remote accepts the
  // local clipboard, including V/Insert-up and modifier releases.
  e.preventDefault()
  e.stopPropagation()
  const scancode = KEY_SCANCODES[e.code]
  if (scancode === undefined) return
  dispatchKey({ scancode, down: true, repeat: e.repeat, ctrl: e.ctrlKey, meta: e.metaKey, shift: e.shiftKey })
}

function onKeyUp(e: KeyboardEvent) {
  if (isLocalKey(e) || !ownsRemoteKeyboard()) return
  syncLockKeys(e)
  if (lockKeySync && RDP_LOCK_KEY_CODES.has(e.code)) return
  e.preventDefault()
  e.stopPropagation()
  const scancode = KEY_SCANCODES[e.code]
  if (scancode !== undefined) dispatchKey({ scancode, down: false })
}

function queueKey(scancode: number, down: boolean, repeat: boolean, ctrl: boolean, meta: boolean, shift: boolean) {
  if (down && !repeat && isRdpPasteKey(scancode, ctrl, meta, shift)) {
    inputQueue.enqueue(() => syncLocalClipboardNow())
  }
  inputQueue.enqueue(() => sendScancode(scancode, down))
}

// Combos the local OS reserves before they can reach the webview
// (Ctrl+Alt+Del, Win+L) plus a few conveniences, each sent as one
// press-then-release scancode transaction — the same sequence mstsc sends.
function sendCombo(scancodes: number[]) {
  if (!session || !wasmModule) return
  try {
    const tx = new wasmModule.InputTransaction()
    for (const code of scancodes) tx.addEvent(wasmModule.DeviceEvent.keyPressed(code))
    for (const code of [...scancodes].reverse()) tx.addEvent(wasmModule.DeviceEvent.keyReleased(code))
    session.applyInputs(tx)
  } catch (err) {
    rdpLog(`key combo send failed: ${String(err)}`)
  }
}

function onSendKeys(id: string) {
  const combo = REMOTE_KEY_COMBOS[id]
  if (!combo || status.value !== 'connected') return
  sendCombo(combo)
  focusDesktop()
}

function ownsRemoteKeyboard(): boolean {
  return status.value === 'connected' && document.hasFocus() && document.activeElement === container.value
}

function onFocusIn() {
  if (!ownsRemoteKeyboard()) return
  keyboardFocused.value = true
  if (!captureKeyboard.value) return
  if (keyboardCaptureId || !currentSessionId.value) return
  const captureID = crypto.randomUUID()
  const sessionID = currentSessionId.value
  keyboardCaptureId = captureID
  ++keyboardEpoch
  queueRemoteKeyboardChange(() => SetRDPKeyboardCapture(sessionID, captureID, true))
    .then(enabled => {
      rdpLog(`keyboard capture result: enabled=${enabled} current=${keyboardCaptureId === captureID}`)
      if (keyboardCaptureId !== captureID) return
      if (!enabled) {
        // Clear captureID so a later focus/hover retries instead of staying
        // permanently wedged on the failed attempt.
        keyboardCaptureId = ''
        return
      }
      let pending = false
      keyboardHeartbeat = setInterval(() => {
        if (pressedMouseButtons.size > 0) return
        if (!ownsRemoteKeyboard()) { onFocusOut(); return }
        if (pending) return
        pending = true
        queueRemoteKeyboardChange(() => SetRDPKeyboardCapture(sessionID, captureID, true))
          .then(renewed => {
            if (!renewed && keyboardCaptureId === captureID) {
              if (keyboardHeartbeat !== null) clearInterval(keyboardHeartbeat)
              keyboardHeartbeat = null
              keyboardCaptureId = ''
            }
          })
          .catch(error => {
            if (keyboardCaptureId !== captureID) return
            if (keyboardHeartbeat !== null) clearInterval(keyboardHeartbeat)
            keyboardHeartbeat = null
            keyboardCaptureId = ''
            rdpLog(`keyboard capture failed: ${describeError(error)}`)
          })
          .finally(() => { pending = false })
      }, 1000)
    })
    .catch(error => {
      if (keyboardCaptureId === captureID) keyboardCaptureId = ''
      rdpLog(`keyboard capture failed: ${describeError(error)}`)
    })
}

function onNativeKey(data: NativeRdpKey) {
  if (data.captureID !== keyboardCaptureId || !ownsRemoteKeyboard()) return
  if (data.reset) {
    resetKeyboardState()
    onFocusOut()
    onFocusIn()
    return
  }
  // Hooked keys bypass the DOM: sync the last known lock state first, or a
  // numpad typed right after connecting hits a remote NumLock that is off.
  if (data.down) syncLockKeys(lastKnownLockKeys())
  dispatchKey(data)
}

function onVisibilityChange() {
  if (document.hidden) onFocusOut()
  else onFocusIn()
}

function onFocusOut() {
  if (keyboardHeartbeat !== null) clearInterval(keyboardHeartbeat)
  keyboardHeartbeat = null
  keyboardFocused.value = false
  const captureID = keyboardCaptureId
  keyboardCaptureId = ''
  ++keyboardEpoch
  resetKeyboardState()
  if (captureID) {
    const sessionID = currentSessionId.value || ''
    queueRemoteKeyboardChange(() => SetRDPKeyboardCapture(sessionID, captureID, false))
      .catch(error => rdpLog(`keyboard release failed: ${describeError(error)}`))
  }
  inputQueue.clear()
  releaseActivePointerCapture()
  pressedMouseButtons.clear()
  // Prevent stuck keys when focus leaves the canvas mid-press.
  if (session) {
    try { session.releaseAllInputs() } catch (_) {}
  }
}

const pressedMouseButtons = new Set<number>()
let activePointerId: number | null = null
let lastPointerMouseTime = 0

function releaseActivePointerCapture() {
  if (activePointerId === null) return
  const pid = activePointerId
  activePointerId = null
  try {
    if (viewportEl.value?.hasPointerCapture?.(pid)) {
      viewportEl.value.releasePointerCapture(pid)
    }
  } catch (_) {}
}

function isDuplicateMouseEvent(): boolean {
  return activePointerId !== null || (performance.now() - lastPointerMouseTime) < 50
}

function canvasCoordsAt(clientX: number, clientY: number, clampOutside = false): { x: number; y: number } | null {
  const canvas = canvasEl.value
  const size = currentDesktopSize()
  if (!canvas || !session || status.value !== 'connected' || !size) return null
  return rdpPointerPosition(clientX, clientY, canvas.getBoundingClientRect(), size, isAdaptive() || !scaleCanvas.value, clampOutside)
}

function canvasCoords(e: MouseEvent, clampOutside = false): { x: number; y: number } | null {
  return canvasCoordsAt(e.clientX, e.clientY, clampOutside)
}

// Low-level button send used by both the DOM mouse path and the mobile touch
// path. Does not touch pressedMouseButtons — callers own button tracking.
function sendMouseButtonAt(button: number, down: boolean, clientX: number, clientY: number) {
  if (!session || !wasmModule) return
  const pos = canvasCoordsAt(clientX, clientY, !down)
  if (!pos) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    tx.addEvent(down ? wasmModule.DeviceEvent.mouseButtonPressed(button) : wasmModule.DeviceEvent.mouseButtonReleased(button))
    session.applyInputs(tx)
  } catch (err) {
    rdpLog(`mouse send failed: ${String(err)}`)
  }
}

function sendMouseButton(e: MouseEvent, down: boolean) {
  if (!session || !wasmModule) return
  if (!down && !pressedMouseButtons.has(e.button)) return
  const pos = canvasCoords(e, !down)
  if (!pos) return
  e.preventDefault()
  try {
    if (down && document.activeElement !== container.value) {
      container.value?.focus({ preventScroll: true })
    }
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    tx.addEvent(down ? wasmModule.DeviceEvent.mouseButtonPressed(e.button) : wasmModule.DeviceEvent.mouseButtonReleased(e.button))
    session.applyInputs(tx)
    if (down) pressedMouseButtons.add(e.button)
    else pressedMouseButtons.delete(e.button)
  } catch (err) {
    rdpLog(`mouse send failed: ${String(err)}`)
  }
}

function canAutoFocusDesktop(): boolean {
  if (status.value !== 'connected' || !document.hasFocus()) return false
  const active = document.activeElement as HTMLElement | null
  if (!active || active === document.body || active === document.documentElement) return true
  if (active === container.value) return false
  // Do not steal focus from inputs, dialogs, or open dropdown poppers.
  if (active.closest('input, textarea, select, [contenteditable="true"], .el-dialog, .el-overlay-dialog, .el-popper, .el-select__wrapper')) {
    return false
  }
  return true
}

function onViewportMouseEnter() {
  if (canAutoFocusDesktop()) {
    focusDesktop()
  } else if (ownsRemoteKeyboard() && !keyboardCaptureId) {
    onFocusIn()
  }
}

function onPointerDown(e: PointerEvent) {
  // Touch input is owned by MobileTouchOverlay.
  if (e.pointerType === 'touch') return
  // Leave native scrollbars available when the desktop is larger than its pane.
  if (!scaleCanvas.value && e.target === viewportEl.value) return
  lastPointerMouseTime = performance.now()
  activePointerId = e.pointerId
  // Capture the pointer on macOS WKWebView so mousemove events keep flowing
  // continuously during window drags instead of being swallowed by native
  // drag/gesture recognizers or lost outside the canvas bounds.
  try { viewportEl.value?.setPointerCapture?.(e.pointerId) } catch (_) {}
  syncLockKeys(e)
  flushPendingCommandActions()
  sendMouseButton(e, true)
}

function onPointerMove(e: PointerEvent) {
  if (e.pointerType === 'touch') return
  lastPointerMouseTime = performance.now()
  // If the OS released the mouse button outside the webview without firing
  // pointerup, reconcile pressedMouseButtons instead of leaving a button stuck.
  if (pressedMouseButtons.size > 0 && e.buttons === 0) {
    releaseActivePointerCapture()
    const pos = canvasCoords(e, true)
    if (pos && session && wasmModule) {
      try {
        const tx = new wasmModule.InputTransaction()
        tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
        for (const btn of pressedMouseButtons) {
          tx.addEvent(wasmModule.DeviceEvent.mouseButtonReleased(btn))
        }
        session.applyInputs(tx)
      } catch (_) {}
    }
    pressedMouseButtons.clear()
    return
  }
  onMouseMoveCore(e)
}

function onPointerUp(e: PointerEvent) {
  if (e.pointerType === 'touch') return
  lastPointerMouseTime = performance.now()
  if (activePointerId === e.pointerId) releaseActivePointerCapture()
  sendMouseButton(e, false)
}

function onPointerCancel(e: PointerEvent) {
  if (e.pointerType === 'touch') return
  lastPointerMouseTime = performance.now()
  if (activePointerId === e.pointerId) releaseActivePointerCapture()
  if (pressedMouseButtons.size > 0 && session && wasmModule) {
    const pos = canvasCoords(e, true)
    try {
      const tx = new wasmModule.InputTransaction()
      if (pos) tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
      for (const btn of pressedMouseButtons) {
        tx.addEvent(wasmModule.DeviceEvent.mouseButtonReleased(btn))
      }
      session.applyInputs(tx)
    } catch (_) {}
    pressedMouseButtons.clear()
  }
}

function onLostPointerCapture(e: PointerEvent) {
  if (activePointerId === e.pointerId) activePointerId = null
}

function onMouseDown(e: MouseEvent) {
  // Leave native scrollbars available when the desktop is larger than its pane.
  if (!scaleCanvas.value && e.target === viewportEl.value) return
  if (isDuplicateMouseEvent()) {
    e.preventDefault()
    return
  }
  syncLockKeys(e)
  flushPendingCommandActions()
  sendMouseButton(e, true)
}
function onWindowMouseUp(e: MouseEvent) {
  if (isDuplicateMouseEvent()) return
  sendMouseButton(e, false)
}

function onWindowMouseMove(e: MouseEvent) {
  if (isDuplicateMouseEvent()) return
  if (pressedMouseButtons.size && e.target instanceof Node && !viewportEl.value?.contains(e.target)) onMouseMoveCore(e)
}

function onMouseMove(e: MouseEvent) {
  if (isDuplicateMouseEvent()) return
  onMouseMoveCore(e)
}

function onMouseMoveCore(e: MouseEvent) {
  if (!session || !wasmModule) return
  syncLockKeys(e)
  const pos = canvasCoords(e, pressedMouseButtons.size > 0)
  if (!pos) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    session.applyInputs(tx)
  } catch (_) {}
}

// ── Mobile touch / soft keyboard input (issue #1425) ──

function onMobileTap(x: number, y: number) {
  sendMouseButtonAt(0, true, x, y)
  sendMouseButtonAt(0, false, x, y)
}

function onMobileRight(x: number, y: number, down: boolean) {
  sendMouseButtonAt(2, down, x, y)
}

function onMobileMove(x: number, y: number, buttonDown: boolean) {
  if (!session || !wasmModule) return
  const pos = canvasCoordsAt(x, y, buttonDown)
  if (!pos) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    session.applyInputs(tx)
  } catch (_) {}
}

function onMobileDragStart(x: number, y: number, button: number) {
  sendMouseButtonAt(button, true, x, y)
}

function onMobileDragMove(x: number, y: number) {
  // The button state was sent with dragStart; only the pointer moves.
  onMobileMove(x, y, true)
}

function onMobileDragEnd(x: number, y: number, button: number) {
  sendMouseButtonAt(button, false, x, y)
}

function onMobileWheel(x: number, y: number, deltaY: number) {
  if (!session || !wasmModule) return
  const pos = canvasCoordsAt(x, y, false)
  if (!pos) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    // Same sign convention as onWheel: touch deltas are positive scrolling
    // down, the RDP wire format is positive scrolling up.
    const amount = Math.max(-1000, Math.min(1000, -deltaY))
    tx.addEvent(wasmModule.DeviceEvent.wheelRotations(true, amount, wasmModule.RotationUnit.Pixel))
    session.applyInputs(tx)
  } catch (_) {}
}

function onMobileText(chars: string) {
  for (const ch of chars) {
    const key = charToScancode(ch)
    if (!key) {
      // No scancode for this character (CJK etc.) — the WASM engine exposes
      // a Unicode input channel, so send it there instead of dropping it.
      inputQueue.enqueue(() => sendUnicodeChar(ch))
      continue
    }
    if (key.shift) queueKey(KEY_SCANCODES.ShiftLeft, true, false, false, false, false)
    queueKey(key.scancode, true, false, false, false, key.shift)
    queueKey(key.scancode, false, false, false, false, false)
    if (key.shift) queueKey(KEY_SCANCODES.ShiftLeft, false, false, false, false, false)
  }
}

function sendUnicodeChar(ch: string) {
  if (!session || !wasmModule) return
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.unicodePressed(ch))
    tx.addEvent(wasmModule.DeviceEvent.unicodeReleased(ch))
    session.applyInputs(tx)
  } catch (err) {
    rdpLog(`unicode send failed: ${String(err)}`)
  }
}

function onMobileSpecial(code: string, down: boolean) {
  const scancode = KEY_SCANCODES[code]
  if (scancode !== undefined) queueKey(scancode, down, false, false, false, false)
}

function rotationUnitFromEvent(e: WheelEvent) {
  switch (e.deltaMode) {
    case e.DOM_DELTA_LINE: return wasmModule.RotationUnit.Line
    case e.DOM_DELTA_PAGE: return wasmModule.RotationUnit.Page
    default: return wasmModule.RotationUnit.Pixel
  }
}

function onWheel(e: WheelEvent) {
  if (!scaleCanvas.value && e.target === viewportEl.value) return
  if (!session || !wasmModule) return
  const pos = canvasCoords(e)
  if (!pos) return
  e.preventDefault()
  try {
    const tx = new wasmModule.InputTransaction()
    tx.addEvent(wasmModule.DeviceEvent.mouseMove(pos.x, pos.y))
    const rotationUnit = rotationUnitFromEvent(e)
    // Browser wheel deltas are positive when scrolling down/right, while the
    // RDP wire format expects positive values for wheel-up (away from user),
    // so negate to match; same as IronRDP's reference frontend.
    if (e.deltaY !== 0) {
      tx.addEvent(wasmModule.DeviceEvent.wheelRotations(true, Math.max(-1000, Math.min(1000, -Math.round(e.deltaY))), rotationUnit))
    }
    if (e.deltaX !== 0) {
      tx.addEvent(wasmModule.DeviceEvent.wheelRotations(false, Math.max(-1000, Math.min(1000, -Math.round(e.deltaX))), rotationUnit))
    }
    session.applyInputs(tx)
  } catch (_) {}
}

// ── Fullscreen ──

function focusDesktop() {
  if (status.value === 'connected') container.value?.focus({ preventScroll: true })
}

function onFullscreenChange() {
  isFullscreen.value = document.fullscreenElement === container.value
  nextTick(onContainerResize)
}

function onToolbarError(error: unknown) {
  rdpLog(`minimize error: ${String(error)}`)
}

async function toggleFullscreen() {
  const el = container.value
  if (!el) return
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen()
    } else {
      await el.requestFullscreen()
    }
    el.focus()
  } catch (e) {
    rdpLog(`fullscreen error: ${String(e)}`)
  }
}

function onFullscreenEvent(event: Event) {
  if ((event as CustomEvent<{ panelId: string }>).detail?.panelId === props.panelId) void toggleFullscreen()
}

// ── Local clipboard push (mstsc-style) ──
// The webview has no clipboard-change event, so poll the local clipboard
// while the session is live and push it to the remote whenever it changes.
// By the time the user presses Ctrl+V in the remote app the content is
// already there — no paste-time race.
let clipPollTimer: ReturnType<typeof setInterval> | null = null

async function syncLocalClipboardNow(text?: string): Promise<void> {
  if (status.value === 'connected') await clipboardSync?.sync(false, text)
}

async function advertiseClipboard(target: any, send: () => Promise<void>): Promise<void> {
  if (session !== target) return
  // onClipboardPaste only queues a Rust event. Its promise does NOT mean
  // the remote has accepted the formats. Wait for the CLIPRDR response.
  let timer: ReturnType<typeof setTimeout> | undefined
  let acknowledgement: typeof clipboardAck = null
  const accepted = new Promise<void>((resolve, reject) => {
    acknowledgement = { resolve, reject }
    clipboardAck = acknowledgement
    timer = setTimeout(() => reject(new Error('Clipboard format acknowledgement timed out')), 5000)
  })
  try {
    await Promise.all([send(), accepted])
  } finally {
    clearTimeout(timer)
    if (clipboardAck === acknowledgement) clipboardAck = null
  }
}

function startClipboardPoll() {
  if (clipPollTimer !== null) clearInterval(clipPollTimer)
  clipPollTimer = setInterval(() => {
    // Hidden tabs must not replace the clipboard of another remote session.
    if (!document.hasFocus() || !container.value?.contains(document.activeElement)) return
    syncLocalClipboardNow().catch(error => rdpLog(`local clipboard sync failed: ${describeError(error)}`))
  }, 1000)
}

function stopClipboardPoll() {
  if (clipPollTimer !== null) {
    clearInterval(clipPollTimer)
    clipPollTimer = null
  }
  clipboardSync?.dispose()
  clipboardSync = null
  clipboardAck?.reject(new Error('RDP session closed'))
  clipboardAck = null
  fileTransfer?.dispose()
  fileTransfer = null
  inputQueue.clear()
  resetKeyboardState()
}

// ── Adaptive resolution ──
// rdpFixedWidth -2: the desktop follows the tab's size. The Display Control
// channel asks the server to resize its framebuffer; until it takes effect
// the bitmap is CSS-scaled. Debounced so drag-resizing fires once at rest.
// The same channel also carries the desktop scale (DPI) sync, which applies
// to every resolution mode — fixed and fullscreen get a scale-only update
// that leaves their negotiated size untouched.

let resizeDebounce: ReturnType<typeof setTimeout> | null = null
let resizeProbeTimer: ReturnType<typeof setTimeout> | null = null
let resizeObserver: ResizeObserver | null = null
let canvasObserver: MutationObserver | null = null
let pixelRatioQuery: MediaQueryList | null = null
let reconnecting = false
let lastResizeRequest: RdpDesktopSize | null = null
// Target the last reconnect was issued for. A fresh connection at this size
// that STILL doesn't land on it means the server won't hold it (clamps the
// negotiated size, or DPI sync readjusts it) — reconnecting again just loops,
// so every reconnect path checks this before dialing the same size twice.
let reconnectSizeTarget: RdpDesktopSize | null = null
// Desktop scale percent reported over the Display Control channel with the
// last resize, or null before the first send after (re)connect.
let lastScaleRequest: number | null = null
let scaleSyncTimer: ReturnType<typeof setTimeout> | null = null
let scaleSyncAttempts = 0
// Infer support from actual framebuffer changes, falling back to reconnect
// when the server does not handle Display Control resize requests.
let displayControlUsable: boolean | null = null
function isAdaptive(): boolean {
  return activeResolution.value === 'adaptive'
}

function adaptiveDesktopSize(): RdpDesktopSize | null {
  const measured = viewportEl.value?.getBoundingClientRect()
  if (measured) rememberViewport(measured.width, measured.height)
  // A hidden tab measures 0x0: use the size a visible tab last reported.
  const bounds = measured && measured.width > 0 && measured.height > 0 ? measured : lastKnownViewport()
  return bounds
    ? adaptiveRdpSize(bounds.width, bounds.height, adaptiveSizeRatio(zoom.value, displayPixelRatio.value))
    : null
}

function currentDesktopSize(): RdpDesktopSize | null {
  // IronRDP's desktopSize() retains the connection's initial size. The
  // canvas attributes follow the framebuffer after Display Control resizes.
  const canvas = canvasEl.value
  return session && canvas && canvas.width > 0 && canvas.height > 0
    ? { width: canvas.width, height: canvas.height }
    : null
}

function clearResizeProbe() {
  if (resizeProbeTimer !== null) clearTimeout(resizeProbeTimer)
  resizeProbeTimer = null
}

function clearScaleSync() {
  if (scaleSyncTimer !== null) clearTimeout(scaleSyncTimer)
  scaleSyncTimer = null
}

// The local scaling (devicePixelRatio mirrors the OS setting) as the RDPEDISP
// desktop scale factor in percent. Reporting it makes the remote session
// render its UI at the same physical size as local apps (mstsc DPI sync).
function localScalePercent(): number {
  return Math.min(500, Math.max(100, Math.round(displayPixelRatio.value * 100)))
}

// A scale-only resize has no observable feedback: the canvas keeps its size,
// and a send racing the Display Control channel's post-connect negotiation is
// silently dropped. Re-send a few times at the probe interval; redundant
// sends are no-ops once the server has applied the scale.
const SCALE_SYNC_RETRIES = 2
const SCALE_SYNC_RETRY_MS = 2000
function scheduleScaleSync(scale: number) {
  clearScaleSync()
  if (scaleSyncAttempts >= SCALE_SYNC_RETRIES) return
  scaleSyncAttempts++
  scaleSyncTimer = setTimeout(() => {
    scaleSyncTimer = null
    if (!session || status.value !== 'connected' || reconnecting) return
    if (lastScaleRequest !== scale || displayControlUsable === false) return
    // Adaptive rides the scale on the pending viewport target; fixed and
    // fullscreen keep the current desktop size so the layout is scale-only.
    const target = isAdaptive() ? adaptiveDesktopSize() : currentDesktopSize()
    if (!target) return
    try {
      rdpLog(`dpi scale retry: target=${target.width}x${target.height} scale=${scale}% attempt=${scaleSyncAttempts}`)
      session.resize(target.width, target.height, scale)
    } catch (error) { rdpLog(`dpi scale retry failed: ${describeError(error)}`) }
    scheduleScaleSync(scale)
  }, SCALE_SYNC_RETRY_MS)
}

// Fixed resolutions and fullscreen cannot follow the viewport, but the
// desktop scale (DPI) still syncs: a Monitor Layout PDU carrying the current
// size unchanged plus the local scale percent makes the remote render its UI
// at the same physical size as local apps while the resolution stays put.
// Like the adaptive scale-only send, the request races the Display Control
// channel's post-connect readiness and a dropped PDU has no observable
// feedback, so the retries in scheduleScaleSync cover readiness; once the
// server has applied the scale the redundant sends are no-ops.
function requestScaleSync() {
  if (!session || status.value !== 'connected' || reconnecting) return
  const size = currentDesktopSize()
  if (!size) return
  const scale = localScalePercent()
  if (lastScaleRequest === scale) return
  lastScaleRequest = scale
  scaleSyncAttempts = 0
  try {
    rdpLog(`dpi scale update: size=${size.width}x${size.height} scale=${scale}%`)
    session.resize(size.width, size.height, scale)
  } catch (e) {
    rdpLog(`dpi scale update failed: ${describeError(e)}`)
    return
  }
  scheduleScaleSync(scale)
}

function onPixelRatioChange() {
  displayPixelRatio.value = window.devicePixelRatio || 1
  pixelRatioQuery?.removeEventListener('change', onPixelRatioChange)
  pixelRatioQuery = window.matchMedia(`(resolution: ${displayPixelRatio.value}dppx)`)
  pixelRatioQuery.addEventListener('change', onPixelRatioChange)
  onContainerResize()
}

async function reconnectWithSize(width: number, height: number) {
  if (disposed || reconnecting) return
  reconnecting = true
  reconnectSizeTarget = { width, height }
  try {
    teardownClient(`adaptive reconnect ${width}x${height}`)
    if (currentSessionId.value) {
      try { await CloseSession(currentSessionId.value) } catch (_) {}
      currentSessionId.value = null
    }
    if (disposed) return
    const cfg = {
      ...(props.config || {}),
      rdpFixedWidth: width,
      rdpFixedHeight: height,
      rdpSecurityMode: activeSecurityMode,
      rdpEnableNLA: activeSecurityMode !== 'tls',
    }
    const info = await CreateSession('rdp', cfg)
    if (disposed) {
      try { await CloseSession(info.id) } catch (_) {}
      return
    }
    currentSessionId.value = info.id
    panelStore.bindSession(props.panelId, info.id)
    if (info.proxyAddr) {
      panelStore.setProxyAddr(props.panelId, info.proxyAddr)
      await nextTick()
      if (disposed) return
      await startClient(info.proxyAddr, { width, height })
    } else {
      throw new Error('missing proxy address')
    }
  } catch (e) {
    if (disposed) return
    rdpLog(`adaptive reconnect failed: ${backendErrorText(e)}`)
    errorMessage.value = backendErrorText(e)
    status.value = 'error'
  } finally {
    reconnecting = false
    if (!disposed && pendingSecurityFallback) {
      pendingSecurityFallback = false
      void reconnect()
    }
    // Catch viewport changes that happened while the handshake was running.
    if (!disposed) onContainerResize()
  }
}

function requestAdaptiveResize() {
  if (!session || status.value !== 'connected' || reconnecting) return
  if (!isAdaptive()) {
    // Fixed/fullscreen: no viewport-driven resize, but the DPI still syncs.
    requestScaleSync()
    return
  }
  // The soft keyboard squeezes the viewport via the IME inset padding; do not
  // resize (or reconnect) the remote desktop for that transient size. The
  // ResizeObserver fires again with the restored size once it closes.
  if (mobileKbOpen.value) return
  // Scrollbars in the unscaled view must not change the negotiated resolution.
  const targetSize = adaptiveDesktopSize()
  if (!targetSize) return
  const { width, height } = targetSize
  // A new target re-arms the one-reconnect-per-target guard; only repeats at
  // the same size stay blocked.
  if (lastResizeRequest?.width !== width || lastResizeRequest?.height !== height) {
    reconnectSizeTarget = null
  }
  const cur = currentDesktopSize()
  const sizeChanged = cur?.width !== width || cur.height !== height
  if (displayControlUsable === false) {
    // The server ignores Display Control: reconnecting at the new size is
    // the only lever, and DPI sync is unavailable on that path. The scale
    // must NOT bypass the size checks here — it would reconnect forever.
    if (!sizeChanged) return
    if (lastResizeRequest?.width === width && lastResizeRequest.height === height) return
    lastResizeRequest = { width, height }
    reconnectWithSize(width, height)
    return
  }
  // The scale rides along on every resize, and a scale-only send (geometry
  // unchanged — e.g. right after connect, which already negotiated the final
  // size) keeps the DPI in sync without touching the resolution.
  const scale = localScalePercent()
  const scaleChanged = lastScaleRequest !== scale
  if (scaleChanged) {
    lastScaleRequest = scale
    scaleSyncAttempts = 0
  }
  if (!scaleChanged && !sizeChanged) return
  // Do not reconnect repeatedly if a server clamps/refuses this resolution.
  if (!scaleChanged && lastResizeRequest?.width === width && lastResizeRequest.height === height) return
  lastResizeRequest = { width, height }
  clearResizeProbe()
  rdpLog(`display control request: from=${cur?.width}x${cur?.height} target=${width}x${height} scale=${scale}% sizeChanged=${sizeChanged}`)
  if (!sizeChanged) {
    // Scale-only: a failure says nothing about Display Control size support,
    // so keep the session instead of falling into the reconnect path.
    try {
      session.resize(width, height, scale)
    } catch (e) {
      rdpLog(`dpi scale update failed: ${String(e)}`)
      return
    }
    scheduleScaleSync(scale)
    return
  }
  try {
    session.resize(width, height, scale)
    const generation = clientGeneration
    resizeProbeTimer = setTimeout(() => {
      resizeProbeTimer = null
      if (generation !== clientGeneration || status.value !== 'connected' || reconnecting) return
      const target = adaptiveDesktopSize()
      if (!target) return
      if (target.width !== width || target.height !== height) {
        requestAdaptiveResize()
        return
      }
      const now = currentDesktopSize()
      if (now?.width === width && now.height === height) {
        displayControlUsable = true
        rdpLog(`display control confirmed: ${width}x${height}`)
      } else {
        displayControlUsable = false
        rdpLog(`display control unconfirmed after 2s: target=${width}x${height} canvas=${now?.width}x${now?.height}`)
        // One reconnect per exact target: if a fresh connection at this size
        // still doesn't hold it, accept the server's size instead of looping
        // (mobile links can also exceed the 2s probe, making the first fail
        // spurious — a real viewport change re-arms the guard via the new
        // target above).
        if (reconnectSizeTarget?.width === width && reconnectSizeTarget.height === height) {
          rdpLog(`adaptive resize: reconnect at ${width}x${height} did not stick (server at ${now?.width}x${now?.height}); keeping server size`)
          return
        }
        reconnectWithSize(width, height)
      }
    }, 2000)
  } catch (e) {
    rdpLog(`adaptive resize failed: ${String(e)}`)
    displayControlUsable = false
    if (reconnectSizeTarget?.width === width && reconnectSizeTarget.height === height) return
    reconnectWithSize(width, height)
  }
}

function onContainerResize() {
  const bounds = viewportEl.value?.getBoundingClientRect()
  if (bounds) {
    viewportSize.value = { width: bounds.width, height: bounds.height }
    rememberViewport(bounds.width, bounds.height)
  }
  if (resizeDebounce !== null) clearTimeout(resizeDebounce)
  resizeDebounce = setTimeout(() => {
    resizeDebounce = null
    requestAdaptiveResize()
  }, 400)
}

// ── Lifecycle ──

let unsubStatus: (() => void) | null = null
let unsubRedirect: (() => void) | null = null
let unsubKeyboard: (() => void) | null = null
let stopProxyWatch: (() => void) | null = null

onMounted(() => {
  onPixelRatioChange()
  canvasObserver = new MutationObserver(() => {
    const canvas = canvasEl.value
    if (canvas && canvas.width > 0 && canvas.height > 0) {
      if (framebufferSize.value?.width !== canvas.width || framebufferSize.value?.height !== canvas.height) {
        rdpLog(`canvas framebuffer size: ${canvas.width}x${canvas.height}`)
      }
      framebufferSize.value = { width: canvas.width, height: canvas.height }
    }
  })
  canvasObserver.observe(canvasEl.value!, { attributes: true, attributeFilter: ['width', 'height'] })
  unsubKeyboard = Events.On('remote-desktop:keyboard', ev => onNativeKey(ev.data as NativeRdpKey))
  if (props.sessionId) currentSessionId.value = props.sessionId

  unsubRedirect = Events.On('rdp:redirect', (ev) => {
    if (disposed) return
    const data = ev.data as (RdpRedirectOverride & { sessionId?: string }) | undefined
    if (!data || data.sessionId !== currentSessionId.value) return
    const proxyAddr = panelStore.getProxyAddr(props.panelId)
    if (!proxyAddr) return
    rdpLog(`server redirection event: hop=${data.hop ?? 1} target=${data.target || '(same)'} hasUser=${!!data.hasUsername} hasDomain=${!!data.hasDomain} hasPass=${!!data.hasPassword}`)
    teardownClient('server redirection')
    void startClient(proxyAddr, undefined, data)
  })

  // Register BEFORE starting the client — with the synchronous proxy connect
  // the session:status event fires during CreateSession (VNC lesson).
  unsubStatus = Events.On('session:status', (ev) => {
    if (disposed) return
    const data: any = ev.data
    if (data.id !== currentSessionId.value) return
    rdpLog(`proxy status: ${data.status} clientStatus=${status.value}`)
    switch (data.status) {
      case 'connected':
        if (data.proxyAddr) panelStore.setProxyAddr(props.panelId, data.proxyAddr)
        break
      case 'disconnected':
        // Backend-side teardown (proxy closed by the server side).
        if (status.value === 'connected') {
          status.value = 'disconnected'
          teardownClient('proxy disconnected')
        }
        break
      case 'error':
        rdpLog(`session error: ${data.errorMessage || '(empty)'}`)
        if (retryWithSecurityFallback(backendErrorTextOf(data.errorMessage || ''))) break
        clearConnectTimer()
        status.value = 'error'
        errorMessage.value = backendErrorTextOf(data.errorMessage || '')
        teardownClient('proxy error')
        break
    }
  })

  // The launcher (tab-first flow) owns the initial CreateSession: its proxy
  // address lands in the panel store, usually AFTER this component mounts.
  // NEVER create the session here — that would race the launcher into two
  // sessions and two proxies. Watch the store and start the client when the
  // address appears. Reconnect (menu/retry) calls connect() explicitly.
  const storedProxy = panelStore.getProxyAddr(props.panelId)
  if (storedProxy) {
    nextTick(() => startClient(storedProxy))
  } else {
    stopProxyWatch = watch(
      () => panelStore.getProxyAddr(props.panelId),
      (addr) => {
        if (disposed) return
        if (addr) {
          stopProxyWatch?.()
          stopProxyWatch = null
          startClient(addr)
        }
      },
      { immediate: true },
    )
  }

  if (lockKeySync) trackLockKeys()
  window.addEventListener('panel:reconnect', onReconnectEvent)
  window.addEventListener('panel:close', onCloseEvent)
  window.addEventListener('rdp:fullscreen', onFullscreenEvent)
  window.addEventListener('mouseup', onWindowMouseUp)
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('blur', onFocusOut)
  window.addEventListener('focus', onFocusIn)
  document.addEventListener('visibilitychange', onVisibilityChange)
  document.addEventListener('fullscreenchange', onFullscreenChange)

  resizeObserver = new ResizeObserver(onContainerResize)
  resizeObserver.observe(viewportEl.value!)
})

function disposeComponent(reason: string) {
  if (disposed) return
  disposed = true
  resetKeyboardState()
  unsubKeyboard?.()
  unsubKeyboard = null
  unsubRedirect?.()
  unsubRedirect = null
  unsubStatus?.()
  unsubStatus = null
  stopProxyWatch?.()
  stopProxyWatch = null
  resizeObserver?.disconnect()
  resizeObserver = null
  canvasObserver?.disconnect()
  canvasObserver = null
  pixelRatioQuery?.removeEventListener('change', onPixelRatioChange)
  pixelRatioQuery = null
  if (resizeDebounce !== null) {
    clearTimeout(resizeDebounce)
    resizeDebounce = null
  }
  window.removeEventListener('panel:reconnect', onReconnectEvent)
  window.removeEventListener('panel:close', onCloseEvent)
  window.removeEventListener('rdp:fullscreen', onFullscreenEvent)
  window.removeEventListener('mouseup', onWindowMouseUp)
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('blur', onFocusOut)
  window.removeEventListener('focus', onFocusIn)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  clearConnectTimer()
  teardownClient(reason)
  credentials.dispose()
}

onBeforeUnmount(() => {
  // CloseSession is handled by TabBar/App on tab close; unmount/panel:close
  // tears the WASM client and listeners down cleanly (KeepAlive may defer
  // unmount indefinitely, so panel:close runs the same disposal eagerly).
  disposeComponent('component unmounted')
})

onDeactivated(onFocusOut)
onActivated(() => {
  if (disposed) return
  nextTick(() => {
    if (disposed) return
    if (status.value === 'connected' && document.hasFocus()) container.value?.focus()
    onContainerResize()
  })
})

watch(() => props.sessionId, (newId) => {
  if (newId && !currentSessionId.value) currentSessionId.value = newId
})

watch(status, value => {
  if (value === 'connected') {
    if (canAutoFocusDesktop()) focusDesktop()
    onFocusIn()
  } else {
    onFocusOut()
  }
}, { flush: 'post' })
watch(zoom, () => nextTick(() => {
  viewportEl.value?.scrollTo(0, 0)
  onContainerResize()
}))
// Pick up quality/resolution edits from the connection form; applies at the
// next (re)connect without yanking a live session. Read from the connection
// store, not props.config — the panel holds a snapshot taken at creation and
// never sees later edits.
const savedConnection = computed(() => {
  const id = props.config?.id
  return id ? connectionStore.connections.find(c => c.id === id) : undefined
})
const captureKeyboard = computed(() => savedConnection.value?.rdpKeyboardCapture ?? props.config?.rdpKeyboardCapture ?? true)
// Apply a saved capture change to the active session immediately: drop the
// current native capture (or just the attributes when it was off) and rebuild
// the focus state on the next tick without reconnecting.
watch(captureKeyboard, () => {
  if (!ownsRemoteKeyboard()) return
  onFocusOut()
  nextTick(() => {
    if (!disposed) onFocusIn()
  })
})
watch(() => savedConnection.value?.rdpQuality, (q) => {
  const next = normalizeRdpQuality(q)
  if (next !== activeQuality.value) activeQuality.value = next
}, { immediate: true })
watch(() => [savedConnection.value?.rdpFixedWidth, savedConnection.value?.rdpFixedHeight], () => {
  const next = seedResolutionChoice(savedConnection.value)
  if (next !== activeResolution.value) activeResolution.value = next
}, { immediate: true })
// Fit/stretch zoom is only offered for fixed/fullscreen resolutions —
// adaptive resolution already fills the pane, so those entries coerce to 100%.
watch(activeResolution, (mode) => {
  if (mode === 'adaptive' && (zoom.value === 'adaptive' || zoom.value === 'stretch')) zoom.value = 1
})
</script>

<style scoped>
.rdp-tab-content {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--bg-primary);
  position: relative;
  outline: none;
  --wails-draggable: no-drag;
  user-select: none;
  -webkit-user-select: none;
  -webkit-user-drag: none;
}
.rdp-viewport {
  flex: 1;
  min-width: 0;
  min-height: 0;
  position: relative;
  overflow: hidden;
  background: #000;
  /* Prevent WKWebView/touch browsers from claiming drags for scrolling or native drag. */
  touch-action: none;
  --wails-draggable: no-drag;
  user-select: none;
  -webkit-user-select: none;
  -webkit-user-drag: none;
}
.rdp-viewport.is-unscaled {
  display: flex;
  overflow: auto;
}
.rdp-area {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  object-position: center;
  --wails-draggable: no-drag;
  user-select: none;
  -webkit-user-select: none;
  -webkit-user-drag: none;
}
.rdp-area.is-adaptive {
  object-fit: fill;
}
.rdp-area.is-unscaled {
  position: relative;
  inset: auto;
  flex: none;
  width: auto;
  height: auto;
  max-width: none;
  max-height: none;
  margin: auto;
  object-fit: fill;
  image-rendering: pixelated;
}
.rdp-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  color: var(--text-muted);
  z-index: 10;
}
.rdp-error-text { color: var(--error); }
.rdp-error-detail { color: var(--text-muted); font-size: 0.8125rem; max-width: 30rem; text-align: center; word-break: break-word; }
.rdp-error-hint { color: var(--text-secondary); font-size: 0.8125rem; max-width: 36rem; text-align: center; word-break: break-word; }
.rdp-statusbar {
  height: 1.5rem;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0 0.75rem;
  background: var(--bg-elevated);
  color: var(--text-muted);
  font-size: 0.75rem;
  flex-shrink: 0;
  box-sizing: border-box;
  z-index: 5;
}
.rdp-statusbar-hidden { visibility: hidden; pointer-events: none; }
.rdp-quality-select {
  width: 5.5rem;
  --el-select-width: 5.5rem;
}
.rdp-statusbar .rdp-quality-select :deep(.el-select__wrapper) {
  min-height: 1.125rem;
  height: 1.125rem;
  padding: 0 0.25rem;
  font-size: 0.6875rem;
}
.rdp-status-spacer { flex: 1; }
.rdp-fullscreen-btn {
  border: 1px solid var(--border-default);
  background: transparent;
  color: var(--text-muted);
  font-size: 0.75rem;
  padding: 1px 0.625rem;
  border-radius: var(--radius-sm);
}
.rdp-fullscreen-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
</style>
