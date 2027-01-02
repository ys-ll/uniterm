import { SaveFileDialogFiltered, WriteFileBase64 } from '../../../bindings/github.com/ys-ll/uniterm/app'
import { msg } from '../../services/message'
import { utf8ToBase64 } from '../../utils/base64'
import { isWebServerMode, saveFileInBrowser } from '../../services/webSftpBridge'

export async function saveScanCsv(fileName: string, content: string, t: (key: string) => string) {
  // Web-server mode: no native save dialog — hand the CSV to the browser's
  // download manager instead of the native save dialog.
  if (await isWebServerMode()) {
    saveFileInBrowser(fileName, 'text/csv', content)
    return
  }

  // Ask the user where to save via the native save dialog, then write the file.
  try {
    const path = await SaveFileDialogFiltered(t('netscan.export.title'), fileName, t('netscan.export.filterCsv'), '*.csv')
    if (!path) return // user dismissed the dialog
    await WriteFileBase64(path, utf8ToBase64(content))
    msg.success(t('netscan.export.saved'))
  } catch (e) {
    msg.error(`${t('netscan.export.failed')} ${(e as Error)?.message ?? ''}`)
  }
}
