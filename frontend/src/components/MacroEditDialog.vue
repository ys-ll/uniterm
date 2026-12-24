<template>
  <el-dialog
    append-to-body
    v-model="visible"
    :title="editingId ? t('macros.editMacro') : t('macros.addMacro')"
    width="42rem"
    :close-on-click-modal="false"
    @close="onDialogClose"
  >
    <el-form label-width="4.5rem">
      <el-form-item :label="t('macros.name')">
        <el-input
          v-model="formName"
          :placeholder="t('macros.namePlaceholder')"
          maxlength="60"
        />
      </el-form-item>
      <el-form-item :label="t('macros.remark')">
        <el-input
          v-model="formRemark"
          type="textarea"
          :rows="2"
          :placeholder="t('macros.remarkPlaceholder')"
        />
      </el-form-item>
    </el-form>

    <div class="macro-steps-header">
      <span class="macro-steps-title">{{ t('macros.steps') }}</span>
    </div>

    <div class="macro-steps-list">
      <div v-for="(step, i) in steps" :key="i" class="macro-step-row">
        <span class="macro-step-index">{{ i + 1 }}</span>
        <el-select v-model="step.type" class="macro-step-type" @change="onTypeChange(step)">
          <el-option :label="t('macros.typeText')" value="text" />
          <el-option :label="t('macros.typeKey')" value="key" />
          <el-option :label="t('macros.typeSleep')" value="sleep" />
          <el-option :label="t('macros.typeExpect')" value="expect" />
        </el-select>
        <div class="macro-step-value">
          <el-input
            v-if="step.type === 'text'"
            v-model="step.text"
            :placeholder="t('macros.textPlaceholder')"
          />
          <el-select
            v-else-if="step.type === 'key'"
            v-model="step.key"
            class="macro-key-select"
            filterable
          >
            <el-option
              v-for="opt in MACRO_KEY_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
          <div v-else-if="step.type === 'sleep'" class="macro-step-inline">
            <el-input-number v-model="step.ms" :min="0" :step="100" controls-position="right" />
            <span class="macro-unit">{{ t('macros.ms') }}</span>
          </div>
          <div v-else class="macro-step-inline" :title="t('macros.timeout')">
            <el-input
              v-model="step.pattern"
              :placeholder="t('macros.patternPlaceholder')"
              class="macro-pattern-input"
            />
            <el-input-number
              v-model="step.timeoutMs"
              :min="100"
              :step="1000"
              controls-position="right"
              class="macro-timeout-input"
            />
            <span class="macro-unit">{{ t('macros.ms') }}</span>
          </div>
        </div>
        <div class="macro-step-actions">
          <button
            class="macro-step-btn"
            :title="t('macros.insertStepAfter')"
            @click="insertStepAfter(i)"
          >
            <Plus :size="'0.875rem'" />
          </button>
          <button
            class="macro-step-btn"
            :disabled="i === 0"
            :title="t('macros.moveUp')"
            @click="moveStep(i, -1)"
          >
            <ArrowUp :size="'0.875rem'" />
          </button>
          <button
            class="macro-step-btn"
            :disabled="i === steps.length - 1"
            :title="t('macros.moveDown')"
            @click="moveStep(i, 1)"
          >
            <ArrowDown :size="'0.875rem'" />
          </button>
          <button
            class="macro-step-btn danger"
            :title="t('common.delete')"
            @click="removeStep(i)"
          >
            <Minus :size="'0.875rem'" />
          </button>
        </div>
      </div>
      <div v-if="steps.length === 0" class="macro-steps-empty">{{ t('macros.noSteps') }}</div>
    </div>

    <div class="macro-shortcut-row">
      <span class="macro-shortcut-label">{{ t('macros.shortcut') }}</span>
      <span v-if="capturing" class="macro-shortcut-capturing">{{ t('macros.shortcutCapturing') }}</span>
      <kbd v-else-if="shortcut?.key" class="macro-shortcut-badge">{{ formatShortcut(shortcut) }}</kbd>
      <span v-else class="macro-shortcut-empty">{{ t('macros.notSet') }}</span>
      <el-button v-if="!capturing" size="small" @click="startCapture">{{ t('macros.setShortcut') }}</el-button>
      <el-button v-else size="small" @click="stopCapture">{{ t('common.cancel') }}</el-button>
      <el-button v-if="!capturing && shortcut?.key" size="small" @click="shortcut = undefined">
        {{ t('macros.clearShortcut') }}
      </el-button>
    </div>

    <div v-if="errorMsg" class="form-error">{{ errorMsg }}</div>

    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="handleSave">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Plus, Minus, ArrowUp, ArrowDown } from '@lucide/vue'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import {
  useMacroStore,
  type MacroShortcut,
  type MacroStep,
  type MacroStepType,
} from '../stores/macroStore'
import { keyToSequence, MACRO_KEY_OPTIONS } from '../services/macroRuntime'
import {
  formatKeyBinding,
  installGlobalListener,
  uninstallGlobalListener,
  setRebinding,
  isBuiltinShortcutTaken,
} from '../composables/useKeyboardShortcuts'
import { detectPlatformSync } from '../utils/platform'

const { t } = useI18n()
const store = useMacroStore()
const isMac = computed(() => detectPlatformSync() === 'darwin')

const props = defineProps<{
  modelValue: boolean
  editingId?: string
  initialName?: string
  initialRemark?: string
  initialSteps?: MacroStep[]
  initialShortcut?: MacroShortcut
}>()

const emit = defineEmits<{
  'update:modelValue': [v: boolean]
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const formName = ref('')
const formRemark = ref('')
const steps = ref<MacroStep[]>([])
const shortcut = ref<MacroShortcut | undefined>(undefined)
const errorMsg = ref('')
const capturing = ref(false)
let captureAttached = false

function toEditableStep(step: MacroStep): MacroStep {
  switch (step.type) {
    case 'text':
      return { type: 'text', text: step.text || '' }
    case 'key':
      return { type: 'key', key: step.key || 'enter' }
    case 'sleep':
      return { type: 'sleep', ms: typeof step.ms === 'number' ? step.ms : 500 }
    case 'expect':
      return {
        type: 'expect',
        pattern: step.pattern || '',
        timeoutMs: step.timeoutMs && step.timeoutMs > 0 ? step.timeoutMs : 10000,
      }
    default:
      return { type: 'text', text: '' }
  }
}

function resetPayload(step: MacroStep, type: MacroStepType) {
  step.type = type
  step.text = undefined
  step.key = undefined
  step.ms = undefined
  step.pattern = undefined
  step.timeoutMs = undefined
  if (type === 'text') step.text = ''
  else if (type === 'key') step.key = 'enter'
  else if (type === 'sleep') step.ms = 500
  else if (type === 'expect') {
    step.pattern = ''
    step.timeoutMs = 10000
  }
}

watch(visible, (v) => {
  if (v) {
    formName.value = props.initialName || ''
    formRemark.value = props.initialRemark || ''
    steps.value = (props.initialSteps || []).map(toEditableStep)
    if (steps.value.length === 0) steps.value.push({ type: 'text', text: '' })
    shortcut.value = props.initialShortcut?.key ? { ...props.initialShortcut } : undefined
    errorMsg.value = ''
  }
})

function onTypeChange(step: MacroStep) {
  resetPayload(step, step.type)
}

function moveStep(index: number, delta: number) {
  const target = index + delta
  if (target < 0 || target >= steps.value.length) return
  const next = [...steps.value]
  const tmp = next[index]
  next[index] = next[target]
  next[target] = tmp
  steps.value = next
}

function insertStepAfter(index: number) {
  const step: MacroStep = { type: 'text', text: '' }
  steps.value.splice(index + 1, 0, step)
}

function removeStep(index: number) {
  steps.value.splice(index, 1)
  if (steps.value.length === 0) {
    steps.value.push({ type: 'text', text: '' })
  }
}

function formatShortcut(b: MacroShortcut): string {
  return formatKeyBinding(b, isMac.value)
}

function startCapture() {
  if (capturing.value) return
  errorMsg.value = ''
  capturing.value = true
  uninstallGlobalListener()
  setRebinding(true)
  if (!captureAttached) {
    captureAttached = true
    document.addEventListener('keydown', onCaptureKeydown, true)
    window.addEventListener('blur', stopCapture)
  }
}

function stopCapture() {
  if (!capturing.value && !captureAttached) return
  capturing.value = false
  if (captureAttached) {
    captureAttached = false
    document.removeEventListener('keydown', onCaptureKeydown, true)
    window.removeEventListener('blur', stopCapture)
  }
  setRebinding(false)
  installGlobalListener()
}

function onCaptureKeydown(e: KeyboardEvent) {
  if (!capturing.value) return
  e.preventDefault()
  e.stopPropagation()
  const key = e.key
  if (key === 'Escape') {
    stopCapture()
    return
  }
  if (key === 'Control' || key === 'Shift' || key === 'Alt' || key === 'Meta') return
  if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    msg.warning(t('shortcut.needsModifier'))
    return
  }
  const binding: MacroShortcut = {
    ctrl: e.ctrlKey || e.metaKey,
    shift: e.shiftKey,
    alt: e.altKey,
    key: key.toLowerCase(),
  }
  if (isBuiltinShortcutTaken(binding) || store.hasShortcutConflict(binding, props.editingId)) {
    msg.warning(t('macros.shortcutConflict'))
    stopCapture()
    return
  }
  shortcut.value = binding
  stopCapture()
}

function onDialogClose() {
  stopCapture()
  formName.value = ''
  formRemark.value = ''
  steps.value = []
  shortcut.value = undefined
  errorMsg.value = ''
}

function handleSave() {
  errorMsg.value = ''
  const name = formName.value.trim()
  if (!name) {
    errorMsg.value = t('macros.requireName')
    return
  }
  if (steps.value.length === 0) {
    errorMsg.value = t('macros.requireSteps')
    return
  }
  const cleaned: MacroStep[] = []
  for (let i = 0; i < steps.value.length; i++) {
    const step = steps.value[i]
    const stepNo = String(i + 1)
    if (step.type === 'text') {
      const text = step.text || ''
      if (!text) {
        errorMsg.value = t('macros.stepTextRequired', { step: stepNo })
        return
      }
      cleaned.push({ type: 'text', text })
    } else if (step.type === 'key') {
      const key = (step.key || '').toLowerCase()
      if (!keyToSequence(key)) {
        errorMsg.value = t('macros.invalidStep', { step: stepNo, key: step.key || '' })
        return
      }
      cleaned.push({ type: 'key', key })
    } else if (step.type === 'sleep') {
      const ms = Number(step.ms)
      if (!Number.isFinite(ms) || ms < 0) {
        errorMsg.value = t('macros.invalidDuration', { step: stepNo })
        return
      }
      cleaned.push({ type: 'sleep', ms: Math.round(ms) })
    } else if (step.type === 'expect') {
      const pattern = step.pattern || ''
      let valid = !!pattern
      if (valid) {
        try {
          new RegExp(pattern)
        } catch {
          valid = false
        }
      }
      if (!valid) {
        errorMsg.value = t('macros.invalidRegex', { step: stepNo })
        return
      }
      const timeoutMs = Number(step.timeoutMs)
      if (!Number.isFinite(timeoutMs) || timeoutMs <= 0) {
        errorMsg.value = t('macros.invalidTimeout', { step: stepNo })
        return
      }
      cleaned.push({ type: 'expect', pattern, timeoutMs: Math.round(timeoutMs) })
    }
  }
  const remark = formRemark.value.trim()
  const sc = shortcut.value?.key ? { ...shortcut.value } : undefined
  if (props.editingId) {
    store.updateMacro(props.editingId, { name, remark, steps: cleaned, shortcut: sc })
  } else {
    store.addMacro({ name, remark, steps: cleaned, shortcut: sc })
  }
  visible.value = false
}

onBeforeUnmount(() => {
  if (capturing.value) stopCapture()
})
</script>

<style scoped>
.macro-steps-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 0.5rem;
}

.macro-steps-title {
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--text-secondary);
}

.macro-add-buttons {
  display: flex;
  gap: 0.25rem;
}

.macro-add-label {
  margin-left: 0.25rem;
}

.macro-steps-list {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 0.375rem;
  max-height: 18rem;
  overflow-y: auto;
  background: var(--bg-primary, transparent);
}

.macro-step-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.25rem 0;
}

.macro-step-index {
  width: 1.25rem;
  text-align: right;
  font-size: 0.75rem;
  color: var(--text-muted);
  flex-shrink: 0;
}

.macro-step-type {
  width: 7.5rem;
  flex-shrink: 0;
}

.macro-step-value {
  flex: 1;
  min-width: 0;
}

.macro-key-select {
  width: 100%;
}

.macro-step-inline {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}

.macro-pattern-input {
  flex: 1;
  min-width: 0;
}

.macro-timeout-input {
  width: 8rem;
  flex-shrink: 0;
}

.macro-unit {
  font-size: 0.75rem;
  color: var(--text-muted);
  flex-shrink: 0;
}

.macro-step-actions {
  display: flex;
  gap: 0.125rem;
  flex-shrink: 0;
}

.macro-step-btn {
  width: 1.5rem;
  height: 1.5rem;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
}

.macro-step-btn:hover:not(:disabled) {
  color: var(--text-primary);
  background: var(--bg-hover);
}

.macro-step-btn.danger:hover:not(:disabled) {
  color: var(--error);
}

.macro-step-btn:disabled {
  opacity: 0.35;
  cursor: default;
}

.macro-steps-empty {
  padding: 1rem 0.5rem;
  text-align: center;
  font-size: 0.75rem;
  color: var(--text-muted);
}

.macro-shortcut-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-top: 0.75rem;
  min-height: 2rem;
}

.macro-shortcut-label {
  font-size: 0.8125rem;
  color: var(--text-secondary);
}

.macro-shortcut-badge {
  font-family: var(--font-mono, 'Consolas', 'Courier New', monospace);
  font-size: 0.75rem;
  padding: 0.125rem 0.375rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--bg-hover);
  color: var(--text-primary);
}

.macro-shortcut-empty {
  font-size: 0.75rem;
  color: var(--text-muted);
}

.macro-shortcut-capturing {
  font-size: 0.75rem;
  color: var(--accent);
}

.form-error {
  color: var(--error);
  font-size: 0.75rem;
  margin-top: 0.5rem;
}
</style>
