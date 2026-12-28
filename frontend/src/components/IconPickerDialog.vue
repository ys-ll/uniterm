<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="t('conn.iconAppearance')"
    width="min(30rem, calc(100vw - 2rem))"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <div class="icon-picker">
      <div class="icon-picker-toolbar">
        <el-radio-group v-model="group">
          <el-radio-button value="default">{{ t('conn.iconDefault') }}</el-radio-button>
          <el-radio-button value="lucide">{{ t('conn.iconGroupLucide') }}</el-radio-button>
          <el-radio-button value="brand">{{ t('conn.iconGroupBrand') }}</el-radio-button>
        </el-radio-group>
        <el-input v-if="group !== 'default'" v-model="query" :placeholder="t('conn.iconSearch')" clearable :prefix-icon="Search" />
      </div>
      <div class="icon-picker-grid" role="listbox" :aria-label="t('conn.chooseIcon')">
        <button
          v-for="entry in filtered"
          :key="entry.key"
          type="button"
          class="icon-picker-item"
          :class="{ selected: isEntrySelected(entry) }"
          :title="entry.label"
          :aria-label="entry.label"
          role="option"
          :aria-selected="isEntrySelected(entry)"
          @click="onPick(entry.key)"
        >
          <component :is="entry.icon" />
        </button>
      </div>
      <div v-if="filtered.length === 0" class="icon-picker-empty">{{ t('conn.iconSearchEmpty') }}</div>
      <div class="icon-picker-color-section">
        <div class="icon-picker-section-label">{{ t('conn.iconColor') }}</div>
        <div class="icon-picker-color-row">
          <el-button
            class="icon-picker-color-auto"
            :class="{ selected: !draftColor }"
            :title="t('conn.iconAuto')"
            @click="pickColor(undefined)"
          >{{ t('conn.iconAuto') }}</el-button>
          <button
            v-for="opt in ICON_COLOR_OPTIONS"
            :key="opt.key"
            type="button"
            class="icon-picker-color-swatch"
            :class="{ selected: draftColor === opt.key }"
            :style="{ background: opt.color }"
            :title="t(opt.labelKey)"
            :aria-label="t(opt.labelKey)"
            :aria-pressed="draftColor === opt.key"
            @click="pickColor(opt.key)"
          ><Check v-if="draftColor === opt.key" :size="14" /></button>
        </div>
      </div>
      <div v-if="showTabColor" class="icon-picker-color-section">
        <div class="icon-picker-section-label">{{ t('conn.tabColor') }}</div>
        <div class="icon-picker-color-row">
          <el-button
            class="icon-picker-color-auto"
            :class="{ selected: !draftTabColor }"
            :title="t('conn.colorNone')"
            @click="draftTabColor = ''"
          >{{ t('conn.colorNone') }}</el-button>
          <button
            v-for="opt in TAB_COLOR_OPTIONS"
            :key="opt.key"
            type="button"
            class="icon-picker-color-swatch"
            :class="{ selected: draftTabColor === opt.key }"
            :style="{ background: `rgb(${opt.rgb})` }"
            :title="t(opt.i18nKey)"
            :aria-label="t(opt.i18nKey)"
            :aria-pressed="draftTabColor === opt.key"
            @click="draftTabColor = opt.key"
          ><Check v-if="draftTabColor === opt.key" :size="14" /></button>
        </div>
      </div>
    </div>
    <template #footer>
      <el-button @click="onCancel">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="onConfirm">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch, type Component } from 'vue'
import { Check, Folder, Search } from '@lucide/vue'
import { useI18n } from '../i18n'
import { BRAND_ICON_CATALOG, LUCIDE_ICON_CATALOG, type IconCatalogEntry } from '../utils/iconCatalog'
import { ICON_COLOR_OPTIONS, isIconColorKey, type IconColorKey } from '../utils/iconPalette'
import { TAB_COLOR_OPTIONS } from '../utils/tabColors'

const props = defineProps<{
  modelValue: boolean
  selected?: string
  color?: IconColorKey
  showTabColor?: boolean
  tabColor?: string
  // Automatic icon shown in the "Default" tab; picking it clears the custom
  // icon override.
  defaultIcon?: Component
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'update:color', color: IconColorKey | undefined): void
  (e: 'update:tabColor', color: string): void
  (e: 'pick', key: string | undefined): void
}>()

const { t } = useI18n()
const query = ref('')
const group = ref<'default' | 'lucide' | 'brand'>('default')
const draftIcon = ref<string | undefined>(undefined)
const draftColor = ref<IconColorKey | undefined>(undefined)
const draftTabColor = ref('')

const visible = computed(() => props.modelValue)

const DEFAULT_ICON_KEY = '__default__'

watch(visible, (open) => {
  if (!open) return
  query.value = ''
  draftIcon.value = props.selected
  draftColor.value = props.color
  draftTabColor.value = props.tabColor || ''
  group.value = props.selected?.startsWith('brand:') ? 'brand'
    : props.selected?.startsWith('lucide:') ? 'lucide'
    : 'default'
})

const defaultEntry = computed<IconCatalogEntry>(() => ({
  key: DEFAULT_ICON_KEY,
  label: t('conn.iconDefault'),
  icon: props.defaultIcon ?? Folder,
  group: 'lucide',
}))

const filtered = computed<IconCatalogEntry[]>(() => {
  const q = query.value.trim().toLowerCase()
  if (group.value === 'default') return [defaultEntry.value]
  const source = group.value === 'lucide' ? LUCIDE_ICON_CATALOG : BRAND_ICON_CATALOG
  if (!q) return source
  return source.filter(entry => entry.label.toLowerCase().includes(q) || entry.key.toLowerCase().includes(q))
})

function isEntrySelected(entry: IconCatalogEntry): boolean {
  if (entry.key === DEFAULT_ICON_KEY) return !draftIcon.value
  return entry.key === draftIcon.value
}

function pickColor(key: IconColorKey | undefined) {
  draftColor.value = isIconColorKey(key) ? key : undefined
}

function onPick(key: string) {
  draftIcon.value = key === DEFAULT_ICON_KEY ? undefined : key
}

function onCancel() {
  emit('update:modelValue', false)
}

function onConfirm() {
  emit('pick', draftIcon.value)
  emit('update:color', draftColor.value)
  if (props.showTabColor) emit('update:tabColor', draftTabColor.value)
  emit('update:modelValue', false)
}
</script>

<style scoped>
.icon-picker {
  display: grid;
  gap: 0.75rem;
}

.icon-picker-color-section {
  display: grid;
  gap: 0.375rem;
}

.icon-picker-section-label {
  color: var(--text-secondary);
  font-size: 0.75rem;
  line-height: 1.4;
}

.icon-picker-color-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
}

.icon-picker-color-auto.selected {
  border-color: var(--accent);
  color: var(--accent);
}

.icon-picker-color-swatch {
  width: 1.5rem;
  height: 1.5rem;
  padding: 0;
  border: 2px solid transparent;
  border-radius: var(--radius-sm);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  transition: transform 0.12s ease, border-color 0.12s ease;
}

.icon-picker-color-swatch:hover {
  transform: scale(1.1);
}

.icon-picker-color-swatch.selected {
  border-color: var(--text-primary);
  box-shadow: 0 0 0 1px var(--bg-base);
}

.icon-picker-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.icon-picker-toolbar .el-input {
  flex: 1 1 12rem;
  min-width: 10rem;
}

.icon-picker-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(2.5rem, 1fr));
  gap: 0.375rem;
  max-height: 18rem;
  overflow-y: auto;
  padding: 0.125rem;
}

.icon-picker-item {
  display: grid;
  place-items: center;
  min-height: 2.5rem;
  padding: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  background: var(--bg-surface);
  color: var(--text-secondary);
  cursor: pointer;
}

.icon-picker-item :deep(svg) {
  width: 1.25rem;
  height: 1.25rem;
}

.icon-picker-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.icon-picker-item.selected {
  border-color: var(--accent);
  background: var(--accent-subtle);
  color: var(--accent);
}

.icon-picker-empty {
  padding: 1rem 0;
  text-align: center;
  color: var(--text-muted);
  font-size: 0.75rem;
}
</style>
