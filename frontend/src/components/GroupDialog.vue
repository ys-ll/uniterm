<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="isEdit ? t('conn.editGroup') : t('conn.newGroupTitle')"
    width="25rem"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
    @closed="emit('closed')"
  >
    <el-form require-asterisk-position="right" label-position="top" :disabled="saving" @submit.prevent="onConfirm">
      <el-form-item :label="t('conn.groupName')">
        <el-input
          ref="nameInputRef"
          v-model="name"
          :placeholder="t('conn.groupNamePlaceholder')"
          @keyup.enter="onConfirm"
        />
      </el-form-item>
      <el-form-item :label="t('conn.parentGroup')">
        <el-tree-select
          v-model="parentId" filterable
          :data="groupTreeData"
          :render-after-expand="false"
          check-strictly
          clearable
          :placeholder="t('conn.noGroup')"
          style="width:100%"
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
  <IconPickerDialog
    v-model="pickerVisible"
    v-model:color="color"
    :selected="icon || undefined"
    :default-icon="defaultIcon"
    @pick="onPickIcon"
  />
</template>

<script setup lang="ts">
// Shared connection-group dialog for both creating and editing a group.
import { computed, ref, watch, nextTick } from 'vue'
import { useI18n } from '../i18n'
import { useConnectionStore, type GroupTreeNode } from '../stores/connectionStore'
import type { ConnectionGroup } from '../types/session'
import { connectionGroupColor, resolveGroupIcon } from '../utils/connectionTypes'
import { isIconColorKey, type IconColorKey } from '../utils/iconPalette'
import IconPickerDialog from './IconPickerDialog.vue'

const props = defineProps<{
  visible: boolean
  // Omit (or null) to create a new group; pass a group to edit it.
  group?: ConnectionGroup | null
  // Initial parent for a new group (undefined = root).
  parentId?: string
}>()

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'closed'): void
  (e: 'saved', group: ConnectionGroup): void
}>()

const { t } = useI18n()
const connectionStore = useConnectionStore()

interface TreeOption {
  value: string
  label: string
  children?: TreeOption[]
}

const name = ref('')
const parentId = ref<string | undefined>(undefined)
const color = ref<IconColorKey | undefined>(undefined)
const icon = ref('')
const pickerVisible = ref(false)
const saving = ref(false)
const nameInputRef = ref()

const isEdit = computed(() => !!props.group)
const previewIcon = computed(() => resolveGroupIcon({ icon: icon.value }, false))
const defaultIcon = resolveGroupIcon({}, false)
const previewColor = computed(() => connectionGroupColor(color.value))

// A group cannot be moved into itself or any of its descendants.
const blockedIds = computed(() => {
  const blocked = new Set<string>()
  if (!props.group) return blocked
  const add = (id: string) => {
    if (blocked.has(id)) return
    blocked.add(id)
    for (const g of connectionStore.groups) {
      if (g.parentId === id) add(g.id)
    }
  }
  add(props.group.id)
  return blocked
})

const groupTreeData = computed<TreeOption[]>(() => {
  function buildTree(nodes: GroupTreeNode[]): TreeOption[] {
    return nodes
      .filter(node => !blockedIds.value.has(node.group.id))
      .map(node => ({
        value: node.group.id,
        label: node.group.name,
        children: node.children.length > 0 ? buildTree(node.children) : undefined,
      }))
  }
  return [
    { value: '__none__', label: t('conn.noGroup') },
    ...buildTree(connectionStore.groupedConnections.roots),
  ]
})

watch(() => props.visible, (open) => {
  if (!open) return
  const group = props.group
  name.value = group?.name || ''
  const initialParent = group ? group.parentId : props.parentId
  parentId.value = initialParent === '__none__' ? undefined : initialParent
  color.value = group && isIconColorKey(group.color) ? group.color : undefined
  icon.value = group?.icon || ''
  pickerVisible.value = false
  nextTick(() => nameInputRef.value?.focus())
}, { immediate: true })

function onPickIcon(key: string | undefined) {
  icon.value = key || ''
}

function normalizeParent(value: string | undefined): string | undefined {
  if (!value || value === '__none__') return undefined
  return value
}

async function onConfirm() {
  const trimmed = name.value.trim()
  if (!trimmed || saving.value) return
  saving.value = true
  try {
    const parent = normalizeParent(parentId.value)
    const nextColor = color.value
    const nextIcon = icon.value || undefined
    if (props.group) {
      const saved = await connectionStore.editGroup(props.group.id, trimmed, nextColor, nextIcon, parent)
      if (!saved) return
      const updated = connectionStore.groups.find(g => g.id === props.group!.id)
      if (updated) emit('saved', updated)
    } else {
      const created = await connectionStore.addGroup(trimmed, parent, nextColor, nextIcon)
      emit('saved', created)
    }
    emit('update:visible', false)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.group-icon-preview {
  display: grid;
  place-items: center;
  inline-size: var(--el-input-height);
  block-size: var(--el-input-height);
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
