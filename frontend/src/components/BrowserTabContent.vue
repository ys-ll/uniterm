<template>
  <div class="browser-tab" :data-panel-id="panelId">
    <!-- Toolbar: address bar + reload + open externally. The address shows
         the entry URL; the iframe is cross-origin, so in-frame navigations
         can't be observed. -->
    <div class="browser-toolbar">
      <button class="browser-btn" :title="t('browser.back')" @click="goBack">
        <ChevronLeft :size="'0.9375rem'" />
      </button>
      <button class="browser-btn" :title="t('browser.forward')" @click="goForward">
        <ChevronRight :size="'0.9375rem'" />
      </button>
      <button class="browser-btn" :title="t('browser.reload')" @click="reload">
        <RotateCw :size="'0.9375rem'" />
      </button>
      <input
        v-model="addressInput"
        class="browser-address"
        :placeholder="t('browser.addressPlaceholder')"
        spellcheck="false"
        @keydown.enter="navigate"
      />
      <button class="browser-btn" :title="t('browser.openExternal')" @click="openExternal">
        <ExternalLink :size="'0.9375rem'" />
      </button>
    </div>

    <!-- Content area: blank state, loading state, error card, or the
         proxied page. -->
    <div class="browser-body">
      <div v-if="state === 'blank'" class="browser-message">
        <Globe :size="'1.5rem'" />
        <span>{{ t('browser.blank') }}</span>
      </div>
      <div v-else-if="state === 'starting'" class="browser-message">
        <span class="browser-spinner"></span>
        <span>{{ t('browser.starting') }}</span>
      </div>
      <div v-else-if="state === 'error'" class="browser-message error">
        <span>{{ errorMessage }}</span>
        <button class="browser-retry" @click="startProxy">{{ t('browser.retry') }}</button>
      </div>
      <iframe
        v-else
        :key="frameKey"
        ref="frameRef"
        class="browser-frame"
        :src="frameSrc"
        allow="clipboard-read; clipboard-write; fullscreen"
      ></iframe>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { ChevronLeft, ChevronRight, ExternalLink, Globe, RotateCw } from '@lucide/vue'
import { Browser, Events } from '@wailsio/runtime'
import { WebProxyHistoryBack, WebProxyHistoryForward, WebProxyStart, WebProxyStop, WebProxyRetarget } from '../../bindings/github.com/ys-ll/uniterm/app'
import { usePanelStore } from '../stores/panelStore'
import { useTabStore } from '../stores/tabStore'
import type { ConnectionConfig } from '../types/session'

const props = defineProps<{
  panelId: string
  config: ConnectionConfig | null
}>()

const { t } = useI18n()
const panelStore = usePanelStore()
const tabStore = useTabStore()

// Proxy lifecycle: started once on mount, stopped when the tab closes. The
// component instance is mounted permanently for the life of the tab (App.vue
// renders browser tabs outside the KeepAlive switch and toggles them with
// v-show — re-inserting an iframe into the DOM would reload the page), so
// the proxied page and its login session survive tab switches.
const proxyId = ref('')
// Initial state is 'blank', NOT 'starting': launch() guards on that value to
// dedupe concurrent starts, and an initial 'starting' would short-circuit the
// launch before WebProxyStart is ever called.
const state = ref<'blank' | 'starting' | 'ready' | 'error'>('blank')
const errorMessage = ref('')

const addressInput = ref('')
const frameSrc = ref('')
const frameKey = ref(0)

// Resolve the typed address to a URL; bare hosts get https assumed.
function parseTarget(raw: string): URL | null {
  try {
    return new URL(raw.includes('://') ? raw : `https://${raw}`)
  } catch {
    return null
  }
}

// Start a proxy at the given address and load it in the iframe.
async function launch(raw: string) {
  if (state.value === 'starting') return
  const next = parseTarget(raw)
  if (!next) return
  state.value = 'starting'
  errorMessage.value = ''
  try {
    const info = await WebProxyStart(
      next.origin,
      props.config?.tunnelSSHConnId || '',
      props.config?.proxyId || '',
      !!props.config?.webInsecureTls,
    )
    proxyId.value = info.id
    addressInput.value = next.origin + next.pathname + next.search
    // The proxy maps paths 1:1, so the first load opens the entry page,
    // not the bare origin.
    frameSrc.value = info.url.replace(/\/$/, '') + next.pathname + next.search
    state.value = 'ready'
    panelStore.updateStatus(props.panelId, 'connected')
  } catch (e: unknown) {
    state.value = 'error'
    errorMessage.value = String((e as Error)?.message || e)
    panelStore.updateStatus(props.panelId, 'error')
  }
}

async function startProxy() {
  // Connections saved without a URL stay blank until the user types an
  // address; navigate() launches the proxy on first use.
  if (props.config?.webUrl?.trim()) await launch(props.config.webUrl.trim())
  else state.value = 'blank'
}

function reload() {
  if (state.value !== 'ready') return
  frameKey.value++
}

// Back/forward over the proxy-recorded document history. The iframe is
// cross-origin, so in-frame navigations are only visible to the proxy; these
// return the target request URI and the iframe is re-pointed at it. Empty
// result = already at the end of the stack.
async function goBack() {
  if (state.value !== 'ready' || !proxyId.value) return
  const uri = await WebProxyHistoryBack(proxyId.value).catch(() => '')
  if (!uri) return
  await jumpToUri(uri)
}

async function goForward() {
  if (state.value !== 'ready' || !proxyId.value) return
  const uri = await WebProxyHistoryForward(proxyId.value).catch(() => '')
  if (!uri) return
  await jumpToUri(uri)
}

async function jumpToUri(uri: string) {
  try {
    const base = new URL(frameSrc.value)
    frameSrc.value = base.origin + uri
    frameKey.value++
    addressInput.value = base.origin + uri
  } catch {
    // frameSrc not parseable yet; nothing sensible to do.
  }
}

// Address-bar navigation. From the blank state (or after an error) this
// launches the proxy at the typed address. With a proxy already running:
// same origin → swap the iframe path; a new origin goes through
// WebProxyRetarget, which re-points the shared dialer.
async function navigate() {
  const raw = addressInput.value.trim()
  if (!raw) return
  if (!proxyId.value) {
    await launch(raw)
    return
  }
  const next = parseTarget(raw)
  if (!next) return
  try {
    const base = new URL(frameSrc.value)
    if (next.origin === base.origin) {
      frameSrc.value = base.origin + next.pathname + next.search
      frameKey.value++
      addressInput.value = next.origin + next.pathname + next.search
      return
    }
  } catch {
    // fall through to retarget
  }
  try {
    await WebProxyRetarget(proxyId.value, next.origin)
    // localURL origin unchanged — only the mapping moved.
    const base = new URL(frameSrc.value)
    frameSrc.value = base.origin + next.pathname + next.search
    frameKey.value++
    addressInput.value = next.origin + next.pathname + next.search
  } catch (e: unknown) {
    errorMessage.value = String((e as Error)?.message || e)
  }
}

async function openExternal() {
  const raw = addressInput.value.trim()
  if (!raw) return
  try {
    await Browser.OpenURL(raw.includes('://') ? raw : `https://${raw}`)
  } catch {
    // Desktop-only API; no-op surface in constrained environments.
  }
}

// Safety net: if this tab is closed while pruning skips onUnmounted, stop the
// proxy the moment the tab disappears from the store.

// Wails event unsubscriber for the page-title channel (set in onMounted).
let unsubTitle: (() => void) | undefined

const stopWatch = watch(
  () => {
    const panel = panelStore.panels.get(props.panelId)
    const tabId = panel?.tabId
    return tabId ? tabStore.tabs.some(tb => tb.id === tabId) : false
  },
  exists => {
    if (!exists && proxyId.value) {
      WebProxyStop(proxyId.value).catch(() => {})
      proxyId.value = ''
    }
  },
)

onMounted(() => {
  // Without an SSH tunnel there is nothing to "connect": the tab is usable
  // as soon as it exists (blank page or direct proxy). With a tunnel the
  // status flips to connected once the first proxy launch succeeded.
  if (!props.config?.tunnelSSHConnId) {
    panelStore.updateStatus(props.panelId, 'connected')
  }
  // The proxy forwards each loaded document's <title>; follow it in the tab
  // label (real-browser behavior). The iframe is cross-origin, so this is
  // the only channel the title can travel through.
  unsubTitle = Events.On('webproxy:title', (ev: any) => {
    const payload = ev?.data ?? ev
    if (!payload || payload.id !== proxyId.value || state.value !== 'ready') return
    const tabId = panelStore.panels.get(props.panelId)?.tabId
    if (tabId) tabStore.renameTab(tabId, String(payload.title))
  })
  startProxy()
})

onUnmounted(() => {
  unsubTitle?.()
  stopWatch()
  if (proxyId.value) {
    WebProxyStop(proxyId.value).catch(() => {})
    proxyId.value = ''
    panelStore.updateStatus(props.panelId, 'disconnected')
  }
})
</script>

<style scoped>
.browser-tab {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--bg-primary, #1e1e1e);
}

.browser-toolbar {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.25rem 0.5rem;
  border-bottom: 1px solid var(--border-color, #333);
  background: var(--bg-secondary, #252526);
  flex-shrink: 0;
}

.browser-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
  border: none;
  border-radius: 0.25rem;
  background: transparent;
  color: var(--text-secondary, #aaa);
  cursor: pointer;
  flex-shrink: 0;
}

.browser-btn:hover {
  background: var(--bg-hover, #3c3c3c);
  color: var(--text-primary, #ddd);
}

.browser-address {
  flex: 1;
  min-width: 0;
  height: 1.75rem;
  padding: 0 0.625rem;
  border: 1px solid var(--border-color, #333);
  border-radius: 0.25rem;
  background: var(--bg-primary, #1e1e1e);
  color: var(--text-primary, #ddd);
  font-size: 0.8125rem;
  outline: none;
}

.browser-address:focus {
  border-color: var(--accent-color, #007acc);
}

.browser-body {
  flex: 1;
  min-height: 0;
  position: relative;
}

.browser-frame {
  width: 100%;
  height: 100%;
  border: none;
  background: #fff;
}

.browser-message {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  color: var(--text-secondary, #999);
  font-size: 0.875rem;
}

.browser-message.error {
  color: var(--error-color, #f14c4c);
}

.browser-spinner {
  width: 1.25rem;
  height: 1.25rem;
  border: 2px solid var(--border-color, #444);
  border-top-color: var(--accent-color, #007acc);
  border-radius: 50%;
  animation: browser-spin 0.8s linear infinite;
}

@keyframes browser-spin {
  to { transform: rotate(360deg); }
}

.browser-retry {
  padding: 0.25rem 1rem;
  border: 1px solid var(--border-color, #444);
  border-radius: 0.25rem;
  background: transparent;
  color: var(--text-primary, #ddd);
  cursor: pointer;
}

.browser-retry:hover {
  background: var(--bg-hover, #3c3c3c);
}
</style>
