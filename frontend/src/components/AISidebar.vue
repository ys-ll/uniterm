<template>
  <!-- The AI view always renders docked (left sidebar / right rail / bottom
       panel): the dock owns the title bar, width and close button, so this
       root fills the dock body and the header carries only action buttons. -->
  <div ref="sidebarEl" class="ai-sidebar" :class="{ collapsed: !aiStore.visible }">
    <div class="ai-header">
      <!-- Current session's name at the left (fallback: the new-session
           label until a session exists). Click for inline rename. -->
      <span
        v-if="!editingSessionName"
        class="ai-session-name"
        :class="{ clickable: !!aiStore.currentSessionId }"
        :title="currentSessionName"
        @click="onSessionNameClick"
      >{{ currentSessionName }}</span>
      <input
        v-else
        ref="sessionNameInputRef"
        v-model="sessionNameDraft"
        class="ai-session-name-input"
        @keydown.enter.prevent="commitSessionName"
        @keydown.escape.prevent="cancelSessionNameEdit"
        @blur="commitSessionName"
      >
      <div class="ai-actions">
        <button class="ai-action-btn" @click="onNewSession" :title="t('ai.newSession')">
          <el-icon size="0.875rem"><MessageSquarePlus /></el-icon>
        </button>
        <button v-if="aiStore.sessions.length > 0" class="ai-action-btn" :title="t('ai.recentSessions')" @click.stop="sessionMenuRef?.toggle($event.currentTarget)" >
          <el-icon size="0.875rem"><History /></el-icon>
          <span v-if="aiStore.hasUnreadCompletedSessions" class="ai-action-dot" aria-hidden="true"></span>
        </button>
        <Menu ref="sessionMenuRef" v-model:visible="sessionMenuVisible">
          <MenuItem
            v-for="s in aiStore.sessions"
            :key="s.id"
            iconic
            :icon="sessionIcon(s)"
            :class="{ active: s.id === aiStore.currentSessionId, 'session-running': aiStore.sessionStatus(s.id) === 'running' }"
            @click="onSessionSelect(s.id)"
          >
            <span class="session-item-name">{{ s.name }}</span>
            <span v-if="sessionUsageBadge(s)" class="session-usage" :title="sessionUsageTooltip(s)">{{ sessionUsageBadge(s) }}</span>
            <span class="session-time">{{ formatRelativeTime(s.updatedAt) }}</span>
            <template #trailing>
              <el-icon size="0.875rem" class="session-delete" :title="t('ai.renameSession')" @click.stop="onSessionRename(s.id)"><Pencil /></el-icon>
              <el-icon size="0.875rem" class="session-delete" :title="t('common.delete')" @click.stop="aiStore.deleteSession(s.id)"><Trash2 /></el-icon>
            </template>
          </MenuItem>
        </Menu>
        <button class="ai-action-btn" @click="searchVisible = !searchVisible" :title="t('ai.search')">
          <el-icon size="0.875rem"><Search /></el-icon>
        </button>
      </div>
    </div>

    <div v-if="showUsageBar" class="ai-usage-bar">
      <div class="usage-metrics" :title="currentUsageTooltip">
        <template v-if="currentSessionUsage">
          <span class="usage-chip" :class="{ estimated: currentUsageAllEstimated }">
            {{ currentUsageAllEstimated ? '~' : '' }}↑{{ formatTokenCount(currentSessionUsage.inputTokens) }} ↓{{ formatTokenCount(currentSessionUsage.outputTokens) }}
          </span>
          <span
            v-if="currentCacheHitRate !== null"
            class="usage-chip usage-cache"
            :class="{ good: currentCacheHitRate >= 0.7, low: currentCacheHitRate < 0.4 && currentSessionUsage.requestCount >= 2 }"
          >
            ⚡{{ Math.round(currentCacheHitRate * 100) }}%
          </span>
        </template>
      </div>
      <div
        v-if="currentContextOccupancy.usedTokens > 0"
        class="usage-context"
        :class="currentContextOccupancy.level"
        :title="currentContextTooltip"
      >
        <span class="usage-ctx-label">{{ currentContextOccupancy.estimated ? '~' : '' }}{{ Math.min(999, Math.round(currentContextOccupancy.ratio * 100)) }}%</span>
        <span class="usage-ctx-meter" aria-hidden="true">
          <span class="usage-ctx-fill" :style="{ width: `${Math.min(100, Math.round(currentContextOccupancy.ratio * 100))}%` }"></span>
        </span>
      </div>
    </div>

    <div v-show="searchVisible" class="ai-search-bar">
      <input
        ref="searchInputRef"
        v-model="searchText"
        class="search-input"
        :placeholder="t('ai.searchPlaceholder')"
        @input="onSearchInput"
        @keydown.enter.prevent="onSearchNext"
        @keydown.shift.enter.prevent="onSearchPrev"
        @keydown.escape="closeSearch"
      />
      <span class="search-count" v-if="searchText">{{ currentMatchIndex + 1 }}/{{ totalMatchCount || 0 }}</span>
      <button class="search-btn" @click="onSearchPrev" :title="t('terminal.searchPrev')">
        <ChevronUp :size="'0.875rem'" />
      </button>
      <button class="search-btn" @click="onSearchNext" :title="t('terminal.searchNext')">
        <ChevronDown :size="'0.875rem'" />
      </button>
      <button class="search-btn" @click="closeSearch" :title="t('common.close')">
        <el-icon size="0.75rem"><X /></el-icon>
      </button>
    </div>

    <div ref="messagesRef" class="ai-messages" @contextmenu="onAIContextMenu">
      <template v-for="(msg, msgIndex) in visibleMessages" :key="msg.id">
        <div @contextmenu.stop.prevent="onMessageContextMenu($event, msg.id)">
          <AIMessage
            :message="msg"
            :search-text="searchText"
            @approve="onApprove"
            @reject="onReject"
            @continue="onContinue"
            @answer="onAnswer"
            @dismiss="onDismiss"
          />
        </div>
        <div v-if="msgIndex === contextRecordIndex" class="ai-context-notice" :class="{ 'ai-context-record-failed': aiStore.contextRecord?.failed }" role="status">{{ aiStore.contextRecord?.text }}</div>
      </template>
      <div v-if="aiStore.contextRecord && contextRecordIndex < 0" class="ai-context-notice" :class="{ 'ai-context-record-failed': aiStore.contextRecord.failed }" role="status">{{ aiStore.contextRecord.text }}</div>
      <div v-if="aiStore.failedRequest && !busy" class="ai-context-notice" role="status">
        <span>{{ t(aiStore.failedRequest.exhausted ? 'ai.retriesExhausted' : 'ai.requestFailed') }}</span>
        <button class="ai-context-btn" @click="onRetryFailed">{{ t('ai.retryRequest') }}</button>
        <button class="ai-context-btn" @click="aiStore.clearFailedRequest()">{{ t('ai.stop') }}</button>
      </div>
      <!-- Retry context kept alive after Stop: what had failed and how far
           the retries got, dismissible until the next run or session switch. -->
      <div v-if="aiStore.interruptedRetry && !aiStore.isRunning" class="ai-context-notice" role="status">
        <span>{{ interruptedRetryLabel }}</span>
        <button class="ai-context-btn" @click="aiStore.clearInterruptedRetry()">{{ t('common.close') }}</button>
      </div>
      <div v-if="aiStore.lockNotice" class="ai-lock-notice" role="alert">
        <TriangleAlert :size="'0.875rem'" class="ai-lock-notice-icon" />
        <span class="ai-lock-notice-text">{{ aiStore.lockNotice }}</span>
        <button class="ai-lock-notice-close" :title="t('common.close')" :aria-label="t('common.close')" @click="aiStore.clearLockNotice()">
          <X :size="'0.75rem'" />
        </button>
      </div>
      <div v-if="aiStore.isRunning || aiStore.pendingCommand || aiStore.pendingQuestion" class="ai-thinking" role="status" aria-live="polite">
        <!-- The failure that triggered the current auto-retry, shown above
             the retry status line so the reason is visible while waiting. -->
        <div v-if="aiStore.retryStatus?.error" class="retry-error-line">{{ aiStore.retryStatus.error }}</div>
        <div class="thinking-row" :class="{ clickable: thinkingToggleVisible }" :title="thinkingToggleVisible ? t('ai.thinkingToggleHint') : undefined" @click="thinkingToggleVisible && toggleThinking()">
          <div class="thinking-text">{{ statusText }}</div>
          <span v-if="liveThinkingElapsed" class="thinking-panel-time">{{ liveThinkingElapsed }}</span>
          <span v-if="liveCompactionElapsed" class="thinking-panel-time">{{ liveCompactionElapsed }}</span>
          <template v-if="thinkingToggleVisible">
            <ChevronDown v-if="!aiStore.thinkingExpanded" :size="'0.75rem'" class="thinking-chevron" />
            <ChevronUp v-else :size="'0.75rem'" class="thinking-chevron" />
          </template>
        </div>
        <div v-if="thinkingToggleVisible && aiStore.thinkingExpanded" ref="thinkingPanelRef" class="thinking-panel">
          <div class="thinking-panel-header">
            <span class="thinking-dot" :class="aiStore.status === 'thinking' ? 'live' : 'done'">{{ aiStore.status === 'thinking' ? '○' : '●' }}</span>
            <span class="thinking-panel-title">{{ t('ai.thoughtProcess') }}</span>
            <span v-if="liveThinkingElapsed" class="thinking-panel-time">{{ liveThinkingElapsed }}</span>
            <span v-if="thinkingStartLabel" class="thinking-panel-time">· {{ thinkingStartLabel }}</span>
          </div>
          <pre v-if="thinkingForRender" class="thinking-body">{{ thinkingForRender }}</pre>
          <div v-else class="thinking-empty">{{ t('ai.noThinkingContent') }}</div>
        </div>
      </div>
      <!-- Queued user input: pinned to the very bottom of the transcript,
           below the running command and the status row. -->
      <template v-for="msg in pendingSendMessages" :key="msg.id">
        <div @contextmenu.stop.prevent="onMessageContextMenu($event, msg.id)">
          <AIMessage :message="msg" :search-text="searchText" />
        </div>
      </template>
    </div>

    <!-- AI messages context menu -->
    <Menu ref="aiMenuRef" v-model:visible="aiMenuVisible">
      <MenuItem iconic :icon="Copy" @click="aiCopySelection">{{ t('common.copy') }}</MenuItem>
      <MenuItem iconic :icon="Sparkles" @click="aiAskSelection">{{ t('terminal.askAI') }}</MenuItem>
    </Menu>

    <!-- Message context menu: right-click a message bubble for export /
         delete / rollback; falls back to copy / ask-AI when text is selected. -->
    <Menu ref="msgCtxMenuRef" v-model:visible="msgCtxMenuVisible">
      <template v-if="msgCtxId">
        <template v-if="msgCtxHasSelection">
          <MenuItem iconic :icon="Copy" @click="aiCopySelection">{{ t('common.copy') }}</MenuItem>
          <MenuItem iconic :icon="Sparkles" @click="aiAskSelection">{{ t('terminal.askAI') }}</MenuItem>
          <MenuDivider />
        </template>
        <MenuItem iconic :icon="Download" @click="onMsgCtxExport">{{ t('ai.exportMd') }}</MenuItem>
        <MenuItem iconic :icon="NotebookPen" @click="onMsgCtxSaveSessionToNote">{{ t('ai.saveSessionToNote') }}</MenuItem>
        <MenuDivider />
        <MenuItem iconic :icon="Trash2" @click="onMsgCtxDelete(msgCtxId)">{{ t('ai.deleteMessage') }}</MenuItem>
        <MenuItem iconic :icon="Scissors" @click="onMsgCtxTruncate(msgCtxId)">{{ t('ai.truncateFrom') }}</MenuItem>
      </template>
    </Menu>

    <div class="ai-input">
      <!-- Panel tags area -->
      <div class="ai-panel-tags">
        <div class="panel-tags-list">
          <template v-if="lockedPanels.length === 0 && currentIsTerminal">
            <span class="panel-tag panel-tag-default">{{ currentTerminalLabel }}</span>
          </template>
          <template v-else-if="lockedPanels.length > 0">
            <span
              v-for="pid in lockedPanels"
              :key="pid"
              class="panel-tag"
            >
              {{ getPanelDisplayName(pid) }}
              <button v-if="!busy" class="panel-tag-close" @click="onRemovePanelTag(pid)"><X :size="10" /></button>
            </span>
          </template>
          <button class="panel-tag-add-btn" :disabled="busy" :title="busy ? t('ai.running') : t('ai.addTerminal')" @click.stop="!busy && addTagMenuRef?.toggle($event.currentTarget)"><Plus :size="12" /></button>
            <Menu ref="addTagMenuRef" v-model:visible="addTagMenuVisible">
              <MenuItem
                v-for="p in availableTerminalPanels"
                :key="p.id"
                iconic
                :icon="Terminal"
                :class="{ active: lockedPanels.includes(p.id), 'panel-occupied': isPanelOccupiedByOther(p.id) }"
                @click="onAddPanelTagSelect(p.id)"
              >
                <span>{{ getPanelDisplayName(p.id) }}</span>
                <span v-if="isPanelOccupiedByOther(p.id)" class="panel-shell-hint">{{ t('ai.occupied') }}</span>
                <span v-else class="panel-shell-hint">{{ getPanelShellHint(p.id) }}</span>
              </MenuItem>
            </Menu>
        </div>
      </div>

      <div
        :id="aiDropId"
        class="input-container"
        data-file-drop-target
        @dragenter.prevent="onDropDragEnter"
        @dragover.prevent="onDropDragOver"
        @dragleave="onDropDragLeave"
        @drop="onDropDragDrop"
      >
        <div v-if="aiDropHover" class="ai-drop-overlay">
          <span>{{ t('ai.attachmentDropHere') }}</span>
        </div>
        <!-- # reference dropdown -->
        <div
          v-if="hashDropdownVisible && hashMatchingPanels.length > 0"
          class="hash-dropdown"
        >
          <div
            v-for="(p, i) in hashMatchingPanels"
            :key="p.id"
            class="hash-dropdown-item"
            :class="{ highlighted: i === hashHighlightIndex }"
            @mousedown.prevent="onSelectHashPanel(p.title)"
          >
            <span class="hash-panel-name">#{{ p.title }}</span>
            <span v-if="lockedPanels.includes(p.id)" class="hash-associated-badge">已关联</span>
            <span class="hash-panel-hint">{{ getPanelShellHint(p.id) }}</span>
          </div>
        </div>

        <!-- / skill & command dropdown -->
        <div
          v-if="skillDropdownVisible && skillMatchingItems.length > 0"
          class="skill-dropdown"
        >
          <div
            v-for="(item, i) in skillMatchingItems"
            :key="item.kind + '/' + item.name"
            class="skill-dropdown-item"
            :class="{ highlighted: i === skillHighlightIndex }"
            @mousedown.prevent="onSelectItem(item)"
          >
            <component :is="item.kind === 'command' ? Terminal : BookOpen" :size="'0.8125rem'" class="skill-dropdown-kind-icon" />
            <span class="skill-dropdown-name">/{{ item.name }}</span>
            <span v-if="item.kind === 'command' && item.argumentHint" class="skill-dropdown-args">{{ item.argumentHint }}</span>
            <span class="skill-dropdown-desc">{{ item.description }}</span>
          </div>
        </div>

        <div v-if="attachments.length" class="attachments-row">
          <div v-for="att in attachments" :key="att.id" class="attachment-chip" :title="`${att.name} · ${formatBytes(att.size)}`">
            <img v-if="att.kind === 'image'" class="attachment-thumb" :src="attachmentPreviewUrl(att)" :alt="att.name" />
            <FileText v-else :size="16" class="attachment-icon" />
            <div class="attachment-meta">
              <span class="attachment-name">{{ att.name }}</span>
              <span class="attachment-size">{{ formatBytes(att.size) }}</span>
            </div>
            <button class="attachment-remove" :title="t('ai.attachRemove')" @click="removeAttachment(att.id)">
              <X :size="12" />
            </button>
          </div>
        </div>
        <div class="textarea-wrap">
          <div
            ref="editableRef"
            class="ai-editable"
            :contenteditable="lockedPanels.length > 0 || currentIsTerminal ? 'true' : 'false'"
            :data-placeholder="lockedPanels.length === 0 && !currentIsTerminal ? t('ai.noTerminalHint') : t('ai.placeholder')"
            @input="onEditableInput"
            @keydown="onKeydown"
            @paste="onPaste"
          />
        </div>
        <input
          ref="fileInputRef"
          class="attachment-file-input"
          type="file"
          multiple
          :accept="ATTACHMENT_FILE_ACCEPT"
          @change="onFileInputChange"
        />
        <div class="input-actions">
          <div class="input-actions-left">
            <!-- Attach / terminal-reference / skill actions collapsed behind a
                 single "+" button; the items dispatch to the same handlers the
                 removed standalone buttons used. -->
            <button
              class="ghost-btn hash-btn add-btn"
              :title="t('ai.addMenu')"
              :disabled="lockedPanels.length === 0 && !currentIsTerminal"
              @click.stop="addMenuRef?.toggle($event.currentTarget)"
            >
              <Plus :size="14" />
            </button>
            <Menu ref="addMenuRef" v-model:visible="addMenuVisible">
              <MenuItem v-if="!isMobile" iconic :icon="Paperclip" @click="runAddAction(onAttachClick)">{{ t('ai.attachFile') }}</MenuItem>
              <MenuItem iconic :icon="Hash" @click="runAddAction(onHashButtonClick)">{{ t('ai.quoteTerminal') }}</MenuItem>
              <MenuItem iconic :icon="SquareSlash" @click="runAddAction(onSlashButtonClick)">{{ t('ai.skillCommand') }}</MenuItem>
            </Menu>
            <template v-if="settingsStore.settings.ai.models.length > 0">
              <button class="ghost-btn model-btn" :title="currentModelName" @click.stop="modelMenuRef?.toggle($event.currentTarget)">
                <span>{{ currentModelName }}</span>
                <span v-if="reasoningPreference.reasoningEffort !== 'default'" class="model-effort">{{ reasoningLabel(reasoningPreference.reasoningEffort) }}</span>
                <ChevronDown :size="12" />
              </button>
              <Menu ref="modelMenuRef" v-model:visible="modelMenuVisible" root-class="ai-model-menu">
                <MenuItem
                  v-for="item in modelMenuItems"
                  :key="item.key"
                  iconic
                  :icon="item.icon"
                  :class="{ active: item.active }"
                  @click="onModelSelect(item.key)"
                >
                  <span>{{ item.label }}</span>
                </MenuItem>
                <MenuDivider />
                <div class="reasoning-row" :class="{ disabled: reasoningDisabled }" @click.stop>
                  <span class="reasoning-row-label">{{ t('ai.reasoningEffort') }} ({{ reasoningLabel(reasoningPreference.reasoningEffort) }})</span>
                  <div class="reasoning-slider">
                    <div class="reasoning-slider-rail">
                      <span
                        v-for="(effort, i) in REASONING_EFFORTS"
                        :key="effort"
                        class="reasoning-slider-dot"
                        :style="{ left: `${(i / (REASONING_EFFORTS.length - 1)) * 100}%` }"
                      ></span>
                      <span class="reasoning-slider-thumb" :style="{ left: `${reasoningPercent}%` }"></span>
                    </div>
                    <input
                      class="reasoning-slider-input"
                      type="range"
                      min="0"
                      :max="REASONING_EFFORTS.length - 1"
                      step="1"
                      :value="reasoningIndex"
                      :disabled="reasoningDisabled"
                      :aria-label="t('ai.reasoningEffort')"
                      @input="onReasoningSlide"
                    />
                  </div>
                </div>
                <MenuDivider />
                <MenuItem iconic :icon="Plus" @click="onModelSelect('__add_model__')">
                  {{ t('settings.addModel') }}
                </MenuItem>
              </Menu>
            </template>
            <button v-else class="ghost-btn model-btn add-model-btn" @click="onModelChange('__add_model__')">
            <Plus :size="'0.875rem'" />
            <span>{{ t('settings.addModel') }}</span>
          </button>
          </div>
          <div class="input-actions-right">
            <button class="ghost-btn mode-btn" :title="modeLabel" @click.stop="modeMenuRef?.toggle($event.currentTarget)">{{ modeLabel }}</button>
            <Menu ref="modeMenuRef" v-model:visible="modeMenuVisible">
              <MenuItem iconic :icon="ShieldCheck" @click="onModeSelect('confirm_all')">
                <span class="mode-option mode-confirm">{{ t('ai.confirmAll') }}</span>
              </MenuItem>
              <MenuItem iconic :icon="Pencil" @click="onModeSelect('confirm_write')">
                <span class="mode-option mode-write">{{ t('ai.confirmWrite') }}</span>
              </MenuItem>
              <MenuItem iconic :icon="TriangleAlert" @click="onModeSelect('confirm_dangerous')">
                <span class="mode-option mode-warning">{{ t('ai.confirmDangerous') }}</span>
              </MenuItem>
              <MenuItem iconic :icon="Zap" @click="onModeSelect('bypass')">
                <span class="mode-option mode-auto">{{ t('ai.bypass') }}</span>
              </MenuItem>
            </Menu>
            <button
              v-if="!(busy && !inputText.trim())"
              class="send-btn"
              :disabled="(!inputText.trim() && !hasSkillTag && !hasCommandTag && !attachments.length) || (lockedPanels.length === 0 && !currentIsTerminal)"
              :title="busy ? t('ai.queue') : sendTooltip"
              @click="onSend"
            >
              <ArrowUp :size="'1.125rem'" />
            </button>
            <button v-else class="send-btn stop" :title="t('ai.stop')" @click="onStop">
              <Square :size="'0.9375rem'" :fill="'currentColor'" />
            </button>
          </div>
        </div>
      </div>
    </div>

  </div>
</template>

<script setup lang="ts">
import { ref, nextTick, computed, watch, onMounted, onUnmounted } from 'vue'
import { X, Trash2, History, MessageSquarePlus, Search, ChevronDown, ChevronUp, ArrowUp, Square, Plus, BookOpen, Terminal, Pencil, Paperclip, FileText, Hash, SquareSlash, MessageSquare, MessageSquareText, MessageSquareCheck, LoaderCircle, Copy, Sparkles, Download, Scissors, Bot, ShieldCheck, TriangleAlert, Zap, NotebookPen } from '@lucide/vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAIStore } from '../stores/aiStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useUiLayoutStore } from '../stores/uiLayoutStore'
import { useSkillStore } from '../stores/skillStore'
import { useCommandStore } from '../stores/commandStore'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useI18n } from '../i18n'
import { winRMShellLabel } from '../services/panelShell'
import { runAgent, compactConversation, approveTool, rejectTool, continueAgent, answerQuestion, dismissQuestion, checkRunLocks } from '../services/agent'
import type { RunAgentResult } from '../services/agent'
import type { AISession } from '../types/ai'
import { CancelAIRequest, CancelAICompaction, SaveFileDialogFiltered, WriteFileBase64, ReadLocalAttachmentFile, ClipboardGetFiles, ClipboardReadFileChunkByID } from '../../bindings/github.com/ys-ll/uniterm/app'
import type { AIAttachment, ExecutionMode, AIReasoningEffort } from '../types/ai'
import { REASONING_EFFORTS, normalizeReasoning } from '../services/aiReasoning'
import {
  ATTACHMENT_FILE_ACCEPT,
  ATTACHMENT_LIMITS,
  attachmentErrorMessageKey,
  attachmentFormatsLabel,
  attachmentPreviewUrl,
  bytesFromBase64,
  classifyAttachment,
  createImageAttachmentFromDataURL,
  formatBytes,
  readAttachmentFile,
  validateAttachment,
} from '../services/attachments'
import { useNativeFileDrop } from '../composables/useFilePanel'
import { isMobilePlatform } from '../utils/platform'
import { tryAndroidSave } from '../utils/androidSave'
import { saveBase64InWebServerMode } from '../services/webSftpBridge'
import AIMessage from './AIMessage.vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import { Clipboard } from '@wailsio/runtime'
import MenuDivider from './MenuDivider.vue'
import { writeClipboard } from '../composables/useClipboardWrite'
import { saveTextToNote } from '../composables/useSaveToNote'
import { formatClock, formatDuration } from '../utils/timeFormat'
import { useLocalStateStore } from '../stores/localStateStore'
import { effectiveModelNames, DEFAULT_CONTEXT_TOKEN_BUDGET } from '../types/settings'
import { aiBrandIcon } from '../utils/aiBrandIcons'
import { computeCacheHitRate, computeContextOccupancy, formatTokenCount } from '../services/aiUsage'

const aiStore = useAIStore()
const settingsStore = useSettingsStore()
const tabStore = useTabStore()
const panelStore = usePanelStore()
const skillStore = useSkillStore()
const commandStore = useCommandStore()
const { t } = useI18n()
const editableRef = ref<HTMLDivElement | null>(null)

// Derive plain text from contenteditable div (hash-tag spans contribute #PanelName)
function getEditableText(): string {
  const el = editableRef.value
  if (!el) return ''
  let text = ''
  const walk = (node: Node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      text += node.textContent || ''
    } else if (node instanceof HTMLElement) {
      if (node.classList.contains('skill-tag')) {
        // skill tag 不贡献文本(skill 正文单独注入,不发给终端)
        return
      }
      if (node.classList.contains('command-tag')) {
        return // command tag 不贡献文本（正文后台组装）
      }
      if (node.classList.contains('hash-tag')) {
        text += node.getAttribute('data-ref') || node.textContent || ''
      } else {
        node.childNodes.forEach(walk)
      }
    }
  }
  el.childNodes.forEach(walk)
  return text
}

// 从输入框里提取已插入的 skill 名(取第一个 skill-tag)
function extractSkillFromInput(): string | null {
  const el = editableRef.value
  if (!el) return null
  const tag = el.querySelector('.skill-tag')
  return tag?.getAttribute('data-skill') || null
}

// Create a skill inline tag span (/name), styled like a hash-tag, carries data-skill
function createSkillTagSpan(name: string): HTMLSpanElement {
  const span = document.createElement('span')
  span.className = 'hash-tag skill-tag'
  span.setAttribute('data-skill', name)
  span.contentEditable = 'false'
  span.textContent = '/' + name
  const el = editableRef.value
  if (el) {
    for (const attr of el.attributes) {
      if (attr.name.startsWith('data-v-')) {
        span.setAttribute(attr.name, '')
        break
      }
    }
  }
  return span
}

function createCommandTagSpan(name: string): HTMLSpanElement {
  const span = document.createElement('span')
  span.className = 'hash-tag command-tag'
  span.setAttribute('data-command', name)
  span.contentEditable = 'false'
  span.textContent = '/' + name
  const el = editableRef.value
  if (el) {
    for (const attr of el.attributes) {
      if (attr.name.startsWith('data-v-')) { span.setAttribute(attr.name, ''); break }
    }
  }
  return span
}

function extractCommandFromInput(): { name: string; args: string } | null {
  const el = editableRef.value
  if (!el) return null
  const tag = el.querySelector('.command-tag')
  const name = tag?.getAttribute('data-command')
  if (!name) return null
  // 参数 = tag 之后的纯文本
  let args = ''
  let after = false
  const walk = (node: Node) => {
    if (node === tag) { after = true; return }
    if (!after) return
    if (node.nodeType === Node.TEXT_NODE) { args += node.textContent || ''; return }
    // skill/command/hash tag 的文本（/name、#panel）不是参数，跳过
    if (node instanceof HTMLElement && (node.classList.contains('skill-tag') || node.classList.contains('command-tag') || node.classList.contains('hash-tag'))) return
    node.childNodes.forEach(walk)
  }
  el.childNodes.forEach(walk)
  return { name, args: args.trim() }
}

// Create a hash-tag span with scoped CSS attribute so styles apply
function createHashTagSpan(panelTitle: string): HTMLSpanElement {
  const span = document.createElement('span')
  span.className = 'hash-tag'
  span.setAttribute('data-ref', '#' + panelTitle)
  span.contentEditable = 'false'
  span.textContent = '#' + panelTitle
  // Copy scoped style attribute from editable div so Vue scoped CSS matches
  const el = editableRef.value
  if (el) {
    for (const attr of el.attributes) {
      if (attr.name.startsWith('data-v-') || attr.name.startsWith('data-v')) {
        span.setAttribute(attr.name, '')
        break
      }
    }
  }
  return span
}

// Computed: input text (for watch)
const inputText = ref('')
const hasSkillTag = ref(false)
const hasCommandTag = ref(false)

// Reuse saved user text across retained sessions, including after a fresh restart.
const inputHistory = computed(() => aiStore.sessions.flatMap(session => session.messages
  .filter(message => message.role === 'user' && message.content.trim())
  .map(message => ({ text: message.content, time: message.createdAt || session.createdAt })).reverse())
  .sort((a, b) => b.time - a.time)
  .map(message => message.text))
let inputHistoryIndex = -1
let recalledInput: string | null = null

function resetInputHistory() {
  inputHistoryIndex = -1
  recalledInput = null
}

// If history shifts underneath the cursor, preserve the recalled text as a draft.
watch(inputHistory, history => {
  if (inputHistoryIndex >= 0 && history[inputHistoryIndex] !== recalledInput) resetInputHistory()
}, { flush: 'sync' })

// --- Attachments -----------------------------------------------------------
// Images and text files queued for the next user turn. Validated on the way in
// (services/attachments.ts) so nothing invalid ever reaches the input box.
// Hidden on mobile, where the file picker and clipboard plumbing are absent.
const isMobile = isMobilePlatform()
const attachments = ref<AIAttachment[]>([])
const fileInputRef = ref<HTMLInputElement | null>(null)

function showAttachmentError(key: string, params?: Record<string, string | number>) {
  ElMessage.error(t(key, params))
}

function removeAttachment(id: string) {
  attachments.value = attachments.value.filter((a) => a.id !== id)
}

function clearAttachments() {
  attachments.value = []
}

function onAttachClick() {
  fileInputRef.value?.click()
}

/** Add one file, reporting the reason on rejection instead of dropping it. */
async function addFile(file: File) {
  const verdict = validateAttachment({ name: file.name, size: file.size, type: file.type }, attachments.value)
  if (!verdict.ok) {
    showAttachmentError(attachmentErrorMessageKey(verdict.error), verdict.error.params)
    return
  }
  try {
    attachments.value = [...attachments.value, await readAttachmentFile(file, verdict.kind, verdict.mime)]
  } catch (e) {
    const key = e instanceof Error && e.message === 'binary file' ? 'ai.attachmentBinary'
      : e instanceof Error && e.message === 'image pixels too large' ? 'ai.attachmentTooLargePixels'
      : 'ai.attachmentReadFailed'
    showAttachmentError(key, { name: file.name, limit: ATTACHMENT_LIMITS.maxImageSide })
  }
}

async function onFileInputChange(e: Event) {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files || [])
  // Reset immediately so picking the same file twice still fires 'change'.
  input.value = ''
  for (const file of files) await addFile(file)
}

// --- Drag-drop attachments (native OS paths) --------------------------------
//
// OS file drops never carry content into the webview (the window runs with
// EnableFileDrop, so Wails intercepts them at the native layer); the DOM
// dragenter/leave handlers below only drive the hover overlay. The real file
// paths arrive via the common:WindowFilesDropped event, routed here by this
// container's data-file-drop-target id, and are read off disk by the
// ReadLocalAttachmentFile binding.

const aiDropId = 'ai-drop-' + (crypto.randomUUID?.() || Math.random().toString(36).slice(2))
const aiDropHover = ref(false)
let aiDropEnterCount = 0
// Mirror the attach button's gating: no attachments on mobile or with no
// terminal to send them with.
const dropAllowed = computed(() => !isMobile && (lockedPanels.value.length > 0 || currentIsTerminal.value))

const nativeDrop = useNativeFileDrop({
  elementId: aiDropId,
  isActive: () => dropAllowed.value,
  upload: (paths) => onNativePathsDropped(paths),
})

function onDropDragEnter(e: DragEvent) {
  if (!dropAllowed.value || !e.dataTransfer?.types.includes('Files')) return
  aiDropEnterCount++
  aiDropHover.value = true
}

function onDropDragOver(e: DragEvent) {
  if (!dropAllowed.value || !e.dataTransfer?.types.includes('Files')) return
  e.dataTransfer.dropEffect = 'copy'
}

function onDropDragLeave() {
  if (--aiDropEnterCount <= 0) {
    aiDropEnterCount = 0
    aiDropHover.value = false
  }
}

function onDropDragDrop() {
  // The native layer consumes the drop; here we only retire the overlay.
  aiDropEnterCount = 0
  aiDropHover.value = false
}

/** Add files dropped as absolute OS paths. The whitelist is checked before
 *  reading (unsupported files never touch disk reads); everything else reuses
 *  addFile, so per-kind caps, count limits, the pixel check and the binary
 *  probe all behave exactly like the file picker. */
async function onNativePathsDropped(paths: string[]) {
  for (const p of paths) {
    const name = p.replace(/\\/g, '/').split('/').pop() || p
    if (!classifyAttachment(name, '')) {
      showAttachmentError('ai.attachmentUnsupportedType', { name, formats: attachmentFormatsLabel })
      continue
    }
    try {
      const f = await ReadLocalAttachmentFile(p)
      await addFile(new File([bytesFromBase64(f.dataB64)], f.name || name))
    } catch (e) {
      const detail = (e as any)?.toString?.() || String(e)
      if (detail.includes('AI_ATTACHMENT_IS_DIRECTORY')) {
        showAttachmentError('ai.attachmentIsDirectory', { name })
      } else if (detail.includes('AI_ATTACHMENT_TOO_LARGE')) {
        showAttachmentError('ai.attachmentTooLarge', { name, limit: formatBytes(ATTACHMENT_LIMITS.maxImageBytes) })
      } else if (detail.includes('AI_ATTACHMENT_EMPTY')) {
        showAttachmentError('ai.attachmentEmpty', { name })
      } else {
        showAttachmentError('ai.attachmentReadFailed', { name })
      }
    }
  }
}

/** Max display length for a pasted image's file name (beyond this it is truncated
 *  with an ellipsis, keeping the extension so the type stays readable). */
const PASTED_NAME_MAX = 40
/** Chromium names pasted screenshots with generic names like "image.png"; these
 *  are treated as unnamed so they fall back to the localized "pasted image" label. */
const GENERIC_IMAGE_NAME = /^image\.(png|jpe?g|bmp|webp|gif)$/i

/** Strip any directory path and characters that are not valid in a file name. */
function sanitizeBasename(name: string): string {
  return name.replace(/^.*[\\/]/, '').replace(/["<>:/\\|?*\u0000-\u001f]/g, '_').trim()
}

/** Shorten a file name to PASTED_NAME_MAX, keeping the extension and appending an
 *  ellipsis to the stem when truncation is needed. */
function truncateFileName(name: string): string {
  if (name.length <= PASTED_NAME_MAX) return name
  const dot = name.lastIndexOf('.')
  const ext = dot > 0 ? name.slice(dot) : ''
  const stem = dot > 0 ? name.slice(0, dot) : name
  const maxStem = PASTED_NAME_MAX - ext.length - 1 // "-1" reserves room for the ellipsis
  if (maxStem <= 0) return name.slice(0, PASTED_NAME_MAX)
  return `${stem.slice(0, maxStem)}…${ext}`
}

/** If baseName is already used by a current attachment, append a -2/-3/… suffix
 *  before the extension so pasted images never share a name. */
function uniqueAttachmentName(baseName: string): string {
  const used = new Set(attachments.value.map((a) => a.name))
  if (!used.has(baseName)) return baseName
  const dot = baseName.lastIndexOf('.')
  const stem = dot > 0 ? baseName.slice(0, dot) : baseName
  const ext = dot > 0 ? baseName.slice(dot) : ''
  let i = 2
  while (used.has(`${stem}-${i}${ext}`)) i++
  return `${stem}-${i}${ext}`
}

/** Resolve a pasted image's final display name. A real file name (from Explorer)
 *  is kept and truncated; an unnamed bitmap (screenshot) falls back to the
 *  localized "pasted image" label. Both are made unique against current atts. */
function resolvePastedName(rawName: string): string {
  const clean = sanitizeBasename(rawName)
  const generic = !clean || GENERIC_IMAGE_NAME.test(clean)
  const base = generic ? t('ai.attachPastedImage') : truncateFileName(clean)
  return uniqueAttachmentName(base)
}

function attachClipboardImage(blob: Blob | null | undefined, fallbackMime = '', sourceName?: string): boolean {
  if (!blob || !blob.size) return false
  const rawName = sourceName || (blob instanceof File ? blob.name : '')
  const name = resolvePastedName(rawName)
  const verdict = validateAttachment({ name, size: blob.size, type: blob.type || fallbackMime }, attachments.value)
  if (!verdict.ok) {
    showAttachmentError(attachmentErrorMessageKey(verdict.error), verdict.error.params)
    return true
  }
  const reader = new FileReader()
  reader.onerror = () => showAttachmentError('ai.attachmentReadFailed', { name })
  reader.onload = () => {
    createImageAttachmentFromDataURL(typeof reader.result === 'string' ? reader.result : '', name, blob.size, verdict.mime)
      .then((att) => {
        attachments.value = [...attachments.value, att]
      })
      .catch((e: unknown) => {
        const key = e instanceof Error && e.message === 'image pixels too large' ? 'ai.attachmentTooLargePixels' : 'ai.attachmentReadFailed'
        showAttachmentError(key, { name, limit: ATTACHMENT_LIMITS.maxImageSide })
      })
  }
  reader.readAsDataURL(blob)
  return true
}

/** Pull an image out of a DOM paste event's clipboard data, if any. */
function clipboardImageFromEvent(e: ClipboardEvent): Blob | null {
  const items = e.clipboardData?.items
  if (items) {
    for (const item of Array.from(items)) {
      if (item.kind === 'file' && item.type.startsWith('image/')) {
        const file = item.getAsFile()
        if (file) return file
      }
    }
  }
  const files = e.clipboardData?.files
  if (files) {
    for (const file of Array.from(files)) {
      if (file.type.startsWith('image/')) return file
    }
  }
  return null
}

/**
 * Read a clipboard image through the async Clipboard API. Resolves to null
 * whenever the API is missing or denied (WebKitGTK and WKWebView both refuse
 * it without an explicit permission delegate), which is why the DOM paste
 * event is the primary source and this is only the fallback.
 */
async function readClipboardImage(): Promise<Blob | null> {
  const clipboard = navigator.clipboard
  if (!clipboard || typeof clipboard.read !== 'function') return null
  const items = await clipboard.read()
  for (const item of items) {
    const type = item.types.find((tp) => tp.startsWith('image/'))
    if (type) return await item.getType(type)
  }
  // Screenshots arrive as image/* (handled above). Local files copied from the
  // OS (e.g. Explorer) are not visible to this API — 'Files' is not a MIME
  // type, so there is nothing to getType; those are covered by the Go
  // backend's CF_HDROP reader (ClipboardGetFiles) in aiSidebarPasteFromClipboard.
  return null
}

/**
 * Last-resort clipboard read for paste events that carried no data. Prefers an
 * image from the async Clipboard API, then the Wails clipboard for text. The
 * read is raced against a short deadline so a slow or permission-gated call
 * can never leave paste hanging — once the text fallback has run, a late image
 * is ignored.
 */
function pasteFromClipboard() {
  let settled = false
  const pasteText = () => {
    if (settled) return
    settled = true
    Clipboard.Text().then(text => { if (text) insertTextAtCursor(text) }).catch(() => {})
  }
  const timer = window.setTimeout(pasteText, 500)
  void readClipboardImage()
    .then(blob => {
      if (settled) return
      window.clearTimeout(timer)
      settled = true
      if (!attachClipboardImage(blob)) pasteText()
    })
    .catch(() => {
      window.clearTimeout(timer)
      pasteText()
    })
}

/**
 * Right-click "Paste" hook consumed by the app-wide input context menu (App.vue).
 * The global menu only offers paste for editable targets, so a call here always
 * means the AI input is editable.
 *
 * Ctrl+V works for local files copied from Explorer because Chromium surfaces the
 * clipboard file reference in a genuine DOM paste event as an image/* item, which
 * onPaste attaches. Right-click has no such event, so we try the async Clipboard
 * API first (readClipboardImage, covers screenshots/bitmaps), then the Go
 * backend's CF_HDROP reader (ClipboardGetFiles), which is the only way to see
 * files copied from the OS file explorer, and finally replay a real paste via
 * document.execCommand('paste') — a no-op in Chromium, so App.vue then falls
 * back to inserting plain clipboard text.
 */
async function aiSidebarPasteFromClipboard(): Promise<boolean> {
  const el = editableRef.value
  if (!el) return false
  el.focus()
  // Bitmap (screenshot) content is visible to the async Clipboard API.
  const blob = await readClipboardImage().catch(() => null)
  if (attachClipboardImage(blob)) return true
  // Files copied from Explorer arrive as CF_HDROP in the OS clipboard, which no
  // browser API can see. Ask the Go backend to enumerate them and read the image
  // ones back as base64 so they attach like a screenshot.
  try {
    const files = await ClipboardGetFiles()
    let attached = 0
    for (const f of files) {
      const name = f.name || ''
      if (!/\.(png|jpe?g|gif|webp|bmp|avif)$/i.test(name)) continue
      if (!f.id || !f.size) continue
      // Same gate as every other attach path, so size/count rejections show a
      // visible error instead of the backend read failing silently (the Go
      // reader also caps chunks at 8MB; images are capped lower anyway).
      const verdict = validateAttachment({ name, size: f.size, type: mimeFromName(name) }, attachments.value)
      if (!verdict.ok) {
        showAttachmentError(attachmentErrorMessageKey(verdict.error), verdict.error.params)
        continue
      }
      try {
        const dataB64 = await ClipboardReadFileChunkByID(f.id, 0, f.size)
        const bytes = bytesFromBase64(dataB64)
        const attName = resolvePastedName(f.name || '')
        const att = await createImageAttachmentFromDataURL(canvasDataURL(attName, bytes), attName, bytes.byteLength, mimeFromName(attName))
        attachments.value = [...attachments.value, att]
        attached++
      } catch {
        // Skip a single un-decodable image without aborting the rest.
      }
    }
    if (attached > 0) return true
  } catch {
    // No CF_HDROP present or read failed — fall through.
  }
  // Last resort: replay a genuine paste via execCommand so onPaste's own text
  // handling runs. Return false when nothing was pasted so App.vue can fall back
  // to inserting plain clipboard text.
  try {
    return document.execCommand('paste')
  } catch {
    return false
  }
}

/** Best-effort MIME for a pasted image file, keyed off its extension. */
function mimeFromName(name: string): string {
  switch ((name.split('.').pop() || '').toLowerCase()) {
    case 'png': return 'image/png'
    case 'jpg': case 'jpeg': return 'image/jpeg'
    case 'gif': return 'image/gif'
    case 'webp': return 'image/webp'
    case 'bmp': return 'image/bmp'
    case 'avif': return 'image/avif'
    case 'svg': return 'image/svg+xml'
    default: return 'image/png'
  }
}

/** Encode raw image bytes (from a pasted file) as a data URL for the attachment path. */
function canvasDataURL(name: string, bytes: Uint8Array): string {
  return 'data:' + mimeFromName(name) + ';base64,' + base64FromBytes(bytes)
}

function base64FromBytes(bytes: Uint8Array): string {
  let binary = ''
  const chunk = 0x8000
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk))
  }
  return btoa(binary)
}

function syncInputText() {
  inputText.value = getEditableText()
  hasSkillTag.value = extractSkillFromInput() !== null
  hasCommandTag.value = extractCommandFromInput() !== null
  if (inputText.value !== recalledInput || hasSkillTag.value || hasCommandTag.value) resetInputHistory()
}

function onEditableInput() {
  resetInputHistory()
  syncInputText(); refreshHashDropdown(); refreshSkillDropdown()
}

// MutationObserver as backup — catches changes that don't fire 'input' event
onMounted(() => {
  if (editableRef.value) {
    editableObserver = new MutationObserver(() => {
      syncInputText()
      // Recalled / or # text must not open a menu and steal the next history key.
      if (inputHistoryIndex < 0) { refreshHashDropdown(); refreshSkillDropdown() }
    })
    editableObserver.observe(editableRef.value, { childList: true, subtree: true, characterData: true })
  }
})

function focusInput() {
  nextTick(() => {
    editableRef.value?.focus()
  })
}

const visibleMessages = computed(() => {
  return aiStore.messages.filter(m => {
    // Pending-send bubbles render in their own block after the thinking
    // indicator so they stay at the very bottom of the transcript, below the
    // running command / status row (see pendingSendMessages).
    if (m.pendingSend) return false
    if (m.role === 'tool' && m.tool_call_id) return false
    if (m.role === 'tool' && !m.tool_call_id) return true
    if (m.role !== 'assistant') return true
    const hasPending = aiStore.pendingCommand?.messageId === m.id
    return m.content || m.tool_calls?.length || hasPending || m.needsContinue
  })
})

// Queued user input shown at the bottom of the transcript while the agent is
// busy: after the running command and the thinking/status row, never above them.
const pendingSendMessages = computed(() => aiStore.queuedMessages)

// Index in visibleMessages after which the compaction record renders:
// the message the last summary attempt split the history at, not the
// bottom of the transcript. If the anchor message itself is hidden (a paired
// tool result), the record rides with the nearest visible message above it;
// if the anchor is gone entirely, the record falls back to the bottom
// (contextRecordIndex < 0).
const contextRecordIndex = computed(() => {
  const record = aiStore.contextRecord
  if (!record?.afterId) return -1
  const full = aiStore.messages
  const cutFull = full.findIndex(m => m.id === record.afterId)
  if (cutFull < 0) return -1
  const visible = visibleMessages.value
  const visibleIdx = visible.findIndex(m => m.id === record.afterId)
  if (visibleIdx >= 0) return visibleIdx
  for (let i = cutFull - 1; i >= 0; i--) {
    const idx = visible.findIndex(m => m.id === full[i].id)
    if (idx >= 0) return idx
  }
  return 0
})

// ── Search ──
const searchVisible = ref(false)
const searchText = ref('')
const searchInputRef = ref<HTMLInputElement>()
const currentMatchIndex = ref(0)
const totalMatchCount = ref(0)

function onSearchInput() {
  currentMatchIndex.value = 0
  highlightMatches()
}

function highlightMatches() {
  nextTick(() => {
    const marks = messagesRef.value?.querySelectorAll('mark.ai-search-highlight')
    totalMatchCount.value = marks?.length || 0
    updateActiveMark()
  })
}

function updateActiveMark() {
  const marks = messagesRef.value?.querySelectorAll('mark.ai-search-highlight')
  marks?.forEach((m, i) => {
    m.classList.toggle('active', i === currentMatchIndex.value)
  })
  if (marks && marks[currentMatchIndex.value]) {
    marks[currentMatchIndex.value].scrollIntoView({ block: 'center', behavior: 'smooth' })
  }
}

function onSearchNext() {
  if (totalMatchCount.value === 0) return
  currentMatchIndex.value = (currentMatchIndex.value + 1) % totalMatchCount.value
  updateActiveMark()
}

function onSearchPrev() {
  if (totalMatchCount.value === 0) return
  currentMatchIndex.value = (currentMatchIndex.value - 1 + totalMatchCount.value) % totalMatchCount.value
  updateActiveMark()
}

function closeSearch() {
  searchVisible.value = false
  searchText.value = ''
  currentMatchIndex.value = 0
  totalMatchCount.value = 0
}

// Watch for DOM changes (messages loaded/streamed) to re-count highlights
watch(() => [searchText.value, visibleMessages.value.length], () => {
  if (searchText.value) highlightMatches()
})
// Notice-bar text for a retry that was interrupted by Stop: the progress
// (N/M) plus the error that triggered it, if one was captured.
const interruptedRetryLabel = computed(() => {
  const r = aiStore.interruptedRetry
  if (!r) return ''
  const progress = t('ai.retryAttempt', { current: r.retryNumber, total: r.maxRetries })
  return r.error ? `${progress} ${r.error}` : progress
})

const statusText = computed(() => {
  if (aiStore.pendingCommand) return t('ai.confirming')
  if (aiStore.pendingQuestion) return t('ai.awaitingAnswer')
  if (aiStore.retryStatus) {
    const status = aiStore.retryStatus
    return t(status.delaySeconds > 0 ? 'ai.retryWaiting' : 'ai.retryAttempt', {
      seconds: status.delaySeconds, current: status.retryNumber, total: status.maxRetries,
    })
  }
  const key = `ai.${aiStore.status}` as any
  return t(key) || t('ai.thinking')
})

// ── Live thinking box (click the status text to expand/collapse) ──
// The panel shows the live thinking stream, which only exists while the
// status is 'thinking'. In every other running state (outputting, executing,
// compacting) the content would be the previous thinking phase's leftover,
// so the toggle affordance is hidden there; per-message thinking stays
// reviewable in the message bubbles.
const thinkingToggleVisible = computed(() => aiStore.isRunning && aiStore.status === 'thinking')
const thinkingPanelRef = ref<HTMLDivElement>()

function scrollThinkingToBottom() {
  const el = thinkingPanelRef.value
  if (el) el.scrollTop = el.scrollHeight
}

function toggleThinking() {
  aiStore.thinkingExpanded = !aiStore.thinkingExpanded
  if (aiStore.thinkingExpanded) nextTick(scrollThinkingToBottom)
}

// Streaming thinking deltas append many times a second and the <pre> rewrites
// its whole text node on each update — O(n²) DOM churn over a long reasoning
// trace. The panel is skipped entirely while collapsed (v-if above), and while
// open the text renders from a trailing-throttled snapshot.
const THINKING_RENDER_THROTTLE_MS = 150
const thinkingForRender = ref(aiStore.thinkingText)
let thinkingRenderPending: string | null = null
let thinkingRenderTimer: ReturnType<typeof setTimeout> | null = null
watch(() => aiStore.thinkingText, (val) => {
  thinkingRenderPending = val
  if (thinkingRenderTimer !== null) return
  thinkingRenderTimer = setTimeout(() => {
    thinkingRenderTimer = null
    if (thinkingRenderPending !== null) thinkingForRender.value = thinkingRenderPending
    thinkingRenderPending = null
    if (aiStore.thinkingExpanded) nextTick(scrollThinkingToBottom)
  }, THINKING_RENDER_THROTTLE_MS)
})
onUnmounted(() => {
  if (thinkingRenderTimer !== null) clearTimeout(thinkingRenderTimer)
})

// 1s tick feeding the live elapsed counters shown in the status row while
// the model is thinking or the context summary is running.
const thinkingTick = ref(0)
let thinkingTickTimer: ReturnType<typeof setInterval> | null = null
watch(
  () => aiStore.isRunning && (aiStore.status === 'thinking' || aiStore.status === 'compacting'),
  (on) => {
    if (on && thinkingTickTimer === null) {
      thinkingTick.value = Date.now()
      thinkingTickTimer = setInterval(() => { thinkingTick.value = Date.now() }, 1000)
    } else if (!on && thinkingTickTimer !== null) {
      clearInterval(thinkingTickTimer)
      thinkingTickTimer = null
    }
  },
  { immediate: true }
)
onUnmounted(() => { if (thinkingTickTimer !== null) clearInterval(thinkingTickTimer) })

const liveThinkingElapsed = computed(() => {
  if (aiStore.status !== 'thinking' || !aiStore.thinkingStartedAt) return ''
  return formatDuration(Math.max(0, thinkingTick.value - aiStore.thinkingStartedAt))
})

const liveCompactionElapsed = computed(() => {
  if (aiStore.status !== 'compacting' || !aiStore.compactionStartedAt) return ''
  return formatDuration(Math.max(0, thinkingTick.value - aiStore.compactionStartedAt))
})

const thinkingStartLabel = computed(() => formatClock(aiStore.thinkingStartedAt))

const messagesRef = ref<HTMLDivElement>()

// Header-left label: the current session's name, falling back to the
// new-session label before a session exists.
const currentSessionObj = computed(() =>
  aiStore.sessions.find(s => s.id === aiStore.currentSessionId),
)

const currentSessionName = computed(() => {
  return currentSessionObj.value?.name?.trim() || t('ai.newSession')
})

const currentSessionUsage = computed(() => currentSessionObj.value?.usageSummary)

const currentUsageAllEstimated = computed(() => {
  const u = currentSessionUsage.value
  return !!u && u.requestCount > 0 && (u.estimatedCount || 0) >= u.requestCount
})

const currentCacheHitRate = computed(() => computeCacheHitRate(currentSessionUsage.value))

const currentContextBudget = computed(() => {
  const configured = settingsStore.settings.ai.contextTokenBudget
  return typeof configured === 'number' && Number.isFinite(configured) && configured > 0
    ? Math.max(16000, Math.min(2000000, Math.floor(configured)))
    : DEFAULT_CONTEXT_TOKEN_BUDGET
})

const currentContextOccupancy = computed(() =>
  computeContextOccupancy(currentSessionObj.value, currentContextBudget.value),
)

const showUsageBar = computed(() =>
  !!currentSessionUsage.value || currentContextOccupancy.value.usedTokens > 0,
)

function buildUsageTooltip(u: AISession['usageSummary']): string {
  if (!u) return ''
  const parts = [
    t('ai.usageTooltip', {
      input: u.inputTokens.toLocaleString(),
      output: u.outputTokens.toLocaleString(),
      requests: String(u.requestCount),
    }),
  ]
  const rate = computeCacheHitRate(u)
  if (rate !== null) {
    parts.push(t('ai.usageCacheTooltip', {
      rate: `${Math.round(rate * 100)}%`,
      read: (u.cacheReadTokens || 0).toLocaleString(),
    }))
  }
  if (u.cacheWriteTokens) {
    parts.push(t('ai.usageCacheWriteTooltip', { write: u.cacheWriteTokens.toLocaleString() }))
  }
  if (u.reasoningTokens) {
    parts.push(t('ai.usageReasoningTooltip', { reasoning: u.reasoningTokens.toLocaleString() }))
  }
  if (u.estimatedCount && u.estimatedCount > 0) {
    parts.push(t('ai.usageEstimated'))
  }
  return parts.join('\n')
}

const currentUsageTooltip = computed(() => buildUsageTooltip(currentSessionUsage.value))

const currentContextTooltip = computed(() => {
  const occ = currentContextOccupancy.value
  const pct = `${Math.round(occ.ratio * 100)}%`
  const usedStr = `${occ.estimated ? '~' : ''}${occ.usedTokens.toLocaleString()}`
  const lines = [
    t('ai.contextUsageTooltip', {
      used: usedStr,
      budget: occ.budgetTokens.toLocaleString(),
      percent: pct,
    }),
  ]
  if (occ.estimated) {
    lines.push(t('ai.usageEstimated'))
  }
  if (occ.level !== 'normal') {
    lines.push(t('ai.contextUsageCompactHint'))
  }
  return lines.join('\n')
})

function sessionUsageBadge(s: AISession): string {
  const u = s.usageSummary
  if (!u || u.totalTokens <= 0) return ''
  const allEst = u.requestCount > 0 && (u.estimatedCount || 0) >= u.requestCount
  const total = `${allEst ? '~' : ''}${formatTokenCount(u.totalTokens)}`
  const rate = computeCacheHitRate(u)
  if (rate !== null && (u.cacheReadTokens || 0) > 0) {
    return `${total} · ${Math.round(rate * 100)}%`
  }
  return total
}

function sessionUsageTooltip(s: AISession): string {
  return buildUsageTooltip(s.usageSummary)
}

// Click the header session name for an inline rename (no dialog): the label
// swaps for an input, Enter/blur commits, Escape cancels. No-op before a
// session exists.
const editingSessionName = ref(false)
const sessionNameDraft = ref('')
const sessionNameInputRef = ref<HTMLInputElement | null>(null)

function onSessionNameClick() {
  if (!aiStore.currentSessionId) return
  sessionNameDraft.value = aiStore.sessions.find(s => s.id === aiStore.currentSessionId)?.name || ''
  editingSessionName.value = true
  nextTick(() => {
    const el = sessionNameInputRef.value
    if (el) { el.focus(); el.select() }
  })
}

function commitSessionName() {
  if (!editingSessionName.value) return
  editingSessionName.value = false
  const id = aiStore.currentSessionId
  const v = sessionNameDraft.value.trim()
  if (id && v && v !== aiStore.sessions.find(s => s.id === id)?.name) aiStore.renameSession(id, v)
}

function cancelSessionNameEdit() {
  editingSessionName.value = false
}
const sidebarEl = ref<HTMLDivElement>()
const aiMenuVisible = ref(false)
const aiMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// ── Trigger menus (Menu.vue teleported .conn-context-menu) ──
const sessionMenuVisible = ref(false)
const addTagMenuVisible = ref(false)
const modelMenuVisible = ref(false)
const modeMenuVisible = ref(false)
const addMenuVisible = ref(false)

const sessionMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const addTagMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const modelMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const modeMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const addMenuRef = ref<InstanceType<typeof Menu> | null>(null)

// "+" menu items: close the menu first, then dispatch to the same handlers
// the removed standalone buttons used (they re-focus the editor themselves).
function runAddAction(action: () => void) {
  addMenuVisible.value = false
  action()
}

function onSessionSelect(id: string) { closeMenus(); onSessionCommand(id) }
function onAddPanelTagSelect(id: string) { closeMenus(); onAddPanelTag(id) }
function onModelSelect(id: string) { closeMenus(); onModelChange(id) }
function onModeSelect(mode: string) { closeMenus(); onModeChange(mode) }

// ── Session rename (pencil button in the history dropdown) ──
// The menu stays open across rename/delete so the actions can be repeated
// without reopening. The dialog floats above the menu, so pause the global
// outside-click/Escape dismissal while it is up (the click that opened this
// handler is still propagating to onDocClick, hence the synchronous pause).
async function onSessionRename(id: string) {
  const s = aiStore.sessions.find(x => x.id === id)
  if (!s) return
  const resume = sessionMenuRef.value?.pauseDocClose()
  try {
    const name = await ElMessageBox.prompt('', t('ai.renameSession'), {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
      inputValue: s.name,
    })
    const v = (name.value || '').trim()
    if (v) aiStore.renameSession(id, v)
  } catch { /* cancelled */ }
  finally { resume?.() }
}

// ── Markdown export of the current session (message context menu) ──
async function onMsgCtxExport() {
  msgCtxMenuVisible.value = false
  const id = aiStore.currentSessionId
  const s = aiStore.sessions.find(x => x.id === id)
  if (!s) return
  try {
    const md = aiStore.exportSessionMarkdown(id)
    const safe = s.name.replace(/[\\/:*?"<>|]/g, '_').slice(0, 60)
    const bytes = new TextEncoder().encode(md)
    let bin = ''
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
    const b64 = btoa(bin)
    // Android: save through the system "save to" picker instead of the
    // (unsupported) native save dialog.
    const androidOutcome = await tryAndroidSave(`${safe}.md`, 'text/markdown', b64)
    if (androidOutcome !== 'fallback') {
      if (androidOutcome === 'saved') ElMessage.success(t('ai.exportDone', { name: s.name }))
      return
    }
    // Web-server mode: no native save dialog — hand the payload to the
    // browser's download manager instead.
    if (await saveBase64InWebServerMode(`${safe}.md`, 'text/markdown', b64)) return
    const path = await SaveFileDialogFiltered(t('ai.exportMd'), `${safe}.md`, 'Markdown File', '*.md')
    if (!path) return
    await WriteFileBase64(path, b64)
    ElMessage.success(t('ai.exportDone', { name: s.name }))
  } catch (e: any) {
    ElMessage.error(e?.message || String(e))
  }
}

// Save the whole current session (markdown, same rendering as the export)
// into a new note titled after the session.
async function onMsgCtxSaveSessionToNote() {
  msgCtxMenuVisible.value = false
  const id = aiStore.currentSessionId
  const s = aiStore.sessions.find(x => x.id === id)
  if (!s) return
  const md = aiStore.exportSessionMarkdown(id)
  if (!md) return
  await saveTextToNote(md, s.name)
}

// ── Message context menu ──
const msgCtxMenuRef = ref<InstanceType<typeof Menu> | null>(null)
const msgCtxMenuVisible = ref(false)
const msgCtxId = ref('')
const msgCtxHasSelection = ref(false)
const aiSelectionText = ref('')

function captureAISelection() {
  aiSelectionText.value = window.getSelection()?.toString() || ''
}

function onMessageContextMenu(e: MouseEvent, id: string) {
  e.preventDefault()
  captureAISelection()
  msgCtxId.value = id
  msgCtxHasSelection.value = !!(window.getSelection()?.toString())
  msgCtxMenuRef.value?.openAt(e.clientX, e.clientY, id)
}

function onMsgCtxDelete(id: string) {
  msgCtxMenuVisible.value = false
  aiStore.deleteMessage(id)
}

function onMsgCtxTruncate(id: string) {
  msgCtxMenuVisible.value = false
  aiStore.truncateFrom(id)
}
const isAtBottom = ref(true)
let editableObserver: MutationObserver | null = null
let messagesObserver: MutationObserver | null = null

const modeLabel = computed(() => {
  switch (aiStore.mode) {
    case 'bypass': return t('ai.bypass')
    case 'confirm_dangerous': return t('ai.confirmDangerous')
    case 'confirm_write': return t('ai.confirmWrite')
    case 'confirm_all': return t('ai.confirmAll')
    default: return t('ai.confirmDangerous')
  }
})

const modelMenuItems = computed(() => {
  const activeId = settingsStore.activeModelId
  const activeName = settingsStore.activeModelName
  return settingsStore.settings.ai.models.filter(m => m.enabled !== false).flatMap(m => {
    const names = effectiveModelNames(m)
    const icon = aiBrandIcon(m.icon) || Bot
    if (names.length <= 1) {
      return [{
        key: m.id,
        label: m.name,
        icon,
        active: m.id === activeId,
      }]
    }
    return names.map(name => ({
      key: `${m.id}\u0000${name}`,
      label: `${m.name} - ${name}`,
      icon,
      active: m.id === activeId && (activeName ? activeName === name : name === names[0]),
    }))
  })
})

const currentModelName = computed(() => {
  const m = settingsStore.activeModel
  if (!m) return 'Model'
  const names = effectiveModelNames(m)
  return names.length > 1 ? `${m.name} - ${m.model}` : m.name
})

const reasoningPreference = computed(() => {
  const model = settingsStore.activeModel
  return normalizeReasoning(model ? useLocalStateStore().state.ai?.modelPreferences?.[model.id] : undefined)
})
function reasoningLabel(value: string) { return t(`ai.reasoning.${value}`) }
const reasoningIndex = computed(() => {
  const idx = REASONING_EFFORTS.indexOf(reasoningPreference.value.reasoningEffort)
  return idx < 0 ? 0 : idx
})
const reasoningPercent = computed(() => (reasoningIndex.value / (REASONING_EFFORTS.length - 1)) * 100)
const reasoningDisabled = computed(() => !settingsStore.activeModel || !!aiStore.pendingCommand || !!aiStore.pendingQuestion)
async function applyReasoning(effort: AIReasoningEffort) {
  const model = settingsStore.activeModel
  if (!model || reasoningDisabled.value) return
  if (reasoningPreference.value.reasoningEffort === effort) return
  try {
    await useLocalStateStore().setAIReasoning(model.id, normalizeReasoning({ ...reasoningPreference.value, reasoningEffort: effort }))
  } catch {
    ElMessage.error(t('ai.reasoningSaveFailed'))
  }
}
function onReasoningSlide(e: Event) {
  const idx = Number((e.target as HTMLInputElement).value)
  const effort = REASONING_EFFORTS[idx] as AIReasoningEffort | undefined
  if (effort) void applyReasoning(effort)
}

const busy = computed(() => aiStore.isRunning || !!aiStore.pendingCommand || !!aiStore.pendingQuestion)

// Panel tags
const lockedPanels = computed(() => aiStore
  .getBoundPanelIds(aiStore.currentSessionId)
  .filter(id => !!panelStore.getPanel(id)))

function sessionIcon(s: AISession) {
  const status = aiStore.sessionStatus(s.id)
  if (status === 'running') return LoaderCircle
  if (aiStore.isSessionCompletedUnread(s.id)) return MessageSquareCheck
  if (status === 'active') return MessageSquareText
  return MessageSquare
}

function isPanelOccupiedByOther(panelId: string): boolean {
  const getOwner = (tabStore as any).getAIPanelOwner
  const owner = typeof getOwner === 'function' ? getOwner.call(tabStore, panelId) : null
  return !!owner && owner !== aiStore.currentSessionId
}

function conflictText(conflicts: Array<{ panelId: string; ownerSessionId: string }>): string {
  const labels = [...new Set(conflicts.map(c => getPanelDisplayName(c.panelId)))]
  return t('ai.terminalOccupied', { panel: labels.join(', ') })
}

function showRunResult(result: RunAgentResult | void): boolean {
  if (!result?.blocked?.length) return false
  aiStore.setLockNotice(conflictText(result.blocked))
  scrollToBottom()
  return true
}

const currentIsTerminal = computed(() => {
  const tab = tabStore.activeTab
  if (tab?.type === 'terminal') return true
  if (tab?.type === 'workspace') {
    const pid = (tab as any).activePanelId
    return !!(pid && panelStore.getPanel(pid))
  }
  return false
})

const currentTerminalLabel = computed(() => {
  const tab = tabStore.activeTab
  if (!tab) return t('ai.currentTerminal')
  let panelId: string | undefined
  if (tab.type === 'terminal') {
    panelId = (tab as any).panelId
  } else if (tab.type === 'workspace') {
    panelId = (tab as any).activePanelId
  }
  if (!panelId) return t('ai.currentTerminal')
  const panel = panelStore.getPanel(panelId)
  return panel ? `${t('ai.currentTerminal')}: ${panel.title}` : t('ai.currentTerminal')
})

const availableTerminalPanels = computed(() => {
  const result: Array<{ id: string; title: string; type: string; shellPath?: string; config?: any }> = []
  const seen = new Set<string>()
  function addPanel(id: string) {
    const p = panelStore.getPanel(id)
    if (!p || seen.has(p.id) || !['ssh', 'local', 'wsl', 'winrm'].includes(p.type)) return
    seen.add(p.id)
    result.push({ id: p.id, title: p.title, type: p.type, shellPath: p.config?.shellPath, config: p.config })
  }
  for (const tab of tabStore.tabs) {
    if (tab.type === 'terminal' && tab.panelId) addPanel(tab.panelId)
    if (tab.type === 'workspace') tab.panelIds?.forEach(addPanel)
  }
  return result
})

function getPanelDisplayName(panelId: string): string {
  const p = panelStore.getPanel(panelId)
  if (!p) return panelId
  const dup = availableTerminalPanels.value.filter(ap => ap.title === p.title)
  return dup.length > 1 ? `${p.title} (id: ${p.id})` : p.title
}

function getPanelShellHint(panelId: string): string {
  const p = panelStore.getPanel(panelId)
  if (!p) return ''
  if (p.type === 'winrm') return winRMShellLabel(p)
  const shellPath = p.config?.shellPath
  if (shellPath) {
    const lower = shellPath.toLowerCase()
    if (lower.includes('bash') || lower.includes('sh')) return 'Bash'
    if (lower.includes('powershell') || lower.includes('pwsh')) return 'PowerShell'
    if (lower.includes('cmd')) return 'CMD'
    if (lower.includes('zsh')) return 'Zsh'
    return shellPath.split(/[\\/]/).pop() || 'Shell'
  }
  if (p.type === 'ssh') return 'SSH'
  return ''
}

function onRemovePanelTag(panelId: string) {
  if (busy.value) return
  aiStore.removeBoundPanel(panelId)
  aiStore.clearLockNotice()
}

function onAddPanelTag(panelId: string) {
  if (busy.value) return
  if (lockedPanels.value.includes(panelId)) {
    aiStore.removeBoundPanel(panelId)
    aiStore.clearLockNotice()
    return
  }
  if (isPanelOccupiedByOther(panelId)) {
    aiStore.setLockNotice(t('ai.terminalOccupied', { panel: getPanelDisplayName(panelId) }))
    scrollToBottom()
    return
  }
  aiStore.addBoundPanel(panelId)
  aiStore.clearLockNotice()
}

// # reference state
const hashQuery = ref('')
const hashDropdownVisible = ref(false)
const hashHighlightIndex = ref(0)

const skillQuery = ref('')
const skillDropdownVisible = ref(false)
const skillHighlightIndex = ref(0)

const hashMatchingPanels = computed(() => {
  const src = hashDropdownVisible.value && !hashQuery.value
    ? availableTerminalPanels.value
    : availableTerminalPanels.value
  let list = hashQuery.value
    ? src.filter(p => p.title.toLowerCase().includes(hashQuery.value.toLowerCase()))
    : [...src]
  // Sort: associated panels first
  list = [...list].sort((a, b) => {
    const aLocked = lockedPanels.value.includes(a.id) ? 0 : 1
    const bLocked = lockedPanels.value.includes(b.id) ? 0 : 1
    return aLocked - bLocked
  })
  return list
})

// `/` 补全的查询串可能带参数（如 `review 修复 bug`）：首段是名字用于匹配。
const skillNameToken = computed(() => skillQuery.value.trimStart().split(/\s+/)[0] || '')

type SlashItem = { kind: 'skill' | 'command' | 'builtin'; name: string; description: string; argumentHint?: string }

const skillMatchingItems = computed<SlashItem[]>(() => {
  const q = skillNameToken.value.toLowerCase()
  const commands: SlashItem[] = commandStore.enabledCommands.map(c => ({ kind: 'command', name: c.name, description: c.description, argumentHint: c.argumentHint }))
  const skills: SlashItem[] = skillStore.enabledSkills.map(s => ({ kind: 'skill', name: s.name, description: s.description }))
  let list: SlashItem[] = [{ kind: 'builtin', name: 'compact', description: t('ai.compactDescription') },
    ...commands.filter(c => c.name !== 'compact'), ...skills.filter(s => s.name !== 'compact')]
  if (q) list = list.filter(i => i.name.toLowerCase().includes(q) || i.description.toLowerCase().includes(q))
  return list.slice(0, 8)
})

function findLastSkillSlash(text: string): number {
  for (let i = text.length - 1; i >= 0; i--) {
    if (text[i] === '/') {
      if (i === 0 || /[\s,;:.(\{\[]/.test(text[i - 1])) {
        return i
      }
    }
  }
  return -1
}

function detectSlashQuery(): string | null {
  const sel = window.getSelection()
  const el = editableRef.value
  if (!sel || !sel.rangeCount || !el) return null
  const node = sel.anchorNode
  if (!node || !el.contains(node)) return null
  if (node.nodeType === Node.TEXT_NODE) {
    const text = node.textContent?.slice(0, sel.anchorOffset) || ''
    const idx = findLastSkillSlash(text)
    if (idx >= 0) {
      return text.slice(idx + 1)
    }
  }
  return null
}

function refreshSkillDropdown() {
  const query = detectSlashQuery()
  if (query !== null) {
    skillDropdownVisible.value = true
    skillQuery.value = query
    skillHighlightIndex.value = 0
  } else {
    skillDropdownVisible.value = false
    skillQuery.value = ''
  }
}

function onSelectSkill(name: string) {
  const el = editableRef.value
  // 删除输入框里正在输入的 /query 片段（无论从补全还是按钮触发），只留 chip
  if (el) {
    const sel = window.getSelection()
    let removed = false
    if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
      const node = sel.anchorNode
      if (node && node.nodeType === Node.TEXT_NODE) {
        const tn = node as Text
        const caretPos = sel.anchorOffset
        const c = tn.textContent || ''
        const hi = c.slice(0, caretPos).lastIndexOf('/')
        if (hi >= 0) {
          const delRange = document.createRange()
          delRange.setStart(tn, hi)
          delRange.setEnd(tn, caretPos)
          delRange.deleteContents()
          sel.removeAllRanges()
          sel.addRange(delRange)
          removed = true
        }
      }
    }
    // 兜底：若光标不在输入框（如按钮触发），按文本删掉末尾的 /query
    if (!removed) {
      const text = getEditableText()
      const idx = findLastSkillSlash(text)
      if (idx >= 0) {
        el.textContent = text.slice(0, idx) + text.slice(idx).replace(/^\/\S*/, '')
      }
    }
  }
  // 移除已有的 skill tag（只允许一个），再在光标处插入新的
  if (el) {
    el.querySelectorAll('.skill-tag').forEach(n => n.remove())
    const tagSpan = createSkillTagSpan(name)
    const sel = window.getSelection()
    if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
      const range = sel.getRangeAt(0)
      range.collapse(false)
      range.insertNode(tagSpan)
      const trailing = document.createTextNode(' ')
      tagSpan.after(trailing)
      range.setStart(trailing, 1)
      range.collapse(true)
      sel.removeAllRanges()
      sel.addRange(range)
    } else {
      // 光标不在输入框（按钮触发）：插到开头
      el.insertBefore(tagSpan, el.firstChild)
      el.insertBefore(document.createTextNode(' '), tagSpan.nextSibling)
    }
  }
  skillDropdownVisible.value = false
  skillQuery.value = ''
  syncInputText()
}

// 占位符替换：先 $1..$9 按空格分词逐个替换，再处理 $ARGUMENTS；无占位符时把参数追加到末尾。
function applyArguments(body: string, args: string): string {
  let out = body
  const words = args.trim() === '' ? [] : args.trim().split(/\s+/)
  for (let i = 1; i <= 9; i++) {
    out = out.split(`$${i}`).join(words[i - 1] ?? '')
  }
  if (out.includes('$ARGUMENTS')) {
    out = out.split('$ARGUMENTS').join(args)
  } else if (args.trim() !== '') {
    out = out.trimEnd() + '\n\n' + args
  }
  return out
}

function onSelectCommand(name: string) {
  const el = editableRef.value
  // 删除输入框里正在输入的 /query 片段（无论从补全还是按钮触发），只留 chip
  if (el) {
    const sel = window.getSelection()
    let removed = false
    if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
      const node = sel.anchorNode
      if (node && node.nodeType === Node.TEXT_NODE) {
        const tn = node as Text
        const caretPos = sel.anchorOffset
        const c = tn.textContent || ''
        const hi = c.slice(0, caretPos).lastIndexOf('/')
        if (hi >= 0) {
          const delRange = document.createRange()
          delRange.setStart(tn, hi)
          delRange.setEnd(tn, caretPos)
          delRange.deleteContents()
          sel.removeAllRanges()
          sel.addRange(delRange)
          removed = true
        }
      }
    }
    // 兜底：若光标不在输入框（如按钮触发），按文本删掉末尾的 /query
    if (!removed) {
      const text = getEditableText()
      const idx = findLastSkillSlash(text)
      if (idx >= 0) {
        el.textContent = text.slice(0, idx) + text.slice(idx).replace(/^\/\S*/, '')
      }
    }
  }
  // 移除已有的 command tag（只允许一个），再在光标处插入新的
  if (el) {
    el.querySelectorAll('.command-tag').forEach(n => n.remove())
    const tagSpan = createCommandTagSpan(name)
    const sel = window.getSelection()
    if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
      const range = sel.getRangeAt(0)
      range.collapse(false)
      range.insertNode(tagSpan)
      const trailing = document.createTextNode(' ')
      tagSpan.after(trailing)
      range.setStart(trailing, 1)
      range.collapse(true)
      sel.removeAllRanges()
      sel.addRange(range)
    } else {
      // 光标不在输入框（按钮触发）：插到开头
      el.insertBefore(tagSpan, el.firstChild)
      el.insertBefore(document.createTextNode(' '), tagSpan.nextSibling)
    }
  }
  skillDropdownVisible.value = false
  skillQuery.value = ''
  syncInputText()
}

// `/` 下拉选中：skill/command 都走插 tag（正文后台组装，不在输入框展开）。
function onSelectItem(item: SlashItem) {
  if (item.kind === 'skill') {
    onSelectSkill(item.name)
    return
  }
  onSelectCommand(item.name)
}

// Detect an active #query at the caret. Works on the DOM text node the caret
// sits in, so an adjacent hash-tag span never interferes with the check.
function detectHashQuery(): string | null {
  const sel = window.getSelection()
  const el = editableRef.value
  if (!sel || !sel.rangeCount || !el) return null
  const node = sel.anchorNode
  if (!node || node.nodeType !== Node.TEXT_NODE || !el.contains(node)) return null
  const caret = sel.anchorOffset
  const before = (node.textContent || '').slice(0, caret)
  // Find last # in this text node before the caret
  const hashIdx = before.lastIndexOf('#')
  if (hashIdx < 0) return null
  const query = before.slice(hashIdx + 1)
  // query must not contain whitespace
  if (/\s/.test(query)) return null
  // char before # (within this node) must be empty or a separator
  if (hashIdx > 0 && !/[\s,;:.(\{\[]/.test(before[hashIdx - 1])) return null
  return query
}

function refreshHashDropdown() {
  const query = detectHashQuery()
  if (query !== null) {
    hashDropdownVisible.value = true
    hashQuery.value = query
    hashHighlightIndex.value = 0
  } else {
    hashDropdownVisible.value = false
    hashQuery.value = ''
  }
}

function onSelectHashPanel(panelTitle: string) {
  const el = editableRef.value
  if (!el) return

  const text = getEditableText()
  const lastHashIdx = -1

  if (lastHashIdx >= 0) {
    // Text-triggered: replace #query with tag span
    const before = text.slice(0, lastHashIdx)
    const after = text.slice(lastHashIdx + 1)
    const spaceIdx = after.indexOf(' ')
    const rest = spaceIdx >= 0 ? after.slice(spaceIdx) : ' '

    const tagSpan = createHashTagSpan(panelTitle)

    // Rebuild content
    el.innerHTML = ''
    if (before) el.appendChild(document.createTextNode(before))
    el.appendChild(tagSpan)
    if (rest) el.appendChild(document.createTextNode(rest))
    // Place cursor after tag, delay to let DOM settle
    nextTick(() => {
      const sel2 = window.getSelection()
      if (sel2) {
        const range = document.createRange()
        range.setStartAfter(tagSpan)
        range.collapse(true)
        sel2.removeAllRanges()
        sel2.addRange(range)
      }
    })
  } else {
    // Button-triggered: append tag span at cursor position
    const sel = window.getSelection()
    // Remove the typed #query first (caret text node), then insert the tag
    if (sel && sel.rangeCount > 0 && sel.anchorNode && sel.anchorNode.nodeType === Node.TEXT_NODE && el.contains(sel.anchorNode)) {
      const tn = sel.anchorNode as Text
      const caretPos = sel.anchorOffset
      const c = tn.textContent || ''
      const hi = c.slice(0, caretPos).lastIndexOf('#')
      if (hi >= 0) {
        const delRange = document.createRange()
        delRange.setStart(tn, hi)
        delRange.setEnd(tn, caretPos)
        delRange.deleteContents()
        sel.removeAllRanges()
        sel.addRange(delRange)
      }
    }
    if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
      const range = sel.getRangeAt(0)
      range.collapse(false) // collapse to end

      const tagSpan = createHashTagSpan(panelTitle)

      range.insertNode(tagSpan)
      const trailingBtn = document.createTextNode(' ')
      tagSpan.after(trailingBtn)
      range.setStart(trailingBtn, 0)
      range.collapse(true)
      sel.removeAllRanges()
      sel.addRange(range)
    } else {
      // Fallback: append at end
      const tagSpan = createHashTagSpan(panelTitle)
      el.appendChild(tagSpan)
      el.appendChild(document.createTextNode(' '))
    }
  }

  syncInputText(); refreshHashDropdown()
  hashDropdownVisible.value = false
  hashQuery.value = ''
  hashHighlightIndex.value = 0

  // Auto-associate the referenced terminal when the session is idle
  const panel = availableTerminalPanels.value.find(p => p.title === panelTitle)
  if (panel && !busy.value && !lockedPanels.value.includes(panel.id)) {
    aiStore.addBoundPanel(panel.id)
  }
}

function onHashButtonClick() {
  const el = editableRef.value
  if (!el) return
  el.focus()

  const sel = window.getSelection()
  if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
    const range = sel.getRangeAt(0)
    range.deleteContents()
    const textNode = document.createTextNode('#')
    range.insertNode(textNode)
    range.setStart(textNode, 1)
    range.collapse(true)
    sel.removeAllRanges()
    sel.addRange(range)
  } else {
    const textNode = document.createTextNode('#')
    el.appendChild(textNode)
    const range = document.createRange()
    range.setStart(textNode, 1)
    range.collapse(true)
    sel.removeAllRanges()
    sel.addRange(range)
  }
  syncInputText(); refreshHashDropdown()
}

function onSlashButtonClick() {
  const el = editableRef.value
  if (!el) return
  el.focus()

  const sel = window.getSelection()
  if (sel && sel.rangeCount > 0 && el.contains(sel.anchorNode)) {
    const range = sel.getRangeAt(0)
    range.deleteContents()
    const textNode = document.createTextNode('/')
    range.insertNode(textNode)
    range.setStart(textNode, 1)
    range.collapse(true)
    sel.removeAllRanges()
    sel.addRange(range)
  } else {
    const textNode = document.createTextNode('/')
    el.appendChild(textNode)
    const range = document.createRange()
    range.setStart(textNode, 1)
    range.collapse(true)
    sel.removeAllRanges()
    sel.addRange(range)
  }
  syncInputText(); refreshSkillDropdown()
}

function onEscHashDropdown() {
  hashDropdownVisible.value = false
  hashQuery.value = ''
}

function onModeChange(mode: string) {
  aiStore.mode = mode as ExecutionMode
}

const emit = defineEmits<{
  'open-settings': []
}>()

function onModelChange(modelId: string) {
  if (modelId === '__add_model__') {
    emit('open-settings')
    nextTick(() => {
      settingsStore.openCategory = 'ai'
    })
    return
  }
  const sep = modelId.indexOf('\u0000')
  if (sep >= 0) {
    settingsStore.setActiveModelVariant(modelId.slice(0, sep), modelId.slice(sep + 1))?.catch(() => ElMessage.error(t('ai.reasoningSaveFailed')))
  } else {
    settingsStore.setActiveModel(modelId)?.catch(() => ElMessage.error(t('ai.reasoningSaveFailed')))
  }
}

function formatRelativeTime(timestamp: number): string {
  const diff = Date.now() - timestamp
  const seconds = Math.floor(diff / 1000)
  if (seconds < 60) return t('ai.justNow')
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return t('ai.minutesAgo', { n: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('ai.hoursAgo', { n: hours })
  const days = Math.floor(hours / 24)
  if (days < 30) return t('ai.daysAgo', { n: days })
  const months = Math.floor(days / 30)
  if (months < 12) return t('ai.monthsAgo', { n: months })
  const years = Math.floor(months / 12)
  return t('ai.yearsAgo', { n: years })
}

function scrollToBottom() {
  nextTick(() => {
    if (messagesRef.value) {
      messagesRef.value.scrollTop = messagesRef.value.scrollHeight
      isAtBottom.value = true
    }
  })
}

function onMessagesScroll() {
  if (!messagesRef.value) return
  const el = messagesRef.value
  isAtBottom.value = el.scrollTop + el.clientHeight >= el.scrollHeight - 30
}

function autoScrollToBottom() {
  if (isAtBottom.value && messagesRef.value) {
    messagesRef.value.scrollTop = messagesRef.value.scrollHeight
  }
}

function closeMenus() {
  aiMenuVisible.value = false
  sessionMenuVisible.value = false
  msgCtxMenuVisible.value = false
  addTagMenuVisible.value = false
  modelMenuVisible.value = false
  modeMenuVisible.value = false
  addMenuVisible.value = false
}

function onAIContextMenu(e: MouseEvent) {
  e.preventDefault()
  captureAISelection()
  // Position at the pointer; Menu.openAt is viewport-clamped + single-open.
  aiMenuRef.value?.openAt(e.clientX, e.clientY)
}

function aiCopySelection() {
  if (aiSelectionText.value) void writeClipboard(aiSelectionText.value)
  aiMenuVisible.value = false
  msgCtxMenuVisible.value = false
}

function aiAskSelection() {
  if (aiSelectionText.value) {
    const el = editableRef.value
    if (el) el.textContent = aiSelectionText.value
    syncInputText(); refreshHashDropdown()
    if (!aiStore.visible) {
      useUiLayoutStore().showView('ai')
    }
  }
  aiMenuVisible.value = false
  msgCtxMenuVisible.value = false
}

function onNewSession() {
  aiStore.createSession()
}

function onSessionCommand(sessionId: string) {
  aiStore.switchSession(sessionId)
}

watch(() => aiStore.currentSessionId, () => {
  if (inputHistoryIndex >= 0) clearInput()
  resetInputHistory()
  isAtBottom.value = true
  scrollToBottom()
})

watch(() => aiStore.visible, (visible) => {
  if (visible) {
    nextTick(() => editableRef.value?.focus())
  }
})

// Send-button tooltip mirrors the active shortcut (settings.ai.sendKey).
const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent)
const sendTooltip = computed(() =>
  `${t('ai.send')} (${settingsStore.settings.ai.sendKey === 'ctrl-enter' ? (isMac ? '⌘+Enter' : 'Ctrl+Enter') : 'Enter'})`)

function onKeydown(e: KeyboardEvent) {
  // IME candidate navigation/confirmation must precede menus and history too.
  if (e.isComposing || e.keyCode === 229) return

  // Hash dropdown navigation
  if (hashDropdownVisible.value) {
    if (e.key === 'Escape') {
      e.preventDefault()
      onEscHashDropdown()
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      hashHighlightIndex.value = Math.min(hashHighlightIndex.value + 1, hashMatchingPanels.value.length - 1)
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      hashHighlightIndex.value = Math.max(hashHighlightIndex.value - 1, 0)
      return
    }
    if (e.key === 'Enter') {
      e.preventDefault()
      if (hashMatchingPanels.value.length > 0) {
        onSelectHashPanel(hashMatchingPanels.value[hashHighlightIndex.value].title)
      }
      return
    }
  }

  // Skill dropdown navigation
  if (skillDropdownVisible.value) {
    if (e.key === 'Escape') {
      e.preventDefault()
      skillDropdownVisible.value = false
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      skillHighlightIndex.value = Math.min(skillHighlightIndex.value + 1, skillMatchingItems.value.length - 1)
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      skillHighlightIndex.value = Math.max(skillHighlightIndex.value - 1, 0)
      return
    }
    if (e.key === 'Enter') {
      e.preventDefault()
      if (skillMatchingItems.value.length > 0) {
        onSelectItem(skillMatchingItems.value[skillHighlightIndex.value])
      }
      return
    }
  }

  // Cmd/Ctrl+V is deliberately NOT preventDefault-ed: letting the browser run
  // its default action is the only way to receive a paste event carrying image
  // data, and onPaste() handles both the image and the text case. Mobile keeps
  // the old Wails-clipboard path (no clipboard events on touch keyboards).
  if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && (e.key === 'v' || e.key === 'V')) {
    if (isMobile) {
      e.preventDefault()
      Clipboard.Text().then(text => { if (text) insertTextAtCursor(text) }).catch(() => {})
    }
    return
  }

  if ((e.key === 'ArrowUp' || e.key === 'ArrowDown') && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
    const el = editableRef.value
    if (el && (inputHistoryIndex >= 0 || (!getEditableText().trim() && !extractSkillFromInput() && !extractCommandFromInput()))) {
      const history = inputHistory.value
      if (!history.length || (e.key === 'ArrowDown' && inputHistoryIndex < 0)) return
      e.preventDefault()
      inputHistoryIndex = e.key === 'ArrowUp' ? Math.min(inputHistoryIndex + 1, history.length - 1) : inputHistoryIndex - 1
      recalledInput = inputHistoryIndex < 0 ? '' : history[inputHistoryIndex]
      el.textContent = recalledInput
      syncInputText()
      hashDropdownVisible.value = false
      skillDropdownVisible.value = false
      const range = document.createRange()
      range.selectNodeContents(el)
      range.collapse(false)
      const selection = window.getSelection()
      selection?.removeAllRanges()
      selection?.addRange(range)
      return
    }
  }

  if (settingsStore.settings.ai.sendKey === 'ctrl-enter') {
    // Ctrl/Cmd+Enter sends; Enter falls through to the editor's newline.
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      onSend()
    }
    return
  }

  // Normal Enter to send
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    onSend()
  }
}

/**
 * Paste handler. Order matters:
 *   1. an image in the clipboard event becomes an attachment;
 *   2. text from the event is inserted (plain-text paste, unchanged);
 *   3. an event with nothing usable (some webviews hand over an empty
 *      clipboardData) falls back to the async Clipboard API for an image and
 *      then to the Wails clipboard for text — the pre-existing behaviour.
 */
function onPaste(e: ClipboardEvent) {
  if (!isMobile) {
    const image = clipboardImageFromEvent(e)
    if (image) {
      e.preventDefault()
      attachClipboardImage(image)
      return
    }
  }

  const text = e.clipboardData?.getData('text/plain')
  if (text) {
    e.preventDefault()
    insertTextAtCursor(text)
    return
  }

  e.preventDefault()
  if (isMobile) {
    Clipboard.Text().then(t => { if (t) insertTextAtCursor(t) }).catch(() => {})
    return
  }
  pasteFromClipboard()
}

function insertTextAtCursor(text: string) {
  const el = editableRef.value
  if (!el) return
  el.focus()
  const sel = window.getSelection()
  if (sel && sel.rangeCount > 0) {
    const range = sel.getRangeAt(0)
    range.deleteContents()
    range.insertNode(document.createTextNode(text))
    range.collapse(false)
    sel.removeAllRanges()
    sel.addRange(range)
  } else {
    el.textContent += text
  }
  syncInputText()
  refreshHashDropdown()
}

function clearInput() {
  resetInputHistory()
  const el = editableRef.value
  if (el) el.innerHTML = ''
  syncInputText(); refreshHashDropdown()
}

async function onSend() {
  const text = getEditableText().trim()
  // Attachments ride along with whatever text / skill / command is sent.
  const pending = attachments.value

  // F6: command tag —— 取 tag 后参数,后台组装正文作为 user 消息
  const cmd = extractCommandFromInput()
  // F5: 显式调用 skill —— 输入框里挂了 skill tag 则注入其 L2 正文
  const skillName = extractSkillFromInput()
  if (text === '/compact' || cmd?.name === 'compact') {
    if (busy.value || pending.length || skillName || (cmd && cmd.args.trim())) {
      ElMessage.info(t('ai.compactUnavailable'))
      return
    }
    const originalInput = editableRef.value?.innerHTML
    try {
      const outcome = await compactConversation()
      if (outcome === 'busy') { ElMessage.info(t('ai.compactUnavailable')); return }
      if (outcome === 'noop') ElMessage.info(t('ai.compactNoop'))
      if ((outcome === 'compacted' || outcome === 'noop') && editableRef.value?.innerHTML === originalInput) clearInput()
    } catch (error) {
      if (!aiStore.stopRequested) ElMessage.error(error instanceof Error ? error.message : String(error))
    }
    return
  }
  if (!text && !skillName && !cmd && pending.length === 0) return
  let skillBody = ''
  if (skillName) {
    try {
      skillBody = await skillStore.getBody(skillName)
    } catch (e) {
      console.error('Failed to get skill body:', e)
    }
  }

  let final = text
  if (cmd) {
    let body = ''
    try {
      body = await commandStore.getBody(cmd.name)
    } catch (e) {
      console.error('Failed to get command body:', e)
    }
    final = body ? applyArguments(body, cmd.args) : cmd.args
  }

  // 正文拉取失败时不要静默跑空 user turn，直接提示并终止
  if (cmd && !final.trim()) {
    ElMessage.error(t('ai.commandLoadFailed', { name: cmd.name }))
    return
  }
  if (!cmd && skillName && !text && !skillBody) {
    ElMessage.error(t('ai.skillLoadFailed', { name: skillName }))
    return
  }

  if (busy.value) {
    if (cmd) aiStore.addCommandCard(cmd.name, cmd.args)
    if (skillName) aiStore.addSkillCard(skillName, 'explicit')
    aiStore.enqueueMessage(cmd ? '' : final, skillName || undefined, skillBody || undefined, cmd ? final : undefined, pending)
    clearInput()
    clearAttachments()
    scrollToBottom()
    return
  }
  // Surface a lock conflict before touching the draft or appending cards.
  const conflicts = checkRunLocks()
  if (conflicts.length) {
    aiStore.setLockNotice(conflictText(conflicts))
    scrollToBottom()
    return
  }
  aiStore.clearLockNotice()
  clearInput()
  clearAttachments()
  scrollToBottom()
  if (cmd) aiStore.addCommandCard(cmd.name, cmd.args)
  const result = await runAgent(cmd ? '' : final, skillName || undefined, skillBody, cmd ? final : undefined, pending)
  showRunResult(result)
  scrollToBottom()
}

async function onRetryFailed() {
  const failed = aiStore.failedRequest
  if (!failed || busy.value) return
  if (failed.partialOutput) {
    try {
      await ElMessageBox.confirm(t('ai.retryPartialWarning'), t('ai.retryRequest'), { type: 'warning' })
    } catch { return }
  }
  if (aiStore.failedRequest !== failed || busy.value) return
  await failed.retry()
  scrollToBottom()
}

function onStop() {
  if (aiStore.pendingCommand) {
    const cmd = aiStore.pendingCommand
    aiStore.clearPendingCommand()
    aiStore.addMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User cancelled this command.',
      tool_call_id: cmd.toolId
    })
    aiStore.stop()
    return
  }
  if (aiStore.pendingQuestion) {
    const q = aiStore.pendingQuestion
    aiStore.clearPendingQuestion()
    aiStore.addMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User cancelled this question.',
      tool_call_id: q.toolId
    })
    aiStore.stop()
    return
  }
  if (aiStore.activeRequestId) CancelAIRequest(aiStore.activeRequestId).catch(() => { /* ignore */ })
  if (aiStore.compactionRequestId) CancelAICompaction(aiStore.compactionRequestId).catch(() => { /* ignore */ })
  aiStore.stop()
}

async function onApprove(messageId: string) {
  const result = await approveTool(messageId)
  showRunResult(result)
  scrollToBottom()
}

function onReject(messageId: string) {
  rejectTool(messageId)
  scrollToBottom()
}

function onAnswer(selectedLabels: string[], customText?: string) {
  answerQuestion(selectedLabels, customText)
  scrollToBottom()
}

function onDismiss() {
  dismissQuestion()
  scrollToBottom()
}

async function onContinue() {
  showRunResult(await continueAgent())
  scrollToBottom()
}

function onAskAI(e: Event) {
  const text = (e as CustomEvent).detail as string
  if (text) {
    const el = editableRef.value
    if (el) el.textContent = text
    syncInputText(); refreshHashDropdown()
    if (!aiStore.visible) {
      useUiLayoutStore().showView('ai')
    }
  }
}

onMounted(() => {
  window.addEventListener('ai:ask', onAskAI)
  ;(window as any).__aiSidebarPasteFromClipboard = aiSidebarPasteFromClipboard
  skillStore.load()
  commandStore.load()
  nativeDrop.bind()

  if (messagesRef.value) {
    messagesRef.value.addEventListener('scroll', onMessagesScroll)
    messagesObserver = new MutationObserver(() => {
      if (isAtBottom.value) {
        autoScrollToBottom()
      }
    })
    messagesObserver.observe(messagesRef.value, { childList: true, subtree: true })
  }
  scrollToBottom()
})

onUnmounted(() => {
  window.removeEventListener('ai:ask', onAskAI)
  delete (window as any).__aiSidebarPasteFromClipboard
  nativeDrop.unbind()

  if (messagesRef.value) {
    messagesRef.value.removeEventListener('scroll', onMessagesScroll)
  }
  editableObserver?.disconnect()
  messagesObserver?.disconnect()
})

defineExpose({ focusInput })
</script>

<style scoped>
/* The AI view is always docked: fill the dock body; the dock owns width,
   border and frame. Keep the elevated background for contrast. */
.ai-sidebar {
  width: 100%;
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  position: relative;
}
.ai-sidebar.collapsed {
  /* Out of the flex flow entirely (like BottomPanel's v-show): the outer
     0.125rem frame margin stays, and no flex gaps leak around the stub */
  display: none;
}
.ai-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.375rem 0.375rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  font-weight: 600;
  color: var(--text-primary);
}
.ai-usage-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.1875rem 0.5rem 0.3125rem;
  font-size: 0.6875rem;
  font-family: var(--font-mono);
  color: var(--text-muted);
  border-bottom: 1px solid var(--border-subtle);
  user-select: none;
}
.usage-metrics {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  min-width: 0;
  overflow: hidden;
}
.usage-chip {
  white-space: nowrap;
  color: var(--text-secondary);
}
.usage-chip.estimated {
  color: var(--text-muted);
}
.usage-cache.good {
  color: var(--success, #22c55e);
}
.usage-cache.low {
  color: var(--warning, #f59e0b);
}
.usage-context {
  display: inline-flex;
  align-items: center;
  gap: 0.3125rem;
  flex-shrink: 0;
  color: var(--text-secondary);
}
.usage-context.warning {
  color: var(--warning, #f59e0b);
}
.usage-context.danger {
  color: var(--danger, #ef4444);
}
.usage-ctx-label {
  white-space: nowrap;
}
.usage-ctx-meter {
  display: inline-block;
  width: 2rem;
  height: 0.25rem;
  border-radius: 999px;
  background: var(--border-subtle);
  overflow: hidden;
}
.usage-ctx-fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
  transition: width 0.2s ease;
}
.usage-context.warning .usage-ctx-fill {
  background: var(--warning, #f59e0b);
}
.usage-context.danger .usage-ctx-fill {
  background: var(--danger, #ef4444);
}
.ai-session-name {
  /* Long session names clip instead of pushing the action buttons out.
     Extra left inset matches the dock title bars (0.625rem from the edge). */
  flex: 1;
  min-width: 0;
  margin-left: 0.25rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  opacity: 0.85;
}
.ai-session-name.clickable {
  cursor: text;
}
.ai-session-name.clickable:hover {
  color: var(--accent);
}
.ai-session-name-input {
  /* Inline rename: styled as the label it replaces, with an accent outline */
  flex: 1;
  min-width: 0;
  margin-left: 0.25rem;
  padding: 0 0.25rem;
  font: inherit;
  color: inherit;
  background: transparent;
  border: 1px solid var(--accent);
  border-radius: var(--radius-sm);
  outline: none;
}
.ai-actions {
  display: flex;
  gap: 0.125rem;
  flex-shrink: 0;
}
.ai-action-btn {
  position: relative;
  font-size: 0.875rem;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 1.625rem;
  height: 1.625rem;
  padding: 0;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  transition: all 0.12s ease;
}
.ai-action-dot {
  position: absolute;
  top: 0.125rem;
  right: 0.125rem;
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 1px var(--bg-surface);
}
.ai-action-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.ai-session-bar {
  padding: 0.375rem 0.375rem;
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.session-trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 1.75rem;
  padding: 0 0.625rem;
  box-sizing: border-box;
  background: var(--bg-surface);
  border-radius: var(--radius-sm);
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-primary);
  box-shadow: inset 0 0 0 1px var(--border-subtle);
  transition: all 0.12s ease;
}
.session-trigger:hover {
  background: var(--bg-hover);
  box-shadow: inset 0 0 0 1px var(--border-hover);
}
.session-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.session-item-name {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.session-usage {
  margin-left: 0.375rem;
  font-size: 0.625rem;
  font-family: var(--font-mono);
  color: var(--text-secondary);
  white-space: nowrap;
}
.session-time {
  margin-left: 0.5rem;
  font-size: 0.625rem;
  font-family: var(--font-mono);
  color: var(--text-muted);
  white-space: nowrap;
}
.session-delete {
  margin-left: 0.5rem;
  color: var(--text-muted);
}
.session-delete:hover {
  color: var(--text-primary);
}
.session-running :deep(.menu-leading-icon) {
  animation: ai-session-spin 0.9s linear infinite;
}
@keyframes ai-session-spin {
  to { transform: rotate(360deg); }
}
.panel-occupied {
  opacity: 0.55;
}
/* Row layout + hover reveal for the #trailing zone now live in MenuItem.vue
   (.menu-item.has-trailing / .menu-trailing). */
.ai-search-bar {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem;
  background: var(--bg-surface);
  border-bottom: 1px solid var(--border-subtle);
}
.ai-search-bar .search-input {
  flex: 1;
  background: var(--bg-base);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  padding: 0.25rem 0.5rem;
  color: var(--text-primary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  outline: none;
}
.ai-search-bar .search-input:focus {
  border-color: var(--accent);
}
.ai-search-bar .search-count {
  font-size: 0.6875rem;
  color: var(--text-muted);
  white-space: nowrap;
}
.ai-search-bar .search-btn {
  font-size: 0.875rem;
  display: flex;
  align-items: center;
  justify-content: center;
  background: none;
  border: none;
  color: var(--text-muted);
  padding: 0.125rem;
}
.ai-search-bar .search-btn:hover {
  color: var(--text-primary);
}
.ai-messages {
  flex: 1;
  overflow-y: auto;
  padding: 0.5rem 0;
  user-select: text;
  -webkit-user-select: text;
}
.ai-context-notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  padding: 0.5rem 0.75rem;
  color: var(--text-muted);
  font-size: 0.75rem;
  line-height: 1.5;
}
.ai-lock-notice {
  display: flex;
  align-items: flex-start;
  gap: 0.375rem;
  margin: 0.375rem 0.75rem;
  padding: 0.5rem 0.625rem;
  border: 1px solid var(--border-subtle);
  border-left: 2px solid var(--warning);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  color: var(--text-secondary);
  font-size: 0.75rem;
  line-height: 1.5;
}
.ai-lock-notice-icon {
  flex-shrink: 0;
  margin-top: 0.125rem;
  color: var(--warning);
}
.ai-lock-notice-text {
  flex: 1;
  min-width: 0;
  word-break: break-word;
}
.ai-lock-notice-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}
.ai-lock-notice-close:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
/* Text button for notices: .ai-action-btn is a fixed 26x26 icon button and
   squeezes label text into a one-character column. */
.ai-context-btn {
  font-size: 0.75rem;
  line-height: 1.4;
  padding: 0.0625rem 0.5rem;
  background: transparent;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  white-space: nowrap;
}
.ai-context-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.ai-context-record-failed {
  color: var(--el-color-warning);
}

.ai-thinking {
  display: flex;
  flex-direction: column;
  padding: 0.625rem 0.875rem;
}
.retry-error-line {
  /* The error that triggered the auto-retry, one compact line above the
     retry status; wraps for long SDK/network messages. */
  font-size: 0.6875rem;
  line-height: 1.4;
  color: var(--error);
  word-break: break-all;
  padding-bottom: 0.25rem;
}
.thinking-row {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  align-self: flex-start;
}
.thinking-row.clickable {
  cursor: pointer;
}
.thinking-row.clickable:hover .thinking-text {
  color: var(--text-secondary);
}
.thinking-text {
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
  font-style: italic;
  animation: status-pulse 1.2s ease-in-out infinite;
}
.thinking-chevron {
  color: var(--text-muted);
  flex-shrink: 0;
}
.thinking-panel {
  margin-top: 0.375rem;
  max-height: 12rem;
  overflow-y: auto;
  border-left: 2px solid var(--border-subtle);
  background: var(--bg-elevated);
  border-radius: var(--radius-sm);
  padding: 0.375rem 0.625rem;
}
.thinking-panel-header {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding-bottom: 0.25rem;
  margin-bottom: 0.25rem;
  border-bottom: 1px solid var(--border-subtle);
  user-select: none;
}
.thinking-dot {
  font-size: 0.6875rem;
  line-height: 1;
}
.thinking-dot.live {
  color: var(--accent);
  animation: status-pulse 1.2s ease-in-out infinite;
}
.thinking-dot.done {
  color: var(--success);
}
.thinking-panel-title {
  font-size: 0.625rem;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.03em;
  color: var(--text-muted);
}
.thinking-panel-time {
  font-size: 0.625rem;
  color: var(--text-muted);
  opacity: 0.85;
  font-variant-numeric: tabular-nums;
}
.thinking-body {
  margin: 0;
  font-size: 0.6875rem;
  font-family: var(--font-ui);
  color: var(--text-muted);
  white-space: pre-wrap;
  word-break: break-word;
  user-select: text;
  -webkit-user-select: text;
}
.thinking-empty {
  font-size: 0.6875rem;
  color: var(--text-muted);
  font-style: italic;
}

@keyframes status-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.5; }
}
.ai-input {
  /* Margin (not padding) so the element box hugs the tag strip + input frame
     exactly and the focus glow traces that border, no gap around it */
  margin: 0.75rem 0.625rem 0.75rem;
  flex-shrink: 0;
  position: relative;
  border-radius: var(--radius-sm);
}
/* Focus glow wraps the tag strip + input frame as one unit */
.ai-input:focus-within {
  box-shadow: 0 0 0 0.1875rem var(--accent-glow);
}
.input-container {
  border: 1px solid var(--border-subtle);
  /* No top edge: the tag strip sits flush on top with the same background,
     so an internal border would draw a stray line across the composer. */
  border-top: none;
  border-radius: 0 0 var(--radius-sm) var(--radius-sm);
  /* Match the plain input background (--bg-base) so the composer reads the
     same as every other input field */
  background: var(--bg-base);
  transition: border-color 0.15s ease;
  position: relative;
}
.input-container:focus-within {
  border-color: var(--accent);
  /* The shared edge with the tag strip stays neutral — only the outer frame
     lights up on focus */
  border-top-color: var(--border-subtle);
}
/* Hover feedback while an OS file drag is over the composer */
.ai-drop-overlay {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--scrim);
  border-radius: inherit;
  pointer-events: none;
}
.ai-drop-overlay span {
  font-size: 0.875rem;
  color: var(--text-primary);
  padding: 0.75rem 1.5rem;
  border: 0.125rem dashed var(--border-hover);
  border-radius: var(--radius-sm);
}
.textarea-wrap {
  position: relative;
}
/* Attachment chips sit above the input, inside the same bordered container */
.attachments-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
  padding: 0.5rem 0.75rem 0;
}
.attachment-chip {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  max-width: 100%;
  padding: 0.25rem 0.375rem;
  background: var(--bg-tertiary, rgba(127, 127, 127, 0.12));
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
}
.attachment-thumb {
  width: 1.75rem;
  height: 1.75rem;
  object-fit: cover;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}
.attachment-icon {
  flex-shrink: 0;
  color: var(--text-muted);
}
.attachment-meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}
.attachment-name {
  font-size: 0.6875rem;
  color: var(--text-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 11rem;
}
.attachment-size {
  font-size: 0.625rem;
  color: var(--text-muted);
}
.attachment-remove {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0.125rem;
  border: none;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  border-radius: var(--radius-sm);
  flex-shrink: 0;
}
.attachment-remove:hover {
  color: var(--text-primary);
  background: var(--bg-hover, rgba(127, 127, 127, 0.18));
}
/* The real <input type=file> is driven by the paperclip button */
.attachment-file-input {
  display: none;
}
.ai-editable {
  /* Slimmer top pad: closes the gap to the panel-tag strip above; bottom pad
     keeps the text off the action row. */
  padding: 0.375rem 0.625rem 0.75rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-primary);
  background: transparent;
  border: none;
  outline: none;
  min-height: 3.75rem;
  max-height: 13.75rem;
  overflow-y: auto;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.6;
  /* WebKit/WKWebView (macOS): body sets -webkit-user-select: none, which makes
     a contenteditable div impossible to focus/position the caret with the
     mouse — clicks land but no cursor appears and no typing happens. Native
     <input>/<textarea> are exempt via the UA stylesheet, but contenteditable
     is not, so restore text selection explicitly here. */
  user-select: text;
  -webkit-user-select: text;
  cursor: text;
}
.ai-editable:empty::before {
  content: attr(data-placeholder);
  color: var(--text-muted);
  pointer-events: none;
}
.hash-tag {
  display: inline;
  background: var(--accent);
  color: var(--on-accent);
  border-radius: var(--radius-sm);
  padding: 1px 0.3125rem;
  font-size: 0.75rem;
  font-weight: 500;
  white-space: nowrap;
  user-select: none;
  margin: 0 0.125rem;
}
.input-actions {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  align-items: center;
  padding: 0 0.5rem 0.5rem 0.5rem;
}
.input-actions-left {
  display: flex;
  gap: 0.125rem;
  align-items: center;
  min-width: 0;
}
.input-actions-right {
  display: flex;
  gap: 0.375rem;
  align-items: center;
  min-width: 0;
}
/* Ghost buttons: no border/background by default, reveal on hover */
.ghost-btn {
  display: inline-block;
  box-sizing: border-box;
  height: 1.5rem;
  line-height: 1.5rem;
  padding: 0 0.375rem;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  font-family: var(--font-ui);
  font-size: 0.6875rem;
  text-align: center;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: background 0.12s ease, color 0.12s ease;
}
.ghost-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.ghost-btn:disabled {
  cursor: not-allowed;
  opacity: 0.4;
}
/* The "+" button holds an SVG icon (baseline-aligned inline element), so it
   needs flex centering instead of the ghost button's text line-height. */
.add-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 1.25rem;
  flex-shrink: 0;
}
.reasoning-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.4375rem 0.875rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-secondary);
  white-space: nowrap;
  user-select: none;
}
.reasoning-row.disabled {
  opacity: 0.5;
}
.reasoning-slider {
  position: relative;
  width: 7.5rem;
  height: 1.25rem;
  flex-shrink: 0;
  border-radius: 999px;
  background: var(--bg-active);
}
.reasoning-slider-rail {
  position: absolute;
  /* Inset by half the thumb (0.4375rem) plus a 0.1875rem margin so the
     thumb stays fully inside the pill at both ends. */
  left: 0.625rem;
  right: 0.625rem;
  top: 0;
  bottom: 0;
  pointer-events: none;
}
.reasoning-slider-dot {
  position: absolute;
  top: 50%;
  width: 0.25rem;
  height: 0.25rem;
  border-radius: 50%;
  background: var(--text-disabled);
  transform: translate(-50%, -50%);
}
.reasoning-slider-thumb {
  position: absolute;
  top: 50%;
  width: 0.875rem;
  height: 0.875rem;
  border-radius: 50%;
  background: var(--text-primary);
  box-shadow: var(--shadow-sm);
  transform: translate(-50%, -50%);
  transition: left 0.1s ease;
}
.reasoning-slider-input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  margin: 0;
  opacity: 0;
  cursor: pointer;
}
.reasoning-slider-input:disabled {
  cursor: default;
}
.model-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  min-width: 0;
  max-width: 10rem;
}
.model-btn > span:first-child {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.model-btn > svg,
.model-effort {
  flex-shrink: 0;
}
.model-effort {
  margin-left: 0.25rem;
  color: var(--text-disabled);
  font-size: 0.625rem;
}
.add-model-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  max-width: none;
}
.mode-btn {
  min-width: 0;
  max-width: 6.75rem;
  text-overflow: ellipsis;
}
/* Send / Stop icon button */
.send-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.875rem;
  height: 1.875rem;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: var(--accent);
  color: var(--on-accent);
  transition: background 0.12s ease, opacity 0.12s ease;
}
.send-btn:hover:not(:disabled) {
  background: var(--accent);
}
.send-btn:disabled {
  background: var(--bg-active);
  color: var(--text-disabled);
  cursor: not-allowed;
}
.send-btn.stop {
  background: var(--error);
  color: var(--on-accent);
}
.send-btn.stop:hover {
  background: var(--error);
  opacity: 0.85;
}
.mode-option {
  font-size: 0.75rem;
  font-weight: 500;
  font-family: var(--font-ui);
}
.mode-auto {
  color: var(--error);
}
.mode-confirm {
  color: var(--success);
}
.mode-write {
  color: var(--accent);
}
.mode-warning {
  color: var(--warning);
}

.ai-panel-tags {
  /* Taller top pad: the tag chips sat glued to the strip's top border; the
     bottom pad stays slim so the chips don't drift from the input below. */
  padding: 0.5rem 0.75rem 0.25rem;
  /* Same base as the composer body (--bg-base): the tag strip and the input
     read as one continuous surface, separated only by the shared border. */
  background: var(--bg-base);
  /* Top/left/right frame matching the composer below; the shared edge stays
     seamless and the whole strip+composer lights up together on focus */
  border: 1px solid var(--border-subtle);
  border-bottom: none;
  border-radius: var(--radius-sm) var(--radius-sm) 0 0;
}
.ai-input:focus-within .ai-panel-tags {
  border-color: var(--accent);
}
.panel-tags-list {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex-wrap: wrap;
  min-height: 1.375rem;
}
.panel-tag {
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  padding: 1px 0.375rem;
  font-size: 0.6875rem;
  background: var(--accent-subtle);
  color: var(--accent);
  border: 1px solid var(--accent-glow);
  border-radius: var(--radius-sm);
  line-height: 1.5;
}
.panel-tag-default {
  background: var(--bg-overlay);
  color: var(--text-muted);
  border-color: var(--border-subtle);
}
.panel-tag-skill-icon {
  flex-shrink: 0;
}
.panel-tag-close {
  background: none;
  border: none;
  padding: 0;
  display: inline-flex;
  align-items: center;
  color: var(--text-muted);
  transition: color 0.15s;
}
.panel-tag-close:hover {
  color: var(--text-primary);
}
.panel-tag-add-btn {
  background: none;
  border: 1px dashed var(--border-hover);
  border-radius: var(--radius-sm);
  color: var(--text-muted);
  width: 1.25rem;
  height: 1.25rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 0.8125rem;
  line-height: 1;
  padding: 0;
  transition: border-color 0.15s, color 0.15s;
}
.panel-tag-add-btn:hover {
  border-color: var(--accent);
  color: var(--accent);
}
.no-terminal-hint {
  font-size: 0.6875rem;
  color: var(--text-muted);
}
.panel-shell-hint {
  margin-left: 0.5rem;
  font-size: 0.625rem;
  color: var(--text-muted);
}
.hash-dropdown {
  position: absolute;
  bottom: 100%;
  left: -1px;
  right: -1px;
  max-height: 11.25rem;
  overflow-y: auto;
  background: var(--bg-surface);
  border: 1px solid var(--accent-glow);
  border-radius: var(--radius-sm);
  box-shadow: 0 -0.25rem 0.75rem rgba(0, 0, 0, 0.4);
  z-index: 100;
  margin-bottom: 0.25rem;
}
.hash-dropdown-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.375rem 0.375rem;
  font-size: 0.75rem;
  transition: background 0.1s;
}
.hash-dropdown-item:hover,
.hash-dropdown-item.highlighted {
  background: var(--accent-subtle);
}
.hash-panel-name {
  color: var(--accent);
  font-weight: 500;
}
.hash-panel-hint {
  font-size: 0.625rem;
  color: var(--text-muted);
  margin-left: auto;
}
.hash-associated-badge {
  font-size: 0.5625rem;
  color: var(--accent);
  background: var(--accent-subtle);
  padding: 0 0.25rem;
  border-radius: var(--radius-sm);
  margin-left: 0.25rem;
  flex-shrink: 0;
}

/* Skill dropdown (紧凑单行，仿 TRAE) */
.skill-dropdown {
  position: absolute;
  bottom: 100%;
  left: -1px;
  right: -1px;
  max-height: 13.75rem;
  overflow-y: auto;
  background: var(--bg-surface);
  border: 1px solid var(--accent-glow);
  border-radius: var(--radius-sm);
  box-shadow: 0 -0.25rem 0.75rem rgba(0, 0, 0, 0.4);
  z-index: 100;
  margin-bottom: 0.25rem;
}
.skill-dropdown-item {
  display: flex;
  align-items: baseline;
  gap: 0.5rem;
  padding: 0.375rem 0.375rem;
  font-size: 0.75rem;
  transition: background 0.1s;
}
.skill-dropdown-item:hover,
.skill-dropdown-item.highlighted {
  background: var(--accent-subtle);
}
.skill-dropdown-name {
  color: var(--accent);
  font-weight: 500;
  font-family: var(--font-mono);
  flex-shrink: 0;
}
.skill-dropdown-kind-icon {
  color: var(--text-muted);
  flex-shrink: 0;
  align-self: center;
}
.skill-dropdown-args {
  color: var(--text-muted);
  font-size: 0.6875rem;
  font-family: var(--font-mono);
  flex-shrink: 0;
}
.skill-dropdown-desc {
  flex: 1;
  min-width: 0;
  color: var(--text-muted);
  font-size: 0.6875rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
