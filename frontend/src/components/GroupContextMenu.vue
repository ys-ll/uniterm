<template>
  <Menu ref="menuRef" v-model:visible="visible">
    <MenuItem iconic :icon="FolderPlus" @click="close(); emit('newGroup')">{{ t('conn.newGroupTitle') }}</MenuItem>
    <MenuItem iconic :icon="Plus" @click="close(); emit('newConnection')">{{ t('sidebar.newConnection') }}</MenuItem>
    <MenuItem iconic :icon="LayoutDashboard" @click="onNewWorkspace">{{ t('workspace.newWorkspace') }}</MenuItem>
    <!-- Sort actions in a flyout: one-shot reorders that persist as the manual
         drag order. The virtual (No Group) pseudo-group's "this directory" is
         the ungrouped connection list. -->
    <MenuDivider />
    <MenuSubmenu :label="t('sidebar.sort')" :icon="ArrowDownAZ">
      <MenuItem iconic :icon="ArrowDownAZ" @click="close(); emit('sortGroup')">{{ t('sidebar.sortGroup') }}</MenuItem>
      <MenuItem iconic :icon="ListTree" @click="close(); emit('sortAll')">{{ t('sidebar.sortAll') }}</MenuItem>
    </MenuSubmenu>
    <!-- The virtual (No Group) / ungrouped pseudo-group is not a real group:
         rename / move / delete make no sense for it. -->
    <template v-if="!isVirtual">
      <MenuDivider />
      <MenuItem iconic :icon="Pencil" @click="openEdit">{{ t('sidebar.edit') }}</MenuItem>
      <MenuItem iconic :icon="SquarePen" @click="close(); emit('rename')">{{ t('common.rename') }}</MenuItem>
      <MenuDivider />
      <MenuItem iconic :icon="FolderInput" @click="close(); emit('changeParent')">{{ t('conn.moveTo') }}</MenuItem>
      <MenuDivider />
      <MenuItem iconic :icon="Trash2" class="danger" @click="close(); emit('deleteGroup')">{{ t('conn.deleteGroup') }}</MenuItem>
    </template>
  </Menu>
  <EditGroupDialog
    v-if="editingGroup"
    v-model:visible="editVisible"
    :group="editingGroup"
    @closed="editingGroup = null"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { FolderPlus, Plus, LayoutDashboard, ArrowDownAZ, ListTree, Pencil, SquarePen, FolderInput, Trash2 } from '@lucide/vue'
import Menu from './Menu.vue'
import MenuItem from './MenuItem.vue'
import MenuDivider from './MenuDivider.vue'
import MenuSubmenu from './MenuSubmenu.vue'
import EditGroupDialog from './EditGroupDialog.vue'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import type { ConnectionGroup } from '../types/session'
import { createEmptyWorkspaceRecord } from '../composables/savedWorkspace'
import { openWorkspaceNameDialog } from '../composables/workspaceNameDialog'

const props = defineProps<{
  group: { id: string; name: string } | null
  visible: boolean
}>()

const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
  (e: 'newGroup'): void
  (e: 'newConnection'): void
  (e: 'sortGroup'): void
  (e: 'sortAll'): void
  (e: 'rename'): void
  (e: 'changeParent'): void
  (e: 'deleteGroup'): void
}>()

const { t } = useI18n()
const connectionStore = useConnectionStore()
const editingGroup = ref<ConnectionGroup | null>(null)
const editVisible = ref(false)

function openEdit() {
  const group = connectionStore.groups.find(group => group.id === props.group?.id)
  close()
  if (group) {
    editingGroup.value = group
    editVisible.value = true
  }
}

const menuRef = ref<InstanceType<typeof Menu> | null>(null)
defineExpose({ openAt: (x: number, y: number, data?: unknown) => menuRef.value?.openAt(x, y, data) })

const visible = computed({
  get: () => props.visible,
  set: v => emit('update:visible', v),
})

const isVirtual = computed(() => !props.group || props.group.id === '__ungrouped__')

function close() {
  emit('update:visible', false)
}

// 新建工作区 in this group: shared name + group dialog, then create an empty
// saved-workspace record (opened later as an empty workspace tab). Handled
// internally so every host of this menu (sidebar / start page) gets it.
async function onNewWorkspace() {
  close()
  const groupId = (!props.group || props.group.id === '__ungrouped__') ? undefined : props.group.id
  const result = await openWorkspaceNameDialog({
    title: t('workspace.newWorkspace'),
    initialGroupId: groupId
  })
  if (!result) return
  await createEmptyWorkspaceRecord(result.name, result.groupId)
}
</script>
