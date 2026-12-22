<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('settings.highlightColors')"
    width="28rem"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
  >
    <div class="highlight-colors-grid">
      <div v-for="item in items" :key="item.category" class="highlight-color-row">
        <span class="highlight-color-label">{{ t(item.labelKey) }}</span>
        <el-select v-model="draft[item.category]">
          <el-option
            v-for="key in HIGHLIGHT_COLOR_KEYS"
            :key="key"
            :label="colorLabel(item.category, key)"
            :value="key"
          />
        </el-select>
      </div>
    </div>
    <template #footer>
      <div class="highlight-colors-footer">
        <el-button @click="resetDefaults">{{ t('settings.highlightColorsReset') }}</el-button>
        <div class="highlight-colors-footer-right">
          <el-button @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="save">{{ t('common.save') }}</el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { reactive, watch } from 'vue'
import { useI18n } from '../i18n'
import { useSettingsStore } from '../stores/settingsStore'
import {
  HIGHLIGHT_CATEGORY_ORDER,
  HIGHLIGHT_COLOR_KEYS,
  DEFAULT_HIGHLIGHT_COLOR_KEYS,
  isHighlightColorKey,
  type HighlightCategory,
  type HighlightColorKey,
} from '../composables/highlightRules'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void }>()
const { t } = useI18n()
const settingsStore = useSettingsStore()

const items = HIGHLIGHT_CATEGORY_ORDER.map(category => ({
  category,
  labelKey: `settings.highlightCategory.${category}`,
}))

const draft = reactive<Record<HighlightCategory, HighlightColorKey>>({
  ...DEFAULT_HIGHLIGHT_COLOR_KEYS,
})

function colorLabel(category: HighlightCategory, key: HighlightColorKey): string {
  const label = t(`theme.color.${key}`)
  return key === DEFAULT_HIGHLIGHT_COLOR_KEYS[category]
    ? t('settings.highlightColorDefaultOption', { color: label })
    : label
}

function loadDraft() {
  Object.assign(draft, DEFAULT_HIGHLIGHT_COLOR_KEYS)
  const overrides = settingsStore.settings.terminal.highlightColors
  if (!overrides) return
  for (const category of HIGHLIGHT_CATEGORY_ORDER) {
    const key = overrides[category]
    if (isHighlightColorKey(key)) draft[category] = key
  }
}

watch(() => props.visible, (v) => {
  if (v) loadDraft()
})

function resetDefaults() {
  Object.assign(draft, DEFAULT_HIGHLIGHT_COLOR_KEYS)
}

function save() {
  const overrides: Partial<Record<HighlightCategory, HighlightColorKey>> = {}
  for (const category of HIGHLIGHT_CATEGORY_ORDER) {
    if (draft[category] !== DEFAULT_HIGHLIGHT_COLOR_KEYS[category]) {
      overrides[category] = draft[category]
    }
  }
  settingsStore.settings.terminal.highlightColors = overrides
  settingsStore.save()
  emit('update:visible', false)
}
</script>

<style scoped>
.highlight-colors-grid {
  display: grid;
  grid-template-columns: 1fr;
  gap: 0.5rem;
}

.highlight-color-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  min-width: 0;
}

.highlight-color-label {
  color: var(--text-secondary);
  font-family: var(--font-ui);
  font-size: 0.75rem;
  line-height: 1.3;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.highlight-color-row :deep(.el-select) {
  width: 13.5rem;
  flex-shrink: 0;
}

.highlight-colors-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}

.highlight-colors-footer-right {
  display: flex;
  gap: 0.5rem;
}
</style>
