<template>
  <div class="sftp-tab-content">
    <div ref="panesRef" class="panes-area">
      <div
        v-if="!webServerMode"
        ref="localPaneRef"
        class="local-pane"
        :style="localPaneWidth ? { flexBasis: localPaneWidth + 'px' } : undefined"
        @dragover.prevent="onDragOver"
        @dragenter.prevent="onDragEnter('local')"
        @dragleave="onDragLeave('local')"
        @drop.capture="onDropLocal"
      >
        <div v-if="dragOverLocal" class="drop-overlay">
          <span>{{ t('sftp.dropHere') }}</span>
        </div>
        <FileList
          :session-id="panel?.sessionId"
          mode="local"
          breadcrumb-mode="local"
          :breadcrumb-path="localCwd"
          :breadcrumb-drives="localDrives"
          :breadcrumb-saved-paths="settingsStore.sftpBookmarks.localPaths"
          :files="localFiles"
          :loading="loadingLocal"
          :paste-loading="pasteLoadingLocal"
          :cut-item-names="localCutItemNames"
          :clipboard-count="localClipboardCount"
          :clipboard-mode="localClipboard?.mode"
          :can-back="localCanBack"
          :can-forward="localCanForward"
          @back="onLocalBack"
          @forward="onLocalForward"
          @up="onLocalUp"
          @navigate="onLocalNavigate"
          @send-to-other="onSendToRemote"
          @rename="onLocalRename"
          @delete="onLocalDelete"
          @refresh="onRefreshLocal"
          @mkdir="onLocalMkdir"
          @edit="onLocalEditFile"
          @edit-external="onLocalEditExternal"
          @open-with-system="onLocalOpenWithSystem"
          @open-in-explorer="onLocalOpenInExplorer"
          @new-file="onLocalNewFile"
          @copy-to-clipboard="onLocalCopyToClipboard"
          @cut-to-clipboard="onLocalCutToClipboard"
          @paste="onLocalPaste"
          @cancel-paste="onLocalCancelPaste"
          @clear-clipboard="onLocalClearClipboard"
          @open="onLocalEditFile"
          @cancel-load="onCancelLoadLocal"
          @save-bookmark="onLocalSaveBookmark"
          @remove-bookmark="onLocalRemoveBookmark"
          toolbar-layout="flat"
        />
      </div>
      <!-- Drag divider: adjusts the local/remote pane split, same interaction
           as DBTabContent's tree resizer (mousedown + document mousemove).
           The .sftp-resizer class registers it with SplitterCrossings so the
           junction with the transfer panel's horizontal handle gets a
           four-way grip. -->
      <div
        v-if="!webServerMode"
        class="sftp-resizer"
        @mousedown="onDividerDown"
      />
      <div
        class="remote-pane"
        :id="remoteDropId"
        data-file-drop-target
        @dragover.prevent="onDragOver"
        @dragenter.prevent="onDragEnter('remote')"
        @dragleave="onDragLeave('remote')"
        @drop.capture="onDropRemote"
      >
        <div v-if="dragOverRemote" class="drop-overlay">
          <span>{{ t('sftp.dropHere') }}</span>
        </div>
        <FileList
          :session-id="panel?.sessionId"
          mode="remote"
          breadcrumb-mode="remote"
          :breadcrumb-path="cwd"
          :breadcrumb-saved-paths="settingsStore.sftpBookmarks.remotePaths"
          :files="remoteFiles"
          :loading="loadingRemote"
          :paste-loading="pasteLoadingRemote"
          :cut-item-names="cutItemNames"
          :clipboard-count="clipboardCount"
          :clipboard-mode="clipboard?.mode"
          :can-back="remoteCanBack"
          :can-forward="remoteCanForward"
          @back="onRemoteBack"
          @forward="onRemoteForward"
          @up="onRemoteUp"
          @navigate="onRemoteNavigate"
          @send-to-other="onSendToLocal"
          @rename="onRename"
          @delete="onDelete"
          @refresh="onRefreshRemote"
          @mkdir="onMkdir"
          @symlink="onSymlink"
          :supports-symlink="remoteSupportsSymlink"
          :supports-share-link="remoteSupportsShareLink"
          @share-link="onShareLink"
          @chmod="(item: FileItem) => onChmod(item, 'remote')"
          @upload="onUpload"
          @download-to="onDownloadTo"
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
          @cancel-load="onCancelLoadRemote"
          @save-bookmark="onSaveBookmark"
          @remove-bookmark="onRemoveBookmark"
          toolbar-layout="flat"
        />
      </div>
    </div>
    <!-- The panel bar is always visible; collapsing hides only the task list
         (the persisted flag now tracks "list expanded", default collapsed). -->
    <TransferPanel
      v-model:height="transferHeight"
      :collapsed="!settingsStore.sftpTransferPanelVisible"
      @update:collapsed="(v: boolean) => settingsStore.sftpTransferPanelVisible = !v"
      resizable
      :tasks="transferTasks"
      @cancel="onCancelTransfer"
      @pause="onPauseTransfer"
      @resume="onResumeTransfer"
      @retry="onRetryTransfer"
      @clearCompleted="clearFinishedTransfers"
    />

    <!-- Custom Dialog (shared) -->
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

    <!-- Change permission dialog (shared with the file sidebar) -->
    <FileChmodDialog
      v-model:visible="chmodVisible"
      :name="chmodItem?.name"
      :owner="chmodItem?.owner"
      :group="chmodItem?.group"
      :mode="chmodItem?.mode"
      @confirm="onChmodConfirm"
    />

    <!-- Editor Dialog (shared CodeMirror editor) -->
    <FileEditorDialog
      ref="fileEditorRef"
      v-model:visible="editorVisible"
      :session-id="panel?.sessionId"
      :mode="editorMode"
      @saved="onEditorSaved"
    />

    <!-- Conflict Dialog (shared) -->
    <FileConflictDialog
      v-model:visible="conflictVisible"
      :files="conflictFiles"
      @resolve="onConflictResolve"
    />

    <!-- Share-link dialog (S3 presigned URLs) -->
    <FileShareLinkDialog ref="shareLinkRef" v-model:visible="shareLinkVisible" />

  </div>
</template>

<script setup lang="ts">
import { ref, computed, inject, onMounted, onUnmounted, onActivated, onDeactivated, watch } from 'vue'

import { msg } from '../services/message'
import { isAuthFailureError, isHttpAuthRejection } from '../utils/authError'
import { applyRetryCredentials } from '../composables/applyRetryCredentials'
import type { CredentialResult } from './CredentialPrompt.vue'
import type { ConnectionConfig } from '../types/session'
import { usePanelStore } from '../stores/panelStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useI18n } from '../i18n'
import {
  SftpListRemote, SftpListLocal, SftpListLocalDrives,
  SftpChangeRemoteDir, SftpChangeLocalDir,
  SftpOpenExternalEditor, OpenExternalEditorLocal, ListSessions,
  SftpOpenWithSystem, OpenWithSystemLocal, OpenPathInExplorer,
} from '../../bindings/github.com/ys-ll/uniterm/app'
import { isWebServerMode } from '../services/webSftpBridge'

import FileList from './FileList.vue'
import TransferPanel from './TransferPanel.vue'
import FileChmodDialog from './FileChmodDialog.vue'
import FileEditorDialog from './FileEditorDialog.vue'
import FileGenericDialog from './FileGenericDialog.vue'
import FileConflictDialog from './FileConflictDialog.vue'
import FileShareLinkDialog from './FileShareLinkDialog.vue'
import type { FileItem } from './FileList.vue'
import {
  useFilePanel, useConflictDialog, useFileDialogs, useFileListing, useChmodDialog,
  useEditorBridge, useNativeFileDrop, remoteFileOps, localFileOps, createSendToOther,
  resolveRemoteTarget, resolveLocalTarget, joinPath,
} from '../composables/useFilePanel'
import { reconnectFileTransferPanel, invalidateReconnect, isPanelReconnecting, getReconnectError } from '../composables/usePanelReconnect'
import { isConnectionLostError, supportsRemoteSymlink, supportsShareLink } from '../utils/fileTransferUtils'
import { bindExtEditUploadedToast } from '../composables/useFilePanel'
import { Events } from '@wailsio/runtime'
import { watchNewTransferTasks } from '../composables/useTransferTasks'
import { registerTransferRoute, unregisterTransferRoute } from '../services/transferTaskCenter'

const props = defineProps<{
  panelId: string
}>()

const panelStore = usePanelStore()
const settingsStore = useSettingsStore()
// The "local" pane browses the worker's filesystem — meaningless (and
// misleading) in a browser deployment; show a full-width remote pane there.
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })
const transferTasks = panelStore.getTransferTasks(props.panelId)
const transferHeight = ref(130)

// ── Local/remote pane split ──
// Same pattern as DBTabContent's tree resizer: the local pane holds a fixed
// pixel width (delta-tracked from drag start via document-level mousemove /
// mouseup), the remote pane takes the rest with flex:1. 0 = untouched, the
// CSS default 50/50 split applies. Persisted per client in localStorage.
const PANE_WIDTH_KEY = 'sftpPaneWidth'
const localPaneWidth = ref(Math.max(0, Number(localStorage.getItem(PANE_WIDTH_KEY)) || 0))
const localPaneRef = ref<HTMLElement>()
const panesRef = ref<HTMLElement>()
let resizeStartX = 0
let resizeStartWidth = 0

function onDividerDown(e: MouseEvent) {
  // Block the mousedown default action so the drag cannot promote into a text
  // selection / native drag (same guard as DBTabContent.onResizeStart).
  e.preventDefault()
  resizeStartX = e.clientX
  resizeStartWidth = localPaneRef.value?.getBoundingClientRect().width
    || (panesRef.value ? (panesRef.value.getBoundingClientRect().width - 4) / 2 : 400)
  document.addEventListener('mousemove', onDividerMove)
  document.addEventListener('mouseup', onDividerEnd)
}

function onDividerMove(e: MouseEvent) {
  const area = panesRef.value
  // Clamp: 220px floor for the local pane, and always leave ≥260px for the
  // remote pane so it never collapses.
  const max = area ? area.getBoundingClientRect().width - 260 : 800
  localPaneWidth.value = Math.max(220, Math.min(max, resizeStartWidth + (e.clientX - resizeStartX)))
}

function onDividerEnd() {
  document.removeEventListener('mousemove', onDividerMove)
  document.removeEventListener('mouseup', onDividerEnd)
  localStorage.setItem(PANE_WIDTH_KEY, String(localPaneWidth.value))
}
const { t } = useI18n()
bindExtEditUploadedToast()
const panel = computed(() => panelStore.getPanel(props.panelId))
// Provided by App.vue; same credential dialog the SSH terminal panels use to
// re-prompt on an auth rejection. Defaults to a no-op so this component keeps
// working in any test/preview context that lacks the provider.
const showCredentialDialog = inject<(
  title: string,
  subtitle: string,
  fields: ('user' | 'password')[],
  initialUser?: string,
  initialPassword?: string
) => Promise<CredentialResult | null>>('showCredentialDialog', () => Promise.resolve(null))
// "New link" exists only for backends with link semantics (SFTP/SCP/WSL).
const remoteSupportsSymlink = computed(() => supportsRemoteSymlink(panel.value?.config ?? undefined))
// "Share link" exists only for S3 (presigned URLs).
const remoteSupportsShareLink = computed(() => supportsShareLink(panel.value?.config ?? undefined))

// ── Share-link dialog (S3 presigned URL) ──
const shareLinkRef = ref<InstanceType<typeof FileShareLinkDialog> | null>(null)
const shareLinkVisible = ref(false)

function onShareLink(item: FileItem) {
  const sid = panel.value?.sessionId
  if (!sid) return
  shareLinkRef.value?.open(sid, joinPath(cwd.value, item.name))
}

const localDrives = ref<string[]>([])
const dragOverLocal = ref(false)
const dragOverRemote = ref(false)
const dragSource = ref<'local' | 'remote' | null>(null)
let dragEnterLocalCount = 0
let dragEnterRemoteCount = 0

// Unique id on this tab's remote-pane drop zone. Wails v3 forwards the id of the
// element a file was dropped on via common:WindowFilesDropped, and the file
// sidebar also acts as a drop target, so only keep drops that landed here.
const remoteDropId = (crypto.randomUUID?.() ||
  `sftp-remote-drop-${Date.now()}-${Math.random().toString(36).slice(2)}`)

// Editor dialog (shared FileEditorDialog with CodeMirror)
const editor = useEditorBridge({
  saved: () => (editorMode.value === 'local' ? onRefreshLocal('') : onRefreshRemote('')),
})
const { editorVisible, editorMode, fileEditorRef, onEditorSaved } = editor

// Change-permission dialog state (rendered by the shared FileChmodDialog).
const chmod = useChmodDialog({
  target: (item, ctx) => {
    const sid = panel.value?.sessionId
    if (!sid) return null
    const pane = (ctx as 'local' | 'remote' | undefined) ?? 'remote'
    const baseDir = pane === 'local' ? localCwd.value : cwd.value
    return { sid, path: joinPath(baseDir, item.name) }
  },
  refresh: () => onRefreshRemote(''),
})
const { chmodVisible, chmodItem, onChmod, onChmodConfirm } = chmod

// ── Shared per-panel logic (clipboard, dialogs, file ops) — one instance per pane ──
const conflicts = useConflictDialog()
const { conflictVisible, conflictFiles, onConflictResolve } = conflicts
const fileDialogs = useFileDialogs()
const { dlg: genDlg, onGenericConfirm, onGenericCancel } = fileDialogs

// ── Listing / navigation engine — one instance per pane ──
// A directory stashed on the panel (terminal cwd via "open SFTP", or the
// sidebar's current dir via "open standalone tab") seeds the remote pane's
// first listing and is consumed once — later reconnects restore the pane's
// own cwd instead.
const initialRemoteDir = panel.value?.initialPath || ''
if (panel.value && initialRemoteDir) panel.value.initialPath = undefined
const remoteListing = useFileListing({
  sid: () => panel.value?.sessionId ?? undefined,
  list: SftpListRemote,
  changeDir: SftpChangeRemoteDir,
  resolveTarget: resolveRemoteTarget,
  initialDir: initialRemoteDir || undefined,
  onListError: onRemoteListError,
})
const localListing = useFileListing({
  sid: () => panel.value?.sessionId ?? undefined,
  list: SftpListLocal,
  changeDir: SftpChangeLocalDir,
  resolveTarget: resolveLocalTarget,
  // No initialDir: an empty dir lets the backend answer with its own localCwd,
  // which starts at the home directory. Passing '/' here used to override that
  // and open the pane at the filesystem root, several clicks from ~ (#947).
  afterList: async (dir) => {
    const sid = panel.value?.sessionId
    if (!sid || !/^[A-Za-z]:\\$/.test(dir)) return
    try {
      const drives = await SftpListLocalDrives(sid)
      localDrives.value = drives.map(d => d.name)
    } catch {}
  },
})
const {
  cwd, files: remoteFiles, loading: loadingRemote,
  onRefresh: onRefreshRemote, onNavigate: onRemoteNavigate, onCancelLoad: onCancelLoadRemote,
  canBack: remoteCanBack, canForward: remoteCanForward,
  onBack: onRemoteBack, onForward: onRemoteForward, onUp: onRemoteUp,
} = remoteListing
const {
  cwd: localCwd, files: localFiles, loading: loadingLocal,
  onRefresh: onRefreshLocal, onNavigate: onLocalNavigate, onCancelLoad: onCancelLoadLocal,
  canBack: localCanBack, canForward: localCanForward,
  onBack: onLocalBack, onForward: onLocalForward, onUp: onLocalUp,
} = localListing

// Auto-reconnect when a remote listing/navigation hits a dead session (used to
// toast "connection lost" on every refresh with no way back except closing the
// tab). A disconnect is detected either from the error wording or from the
// session's own status; then the shared panel-reconnect flow (same one the tab
// right-click 「重连」 uses) brings up a fresh session and the listing reloads
// once. Returns true so the generic error toast is suppressed whenever we took
// over — including when the reconnect itself failed (it reports its own error).
async function onRemoteListError(err: string): Promise<boolean> {
  const panel = panelStore.getPanel(props.panelId)
  if (!panel?.config) return false
  // A 401 on a listing/refresh means the stored credentials are stale. For
  // WebDAV the backend's Connect() only verifies with an OPTIONS request
  // (often allowed anonymously for CORS), so a wrong password surfaces on the
  // first read (PROPFIND) — never at connect time. The session still reports
  // 'connected', so handleConnectError is not triggered and the listing would
  // otherwise just toast a generic error with no way back. Reprompt the creds
  // directly here instead. Only HTTP 401 qualifies: "permission denied" on one
  // directory is an ACL failure, not a stale credential.
  if (isHttpAuthRejection(err) && isPasswordAuthConfig(panel.config)) {
    startCredentialReprompt(panel.config)
    return true
  }
  let connected = false
  try {
    const sessions = await ListSessions()
    connected = sessions.find(s => s.id === panel.sessionId)?.status === 'connected'
  } catch { /* status unknown — treat as disconnected */ }
  if (connected && !isConnectionLostError(err)) return false
  if (!isPanelReconnecting(props.panelId)) {
    msg.warning(t('sftp.reconnecting'))
  }
  try {
    const newId = await reconnectFileTransferPanel(props.panelId)
    if (newId) {
      // Restore the previous directory (including SMB share mounts) and
      // refresh the local pane through the same idempotent connected loader
      // used by the session:status path.
      await loadConnectedSession(newId)
    }
    // A returned null means the reconnect session failed. The captured error
    // was surfaced by handleConnectError (auth dialog / concrete toast).
  } catch (e: any) {
    msg.error(t('tab.reconnectFailed', { error: e?.message || String(e) }))
  }
  return true
}

const remotePanel = useFilePanel({
  sid: () => panel.value?.sessionId,
  cwd: remoteListing.cwd,
  files: remoteListing.files,
  refresh: () => onRefreshRemote(),
  ops: remoteFileOps,
  conflicts,
  dialogs: fileDialogs,
  transferTasks: () => transferTasks,
  openEditor: (path, title) => fileEditorRef.value?.open(path, title, 'remote') ?? Promise.resolve(),
  openExternal: (sid, path, cmd) => SftpOpenExternalEditor(sid, path, cmd),
  openWithSystem: (sid, path) => SftpOpenWithSystem(sid, path),
  bookmarkMode: 'remote',
  // Upload/download pickers open at the local pane's directory, so the two
  // halves of the tab stay in step.
  localCwd: () => localListing.cwd.value,
})
const localPanel = useFilePanel({
  sid: () => panel.value?.sessionId,
  cwd: localListing.cwd,
  files: localListing.files,
  refresh: () => onRefreshLocal(),
  ops: localFileOps,
  conflicts,
  dialogs: fileDialogs,
  transferTasks: () => transferTasks,
  openEditor: (path, title) => fileEditorRef.value?.open(path, title, 'local') ?? Promise.resolve(),
  openExternal: (_sid, path, cmd) => OpenExternalEditorLocal(path, cmd),
  openWithSystem: (_sid, path) => OpenWithSystemLocal(path),
  bookmarkMode: 'local',
})
const {
  clipboard, cutItemNames, clipboardCount, pasteLoading: pasteLoadingRemote,
  onCopyToClipboard, onCutToClipboard, onClearClipboard, onCancelPaste, onPaste,
  onRename, onDelete, onMkdir, onNewFile, onSymlink,
  onUpload, onDownloadTo,
  onEditFile, onEditExternal, onOpenWithSystem,
  onCancelTransfer, onPauseTransfer, onResumeTransfer, onRetryTransfer, clearFinishedTransfers,
  onSaveBookmark, onRemoveBookmark,
  uploadPaths,
} = remotePanel
const {
  clipboard: localClipboard, cutItemNames: localCutItemNames,
  clipboardCount: localClipboardCount, pasteLoading: pasteLoadingLocal,
  onCopyToClipboard: onLocalCopyToClipboard, onCutToClipboard: onLocalCutToClipboard,
  onClearClipboard: onLocalClearClipboard, onCancelPaste: onLocalCancelPaste,
  onPaste: onLocalPaste, onRename: onLocalRename, onDelete: onLocalDelete,
  onMkdir: onLocalMkdir, onNewFile: onLocalNewFile,
  onEditFile: onLocalEditFile, onEditExternal: onLocalEditExternal, onOpenWithSystem: onLocalOpenWithSystem,
  onSaveBookmark: onLocalSaveBookmark, onRemoveBookmark: onLocalRemoveBookmark,
} = localPanel

async function onLocalOpenInExplorer(item?: FileItem) {
  const target = item ? joinPath(localCwd.value, item.name) : localCwd.value
  if (!target) return
  try {
    await OpenPathInExplorer(target)
  } catch (e: any) {
    msg.error(String(e?.message ?? e))
  }
}

let unsubscribe: (() => void) | null = null
let unsubscribeStatus: (() => void) | null = null
let unsubscribeExt: (() => void) | null = null
let initialNavDone = false
// Session id whose connected load or failure handling has already run. Unlike
// a one-shot boolean, this lets every NEW session (manual tab reconnect,
// auto-reconnect, credential retry) load again while still suppressing a
// duplicate load for the same session (connected event + polling probe).
let loadedSid: string | null = null
// Session id currently polled by probeConnectAndLoad (single-flight guard so
// the immediate watcher and onMounted do not start two polling loops).
let probingSid: string | null = null

// On disconnect/error nothing will ever complete the in-flight transfers, so
// mark them (and their running files) failed here — otherwise they would sit
// as "running" forever. Failed tasks become retryable in the transfer panel.
function markTransferTasksDisconnected() {
  for (const t of transferTasks) {
    if (t.status === 'running' || t.status === 'paused') {
      t.status = 'error'
      t.files.forEach(f => { if (f.status === 'running') f.status = 'failed' })
    }
  }
}

// File-transfer panels connect asynchronously in a backend goroutine, so a
// failure surfaces as a 'session:status' event (carrying errorMessage) followed
// by a 'session:data' line ("[Connection failed: ...]"). Both routes funnel
// through reportConnectError so one failure is handled exactly once: an auth
// rejection re-prompts for credentials and reconnects; anything else toasts
// the concrete error text (instead of the protocol-agnostic "SFTP 连接失败"
// which mislabels WebDAV/FTP).
const PASSWORD_AUTH_TYPES = ['ssh', 'sftp', 'scp', 'ftp', 'smb', 'webdav']
const NON_PASSWORD_AUTH_TYPES = ['key', 'keyText', 'kerberos', 'agent', 'identity']

function isPasswordAuthConfig(cfg: ConnectionConfig | null | undefined): boolean {
  return !!cfg
    && PASSWORD_AUTH_TYPES.includes(cfg.type)
    && !NON_PASSWORD_AUTH_TYPES.includes(cfg.authType)
}

// Session id whose connect failure was already reported to the user (toast
// dedupe). Keyed by session id so a manual reconnect's failure is not swallowed
// by a previous session's handling.
let handledErrorSid: string | null = null
let genericToastSid: string | null = null
// Guards the credential-reprompt dialog against re-entry.
let authPromptOpen = false
let promptToken = 0
// Monotonic counter used to invalidate stale credential-reprompt loops: a
// connected event bumps it so a dialog loop superseded by a session that
// actually connected exits instead of re-asking the user.
let repromptEpoch = 0
// The backend emits a bare StatusError (from session.Connect's setStatus) ahead
// of failSessionConnect's event that carries the real errorMessage. Defer the
// bare one briefly so the concrete message decides auth vs. non-auth.
let bareErrorTimer: ReturnType<typeof setTimeout> | null = null
let bareErrorSid: string | null = null
const BARE_ERROR_GRACE_MS = 200

function clearBareErrorTimer() {
  if (bareErrorTimer) {
    clearTimeout(bareErrorTimer)
    bareErrorTimer = null
  }
  bareErrorSid = null
}

function errorText(e: unknown): string {
  return (e as any)?.message || String(e)
}

function toastErrorOnce(sid: string, message: string, generic = false) {
  if (handledErrorSid === sid) {
    // A concrete message supersedes an earlier generic fallback toast.
    if (generic || genericToastSid !== sid) return
  }
  handledErrorSid = sid
  genericToastSid = generic ? sid : null
  msg.error(message)
}

function reportConnectError(sid: string, errorMessage?: string) {
  if (!sid || sid !== panel.value?.sessionId) return
  if (!errorMessage) {
    if (bareErrorTimer) clearTimeout(bareErrorTimer)
    bareErrorSid = sid
    bareErrorTimer = setTimeout(() => {
      bareErrorTimer = null
      const pendingSid = bareErrorSid
      bareErrorSid = null
      if (pendingSid && pendingSid === panel.value?.sessionId) {
        handleConnectError(pendingSid)
      }
    }, BARE_ERROR_GRACE_MS)
    return
  }
  clearBareErrorTimer()
  handleConnectError(sid, errorMessage)
}

function handleConnectError(sid: string, errorMessage?: string) {
  if (!sid || sid !== panel.value?.sessionId) return
  const cfg = panel.value?.config
  if (!cfg) return
  if (errorMessage) {
    if (isPasswordAuthConfig(cfg) && isAuthFailureError(errorMessage)) {
      // While the reprompt loop is active, a retry failure is consumed by the
      // loop itself (it re-prompts only for further auth rejections).
      if (!authPromptOpen) startCredentialReprompt(cfg)
      return
    }
    toastErrorOnce(sid, errorMessage)
    return
  }
  // No concrete error text survived the grace window. Do not assume this is an
  // auth rejection: report it as a generic failure.
  toastErrorOnce(sid, t('sftp.connectError'), true)
}

function startCredentialReprompt(cfg: ConnectionConfig) {
  if (authPromptOpen) return
  authPromptOpen = true
  const token = ++promptToken
  repromptFileCredentials(cfg)
    .catch((e: unknown) => { msg.error(t('tab.reconnectFailed', { error: errorText(e) })) })
    .finally(() => { if (promptToken === token) authPromptOpen = false })
}

async function repromptFileCredentials(cfg: ConnectionConfig) {
  // Loop the credential dialog until the user cancels or a retry session
  // actually comes up. A single attempt is not enough: a still-wrong password
  // fails again, so re-show the dialog until the retry connects or the failure
  // is no longer a credential rejection.
  let working = cfg
  for (;;) {
    const epoch = ++repromptEpoch
    let result: CredentialResult | null
    try {
      result = await showCredentialDialog(
        t('credential.title'),
        t('credential.authFailedSubtitle'),
        ['user', 'password'],
        working.user || '',
        ''
      )
    } catch (e) {
      msg.error(t('tab.reconnectFailed', { error: errorText(e) }))
      return
    }
    // User dismissed the dialog — stop asking.
    if (!result) return
    try {
      working = await applyRetryCredentials(working, result)
    } catch (e) {
      msg.error(t('tab.reconnectFailed', { error: errorText(e) }))
      return
    }
    if (!panel.value) return
    panel.value.config = working
    // Drop any in-flight reconnect first: a previous attempt may still be
    // polling a session the backend already closed, and returning it would
    // swallow this retry with the stale (wrong) password. The fresh reconnect
    // below then reads the just-updated config and builds a new session.
    invalidateReconnect(props.panelId)
    let newId: string | null
    try {
      newId = await reconnectFileTransferPanel(props.panelId)
    } catch (e) {
      msg.error(t('tab.reconnectFailed', { error: errorText(e) }))
      return
    }
    if (!panelStore.getPanel(props.panelId)) return
    // A session came up with a newer epoch while we were still waiting — a
    // correct password already connected elsewhere; stop asking.
    if (!newId && repromptEpoch > epoch) return
    if (newId) {
      await loadConnectedSession(newId)
      return
    }
    // Retry session failed. Continue prompting only for another credential
    // rejection; stop and surface the concrete error once for anything else
    // (network, TLS, permission, ...).
    const failedSid = panel.value?.sessionId ?? ''
    if (failedSid && handledErrorSid === failedSid) return
    const err = getReconnectError(props.panelId)
    if (err && isAuthFailureError(err) && isPasswordAuthConfig(working)) continue
    if (err) {
      if (failedSid) toastErrorOnce(failedSid, err)
      else msg.error(err)
    } else if (failedSid) {
      toastErrorOnce(failedSid, t('sftp.connectError'), true)
    } else {
      msg.error(t('sftp.connectError'))
    }
    return
  }
}

onMounted(async () => {
  unsubscribeStatus =Events.On('session:status', (ev) => { const payload: { id: string; status: string; errorMessage?: string } = ev.data;
    if (payload.id === panel.value?.sessionId) {
      if (payload.status === 'connected') {
        markSessionConnected(payload.id)
      } else if (payload.status === 'error') {
        markTransferTasksDisconnected()
        reportConnectError(payload.id, payload.errorMessage)
      } else if (payload.status === 'disconnected') {
        markTransferTasksDisconnected()
      }
    }
   })

  unsubscribe =Events.On('session:data', (ev) => { const payload: { id: string; data: string } = ev.data;
    if (payload.id !== panel.value?.sessionId) return
    // Connection failed messages from backend (SFTP/FTP async connect errors).
    // session:status already carries errorMessage; this route is a fallback for
    // the race where the status event was missed, so funnel through the same
    // dedup'd handler instead of toasting a duplicate.
    const connMatch = payload.data.match(/\[Connection failed: ([^\]]+)\]/)
    if (connMatch) {
      reportConnectError(payload.id, connMatch[1])
      return
    }
  })

  // External-editor status events from the backend (started / uploaded / closed)
  unsubscribeExt = Events.On('sftp:extedit', (ev) => {
    const payload = ev?.data as { sessionId?: string; path?: string; status?: string }
    if (!payload?.sessionId || payload.sessionId !== panel.value?.sessionId) return
    if (payload.status === 'uploaded') {
      onRefreshRemote()
    }
  })

  // Proactively check if session is already connected (race: event may have fired
  // before the listener registered). The initial load is resumed from the
  // sessionId watch when the panel binds its session id (S3 connects so fast that
  // 'connected' can fire before that binding).
  await probeConnectAndLoad()
})

watch(() => panel.value?.sessionId, async (newId, oldId) => {
  if (!newId) return
  if (newId !== oldId) {
    clearBareErrorTimer()
    fetchLocalDrives()
  }
  await probeConnectAndLoad(newId)
}, { immediate: true })

// Transfer panel visibility: hidden by default; a NEW task id auto-pops it
// (a manual collapse only hides the panel until the next task starts). The
// persisted flag remembers the last visibility across restarts but never
// suppresses the auto-pop.
watchNewTransferTasks(
  () => transferTasks,
  () => { settingsStore.sftpTransferPanelVisible = true },
)

// Transfer events are routed app-level by transferTaskCenter keyed by
// session id, so this tab's list stays current while another tab is
// active. Re-connects re-route through this watch (the panel's session
// id changes); the done-refresh is suppressed once the tab is gone.
let transferRoutingDisposed = false
// Captured non-reactively so unmount cleanup works even after the panel is
// removed from panelStore (KeepAlive can defer onUnmounted until long after
// closeTab, when panel.value is already undefined).
let boundSessionId: string | null = null
watch(() => panel.value?.sessionId, (sid, oldSid) => {
  if (oldSid && oldSid !== sid) unregisterTransferRoute(oldSid)
  if (!sid) return
  registerTransferRoute(sid, props.panelId, (status, type) => {
    if (transferRoutingDisposed || status !== 'done') return
    if (type === 'download') onRefreshLocal()
    else onRefreshRemote()
  })
  boundSessionId = sid
}, { immediate: true })

function markSessionConnected(sid: string) {
  // A session actually connected: invalidate any pending credential-reprompt
  // loop and clear the dialog flag so a late (stale) auth-error event from an
  // earlier failed attempt cannot re-open the dialog after a successful login.
  clearBareErrorTimer()
  repromptEpoch++
  authPromptOpen = false
  void loadConnectedSession(sid)
}

// Load the file panes once a session actually connects. Idempotent per session
// id: the connected event, the polling probe, and reconnect callers can all
// race to call it, while a NEW session id (manual or automatic reconnect) must
// load again even though an earlier session already loaded.
async function loadConnectedSession(sid: string) {
  if (!sid || loadedSid === sid) return
  if (panel.value?.sessionId !== sid) return
  loadedSid = sid
  onRefreshLocal()
  // After the first connection restore the directory the pane was in (SMB
  // mounts share + subpath in one change-dir step). On the initial connection
  // list the default directory and enter the configured share/bucket.
  if (initialNavDone && cwd.value) {
    await onRemoteNavigate(cwd.value)
  } else {
    await onRefreshRemote()
    await doInitialAutoNav()
  }
}

// The session failed before this panel observed a concrete error event (the
// backend closes a failed session right after emitting its events, so they can
// be filtered out before the panel binds the sessionId). Reconnect once to
// capture the real error message and classify it; reconnectFileTransferPanel
// listens globally from before CreateSession, so fast failures are captured
// even when the component's own listener misses them.
async function handleFailedSession(sid: string) {
  if (!sid || panel.value?.sessionId !== sid) return
  if (handledErrorSid === sid || authPromptOpen) return
  if (!panel.value?.config) return
  let newId: string | null
  try {
    newId = await reconnectFileTransferPanel(props.panelId)
  } catch (e) {
    toastErrorOnce(sid, t('tab.reconnectFailed', { error: errorText(e) }))
    return
  }
  if (!panelStore.getPanel(props.panelId)) return
  if (newId) {
    await loadConnectedSession(newId)
    return
  }
  const failedSid = panel.value?.sessionId ?? sid
  if (handledErrorSid === failedSid || authPromptOpen) return
  const err = getReconnectError(props.panelId)
  if (err) {
    handleConnectError(failedSid, err)
  } else {
    toastErrorOnce(failedSid, t('sftp.connectError'), true)
  }
}

// Poll the session until it reaches a terminal state. CreateSession launches
// the connect in a backend goroutine that, on failure, emits session:status /
// session:data AND immediately closes (deletes) the session. If those events
// fire before this panel binds its sessionId or registers its listeners, they
// are lost — a single ListSessions check then finds the session already gone
// and reports nothing (the "no prompt until refresh" bug). Polling catches the
// still-present 'error'/'disconnected' state and the "vanished without ever
// connecting" case, handing the latter to handleFailedSession so the concrete
// error still surfaces.
async function probeConnectAndLoad(sid = panel.value?.sessionId) {
  if (!sid || probingSid === sid || loadedSid === sid) return
  probingSid = sid
  const deadline = Date.now() + 30_000
  while (probingSid === sid && loadedSid !== sid && Date.now() < deadline) {
    if (panelStore.getPanel(props.panelId)?.sessionId !== sid) break
    if (handledErrorSid === sid || authPromptOpen) break
    let sessions: Array<{ id: string; status: string }> = []
    try {
      sessions = await ListSessions()
    } catch {
      await new Promise(r => setTimeout(r, 300))
      continue
    }
    if (probingSid !== sid || loadedSid === sid) break
    const sess = sessions.find((s: { id: string; status: string }) => s.id === sid)
    if (sess && sess.status === 'connected') {
      probingSid = null
      await loadConnectedSession(sid)
      return
    }
    if (!sess || sess.status === 'error' || sess.status === 'disconnected') {
      probingSid = null
      await handleFailedSession(sid)
      return
    }
    // still connecting — keep polling
    await new Promise(r => setTimeout(r, 300))
  }
  if (probingSid === sid) probingSid = null
}

onUnmounted(() => {
  transferRoutingDisposed = true
  probingSid = null
  clearBareErrorTimer()
  const sid = boundSessionId
  if (sid) unregisterTransferRoute(sid)
  panelStore.removeTransferTasks(props.panelId)
  unsubscribe?.()
  unsubscribeStatus?.()
  unsubscribeExt?.()
  nativeDrop.unbind()
})

// With KeepAlive, only the active instance should listen for global document
// drag/drop events to avoid cached instances picking up drops from other tabs.
onActivated(() => {
  document.addEventListener('dragstart', onDragStart)
  document.addEventListener('dragend', clearDragState)
  // OS file drops (resource manager) are delivered by Wails via this event, routed
  // to the drop zone whose id matches, then uploaded by absolute local path.
  nativeDrop.bind()
})

onDeactivated(() => {
  document.removeEventListener('dragstart', onDragStart)
  document.removeEventListener('dragend', clearDragState)
  nativeDrop.unbind()
})

async function fetchLocalDrives() {
  const sid = panel.value?.sessionId
  if (!sid) return
  try {
    const drives = await SftpListLocalDrives(sid)
    localDrives.value = drives.map(d => d.name)
  } catch {}
}

// Auto-navigate into the configured share/bucket on initial load. Skipped when
// the tab was opened with an explicit initial directory (terminal cwd / sidebar
// path) — that already IS the target of the first listing.
async function doInitialAutoNav() {
  if (initialNavDone) return
  initialNavDone = true
  if (initialRemoteDir) return
  const cfg = panel.value?.config
  if (!cfg) return
  let target = ''
  if (cfg.type === 'smb' && cfg.smbShare) {
    target = '/' + cfg.smbShare
  } else if (cfg.type === 's3' && cfg.s3Bucket) {
    target = '/' + cfg.s3Bucket
  }
  if (target) {
    await onRemoteNavigate(target)
  }
}

// Send-to-other (context menu) and cross-pane drag-drop share one transfer
// implementation per direction (see createSendToOther): the source pane
// provides the files, the target pane receives them.
const onSendToRemote = createSendToOther({
  sid: () => panel.value?.sessionId ?? undefined,
  direction: 'toRemote',
  sourceCwd: localListing.cwd,
  targetCwd: remoteListing.cwd,
  targetFiles: remoteListing.files,
  conflicts,
  ops: remoteFileOps,
})
const onSendToLocal = createSendToOther({
  sid: () => panel.value?.sessionId ?? undefined,
  direction: 'toLocal',
  sourceCwd: remoteListing.cwd,
  targetCwd: localListing.cwd,
  targetFiles: localListing.files,
  conflicts,
  ops: localFileOps,
})

// OS file drops (resource manager / desktop) arrive via Wails v3's native pipe.
// Wails forwards the absolute local paths, which we upload directly from disk
// via SftpPut — memory-bounded and recursive for folders — instead of reading
// the file content into the webview and base64-ing it (which crashed on very
// large files; issue #699).
const nativeDrop = useNativeFileDrop({
  elementId: remoteDropId,
  isActive: () => !!panel.value?.sessionId,
  upload: (paths) => uploadPaths(paths),
})

function onDragOver(e: DragEvent) {
  if (dragSource.value === null) {
    e.dataTransfer!.dropEffect = 'copy'
  } else {
    e.dataTransfer!.dropEffect = 'move'
  }
}

function onDragStart(e: DragEvent) {
  const target = e.target as HTMLElement | null
  if (target?.closest('.local-pane')) {
    dragSource.value = 'local'
  } else if (target?.closest('.remote-pane')) {
    dragSource.value = 'remote'
  }
}

function onDragEnter(mode: 'local' | 'remote') {
  // Internal drag: skip overlay on source pane
  if (dragSource.value !== null && dragSource.value === mode) return
  // External drag (from desktop): only show overlay on remote pane
  if (dragSource.value === null && mode === 'local') return
  if (mode === 'local') {
    dragEnterLocalCount++
    dragOverLocal.value = true
  } else {
    dragEnterRemoteCount++
    dragOverRemote.value = true
  }
}

function onDragLeave(mode: 'local' | 'remote') {
  if (mode === 'local') {
    dragEnterLocalCount--
    if (dragEnterLocalCount <= 0) {
      dragEnterLocalCount = 0
      dragOverLocal.value = false
    }
  } else {
    dragEnterRemoteCount--
    if (dragEnterRemoteCount <= 0) {
      dragEnterRemoteCount = 0
      dragOverRemote.value = false
    }
  }
}

function clearDragState() {
  dragOverLocal.value = false
  dragOverRemote.value = false
  dragEnterLocalCount = 0
  dragEnterRemoteCount = 0
  dragSource.value = null
}

async function onDropLocal(e: DragEvent) {
  e.preventDefault()
  clearDragState()
  const data = e.dataTransfer?.getData('application/sftp-file')
  if (!data) return
  try {
    const parsed = JSON.parse(data)
    const items: FileItem[] = parsed.items ? parsed.items : (parsed.name ? [{ name: parsed.name, isDir: !!parsed.isDir }] : [])
    if (items.length === 0 || parsed.mode !== 'remote') return
    await onSendToLocal(items)
  } catch (e) { console.error('onDropLocal:', e) }
}

async function onDropRemote(e: DragEvent) {
  e.preventDefault()
  clearDragState()


  // OS file drops (resource manager) are handled natively via
  // common:WindowFilesDropped (onNativeFileDrop) so we upload by absolute path;
  // skip the HTML5 content path that base64-escapes whole files into memory.
  const dt = e.dataTransfer
  const hasFileItems = !!(dt && dt.items && [...dt.items].some(it => it.kind === 'file'))
  const hasRawFiles = !!(dt && dt.files && dt.files.length > 0)
  if (hasFileItems || hasRawFiles) return

  // Internal SFTP file drag
  const data = e.dataTransfer?.getData('application/sftp-file')
  if (!data) return
  try {
    const parsed = JSON.parse(data)
    const items: FileItem[] = parsed.items ? parsed.items : (parsed.name ? [{ name: parsed.name, isDir: !!parsed.isDir }] : [])
    if (items.length === 0 || parsed.mode !== 'local') return
    await onSendToRemote(items)
  } catch (e) { console.error('onDropRemote:', e) }
}
</script>

<style scoped>
.sftp-tab-content {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
  /* Gutter between the file panes and the transfer panel below */
  gap: 0.25rem;
  background: var(--bg-titlebar);
}
.panes-area {
  flex: 1;
  display: flex;
  overflow: hidden;
  /* No gap: the .sftp-resizer IS the gutter between the two islands */
  /* Only the gutter shows the chrome tier; the panes stay on the content floor */
  background: var(--bg-titlebar);
}
.local-pane, .remote-pane {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  /* Island look, matching the shell's floating panels */
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  background: var(--bg-base);
  position: relative;
}
/* Draggable split (mirrors DBTabContent's .db-resizer): the local pane holds
   a pixel width from the drag (inline flex-basis; 50% before first drag),
   the remote pane takes the rest via flex:1. min/max keep both panes alive
   on window resize — max-width caps the saved px width so shrinking the
   window never starves the remote pane (same 220/260 clamp as the drag). */
.local-pane {
  flex: 0 0 50%;
  min-width: 220px;
  max-width: calc(100% - 264px);
}
.sftp-resizer {
  /* The resizer IS the gutter between the two islands */
  flex: 0 0 0.25rem;
  position: relative;
  z-index: 1;
  cursor: col-resize;
  background: var(--bg-titlebar);
  --wails-draggable: no-drag;
}
/* Bridge the 4px gap + 1px island border: pull the transfer panel's
   horizontal drag strip up to touch the panes-area's bottom edge. SplitterCrossings
   only generates a four-way grip for edge-touching bars (±0.5px), and this
   junction is the file tab's cross corner (vertical pane split × transfer
   panel height). */
.sftp-tab-content :deep(.transfer-panel-resize) {
  margin-top: -0.3125rem;
  position: relative;
  z-index: 1;
}
.drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--scrim);
  pointer-events: none;
}
.drop-overlay span {
  font-size: 0.875rem;
  color: var(--text-primary);
  padding: 0.75rem 1.5rem;
  border: 0.125rem dashed var(--border-hover);
  border-radius: var(--radius-md);
}

</style>
