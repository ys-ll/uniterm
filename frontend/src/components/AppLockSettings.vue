<template>
  <div class="lock-options">
    <SettingGroup>
      <SettingCard :title="t('appLock.mode')">
        <el-select popper-class="mode-select-popper" :model-value="active.mode" :disabled="!!pending" @change="selectMode" :aria-label="t('appLock.mode')" class="lock-input">
          <el-option value="off" :label="t('appLock.off')" />
          <el-option value="master" :disabled="!hasMaster" :label="t('unlock.password')">
            {{ t('unlock.password') }}<span class="mode-option-desc">{{ t('appLock.masterHint') }}</span>
          </el-option>
          <el-option value="independent" :label="t('appLock.independent')" />
        </el-select>
      </SettingCard>
      <SettingCard v-if="active.mode === 'independent'" :title="t('appLock.password')">
        <div class="password-actions">
          <el-button size="small" :disabled="!!pending" @click="openDialog({ ...active }, true)">{{ t('appLock.change') }}</el-button>
          <el-button size="small" :disabled="!!pending" type="danger" plain @click="selectMode('off')">{{ t('appLock.delete') }}</el-button>
        </div>
      </SettingCard>
    </SettingGroup>
    <SettingGroup v-if="active.mode !== 'off'">
      <SettingCard :title="t('appLock.startup')">
        <el-switch :model-value="active.startup" :disabled="!!pending" @change="toggle('startup', $event)" :aria-label="t('appLock.startup')" />
      </SettingCard>
      <SettingCard :title="t('appLock.system')">
        <el-switch :model-value="active.system" :disabled="!!pending" @change="toggle('system', $event)" :aria-label="t('appLock.system')" />
      </SettingCard>
      <SettingCard :title="t('appLock.idle')">
        <el-switch :model-value="active.idleEnabled" :disabled="!!pending" @change="toggle('idleEnabled', $event)" :aria-label="t('appLock.idle')" />
      </SettingCard>
      <SettingCard v-if="active.idleEnabled" :title="t('appLock.idleMinutes')" :description="t('appLock.idleRange')">
        <el-input-number :key="idleRevision" :model-value="active.idleMinutes" :disabled="!!pending"
          @change="setIdle" :controls="false" :min="1" :max="1440" :precision="0" :aria-label="t('appLock.idleMinutes')" />
      </SettingCard>
    </SettingGroup>
  </div>
  <AppLockPasswordDialog v-if="pending" :policy="pending" :change-password="changingPassword"
    @close="dismiss" />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppLockPasswordDialog from './AppLockPasswordDialog.vue'
import { t } from '../i18n'
import { lockState, defaultLockPolicy } from '../stores/appLock'
import { useCredentialStore } from '../stores/credentialStore'
import SettingCard from './SettingCard.vue'
import SettingGroup from './SettingGroup.vue'

const credentials = useCredentialStore()
const hasMaster = computed(() => credentials.status.mode === 'master-password')
const active = computed(() => lockState.value.policy)
type Policy = typeof active.value
const pending = ref<Policy | null>(null)
const changingPassword = ref(false)
const idleRevision = ref(0)

function dismiss() {
  pending.value = null
  idleRevision.value++
}

function openDialog(policy: Policy, change = false) {
  if (pending.value) return
  changingPassword.value = change
  pending.value = policy
}

function selectMode(mode: string) {
  if (mode === active.value.mode || (mode === 'master' && !hasMaster.value)) return
  openDialog(mode === 'off'
    ? { ...defaultLockPolicy }
    : { ...active.value, mode })
}

function toggle(key: 'startup' | 'system' | 'idleEnabled', value: unknown) {
  if (typeof value !== 'boolean' || value === active.value[key]) return
  openDialog({ ...active.value, [key]: value })
}

function setIdle(value: number | undefined) {
  if (value == null || !Number.isInteger(value) || value < 1 || value > 1440) {
    idleRevision.value++
    return
  }
  if (value !== active.value.idleMinutes) openDialog({ ...active.value, idleMinutes: value })
}

watch(() => JSON.stringify(active.value), dismiss)
watch(() => lockState.value.locked, locked => { if (locked) dismiss() })
</script>

<style scoped>
.lock-options { display: grid; gap: 16px }
.password-actions { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end }
.password-actions .el-button { margin: 0 }
.lock-input { width: clamp(150px, 32vw, 235px) }
</style>
