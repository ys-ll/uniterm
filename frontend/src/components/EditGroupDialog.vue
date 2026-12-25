<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('conn.editGroup')"
    width="min(24rem, calc(100vw - 2rem))"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
    @closed="emit('closed')"
  >
    <form class="group-edit-form" @submit.prevent="onConfirm">
      <div class="group-edit-field">
        <label class="group-edit-label" :for="nameId">{{ t('conn.groupName') }}</label>
        <el-input
          :id="nameId"
          ref="nameInputRef"
          v-model="name"
          :disabled="saving"
          :placeholder="t('conn.groupNamePlaceholder')"
        />
      </div>
      <fieldset class="group-edit-field group-color-field" :disabled="saving">
        <legend class="group-edit-label">{{ t('conn.groupColor') }}</legend>
        <div class="group-color-grid">
          <label v-for="preset in THEME_COLOR_PRESETS" :key="preset.id" class="group-color-option" :title="t(preset.labelKey)">
            <input v-model="color" type="radio" :name="colorName" :value="preset.id" :aria-label="t(preset.labelKey)" />
            <span class="group-color-swatch">
              <Folder :size="18" :style="{ color: connectionGroupColor(preset.id, settingsStore.resolvedAppTheme) }" aria-hidden="true" />
            </span>
          </label>
        </div>
      </fieldset>
    </form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!name.trim()" @click="onConfirm">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, watch, nextTick, useId } from 'vue'
import { Folder } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import { useSettingsStore } from '../stores/settingsStore'
import type { ConnectionGroup } from '../types/session'
import type { ThemeColorPreset } from '../types/settings'
import { connectionGroupColor } from '../utils/connectionTypes'
import { THEME_COLOR_PRESETS } from '../utils/themePresets'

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
const settingsStore = useSettingsStore()

const name = ref('')
const color = ref<ThemeColorPreset>('default')
const saving = ref(false)
const nameInputRef = ref()
const nameId = useId()
const colorName = useId()

watch(() => props.visible, (open) => {
  if (!open) return
  name.value = props.group.name
  const savedColor = THEME_COLOR_PRESETS.find(preset => preset.id === props.group.color)
  color.value = savedColor?.id ?? 'default'
  nextTick(() => nameInputRef.value?.focus())
}, { immediate: true })

async function onConfirm() {
  const trimmed = name.value.trim()
  if (!trimmed || saving.value) return
  saving.value = true
  try {
    const saved = await connectionStore.editGroup(props.group.id, trimmed, color.value === 'default' ? undefined : color.value)
    if (saved) emit('update:visible', false)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.group-edit-form,
.group-edit-field {
  display: grid;
}

.group-edit-form {
  gap: 1rem;
}

.group-edit-field {
  gap: 0.5rem;
}

.group-edit-label {
  color: var(--text-secondary);
  font-size: 0.75rem;
  line-height: 1.4;
}

.group-color-field {
  min-inline-size: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.group-color-field legend {
  margin-bottom: 0.5rem;
  padding: 0;
}

.group-color-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 0.5rem;
}

.group-color-option {
  position: relative;
  cursor: pointer;
}

.group-color-option input {
  position: absolute;
  inline-size: 1px;
  block-size: 1px;
  opacity: 0;
}

.group-color-swatch {
  display: grid;
  place-items: center;
  min-height: 2.25rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
}

.group-color-option:hover .group-color-swatch {
  background: var(--bg-hover);
}

.group-color-option input:checked + .group-color-swatch {
  border-color: var(--accent);
  background: var(--accent-subtle);
}

.group-color-option input:focus-visible + .group-color-swatch {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.group-color-option input:disabled + .group-color-swatch {
  cursor: default;
  opacity: 0.55;
}
</style>
