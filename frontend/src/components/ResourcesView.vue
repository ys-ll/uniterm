<template>
  <div class="resources">
    <div class="toolbar">
      <slot name="toggle" />
      <el-input v-model="filter" size="small" clearable :placeholder="t('k8s.filter')" />
      <ContainerNamespace :tab-id="tabId" />
      <el-button size="small" @click="openCreate">{{ t('container.createDialog.create') }}</el-button>
      <el-button size="small" :icon="RefreshCw" :loading="session.pending[kind]"
        :title="t('common.refresh')" @click="refreshAll" />
    </div>
    <el-alert v-if="session.errors[kind]" :title="session.errors[kind]" type="error" :closable="false" />
    <el-alert v-if="linksError" :title="linksError" type="warning" :closable="false" />
    <ContainerBatchBar :batch="batch" />
    <el-table v-loading="session.pending[kind] && !rows.length" :data="rows" size="small" border
      height="100%" class="k8s-list-table" row-key="name" @row-click="inspect">
      <ContainerSelectionColumn :batch="batch" />
      <el-table-column prop="name" :label="t('container.colName')" sortable min-width="180" show-overflow-tooltip />
      <el-table-column v-if="network" prop="id" label="ID" width="124" show-overflow-tooltip />
      <el-table-column prop="driver" :label="t('monitor.device.driver')" sortable min-width="105" />
      <el-table-column v-if="network && session.network.some(r => r.scope)" prop="scope" :label="t('container.scope')" min-width="100" />
      <el-table-column v-if="!network" prop="mountpoint" :label="t('monitor.disk.mountPoint')" min-width="220" show-overflow-tooltip />
      <el-table-column v-if="session[kind].some(r => r.createdAt)" prop="createdAt" :label="t('container.colCreated')" sortable min-width="148" show-overflow-tooltip />
      <el-table-column v-if="!network" :label="t('container.colRelated')" :width="uiPx(90)" align="center">
        <template #default="{ row }">
          <ContainerRelatedCount kind="volume" :name="row.name"
            :rows="relations ? relations.get(row.name) || [] : undefined"
            @open="$emit('view-related', $event)" />
        </template>
      </el-table-column>
      <el-table-column fixed="right" :label="t('common.actions')" :width="uiPx(78)" class-name="k8s-action-cell">
        <template #default="{ row }">
          <button type="button" class="btn btn-ghost btn-icon btn-sm" :title="t('container.detail')"
            :aria-label="t('container.detail')" @click.stop="inspect(row)">
            <Info :size="14" />
          </button>
          <button type="button" class="btn btn-ghost btn-icon btn-sm danger" :title="t('common.delete')"
            :aria-label="t('common.delete')" :disabled="busy || row.protected" @click.stop="remove(row)">
            <Trash2 :size="14" />
          </button>
        </template>
      </el-table-column>
    </el-table>
    <el-dialog v-model="creating" append-to-body width="min(26rem, 94vw)" :title="t(network ? 'container.networks' : 'container.volumes')">
      <el-form label-position="top" @submit.prevent="create">
        <el-form-item required :label="t('container.colName')"><el-input v-model.trim="name" /></el-form-item>
        <template v-if="network && session.caps?.ipam">
          <el-form-item :label="t('container.subnet')"><el-input v-model.trim="subnet" placeholder="172.28.0.0/16" /></el-form-item>
          <el-form-item :label="t('container.fGateway')"><el-input v-model.trim="gateway" placeholder="172.28.0.1" /></el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="creating = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="busy" :disabled="!name" @click="create">{{ t('container.createDialog.create') }}</el-button>
      </template>
    </el-dialog>
    <ContainerDetailDrawer :mode="showDetail ? 'detail' : null" :tab-id="tabId" :target="null"
      :resource="{ name: selected, raw: detail, loading: inspecting, error: detailError, sections }"
      @close="showDetail = false">
      <div v-if="network && session.caps?.networkAttach" class="toolbar">
        <el-select v-model="target" filterable :placeholder="t('container.containers')">
          <el-option v-for="item in session.containers" :key="item.id" :value="item.id" :label="item.name" />
        </el-select>
        <el-button :disabled="busy || !target" @click="attach('connect')">{{ t('conn.connect') }}</el-button>
        <el-button :disabled="busy || !target" @click="attach('disconnect')">{{ t('x11.tab.disconnect') }}</el-button>
      </div>
    </ContainerDetailDrawer>
  </div>
</template>

<script setup lang="ts">
import ContainerBatchBar from './ContainerBatchBar.vue'
import ContainerSelectionColumn from './ContainerSelectionColumn.vue'
import { useContainerBatch } from '../composables/useContainerBatch'
import ContainerRelatedCount from './ContainerRelatedCount.vue'
import { volumeRelations, type RelatedFilter } from '../utils/containerRelations'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import ContainerDetailDrawer from './ContainerDetailDrawer.vue'
import { uiPx } from '../utils/uiScale'
import { Info, RefreshCw, Trash2 } from '@lucide/vue'
import ContainerNamespace from './ContainerNamespace.vue'
import { useI18n } from '../i18n'
import { useContainerStore, type ContainerSession } from '../stores/containerStore'
import { changeResource, inspectResource, volumeLinks } from '../services/containerClient'
import type { ContainerResource, ResourceKind, ResourceChange } from '../types/container'

const props = defineProps<{ session: ContainerSession; tabId: string; kind: ResourceKind }>()
defineEmits<{ (e: 'view-related', filter: RelatedFilter): void }>()
const { t } = useI18n()
const store = useContainerStore()
const network = props.kind === 'network'
const namespace = props.session.namespace
const filter = ref('')
const rows = computed(() => props.session[props.kind].filter(row =>
  [row.name, row.driver, row.id, row.mountpoint].some(v => v?.toLowerCase().includes(filter.value.trim().toLowerCase()))))
const creating = ref(false)
const busy = ref(false)
const batch = useContainerBatch(props.tabId, props.kind, () => rows.value)
const name = ref('')
const subnet = ref('')
const gateway = ref('')
const target = ref('')
const selected = ref('')
const showDetail = ref(false)
const inspecting = ref(false)
const detail = ref('')
const detailError = ref('')
const members = ref<{ name: string; ip: string }[]>([])
const metadata = ref<Record<string, any>>({})
const sections = computed(() => {
  const row = props.session[props.kind].find(r => r.name === selected.value)
  const m = metadata.value
  const fields: [string, string][] = []
  function field(label: string, value: unknown) {
    if (value) fields.push([t(label), String(value)])
  }
  field('container.fName', selected.value)
  field('container.fId', m.Id || m.ID || m.id || row?.id)
  field('monitor.device.driver', m.Driver || m.driver || m.plugins?.[0]?.type || row?.driver)
  field('container.fCreated', m.CreatedAt || m.Created || m.created || row?.createdAt)
  if (network) {
    field('container.scope', m.Scope || m.scope || row?.scope)
    const ranges = m.IPAM?.Config ?? m.subnets ?? m.plugins?.[0]?.ipam?.ranges?.flat()
    if (Array.isArray(ranges)) {
      field('container.subnet', ranges.map(r => r?.Subnet || r?.subnet).filter(Boolean).join('\n'))
      field('container.fGateway', ranges.map(r => r?.Gateway || r?.gateway).filter(Boolean).join('\n'))
    }
  } else {
    field('monitor.disk.mountPoint', m.Mountpoint || m.MountPoint || m.mountpoint || row?.mountpoint)
  }
  const result = [{ label: t('container.secOverview'), fields }]
  if (members.value.length) {
    result.push({ label: t('container.colRelated'), fields: members.value.map(v => [v.name, v.ip === '—' ? '' : v.ip]) })
  }
  return result
})
const reload = (force = false) => store.loadResources(props.tabId, props.kind, force)
function refreshAll() {
  void store.refresh(props.tabId)
  void reload()
}
const mounted = ref(false)
onMounted(() => {
  refreshAll()
  mounted.value = true
})

const linksError = ref('')
const relations = shallowRef<ReturnType<typeof volumeRelations>>()
if (!network) {
  watch(() => [mounted.value, props.session.containers, props.session.volume, props.session.pending.containers,
    props.session.pending.volume, props.session.errors.containers, props.session.errors.volume], async (_, __, invalidate) => {
    let active = true
    invalidate(() => { active = false })
    const s = props.session
    relations.value = undefined
    linksError.value = s.errors.containers || ''
    if (s.pending.containers || s.pending.volume || s.errors.containers || s.errors.volume || !s.volume.length) return
    try {
      const ids = s.containers.map(c => c.id)
      const links = ids.length ? await volumeLinks(s.connId, namespace, ids) : []
      if (active) relations.value = volumeRelations(s.containers, s.volume, links)
    } catch (e: any) {
      if (active) linksError.value = e?.message || String(e)
    }
  }, { flush: 'post' })
}

function openCreate() {
  name.value = subnet.value = gateway.value = ''
  creating.value = true
}

async function change(options: Omit<ResourceChange, 'kind' | 'namespace'>) {
  if (busy.value || props.session.namespace !== namespace) return false
  busy.value = true
  try {
    await changeResource(props.session.connId, { ...options, kind: props.kind, namespace })
    await reload(true)
    return true
  } catch (e: any) {
    ElMessage.error(e?.message || String(e))
    return false
  } finally {
    busy.value = false
  }
}

async function create() {
  if (name.value && await change({ action: 'create', name: name.value, subnet: subnet.value, gateway: gateway.value })) {
    creating.value = false
  }
}

async function remove(row: ContainerResource) {
  const message = t(network ? 'container.removeNetwork' : 'container.removeVolume', { name: row.name })
  if (await ElMessageBox.confirm(message, t('common.delete'), { type: 'warning' }).catch(() => false)) {
    await change({ action: 'rm', name: row.name })
  }
}

async function attach(action: 'connect' | 'disconnect') {
  const name = selected.value
  const container = target.value
  if (action === 'disconnect' && !await ElMessageBox.confirm(
    t('container.detachConfirm', { name, container: props.session.containers.find(c => c.id === container)?.name || container }),
    t('x11.tab.disconnect'), { type: 'warning' }).catch(() => false)) return
  if (await change({ action, name, container }) && selected.value === name) await inspect({ name })
}

// nerdctl lists host/none as special modes without corresponding CNI configurations.
function pseudo(row: { name: string }) {
  return network && props.session.caps?.networkModes && ['host', 'none'].includes(row.name)
}
let generation = 0
async function inspect({ name }: { name: string }) {
  const id = ++generation
  selected.value = name
  detail.value = detailError.value = target.value = ''
  members.value = []
  metadata.value = {}
  showDetail.value = true
  inspecting.value = !pseudo({ name })
  if (!inspecting.value) {
    detail.value = JSON.stringify(props.session.network.find(r => r.name === name)) || ''
    return
  }
  try {
    const { raw, related, relatedError } = await inspectResource(props.session.connId, props.kind, name)
    if (id !== generation) return
    detail.value = raw
    detailError.value = relatedError
    members.value = (related ?? []).map((name: string) => ({ name, ip: '—' }))
    let data
    try { data = JSON.parse(raw) } catch { return }
    const obj = Array.isArray(data) ? data[0] : data
    metadata.value = obj ?? {}
    const containers = obj?.Containers ?? obj?.containers
    if (network && containers && Object.keys(containers).length) {
      members.value = Object.entries(containers).map(([key, v]: [string, any]) => ({
        name: v?.Name || v?.name || key, ip: v?.IPv4Address || v?.IPv6Address || v?.ip || '—',
      }))
    }
  } catch (e: any) {
    if (id === generation) detailError.value = e?.message || String(e)
  } finally {
    if (id === generation) inspecting.value = false
  }
}
</script>

<style scoped>
.resources { overflow: hidden; flex: 1; display: flex; flex-direction: column; min-height: 0; }
.toolbar { display: flex; align-items: center; gap: .5rem; padding: .5rem; }
.toolbar .el-input { max-width: 15rem; margin-right: auto; }
.toolbar .el-button { margin: 0; }
.el-table { flex: 1; min-height: 0; }
.resources :deep(.el-table__row) { cursor: pointer; }
.k8s-list-table :deep(.k8s-action-cell .cell) {
  display: flex;
  align-items: center;
  gap: .25rem;
  padding: 0 .25rem;
  white-space: nowrap;
}
.k8s-list-table { border-radius: 0; border-left: none; border-right: none; }
.k8s-list-table::before, .k8s-list-table::after { display: none; }
</style>
