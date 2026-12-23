<template>
  <HostKeyChangedDialogContent
    v-if="current"
    :request="current"
    :accepting="accepting"
    @cancel="closeCurrent"
    @accept="onAccept"
  />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, onMounted, onBeforeUnmount } from 'vue'
import { Events } from '@wailsio/runtime'
import { useI18n } from '../i18n'
import { AcceptHostKeyChange, AcceptHostKeyOnce } from '../../bindings/github.com/ys-ll/uniterm/app'
import { msg } from '../services/message'

// Global host key change dialog. The backend emits session:hostkey-changed
// whenever a TOFU-verified SSH connection rejects a changed server key; this
// singleton queues the events and walks the user through each one. The user
// can save the new key (and reconnect), connect once without saving it
// (a one-shot bypass without saving it), or cancel.

const HostKeyChangedDialogContent = defineAsyncComponent(() => import('./HostKeyChangedDialogContent.vue'))

interface HostKeyChange {
  host: string
  port: string
  sessionId?: string
  panelId?: string
  keyType: string
  oldFp: string
  newFp: string
  newKeyB64: string
}

const { t } = useI18n()

const accepting = ref<'' | 'save' | 'once'>('')
const queue = ref<HostKeyChange[]>([])
const current = computed(() => queue.value[0] ?? null)

let unlisten: (() => void) | null = null

function onEvent(ev: any) {
  const d = ev?.data
  if (!d?.host || !d?.newFp) return
  queue.value.push({
    host: String(d.host),
    port: String(d.port ?? '22'),
    sessionId: d.sessionId ? String(d.sessionId) : undefined,
    panelId: d.panelId ? String(d.panelId) : undefined,
    keyType: String(d.keyType ?? ''),
    oldFp: String(d.oldFp ?? ''),
    newFp: String(d.newFp ?? ''),
    newKeyB64: String(d.newKeyB64 ?? ''),
  })
}

function closeCurrent() {
  queue.value.shift()
}

async function onAccept(mode: 'save' | 'once') {
  const c = current.value
  if (!c || accepting.value) return
  accepting.value = mode
  try {
    if (mode === 'save') {
      await AcceptHostKeyChange(c.host, c.keyType, c.newKeyB64, Number(c.port) || 22)
    } else {
      await AcceptHostKeyOnce(c.host, c.keyType, c.newKeyB64, Number(c.port) || 22)
    }
  } catch (e: any) {
    msg.error(`${t('session.hostKeyAcceptFailed')}: ${e?.message ?? e}`)
    accepting.value = ''
    return
  }
  accepting.value = ''
  // Reconnect the panel that hit the change (terminal sessions register
  // their panel binding; tunnels and background dials have no panel here).
  if (c.panelId) {
    window.dispatchEvent(new CustomEvent('panel:reconnect', { detail: { panelId: c.panelId } }))
  }
  closeCurrent()
}

onMounted(() => {
  unlisten = Events.On('session:hostkey-changed', onEvent)
})

onBeforeUnmount(() => {
  unlisten?.()
})
</script>
