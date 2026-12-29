<template>
  <div class="tmux-sidebar" :data-testid="'tmux-sidebar'">
    <!-- No title row: the dock strip tab carries the panel name, like the
         other companion panels. Only a slim action row (refresh / new). -->
    <div class="tmux-header">
      <div class="tmux-header-actions">
        <button
          class="icon-btn"
          :disabled="!canQuery"
          :title="t('common.refresh')"
          @click="refreshAll"
        >
          <el-icon size="0.875rem"><RefreshCw /></el-icon>
        </button>
        <button
          class="icon-btn"
          :disabled="!canQuery"
          :title="t('tmux.newSession')"
          @click="openNewDialog"
        >
          <el-icon size="0.875rem"><Plus /></el-icon>
        </button>
      </div>
    </div>

    <!-- Body states: no terminal panel / not connected / tmux missing or errored / no sessions / list -->
    <div v-if="!activePanelId" class="tmux-empty">
      <el-icon class="tmux-empty-icon"><TerminalSquare /></el-icon>
      <p>{{ t('tmux.emptyNoTerminal') }}</p>
    </div>
    <div v-else-if="!connected" class="tmux-empty">
      <el-icon class="tmux-empty-icon"><Link /></el-icon>
      <p>{{ t('tmux.emptyNotConnected') }}</p>
    </div>
    <div v-else-if="!queried" class="tmux-empty">
      <button class="tmux-retry" @click="refreshAll">{{ t('common.refresh') }} · {{ t('tmux.title') }}</button>
    </div>
    <div v-else-if="loadError" class="tmux-empty">
      <el-icon class="tmux-empty-icon tmux-error-icon"><CircleAlert /></el-icon>
      <p class="tmux-error-text">{{ loadError }}</p>
      <button class="tmux-retry" @click="refresh">{{ t('tmux.retry') }}</button>
    </div>
    <div v-else-if="loading && sessions.length === 0" class="tmux-empty">
      <p>{{ t('tmux.loading') }}</p>
    </div>
    <div v-else-if="sessions.length === 0" class="tmux-empty">
      <p>{{ t('tmux.emptyNoSessions') }}</p>
      <button class="tmux-retry" @click="openNewDialog">{{ t('tmux.newSession') }}</button>
    </div>
    <div v-else class="tmux-list" role="list">
      <div v-for="s in sessions" :key="s.name" class="tmux-row" role="listitem" @dblclick="attach(s)">
        <div class="tmux-row-main" :title="t('tmux.attachHint')">
          <span class="tmux-session-name">{{ s.name }}</span>
          <span class="tmux-meta">
            <span class="tmux-windows">{{ s.windows }} {{ t('tmux.windowsUnit') }}</span>
            <span v-if="s.attached > 0" class="tmux-attached">{{ t('tmux.attached') }}</span>
          </span>
        </div>
        <div class="tmux-row-actions">
          <button class="tmux-attach-btn" @click="attach(s)">{{ t('tmux.attach') }}</button>
          <button class="icon-btn" :title="t('tmux.rename')" @click="startRename(s)">
            <el-icon size="0.8125rem"><Pencil /></el-icon>
          </button>
          <button class="icon-btn tmux-kill" :title="t('tmux.kill')" @click="confirmKill(s)">
            <el-icon size="0.8125rem"><Trash2 /></el-icon>
          </button>
        </div>
      </div>
    </div>

    <!-- Key-bindings help: the tmux server's prefix-table bindings, read
         live via `tmux list-keys`. A row's send button types <prefix><key>
         into the attached tmux client, triggering the binding. Collapse
         state is device-local (localStateStore). -->
    <div v-if="canQuery && queried" class="tmux-keys-section">
      <div class="tmux-keys-header-row">
        <button class="tmux-keys-header" @click="toggleKeys">
          <el-icon :size="'0.75rem'">
            <ChevronDown v-if="keysExpanded" /><ChevronRight v-else />
          </el-icon>
          <span>{{ t('tmux.keysTitle') }}</span>
        </button>
        <button class="icon-btn tmux-keys-refresh" :title="t('common.refresh')" @click="loadKeys">
          <el-icon size="0.75rem"><RefreshCw /></el-icon>
        </button>
      </div>
      <div v-if="keysExpanded" class="tmux-keys-list">
        <div v-if="keysLoading" class="tmux-keys-empty">{{ t('tmux.loading') }}</div>
        <div v-else-if="keysError" class="tmux-keys-empty">
          {{ keysError }}
          <button class="tmux-retry" @click="loadKeys">{{ t('tmux.retry') }}</button>
        </div>
        <div v-else-if="commonKeys.length === 0" class="tmux-keys-empty">
          {{ t('tmux.emptyNoKeys') }}
          <button class="tmux-retry" @click="loadKeys">{{ t('tmux.retry') }}</button>
        </div>
        <!-- Single click sends the binding (tooltip says so); the send
             button flips to a check on success instead of a toast. -->
        <div
          v-for="(k, i) in commonKeys"
          :key="i"
          class="tmux-key-row"
          :title="t('tmux.sendHint')"
          @click="sendKey(k)"
        >
          <span class="tmux-key-name">{{ k.key }}</span>
          <span class="tmux-key-cmd">{{ cmdLabel(k) }}</span>
          <button
            class="icon-btn"
            :class="{ 'tmux-key-sent': sentKeys.has(k.key) }"
            :title="t('tmux.sendKey')"
            @click.stop="sendKey(k)"
          >
            <el-icon size="0.75rem"><Check v-if="sentKeys.has(k.key)" /><Send v-else /></el-icon>
          </button>
        </div>
      </div>
    </div>

    <!-- New-session dialog: name required, initial command optional -->
    <el-dialog
      v-model="newDialogVisible"
      :title="t('tmux.newSession')"
      width="22.5rem"
      :close-on-click-modal="false"
      append-to-body
    >
      <el-form require-asterisk-position="right" label-position="top" @submit.prevent="submitNew">
        <el-form-item :label="t('tmux.newName')" required>
          <el-input v-model="newName" :placeholder="t('tmux.newNamePlaceholder')" autofocus />
        </el-form-item>
        <el-form-item :label="t('tmux.newCommand')">
          <el-input v-model="newCommand" :placeholder="t('tmux.newCommandPlaceholder')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="newDialogVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="creating" @click="submitNew">{{ t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { RefreshCw, Plus, Pencil, Trash2, CircleAlert, TerminalSquare, Link, Send, Check, ChevronDown, ChevronRight } from '@lucide/vue'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'
import { usePanelStore } from '../stores/panelStore'
import { useCompanionStore } from '../stores/companionStore'
import { useSessionStore } from '../stores/sessionStore'
import {
  TmuxListSessions,
  TmuxNewSession,
  TmuxKillSession,
  TmuxRenameSession,
  TmuxListKeys,
  TmuxSendKey,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import type { ConnectionConfig } from '../types/session'
import { useLocalStateStore } from '../stores/localStateStore'
import { useConnectionStore } from '../stores/connectionStore'

// Shape of one `tmux ls` row (backend session.TmuxSessionInfo). Declared
// locally: the generated bindings models.js ships no declaration file, and
// importing the generated class would be an implicit any.
interface TmuxSession {
  name: string
  windows: number
  attached: number
  created: number
}

// Shape of one `tmux list-keys -T prefix` row (backend session.TmuxKeyBinding).
interface TmuxKeyBinding {
  table: string
  key: string
  command: string
}

const { t } = useI18n()
const panelStore = usePanelStore()
const companionStore = useCompanionStore()
const sessionStore = useSessionStore()
const localState = useLocalStateStore()
const connectionStore = useConnectionStore()

// ── Active terminal panel (contextual, like the file sidebar) ──
// The tmux sidebar follows the active terminal panel of the active tab:
// SSH first, then WSL, then local — the same precedence as the file
// companion, so both sidebars agree on which host they describe.
const activePanelId = computed<string | null>(() =>
  companionStore.getActiveSshPanelId()
  ?? companionStore.getActiveWslPanelId()
  ?? companionStore.getActiveLocalPanelId()
)

const activePanel = computed(() => (activePanelId.value ? panelStore.getPanel(activePanelId.value) : undefined))
const sessionId = computed(() => activePanel.value?.sessionId ?? null)
const connected = computed(() =>
  !!sessionId.value && sessionStore.getStatus(sessionId.value) === 'connected'
)
const canQuery = computed(() => !!sessionId.value && connected.value)
const autoQuery = computed(() => {
  const panel = activePanel.value
  if (panel?.type === 'local' || panel?.type === 'wsl') return true
  return panel?.type === 'ssh' && panel.config?.sshDiscoveryEnabled !== false &&
    !!panel.sessionId && sessionStore.sessions.get(panel.sessionId)?.sshShellConfirmed === true
})

// ── Listing state ──
const sessions = ref<TmuxSession[]>([])
const queried = ref(false)
const loading = ref(false)
const loadError = ref('')

let listGen = 0
async function refresh() {
  const sid = sessionId.value
  if (!sid || !connected.value) return
  const gen = ++listGen
  queried.value = true
  loading.value = true
  loadError.value = ''
  try {
    const list = await TmuxListSessions(sid)
    if (gen !== listGen) return // stale response: another refresh took over
    sessions.value = list || []
  } catch (e: unknown) {
    if (gen !== listGen) return
    sessions.value = []
    loadError.value = backendErrorText(e)
  } finally {
    if (gen === listGen) loading.value = false
  }
}

// ── Key-bindings help ──
// Prefix-table bindings read from the tmux server; collapsed via the
// device-local store (default expanded). Keys load lazily on first expand.
// Declared BEFORE the panel watch below: the watch is immediate, so its
// callback runs during setup and would hit a temporal-dead-zone
// ReferenceError if these refs came after it.
const keysExpanded = computed(() => !localState.state.tmuxKeysCollapsed)
const keys = ref<TmuxKeyBinding[]>([])
const keysLoading = ref(false)
const keysError = ref('')

function toggleKeys() {
  localState.update({ tmuxKeysCollapsed: keysExpanded.value })
  if (!keysExpanded.value && keys.value.length === 0 && !keysError.value) loadKeys()
}

let keysGen = 0
async function loadKeys() {
  const sid = sessionId.value
  if (!sid || !connected.value) return
  const gen = ++keysGen
  keysLoading.value = true
  keysError.value = ''
  try {
    const result = await TmuxListKeys(sid)
    if (gen === keysGen) keys.value = result || []
  } catch (e: unknown) {
    if (gen !== keysGen) return
    keys.value = []
    keysError.value = backendErrorText(e)
  } finally {
    if (gen === keysGen) keysLoading.value = false
  }
}

// Send triggers the binding: the backend types <prefix><key> into the
// terminal, exactly like the user pressing it (works through nested ssh).
// Success is signalled by the row's send button flipping to a check for a
// moment — no toast; failures still toast.
const sentKeys = ref<Set<string>>(new Set())

async function sendKey(k: TmuxKeyBinding) {
  if (!sessionId.value) return
  try {
    await TmuxSendKey(sessionId.value, k.key)
    sentKeys.value = new Set(sentKeys.value).add(k.key)
    setTimeout(() => {
      const next = new Set(sentKeys.value)
      next.delete(k.key)
      sentKeys.value = next
    }, 1200)
  } catch (e: unknown) {
    msg.error(backendErrorText(e))
  }
}

// ── Common-bindings curation ──
// The full prefix table is long and mostly niche; a binding is listed only
// when BOTH its command verb is common AND its key is one users actually
// press — this drops the command-prompt variants ($ , . / ') that would
// otherwise all show the same label. Each kept row gets a localized label
// (tmux.cmd.<verb>). confirm-before wraps kill-pane/kill-window — resolve
// to the wrapped command's verb.
const COMMON_VERBS = new Set([
  'new-window', 'detach-client', 'next-window', 'previous-window',
  'select-pane', 'split-window', 'kill-pane', 'kill-window',
  'choose-tree', 'display-panes', 'copy-mode', 'paste-buffer',
  'choose-buffer', 'command-prompt', 'list-keys', 'next-layout',
  'resize-pane', 'source-file', 'clock-mode',
])

const COMMON_KEYS = new Set([
  'c', 'd', 'n', 'p', 'w', 's', '&', 'x', 'z', '%', '"', 'Space',
  'o', 'q', '[', ']', '=', ':', '?', 'r', 't', ',', '$',
  'Up', 'Down', 'Left', 'Right',
])

// Display order: grouped by category, everyday actions first, same-category
// rows adjacent (next/previous window side by side, the four pane arrows
// together, …). Bindings absent from the list sort last.
const KEY_ORDER = [
  // Panes & splits
  '"', '%', 'z', 'Up', 'Down', 'Left', 'Right', 'o', 'q', 'x',
  // Windows
  'c', 'n', 'p', ',', '&', 'w',
  // Sessions
  's', '$', 'd',
  // Copy & paste
  '[', ']', '=',
  // Misc
  ':', 'r', 't', 'Space', '?',
]

function cmdVerb(k: TmuxKeyBinding): string {
  const argv = k.command.trim().split(/\s+/)
  if (argv[0] === 'confirm-before') {
    // "confirm-before -p \"kill-window #W? (y/n)\" kill-window" — the -p
    // prompt is a quoted string with spaces, so the wrapped command is the
    // LAST non-flag argument. Strip surrounding quotes (tmux ≥3.4 quotes
    // prompt text; flags like -y may also appear).
    for (let i = argv.length - 1; i >= 1; i--) {
      if (!argv[i].startsWith('-')) {
        return argv[i].replace(/^"+|"+$/g, '')
      }
    }
    return 'confirm-before'
  }
  return argv[0] || ''
}

function cmdLabel(k: TmuxKeyBinding): string {
  const verb = cmdVerb(k)
  if (!COMMON_VERBS.has(verb)) return k.command
  // Same-verb variants get distinct labels from their flags:
  // split-window -h/-v (left-right vs top-bottom), choose-tree -w/-s
  // (windows vs sessions), select-pane -U/-D/-L/-R/-t :.+ (direction).
  if (verb === 'split-window') {
    return /\s-h(\s|$)/.test(k.command) ? t('tmux.cmd.splitWindowH') : t('tmux.cmd.splitWindowV')
  }
  if (verb === 'choose-tree') {
    if (/\s-w(\s|$)/.test(k.command)) return t('tmux.cmd.chooseWindow')
    if (/\s-s(\s|$)/.test(k.command)) return t('tmux.cmd.chooseSession')
    return t('tmux.cmd.choose-tree')
  }
  // command-prompt wrappers are named by the command they run: `,` prompts
  // rename-window, `$` prompts rename-session; the plain `:` binding (and
  // any other variant) falls back to the generic "command prompt" label.
  if (verb === 'command-prompt') {
    if (/rename-window/.test(k.command)) return t('tmux.cmd.renameWindow')
    if (/rename-session/.test(k.command)) return t('tmux.cmd.renameSession')
    return t('tmux.cmd.command-prompt')
  }
  if (verb === 'select-pane') {
    if (/(\s|;)-t\s*:.+\+/.test(k.command)) return t('tmux.cmd.paneNext')
    if (/\s-U(\s|$)/.test(k.command)) return t('tmux.cmd.paneUp')
    if (/\s-D(\s|$)/.test(k.command)) return t('tmux.cmd.paneDown')
    if (/\s-L(\s|$)/.test(k.command)) return t('tmux.cmd.paneLeft')
    if (/\s-R(\s|$)/.test(k.command)) return t('tmux.cmd.paneRight')
    return t('tmux.cmd.select-pane')
  }
  return t(`tmux.cmd.${verb}`)
}

const commonKeys = computed(() => {
  const inSet = keys.value.filter(k => COMMON_VERBS.has(cmdVerb(k)) && COMMON_KEYS.has(k.key))
  const order = (key: string) => {
    const i = KEY_ORDER.indexOf(key)
    return i === -1 ? KEY_ORDER.length : i
  }
  return [...inSet].sort((a, b) => order(a.key) - order(b.key))
})

function refreshAll() {
  refresh()
  if (keysExpanded.value) loadKeys()
}

// Both lists use SSH exec channels, which can disconnect CLI-only devices.
// The session store already observes status events, including reconnects.
watch([sessionId, connected, autoQuery], () => {
  ++listGen
  ++keysGen
  queried.value = false
  sessions.value = []
  loading.value = false
  loadError.value = ''
  keys.value = []
  keysLoading.value = false
  keysError.value = ''
  if (canQuery.value && autoQuery.value) refreshAll()
}, { immediate: true })

// ── Actions ──
// Attach opens a NEW terminal tab from the owning panel's connection config,
// typing `tmux attach -t <name>` through the post-login script (plain tmux
// attach, not control mode — native pane rendering is a later phase). The tab
// title is "<session> · <connection>" so tmux sessions of one host stay
// tellable apart.
//
// The base config is resolved back to the SAVED connection (by id): the
// active panel may itself be a previous attach, whose config.name is already
// "<session> · <connection>" and whose postLoginScript carries an old attach
// line — building on that would chain the title on every click
// ("vv · ss · wer · WSL - Ubuntu").
function attach(s: TmuxSession) {
  const panelCfg = activePanel.value?.config as ConnectionConfig | null | undefined
  if (!panelCfg || !s?.name) return
  const cfg = (panelCfg.id && connectionStore.connections.find(c => c.id === panelCfg.id)) || panelCfg
  const connLabel = cfg.name || `${cfg.user}@${cfg.host}` || cfg.host || ''
  window.dispatchEvent(new CustomEvent('app:connect-terminal', {
    detail: { config: { ...cfg, name: connLabel ? `${s.name} · ${connLabel}` : s.name, postLoginScript: `tmux attach -t ${quoteTmuxName(s.name)}` } },
  }))
}

// POSIX single-quote escaping for the attach script line (mirrors Go's
// shellEscape): names with spaces/quotes must survive the login shell.
function quoteTmuxName(name: string): string {
  return `'` + String(name).replace(/'/g, `'\\''`) + `'`
}

async function confirmKill(s: TmuxSession) {
  if (!sessionId.value) return
  try {
    await ElMessageBox.confirm(
      t('tmux.killConfirm', { name: s.name }),
      t('tmux.killTitle'),
      { confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel'), type: 'warning' }
    )
  } catch {
    return
  }
  try {
    await TmuxKillSession(sessionId.value, s.name)
    await refresh()
  } catch (e: unknown) {
    msg.error(backendErrorText(e))
  }
}

async function startRename(s: TmuxSession) {
  if (!sessionId.value) return
  let newName: string
  try {
    const r = await ElMessageBox.prompt(t('tmux.renamePrompt', { name: s.name }), t('tmux.rename'), {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
      inputValue: s.name,
    })
    newName = (r.value || '').trim()
  } catch {
    return
  }
  if (!newName || newName === s.name) return
  try {
    await TmuxRenameSession(sessionId.value, s.name, newName)
    await refresh()
  } catch (e: unknown) {
    msg.error(backendErrorText(e))
  }
}

// ── New-session dialog ──
const newDialogVisible = ref(false)
const newName = ref('')
const newCommand = ref('')
const creating = ref(false)

function openNewDialog() {
  newName.value = ''
  newCommand.value = ''
  newDialogVisible.value = true
}

async function submitNew() {
  if (!sessionId.value || creating.value) return
  const name = newName.value.trim()
  if (!name) {
    msg.warning(t('tmux.newNameRequired'))
    return
  }
  creating.value = true
  try {
    await TmuxNewSession(sessionId.value, name, newCommand.value.trim())
    newDialogVisible.value = false
    await refresh()
  } catch (e: unknown) {
    msg.error(backendErrorText(e))
  } finally {
    creating.value = false
  }
}
</script>

<style scoped>
.tmux-sidebar {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}

.tmux-header {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.375rem;
  /* Right edge matches the dock strip's close button above (0.375rem) */
  padding: 0.375rem 0.375rem 0.125rem;
  flex-shrink: 0;
}

.tmux-header-actions {
  display: flex;
  gap: 0.125rem;
}

/* Same spec as the file panel's .filter-icon-btn: 1.625rem square, muted
   idle color, standard hover tokens — keeps the toolbar visually uniform
   across sidebar panels. */
.icon-btn {
  width: 1.625rem;
  height: 1.625rem;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  flex-shrink: 0;
  cursor: pointer;
}

.icon-btn:hover:not(:disabled) {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.icon-btn:disabled {
  opacity: 0.4;
  cursor: default;
}

.tmux-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.5rem;
  padding: 1rem;
  color: var(--text-secondary, inherit);
  text-align: center;
  font-size: 0.8125rem;
}

.tmux-empty-icon {
  font-size: 1.75rem;
  opacity: 0.45;
}

.tmux-error-icon {
  color: var(--el-color-danger, #f56c6c);
}

.tmux-error-text {
  word-break: break-word;
  max-width: 100%;
}

.tmux-retry {
  border: 1px solid var(--border-subtle, rgba(128, 128, 128, 0.35));
  background: transparent;
  border-radius: var(--radius-sm);
  padding: 0.25rem 0.75rem;
  font-size: 0.8125rem;
  cursor: pointer;
  color: var(--text-secondary);
}

.tmux-retry:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.tmux-list {
  flex: 1;
  overflow-y: auto;
  padding: 0 0.5rem 0.5rem;
}

.tmux-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.5rem;
  border-radius: 0.5rem;
}

.tmux-row:hover {
  background: var(--bg-hover);
}

.tmux-row-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
}

.tmux-session-name {
  font-size: 0.8125rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tmux-meta {
  display: flex;
  gap: 0.5rem;
  font-size: 0.75rem;
  opacity: 0.7;
}

.tmux-attached {
  color: var(--el-color-success, #67c23a);
}

.tmux-row-actions {
  display: flex;
  gap: 0.125rem;
  align-items: center;
  opacity: 0;
  transition: opacity 0.15s;
}

.tmux-row:hover .tmux-row-actions {
  opacity: 1;
}

.tmux-attach-btn {
  border: 1px solid var(--border-subtle);
  background: transparent;
  border-radius: var(--radius-sm);
  padding: 0.125rem 0.625rem;
  font-size: 0.75rem;
  cursor: pointer;
  white-space: nowrap;
}

.tmux-attach-btn:hover {
  background: var(--bg-hover);
}

.tmux-kill:hover {
  color: var(--el-color-danger, #f56c6c);
}

/* ── Key-bindings help ── */
.tmux-keys-section {
  flex-shrink: 0;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  max-height: 45%;
}

.tmux-keys-header-row {
  display: flex;
  align-items: center;
}

.tmux-keys-header {
  flex: 1;
  min-width: 0;
}

.tmux-keys-refresh {
  /* Align with the dock strip's close button above (0.375rem edge gap) */
  margin-right: 0.375rem;
}

.tmux-keys-header {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.375rem 0.75rem;
  border: none;
  background: transparent;
  cursor: pointer;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--text-muted);
  text-align: left;
}

.tmux-keys-header:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.tmux-keys-list {
  flex: 1;
  overflow-y: auto;
  padding: 0 0.5rem 0.5rem;
}

.tmux-keys-empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.375rem;
  padding: 0.375rem 0.75rem;
  font-size: 0.75rem;
  color: var(--text-muted);
}

.tmux-key-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.125rem 0.5rem;
  border-radius: 0.375rem;
  font-size: 0.75rem;
}

.tmux-key-row:hover {
  background: var(--bg-hover);
}

.tmux-key-row .icon-btn {
  width: 1.375rem;
  height: 1.375rem;
  margin-left: auto;
  opacity: 0;
}

.tmux-key-row:hover .icon-btn {
  opacity: 1;
}

.tmux-key-sent {
  color: var(--el-color-success, #67c23a);
}

.tmux-key-name {
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 0.71875rem;
  color: var(--text-primary);
  white-space: nowrap;
  min-width: 3.5em;
}

.tmux-key-cmd {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-muted);
}
</style>
