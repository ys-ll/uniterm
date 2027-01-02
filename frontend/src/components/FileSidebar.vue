<template>
  <div
    class="companion-sidebar file-sidebar"
  >
    <div v-if="transferOff" class="companion-empty">
      <div class="empty-state">
        <el-icon class="state-icon" :size="18"><FolderLock /></el-icon>
        <span>{{ t('companion.transferDisabled') }}</span>
      </div>
    </div>
    <div v-else-if="!sessionId || connectError" class="companion-empty">
      <!-- Connecting: spinner + label, keeps the panel calm while the
           companion SFTP session is being built. -->
      <div v-if="connecting" class="empty-state">
        <el-icon class="state-icon state-icon-loading" :size="18"><LoaderCircle /></el-icon>
        <span>{{ t('companion.connecting') }}</span>
      </div>
      <!-- Connect failure: friendly title first, raw backend error second
           (kept selectable so users can paste it into issue reports), the
           SCP-switch hint when it applies, and a manual retry action —
           the sidebar has no other recovery path for a failed companion
           session other than switching tabs back and forth. -->
      <div v-else-if="connectError" class="empty-state">
        <el-icon class="state-icon state-icon-error" :size="18"><TriangleAlert /></el-icon>
        <span class="state-title">{{ t('sftp.connectError') }}</span>
        <span class="state-detail">{{ connectError }}</span>
        <span v-if="scpSwitchHintVisible" class="state-hint">{{ t('sftp.scpSwitchHint') }}</span>
        <button class="state-retry" @click="retryConnect">{{ t('sftp.retryConnect') }}</button>
      </div>
      <div v-else class="empty-state">
        <el-icon class="state-icon" :size="18"><Terminal /></el-icon>
        <span>{{ t('companion.needSsh') }}</span>
      </div>
    </div>

    <template v-else>
      <div
        class="file-body"
        :class="{ 'drag-active': dragOver }"
        :id="FILE_DROP_ID"
        data-file-drop-target
        @dragenter.prevent="onDragEnter"
        @dragleave.prevent="onDragLeave"
        @dragover.prevent="onDragOver"
        @drop.prevent="onDropUpload"
      >
        <div v-if="dragOver" class="drop-overlay">
          <span>{{ t('sftp.dropHere') }}</span>
        </div>

        <FileList
          :session-id="sessionId"
          mode="remote"
          breadcrumb-mode="remote"
          :show-send-to-other="false"
          :breadcrumb-path="cwd"
          :breadcrumb-saved-paths="settingsStore.sftpBookmarks.remotePaths"
          :files="files"
          :loading="loading"
          :paste-loading="pasteLoading"
          :cut-item-names="cutItemNames"
          :clipboard-count="clipboardCount"
          :clipboard-mode="clipboard?.mode"
          @navigate="onNavigate"
          :can-back="canBack"
          :can-forward="canForward"
          @back="onBack"
          @forward="onForward"
          @up="onUp"
          @refresh="onRefresh"
          @upload="onUpload"
          @download-to="onDownloadTo"
          @rename="onRename"
          @delete="onDelete"
          @mkdir="onMkdir"
          @symlink="onSymlink"
          :supports-symlink="!isLocalCompanion"
          show-copy-path-to-terminal
          @chmod="onChmod"
          @send-to-other="onDownloadTo"
          @edit="onEditFile"
          @edit-external="onEditExternal"
          @open-with-system="onOpenWithSystem"
          @new-file="onNewFile"
          @copy-to-clipboard="onCopyToClipboard"
          @cut-to-clipboard="onCutToClipboard"
          @paste="onPaste"
          @clear-clipboard="onClearClipboard"
          @cancel-paste="onCancelPaste"
          @open="onEditFile"
          @cancel-load="onCancelLoad"
          @save-bookmark="onSaveBookmark"
          @remove-bookmark="onRemoveBookmark"
          @copy-path-to-terminal="onCopyPathToTerminal"
        />
      </div>

      <!-- Transfer history / progress panel (pinned at the sidebar bottom).
           Defaults to collapsed; a new transfer expands it (see the watcher). -->
      <TransferPanel
        v-model:height="transferHeight"
        :collapsed="sidebarTransferCollapsed"
        @update:collapsed="(v: boolean) => sidebarTransferCollapsed = v"
        resizable
        :tasks="transferTasks"
        @cancel="onCancelTransfer"
        @pause="onPauseTransfer"
        @resume="onResumeTransfer"
        @retry="onRetryTransfer"
        @clearCompleted="clearFinishedTransfers"
      >
        <template #actions>
          <button
            class="filter-icon-btn"
            :class="{ active: followActive }"
            :disabled="!followSupported"
            :title="t('sftp.followPathHint')"
            @click="toggleFollow"
          ><el-icon size="0.875rem"><FolderSync /></el-icon></button>
        </template>
        <template #actions-end>
          <button
            class="filter-icon-btn"
            :disabled="!sessionId"
            :title="t('companion.openSftpTab')"
            @click="openStandaloneSftp"
          ><el-icon size="0.875rem"><ExternalLink /></el-icon></button>
        </template>
      </TransferPanel>
    </template>

    <!-- Change permission dialog (shared with the full SFTP tab) -->
    <FileChmodDialog
      v-model:visible="chmodVisible"
      :name="chmodItem?.name"
      :owner="chmodItem?.owner"
      :group="chmodItem?.group"
      :mode="chmodItem?.mode"
      @confirm="onChmodConfirm"
    />

    <!-- Generic dialog (rename / new dir / new file / new link / delete) -->
    <FileGenericDialog
      v-model:visible="genDlg.visible"
      :title="genDlg.title"
      :type="genDlg.type"
      :input-value="genDlg.inputValue"
      :placeholder="genDlg.placeholder"
      :input2-value="genDlg.inputValue2"
      :input2-placeholder="genDlg.input2Placeholder"
      :message="genDlg.message"
      @update:inputValue="(v: string) => genDlg.inputValue = v"
      @update:input2Value="(v: string) => genDlg.inputValue2 = v"
      @confirm="onGenericConfirm"
      @cancel="onGenericCancel"
    />

    <!-- Overwrite/rename conflict dialog -->
    <FileConflictDialog
      v-model:visible="conflictVisible"
      :files="conflictFiles"
      @resolve="onConflictResolve"
    />

    <!-- Remote file editor (shared CodeMirror dialog) -->
    <FileEditorDialog
      ref="fileEditorRef"
      v-model:visible="editorVisible"
      :session-id="sessionId"
      mode="remote"
      @saved="onRefresh"
    />
  </div>
</template>

<script setup lang="ts">
import { ExternalLink, FolderLock, FolderSync, LoaderCircle, Terminal, TriangleAlert } from '@lucide/vue'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { ElMessageBox } from 'element-plus'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'
import { fileTransferProto, fileTransferDisabled } from '../utils/fileTransferUtils'
import { useCompanionStore } from '../stores/companionStore'
import { usePanelStore } from '../stores/panelStore'
import { useSettingsStore } from '../stores/settingsStore'
import {
  SftpListRemote, SftpChangeRemoteDir, SftpOpenExternalEditor, SftpOpenWithSystem, ListSessions,
  SessionSetCwdTracking, SessionInjectCwdHook,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import {
  useFilePanel, useConflictDialog, useFileDialogs, useFileListing, useChmodDialog,
  useEditorBridge, useDragOver, useNativeFileDrop, remoteFileOps, resolveRemoteTarget, joinPath,
} from '../composables/useFilePanel'
import { bindExtEditUploadedToast } from '../composables/useFilePanel'
import FileList from './FileList.vue'
import type { FileItem } from './FileList.vue'
import TransferPanel from './TransferPanel.vue'
import FileChmodDialog from './FileChmodDialog.vue'
import FileEditorDialog from './FileEditorDialog.vue'
import FileGenericDialog from './FileGenericDialog.vue'
import FileConflictDialog from './FileConflictDialog.vue'
import { Events } from '@wailsio/runtime'
import { watchNewTransferTasks } from '../composables/useTransferTasks'
import { registerTransferRoute } from '../services/transferTaskCenter'
import { queuedSessionWrite } from '../services/sessionWriter'

const { t } = useI18n()
bindExtEditUploadedToast()
const companionStore = useCompanionStore()
const panelStore = usePanelStore()
const settingsStore = useSettingsStore()

const connecting = ref(false)
const connectError = ref('')
// When the companion file session failed to connect: SFTP failures on hosts
// without the subsystem are common, so point at the per-connection transfer
// protocol setting (issue #1341 discussion — no automatic fallback, the
// connection config is the single source of truth). Only SSH panels carry
// the sftp/scp choice; container/wsl companions have their own transports.
const scpSwitchHintVisible = computed(() => {
  if (!connectError.value) return false
  const pid = companionStore.activeFilesPanelId
  const config = pid ? panelStore.getPanel(pid)?.config : undefined
  return !!config && config.type === 'ssh' && fileTransferProto(config) === 'sftp'
})
// File transfer explicitly disabled on the connection ('none', issue #1624):
// the sidebar shows a static notice instead of ever creating a companion
// session — no probing, no error chatter.
const transferOff = computed(() => {
  const pid = companionStore.activeFilesPanelId
  const panel = pid ? panelStore.getPanel(pid) : undefined
  return panel?.type === 'ssh' && fileTransferDisabled(panel.config)
})
// Transfer panel: default height (px), adjustable by dragging its top edge.
const transferHeight = ref(130)
// The transfer panel starts COLLAPSED (only its button bar shows) and a new
// transfer expands it — the user can always re-collapse via the bar's toggle.
const sidebarTransferCollapsed = ref(true)
// Set on unmount so late transfer-done callbacks (routes outlive the
// sidebar's v-if) don't refresh an unmounted component.
let sidebarDisposed = false

let refreshTimer: ReturnType<typeof setTimeout> | null = null
let refreshDebounce: ReturnType<typeof setTimeout> | null = null
// Unique id on this component's drop zone. Wails v3 forwards the id of the
// element the file was dropped on via common:WindowFilesDropped, so keep only
// the drops that actually landed on this sidebar (SFTP panes are also targets).
const FILE_DROP_ID = 'file-sidebar-drop'

const sessionId = computed(() => companionStore.currentSftpSessionId)
const transferKey = computed(() => companionStore.transferKey || 'companion-sftp')
const transferTasks = computed(() => panelStore.peekTransferTasks(transferKey.value))
// Auto-expand the collapsed panel whenever a NEW transfer task appears.
watchNewTransferTasks(() => transferTasks.value, () => { sidebarTransferCollapsed.value = false })
const LIST_TIMEOUT_MS = 20000

function scheduleRefreshRetry() {
  if (refreshTimer) clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => {
    if (sessionId.value && companionStore.filesVisible && files.value.length === 0) {
      onRefresh()
    }
  }, 800)
}

/** Coalesce bursty refresh (transfer complete + delete + mkdir). */
function scheduleRefresh(delay = 250) {
  if (refreshDebounce) clearTimeout(refreshDebounce)
  refreshDebounce = setTimeout(() => {
    refreshDebounce = null
    onRefresh()
  }, delay)
}

/** Manual recovery for the error empty state. ensureConnected clears
 * connectError and rebuilds the companion session (a no-op while the panel
 * is hidden or transfer is disabled). */
function retryConnect() {
  void ensureConnected()
}

async function ensureConnected() {
  const pid = companionStore.activeFilesPanelId
  if (!pid || !companionStore.filesVisible) return
  if (transferOff.value) return
  connecting.value = true
  connectError.value = ''
  try {
    await companionStore.ensureSftp(pid)
    // The session may already have been alive when this view mounted — the
    // sessionId watch only fires on changes, so pull the listing here when
    // it is still empty.
    if (sessionId.value && files.value.length === 0) await onRefresh()
  } catch (e: any) {
    connectError.value = e?.toString?.() || t('companion.listFailed')
  } finally {
    connecting.value = false
  }
}

// Recovery for a listing that hit a dead companion session ("not connected").
// The action is gated by real session state — without this, an unreachable
// host turns every failed list into an immediate re-list and the panel
// refreshes in a tight loop:
// - companion still connecting → wait; its 'connected' status event re-lists.
// - companion connected → transient race, single delayed retry.
// - companion dead → rebuild ONLY while the owning terminal session can still
//   come up; when that one is down too, stay quiet — the terminal's
//   'connected' status hook rebuilds the companion once it reconnects.
async function recoverNotConnected() {
  const sid = sessionId.value
  try {
    const sessions = await ListSessions()
    const st = sessions.find(s => s.id === sid)?.status
    if (st === 'connecting') return
    if (st === 'connected') { scheduleRefreshRetry(); return }
    const pid = companionStore.activeFilesPanelId
    const ownerSid = pid ? panelStore.getPanel(pid)?.sessionId : undefined
    const ownerSt = ownerSid ? sessions.find(s => s.id === ownerSid)?.status : undefined
    if (ownerSt === 'connected' || ownerSt === 'connecting') ensureConnected()
  } catch {
    scheduleRefreshRetry() // status unknown — fall back to the plain retry
  }
}

// Listing / navigation engine (refresh coalescing + retry glue stays here).
const listing = useFileListing({
  sid: () => sessionId.value ?? undefined,
  list: SftpListRemote,
  changeDir: SftpChangeRemoteDir,
  resolveTarget: resolveRemoteTarget,
  listTimeoutMs: LIST_TIMEOUT_MS,
  onListSuccess: () => { connectError.value = '' },
  onListError: (err) => {
    if (/not connected/i.test(err)) {
      // The companion session is gone (e.g. the owning SSH session was
      // reconnected, which orphans the session built against the old
      // connection). Recover by state-gated rebuild/retry, never by an
      // immediate re-list (see recoverNotConnected).
      recoverNotConnected()
      return true
    }
    if (/timeout/i.test(err)) { msg.warning(t('companion.refreshTimeout')); return true }
    return false
  },
})
const { cwd, files, loading, onRefresh, onNavigate, onCancelLoad,
  canBack, canForward, onBack, onForward, onUp } = listing

// Shared dialog + conflict plumbing and the per-panel file actions live in
// the useFilePanel composable (same implementation as the SFTP tab's panes).
const conflicts = useConflictDialog()
const { conflictVisible, conflictFiles, onConflictResolve } = conflicts
const fileDialogs = useFileDialogs()
const { dlg: genDlg, onGenericConfirm, onGenericCancel } = fileDialogs

// Drag-hover + native (OS) file-drop routing. The Wails native drop owns the
// upload when bound; HTML5 drop handling backs off while it is active.
const { dragOver, onDragEnter, onDragLeave, onDragOver, clearDragState } = useDragOver()
const nativeDrop = useNativeFileDrop({
  elementId: FILE_DROP_ID,
  isActive: () => !!companionStore.filesVisible && !!sessionId.value,
  upload: (paths) => { clearDragState(); uploadPaths(paths) },
})
const bindFileDrop = nativeDrop.bind
const unbindFileDrop = nativeDrop.unbind

function onDropUpload(e: DragEvent) {
  e.preventDefault()
  clearDragState()
  // OS file drops are owned by the Wails native file-drop event
  // (common:WindowFilesDropped, routed by element id) and uploaded by
  // absolute path. Nothing to do on the HTML5 side. Do NOT read dropped File
  // objects here: WebView2 does not stream path-backed files' content to page
  // JS, so any in-browser staging silently produces 0-byte uploads.
}

// Open the current companion's file view as a standalone tab. SSH panels open
// an SFTP tab (mirroring the SSH tab's context-menu action); WSL panels open a
// wsl-file tab over the distro; container exec panels open a container-file tab.
function openStandaloneSftp() {
  const pid = companionStore.activeFilesPanelId
  const panel = pid ? panelStore.getPanel(pid) : null
  if (!panel) return
  // Open at the directory the sidebar is currently browsing.
  const initialPath = cwd.value || undefined
  if (companionStore.isContainerExecPanel(pid)) {
    const cfg = panel.config as any
    if (!cfg?.containerExecConnId || !cfg?.containerExecContainerId) return
    window.dispatchEvent(new CustomEvent('app:connect-container-file', {
      detail: { config: { id: cfg.containerExecConnId, name: cfg.name, containerId: cfg.containerExecContainerId }, initialPath },
    }))
    return
  }
  if (companionStore.isLocalPanel(pid)) {
    window.dispatchEvent(new CustomEvent('app:connect-local-file', {
      detail: { ...panel, sourceTabId: panel.tabId, initialPath },
    }))
    return
  }
  const ev = companionStore.isWslPanel(pid) ? 'app:connect-wsl-file' : 'app:connect-sftp'
  // sourceTabId anchors the new tab beside the owning terminal tab
  window.dispatchEvent(new CustomEvent(ev, { detail: { ...panel, sourceTabId: panel.tabId, initialPath } }))
}

// ── "Follow terminal path" (global default + per-panel override) ──
// When effective for the active SSH/WSL/local panel, the sidebar navigates
// whenever the panel's terminal shell reports a cwd change (terminal:cwd,
// emitted by the backend via SSH queries or OSC 7). The global default lives
// in terminal settings (followTerminalPath); a sidebar toggle stores a
// per-panel override until the panel is disposed. Rapid cd chains are
// debounced (trailing) so only the last path navigates.
const followActive = computed(() => companionStore.isFollowPathEnabled(companionStore.activeFilesPanelId))
// Following requires a terminal panel that emits terminal:cwd: SSH (polling),
// WSL (injected prompt hook) and local terminals (OSC-7 scanner; shells with
// prompt integration report on their own, others get the hook injected on
// demand).
const followSupported = computed(() => !!companionStore.activeFilesPanelId)

// Whether the active companion owns a local terminal panel.
const isLocalCompanion = computed(() => companionStore.isLocalPanel(companionStore.activeFilesPanelId))

// In-flight cwd-hook confirmations keyed by terminal session. The "already
// requested" record lives in companionStore so remounting the sidebar for the
// same session never re-asks or re-injects.
const cwdHookPrompts = new Map<string, Promise<boolean>>()

// Asks once per local/WSL session before typing the cwd hook into its shell.
// Resolves true when the session already has the hook or the user confirms;
// false when the user declines.
function ensureCwdHook(pid: string): Promise<boolean> {
  const panel = panelStore.getPanel(pid)
  if (!panel || (panel.type !== 'wsl' && panel.type !== 'local') || !panel.sessionId) {
    return Promise.resolve(true)
  }
  const sid = panel.sessionId
  if (companionStore.isCwdHookRequested(sid)) return Promise.resolve(true)
  const pending = cwdHookPrompts.get(sid)
  if (pending) return pending
  const prompt = (async () => {
    // The WSL cwd hook is typed into the session's shell on demand; ask
    // once per session before the first injection (injecting at session
    // start leaked handshake output into every first login).
    try {
      await ElMessageBox.confirm(t('sftp.cwdHookConfirm'), t('sftp.cwdHookTitle'), {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'info',
      })
    } catch {
      return false // declined: leave follow off
    }
    companionStore.markCwdHookRequested(sid)
    SessionInjectCwdHook(sid).catch((e: unknown) => msg.error(backendErrorText(e)))
    return true
  })().finally(() => {
    cwdHookPrompts.delete(sid)
  })
  cwdHookPrompts.set(sid, prompt)
  return prompt
}

function recordedCwdForPanel(pid: string): string {
  const panel = panelStore.getPanel(pid)
  if (!panel?.sessionId) return ''
  const recorded = companionStore.sessionCwd[panel.sessionId]
  if (!recorded) return ''
  return companionStore.isLocalPanel(pid) ? normalizeLocalCwdReport(recorded) : recorded
}

async function toggleFollow() {
  const pid = companionStore.activeFilesPanelId
  if (!pid) return
  const enabling = !companionStore.isFollowPathEnabled(pid)
  if (enabling && !(await ensureCwdHook(pid))) return
  companionStore.setFollowPath(pid, enabling)
  if (!enabling) return
  // Show the last report immediately; enabling SSH polling refreshes it.
  const recorded = recordedCwdForPanel(pid)
  if (recorded && recorded !== cwd.value) scheduleFollowNavigate(recorded)
}

// Auto-follow path for the global default: when the sidebar opens (or the
// active terminal/settings change while it is open), make sure local/WSL
// sessions have their cwd hook requested and jump to the last recorded cwd.
async function syncAutoFollow() {
  const pid = companionStore.activeFilesPanelId
  if (!pid || !companionStore.filesVisible || !followActive.value) return
  if (!(await ensureCwdHook(pid))) {
    // Decline: keep the panel from prompting again until the user turns
    // follow back on manually.
    if (companionStore.activeFilesPanelId === pid) companionStore.setFollowPath(pid, false)
    return
  }
  if (companionStore.activeFilesPanelId !== pid || !companionStore.isFollowPathEnabled(pid)) return
  const recorded = recordedCwdForPanel(pid)
  if (recorded && recorded !== cwd.value) scheduleFollowNavigate(recorded)
}

watch(
  [
    followActive,
    () => companionStore.filesVisible,
    () => companionStore.activeFilesPanelId,
    () => {
      const pid = companionStore.activeFilesPanelId
      return pid ? panelStore.getPanel(pid)?.sessionId : undefined
    },
  ],
  () => { void syncAutoFollow() },
)

// SSH follows cwd through read-only SFTP/exec queries. WSL reports through its
// automatic prompt hook. No connection-level injection option is needed.
const followTerminalSessionId = computed(() => {
  const pid = companionStore.activeFilesPanelId
  const panel = pid ? panelStore.getPanel(pid) : undefined
  return panel?.type === 'ssh' ? panel.sessionId : undefined
})

function syncCwdTracking() {
  const sid = followTerminalSessionId.value
  if (sid) SessionSetCwdTracking(sid, followActive.value && companionStore.filesVisible).catch(() => {})
}

watch([followTerminalSessionId, followActive, () => companionStore.filesVisible], ([sid], [oldSid]) => {
  if (oldSid && oldSid !== sid) SessionSetCwdTracking(oldSid, false).catch(() => {})
  syncCwdTracking()
}, { immediate: true })

let followTimer: ReturnType<typeof setTimeout> | null = null
function scheduleFollowNavigate(path: string) {
  const ownerPanelId = companionStore.activeFilesPanelId
  const ownerSessionId = ownerPanelId ? panelStore.getPanel(ownerPanelId)?.sessionId : undefined
  if (followTimer) clearTimeout(followTimer)
  followTimer = setTimeout(() => {
    followTimer = null
    // A pending report must not navigate a different tab or a disabled panel.
    if (!ownerPanelId || companionStore.activeFilesPanelId !== ownerPanelId
      || panelStore.getPanel(ownerPanelId)?.sessionId !== ownerSessionId
      || !companionStore.isFollowPathEnabled(ownerPanelId)
      || !companionStore.filesVisible || path === cwd.value) return
    onNavigate(path)
  }, 300)
}

let unsubCwd: (() => void) | null = null

// A local terminal companion browses the local filesystem, whose sessions
// report OSC-7 cwd as "/C:/Users/x" (url.Parse of "file:///C:/..."). The
// sidebar and the local-file session speak the drive-first form ("C:/Users/x").
function normalizeLocalCwdReport(path: string): string {
  return /^\/[A-Za-z]:/.test(path) ? path.slice(1) : path
}

function onTerminalCwd(ev: { data?: unknown }) {
  const p = ev?.data as { sessionId?: string; cwd?: string } | undefined
  if (!p?.sessionId || !p.cwd) return
  // Only the active SSH/WSL/local panel's own terminal session drives navigation.
  const pid = companionStore.activeFilesPanelId
  if (!pid || !companionStore.isFollowPathEnabled(pid)) return
  const panel = panelStore.getPanel(pid)
  if (!panel || panel.sessionId !== p.sessionId) return
  if (companionStore.isLocalPanel(pid)) {
    scheduleFollowNavigate(normalizeLocalCwdReport(p.cwd))
    return
  }
  if (!p.cwd.startsWith('/')) return // Windows paths only apply to local companions
  scheduleFollowNavigate(p.cwd)
}

// "Copy path to terminal" (FileList context menu): the clipboard write already
// happened in FileList. Additionally, type the path at the prompt of the
// terminal panel that owns this sidebar — the SSH (or WSL) panel tracked by the
// companion store, whose panel session IS the terminal. Without one, no-op.
function onCopyPathToTerminal(text: string) {
  const pid = companionStore.activeFilesPanelId
  const sid = pid ? panelStore.getPanel(pid)?.sessionId : null
  if (!sid) return
  // Path only — no trailing newline, so the user can complete the command.
  queuedSessionWrite(sid, text)
}

// ── Change-permission dialog (shared FileChmodDialog) ──
const chmod = useChmodDialog({
  target: (item) => {
    const sid = sessionId.value
    return sid ? { sid, path: joinPath(cwd.value, item.name) } : null
  },
  refresh: scheduleRefresh,
})
const { chmodVisible, chmodItem, onChmod, onChmodConfirm } = chmod

// ── Editor dialog bridge (shared FileEditorDialog) ──
const editor = useEditorBridge({ saved: () => onRefresh() })
const { editorVisible, fileEditorRef } = editor

// ── Shared panel logic (clipboard, dialogs, file ops) — mirrors the SFTP tab ──
// The "new link" entry is always shown: companion panels are SSH (SFTP/SCP) or
// WSL, both of which can create symbolic links.
const {
  clipboard, cutItemNames, clipboardCount, pasteLoading,
  onCopyToClipboard, onCutToClipboard, onClearClipboard, onCancelPaste, onPaste,
  onRename, onDelete, onMkdir, onNewFile, onSymlink,
  onUpload, onDownloadTo,
  onEditFile, onEditExternal, onOpenWithSystem,
  onCancelTransfer, onPauseTransfer, onResumeTransfer, onRetryTransfer, clearFinishedTransfers,
  onSaveBookmark, onRemoveBookmark,
  uploadPaths,
} = useFilePanel({
  sid: () => sessionId.value ?? undefined,
  cwd,
  files,
  refresh: scheduleRefresh,
  ops: remoteFileOps,
  conflicts,
  dialogs: fileDialogs,
  bookmarkMode: 'remote',
  transferTasks: () => transferTasks.value,
  openEditor: (path, title) => editor.openEditor(path, title, 'remote'),
  openExternal: (sid, path, cmd) => SftpOpenExternalEditor(sid, path, cmd),
  openWithSystem: (sid, path) => SftpOpenWithSystem(sid, path),
})

let unsubStatus: (() => void) | null = null
let unsubData: (() => void) | null = null
let unsubExtEdit: (() => void) | null = null

// On disconnect/error nothing will ever complete the in-flight transfers, so
// mark them (and their running files) failed here — otherwise they would sit
// as "running" forever. Failed tasks become retryable in the transfer panel.
function markTransferTasksDisconnected() {
  for (const t of transferTasks.value) {
    if (t.status === 'running' || t.status === 'paused') {
      t.status = 'error'
      t.files.forEach(f => { if (f.status === 'running') f.status = 'failed' })
    }
  }
}

function bindListeners() {
  unsubStatus?.()
  unsubData?.()
  unsubExtEdit?.()
  unsubStatus =Events.On('session:status', (ev) => { const payload: { id: string; status: string } = ev.data;
    if (payload.id === followTerminalSessionId.value && payload.status === 'connected') {
      syncCwdTracking()
      // The owning SSH panel (re)connected — e.g. the user pressed Enter to
      // retry after a drop, which builds a NEW terminal session. The companion
      // SFTP session created against the old connection is dead by then, so
      // rebuild it (a no-op when it is still alive) instead of leaving the
      // file view and drag-drop uploads broken until the user switches tabs
      // back and forth.
      if (companionStore.filesVisible) ensureConnected()
    }
    if (payload.id !== sessionId.value) return
    if (payload.status === 'connected') {
      onRefresh()
    } else if (payload.status === 'error') {
      markTransferTasksDisconnected()
      connectError.value = t('sftp.connectError')
    } else if (payload.status === 'disconnected') {
      markTransferTasksDisconnected()
    }
   })
  unsubData =Events.On('session:data', (ev) => { const payload: { id: string; data: string } = ev.data;
    if (payload.id !== sessionId.value) return
    const connMatch = payload.data.match(/\[Connection failed: ([^\]]+)\]/)
    if (connMatch) {
      // Inline only (issue #1624): no global toasts — hosts without a file
      // transfer service must not spam popups while the sidebar merely sits
      // open; the empty state below surfaces the error when the user looks.
      connectError.value = connMatch[1]
      return
    }
  })

  // External-editor status events (started / uploaded / closed): refresh the
  // listing when edits land back on the remote, like the SFTP tab does.
  unsubExtEdit = Events.On('sftp:extedit', (ev) => {
    const payload = ev?.data as { sessionId?: string; path?: string; status?: string }
    if (payload?.sessionId !== sessionId.value) return
    if (payload.status === 'uploaded') {
      onRefresh()
    }
  })

  // Transfer events are routed app-level by transferTaskCenter keyed by
  // session id. Registering here on every session change keeps one route
  // per (session, list key); earlier routes stay registered so transfers
  // keep updating their list while another terminal is active or the
  // sidebar view is hidden. Routes are dropped when the panel is disposed
  // (companionStore.disposeForPanel).
  const sid = sessionId.value
  const key = companionStore.transferKey
  const pid = companionStore.activeFilesPanelId
  if (sid && key) {
    registerTransferRoute(sid, key, (status) => {
      if (sidebarDisposed || status !== 'done') return
      // Routes outlive panel switches; only refresh when this route's own
      // panel is the one the sidebar is currently showing.
      if (companionStore.activeFilesPanelId !== pid) return
      scheduleRefresh(400)
    })
  }
}

/** Restore this panel's cached listing; returns true if a non-empty cache existed. */
function restoreCache(): boolean {
  const pid = companionStore.activeFilesPanelId
  const sid = sessionId.value
  const cached = pid ? companionStore.getFileViewCache(pid) : null
  if (!cached || !cached.files.length) return false
  // Defer the (possibly huge) reactive assignment to a macrotask (setTimeout
  // 0) so the tab switch paints first. `requestAnimationFrame` is not enough
  // here: rAF callbacks run before the next frame's paint, so the restore
  // would still jank the switch frame itself. setTimeout runs post-paint —
  // the browser paints the switched tab between tasks, then the sidebar pays
  // the reactivity + sort cost. Guarded: if the user switched panels before
  // the callback fires, the stale restore is dropped.
  setTimeout(() => {
    if (companionStore.activeFilesPanelId !== pid || sessionId.value !== sid) return
    cwd.value = cached.cwd
    files.value = cached.files as FileItem[]
  }, 0)
  return true
}

// immediate: covers mounting AFTER the session already exists (e.g. the
// panel was docked elsewhere when its SSH connection opened) — without it
// the watch only fires on changes and a first mount would stay empty.
watch(sessionId, async (sid) => {
  // Re-entering an already-visited tab: restore its cached listing instead of
  // re-fetching it, so switching back shows the previous content instantly.
  if (restoreCache()) {
    if (sid) bindListeners()
    return
  }
  files.value = []
  cwd.value = ''
  if (!sid) return
  bindListeners()
  try {
    const sessions = await ListSessions()
    const sess = sessions.find(s => s.id === sid)
    if (sess?.status === 'connected') await onRefresh()
    else scheduleRefreshRetry()
  } catch {
    scheduleRefreshRetry()
  }
}, { immediate: true })

// Persist the current listing per files panel so a later switch-back can restore it.
watch([files, cwd], () => {
  const pid = companionStore.activeFilesPanelId
  if (!pid) return
  companionStore.setFileViewCache(pid, { cwd: cwd.value, files: files.value })
})

watch(() => companionStore.filesVisible, (v) => {
  if (v) {
    ensureConnected()
    bindFileDrop()
  } else {
    unbindFileDrop()
  }
})

watch(() => companionStore.activeFilesPanelId, () => {
  if (companionStore.filesVisible) ensureConnected()
})

onMounted(() => {
  bindListeners()
  // Terminal cwd reports (SSH SFTP/exec polling / WSL shell integration).
  unsubCwd = Events.On('terminal:cwd', onTerminalCwd)
  // Re-mounting after the view was hidden (e.g. switching files<->monitor):
  // restore this panel's cached listing since the session didn't change.
  restoreCache()
  if (companionStore.filesVisible) {
    ensureConnected()
    bindFileDrop()
    void syncAutoFollow()
  }
})

onUnmounted(() => {
  const terminalSid = followTerminalSessionId.value
  if (terminalSid) SessionSetCwdTracking(terminalSid, false).catch(() => {})
  sidebarDisposed = true
  unsubStatus?.()
  unsubData?.()
  unsubExtEdit?.()
  unsubCwd?.()
  unbindFileDrop()
  if (refreshTimer) clearTimeout(refreshTimer)
  if (followTimer) clearTimeout(followTimer)
})
</script>

<style scoped>
.companion-sidebar {
  background: transparent;
  display: flex;
  flex-direction: column;
  position: relative;
  flex: 1 1 0;
  width: 100%;
  height: auto;
  min-height: 0;
  overflow: hidden;
}
.companion-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.5rem 0.375rem;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--text-primary);
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}
.companion-actions {
  display: flex;
  gap: 0.125rem;
  align-items: center;
}
.filter-icon-btn {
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
}
.filter-icon-btn:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
}
.filter-icon-btn:disabled {
  opacity: 0.4;
}
.filter-icon-btn.active {
  color: var(--accent);
  background: var(--accent-subtle);
}
.companion-empty {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  font-size: 0.75rem;
  padding: 1rem;
  text-align: center;
}
/* Structured empty/error state: icon → title → detail → hint → action,
 * stacked vertically. The raw error is kept selectable so users can copy
 * it into bug reports; the friendly title carries the meaning. */
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.375rem;
  max-width: 100%;
}
.state-icon {
  color: var(--text-muted);
  opacity: 0.85;
}
.state-icon-error {
  color: var(--danger);
  opacity: 1;
}
.state-icon-loading {
  color: var(--text-secondary);
  animation: companion-state-spin 1.2s linear infinite;
}
.state-title {
  color: var(--text-primary);
  font-weight: 600;
}
.state-detail {
  color: var(--text-muted);
  font-size: 0.6875rem;
  line-height: 1.4;
  word-break: break-word;
  max-width: 100%;
  user-select: text;
  -webkit-user-select: text;
}
.state-hint {
  color: var(--text-secondary);
  line-height: 1.45;
}
.state-retry {
  margin-top: 0.25rem;
  padding: 0.25rem 0.875rem;
  font-size: 0.75rem;
  line-height: 1.4;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
}
.state-retry:hover {
  color: var(--text-primary);
  background: var(--bg-hover);
  border-color: var(--border-hover, var(--accent));
}
@keyframes companion-state-spin {
  to { transform: rotate(360deg); }
}
.file-body {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-height: 0;
  position: relative;
}
.file-body.drag-active {
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}
.drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--scrim, rgba(0, 0, 0, 0.45));
  pointer-events: none;
}
.drop-overlay span {
  font-size: 0.875rem;
  color: var(--text-primary);
  padding: 0.75rem 1.5rem;
  border: 0.125rem dashed var(--border-hover, var(--accent));
  border-radius: var(--radius-sm);
  background: var(--bg-elevated, rgba(0, 0, 0, 0.35));
}
.companion-editor-meta {
  margin-bottom: 0.5rem;
}
.lang-badge {
  display: inline-block;
  font-size: 0.6875rem;
  padding: 0.125rem 0.5rem;
  border-radius: 62.4375rem;
  background: var(--bg-hover, rgba(255,255,255,0.08));
  color: var(--text-secondary);
}
.companion-editor-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  width: 100%;
}
.companion-editor-opts {
  display: flex;
  gap: 0.5rem;
}
</style>
