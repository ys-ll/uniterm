// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import { ElInput } from 'element-plus'
import { setLocale } from '../../i18n'
import { CronNextRuns } from '../../../bindings/github.com/ys-ll/uniterm/app'
import CronTool from './CronTool.vue'

vi.mock('../../i18n', async () => {
  const { ref } = await import('vue')
  const locale = ref('en')
  return {
    setLocale: (language: string) => { locale.value = language },
    useI18n: () => ({ locale, t: (key: string) => key }),
  }
})
vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  CronNextRuns: vi.fn().mockResolvedValue([]),
}))

let app: ReturnType<typeof createApp>
let root: HTMLDivElement
beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp(CronTool)
  app.component('ElInput', ElInput)
  app.mount(root)
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.useRealTimers()
})

async function enter(expression: string) {
  const input = root.querySelector('input')!
  input.value = expression
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  await vi.advanceTimersByTimeAsync(300)
}

describe('CronTool locale parser boundary', () => {
  it.each(['en', 'zh-CN', 'zh-TW'] as const)('describes a valid schedule for %s', async language => {
    setLocale(language)
    await enter('*/5 * * * *')
    const text = root.querySelector('.hash-value')?.textContent
    expect(text).toBe(language === 'en' ? 'Every 5 minutes' : '每隔 5 分钟')
    expect(root.querySelector('.error-line')).toBeNull()
    expect(CronNextRuns).toHaveBeenCalledWith('*/5 * * * *', 5)
  })

  it('rejects invalid Chinese-locale schedules instead of displaying Object.toString', async () => {
    setLocale('zh-CN')
    await enter('not a cron')
    expect(root.querySelector('.error-line')?.textContent).toBe('tools.cronInvalid')
    expect(CronNextRuns).not.toHaveBeenCalled()
  })
})
