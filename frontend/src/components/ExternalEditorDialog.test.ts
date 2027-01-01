// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ElementPlus from 'element-plus'
import ExternalEditorDialog from './ExternalEditorDialog.vue'

const { update, picker } = vi.hoisted(() => ({
  update: vi.fn(async () => true),
  picker: vi.fn(async () => ''),
}))
vi.mock('../stores/localStateStore', () => ({
  useLocalStateStore: () => ({ state: { externalEditor: 'code -w' }, update }),
}))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ListExternalEditors: async () => [],
  OpenFileDialog: picker,
  GetPlatform: async () => 'windows',
}))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../services/message', () => ({ msg: { error: vi.fn() } }))

let unmount: () => void
afterEach(() => {
  unmount()
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

async function mountDialog() {
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} unobserve() {} })
  const app = createApp(ExternalEditorDialog)
  app.use(ElementPlus).mount(document.createElement('div'))
  unmount = () => app.unmount()
  await nextTick()
  await nextTick()
  const dialog = document.querySelector('.el-dialog')!
  const input = dialog.querySelector('input')!
  const [cancel, save] = dialog.querySelectorAll<HTMLButtonElement>('.el-dialog__footer button')
  const browse = dialog.querySelector<HTMLButtonElement>('[aria-label="settings.browse"]')!
  return { input, browse, cancel, save }
}

it('keeps the selected path in the dialog until saved', async () => {
  const { input, browse, save } = await mountDialog()
  expect(input.value).toBe('code -w')
  const path = 'C:\\Program Files\\Editor.exe'
  picker.mockResolvedValueOnce(path)
  browse.click()
  await vi.waitFor(() => expect(input.value).toBe('"' + path + '"'))
  browse.click()
  await nextTick()
  expect(picker).toHaveBeenCalledTimes(2)
  expect(update).not.toHaveBeenCalled()
  save.click()
  expect(update).toHaveBeenCalledWith({ externalEditor: '"' + path + '"' })
})

it('saves a typed command without requiring a suggestion or Enter', async () => {
  const { input, save } = await mountDialog()
  input.value = 'custom --wait'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  save.click()
  expect(update).toHaveBeenCalledWith({ externalEditor: 'custom --wait' })
})

it('discards typed changes on cancel', async () => {
  const { input, cancel } = await mountDialog()
  input.value = 'custom --wait'
  input.dispatchEvent(new Event('input'))
  await nextTick()
  cancel.click()
  expect(update).not.toHaveBeenCalled()
})
