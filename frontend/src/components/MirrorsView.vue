<template>
  <div class="view-wrap">
    <div class="container-toolbar">
      <slot name="toggle" />
      <span class="overview-title">{{ t('container.registries') }}</span>
      <div class="toolbar-spacer" />
      <el-button size="small" :icon="RefreshCw" :loading="loading" @click="loadAll" />
    </div>

    <div class="reg-body">
      <div v-if="loading" class="reg-hint">{{ t('container.loading') }}</div>
      <template v-else>
        <!-- Status strip: file path, write capability and whether the running
             daemon actually picked up the configured mirrors. -->
        <div class="reg-status">
          <span class="reg-path">{{ config?.path || '/etc/docker/daemon.json' }}</span>
          <template v-if="config?.supported">
            <span class="reg-pill" :class="config.writable ? 'ok' : 'warn'">
              {{ config.writable ? t('container.registriesWritable') : t('container.registriesNeedSudo') }}
            </span>
            <span class="reg-pill" :class="isEffective ? 'ok' : 'warn'">
              {{ isEffective ? t('container.registriesEffective') : t('container.registriesPending') }}
            </span>
          </template>
          <span v-else class="reg-pill warn">{{ t('container.registriesUnsupported') }}</span>
        </div>

        <div v-if="config?.error" class="reg-error">{{ config.error }}</div>

        <div class="reg-table">
          <div class="reg-head">
            <span>{{ t('container.registriesUrl') }}</span>
            <span>{{ t('container.registriesNote') }}</span>
            <span />
          </div>
          <div v-for="(row, idx) in rows" :key="idx" class="reg-row">
            <input v-model="row.url" class="reg-url" spellcheck="false" :placeholder="t('container.registriesUrlPlaceholder')" />
            <input v-model="row.note" class="reg-note" :placeholder="t('container.registriesNote')" @change="onNoteChange(row)" />
            <button class="reg-remove" :title="t('container.remove')" @click="rows.splice(idx, 1)">✕</button>
          </div>
          <div v-if="!rows.length" class="reg-empty">{{ t('container.registriesEmpty') }}</div>
        </div>

        <div class="reg-add">
          <input v-model="newUrl" class="reg-url" spellcheck="false" :placeholder="t('container.registriesUrlPlaceholder')" @keyup.enter="onAdd" />
          <input v-model="newNote" class="reg-note" :placeholder="t('container.registriesNote')" @keyup.enter="onAdd" />
          <button class="reg-add-btn" @click="onAdd">{{ t('container.registriesAdd') }}</button>
        </div>

        <div class="reg-actions">
          <el-button size="small" :loading="saving" :disabled="!config?.supported || !config?.writable" @click="onSave(false)">
            {{ t('container.registriesSave') }}
          </el-button>
          <el-button size="small" type="primary" :loading="saving" :disabled="!config?.supported || !config?.writable" @click="onSave(true)">
            {{ t('container.registriesSaveRestart') }}
          </el-button>
          <span class="reg-local">{{ t('container.registriesLocalOnly') }}</span>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { RefreshCw } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import { mirrorHostKey, useMirrorNotesStore } from '../stores/mirrorNotesStore'
import * as client from '../services/containerClient'
import type { ContainerTab } from '../types/container'
import type { ContainerSession } from '../stores/containerStore'
import type { MirrorConfig } from '../types/container'

const props = defineProps<{ tab: ContainerTab; session: ContainerSession | undefined }>()
const { t } = useI18n()
const connectionStore = useConnectionStore()
const noteStore = useMirrorNotesStore()

const config = ref<MirrorConfig | null>(null)
const loading = ref(false)
const saving = ref(false)
const rows = ref<{ url: string; note: string }[]>([])
const newUrl = ref('')
const newNote = ref('')

// The mirror notes key follows the *target* host: an SSH-transported container
// connection points at the SSH host, a local one at its own host field.
const hostKey = computed(() => {
  const conn = connectionStore.connections.find(c => c.id === props.tab.connectionId)
  const ssh = conn?.containerTransport === 'ssh' && conn.containerSSHConnId
    ? connectionStore.connections.find(c => c.id === conn.containerSSHConnId)
    : null
  const target = ssh || conn
  return mirrorHostKey(props.tab.runtime, target?.host || '', target?.user || '', target?.port || 0)
})

const isEffective = computed(() => {
  const cfg = config.value
  if (!cfg) return false
  if (!cfg.mirrors.length) return true
  const configured = new Set(cfg.mirrors.map(u => u.replace(/\/+$/, '')))
  return cfg.effective.length > 0 && cfg.effective.every(u => configured.has(u.replace(/\/+$/, '')))
})

async function loadAll() {
  loading.value = true
  try {
    const cfg = await client.mirrorConfig(props.tab.connectionId)
    config.value = cfg
    await noteStore.load()
    const notes = noteStore.notesFor(hostKey.value)
    rows.value = cfg.mirrors.map(url => ({ url, note: notes[url]?.note || '' }))
  } catch (e: any) {
    ElMessage.error(String(e?.message || e))
  } finally {
    loading.value = false
  }
}

onMounted(loadAll)

function onAdd() {
  const url = newUrl.value.trim()
  if (!/^https?:\/\//.test(url)) {
    ElMessage.warning(t('container.registriesUrlInvalid'))
    return
  }
  if (rows.value.some(r => r.url === url)) {
    ElMessage.warning(t('container.registriesDuplicate'))
    return
  }
  rows.value.push({ url, note: newNote.value.trim() })
  newUrl.value = ''
  newNote.value = ''
}

async function onNoteChange(row: { url: string; note: string }) {
  try {
    await noteStore.setNote(hostKey.value, row.url, row.note)
  } catch (e: any) {
    ElMessage.error(String(e?.message || e))
  }
}

async function onSave(restart: boolean) {
  if (!config.value) return
  if (restart) {
    try {
      await ElMessageBox.confirm(t('container.registriesRestartConfirm'), t('container.registriesSaveRestart'), {
        confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel'), type: 'warning',
      })
    } catch { return }
  }
  saving.value = true
  try {
    // Notes are device-local: persist them before the server-side rewrite so
    // a save failure does not lose labels the user just typed.
    for (const row of rows.value) {
      if (row.note !== (noteStore.noteFor(hostKey.value, row.url))) {
        await noteStore.setNote(hostKey.value, row.url, row.note)
      }
    }
    // Drop notes for mirrors removed from the list.
    const current = noteStore.notesFor(hostKey.value)
    for (const url of Object.keys(current)) {
      if (!rows.value.some(r => r.url === url)) await noteStore.setNote(hostKey.value, url, '')
    }
    const urls = rows.value.map(r => r.url.trim()).filter(Boolean)
    const result = await client.saveMirrors(props.tab.connectionId, config.value.raw, urls, restart)
    if (result.backup) ElMessage.success(t('container.registriesBackup').replace('{path}', result.backup))
    else ElMessage.success(t('container.registriesSaved'))
    await loadAll()
  } catch (e: any) {
    ElMessage.error(String(e?.message || e))
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.view-wrap {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.container-toolbar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.375rem 0.625rem;
  border-bottom: 1px solid var(--el-border-color-lighter, #333);
  flex-shrink: 0;
}
.overview-title {
  font-family: var(--font-ui);
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--text-primary);
}
.toolbar-spacer { flex: 1; }
.reg-body {
  flex: 1;
  overflow: auto;
  padding: 1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.875rem;
}
.reg-hint, .reg-empty {
  font-size: 0.75rem;
  color: var(--text-muted);
  padding: 1rem 0;
  text-align: center;
}
.reg-status {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
  background: var(--bg-elevated);
  border: 1px solid var(--border-subtle, #333);
  border-radius: var(--radius-sm);
  padding: 0.625rem 0.875rem;
}
.reg-path {
  font-family: var(--font-mono, monospace);
  font-size: 0.75rem;
  color: var(--text-secondary);
}
.reg-pill {
  font-size: 0.6875rem;
  border-radius: 999px;
  padding: 0.125rem 0.5rem;
  border: 1px solid var(--border-subtle, #333);
}
.reg-pill.ok { color: var(--success, #4ade80); }
.reg-pill.warn { color: var(--warning, #fbbf24); }
.reg-error {
  font-size: 0.75rem;
  color: var(--danger, #f87171);
  background: var(--bg-elevated);
  border-radius: var(--radius-sm);
  padding: 0.625rem 0.875rem;
  word-break: break-all;
}
.reg-table {
  border: 1px solid var(--border-subtle, #333);
  border-radius: var(--radius-sm);
  overflow: hidden;
}
.reg-head, .reg-row, .reg-add {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) 2rem;
  gap: 0.5rem;
  align-items: center;
  padding: 0.5rem 0.75rem;
}
.reg-head {
  font-size: 0.6875rem;
  color: var(--text-muted);
  border-bottom: 1px solid var(--border-subtle, #333);
  background: var(--bg-elevated);
}
.reg-row { border-bottom: 1px solid var(--border-subtle, #333); }
.reg-row:last-child { border-bottom: none; }
.reg-url, .reg-note {
  min-width: 0;
  width: 100%;
  font-family: var(--font-ui);
  font-size: 0.75rem;
  color: var(--text-primary);
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  padding: 0.3125rem 0.375rem;
}
.reg-url { font-family: var(--font-mono, monospace); }
.reg-url:focus, .reg-note:focus {
  outline: none;
  border-color: var(--accent, #60a5fa);
  background: var(--bg-hover, rgba(255, 255, 255, 0.04));
}
.reg-remove {
  background: none;
  border: none;
  color: var(--text-muted);
  cursor: pointer;
  font-size: 0.75rem;
  padding: 0.25rem;
}
.reg-remove:hover { color: var(--danger, #f87171); }
.reg-add-btn {
  font-size: 0.6875rem;
  border: 1px solid var(--border-subtle, #333);
  border-radius: var(--radius-sm);
  background: var(--bg-elevated);
  color: var(--text-secondary);
  cursor: pointer;
  padding: 0.3125rem 0;
  white-space: nowrap;
}
.reg-add-btn:hover { color: var(--text-primary); }
.reg-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}
.reg-local {
  font-size: 0.6875rem;
  color: var(--text-muted);
}
</style>
