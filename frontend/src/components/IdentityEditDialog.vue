<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="identity ? t('settings.editIdentity') : t('settings.addIdentity')"
    width="30rem"
    @update:model-value="v => emit('update:visible', v)"
  >
    <el-form require-asterisk-position="right" label-position="top">
      <el-form-item :label="t('conn.name')">
        <el-input v-model="form.name" :placeholder="t('conn.namePlaceholder')" />
      </el-form-item>
      <el-form-item :label="t('conn.authType')">
        <el-radio-group v-model="form.authType">
          <el-radio-button value="password">{{ t('conn.password') }}</el-radio-button>
          <el-radio-button v-if="!webServerMode" value="key">{{ t('conn.keyPath') }}</el-radio-button>
          <el-radio-button value="keyText">{{ t('conn.keyText') }}</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item :label="t('conn.user')">
        <el-input v-model="form.username" />
      </el-form-item>
      <el-form-item v-if="form.authType === 'password'" :label="t('conn.password')">
        <el-input v-model="passwordInput" type="password" show-password />
      </el-form-item>
      <template v-else-if="form.authType === 'key' && !webServerMode">
        <el-form-item :label="t('conn.keyPath')">
          <el-input v-model="form.keyPath" :placeholder="t('conn.keyPathPlaceholder')">
            <template #append>
              <el-tooltip :content="t('conn.selectKeyFile')" placement="top">
                <el-button :aria-label="t('conn.selectKeyFile')" @click="selectKeyFile">
                  <el-icon size="1rem"><FolderOpen /></el-icon>
                </el-button>
              </el-tooltip>
            </template>
          </el-input>
        </el-form-item>
        <el-form-item :label="t('conn.keyPassphrase')">
          <el-input v-model="passphraseInput" type="password" show-password :placeholder="t('conn.keyPassphrasePlaceholder')" />
        </el-form-item>
      </template>
      <template v-else>
        <el-form-item :label="t('conn.keyContent')">
          <template v-if="!keyContentRevealed">
            <el-button size="small" @click="keyContentRevealed = true">
              <el-icon size="0.875rem"><Eye /></el-icon>
              <span style="margin-left: 0.25rem">{{ t('conn.keyTextReveal') }}</span>
            </el-button>
          </template>
          <template v-else>
            <el-input
              v-model="form.keyContent"
              type="textarea"
              :rows="7"
              class="key-text-area mono"
              :placeholder="t('conn.keyContentPlaceholder')"
              spellcheck="false"
            />
            <div class="key-content-actions">
              <el-button size="small" @click="keyContentRevealed = false">
                <el-icon size="0.875rem"><EyeOff /></el-icon>
                <span style="margin-left: 0.25rem">{{ t('conn.keyTextHide') }}</span>
              </el-button>
              <el-button size="small" @click="importKeyText">
                <el-icon size="0.875rem"><FolderOpen /></el-icon>
                <span style="margin-left: 0.25rem">{{ t('conn.importFromFile') }}</span>
              </el-button>
            </div>
          </template>
        </el-form-item>
        <el-form-item :label="t('conn.keyPassphrase')">
          <el-input v-model="passphraseInput" type="password" show-password :placeholder="t('conn.keyPassphrasePlaceholder')" />
        </el-form-item>
      </template>
      <el-form-item :label="t('conn.otp')">
        <el-switch v-model="otpEnabled" />
        <div class="field-hint">{{ t('conn.otpIdentityHint') }}</div>
      </el-form-item>
      <template v-if="otpEnabled">
        <el-form-item :label="t('conn.otpType')">
          <el-select v-model="otpType">
            <el-option value="separate" :label="t('conn.otpSeparate')" />
            <template v-if="form.authType === 'password'">
              <el-option value="append" :label="t('conn.otpAppend')" />
              <el-option value="append-ask" :label="t('conn.otpAppendAsk')" />
            </template>
          </el-select>
          <div v-if="form.totpMode === 'append'" class="field-hint">{{ t('conn.otpAppendHint') }}</div>
        </el-form-item>
        <el-form-item v-if="form.totpMode === 'append'" :label="t('conn.otpReuse')">
          <el-input-number v-model="form.totpReuseMinutes" :min="0" :max="1440" :step="1" />
          <div class="field-hint">{{ t('conn.otpReuseHint') }}</div>
        </el-form-item>
        <el-form-item v-if="form.totpEnabled" :label="t('conn.totpSecret')" required>
          <el-input v-model="form.totpSecret" type="password" show-password autocomplete="new-password" :placeholder="t('conn.totpSecretPlaceholder')" />
          <div class="field-hint">{{ t('conn.totpHint') }}</div>
          <TotpCodePanel v-if="form.totpSecret" :secret="form.totpSecret" :active="visible" />
        </el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { useI18n } from '../i18n'
import { ElMessage } from 'element-plus'
import { OpenFileDialog, OpenPrivateKeyFile } from '../../bindings/github.com/ys-ll/uniterm/app'
import { backendErrorText } from '../utils/backendError'
import { FolderOpen, Eye, EyeOff } from '@lucide/vue'
import { useIdentityStore } from '../stores/identityStore'
import type { Identity } from '../types/identity'
import TotpCodePanel from './TotpCodePanel.vue'
import { setOtpEnabled, setOtpType, normalizeTotpSecret, otpEnabledOf, otpTypeOf, type OtpType } from '../utils/otpSettings'
import {
  isWebServerMode,
  pickBrowserFiles,
  pickAndStageLocalFileInBrowser,
  readBrowserFileAsText,
} from '../services/webSftpBridge'

const props = defineProps<{ visible: boolean; identity: Identity | null }>()
// `saved` carries the persisted entity so callers (e.g. the connection form's
// "+" button) can select the just-created item. Settings' handler ignores it.
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void; (e: 'saved', entity: Identity): void }>()
const { t } = useI18n()
const store = useIdentityStore()
// Private-key files live on the user's machine; a browser deployment has no
// usable key path — hide the key-file option (key-text paste still works).
const webServerMode = ref(false)
isWebServerMode().then((v) => { webServerMode.value = v })

function newId(): string {
  // crypto.randomUUID() may be unavailable in the Wails/webview runtime, so
  // fall back to the same timestamp+random scheme used for connection IDs.
  return `id-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
}

const NO_OTP = { totpEnabled: false, totpSecret: '', totpMode: '' as const, totpReuseMinutes: 0 }
const form = reactive<Identity>({ id: '', name: '', username: '', authType: 'password', password: '', keyPath: '', keyContent: '', ...NO_OTP })

const otpEnabled = computed({
  get: () => otpEnabledOf(form),
  set: (v: boolean) => setOtpEnabled(form, v),
})
const otpType = computed({
  get: () => otpTypeOf(form),
  set: (v: OtpType) => setOtpType(form, v),
})
// Appending needs a password; a key identity can only fill a separate prompt.
watch(() => form.authType, (v) => {
  if (v !== 'password' && form.totpMode === 'append') setOtpType(form, 'separate')
})

// The persisted Identity carries a single `password` field that doubles as the
// login password (authType "password") and the private-key passphrase
// (authType "key"). Binding both inputs to it made them move together, so each
// mode gets its own local state and only the active one is written on save.
const passwordInput = ref('')
const passphraseInput = ref('')
// keyContentRevealed gates the keyText paste area: hidden behind a single "show"
// button by default so the PEM is never on screen until the user asks to see it.
const keyContentRevealed = ref(false)

watch(() => props.visible, (v) => {
  if (v) {
    // Always re-hide the keyText paste area when opening, so a prior reveal in
    // another identity can't leak into this edit.
    keyContentRevealed.value = false
    Object.assign(form, NO_OTP, props.identity ?? { id: newId(), name: '', username: '', authType: 'password', password: '', keyPath: '', keyContent: '' })
    // Hydrate only the field matching the stored authType; the other mode
    // starts empty rather than echoing an unrelated secret.
    passwordInput.value = form.authType === 'password' ? (form.password ?? '') : ''
    passphraseInput.value = (form.authType === 'key' || form.authType === 'keyText') ? (form.password ?? '') : ''
  }
})

async function selectKeyFile() {
  try {
    // Web mode: stage into the janitor-exempt keep/ area (path is stored in
    // the saved identity).
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('*/*', { keep: true })
      if (staged) form.keyPath = staged.stagedPath
      return
    }
    const p = await OpenFileDialog('~/.ssh')
    if (p) form.keyPath = p
  } catch (e) { console.error('select key file:', e) }
}

async function importKeyText() {
  try {
    if (await isWebServerMode()) {
      const [file] = await pickBrowserFiles()
      if (file) {
        form.keyContent = await readBrowserFileAsText(file)
        keyContentRevealed.value = true
      }
      return
    }
    const content = await OpenPrivateKeyFile()
    if (content) {
      form.keyContent = content
      keyContentRevealed.value = true
    }
  } catch (e: any) {
    ElMessage.error(backendErrorText(e))
  }
}

// importKeyText picks a private-key file on disk and pastes its content into the
// keyText textarea (backend reads + validates the PEM).
async function save() {
  if (!form.name.trim()) { ElMessage.warning(t('settings.identityNameRequired')); return }
  const entity: Identity = {
    ...form,
    password: (form.authType === 'key' || form.authType === 'keyText') ? passphraseInput.value : passwordInput.value,
  }
  // 只保留当前认证方式对应的密钥字段，避免切换后残留路径/密钥文本。
  if (form.authType !== 'key') entity.keyPath = undefined
  if (form.authType !== 'keyText') entity.keyContent = undefined
  if (entity.totpEnabled) {
    entity.totpSecret = normalizeTotpSecret(entity.totpSecret)
    if (!entity.totpSecret) { ElMessage.warning(t('conn.totpSecretInvalid')); return }
  } else {
    entity.totpSecret = undefined
  }
  if (entity.totpMode !== 'append') {
    entity.totpMode = undefined
    entity.totpReuseMinutes = undefined
  }
  try {
    if (props.identity) await store.update(entity)
    else await store.add(entity)
  } catch (e: any) {
    // The store mutates before the backend save, so a failed save must be
    // loud: otherwise the identity looks saved but is gone after a reload
    // (issue #1423).
    ElMessage.error(backendErrorText(e) || e?.message || String(e))
    return
  }
  ElMessage.success(t('settings.saved'))
  emit('saved', entity)
  emit('update:visible', false)
}
</script>

<style scoped>
.field-hint {
  color: var(--text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}
.key-text-area :deep(textarea) {
  font-family: var(--font-mono, ui-monospace, "JetBrains Mono", monospace);
}
.key-content-actions {
  margin-top: 0.375rem;
}
.key-content-actions .el-button + .el-button {
  margin-left: 0.5rem;
}
</style>

