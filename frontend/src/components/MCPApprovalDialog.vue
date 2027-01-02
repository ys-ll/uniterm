<template>
  <el-dialog append-to-body
    :model-value="visible"
    @update:model-value="(v: boolean) => !v && onDeny()"
    :title="isConnect ? t('mcp.approvalConnectTitle') : t('mcp.approvalTitle')"
    :width="isConnect ? 'min(36rem, 92vw)' : 'min(44rem, 92vw)'"
    :close-on-click-modal="false"
    :show-close="false"
  >
    <div class="mcp-approval">
      <!-- Connection authorization: trust-establishing, no command -->
      <template v-if="isConnect">
        <div class="mcp-kind-banner connect">
          <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
          </svg>
          <div>
            <p class="mcp-kind-heading">{{ isBatchConnect ? t('mcp.approvalConnectHeadingMulti', { count: batchTargets.length }) : t('mcp.approvalConnectHeading') }}</p>
            <p class="mcp-kind-sub">{{ t('mcp.approvalConnectSub') }}</p>
          </div>
        </div>
        <p class="mcp-approval-client">
          {{ t('mcp.approvalClient') }}:
          <el-tag size="small" type="success">{{ request?.client }}</el-tag>
        </p>
        <div class="mcp-connect-target">
          <label class="mcp-approval-label">{{ t('mcp.approvalConnectTarget') }}</label>
          <div v-if="!isBatchConnect" class="mcp-connect-card">
            <p class="mcp-connect-name">{{ targetName }}</p>
            <p v-if="targetMeta" class="mcp-connect-meta">{{ targetMeta }}</p>
          </div>
          <div v-else class="mcp-connect-list">
            <div v-for="(tg, i) in batchTargets" :key="i" class="mcp-connect-card mcp-connect-list-row">
              <p class="mcp-connect-name">{{ connectTargetName(tg) }}</p>
              <p v-if="connectTargetMeta(tg)" class="mcp-connect-meta">{{ connectTargetMeta(tg) }}</p>
            </div>
          </div>
        </div>
        <p class="mcp-approval-note">{{ t('mcp.approvalConnectTrust') }}</p>
      </template>

      <!-- Command approval: one-off action -->
      <template v-else>
        <div class="mcp-kind-banner exec">
          <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
            <rect x="2" y="4" width="20" height="16" rx="2" />
            <path d="m6 9 3 3-3 3M12 15h5" />
          </svg>
          <div>
            <p class="mcp-kind-heading">{{ t('mcp.approvalExecHeading') }}</p>
            <p class="mcp-kind-sub">{{ t('mcp.approvalExecSub') }}</p>
          </div>
        </div>
        <p class="mcp-approval-client">
          {{ t('mcp.approvalClient') }}:
          <el-tag size="small" type="warning">{{ request?.client }}</el-tag>
          <template v-if="request?.risk">
            <span class="mcp-approval-risk-sep">·</span>
            <span class="mcp-approval-risk-label">{{ t('mcp.approvalRisk') }}:</span>
            <el-tag size="small" :type="riskTagType">{{ riskText }}</el-tag>
          </template>
        </p>
        <p v-if="request?.connection" class="mcp-approval-conn">
          {{ t('mcp.approvalConnection') }}:
          <el-tag size="small">{{ request.connection }}</el-tag>
        </p>
        <div v-if="request?.purpose" class="mcp-approval-purpose">
          <label class="mcp-approval-label">{{ t('mcp.approvalPurpose') }}</label>
          <p class="mcp-approval-purpose-text">{{ request.purpose }}</p>
          <p class="mcp-approval-purpose-hint">{{ t('mcp.approvalPurposeHint') }}</p>
        </div>
        <div v-if="request?.command" class="mcp-approval-command">
          <label class="mcp-approval-label">{{ t('mcp.approvalCommand') }}</label>
          <pre>{{ request.command }}</pre>
        </div>
      </template>

      <el-input
        v-model="reason"
        type="textarea"
        :rows="2"
        :placeholder="t('mcp.approvalReasonPlaceholder')"
      />
      <p class="mcp-approval-timeout">{{ t('mcp.approvalTimeoutHint', { seconds: remaining }) }}</p>
    </div>
    <template #footer>
      <el-button @click="onDeny">{{ isBatchConnect ? t('mcp.denyConnectMulti') : (isConnect ? t('mcp.denyConnect') : t('mcp.deny')) }}</el-button>
      <el-button v-if="canRemember" @click="onApproveAlways">{{ t('mcp.approveAlways') }}</el-button>
      <el-button type="primary" @click="onApprove">
        {{ isBatchConnect ? t('mcp.approveConnectMulti', { count: batchTargets.length }) : (isConnect ? t('mcp.approveConnect') : t('mcp.approve')) }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from '../i18n'
import type { MCPApprovalRequest, MCPApprovalTarget } from '../types/mcp'

const { t } = useI18n()

const props = defineProps<{
  visible: boolean
  request: MCPApprovalRequest | null
}>()

// Risk is computed by uniTerm from the command. Purpose is agent-supplied and
// only shown for context — it must never influence the allow/deny decision.
const riskText = computed(() => {
  const risk = props.request?.risk
  return risk ? t(`mcp.approvalRisk.${risk}`) : ''
})
const riskTagType = computed(() => {
  switch (props.request?.risk) {
    case 'dangerous':
      return 'danger'
    case 'write':
      return 'warning'
    default:
      return 'info'
  }
})

const emit = defineEmits<{
  (e: 'resolve', approved: boolean, always: boolean, reason: string): void
}>()

// Explicit backend kind wins; legacy payloads infer connect from empty command.
const isConnect = computed(() =>
  props.request?.kind
    ? props.request.kind === 'connect'
    : !props.request?.command
)

const targetName = computed(() =>
  props.request?.target?.name || props.request?.connection || props.request?.client || ''
)

function connectTargetName(target: MCPApprovalTarget): string {
  return target.name || target.host || ''
}

function connectTargetMeta(target: MCPApprovalTarget): string {
  const parts: string[] = []
  if (target.type) parts.push(target.type)
  if (target.user) parts.push(target.user)
  if (target.host) parts.push(target.port ? `${target.host}:${target.port}` : target.host)
  return parts.join(' · ')
}

const targetMeta = computed(() => {
  const target = props.request?.target
  return target ? connectTargetMeta(target) : ''
})

// Batch connect: one approval covering every target. The backend fills
// targets only for batch requests, so a single target keeps the card view.
const batchTargets = computed(() => props.request?.targets ?? [])
const isBatchConnect = computed(() => isConnect.value && batchTargets.value.length > 1)

// Only command approvals on a resolvable connection can be remembered;
// connection approvals carry no command and are never cached.
const canRemember = computed(() => !!props.request?.cacheable && !!props.request?.command)

const reason = ref('')
// Countdown is derived from the backend's createdAt + timeoutMs rather than an
// independent decrementing counter, so a late snapshot shows the true time
// left and background timer throttling never causes clock drift. At zero we
// hold and let the backend's timeout broadcast (mcp:approval-cancelled from
// completeMCPApproval) close the dialog with a single authoritative owner.
const DEFAULT_TIMEOUT_MS = 110_000
const remaining = ref(110)
let deadline = 0
let timer: ReturnType<typeof setInterval> | null = null

function computeRemaining(): number {
  return Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
}

function stopTimer() {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

// Watch request id as well as visible: advancing to the next queued approval
// while the dialog stays open must reset the clock and clear the reason input.
watch(() => [props.visible, props.request?.id] as const, ([v]) => {
  if (v && props.request) {
    reason.value = ''
    const timeoutMs = props.request.timeoutMs && props.request.timeoutMs > 0 ? props.request.timeoutMs : DEFAULT_TIMEOUT_MS
    const start = props.request.createdAt && props.request.createdAt > 0 ? props.request.createdAt : Date.now()
    deadline = start + timeoutMs
    remaining.value = computeRemaining()
    stopTimer()
    timer = setInterval(() => {
      remaining.value = computeRemaining()
      if (remaining.value <= 0) stopTimer()
    }, 500)
  } else {
    stopTimer()
  }
}, { immediate: true })

onBeforeUnmount(stopTimer)

function onApprove() {
  emit('resolve', true, false, '')
}

function onApproveAlways() {
  emit('resolve', true, true, '')
}

function onDeny() {
  // The reason textarea is the single source of truth: filled = deny with
  // reason, empty = plain deny (backend substitutes its default text).
  emit('resolve', false, false, reason.value)
}
</script>

<style scoped>
.mcp-approval {
  user-select: text;
  -webkit-user-select: text;
}
.mcp-kind-banner {
  display: flex;
  align-items: flex-start;
  gap: 0.75rem;
  padding: 0.75rem;
  margin: 0 0 1rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-subtle);
  border-left-width: 3px;
  color: var(--text-primary);
  background: var(--bg-surface);
}
.mcp-kind-banner svg {
  flex: none;
  margin-top: 0.1rem;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.mcp-kind-banner.connect {
  border-left-color: var(--accent);
  background: var(--accent-subtle);
}
.mcp-kind-banner.connect svg {
  color: var(--accent);
}
.mcp-kind-banner.exec {
  border-left-color: var(--warning);
  background: var(--warning-subtle);
}
.mcp-kind-banner.exec svg {
  color: var(--warning);
}
.mcp-kind-heading {
  margin: 0 0 0.15rem;
  font-size: 0.9rem;
  font-weight: 600;
}
.mcp-kind-sub {
  margin: 0;
  font-size: 0.75rem;
  opacity: 0.7;
}
.mcp-approval-client {
  margin: 0 0 0.5rem;
}
.mcp-approval-conn {
  margin: 0 0 0.5rem;
}
.mcp-approval-risk-sep {
  margin: 0 0.35rem;
  opacity: 0.5;
}
.mcp-approval-risk-label {
  margin-right: 0.25rem;
}
.mcp-approval-purpose {
  margin: 0 0 0.75rem;
  padding: 0.5rem 0.75rem;
  border-left: 3px solid var(--accent);
  background: var(--accent-subtle);
  border-radius: var(--radius-sm);
}
.mcp-approval-purpose-text {
  margin: 0;
  font-size: 0.85rem;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-height: 6rem;
  overflow: auto;
}
.mcp-approval-purpose-hint {
  margin: 0.35rem 0 0;
  font-size: 0.7rem;
  opacity: 0.65;
}
.mcp-approval-label {
  display: block;
  font-size: 0.75rem;
  opacity: 0.7;
  margin-bottom: 0.25rem;
}
.mcp-connect-target {
  margin-bottom: 0.75rem;
}
.mcp-connect-card {
  padding: 0.75rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
}
.mcp-connect-name {
  margin: 0;
  font-size: 0.9rem;
  font-weight: 600;
  word-break: break-all;
}
.mcp-connect-meta {
  margin: 0.25rem 0 0;
  font-size: 0.75rem;
  opacity: 0.7;
  word-break: break-all;
}
.mcp-connect-list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  max-height: 14rem;
  overflow: auto;
  padding: 0.5rem;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
}
.mcp-connect-list-row {
  background: var(--bg-surface);
  padding: 0.5rem 0.625rem;
}
.mcp-approval-command pre {
  margin: 0 0 0.75rem;
  padding: 0.5rem 0.75rem;
  background: var(--bg-surface);
  color: var(--text-primary);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  font-family: var(--font-mono);
  font-size: 0.8rem;
  white-space: pre-wrap;
  word-break: break-all;
  max-height: 12rem;
  overflow: auto;
}
.mcp-approval-note {
  opacity: 0.7;
  font-size: 0.8rem;
  margin: 0 0 0.75rem;
}
.mcp-approval-timeout {
  font-size: 0.75rem;
  opacity: 0.6;
  margin: 0.5rem 0 0;
}
</style>
