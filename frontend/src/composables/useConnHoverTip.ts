import { ref, computed, type ComponentPublicInstance, type Ref } from 'vue'
import { useConnectionStore } from '../stores/connectionStore'
import { useIdentityStore } from '../stores/identityStore'
import { useI18n } from '../i18n'
import { CONNECTION_TYPES, jdbcPluginLabel } from '../utils/connectionTypes'
import { getShellLabel as getShellLabelBase } from '../utils/shellLabel'
import type { ConnectionConfig } from '../types/session'

// ── Connection hover-details tooltip (issue #1732, extended to the start
// page) ── One module-level singleton shared by every consumer view: the
// list delegates mouseover and looks rows up via their data-conn-id
// attribute, so hundreds of rows share one tooltip instead of each mounting
// one. Rendering itself is ConnHoverTip.vue (teleported to <body>).

const tipConn = ref<ConnectionConfig | null>(null)
const tipVisible = ref(false)
const tipX = ref(0)
const tipY = ref(0)
const tipEl = ref<HTMLElement | null>(null)
let tipTimer: ReturnType<typeof setTimeout> | null = null
let tipConnId: string | null = null
let trackingMouse = false

function onWindowMouseMove(e: MouseEvent) {
  tipX.value = e.clientX + 14
  tipY.value = e.clientY + 16
}

function startTrackingMouse() {
  if (trackingMouse) return
  window.addEventListener('mousemove', onWindowMouseMove)
  trackingMouse = true
}

function stopTrackingMouse() {
  if (!trackingMouse) return
  window.removeEventListener('mousemove', onWindowMouseMove)
  trackingMouse = false
}

export function setConnHoverTipEl(el: Element | ComponentPublicInstance | null) {
  tipEl.value = el instanceof HTMLElement ? el : null
}

export function hideConnTip() {
  if (tipTimer) { clearTimeout(tipTimer); tipTimer = null }
  stopTrackingMouse()
  tipVisible.value = false
  tipConn.value = null
  tipConnId = null
}

function getShellLabel(path: string): string {
  // Same labels as the start-page dropdown, connection form and settings,
  // including the Cygwin/MSYS2 bash.exe disambiguation.
  return getShellLabelBase(path, 'Local')
}

export function useConnHoverTip(options: { suppressedId?: Ref<string | null> } = {}) {
  const connectionStore = useConnectionStore()
  const { t } = useI18n()

  function onMouseOver(e: MouseEvent) {
    const target = e.target as HTMLElement
    const row = target.closest?.('[data-conn-id]') as HTMLElement | null
    if (!row) { hideConnTip(); return }
    const id = row.dataset.connId
    // Re-entering children of the same row keeps the pending/visible tooltip.
    if (!id || id === tipConnId) return
    hideConnTip()
    // No tooltip while the row is being renamed in place.
    if (options.suppressedId?.value === id) return
    const conn = connectionStore.connections.find(c => c.id === id)
    if (!conn) return
    tipConnId = id
    tipConn.value = conn
    tipX.value = e.clientX + 14
    tipY.value = e.clientY + 16
    startTrackingMouse()
    tipTimer = setTimeout(() => { tipVisible.value = true }, 450)
  }

  function tipTypeLabel(c: ConnectionConfig): string {
    if (c.type === 'database') {
      // JDBC plugin connections ("jdbc_<id>") display the user-chosen plugin
      // name, not the raw dbType.
      if (c.dbType?.startsWith('jdbc_')) return jdbcPluginLabel(c.dbType) ?? c.dbType
      // Database flavors show the registry's display name ("MySQL"), the same
      // label the type-filter menu uses — not the raw dbType ("mysql").
      const entry = c.dbType ? CONNECTION_TYPES.find(i => i.type === 'database' && i.dbType === c.dbType) : undefined
      if (entry) return (entry.labelKey ? t(entry.labelKey) : undefined) ?? entry.label
      return c.dbType || c.type
    }
    if (c.type === 'container') {
      // Same for container runtimes: registry display name ("Docker"), with
      // the JDBC-style plugin registry absent here — fall back to raw value.
      const entry = c.containerRuntime ? CONNECTION_TYPES.find(i => i.type === 'container' && i.containerRuntime === c.containerRuntime) : undefined
      if (entry) return (entry.labelKey ? t(entry.labelKey) : undefined) ?? entry.label
      return c.containerRuntime || c.type
    }
    const entry = CONNECTION_TYPES.find(i => i.type === c.type)
    return (entry?.labelKey ? t(entry.labelKey) : undefined) ?? entry?.label ?? c.type
  }

  const tipType = computed(() => (tipConn.value ? tipTypeLabel(tipConn.value) : ''))
  const tipHost = computed(() => {
    const c = tipConn.value
    if (!c) return ''
    if (c.type === 'local' || c.type === 'wsl') return c.shellPath ? getShellLabel(c.shellPath) : c.host
    return c.host
  })
  // Port gets its own row (issue #1717 #1); shell-type connections carry a
  // meaningless 0, and URL-hosted types (webdav/s3/web) carry their port inside
  // the URL (a leftover default like 22 would be misleading here).
  const URL_HOSTED_TYPES = ['webdav', 's3', 'web']
  const tipPort = computed(() => {
    const c = tipConn.value
    if (!c) return ''
    if (URL_HOSTED_TYPES.includes(c.type)) return ''
    return c.port ? String(c.port) : ''
  })
  const tipUser = computed(() => {
    const c = tipConn.value
    if (!c) return ''
    // Identity connections keep user empty; resolve the display name like the
    // row subtitle does.
    if (!c.user && c.authType === 'identity' && c.identityId) {
      return useIdentityStore().identities.find(i => i.id === c.identityId)?.username || ''
    }
    return c.user
  })
  // Keep the tooltip next to the cursor and clamp against its measured size
  // so it never jumps away from the pointer near the window edges.
  const tipStyle = computed(() => {
    const w = tipEl.value?.offsetWidth || 336
    const h = tipEl.value?.offsetHeight || 190
    return {
      left: Math.max(0, Math.min(tipX.value, window.innerWidth - w)) + 'px',
      top: Math.max(0, Math.min(tipY.value, window.innerHeight - h)) + 'px',
    }
  })

  return { tipConn, tipVisible, tipStyle, tipType, tipHost, tipPort, tipUser, onMouseOver, hideConnTip }
}
