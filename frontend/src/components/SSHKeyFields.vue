<template>
  <el-form-item v-if="!webServerMode && form.authType === 'key'" :label="t('conn.keyPath')">
    <el-input v-model="form.keyPath" :placeholder="t('conn.keyPathPlaceholder')">
      <template #append>
        <div class="key-path-actions">
          <el-tooltip :content="t('conn.selectKeyFile')" placement="top">
            <el-button :aria-label="t('conn.selectKeyFile')" @click="selectKeyFile">
              <el-icon size="1rem"><FolderOpen /></el-icon>
            </el-button>
          </el-tooltip>
          <span class="key-path-divider" aria-hidden="true"></span>
          <el-tooltip :content="t('conn.useDefaultKey')" placement="top">
            <el-button :aria-label="t('conn.useDefaultKey')" @click="useDefaultKeyPath">
              <el-icon size="1rem"><KeyRound /></el-icon>
            </el-button>
          </el-tooltip>
        </div>
      </template>
    </el-input>
  </el-form-item>
  <el-form-item v-if="form.authType === 'keyText'" :label="t('conn.keyContent')">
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
  <el-form-item v-if="(form.authType === 'key' || form.authType === 'keyText')" :label="t('conn.keyPassphrase')">
    <el-input v-model="form.password" type="password" show-password :placeholder="t('conn.keyPassphrasePlaceholder')" />
  </el-form-item>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { Eye, EyeOff, FolderOpen, KeyRound } from '@lucide/vue'
import { GetDefaultSSHKeyPaths, OpenFileDialog, OpenPrivateKeyFile } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'
import { isWebServerMode, pickAndStageLocalFileInBrowser, pickBrowserFiles, readBrowserFileAsText } from '../services/webSftpBridge'
import type { ConnectionConfig } from '../types/session'

const props = defineProps<{ form: ConnectionConfig; webServerMode: boolean }>()
const { t } = useI18n()
const keyContentRevealed = ref(false)

async function selectKeyFile() {
  try {
    // Web mode: stage the picked key into the worker's keep/ area so the
    // path stored in the config survives beyond the current session.
    if (await isWebServerMode()) {
      const staged = await pickAndStageLocalFileInBrowser('*/*', { keep: true })
      if (staged) props.form.keyPath = staged.stagedPath
      return
    }
    const selected = await OpenFileDialog('~/.ssh')
    if (selected) props.form.keyPath = selected
  } catch (e) {
    console.error('select key file:', e)
  }
}

// Fill the key path with a local default private key (~/.ssh/id_ed25519,
// ~/.ssh/id_rsa, etc.). The backend resolves the home directory and returns
// only the standard keys that exist, in preference order. Repeated clicks
// cycle through them (wrapping around); if the field holds a non-default path
// the first click resets it to the preferred default.
async function useDefaultKeyPath() {
  try {
    const paths = await GetDefaultSSHKeyPaths()
    if (!paths?.length) return
    const current = (props.form.keyPath || '').trim()
    const idx = paths.indexOf(current)
    props.form.keyPath = idx >= 0 ? paths[(idx + 1) % paths.length] : paths[0]
  } catch (e) {
    console.error('default key paths:', e)
  }
}

async function importKeyText() {
  try {
    // Web mode: read the key content in the browser instead of the Go-side
    // dialog (which errors in server mode).
    if (await isWebServerMode()) {
      const [file] = await pickBrowserFiles()
      if (file) {
        props.form.keyContent = await readBrowserFileAsText(file)
        keyContentRevealed.value = true
      }
      return
    }
    const content = await OpenPrivateKeyFile()
    if (content) {
      props.form.keyContent = content
      keyContentRevealed.value = true
    }
  } catch (e: any) {
    msg.error(backendErrorText(e))
  }
}

</script>

<style scoped>
/* Key-path field: the folder-picker and use-default buttons share one append
   slot. Element Plus styles a single append button with `margin: 0 -20px` to
   cancel the slot's padding; with two buttons that negative margin makes them
   overlap each other, so neutralise it and let the pair flow side by side. */
.key-path-actions {
  display: flex;
  align-items: center;
  height: 100%;
  margin: 0 -20px;
}
.key-path-actions :deep(.el-button) {
  margin: 0;
}
/* Thin vertical divider between the two append buttons, slightly inset so it
   reads as a separator rather than a border of either button. */
.key-path-divider {
  width: 1px;
  align-self: stretch;
  margin: 6px 0;
  background: var(--el-input-border-color);
}
/* KeyText paste area renders in a monospace font so PEM blocks stay aligned;
   the textarea only appears after the user reveals the private key. */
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
