import { ElMessage } from 'element-plus'
import { t } from '../i18n'
import { useAIStore } from '../stores/aiStore'

// Flush pending AI history before exit flows that bypass App.vue's quit
// handler (relaunch, update apply, startup dialogs). Returns false when the
// caller must abort the exit so unsaved changes are not lost.
export async function flushAIForExit(): Promise<boolean> {
  const status = await useAIStore().flushForQuit()
  if (status === 'busy') {
    ElMessage.warning(t('ai.quitBusy'))
    return false
  }
  if (status !== 'ok') {
    ElMessage.error(t('ai.quitUnsaved'))
    return false
  }
  return true
}
