<template>
  <el-button type="primary" @click="open(null)">{{ t('settings.addJumpChain') }}</el-button>
  <el-table :data="store.jumpChains" size="small" style="margin-top: .75rem">
    <el-table-column prop="name" :label="t('conn.name')" />
    <el-table-column :label="t('conn.jumpChain')" show-overflow-tooltip>
      <template #default="{ row }">{{ route(row) }}</template>
    </el-table-column>
    <el-table-column :label="t('common.actions')" :width="uiPx(160)">
      <template #default="{ row }">
        <el-button size="small" @click="open(row)">{{ t('common.edit') }}</el-button>
        <el-popconfirm :title="t('common.delete') + ' ' + row.name + '?'" @confirm="remove(row)">
          <template #reference>
            <el-button size="small" type="danger" :disabled="!!users(row)" :title="users(row)">{{ t('common.delete') }}</el-button>
          </template>
        </el-popconfirm>
      </template>
    </el-table-column>
  </el-table>
  <JumpChainEditDialog v-model:visible="visible" :chain="editing" />
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElPopconfirm } from 'element-plus'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import type { JumpChain } from '../types/session'
import { uiPx } from '../utils/uiScale'
import JumpChainEditDialog from './JumpChainEditDialog.vue'

const { t } = useI18n()
const store = useConnectionStore()
const editing = ref<JumpChain | null>(null)
const visible = ref(false)
function open(chain: JumpChain | null) {
  editing.value = chain
  visible.value = true
}
function route(chain: JumpChain) {
  return chain.hops.map(h => h.host + ':' + h.port).join(' → ')
}
function users(chain: JumpChain) {
  return store.connections.filter(c => c.tunnelSSHConnId === chain.id).map(c => c.name || c.id).join(', ')
}
function remove(chain: JumpChain) {
  if (!users(chain)) return store.saveJumpChains(store.jumpChains.filter(c => c.id !== chain.id))
}
</script>
