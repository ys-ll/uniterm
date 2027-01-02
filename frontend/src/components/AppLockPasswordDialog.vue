<template>
  <el-dialog append-to-body :model-value="true" width="27.5rem"
    :title="t(deleting ? 'appLock.delete' : changePassword ? 'appLock.change' : 'appLock.title')"
    :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy"
    @close="emit('close')">
    <p v-if="deleting" class="delete-hint">{{ t('appLock.deleteHint') }}</p>
    <p v-else-if="changeSummary" class="delete-hint">{{ changeSummary }}</p>
    <el-form require-asterisk-position="right" label-position="top" @submit.prevent="submit">
      <el-form-item v-if="activeMode !== 'off'" :label="currentLabel">
        <el-input v-model="current" type="password" show-password autocomplete="off" />
      </el-form-item>
      <el-form-item v-if="needsPassword" :label="newLabel">
        <el-input v-model="password" type="password" show-password autocomplete="off" />
      </el-form-item>
      <el-form-item v-if="needsConfirmation" :label="t('encrypt.confirm')">
        <el-input v-model="confirmation" type="password" show-password autocomplete="off" @keyup.enter="submit" />
      </el-form-item>
    </el-form>
    <div v-if="error" class="form-error" role="alert">{{ error }}</div>
    <template #footer>
      <el-button :disabled="busy" @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button :type="deleting ? 'danger' : 'primary'" :disabled="!ready" :loading="busy" @click="submit">
        {{ t(deleting ? 'common.delete' : 'common.confirm') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { SetAppLock } from '../../bindings/github.com/ys-ll/uniterm/app'
import { t } from '../i18n'
import { lockState, refreshLock } from '../stores/appLock'

const props = defineProps<{ policy: typeof lockState.value.policy, changePassword: boolean }>()
const emit = defineEmits<{ close: [] }>()
const activeMode = lockState.value.policy.mode
const deleting = activeMode === 'independent' && props.policy.mode === 'off'
const changeSummary = computed(() => {
  const active = lockState.value.policy
  if (props.policy.mode !== active.mode || props.changePassword) return ''
  for (const key of ['startup', 'system', 'idleEnabled'] as const) {
    if (active[key] !== props.policy[key]) {
      const label = t(key === 'idleEnabled' ? 'appLock.idle' : 'appLock.' + key)
      return [label, t(props.policy[key] ? 'appLock.on' : 'appLock.off')].join(' · ')
    }
  }
  return t('appLock.idleMinutes') + ' · ' + active.idleMinutes + ' → ' + props.policy.idleMinutes
})
const currentLabel = computed(() => t(props.changePassword ? 'config.oldPassword'
  : activeMode === 'master' ? 'config.verifyCurrentPassword' : 'appLock.current'))
const newLabel = computed(() => t(props.changePassword ? 'config.newPassword'
  : props.policy.mode === 'master' ? 'unlock.password' : 'appLock.password'))
const needsPassword = props.changePassword || (props.policy.mode !== 'off' && props.policy.mode !== activeMode)
const needsConfirmation = needsPassword && props.policy.mode === 'independent'
const current = ref('')
const password = ref('')
const confirmation = ref('')
const busy = ref(false)
const error = ref('')
const ready = computed(() => !busy.value && (activeMode === 'off' || !!current.value)
  && (!needsPassword || !!password.value) && (!needsConfirmation || !!confirmation.value))

async function submit() {
  if (!ready.value) return
  if (needsConfirmation && password.value !== confirmation.value) {
    error.value = t('encrypt.mismatch')
    return
  }
  busy.value = true
  try {
    await SetAppLock({ ...props.policy }, current.value, password.value)
    await refreshLock()
    emit('close')
    ElMessage.success(t('settings.saved'))
  } catch (e) {
    current.value = ''
    error.value = t(String(e).includes('retry later') ? 'appLock.wait' : 'appLock.error')
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.delete-hint { margin: 0 0 1rem; color: var(--text-secondary); line-height: 1.5 }
</style>
