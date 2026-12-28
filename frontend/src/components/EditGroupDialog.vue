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
      <el-form-item :label="t('conn.groupColor')">
        <div class="group-color-grid" role="radiogroup" :aria-label="t('conn.groupColor')">
          <label v-for="preset in THEME_COLOR_PRESETS" :key="preset.id" class="group-color-option" :title="t(preset.labelKey)">
            <input
              v-model="color"
              type="radio"
              :name="colorName"
              :value="preset.id"
              :disabled="saving"
              :aria-label="t(preset.labelKey)"
            />
            <span class="group-color-swatch">
              <Folder :size="18" :style="{ color: connectionGroupColor(preset.id, settingsStore.resolvedAppTheme) }" aria-hidden="true" />
            </span>
          </label>
        </div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!name.trim()" @click="onConfirm">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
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
const colorName = computed(() => `group-edit-color-${props.group.id}`)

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
.group-color-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 0.5rem;
  width: 100%;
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
