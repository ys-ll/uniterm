import { computed, reactive, shallowRef } from 'vue'
import type { CredentialResult } from '../components/CredentialPrompt.vue'
import type { ConnectionConfig } from '../types/session'
import { useConnectionStore } from '../stores/connectionStore'
import { useIdentityStore } from '../stores/identityStore'
import { resolveIdentityCredentials } from '../utils/identityCredentials'

// Credentials entered at connect time belong to this tab. Only an explicit
// Save & Connect updates the saved profile; reconnects reuse the tab's values.
export function useRdpCredentials(getConfig: () => ConnectionConfig | null) {
  const connections = useConnectionStore()
  const identities = useIdentityStore()
  const temporary = shallowRef<{ user: string; password: string } | null>(null)
  const identityCredentials = computed(() => {
    const config = getConfig()
    return config ? resolveIdentityCredentials(config, identities.identities) : null
  })
  const effectiveUser = computed(() => temporary.value?.user ?? identityCredentials.value?.user ?? getConfig()?.user ?? '')
  const effectivePassword = computed(() => temporary.value?.password ?? identityCredentials.value?.password ?? getConfig()?.password ?? '')
  const credentialSource = computed(() => temporary.value ? 'session' : identityCredentials.value ? 'identity' : 'connection')
  const prompt = reactive({ visible: false, user: '', password: '', allowSave: false, busy: false })
  let pending: { promise: Promise<boolean>; resolve: (ready: boolean) => void } | null = null
  let disposed = false
  let promptOnRetry = false
  let cancellationVersion = 0

  function pendingPrompt() { return pending }

  async function ensure(securityMode: NonNullable<ConnectionConfig['rdpSecurityMode']>): Promise<boolean> {
    if (disposed || !getConfig()) return false
    const existing = pendingPrompt()
    if (existing) return existing.promise
    const version = cancellationVersion
    // Resolve the vault before deciding whether credentials are missing.
    if (getConfig()?.authType === 'identity') await identities.load()
    if (disposed || version !== cancellationVersion || !getConfig()) return false
    const afterLoad = pendingPrompt()
    if (afterLoad) return afterLoad.promise
    if (securityMode === 'tls' || securityMode === 'unencrypted') return true
    if (!promptOnRetry && effectiveUser.value && effectivePassword.value) return true

    const config = getConfig()!
    prompt.user = effectiveUser.value
    prompt.password = promptOnRetry ? '' : effectivePassword.value
    // A vault identity must not be overwritten through the profile's password
    // field, which is intentionally ignored for identity authentication.
    prompt.allowSave = config.authType !== 'identity' && connections.connections.some(c => c.id === config.id)
    let resolve!: (ready: boolean) => void
    const promise = new Promise<boolean>(ready => { resolve = ready })
    pending = { promise, resolve }
    prompt.visible = true
    return promise
  }

  function cancel() {
    cancellationVersion++
    const request = pending
    pending = null
    prompt.visible = false
    prompt.password = ''
    request?.resolve(false)
  }

  async function resolvePrompt(result: CredentialResult | null) {
    if (!result) { cancel(); return }
    const request = pending
    const config = getConfig()
    if (!request || !config || prompt.busy || !result.user.trim() || !result.password) return
    if (result.action === 'save_and_connect' && !prompt.allowSave) return
    prompt.busy = true
    try {
      if (result.action === 'save_and_connect') {
        const saved = await connections.update(config.id, { user: result.user, password: result.password })
        if (!saved) return // The connection store reports save errors to the user.
      }
      if (disposed || pending !== request) return
      temporary.value = { user: result.user, password: result.password }
      promptOnRetry = false
      pending = null
      prompt.visible = false
      prompt.password = ''
      request.resolve(true)
    } finally { prompt.busy = false }
  }

  function authenticationFailed() {
    // Repeatedly retrying the same rejected password is not useful. The retry
    // button will collect credentials again, without an automatic retry loop.
    promptOnRetry = true
  }

  function dispose() {
    disposed = true
    cancel()
    temporary.value = null
  }

  return { effectiveUser, effectivePassword, credentialSource, prompt, ensure, resolvePrompt, cancel, authenticationFailed, dispose }
}
