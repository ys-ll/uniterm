<template>
  <el-dialog append-to-body destroy-on-close :model-value="visible" :close-on-click-modal="false" width="min(39rem, 94vw)" top="6vh"
    :title="chain ? t('common.edit') + ' · ' + t('conn.jumpChain') : t('settings.addJumpChain')"
    @update:model-value="emit('update:visible', $event)">
    <el-form label-position="top" require-asterisk-position="right" @submit.prevent>
      <el-form-item :label="t('conn.name')" required>
        <el-input v-model="name" :placeholder="t('conn.namePlaceholder')" />
      </el-form-item>
      <div ref="list" class="hops">
        <section v-for="(hop, i) in hops" :key="hop.id" @dragover.prevent @drop.prevent="move(dragIndex, i)">
          <header>
            <span draggable="true" @dragstart="dragIndex = i" @dragend="dragIndex = -1">
              <GripVertical :size="16" aria-hidden="true" />
              {{ i + 1 }} · {{ hop.host || t('conn.host') }}:{{ hop.port }}
            </span>
            <el-button text size="small" :disabled="i === 0" :title="t('startTab.moveUp')"
              :aria-label="t('startTab.moveUp')" @click="move(i, i-1)">
              <ChevronUp :size="16" />
            </el-button>
            <el-button text size="small" :disabled="i === hops.length-1" :title="t('startTab.moveDown')"
              :aria-label="t('startTab.moveDown')" @click="move(i, i+1)">
              <ChevronDown :size="16" />
            </el-button>
            <el-button text size="small" type="danger" :disabled="hops.length === 1" :title="t('common.delete')"
              :aria-label="t('common.delete')" @click="hops.splice(i, 1)">
              <Trash2 :size="16" />
            </el-button>
          </header>
          <div class="fields">
            <el-form-item :label="t('conn.host')" required><el-input v-model="hop.host" :placeholder="t('conn.hostPlaceholder')" /></el-form-item>
            <el-form-item :label="t('conn.port')" required>
              <el-input-number v-model="hop.port" :min="1" :max="65535" :precision="0" controls-position="right" />
            </el-form-item>
          </div>
          <el-form-item :label="t('conn.authType')">
            <el-radio-group v-model="hop.authType" @change="resetAuth(hop)">
              <el-radio-button value="identity">{{ t('conn.identity') }}</el-radio-button>
              <el-radio-button value="password">{{ t('conn.password') }}</el-radio-button>
              <el-radio-button v-if="!web" value="key">{{ t('conn.keyPath') }}</el-radio-button>
              <el-radio-button value="keyText">{{ t('conn.keyText') }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <div v-if="hop.authType === 'identity'" class="field-row">
            <el-form-item :label="t('conn.identity')" required>
              <el-select :model-value="hop.identityId" filterable @change="selectIdentity(hop, $event)">
                <el-option value="__new__" :label="'+ ' + t('conn.newIdentity')" />
                <el-option v-for="id in identities.identities" :key="id.id" :value="id.id"
                  :label="id.name + ' (' + id.username + ')'" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('conn.identityUserOverride')">
              <el-input v-model="hop.user" :placeholder="t('conn.identityUserOverrideHint')" />
            </el-form-item>
          </div>
          <div v-else class="field-row">
            <el-form-item :label="t('conn.user')" required>
              <el-input v-model="hop.user" :placeholder="t('conn.userPlaceholder')" />
            </el-form-item>
            <el-form-item v-if="hop.authType === 'password'" :label="t('conn.password')" required>
              <el-input v-model="hop.password" type="password" show-password autocomplete="new-password" />
            </el-form-item>
          </div>
          <SSHKeyFields v-if="hop.authType === 'key' || hop.authType === 'keyText'" :form="hop" :web-server-mode="web" />
        </section>
      </div>
      <el-button style="margin-top: .75rem" @click="addHop">+ {{ t('settings.addHop') }}</el-button>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!valid" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
  <IdentityEditDialog v-model:visible="identityVisible" :identity="null" @saved="onIdentitySaved" />
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick } from 'vue'
import { ChevronUp, ChevronDown, GripVertical, Trash2 } from '@lucide/vue'
import SSHKeyFields from './SSHKeyFields.vue'
import IdentityEditDialog from './IdentityEditDialog.vue'
import { useI18n } from '../i18n'
import { useConnectionStore } from '../stores/connectionStore'
import { useIdentityStore } from '../stores/identityStore'
import { isWebServerMode } from '../services/webSftpBridge'
import type { ConnectionConfig, JumpChain } from '../types/session'

const props = defineProps<{ visible: boolean; chain: JumpChain | null }>()
const emit = defineEmits<{ 'update:visible': [boolean]; saved: [JumpChain] }>()
const { t } = useI18n()
const store = useConnectionStore()
const identities = useIdentityStore()
const name = ref('')
const hops = ref<ConnectionConfig[]>([])
const saving = ref(false)
const list = ref<HTMLElement>()
async function addHop() {
  hops.value.push(newHop())
  await nextTick()
  if (list.value) list.value.scrollTop = list.value.scrollHeight
}
const dragIndex = ref(-1)
const web = ref(true)
const identityVisible = ref(false)
const identityHop = ref<ConnectionConfig>()
function selectIdentity(hop: ConnectionConfig, id: string) {
  if (id !== '__new__') {
    hop.identityId = id
    return
  }
  identityHop.value = hop
  identityVisible.value = true
}
function onIdentitySaved(identity: { id: string }) {
  if (identityHop.value) identityHop.value.identityId = identity.id
}
const newId = () => Date.now() + '-' + Math.random().toString(36).slice(2)
function newHop(): ConnectionConfig {
  return { id: newId(), name: '', type: 'ssh', host: '', port: 22, user: '', authType: 'password' }
}
watch(() => props.visible, visible => {
  if (!visible) return
  name.value = props.chain?.name ?? ''
  hops.value = props.chain?.hops.map(h => ({ ...h })) ?? [newHop()]
  isWebServerMode().then(v => { web.value = v })
})
function resetAuth(h: ConnectionConfig) {
  h.user = ''
  delete h.password
  delete h.identityId
  delete h.keyPath
  delete h.keyContent
}
function move(from: number, to: number) {
  if (from < 0 || from === to) return
  hops.value.splice(to, 0, ...hops.value.splice(from, 1))
  dragIndex.value = -1
}
const valid = computed(() => name.value.trim() && hops.value.length && hops.value.every(h => {
  if (!h.host.trim() || !Number.isInteger(h.port) || h.port < 1 || h.port > 65535) return false
  if (h.authType === 'identity') return identities.identities.some(id => id.id === h.identityId)
  if (!h.user.trim()) return false
  if (h.authType === 'key') return !web.value && h.keyPath?.trim()
  if (h.authType === 'keyText') return h.keyContent?.trim()
  return h.authType === 'password' && h.password
}))
async function save() {
  if (!valid.value || saving.value) return
  const chain: JumpChain = {
    id: props.chain?.id ?? 'jumpchain-' + newId(), name: name.value.trim(),
    hops: hops.value.map(h => ({ ...h, host: h.host.trim(), user: h.user.trim() })),
  }
  const next = props.chain ? store.jumpChains.map(c => c.id === chain.id ? chain : c) : [...store.jumpChains, chain]
  saving.value = true
  const ok = await store.saveJumpChains(next)
  saving.value = false
  if (!ok) return
  emit('saved', chain)
  emit('update:visible', false)
}
</script>

<style scoped>
.hops { max-height: 48vh; overflow: auto; }
section { padding: .8rem; border: 1px solid var(--el-border-color); border-radius: .5rem; }
section + section { margin-top: .75rem; }
header { display: flex; align-items: center; margin-bottom: .75rem; }
header span { flex: 1; cursor: grab; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
header span svg { vertical-align: middle; color: var(--el-text-color-secondary); }
header .el-button { margin: 0; width: 1.75rem; height: 1.75rem; padding: 0; }
.fields { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 0 .75rem; }
section :deep(.el-form-item) { margin-bottom: .6rem; }
section :deep(.el-input-number) { width: 100%; }
</style>
