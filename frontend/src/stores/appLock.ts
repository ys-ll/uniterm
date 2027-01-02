import { ref } from 'vue'
import { GetAppLock, LockApp } from '../../bindings/github.com/ys-ll/uniterm/app'

export const defaultLockPolicy = {
  mode: 'off', startup: false, system: false, idleEnabled: false, idleMinutes: 5,
}

export const lockState = ref({
  locked: false, startup: false, systemTitleBar: false,
  policy: { ...defaultLockPolicy },
})

let revision = 0
export async function refreshLock() {
  const request = ++revision
  const state = await GetAppLock()
  if (request === revision) lockState.value = state
}

export const setupRequested = ref(false)

export async function lockNow() {
  if (lockState.value.policy.mode === 'off') {
    setupRequested.value = true
    return
  }
  await LockApp()
  await refreshLock()
}
