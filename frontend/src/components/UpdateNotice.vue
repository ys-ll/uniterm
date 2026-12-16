<template>
  <Transition name="update-notice">
    <section
      v-if="updateCheck.updateNoticeVisible && updateCheck.updateInfo"
      class="update-notice"
      role="status"
      :aria-label="t('settings.foundNewVersion')"
    >
      <header class="update-notice-head">
        <span class="update-notice-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 3v12" />
            <path d="m7 10 5 5 5-5" />
            <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
          </svg>
        </span>
        <div class="update-notice-heading">
          <span class="update-notice-title">{{ t('settings.foundNewVersion') }}</span>
          <span class="update-notice-version">
            {{ updateCheck.updateInfo.current || '...' }} → {{ updateCheck.updateInfo.latest || '...' }}
          </span>
        </div>
        <button
          type="button"
          class="update-notice-close"
          :title="t('common.close')"
          :aria-label="t('common.close')"
          @click="updateCheck.dismissUpdateNotice()"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </header>
      <footer class="update-notice-actions">
        <button type="button" class="update-notice-btn" @click="updateCheck.dismissUpdateNotice()">
          {{ t('settings.updateLater') }}
        </button>
        <button
          v-if="canInstall"
          type="button"
          class="update-notice-btn primary"
          @click="updateCheck.openUpdateDialog()"
        >
          {{ t('settings.updateInstall') }}
        </button>
      </footer>
    </section>
  </Transition>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useUpdateCheck } from '../composables/useUpdateCheck'
import { useI18n } from '../i18n'

const { t } = useI18n()
const updateCheck = useUpdateCheck()
// Only offer the install flow when the release has an asset for this platform.
const canInstall = computed(() => (updateCheck.updateInfo?.assets.length ?? 0) > 0)
</script>

<style scoped>
.update-notice {
  position: fixed;
  right: 1rem;
  bottom: 1rem;
  z-index: 150;
  width: min(22rem, calc(100vw - 2rem));
  box-sizing: border-box;
  padding: 0.875rem 1rem;
  background: var(--bg-elevated);
  border: 1px solid var(--border-subtle);
  border-left: 3px solid var(--accent);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-lg);
  font-family: var(--font-ui);
  color: var(--text-primary);
  --wails-draggable: no-drag;
}

.update-notice-head {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
}

.update-notice-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 1.5rem;
  height: 1.5rem;
  border-radius: 50%;
  background: var(--accent-subtle);
  color: var(--accent);
}

.update-notice-icon svg {
  width: 1rem;
  height: 1rem;
}

.update-notice-heading {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 0.125rem;
  padding-top: 0.0625rem;
}

.update-notice-title {
  font-size: 0.875rem;
  font-weight: 600;
}

.update-notice-version {
  font-size: 0.75rem;
  color: var(--text-muted);
  font-family: var(--font-mono);
  word-break: break-all;
}

.update-notice-close {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.update-notice-close:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.update-notice-close svg {
  width: 0.875rem;
  height: 0.875rem;
}

.update-notice-actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.5rem;
  margin-top: 0.875rem;
}

.update-notice-btn {
  padding: 0.3125rem 0.75rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  color: var(--text-primary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  cursor: pointer;
}

.update-notice-btn:hover {
  background: var(--bg-hover);
}

.update-notice-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--on-accent);
}

.update-notice-btn.primary:hover {
  filter: brightness(1.1);
}

.update-notice-enter-active,
.update-notice-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}

.update-notice-enter-from,
.update-notice-leave-to {
  opacity: 0;
  transform: translateY(0.5rem);
}

@media (prefers-reduced-motion: reduce) {
  .update-notice-enter-active,
  .update-notice-leave-active {
    transition: none;
  }
}
</style>
