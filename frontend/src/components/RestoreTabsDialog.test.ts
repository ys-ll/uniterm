// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { ElButton, ElDialog } from 'element-plus'
import RestoreTabsDialog from './RestoreTabsDialog.vue'

vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

afterEach(() => {
  document.body.replaceChildren()
})

it.each([
  ['.el-button--primary', true],
  ['.el-dialog__footer .el-button:not(.el-button--primary)', false],
  ['.el-dialog__headerbtn', false],
] as const)('removes the overlay before settling %s', async (selector, expected) => {
  const app = createApp(RestoreTabsDialog)
  app.component('ElDialog', ElDialog)
  app.component('ElButton', ElButton)
  const dialog = app.mount(document.body.appendChild(document.createElement('div'))) as InstanceType<typeof RestoreTabsDialog>
  try {
    const settled = vi.fn()
    const result = dialog.confirm(2).then(value => settled(value, document.querySelector('.el-overlay')))
    await nextTick()
    await expect(dialog.confirm(2)).rejects.toThrow('already open')
    document.querySelector<HTMLButtonElement>(selector)!.click()
    // A second click during the transition cannot change the first decision.
    document.querySelector<HTMLButtonElement>(expected ? '.el-dialog__headerbtn' : '.el-button--primary')!.click()
    await nextTick()
    expect(document.querySelector('.el-overlay')).not.toBeNull()
    expect(settled).not.toHaveBeenCalled()
    await result
    expect(settled).toHaveBeenCalledExactlyOnceWith(expected, null)
  } finally {
    app.unmount()
  }
})
