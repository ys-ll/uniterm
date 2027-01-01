<template>
  <el-select v-if="session?.caps?.namespaces" :model-value="session.namespace" :disabled="session.switching || session.batchBusy"
    size="small" style="width: 8.75rem" filterable allow-create @change="change">
    <el-option v-for="ns in options" :key="ns" :label="ns" :value="ns" />
  </el-select>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useContainerStore } from '../stores/containerStore'

const props = defineProps<{ tabId: string }>()
const store = useContainerStore()
const session = computed(() => store.sessions[props.tabId])
const options = computed(() => {
  const s = session.value
  return s ? [...new Set([...s.namespaces, s.namespace, 'default'])] : []
})

async function change(ns: string) {
  try {
    await store.setNamespace(props.tabId, ns)
  } catch (e: any) {
    ElMessage.error(e?.message || String(e))
  }
}
</script>
