<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('conn.editGroup')"
    width="25rem"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
    @closed="emit('closed')"
  >
    <el-form label-width="5rem" :disabled="saving" @submit.prevent="onConfirm">
      <el-form-item :label="t('conn.groupName')">
        <el-input
          ref="nameInputRef"
          v-model="name"
          :placeholder="t('conn.groupNamePlaceholder')"
          @keyup.enter="onConfirm"
        />
      </el-form-item>
      <el-form-item :label="t('conn.groupIcon')">
        <button
          type="button"
          class="group-icon-preview"
          :disabled="saving"
          :title="t('conn.iconAppearance')"
          :aria-label="t('conn.iconAppearance')"
          :style="{ color: previewColor }"
          @click="pickerVisible = true"
        >
          <component :is="previewIcon" :size="'1.125rem'" aria-hidden="true" />
        </button>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!name.trim()" @click="onConfirm">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
  <IconPickerDialog v-model="pickerVisible" v-model:color="color" :selected="icon || undefined" :default-icon="defaultIcon" @pick="onPickIcon" />
</template>

<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import type { ConnectionGroup } from '../types/session'
import { connectionGroupColor, resolveGroupIcon } from '../utils/connectionTypes'
import { isIconColorKey, type IconColorKey } from '../utils/iconPalette'
import IconPickerDialog from './IconPickerDialog.vue'

const props = defineProps<{
  visible: boolean
  group: ConnectionGroup
}>()

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'closed'): void
}>()

const { t } = useI18n()
const connectionStore = useConnectionStore()

const name = ref('')
const color = ref<IconColorKey | undefined>(undefined)
const icon = ref('')
const pickerVisible = ref(false)
const saving = ref(false)
const nameInputRef = ref()

const previewIcon = computed(() => resolveGroupIcon({ icon: icon.value }, false))
const defaultIcon = resolveGroupIcon({}, false)
const previewColor = computed(() => connectionGroupColor(color.value))

watch(() => props.visible, (open) => {
  if (!open) return
  name.value = props.group.name
  color.value = isIconColorKey(props.group.color) ? props.group.color : undefined
  icon.value = props.group.icon || ''
  pickerVisible.value = false
  nextTick(() => nameInputRef.value?.focus())
}, { immediate: true })

function onPickIcon(key: string | undefined) {
  icon.value = key || ''
}

async function onConfirm() {
  const trimmed = name.value.trim()
  if (!trimmed || saving.value) return
  saving.value = true
  try {
    const saved = await connectionStore.editGroup(props.group.id, trimmed, color.value, icon.value || undefined)
    if (saved) emit('update:visible', false)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.group-icon-preview {
  display: grid;
  place-items: center;
  inline-size: 2rem;
  block-size: 2rem;
  padding: 0;
  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  cursor: pointer;
  transition: background 0.12s ease, border-color 0.12s ease;
}

.group-icon-preview:hover:not(:disabled) {
  background: var(--bg-hover);
  border-color: var(--border-hover);
}

.group-icon-preview:disabled {
  cursor: default;
  opacity: 0.55;
}

</style>
