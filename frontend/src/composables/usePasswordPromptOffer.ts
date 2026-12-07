// Per-terminal state for the sudo/su password offer (see services/passwordPrompt.ts).
//
// Owns the "terminal:password-prompt" subscription for one terminal, keeps
// the last command the user ran (for the "did you ask for this?" check) and
// exposes the keyboard handling BaseTerminal plugs into its key handler.

import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Events } from '@wailsio/runtime'
import {
  SessionFillPasswordPrompt,
  SessionFillPasswordPromptIdentity,
  SessionDismissPasswordPrompt,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import {
  assessPasswordOffer,
  rankSavedCredentials,
  type PasswordOfferAssessment,
  type PasswordPromptEvent,
  type SubmittedCommand,
} from '../services/passwordPrompt'
import { useIdentityStore } from '../stores/identityStore'
import { msg } from '../services/message'
import { t } from '../i18n'

export interface PasswordPromptOfferOptions {
  sessionId: () => string | undefined
  // False turns the feature off for this terminal (non-SSH, or the setting).
  enabled: () => boolean
  isMac: boolean
}

export function usePasswordPromptOffer(opts: PasswordPromptOfferOptions) {
  const offer = ref<PasswordPromptEvent | null>(null)
  const busy = ref(false)
  let lastCommand: SubmittedCommand | null = null
  // Frozen when the offer appears so the verdict cannot shift under the
  // user's cursor (e.g. the trigger window expiring mid-read).
  const assessment = ref<PasswordOfferAssessment>({
    trust: 'suspect', reasons: [], allowShortcut: false, allowConnectionPassword: false, savedCredentialsFirst: false,
  })
  const identityStore = useIdentityStore()

  /** Saved identities with a password, best match for the prompt first. */
  const savedCredentials = computed(() =>
    rankSavedCredentials(identityStore.identities, assessment.value.userHint))

  /** The connection's own password may be filled at this prompt. */
  const canFillConnection = computed(() =>
    !!offer.value?.hasPassword && assessment.value.allowConnectionPassword)

  // What Alt+Enter types: the connection password where it fits, else the one
  // saved credential whose user name matches the command (`-u root`).
  const shortcutTarget = computed<'connection' | string | null>(() => {
    if (canFillConnection.value) return 'connection'
    const matches = savedCredentials.value.filter(c => c.matches)
    return matches.length === 1 ? matches[0].id : null
  })

  // Alt/Option+Enter: free in the default keymap (Ctrl+Shift+Enter is
  // maximizePanel, caught by the window-level shortcut listener first).
  const shortcutLabel = computed(() => (opts.isMac ? '⌥↵' : 'Alt+Enter'))

  function onEvent(ev: { data?: unknown }) {
    const payload = ev?.data as { sessionId?: string; event?: PasswordPromptEvent } | undefined
    const e = payload?.event
    if (!e || !payload?.sessionId || payload.sessionId !== opts.sessionId()) return
    switch (e.type) {
      case 'offer':
        if (!opts.enabled()) return
        void showOffer(e)
        break
      case 'clear':
        if (offer.value?.offerId === e.offerId) offer.value = null
        break
      case 'rejected':
        if (opts.enabled()) msg.warning(t('passwordPrompt.rejected'))
        break
      case 'echoed':
        // The password showed up in the output: the prompt had echo on, so
        // it was almost certainly not a real password prompt.
        msg.error(t('passwordPrompt.echoed'))
        break
    }
  }

  async function showOffer(e: PasswordPromptEvent) {
    const verdict = assessPasswordOffer(e, lastCommand)
    // Saved credentials may not be loaded yet (or were loaded while locked).
    if (identityStore.identities.length === 0) await identityStore.load()
    const options = rankSavedCredentials(identityStore.identities, verdict.userHint)
    const connection = !!e.hasPassword && verdict.allowConnectionPassword
    // Nothing to offer: stay out of the way.
    if (!connection && options.length === 0) return
    assessment.value = verdict
    offer.value = e
    busy.value = false
  }

  let unsub: (() => void) | null = null
  onMounted(() => { unsub = Events.On('terminal:password-prompt', onEvent) })
  onUnmounted(() => { unsub?.(); unsub = null })
  watch(opts.sessionId, () => {
    offer.value = null
    lastCommand = null
  })

  /**
   * Remember a command the user ran. Never called with password input.
   * `late`: the command was confirmed from its screen echo after Enter (slow
   * link), so the prompt it caused may already be on screen — recorded with
   * the Enter time and the open offer is re-assessed.
   */
  function recordCommand(line: string, opts: { late?: boolean } = {}) {
    // While an offer is up the user is at a password prompt: whatever they
    // submit now is a password, not a command.
    if (offer.value && !opts.late) return
    const trimmed = line.trim()
    if (!trimmed) return
    lastCommand = { line: trimmed, at: Date.now() }
    if (opts.late && offer.value) {
      assessment.value = assessPasswordOffer(offer.value, lastCommand)
    }
  }

  /** Types the connection's password, or the saved credential identityId. */
  async function fill(identityId?: string) {
    const cur = offer.value
    const sid = opts.sessionId()
    if (!cur || !sid || busy.value) return
    if (!identityId && !canFillConnection.value) return
    busy.value = true
    try {
      if (identityId) await SessionFillPasswordPromptIdentity(sid, cur.offerId, identityId)
      else await SessionFillPasswordPrompt(sid, cur.offerId)
      if (offer.value?.offerId === cur.offerId) offer.value = null
    } catch {
      // The prompt is gone (answered, or output moved on): nothing typed.
      if (offer.value?.offerId === cur.offerId) offer.value = null
      msg.warning(t('passwordPrompt.stale'))
    } finally {
      busy.value = false
    }
  }

  function dismiss() {
    const cur = offer.value
    const sid = opts.sessionId()
    offer.value = null
    if (cur && sid) SessionDismissPasswordPrompt(sid, cur.offerId).catch(() => {})
  }

  /**
   * Keyboard hook for xterm's custom key handler. Returns false when the key
   * was consumed (xterm must not see it), undefined to let it through.
   */
  function handleKey(e: KeyboardEvent): false | undefined {
    if (!offer.value || e.type !== 'keydown') return undefined
    if (e.key === 'Enter' && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
      e.preventDefault()
      // Suspect offers are click-only: a reflexive shortcut must not type a
      // password into a prompt the user did not ask for.
      const target = shortcutTarget.value
      if (assessment.value.allowShortcut && target) void fill(target === 'connection' ? undefined : target)
      else msg.info(t('passwordPrompt.clickOnly', { shortcut: shortcutLabel.value }))
      return false
    }
    if (e.key === 'Escape') {
      e.preventDefault()
      dismiss()
      return false
    }
    // Any other real keystroke: the user is typing it themselves.
    if (e.key.length === 1 || e.key === 'Enter' || e.key === 'Backspace') {
      dismiss()
    }
    return undefined
  }

  return {
    offer, assessment, busy, shortcutLabel, savedCredentials, canFillConnection, shortcutTarget,
    fill, dismiss, recordCommand, handleKey,
  }
}
