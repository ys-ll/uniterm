<template>
  <div class="mcp-sessions-panel">
    <!-- Server status lives here instead of a conditional header button: the
         panel is always reachable from the sidebar dock strip. -->
    <div class="mcp-status-card">
      <div class="mcp-status-head">
        <span class="mcp-status-dot" :class="statusDotClass"></span>
        <span class="mcp-status-text">{{ statusText }}</span>
        <button
          class="mcp-refresh-btn"
          :title="t('mcp.sessions.refresh')"
          @click="loadStatus"
        >
          <RefreshCw :size="13" />
        </button>
      </div>
      <div v-if="mcpStatus.running" class="mcp-status-detail">
        {{ t('settings.mcpRunningOn', { host: bindHost, port: mcpStatus.port }) }}
      </div>
      <div v-else-if="mcpEnabled && mcpStatus.lastError" class="mcp-status-detail error">
        {{ t('settings.mcpStartFailed', { error: mcpStatus.lastError }) }}
      </div>
    </div>

    <div class="mcp-list-head">
      <span>{{ t('mcp.sessions.title') }}</span>
      <span class="mcp-count">{{ sessions.length }}</span>
    </div>

    <div class="qc-list mcp-list">
      <div
        v-for="session in sessions"
        :key="session.sessionId"
        class="qc-item mcp-item"
        :class="session.status"
      >
        <span class="mcp-item-dot" :class="session.status"></span>
        <div class="mcp-item-info" @dblclick="focusSession(session)">
          <span class="mcp-item-name">{{ sessionLabel(session) }}</span>
          <span class="mcp-item-meta">{{ session.type }} · {{ session.status }}</span>
        </div>
        <div class="qc-item-actions">
          <button
            class="btn btn-ghost btn-icon btn-sm"
            :title="t('mcp.sessions.focus')"
            @click.stop="focusSession(session)"
          >
            <Crosshair :size="14" />
          </button>
          <button
            class="btn btn-ghost btn-icon btn-sm danger"
            :class="{ disabled: session.status === 'connecting' }"
            :title="t('mcp.sessions.disconnect')"
            @click.stop="disconnectSession(session)"
          >
            <Unplug :size="14" />
          </button>
        </div>
      </div>

      <div v-if="!sessions.length" class="qc-empty">{{ t('mcp.sessions.empty') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Crosshair, RefreshCw, Unplug } from '@lucide/vue'
import { useI18n } from '../i18n'
import { GetMCPStatus } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useLocalStateStore } from '../stores/localStateStore'
import { useMcpSessionStore, type McpSessionInfo } from '../stores/mcpSessionStore'
import type { MCPStatus } from '../types/mcp'

const emit = defineEmits<{
  (e: 'disconnect', tabId: string): void
  (e: 'focus', tabId: string): void
}>()

const { t } = useI18n()
const mcpSessionStore = useMcpSessionStore()
const localStateStore = useLocalStateStore()
const sessions = computed(() => mcpSessionStore.sessions)

const mcpStatus = ref<MCPStatus>({ running: false, port: 0 })
const mcpEnabled = computed(() => !!localStateStore.state.mcp?.enabled)
const bindHost = computed(() =>
  mcpStatus.value.bindHost
  || ((mcpStatus.value.allowRemote ?? localStateStore.state.mcp?.allowRemote ?? false) ? '0.0.0.0' : '127.0.0.1')
)
const statusDotClass = computed(() => {
  if (mcpStatus.value.running) return 'running'
  return mcpEnabled.value && mcpStatus.value.lastError ? 'error' : ''
})
const statusText = computed(() =>
  mcpStatus.value.running
    ? t('mcp.sessions.running')
    : t('settings.mcpNotRunning')
)

// Skip the host when the connection name already carries it.
function sessionLabel(session: McpSessionInfo): string {
  const host = session.host && !session.name.toLowerCase().includes(session.host.toLowerCase())
    ? ` · ${session.host}`
    : ''
  return `${session.name}${host}`
}

async function loadStatus() {
  try {
    mcpStatus.value = await GetMCPStatus()
  } catch {
    mcpStatus.value = { running: false, port: 0 }
  }
}

function focusSession(session: McpSessionInfo) {
  emit('focus', session.tabId)
}

function disconnectSession(session: McpSessionInfo) {
  if (session.status === 'connecting') return
  emit('disconnect', session.tabId)
}

let statusTimer: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  void loadStatus()
  statusTimer = setInterval(() => { void loadStatus() }, 5000)
})
onUnmounted(() => {
  if (statusTimer) clearInterval(statusTimer)
})
</script>

<style scoped>
.mcp-sessions-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.mcp-status-card {
  padding: 0.5rem 0.625rem;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.mcp-status-head {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}

.mcp-status-dot {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 50%;
  background: var(--text-muted);
  flex-shrink: 0;
}

.mcp-status-dot.running { background: var(--el-color-success); }
.mcp-status-dot.error { background: var(--el-color-danger); }

.mcp-status-text {
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--text);
}

.mcp-refresh-btn {
  margin-left: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.25rem;
  height: 1.25rem;
  border: 0;
  border-radius: 0.25rem;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.mcp-refresh-btn:hover { background: var(--bg-hover); color: var(--text); }

.mcp-status-detail {
  margin-top: 0.25rem;
  padding-left: 0.8125rem;
  font-size: 0.6875rem;
  color: var(--text-muted);
  word-break: break-all;
}

.mcp-status-detail.error { color: var(--el-color-danger); }

.mcp-list-head {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  font-size: 0.6875rem;
  color: var(--text-muted);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.mcp-count {
  background: var(--bg-hover);
  border-radius: 0.5rem;
  padding: 0 0.3125rem;
}

.mcp-list { flex: 1; min-height: 0; }

.mcp-item { align-items: center; }

.mcp-item-dot {
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 50%;
  background: var(--text-muted);
  flex-shrink: 0;
}

.mcp-item-dot.connected { background: var(--el-color-success); }
.mcp-item-dot.connecting { background: var(--el-color-warning); }
.mcp-item-dot.error { background: var(--el-color-danger); }

.mcp-item-info {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 0.125rem;
}

.mcp-item-name {
  font-size: 0.8125rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mcp-item-meta {
  font-size: 0.625rem;
  color: var(--text-muted);
}
</style>
