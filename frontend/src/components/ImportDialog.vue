<template>
  <el-dialog append-to-body
    :model-value="visible"
    @update:model-value="(v: boolean) => !v && onCancel()"
    :title="t('importExport.importTitle')"
    width="28.75rem"
  >
    <el-form require-asterisk-position="right" label-position="top">
      <el-form-item :label="t('importExport.importType')">
        <el-select filterable v-model="format" style="width:100%">
          <el-option label="uniTerm (.utm)" value="uniterm" />
          <el-option label="DBeaver (workspace)" value="dbeaver" />
          <el-option label="FinalShell (conn)" value="finalshell" />
          <el-option label="MobaXterm (.mxtsessions)" value="mobaxterm" />
          <el-option label="mRemoteNG (confCons.xml)" value="mremoteng" />
          <el-option label="Navicat (.ncx)" value="navicat" />
          <el-option label="NyaTerm (.nya)" value="nyaterm" />
          <el-option label="OpenSSH config (~/.ssh/config)" value="openssh" />
          <el-option label="Remote Desktop Manager (.rdm)" value="rdm" />
          <el-option label="SecureCRT (.xml)" value="securecrt" />
          <el-option label="virt-viewer (.vv)" value="virtviewer" />
          <el-option label="WindTerm (.sessions)" value="windterm" />
          <el-option label="Xshell (.xts)" value="xshell" />
        </el-select>
      </el-form-item>
      <el-form-item v-if="format !== 'openssh' && format !== 'dbeaver' && format !== 'finalshell'" :label="t('importExport.file')">
        <div style="display:flex;gap:0.5rem;width:100%">
          <el-input v-model="srcPath" readonly :placeholder="t('importExport.chooseFile')" style="flex:1" />
          <el-button @click="pickFile">{{ t('importExport.chooseFile') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item v-if="format === 'dbeaver'" :label="t('importExport.file')">
        <div style="display:flex;gap:0.5rem;width:100%">
          <el-input v-model="srcPath" readonly :placeholder="t('importExport.dbeaverPathHint')" style="flex:1" />
          <el-button @click="pickDBeaverDir">{{ t('importExport.chooseFile') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item v-if="format === 'finalshell'" :label="t('importExport.file')">
        <div style="display:flex;gap:0.5rem;width:100%">
          <el-input v-model="srcPath" readonly :placeholder="t('importExport.finalshellPathHint')" style="flex:1" />
          <el-button @click="pickFinalShellDir">{{ t('importExport.chooseDirectory') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item v-if="format === 'uniterm' || format === 'windterm' || format === 'mremoteng' || format === 'nyaterm'" :label="t('importExport.importPassword')">
        <el-input v-model="password" type="password" show-password />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="onCancel">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="importing" :disabled="!srcPath && format !== 'openssh' && format !== 'dbeaver' && format !== 'finalshell'" @click="onImport">{{ t('importExport.import') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useQuickCommandStore } from '../stores/quickCommandStore'
import { msg } from '../services/message'
import { ParseImportFile, ApplyImport, OpenFileDialogFiltered, OpenDirectoryDialog } from '../../bindings/github.com/ys-ll/uniterm/app'
import { isWebServerMode, pickAndStageLocalFileInBrowser } from '../services/webSftpBridge'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void; (e: 'done', count: number): void }>()

const { t } = useI18n()
const quickCommands = useQuickCommandStore()
const format = ref('uniterm')
const srcPath = ref('')
const password = ref('')
const importing = ref(false)

const FILTERS: Record<string, { display: string; pattern: string }> = {
  uniterm: { display: 'uniTerm (*.utm)', pattern: '*.utm' },
  xshell: { display: 'Xshell (*.xts)', pattern: '*.xts' },
  mobaxterm: { display: 'MobaXterm (*.mxtsessions)', pattern: '*.mxtsessions' },
  mremoteng: { display: 'mRemoteNG (confCons.xml)', pattern: '*.xml' },
  rdm: { display: 'Remote Desktop Manager (*.rdm)', pattern: '*.rdm' },
  nyaterm: { display: 'NyaTerm (*.nya)', pattern: '*.nya' },
  windterm: { display: 'WindTerm (*.sessions)', pattern: '*.sessions' },
  securecrt: { display: 'SecureCRT (*.xml)', pattern: '*.xml' },
  navicat: { display: 'Navicat (*.ncx)', pattern: '*.ncx' },
  virtviewer: { display: 'virt-viewer (*.vv)', pattern: '*.vv' },
}

watch(() => props.visible, (v) => {
  if (v) { format.value = 'uniterm'; srcPath.value = ''; password.value = '' }
}, { immediate: true })

function onCancel() { emit('update:visible', false) }

async function pickFile() {
  const f = FILTERS[format.value]
  if (!f) return
  // Web mode: stage the picked import file into the worker and use the
  // container path as the import source.
  if (await isWebServerMode()) {
    const exts = f.pattern.split(';').map(p => p.replace('*', '').trim()).filter(Boolean).join(',')
    const staged = await pickAndStageLocalFileInBrowser(exts || undefined)
    if (staged) srcPath.value = staged.stagedPath
    return
  }
  const p = await OpenFileDialogFiltered(t('importExport.importType'), f.display, f.pattern)
  if (p) srcPath.value = p
}

async function pickDBeaverDir() {
  // Browsers cannot return a server-side directory path; in web mode the
  // DBeaver import stays usable only via the auto-detect (empty path) mode.
  if (await isWebServerMode()) {
    msg.warning(t('web.dirPickerUnavailable'))
    return
  }
  const p = await OpenDirectoryDialog()
  if (p) srcPath.value = p
}

async function pickFinalShellDir() {
  // Same web-mode limitation as DBeaver: a browser cannot hand over a
  // server-side directory path, so FinalShell import is desktop-only.
  if (await isWebServerMode()) {
    msg.warning(t('web.dirPickerUnavailable'))
    return
  }
  const p = await OpenDirectoryDialog()
  if (p) srcPath.value = p
}

async function onImport() {
  importing.value = true
  try {
    // DBeaver with an empty path means "auto-detect the default workspace";
    // FinalShell likewise auto-detects its conn directory.
    const path = ((format.value === 'dbeaver' || format.value === 'finalshell') && !srcPath.value) ? '' : srcPath.value
    const result = await ParseImportFile(format.value, path,
      (format.value === 'uniterm' || format.value === 'windterm' || format.value === 'mremoteng' || format.value === 'nyaterm') ? password.value : '')
    if (!result) return
    await ApplyImport(result)
    if (result.quickCommands && quickCommands.loaded) {
      await quickCommands.reload()
    }
    const count = (result.connections || []).length
    if (result.warnings && result.warnings.length) {
      msg.warning(result.warnings.join('\n'))
    }
    const counts = []
    if (count) counts.push(t('importExport.importedCount', { count }))
    const qcCount = result.quickCommands?.commands?.length || 0
    if (qcCount) counts.push(t('importExport.importedCommandsCount', { count: qcCount }))
    if (result.jumpChains?.length) counts.push(t('settings.jumpChains') + ' × ' + result.jumpChains.length)
    if (result.proxies?.proxies?.length) counts.push(t('settings.proxies') + ' × ' + result.proxies.proxies.length)
    const tunnelCount = result.tunnels?.tunnels?.length || 0
    const identityCount = result.identities?.identities?.length || 0
    if (tunnelCount) counts.push(t('settings.tunnels') + ' × ' + tunnelCount)
    if (identityCount) counts.push(t('settings.identities') + ' × ' + identityCount)
    msg.success(counts.join(' · ') || t('importExport.importedCount', { count }))
    emit('done', count)
    emit('update:visible', false)
  } catch (e: any) {
    msg.error(e?.message || String(e))
  } finally {
    importing.value = false
  }
}
</script>
