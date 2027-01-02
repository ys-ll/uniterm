<template>
  <App v-if="started" />
  <AppLockSetupDialog v-if="setupRequested" />
  <dialog id="lock-screen" ref="screen" aria-labelledby="lock-title" @cancel.prevent>
    <!-- AppHeader teleports its controls here during a running session. At
         startup the rest of the workspace stays unmounted until unlock. -->
    <div id="lock-window-controls" :class="{ mac: platform === 'darwin' }">
      <StartupWindowControls v-if="!started && !lockState.systemTitleBar && (lockState.locked || unavailable)"
        :platform="platform" />
    </div>
    <form @submit.prevent="unlock">
      <LockKeyhole :size="30" />
      <h2 id="lock-title">uniTerm</h2>
      <template v-if="unavailable">
        <button type="button" @click="check">{{ t('appLock.retry') }}</button>
      </template>
      <template v-else>
        <input ref="field" v-model="password" type="password" autocomplete="off" autofocus
          :aria-label="passwordLabel" :placeholder="passwordLabel" required />
        <label v-if="lockState.startup">
          <input v-model="trust" type="checkbox" /> {{ t('appLock.trust') }}
        </label>
        <span v-if="error" role="alert">{{ error }}</span>
        <button :disabled="busy">{{ t('unlock.confirm') }}</button>
      </template>
      <button v-if="!started" class="quit" type="button" @click="QuitApp()">{{ t('unlock.quit') }}</button>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { defineAsyncComponent, ref, onMounted, onUnmounted, watch, computed } from 'vue'
import { Events } from '@wailsio/runtime'
import { LockKeyhole } from '@lucide/vue'
import { QuitApp, UnlockApp } from '../bindings/github.com/ys-ll/uniterm/app'
import App from './App.vue'
import StartupWindowControls from './components/StartupWindowControls.vue'
import { t } from './i18n'
import { detectPlatformSync, isMobilePlatform } from './utils/platform'
import { isWebServerMode } from './services/webSftpBridge'
import { useSettingsStore } from './stores/settingsStore'
import { useCredentialStore } from './stores/credentialStore'
import { lockState, refreshLock, lockNow, setupRequested } from './stores/appLock'

const AppLockSetupDialog = defineAsyncComponent(() => import('./components/AppLockSetupDialog.vue'))
const passwordLabel = computed(() => t(lockState.value.policy.mode === 'independent' ? 'appLock.password' : 'unlock.password'))

const platform = detectPlatformSync()
const screen = ref<HTMLDialogElement>()
const field = ref<HTMLInputElement>()
const started = ref(false)
const unavailable = ref(false)
const password = ref('')
const trust = ref(false)
const error = ref('')
const busy = ref(false)
const settings = useSettingsStore()
const credentials = useCredentialStore()
const canLock = computed(() => credentials.status.unlocked && !setupRequested.value)
let lastActivity = Date.now()
let timer: number | undefined
let unsubscribe: (() => void) | undefined

function start() {
  if (started.value) return
  void settings.init()
  started.value = true
}

function updateScreen() {
  if (lockState.value.locked || unavailable.value) {
    if (!screen.value?.open) {
      document.exitPointerLock?.()
      screen.value?.showModal()
      field.value?.focus()
    }
  } else {
    screen.value?.close()
    password.value = error.value = ''
    trust.value = false
    lastActivity = Date.now()
    start()
  }
}

async function check() {
  try {
    await refreshLock()
    unavailable.value = false
  } catch {
    unavailable.value = !import.meta.env.DEV
  }
  updateScreen()
}

async function unlock() {
  if (busy.value || !password.value) return
  busy.value = true
  try {
    await UnlockApp(password.value, trust.value)
    await check()
  } catch (e) {
    error.value = t(String(e).includes('retry later') ? 'appLock.wait' : 'appLock.error')
    field.value?.focus()
  } finally {
    password.value = ''
    busy.value = false
  }
}

// A modal dialog makes the entire document inert, including teleported
// menus. Also intercept shortcuts registered on window/document in capture.
function activity(event: Event) {
  if (screen.value?.open) {
    if (event instanceof KeyboardEvent) event.stopImmediatePropagation()
    return
  }
  if (!canLock.value) return
  if (expired()) {
    event.preventDefault()
    event.stopImmediatePropagation()
    void lockNow()
    return
  }
  lastActivity = Date.now()
}

function expired() {
  const { mode, idleEnabled, idleMinutes } = lockState.value.policy
  return mode !== 'off' && idleEnabled && idleMinutes >= 1 && Date.now() - lastActivity >= idleMinutes * 60000
}

// Recheck on resume in case the WebView was suspended during a system lock.
function resume() {
  if (!document.hidden) void refreshLock().catch(() => {
    unavailable.value = true
    updateScreen()
  })
}

const inputs = ['keydown', 'keyup', 'keypress', 'pointerdown', 'pointermove', 'wheel']
// A shorter timeout starts at confirmation, never retroactively.
watch([() => lockState.value.policy.idleEnabled, () => lockState.value.policy.idleMinutes], () => {
  lastActivity = Date.now()
}, { flush: 'sync' })
watch(() => lockState.value.locked, updateScreen, { flush: 'post' })
onMounted(async () => {
  if (isMobilePlatform() || await isWebServerMode()) return start()
  unsubscribe = Events.On('app-lock:changed', check)
  document.addEventListener('visibilitychange', resume)
  for (const name of inputs) window.addEventListener(name, activity, true)
  await check()
  timer = window.setInterval(() => {
    if (canLock.value && !screen.value?.open && expired()) void lockNow()
  }, 1000)
})
onUnmounted(() => {
  unsubscribe?.()
  document.removeEventListener('visibilitychange', resume)
  window.clearInterval(timer)
  for (const name of inputs) window.removeEventListener(name, activity, true)
})
</script>

<style scoped>
dialog, #lock-title, label, [role=alert] {
  -webkit-user-select: none;
  user-select: none;
}
dialog {
  --wails-draggable: drag;
  border: 0;
  margin: 0;
  padding: 0;
  width: 100vw;
  height: 100vh;
  max-width: none;
  max-height: none;
  color: var(--el-text-color-primary, #20242b);
  background: var(--el-bg-color, #fff);
}
dialog::backdrop { background: #17191e }
#lock-window-controls {
  position: absolute;
  top: 0.5rem;
  right: 0.5rem;
  --wails-draggable: no-drag;
}
#lock-window-controls.mac { left: 0.5rem; right: auto }
/* The centering form spans the full height. Keep its empty space draggable. */
#lock-screen :deep(.el-overlay), form input, form label, form button {
  --wails-draggable: no-drag;
}
form {
  display: grid;
  gap: 16px;
  margin: auto;
  width: min(290px, 85vw);
  min-height: 100%;
  align-content: center;
  text-align: center;
}
form svg { pointer-events: none; margin: auto; color: var(--el-color-primary) }
h2 { margin: 0 0 8px }
input[type=password], button { border-radius: 6px; padding: 10px 12px; font: inherit }
input[type=password] {
  -webkit-user-select: text;
  user-select: text;
  background: var(--el-fill-color-blank);
  color: inherit;
  border: 1px solid var(--el-border-color);
}
button { cursor: pointer; border: none; background: var(--el-color-primary); color: white }
.quit { background: transparent; color: inherit }
label { text-align: left }
span { color: var(--el-color-danger) }
</style>
