<template>
  <el-dialog append-to-body v-model="setupRequested" :title="t('appLock.now')" width="27.5rem"
    :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy">
    <el-form class="lock-setup" require-asterisk-position="right" label-position="top" @submit.prevent="saveAndLock">
      <el-form-item :label="t('appLock.mode')">
        <el-select popper-class="mode-select-popper" v-model="mode" style="width: 100%" :disabled="busy" @change="reset">
          <el-option value="master" :label="t('unlock.password')" :disabled="!hasMaster">
            {{ t('unlock.password') }}<span class="mode-option-desc">{{ t('appLock.masterHint') }}</span>
          </el-option>
          <el-option value="independent" :label="t('appLock.independent')" />
        </el-select>
      </el-form-item>
      <el-form-item :label="passwordLabel">
        <el-input v-model="password" type="password" show-password autocomplete="off" :disabled="busy" />
      </el-form-item>
      <el-form-item v-if="mode === 'independent'" :label="t('encrypt.confirm')">
        <el-input v-model="confirmation" type="password" show-password autocomplete="off" :disabled="busy"
          @keyup.enter="saveAndLock" />
      </el-form-item>
    </el-form>
    <div v-if="error" class="form-error" role="alert">{{ error }}</div>
    <template #footer>
      <el-button :disabled="busy" @click="setupRequested = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="!ready" :loading="busy" @click="saveAndLock">
        {{ t('appLock.saveLock') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { SetAppLock } from '../../bindings/github.com/ys-ll/uniterm/app'
import { t } from '../i18n'
import { defaultLockPolicy, lockNow, refreshLock, setupRequested } from '../stores/appLock'
import { useCredentialStore } from '../stores/credentialStore'

const credentials = useCredentialStore()
const hasMaster = computed(() => credentials.status.mode === 'master-password')
const mode = ref(hasMaster.value ? 'master' : 'independent')
const passwordLabel = computed(() => t(mode.value === 'master' ? 'unlock.password' : 'appLock.password'))
const password = ref('')
const confirmation = ref('')
const error = ref('')
const busy = ref(false)
const ready = computed(() => !busy.value && !!password.value &&
  (mode.value === 'master' ? hasMaster.value : !!confirmation.value))

function reset() {
  password.value = confirmation.value = error.value = ''
}

async function saveAndLock() {
  if (!ready.value) return
  if (mode.value === 'independent' && password.value !== confirmation.value) {
    error.value = t('encrypt.mismatch')
    return
  }
  busy.value = true
  try {
    await SetAppLock({ ...defaultLockPolicy, mode: mode.value }, '', password.value)
    await refreshLock()
    setupRequested.value = false
    await lockNow()
  } catch (e) {
    reset()
    error.value = t(String(e).includes('retry later') ? 'appLock.wait' : 'appLock.error')
  } finally {
    busy.value = false
  }
}
</script>
