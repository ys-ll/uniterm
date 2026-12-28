<template>
  <el-dialog append-to-body
    v-model="visible"
    :title="editingId ? t('quickCommands.editCommand') : t('quickCommands.addCommand')"
    width="38.75rem"
    :close-on-click-modal="false"
    @close="resetForm"
  >
    <el-form require-asterisk-position="right" label-position="top">
      <el-form-item :label="t('quickCommands.name')">
        <el-input
          v-model="formName"
          :placeholder="t('quickCommands.namePlaceholder')"
          maxlength="50"
        />
      </el-form-item>
      <el-form-item :label="t('quickCommands.remark')">
        <el-input
          v-model="formRemark"
          type="textarea"
          :rows="2"
          :placeholder="t('quickCommands.remarkPlaceholder')"
        />
      </el-form-item>
      <el-form-item :label="t('quickCommands.group')">
        <el-select v-model="formGroupId" :placeholder="t('quickCommands.noGroup')" clearable @change="onGroupSelect">
          <el-option
            v-for="g in store.groups"
            :key="g.id"
            :label="g.name"
            :value="g.id"
          />
          <el-option :label="t('conn.noGroup')" value="" />
          <el-option :label="t('conn.newGroup')" value="__new__" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('quickCommands.command')">
        <el-input
          ref="commandInputRef"
          v-model="formCommand"
          type="textarea"
          :rows="10"
          :placeholder="t('quickCommands.commandPlaceholder')"
          class="command-textarea"
        />
        <div class="cursor-toolbar">
          <el-button size="small" :icon="LocateFixed" @mousedown.prevent @click="onSetCursor">
            {{ t('quickCommands.setCursor') }}
          </el-button>
          <el-button size="small" :disabled="!hasCursorMarker" @mousedown.prevent @click="onClearCursor">
            {{ t('quickCommands.clearCursor') }}
          </el-button>
          <span class="cursor-hint">{{ t('quickCommands.cursorHint') }}</span>
        </div>
      </el-form-item>
    </el-form>

    <div v-if="errorMsg" class="form-error">{{ errorMsg }}</div>

    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!formCommand.trim()" @click="handleSave">
        {{ t('common.save') }}
      </el-button>
    </template>
  </el-dialog>

  <!-- New group dialog -->
  <el-dialog append-to-body v-model="showNewGroupDialog" :title="t('conn.newGroupTitle')" width="22.5rem" :close-on-click-modal="false">
    <el-form require-asterisk-position="right" label-position="top" @submit.prevent="confirmNewGroup">
      <el-form-item :label="t('conn.groupName')">
        <el-input v-model="newGroupName" :placeholder="t('conn.groupNamePlaceholder')" @keyup.enter="confirmNewGroup" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="showNewGroupDialog = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!newGroupName.trim()" @click="confirmNewGroup">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue'
import { LocateFixed } from '@lucide/vue'
import type { InputInstance } from 'element-plus'
import { useQuickCommandStore } from '../stores/quickCommandStore'
import {
  CURSOR_MARKER,
  insertCursorMarker,
  clearCursorMarker,
  formatCommandWithCursor,
  parseCursorCommand,
} from '../utils/quickCommandCursor'
import { useI18n } from '../i18n'

const { t } = useI18n()
const store = useQuickCommandStore()

const props = defineProps<{
  modelValue: boolean
  editingId?: string
  initialName?: string
  initialCommand?: string
  initialGroupId?: string
  initialRemark?: string
  initialCursorPos?: number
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
const formCommand = ref('')
const formGroupId = ref<string | undefined>(undefined)
const errorMsg = ref('')
const commandInputRef = ref<InputInstance | null>(null)
const hasCursorMarker = computed(() => formCommand.value.includes(CURSOR_MARKER))

watch(visible, (v) => {
  if (v) {
    formName.value = props.initialName || ''
    formRemark.value = props.initialRemark || ''
    formCommand.value = formatCommandWithCursor(props.initialCommand || '', props.initialCursorPos)
    formGroupId.value = props.initialGroupId || undefined
    errorMsg.value = ''
  }
})

function nativeTextarea(): HTMLTextAreaElement | null {
  return commandInputRef.value?.textarea ?? null
}

function onSetCursor() {
  const textarea = nativeTextarea()
  // The buttons keep the textarea focused while it already had focus; if it
  // never did, fall back to appending at the end.
  const focused = !!textarea && document.activeElement === textarea
  const caret = focused ? textarea!.selectionStart : formCommand.value.length
  const result = insertCursorMarker(formCommand.value, caret)
  formCommand.value = result.text
  nextTick(() => {
    if (!textarea) return
    textarea.focus()
    textarea.setSelectionRange(result.caret, result.caret)
  })
}

function onClearCursor() {
  const result = clearCursorMarker(formCommand.value)
  formCommand.value = result.text
  nextTick(() => {
    const textarea = nativeTextarea()
    if (!textarea) return
    textarea.focus()
    textarea.setSelectionRange(result.caret, result.caret)
  })
}

function handleSave() {
  const { command: cmd, cursorPos } = parseCursorCommand(formCommand.value)
  if (!cmd) {
    errorMsg.value = t('quickCommands.commandRequired')
    return
  }
  const remark = formRemark.value.trim()
  if (props.editingId) {
    store.updateCommand(props.editingId, formName.value || undefined, cmd, formGroupId.value || undefined, remark, cursorPos)
  } else {
    store.addCommand(formName.value || undefined, cmd, formGroupId.value || undefined, remark, cursorPos)
  }
  visible.value = false
  resetForm()
}

const showNewGroupDialog = ref(false)
const newGroupName = ref('')

function onGroupSelect(value: string) {
  if (value === '__new__') {
    formGroupId.value = undefined
    showNewGroupDialog.value = true
  }
}

function confirmNewGroup() {
  const name = newGroupName.value.trim()
  if (!name) return
  const group = store.addGroup(name)
  formGroupId.value = group.id
  showNewGroupDialog.value = false
  newGroupName.value = ''
}

function resetForm() {
  formName.value = ''
  formRemark.value = ''
  formCommand.value = ''
  formGroupId.value = undefined
  errorMsg.value = ''
}
</script>

<style scoped>
.command-textarea :deep(textarea) {
  font-family: var(--font-mono, 'Consolas', 'Courier New', monospace);
}
.cursor-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin-top: 0.5rem;
  width: 100%;
}
.cursor-hint {
  color: var(--text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}
.form-error {
  font-size: 0.75rem;
  margin-top: -0.5rem;
  margin-bottom: 0.5rem;
}
</style>
