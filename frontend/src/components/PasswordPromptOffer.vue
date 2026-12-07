<template>
  <div
    v-if="offer"
    class="pw-offer"
    :class="`trust-${assessment.trust}`"
    role="dialog"
    :aria-label="t('passwordPrompt.title')"
    @mousedown.prevent
  >
    <div class="pw-offer-head">
      <component :is="headIcon" class="pw-offer-icon" :size="'1rem'" />
      <span class="pw-offer-title">{{ titleText }}</span>
      <button class="pw-offer-close" :title="`${t('passwordPrompt.dismiss')} (Esc)`" @click="$emit('dismiss')">
        <X :size="'0.875rem'" />
      </button>
    </div>

    <div class="pw-offer-prompt" :title="offer.prompt">{{ offer.prompt }}</div>

    <ul class="pw-offer-reasons">
      <li v-for="r in assessment.reasons" :key="r">{{ t(r, reasonParams) }}</li>
      <li v-if="assessment.trigger" class="pw-offer-trigger">
        {{ t('passwordPrompt.after') }} <code>{{ truncatedTrigger }}</code>
      </li>
    </ul>

    <div class="pw-offer-actions">
      <button
        v-if="canFillConnection"
        class="pw-offer-fill"
        :disabled="busy"
        @click="$emit('fill')"
      >
        <KeyRound :size="'0.875rem'" />
        {{ fillLabel }}
        <kbd v-if="assessment.allowShortcut && shortcutTarget === 'connection'">{{ shortcutLabel }}</kbd>
      </button>
      <button
        v-if="savedCredentials.length > 0 && !listOpen"
        class="pw-offer-secondary"
        @click="expanded = true"
      >
        <BookKey :size="'0.875rem'" />
        {{ t('passwordPrompt.useSaved', { count: savedCredentials.length }) }}
      </button>
      <button class="pw-offer-secondary" @click="$emit('dismiss')">
        {{ t('passwordPrompt.typeMyself') }}
      </button>
    </div>

    <!-- Saved credentials (Settings → Identities): pick one to type it. -->
    <div v-if="listOpen" class="pw-offer-saved">
      <div class="pw-offer-saved-title">{{ t('passwordPrompt.savedTitle') }}</div>
      <input
        v-if="savedCredentials.length > 6"
        v-model="filter"
        class="pw-offer-filter"
        :placeholder="t('passwordPrompt.savedFilter')"
        @mousedown.stop
        @keydown.esc.stop="$emit('dismiss')"
      />
      <div class="pw-offer-saved-list">
        <button
          v-for="c in shownCredentials"
          :key="c.id"
          class="pw-offer-saved-item"
          :class="{ match: c.matches }"
          :disabled="busy"
          :title="c.username ? `${c.name} (${c.username})` : c.name"
          @click="$emit('fill', c.id)"
        >
          <KeyRound :size="'0.75rem'" class="pw-offer-saved-icon" />
          <span class="pw-offer-saved-name">{{ c.name }}</span>
          <span v-if="c.username" class="pw-offer-saved-user">{{ c.username }}</span>
          <kbd v-if="assessment.allowShortcut && shortcutTarget === c.id">{{ shortcutLabel }}</kbd>
        </button>
        <div v-if="shownCredentials.length === 0" class="pw-offer-saved-empty">{{ t('passwordPrompt.savedNone') }}</div>
      </div>
    </div>
    <div v-if="!assessment.allowShortcut" class="pw-offer-hint">
      {{ t('passwordPrompt.clickOnly', { shortcut: shortcutLabel }) }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { BookKey, KeyRound, ShieldCheck, ShieldAlert, ShieldX, X } from '@lucide/vue'
import { useI18n } from '../i18n'
import type { PasswordOfferAssessment, PasswordPromptEvent, SavedCredentialOption } from '../services/passwordPrompt'

const props = defineProps<{
  offer: PasswordPromptEvent | null
  assessment: PasswordOfferAssessment
  shortcutLabel: string
  busy?: boolean
  savedCredentials: SavedCredentialOption[]
  canFillConnection: boolean
  shortcutTarget: string | null
}>()

defineEmits<{
  // No id: the connection's own password; an id: that saved credential.
  fill: [identityId?: string]
  dismiss: []
}>()

// The saved list opens by itself when the prompt wants another secret (a
// database password) or there is no connection password to offer.
const expanded = ref(false)
const filter = ref('')
watch(() => props.offer?.offerId, () => { expanded.value = false; filter.value = '' })
const listOpen = computed(() =>
  props.savedCredentials.length > 0 &&
  (expanded.value || props.assessment.savedCredentialsFirst || !props.canFillConnection))
const shownCredentials = computed(() => {
  const q = filter.value.trim().toLowerCase()
  if (!q) return props.savedCredentials
  return props.savedCredentials.filter(c =>
    c.name.toLowerCase().includes(q) || c.username.toLowerCase().includes(q))
})

const { t } = useI18n()

const headIcon = computed(() => {
  switch (props.assessment.trust) {
    case 'expected': return ShieldCheck
    case 'caution': return ShieldAlert
    default: return ShieldX
  }
})

const titleText = computed(() => {
  switch (props.assessment.trust) {
    case 'expected': return t('passwordPrompt.titleExpected')
    case 'caution': return t('passwordPrompt.titleCaution')
    default: return t('passwordPrompt.titleSuspect')
  }
})

const fillLabel = computed(() =>
  props.offer?.source === 'login' ? t('passwordPrompt.fillLogin') : t('passwordPrompt.fillSaved'),
)

const reasonParams = computed(() => ({
  user: props.offer?.promptUser ?? '',
  loginUser: props.offer?.loginUser ?? '',
  host: props.offer?.promptHost ?? '',
  client: props.assessment.client ?? '',
}))

const truncatedTrigger = computed(() => {
  const s = props.assessment.trigger ?? ''
  return s.length > 60 ? s.slice(0, 57) + '…' : s
})
</script>

<style scoped>
.pw-offer-saved {
  margin-top: 0.5rem;
  padding-top: 0.5rem;
  border-top: 1px solid var(--border-subtle);
}
.pw-offer-saved-title {
  margin-bottom: 0.25rem;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}
.pw-offer-filter {
  width: 100%;
  box-sizing: border-box;
  margin-bottom: 0.25rem;
  padding: 0.25rem 0.5rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 4px);
  background: var(--bg-base);
  color: var(--text-primary);
  font-size: 0.75rem;
  outline: none;
}
.pw-offer-filter:focus { border-color: var(--accent); }
.pw-offer-saved-list {
  max-height: 10rem;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}
.pw-offer-saved-item {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  width: 100%;
  padding: 0.3rem 0.5rem;
  border: 1px solid transparent;
  border-radius: var(--radius-sm, 4px);
  background: none;
  color: var(--text-primary);
  font-size: 0.75rem;
  text-align: left;
  cursor: pointer;
}
.pw-offer-saved-item:hover:not(:disabled) { background: var(--bg-hover); }
.pw-offer-saved-item.match { border-color: var(--accent); }
.pw-offer-saved-item:disabled { opacity: 0.6; cursor: default; }
.pw-offer-saved-icon { flex-shrink: 0; color: var(--warning); }
.pw-offer-saved-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pw-offer-saved-user {
  margin-left: auto;
  color: var(--text-muted);
  font-family: var(--font-mono, monospace);
  font-size: 0.6875rem;
  flex-shrink: 0;
}
.pw-offer-saved-item kbd {
  padding: 0 0.25rem;
  border-radius: 3px;
  background: var(--bg-base);
  font-family: inherit;
  font-size: 0.625rem;
  flex-shrink: 0;
}
.pw-offer-saved-empty {
  padding: 0.25rem 0.5rem;
  color: var(--text-muted);
  font-size: 0.75rem;
}

.pw-offer {
  position: absolute;
  right: 1rem;
  bottom: 1rem;
  z-index: 60;
  width: min(24rem, calc(100% - 2rem));
  padding: 0.625rem 0.75rem;
  background: color-mix(in srgb, var(--bg-surface) 94%, transparent);
  backdrop-filter: blur(0.5rem);
  border: 1px solid var(--border-subtle);
  border-left: 3px solid var(--success);
  border-radius: var(--radius-md);
  box-shadow: 0 0.5rem 1.5rem rgba(0, 0, 0, 0.25);
  color: var(--text-primary);
  font-size: 0.8125rem;
  user-select: none;
}
.pw-offer.trust-caution { border-left-color: var(--warning); }
.pw-offer.trust-suspect { border-left-color: var(--error); }

.pw-offer-head {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  font-weight: 600;
}
.pw-offer-icon { flex-shrink: 0; color: var(--success); }
.trust-caution .pw-offer-icon { color: var(--warning); }
.trust-suspect .pw-offer-icon { color: var(--error); }
.pw-offer-title { flex: 1; }
.pw-offer-close {
  display: flex;
  padding: 0.125rem;
  border: none;
  background: none;
  color: var(--text-muted);
  cursor: pointer;
  border-radius: var(--radius-sm, 4px);
}
.pw-offer-close:hover { background: var(--bg-hover); color: var(--text-primary); }

.pw-offer-prompt {
  margin: 0.375rem 0 0.25rem;
  padding: 0.25rem 0.5rem;
  background: var(--bg-base);
  border-radius: var(--radius-sm, 4px);
  font-family: var(--font-mono, monospace);
  font-size: 0.75rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pw-offer-reasons {
  margin: 0.25rem 0 0.5rem;
  padding-left: 1.1rem;
  color: var(--text-secondary);
  font-size: 0.75rem;
  line-height: 1.45;
}
.trust-suspect .pw-offer-reasons li:first-child { color: var(--error); }
.pw-offer-trigger code {
  font-family: var(--font-mono, monospace);
  color: var(--text-primary);
}

.pw-offer-actions {
  display: flex;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.pw-offer-fill,
.pw-offer-secondary {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.3rem 0.625rem;
  border-radius: var(--radius-sm, 4px);
  font-size: 0.75rem;
  cursor: pointer;
}
.pw-offer-fill {
  border: 1px solid var(--accent);
  background: var(--accent);
  color: #fff;
}
.trust-suspect .pw-offer-fill {
  /* Not the obvious default when the prompt looks fake. */
  background: transparent;
  color: var(--error);
  border-color: var(--error);
}
.pw-offer-fill:disabled { opacity: 0.6; cursor: default; }
.pw-offer-fill kbd {
  padding: 0 0.25rem;
  border-radius: 3px;
  background: rgba(255, 255, 255, 0.2);
  font-family: inherit;
  font-size: 0.6875rem;
}
.pw-offer-secondary {
  border: 1px solid var(--border-subtle);
  background: transparent;
  color: var(--text-secondary);
}
.pw-offer-hint {
  margin-top: 0.375rem;
  color: var(--text-muted);
  font-size: 0.6875rem;
}
.pw-offer-secondary:hover { background: var(--bg-hover); color: var(--text-primary); }
</style>
