<template>
  <el-dialog append-to-body
    :model-value="visible"
    @update:model-value="(v: boolean) => !v && onCancel()"
    :title="t('importExport.exportTitle')"
    width="min(32rem, 94vw)"
    top="6vh"
  >
    <el-form require-asterisk-position="right" label-position="top">
      <div class="export-options">
        <el-checkbox :disabled="loading" :model-value="allSelected" :indeterminate="hasSelection && !allSelected"
          @change="toggleAll(Boolean($event))">{{ t('input.selectAll') }}</el-checkbox>
        <el-checkbox :disabled="loading || !connectionNodes.length" :model-value="visibleRoots.includes('c')"
          @change="toggleRoot('c', Boolean($event))">{{ t('header.connections') }}</el-checkbox>
        <el-checkbox v-model="quickCommands" :disabled="loading">{{ t('terminal.suggestionQuickCommand') }}</el-checkbox>
        <el-checkbox :disabled="loading || !tunnelNodes.length" :model-value="visibleRoots.includes('t')"
          @change="toggleRoot('t', Boolean($event))">{{ t('settings.tunnels') }}</el-checkbox>
        <el-checkbox :disabled="loading || !identityNodes.length" :model-value="visibleRoots.includes('i')"
          @change="toggleRoot('i', Boolean($event))">{{ t('settings.identities') }}</el-checkbox>
        <el-checkbox :disabled="loading || !chainNodes.length" :model-value="visibleRoots.includes('j')"
          @change="toggleRoot('j', Boolean($event))">{{ t('settings.jumpChains') }}</el-checkbox>
        <el-checkbox :disabled="loading || !proxyNodes.length" :model-value="visibleRoots.includes('p')"
          @change="toggleRoot('p', Boolean($event))">{{ t('settings.proxies') }}</el-checkbox>
      </div>
      <ElTree v-show="nodes.length" ref="tree" class="export-tree" node-key="key" show-checkbox
        :data="nodes" :default-expanded-keys="['c', 't', 'i', 'j', 'p']" @check="updateSelection" />
      <p v-if="missing.length" class="vault-hint">
        {{ t('importExport.requiredConnections') }}
        <el-button link type="primary" @click="includeRequired">{{ t('importExport.selectRequired') }}</el-button>
        <br>{{ missing.map(c => c.label).join(', ') }}
      </p>
      <p v-if="usesInlineCredentials" class="vault-hint">{{ t('importExport.inlineCredentials') }}</p>
      <el-form-item :label="t('importExport.configPassword')">
        <el-input v-model="password" type="password" show-password />
      </el-form-item>
      <el-form-item :label="t('importExport.confirmPassword')">
        <el-input v-model="confirmPassword" type="password" show-password />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="onCancel">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!canExport" :loading="exporting" @click="onExport">{{ t('importExport.export') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElTree } from 'element-plus'
import { useConnectionStore, type GroupTreeNode } from '../stores/connectionStore'
import type { ConnectionConfig } from '../types/session'
import type { Proxy } from '../types/proxy'
import type { Identity } from '../types/identity'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { LoadIdentities, LoadProxies, LoadTunnels, ExportConnections, ExportConnectionsData, SaveFileDialogFiltered } from '../../bindings/github.com/ys-ll/uniterm/app'
import { androidSaveAvailable, finishAndroidSave, stageAndroidSave } from '../utils/androidSave'
import { isWebServerMode, saveBase64FileInBrowser } from '../services/webSftpBridge'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void; (e: 'done'): void }>()

const { t } = useI18n()
const connections = useConnectionStore()
const tree = ref<InstanceType<typeof ElTree>>()
const checked = ref<string[]>([])
const visibleRoots = ref<string[]>([])
const loading = ref(false)
const chainNodes = computed<ExportNode[]>(() => connections.jumpChains.map(c => ({ key: 'j:' + c.id, label: c.name })))
const proxyNodes = ref<ExportNode[]>([])
const tunnelNodes = ref<ExportNode[]>([])
const identityNodes = ref<ExportNode[]>([])
const tunnelHosts = new Map<string, string>()
const quickCommands = ref(false)

interface ExportNode { key: string; label: string; children?: ExportNode[] }

function connectionNode(c: ConnectionConfig): ExportNode {
  const host = c.host && c.host !== c.name ? ' · ' + c.host : ''
  return { key: 'c:' + c.id, label: (c.name || c.type) + host }
}

function groupNode(node: GroupTreeNode): ExportNode {
  return {
    key: 'cg:' + node.group.id,
    label: node.group.name,
    children: [...node.children.map(groupNode), ...node.connections.map(connectionNode)],
  }
}

const connectionNodes = computed(() => {
  const { roots, ungrouped } = connections.groupedConnections
  return [...roots.map(groupNode), ...ungrouped.map(connectionNode)]
})

const roots = computed(() => [
  { key: 'c', label: t('header.connections'), children: connectionNodes.value },
  { key: 't', label: t('settings.tunnels'), children: tunnelNodes.value },
  { key: 'j', label: t('settings.jumpChains'), children: chainNodes.value },
  { key: 'p', label: t('settings.proxies'), children: proxyNodes.value },
  { key: 'i', label: t('settings.identities'), children: identityNodes.value },
].filter(root => root.children.length))
const nodes = computed(() => roots.value.filter(root => visibleRoots.value.includes(root.key)))

function updateSelection() {
  checked.value = (tree.value?.getCheckedKeys() || []).map(String)
}

function setKeys(keys: string[]) {
  checked.value = keys
  if (tree.value) {
    tree.value.setCheckedKeys(keys)
    updateSelection()
  }
}

// A category may be revealed after the dialog's lazy tree has mounted.
watch([tree, nodes], () => setKeys(checked.value), { flush: 'post' })

function toggleRoot(key: string, enabled: boolean) {
  if (enabled) {
    visibleRoots.value.push(key)
    if (key !== 'c') checked.value.push(key)
  } else {
    visibleRoots.value = visibleRoots.value.filter(k => k !== key)
    checked.value = checked.value.filter(k => !k.startsWith(key))
  }
}

function toggleAll(value: boolean) {
  quickCommands.value = value
  visibleRoots.value = value ? roots.value.map(root => root.key) : []
  checked.value = [...visibleRoots.value]
}

function ids(prefix: string) {
  return checked.value.filter(key => key.startsWith(prefix)).map(key => key.slice(prefix.length))
}

const connectionIds = computed(() => ids('c:'))
const selected = computed(() => new Set(connectionIds.value))
const usesInlineCredentials = computed(() => {
  const identities = new Set(ids('i:'))
  const chains = new Set(ids('j:'))
  const hops = connections.jumpChains.filter(c => chains.has(c.id)).flatMap(c => c.hops)
  return [...hops, ...connections.connections.filter(c => selected.value.has(c.id))].some(c => c.authType === 'identity' &&
    !identities.has(c.identityId || ''))
})
const allSelected = computed(() => quickCommands.value && roots.value.every(root => checked.value.includes(root.key)))
const hasSelection = computed(() => quickCommands.value || checked.value.length > 0)
const missing = computed(() => {
  const byId = new Map(connections.connections.map(c => [c.id, c]))
  const required = new Set(connectionIds.value)
  const network = new Set<string>()
  for (const id of ids('t:')) {
    const host = tunnelHosts.get(id)
    if (host) required.add(host)
  }
  // Set iteration visits newly added jump hosts and terminates even for cycles.
  for (const id of required) {
    const c = byId.get(id)
    if (c?.tunnelSSHConnId?.startsWith('jumpchain-')) network.add('j:' + c.tunnelSSHConnId)
    else if (c?.tunnelSSHConnId) required.add(c.tunnelSSHConnId)
    if (c?.proxyId && c.proxyId !== 'system') network.add('p:' + c.proxyId)
    if (c?.containerSSHConnId) required.add(c.containerSSHConnId)
    for (const member of c?.workspaceMembers || []) {
      if (member.connectionId) required.add(member.connectionId)
    }
  }
  const hosts = connections.connections.filter(c => required.has(c.id) && !selected.value.has(c.id)).map(connectionNode)
  const resources = [...chainNodes.value, ...proxyNodes.value].filter(n => network.has(n.key) && !checked.value.includes(n.key))
  return [...hosts, ...resources]
})
const canExport = computed(() => !loading.value && hasSelection.value && !missing.value.length)

function includeRequired() {
  const keys = missing.value.map(n => n.key)
  const roots = new Set([...visibleRoots.value, ...keys.map(k => k[0])])
  if (roots.size === visibleRoots.value.length) setKeys([...checked.value, ...keys])
  else {
    checked.value = [...checked.value, ...keys]
    visibleRoots.value = [...roots]
  }
}

const password = ref('')
const confirmPassword = ref('')
const exporting = ref(false)

watch(() => props.visible, async (visible, _, onCleanup) => {
  if (!visible) return
  let stale = false
  onCleanup(() => { stale = true })
  password.value = ''
  confirmPassword.value = ''
  loading.value = true
  toggleAll(false)
  proxyNodes.value = []
  tunnelNodes.value = []
  identityNodes.value = []
  tunnelHosts.clear()
  try {
    const [ts, vault, proxies] = await Promise.all([LoadTunnels(), LoadIdentities(), LoadProxies()])
    if (stale) return
    proxyNodes.value = (proxies.proxies || []).map((p: Proxy) => ({ key: 'p:' + p.id, label: p.name || p.host }))
    const groups = new Map<string, ExportNode>()
    for (const group of ts.groups || []) {
      groups.set(group.id, { key: 'tg:' + group.id, label: group.name, children: [] })
    }
    const ungrouped: ExportNode[] = []
    for (const tunnel of ts.tunnels || []) {
      tunnelHosts.set(tunnel.id, tunnel.sshConnId)
      const children = groups.get(tunnel.groupId || '')?.children || ungrouped
      children.push({ key: 't:' + tunnel.id, label: tunnel.name || tunnel.mode })
    }
    tunnelNodes.value = [...groups.values(), ...ungrouped]
    identityNodes.value = (vault.identities || []).map((id: Identity) => ({
      key: 'i:' + id.id, label: [id.name, id.username].filter(Boolean).join(' · ') || id.id,
    }))
    toggleAll(true)
  } catch (e: any) {
    if (!stale) msg.error(e?.message || String(e))
  } finally {
    if (!stale) loading.value = false
  }
}, { immediate: true })

function onCancel() { emit('update:visible', false) }

async function onExport() {
  if (!canExport.value) return
  const options = {
    jumpChainIds: ids('j:'), proxyIds: ids('p:'),
    connectionIds: connectionIds.value, groupIds: ids('cg:'),
    identityIds: ids('i:'), quickCommands: quickCommands.value,
    tunnelIds: ids('t:'), tunnelGroupIds: ids('tg:'),
  }
  if (!password.value) { msg.error(t('importExport.configPassword')); return }
  if (password.value !== confirmPassword.value) { msg.error(t('importExport.passwordMismatch')); return }
  // Android has no save dialog — stage the export in the sandbox and hand it
  // to the system "save to" picker (see androidSave.ts).
  const viaAndroid = androidSaveAvailable()
  exporting.value = true
  try {
    if (!viaAndroid && await isWebServerMode()) {
      // Web-server mode: no native save dialog exists — render the .utm in
      // memory and hand it to the browser's download manager instead.
      const b64 = await ExportConnectionsData(password.value, options)
      saveBase64FileInBrowser('uniterm-connections.utm', 'application/octet-stream', b64)
      msg.success(t('importExport.exported'))
      emit('done')
      emit('update:visible', false)
      return
    }
    let dest: string
    if (viaAndroid) {
      dest = await stageAndroidSave('uniterm-connections.utm')
    } else {
      dest = await SaveFileDialogFiltered(t('importExport.exportTitle'), 'uniterm-connections.utm', 'uniTerm (*.utm)', '*.utm')
      if (!dest) return
    }
    await ExportConnections(dest, password.value, options)
    if (viaAndroid) {
      const outcome = await finishAndroidSave(dest, 'uniterm-connections.utm', 'application/octet-stream')
      if (outcome !== 'saved') return
    }
    msg.success(t('importExport.exported'))
    emit('done')
    emit('update:visible', false)
  } catch (e: any) {
    msg.error(e?.message || String(e))
  } finally {
    exporting.value = false
  }
}
</script>

<style scoped>
.export-options {
  display: flex;
  flex-wrap: wrap;
  column-gap: 1rem;
  margin-bottom: 0.75rem;
}
.export-options .el-checkbox {
  margin-right: 0;
}
.export-tree {
  max-height: 28vh;
  overflow: auto;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
  margin-bottom: 0.75rem;
}
.vault-hint {
  max-height: 12vh;
  overflow: auto;
  color: var(--el-text-color-secondary);
  font-size: var(--el-font-size-small);
  margin: 0 0 1rem;
}
</style>
