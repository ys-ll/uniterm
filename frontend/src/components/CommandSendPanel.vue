<template>
  <div class="command-send-panel">
    <div class="cs-toolbar">
      <el-select v-model="scope" class="cs-select" :title="t('commandSend.scopeHint')">
        <el-option :label="t('commandSend.scopeCurrent')" value="current" />
        <el-option :label="t('commandSend.scopeWorkspace')" value="workspace" />
        <el-option :label="t('commandSend.scopeAllTabs')" value="allTabs" />
      </el-select>
      <el-select v-model="mode" class="cs-select" :title="t('commandSend.modeHint')">
        <el-option :label="t('commandSend.modeLines')" value="lines" />
        <el-option :label="t('commandSend.modeBracketed')" value="bracketed" />
      </el-select>
      <div class="cs-delay" :title="t('commandSend.delayHint')">
        <span class="cs-delay-label">{{ t('commandSend.delay') }}</span>
        <el-input-number
          v-model="delayMs"
          class="cs-delay-input"
          :min="0"
          :max="MAX_COMMAND_SEND_DELAY_MS"
          :step="100"
          :precision="0"
          :disabled="mode !== 'lines'"
          :value-on-clear="DEFAULT_COMMAND_SEND_DELAY_MS"
          controls-position="right"
          size="small"
        />
        <span class="cs-delay-unit">ms</span>
      </div>
      <div class="cs-toolbar-spacer" />
      <el-checkbox v-model="appendEnter" class="cs-append-enter">{{ t('commandSend.appendEnter') }}</el-checkbox>
      <button class="btn btn-ghost btn-icon btn-sm" :title="t('commandSend.clear')" :disabled="!draft" @click="clearDraft">
        <Eraser :size="14" />
      </button>
      <button
        v-if="sending"
        class="btn btn-ghost btn-sm cs-cancel"
        :title="t('commandSend.cancelHint')"
        @click="cancelSending"
      >
        <Square :size="14" />
        <span>{{ t('commandSend.cancel') }}</span>
      </button>
      <button
        v-else
        class="btn btn-primary btn-sm cs-send"
        :title="sendTitle"
        :disabled="!canSend"
        @click="send"
      >
        <Send :size="14" />
        <span>{{ t('commandSend.send') }}</span>
      </button>
    </div>

    <div class="cs-editor">
      <SyntaxEditor
        ref="editorRef"
        v-model="draft"
        compact
        :wrap="wrap"
        :font-size="12"
        @execute="send"
      />
    </div>

    <div class="cs-meta">
      <span v-if="draft && targets.length === 0" class="cs-no-target">{{ t('commandSend.noTarget') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
// Command-send panel: compose commands in an editor and push
// them to terminals — current panel, the whole active workspace, or every
// tab. Sending to the active panel follows typed input: when it
// participates in broadcast the write fans out to every broadcast panel.
// No props/events — dock views pull their own stores (see HistoryPanel).
import { ref, computed, onMounted, watch } from 'vue'
import { Eraser, Send, Square } from '@lucide/vue'
import { useI18n } from '../i18n'
import {
  useLocalStateStore,
  DEFAULT_COMMAND_SEND_DELAY_MS,
  MAX_COMMAND_SEND_DELAY_MS,
  normalizeCommandSendDelayMs,
} from '../stores/localStateStore'
import { queuedSessionWrite } from '../services/sessionWriter'
import { focusActivePanelTerminal } from '../composables/useFocusTerminal'
import { msg } from '../services/message'
import SyntaxEditor from './SyntaxEditor.vue'
import {
  resolveSendTargets,
  buildSendPayload,
  buildLinePayloads,
  targetBracketedPasteMode,
  type CommandSendScope,
} from '../utils/commandSend'

const { t } = useI18n()
const localState = useLocalStateStore()

// Draft persists across restarts (device-local). Saved debounced per edit
// via update(); scope/mode live in the synced settings where sensible.
const draft = ref('')

const scope = ref<CommandSendScope>('current')
// Delivery semantics and line interval live in device-local state: they sit
// next to the panel's wrap/append-Enter preferences and need not sync
// across devices.
const mode = computed<'lines' | 'bracketed'>({
  get: () => localState.state.commandSendMode === 'bracketed' ? 'bracketed' : 'lines',
  set: (v) => { void localState.update({ commandSendMode: v }) },
})

const delayMs = computed<number>({
  get: () => normalizeCommandSendDelayMs(localState.state.commandSendDelayMs),
  set: (v) => { void localState.update({ commandSendDelayMs: normalizeCommandSendDelayMs(v) }) },
})

const sending = ref(false)
let cancelRequested = false
let cancelDelayWait: (() => void) | null = null

const targets = computed(() => resolveSendTargets(scope.value))

// Word wrap of the editor — device-local preference, survives restarts.
const wrap = computed({
  get: () => localState.state.commandSendWrap ?? true,
  set: (v: boolean) => { void localState.update({ commandSendWrap: v }) },
})

// Trailing Enter on send — device-local preference, ON by default: a draft
// without a trailing newline would otherwise be typed into the terminal
// without ever executing.
const appendEnter = computed({
  get: () => localState.state.commandSendAppendEnter ?? true,
  set: (v: boolean) => { void localState.update({ commandSendAppendEnter: v }) },
})

const canSend = computed(() => draft.value.trim().length > 0 && targets.value.length > 0)
const sendTitle = computed(() => t('commandSend.sendHint', { n: targets.value.length }))

onMounted(async () => {
  await localState.init()
  draft.value = localState.state.commandSendDraft || ''
})

// Debounced draft persistence: keystrokes stay cheap, restart keeps the text.
watch(draft, persistDraft)

let draftSaveTimer: ReturnType<typeof setTimeout> | null = null
function persistDraft() {
  if (draftSaveTimer !== null) clearTimeout(draftSaveTimer)
  draftSaveTimer = setTimeout(() => {
    draftSaveTimer = null
    void localState.update({ commandSendDraft: draft.value })
  }, 400)
}

function clearDraft() {
  draft.value = ''
  void localState.update({ commandSendDraft: '' })
}

// Resolves true after the interval, or false immediately when cancelled.
function waitForDelay(ms: number): Promise<boolean> {
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      cancelDelayWait = null
      resolve(true)
    }, ms)
    cancelDelayWait = () => {
      cancelDelayWait = null
      clearTimeout(timer)
      resolve(false)
    }
  })
}

function cancelSending() {
  if (!sending.value) return
  cancelRequested = true
  cancelDelayWait?.()
}

async function send() {
  if (!canSend.value || sending.value) return
  const modeValue = mode.value
  const text = draft.value
  const sids = [...targets.value]
  const delay = delayMs.value
  if (modeValue === 'lines' && delay > 0) {
    const payloads = buildLinePayloads(text, appendEnter.value)
    if (payloads.length === 0) return
    cancelRequested = false
    sending.value = true
    let cancelled = false
    try {
      for (let i = 0; i < payloads.length; i++) {
        if (cancelRequested) {
          cancelled = true
          break
        }
        for (const sid of sids) queuedSessionWrite(sid, payloads[i])
        if (i < payloads.length - 1 && !(await waitForDelay(delay))) {
          cancelled = true
          break
        }
      }
    } finally {
      cancelDelayWait = null
      sending.value = false
    }
    if (cancelled) {
      msg.info(t('commandSend.cancelled'))
      return
    }
  } else {
    for (const sid of sids) {
      queuedSessionWrite(sid, buildSendPayload(text, modeValue, targetBracketedPasteMode(sid), appendEnter.value))
    }
  }
  msg.success(t('commandSend.sent', { n: sids.length }))
  // Return focus to the terminal like the history/quick-command runners do.
  focusActivePanelTerminal()
}
</script>

<style scoped>
.command-send-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}

.cs-toolbar {
  display: flex;
  /* Wrap so the two selects stack in a narrow dock (left sidebar) instead
     of overflowing; in the wide bottom panel everything fits one row. */
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  padding: 0.5rem 0.375rem;
  flex-shrink: 0;
}

.cs-select {
  /* Compact fixed width: no stretching in a wide dock, shrink + wrap when
     the dock is narrow (left sidebar). */
  flex: 0 1 8.5rem;
  min-width: 0;
}

.cs-toolbar-spacer {
  flex: 1;
}

.cs-delay {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex-shrink: 0;
  font-size: 0.6875rem;
  color: var(--text-muted);
}

.cs-delay-input {
  width: 5.5rem;
}

.cs-delay-unit {
  flex-shrink: 0;
}

.cs-send,
.cs-cancel {
  display: flex;
  align-items: center;
  gap: 0.3rem;
}

.cs-editor {
  flex: 1;
  min-height: 0;
  padding: 0 0.375rem;
}

.cs-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.3rem 0.375rem 0.5rem;
  font-size: 0.6875rem;
  color: var(--text-muted);
  flex-shrink: 0;
}

.cs-append-enter {
  height: auto;
  flex-shrink: 0;
}

.cs-append-enter :deep(.el-checkbox__label) {
  font-size: 0.8125rem;
  padding-left: 0.375rem;
}

.cs-no-target {
  color: var(--el-color-warning);
}
</style>
