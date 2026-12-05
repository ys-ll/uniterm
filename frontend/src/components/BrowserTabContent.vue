<template>
  <div class="browser-tab" :data-panel-id="panelId">
    <!-- Toolbar: address bar + reload + open externally. The address bar
         follows the proxy-reported current URL of each finished document
         load, so it tracks in-frame navigations too. -->
    <div class="browser-toolbar">
      <button class="browser-btn" :disabled="histCounts.back === 0" :title="t('browser.back')" @click="goBack" @contextmenu.prevent="openHistoryMenu($event, 'back')">
        <ChevronLeft style="width: 0.9375rem; height: 0.9375rem" />
      </button>
      <button class="browser-btn" :disabled="histCounts.forward === 0" :title="t('browser.forward')" @click="goForward" @contextmenu.prevent="openHistoryMenu($event, 'forward')">
        <ChevronRight style="width: 0.9375rem; height: 0.9375rem" />
      </button>
      <button class="browser-btn" :title="t('browser.reload')" @click="reload">
        <span v-if="pageLoading" class="browser-spinner browser-spinner--btn"></span>
        <RotateCw v-else style="width: 0.9375rem; height: 0.9375rem" />
      </button>
      <input
        v-model="addressInput"
        class="browser-address"
        :placeholder="t('browser.addressPlaceholder')"
        spellcheck="false"
        @keydown.enter="navigate"
      />
      <button class="browser-btn" :title="t('browser.openExternal')" @click="openExternal">
        <ExternalLink style="width: 0.9375rem; height: 0.9375rem" />
      </button>
    </div>

    <!-- Content area: blank state, loading state, error card, or the
         proxied page. -->
    <div class="browser-body">
      <div v-if="state === 'blank'" class="browser-message">
        <Globe style="width: 1.5rem; height: 1.5rem" />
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
        @load="onFrameLoad"
      ></iframe>
      <!-- Loading overlay while the page itself is downloading. The proxy
           start spinner only covers the WebProxyStart round-trip; this covers
           the document fetch after the iframe is pointed at the page. It is
           interactive on purpose: the fresh document has not run the injected
           script yet, so a right-click would hit the WebView2 default menu —
           the overlay absorbs the events (and dismisses our menu) instead. -->
      <div v-if="state === 'ready' && pageLoading" class="browser-page-loading" @contextmenu.prevent @click="closeCtxMenu" @wheel="closeCtxMenu">
        <span class="browser-spinner"></span>
      </div>
    </div>

    <!-- In-page context menu. The proxied pages inject a script that
         suppresses the WebView2 default menu (whose "Refresh" would reload
         the whole app) and forwards the right-click position here via
         postMessage; this menu replaces it. -->
    <Menu ref="ctxMenuRef" v-model:visible="ctxMenuVisible">
      <MenuItem @click="onMenuBack">{{ t('browser.back') }}</MenuItem>
      <MenuItem @click="onMenuForward">{{ t('browser.forward') }}</MenuItem>
      <MenuItem @click="onMenuReload">{{ t('browser.reload') }}</MenuItem>
      <MenuItem @click="onMenuCopyLink">{{ t('browser.copyLink') }}</MenuItem>
      <MenuItem @click="onMenuOpenExternal">{{ t('browser.openExternal') }}</MenuItem>
    </Menu>

    <!-- Right-click on the back/forward buttons: the entries before / after
         the current position in the proxy's navigation stack, most recent
         first (real-browser behavior). Clicking one jumps straight there —
         the resulting document load snaps the stack position to that entry. -->
    <Menu ref="historyMenuRef" v-model:visible="historyMenuVisible">
      <MenuItem v-for="h in historyItems" :key="h.index" @click="jumpToHistory(h.index)">{{ h.uri }}</MenuItem>
    </Menu>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { ChevronLeft, ChevronRight, ExternalLink, Globe, RotateCw } from '@lucide/vue'
import { Browser, Clipboard, Events } from '@wailsio/runtime'
import { WebProxyHistory, WebProxyHistoryBack, WebProxyHistoryForward, WebProxyStart, WebProxyStop } from '../../bindings/github.com/ys-ll/uniterm/app'
import { usePanelStore } from '../stores/panelStore'
import { useTabStore } from '../stores/tabStore'
import type { ConnectionConfig } from '../types/session'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'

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
// True when THIS component started the proxy (vs inheriting a popup-source
// tab's proxy). Only the owner restarts it on origin changes; stopping is
// ref-counted across panels sharing the proxy (see releaseProxy).
const proxyOwned = ref(false)
// Initial state is 'blank', NOT 'starting': launch() guards on that value to
// dedupe concurrent starts, and an initial 'starting' would short-circuit the
// launch before WebProxyStart is ever called.
const state = ref<'blank' | 'starting' | 'ready' | 'error'>('blank')
const errorMessage = ref('')

const addressInput = ref('')
const frameSrc = ref('')
const frameKey = ref(0)
// The real origin the proxy currently maps to (address-bar display) and the
// proxy's own loopback origin (what the iframe actually points at). Keeping
// them apart avoids deriving the real URL from frameSrc, which would show
// http://127.0.0.1:<port> in the address bar.
const realOrigin = ref('')
const loopbackBase = ref('')

const frameRef = ref<HTMLIFrameElement | null>(null)

// In-page context menu (opened from the injected script's postMessage).
const ctxMenuVisible = ref(false)
const ctxMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// Back/forward button right-click jump lists (proxy navigation stack).
const historyMenuVisible = ref(false)
const historyMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const historyItems = ref<{ uri: string; index: number }[]>([])
// Per-direction entry counts for graying the buttons out when there is
// nowhere to go.
const histCounts = ref({ back: 0, forward: 0 })

function refreshHistCounts() {
  if (state.value !== 'ready' || !proxyId.value) {
    histCounts.value = { back: 0, forward: 0 }
    return
  }
  WebProxyHistory(proxyId.value)
    .then(([entries, pos]: [string[], number]) => {
      histCounts.value = {
        back: Math.max(0, pos),
        forward: Math.max(0, entries.length - 1 - Math.max(0, pos)),
      }
    })
    .catch(() => {})
}

async function openHistoryMenu(e: MouseEvent, dir: 'back' | 'forward') {
  if (state.value !== 'ready' || !proxyId.value) return
  const [entries, pos] = await WebProxyHistory(proxyId.value).catch(() => [[], -1] as [string[], number])
  const items: { uri: string; index: number }[] = []
  if (dir === 'back') {
    // most recent first, like a real browser's back-button menu
    for (let i = pos - 1; i >= 0; i--) items.push({ uri: realOrigin.value + entries[i], index: i })
  } else {
    for (let i = pos + 1; i < entries.length; i++) items.push({ uri: realOrigin.value + entries[i], index: i })
  }
  if (!items.length) return
  historyItems.value = items
  historyMenuRef.value?.openAt(e.clientX, e.clientY)
}

function jumpToHistory(index: number) {
  historyMenuVisible.value = false
  const uri = historyItems.value.find(h => h.index === index)?.uri
  if (!uri || state.value !== 'ready') return
  jumpToUri(uri)
}

function onFrameMessage(ev: MessageEvent) {
  const d = ev.data
  if (!d || d.source !== 'uniterm-webproxy') return
  // Only react to messages from this tab's own iframe window — every mounted
  // browser tab listens on the same window channel.
  if (frameRef.value && ev.source !== frameRef.value.contentWindow) return
  if (state.value !== 'ready' || !frameRef.value) return
  if (d.type === 'dismiss') {
    // Click / wheel inside the page: the app document never sees iframe
    // events, so the injected script reports them to close the menu like a
    // real browser's (outside-click / scroll dismisses).
    if (ctxMenuVisible.value) closeCtxMenu()
    return
  }
  if (d.type === 'storage') {
    // Snapshot reply for openProxiedTab's handoff capture — handled by the
    // dedicated listener in requestStorageSnapshot.
    return
  }
  if (d.type === 'open') {
    openProxiedTab(String(d.href || ''), String(d.path || ''))
    return
  }
  if (d.type === 'spa') {
    applySpaUrl(String(d.path || ''))
    return
  }
  const rect = frameRef.value.getBoundingClientRect()
  ctxMenuRef.value?.openAt(rect.left + (Number(d.x) || 0), rect.top + (Number(d.y) || 0))
}

// SPA client-side routing (pushState/replaceState/popstate/hashchange) never
// produces a network request, so the proxy cannot see it — the injected
// script reports it instead. Address bar and panel tracking follow.
function applySpaUrl(path: string) {
  if (!path || !path.startsWith('/')) return
  addressInput.value = realOrigin.value + path
  const panel = panelStore.panels.get(props.panelId)
  if (panel) panel.webCurrentUrl = realOrigin.value + path
}

// Ask the SOURCE page (this tab's iframe) for its localStorage/sessionStorage
// snapshot so a popup on a fresh origin can inherit the site session. The
// injected script answers via postMessage; timeout guards against pages
// where the script is not live.
function requestStorageSnapshot(): Promise<{ local: Record<string, string>; session: Record<string, string> } | null> {
  return new Promise((resolve) => {
    const frame = frameRef.value
    if (!frame?.contentWindow) {
      resolve(null)
      return
    }
    const onResp = (ev: MessageEvent) => {
      const d = ev.data
      if (!d || d.source !== 'uniterm-webproxy' || d.type !== 'storage') return
      if (frame.contentWindow && ev.source !== frame.contentWindow) return
      clearTimeout(timer)
      window.removeEventListener('message', onResp)
      resolve({ local: d.local || {}, session: d.session || {} })
    }
    const timer = setTimeout(() => {
      window.removeEventListener('message', onResp)
      resolve(null)
    }, 500)
    window.addEventListener('message', onResp)
    frame.contentWindow.postMessage({ source: 'uniterm-webproxy-ctl', action: 'export-storage' }, '*')
  })
}

// A page inside the iframe asked for a new window (target=_blank link or
// window.open, intercepted by the injected script). Open it as a new in-app
// web tab. Same-origin popups share the source tab's running proxy (same
// cookies + localStorage → no second login); CROSS-ORIGIN popups (e.g. a BMC
// KVM console handing off to its media server host) carry their own absolute
// URL in href and get a fresh proxy targeting that origin — plus a storage
// handoff so the site session survives the origin change.
async function openProxiedTab(href: string, path: string) {
  let current = ''
  try {
    current = new URL(addressInput.value).origin
  } catch {
    current = ''
  }
  if (!current && props.config?.host) {
    try {
      current = new URL(props.config.host).origin
    } catch {
      current = ''
    }
  }
  if (!current) {
    return
  }
  let url: string
  let loopbackOrigin = ''
  let inherit = false
  if (loopbackBase.value) {
    try {
      loopbackOrigin = new URL(loopbackBase.value).origin
    } catch {
      loopbackOrigin = ''
    }
  }
  try {
    const target = new URL(href)
    if (target.origin === loopbackOrigin) {
      // The site opened a popup on ITS OWN loopback origin (e.g. a BMC KVM
      // console calling window.open(getHost()+"/viewer.html")). Inherit the
      // running proxy UNCONDITIONALLY: same port = same localStorage = the
      // console's session keys (sid/garc/...) are visible to the popup —
      // this sharing is exactly what makes appliance popups work.
      inherit = true
      // The child's config URL uses the real origin (display + re-launch);
      // the child's iframe keeps pointing at the inherited loopback origin.
      url = current + path
    } else {
      // Cross-origin popup: use the absolute URL as-is (the page navigated
      // to another real host — e.g. a BMC's media server).
      url = target.href
    }
  } catch {
    return
  }
  const config = props.config ? { ...props.config, host: url } : null
  const title = new URL(url).host
  try {
    // Capture the source page's storage snapshot BEFORE creating the popup —
    // cross-origin popups start on a fresh origin and the site's session
    // (localStorage keys like sid/username) lives only in the source origin.
    const handoff = inherit ? null : await requestStorageSnapshot()
    const newPanel = panelStore.createPanel(config, 'web')
    // Popup tabs share the source tab's running proxy: same loopback origin
    // = same cookies + localStorage, so the site's session carries over and
    // the popup needs no second login. Cross-origin popups inherit nothing —
    // the child launches its own proxy for the new origin, with the source
    // page's storage handed over via the one-shot HTML injection. (The proxy
    // is stopped by the last panel referencing it — see releaseProxy.)
    const srcPanel = panelStore.panels.get(props.panelId)
    if (inherit && srcPanel?.webProxyId && srcPanel?.webProxyLocalUrl) {
      newPanel.webProxyId = srcPanel.webProxyId
      newPanel.webProxyLocalUrl = srcPanel.webProxyLocalUrl
    } else if (handoff) {
      newPanel.webStorageHandoff = handoff
    }
    panelStore.updateTitle(newPanel.id, title)
    const afterTabId = panelStore.panels.get(props.panelId)?.tabId
    const newTab = tabStore.createTab('web', title, newPanel.id, undefined, afterTabId)
    panelStore.movePanelToTab(newPanel.id, newTab.id)
  } catch (e) {
  }
}

function closeCtxMenu() {
  ctxMenuVisible.value = false
}

function onMenuBack() {
  closeCtxMenu()
  goBack()
}

function onMenuForward() {
  closeCtxMenu()
  goForward()
}

function onMenuReload() {
  closeCtxMenu()
  reload()
}

function onMenuCopyLink() {
  closeCtxMenu()
  Clipboard.SetText(addressInput.value).catch(() => {})
}

function onMenuOpenExternal() {
  closeCtxMenu()
  openExternal()
}
// True from the moment the iframe is re-pointed until its `load` event fires.
// Cross-origin iframes expose no content, but the `load` event itself still
// fires on the element, which is enough to bracket the document fetch.
const pageLoading = ref(false)

function onFrameLoad() {
  pageLoading.value = false
}

// Resolve the typed address to a URL; bare hosts get https assumed.
function parseTarget(raw: string): URL | null {
  try {
    return new URL(raw.includes('://') ? raw : `https://${raw}`)
  } catch {
    return null
  }
}

// The URL part that rides on the proxied path: pathname + query + fragment.
// The fragment MUST be kept — SPA appliances (the BMC's KVM console among
// them) route on hash URLs, and dropping it makes the popup land on the
// site's home page.
function pathOf(u: URL): string {
  return u.pathname + u.search + u.hash
}

// Start a proxy at the given address and load it in the iframe. storageLocal
// /storageSession, when set, hand the source page's storage snapshot to the
// backend for one-shot injection into the first HTML response (popup tabs on
// a fresh origin).
async function launch(raw: string, storageLocal?: Record<string, string>, storageSession?: Record<string, string>) {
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
      storageLocal,
      storageSession,
    )
    proxyId.value = info.id
    proxyOwned.value = true
    // Publish the proxy ID on the panel so tab duplication can fetch the
    // URL this tab is currently viewing (WebProxyCurrentURL) and popup tabs
    // can share this proxy (same origin → shared session state).
    const panel = panelStore.panels.get(props.panelId)
    if (panel) {
      panel.webProxyId = info.id
      panel.webProxyLocalUrl = info.url.replace(/\/$/, '')
    }
    addressInput.value = next.origin + pathOf(next)
    realOrigin.value = next.origin
    // The proxy maps paths 1:1, so the first load opens the entry page,
    // not the bare origin.
    loopbackBase.value = info.url.replace(/\/$/, '')
    frameSrc.value = loopbackBase.value + pathOf(next)
    pageLoading.value = true
    state.value = 'ready'
    panelStore.updateStatus(props.panelId, 'connected')
    refreshHistCounts()
  } catch (e: unknown) {
    state.value = 'error'
    errorMessage.value = String((e as Error)?.message || e)
    panelStore.updateStatus(props.panelId, 'error')
  }
}

async function startProxy() {
  // Popup tabs inherit the source tab's RUNNING proxy: same loopback port =
  // same cookies + localStorage (appliance apps keep their session in
  // port-scoped localStorage), so the popup needs no second login.
  const panel = panelStore.panels.get(props.panelId)
  if (panel?.webProxyId && panel?.webProxyLocalUrl) {
    proxyId.value = panel.webProxyId
    loopbackBase.value = panel.webProxyLocalUrl
    proxyOwned.value = false
    const next = props.config?.host?.trim() ? parseTarget(props.config.host.trim()) : null
    if (next) {
      realOrigin.value = next.origin
      addressInput.value = next.origin + pathOf(next)
      frameSrc.value = loopbackBase.value + pathOf(next)
    } else {
      frameSrc.value = loopbackBase.value + '/'
    }
    pageLoading.value = true
    state.value = 'ready'
    panelStore.updateStatus(props.panelId, 'connected')
    refreshHistCounts()
    return
  }
  // Cross-origin popups: hand the storage snapshot to the backend so the
  // proxy injects it into the popup's FIRST HTML response (synchronously in
  // <head>, before any site script reads it) — a postMessage handoff loses
  // the race against viewer.min.js's boot-time sessionStorage read.
  const handoff = panel?.webStorageHandoff
  let storageLocal: Record<string, string> | undefined
  let storageSession: Record<string, string> | undefined
  if (handoff) {
    storageLocal = handoff.local
    storageSession = handoff.session
    panel.webStorageHandoff = undefined
  }
  // Connections saved without a URL stay blank until the user types an
  // address; navigate() launches the proxy on first use. The URL lives in
  // the shared host field (form label "URL").
  if (props.config?.host?.trim()) await launch(props.config.host.trim(), storageLocal, storageSession)
  else state.value = 'blank'
}

function reload() {
  if (state.value !== 'ready') return
  pageLoading.value = true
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
  // uri is a path?query on the currently proxied origin. The iframe keeps
  // pointing at the loopback origin; the address bar shows the real one.
  const loopback = loopbackBase.value || (() => { try { return new URL(frameSrc.value).origin } catch { return '' } })()
  if (!loopback) return
  frameSrc.value = loopback + uri
  frameKey.value++
  pageLoading.value = true
  addressInput.value = realOrigin.value + uri
}

// Address-bar navigation. From the blank state (or after an error) this
// launches the proxy at the typed address. With a proxy already running:
// same origin → swap the iframe path; a new origin restarts the proxy on a
// fresh loopback port. Re-pointing a shared proxy (the old WebProxyRetarget
// approach) made every site ride the same 127.0.0.1 origin: Chromium's HTTP
// cache, cookies and service workers are scoped per origin, so a later site
// could get the previous site's cached document for the identical loopback
// URL (observed: typed a third URL and got the second site's page served
// from cache, without a single request reaching the proxy). A new port is a
// new origin and all of that starts clean; the cost is re-dialing the SSH
// chain on an explicit navigation.
async function navigate() {
  const raw = addressInput.value.trim()
  if (!raw) return
  if (!proxyId.value) {
    await launch(raw)
    return
  }
  const next = parseTarget(raw)
  if (!next) return
  // Same origin as the running proxy → swap the iframe path in place (cache
  // within one proxied site is safe); anything else restarts the proxy on a
  // fresh port.
  if (next.origin === realOrigin.value && loopbackBase.value) {
    frameSrc.value = loopbackBase.value + pathOf(next)
    frameKey.value++
    pageLoading.value = true
    addressInput.value = next.origin + pathOf(next)
    return
  }
  // New origin: detach the current proxy (stopped only if this panel is the
  // last user — popup tabs may share it) and launch a fresh one.
  detachProxy()
  await launch(raw)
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

// Stop the proxy unless other panels still reference it — popup tabs share
// the source tab's proxy, so the last user stops it.
function releaseProxy(id: string) {
  if (!id) return
  for (const [pid, p] of panelStore.panels) {
    if (pid !== props.panelId && p.webProxyId === id) return
  }
  WebProxyStop(id).catch(() => {})
}

function detachProxy() {
  const id = proxyId.value
  proxyId.value = ''
  const panel = panelStore.panels.get(props.panelId)
  if (panel) {
    panel.webProxyId = undefined
    panel.webProxyLocalUrl = undefined
  }
  releaseProxy(id)
}

// Safety net: if this tab is closed while pruning skips onUnmounted, stop the
// proxy the moment the tab disappears from the store.

// Wails event unsubscriber for the page channel (set in onMounted).
let unsubTitle: (() => void) | undefined

const stopWatch = watch(
  () => {
    const panel = panelStore.panels.get(props.panelId)
    const tabId = panel?.tabId
    return tabId ? tabStore.tabs.some(tb => tb.id === tabId) : false
  },
  exists => {
    if (!exists && proxyId.value) {
      detachProxy()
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
  // The proxy forwards each loaded document's <title> and full URL; follow
  // the former in the tab label and the latter in the toolbar address bar
  // (real-browser behavior). The iframe is cross-origin, so this event is
  // the only channel either can travel through.
  unsubTitle = Events.On('webproxy:page', (ev: any) => {
    const payload = ev?.data ?? ev
    if (!payload || payload.id !== proxyId.value || state.value !== 'ready') return
    if (payload.url) {
      addressInput.value = String(payload.url)
      const panel = panelStore.panels.get(props.panelId)
      if (panel) panel.webCurrentUrl = String(payload.url)
    }
    if (payload.title) {
      const tabId = panelStore.panels.get(props.panelId)?.tabId
      if (tabId) tabStore.renameTab(tabId, String(payload.title))
    }
    refreshHistCounts()
  })
  window.addEventListener('message', onFrameMessage)
  startProxy()
})

onUnmounted(() => {
  unsubTitle?.()
  window.removeEventListener('message', onFrameMessage)
  stopWatch()
  if (proxyId.value) {
    detachProxy()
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

.browser-btn:disabled {
  opacity: 0.4;
  cursor: default;
}

.browser-btn:disabled:hover {
  background: transparent;
  color: var(--text-secondary, #aaa);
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

/* Overlay while the proxied page is downloading; translucent so the white
   iframe stays visible behind the spinner. Interactive (see template): it
   shields the fresh document until the injected script is live. */
.browser-page-loading {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(255, 255, 255, 0.6);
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

/* Toolbar-sized spinner shown in place of the reload icon while loading. */
.browser-spinner--btn {
  width: 0.9375rem;
  height: 0.9375rem;
  border-width: 1.5px;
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
