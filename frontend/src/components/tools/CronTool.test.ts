// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ElementPlus from 'element-plus'
import CronTool from './CronTool.vue'

const { nextRunsMock } = vi.hoisted(() => ({
  nextRunsMock: vi.fn(async (..._args: any[]) => ['2026-01-01 00:00:00 UTC']),
}))

vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  CronNextRuns: nextRunsMock,
}))

vi.mock('../../i18n', () => ({
  t: (key: string) => key,
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }),
}))

vi.mock('../../composables/useCopyText', () => ({ useCopyText: () => vi.fn() }))
vi.mock('cronstrue', () => ({ default: { toString: (v: string) => `desc:${v}` } }))
vi.mock('cronstrue/locales/zh_CN', () => ({}))

class RO {
  observe() { /* noop */ }
  unobserve() { /* noop */ }
  disconnect() { /* noop */ }
}
;(globalThis as any).ResizeObserver = RO

const mountedApps: ReturnType<typeof createApp>[] = []
afterEach(() => {
  mountedApps.splice(0).forEach(a => a.unmount())
  nextRunsMock.mockClear()
})

async function mountTool() {
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(CronTool)
  mountedApps.push(app)
  app.use(ElementPlus)
  const mounted = app.mount(root) as any
  await nextTick()
  await nextTick()
  return { root, vm: mounted.$ }
}

describe('CronTool expression and form sync', () => {
  it('initializes with the default expression and parses edits into the form', async () => {
    const { vm } = await mountTool()
    const s = vm.setupState

    expect(s.expr).toBe('* * * * *')
    expect(s.description).toBe('desc:* * * * *')

    s.expr = '0,30 9,18 */2 1,12 1,3,5'
    await nextTick()
    expect(s.minute.mode).toBe('specific')
    expect(s.minute.values).toEqual([0, 30])
    expect(s.hour.mode).toBe('specific')
    expect(s.hour.values).toEqual([9, 18])
    expect(s.day.mode).toBe('step')
    expect(s.day.step).toBe(2)
    expect(s.month.mode).toBe('specific')
    expect(s.month.values).toEqual([1, 12])
    expect(s.weekday.mode).toBe('specific')
    expect(s.weekday.values).toEqual([1, 3, 5])
    expect(s.generatedExpr).toBe('0,30 9,18 */2 1,12 1,3,5')
  })

  it('updates the expression when the form changes and expands ranges', async () => {
    const { vm } = await mountTool()
    const s = vm.setupState

    s.minute.mode = 'step'
    s.minute.step = 7
    s.hour.mode = 'specific'
    s.hour.values = [18, 9]
    s.syncFromForm()
    await nextTick()
    expect(s.expr).toBe('*/7 9,18 * * *')
    expect(s.description).toBe('desc:*/7 9,18 * * *')

    s.expr = '0-5 * * * *'
    await nextTick()
    expect(s.minute.mode).toBe('specific')
    expect(s.minute.values).toEqual([0, 1, 2, 3, 4, 5])
    expect(s.generatedExpr).toBe('0,1,2,3,4,5 * * * *')

    // Out-of-range or malformed input leaves the form at the last valid state.
    s.expr = '61 * * * *'
    await nextTick()
    expect(s.minute.values).toEqual([0, 1, 2, 3, 4, 5])

    s.weekday.mode = 'specific'
    s.weekday.values = [5, 1, 3]
    s.syncFromForm()
    await nextTick()
    expect(s.expr).toBe('0,1,2,3,4,5 * * * 1,3,5')
  })

  it('syncs the form when typing into the expression input', async () => {
    const { root, vm } = await mountTool()
    const input = root.querySelector<HTMLInputElement>('.pane-toolbar input')!
    expect(input).toBeTruthy()
    input.value = '15 8 * * 1-5'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    await nextTick()
    const s = vm.setupState
    expect(s.expr).toBe('15 8 * * 1-5')
    expect(s.minute.mode).toBe('specific')
    expect(s.minute.values).toEqual([15])
    expect(s.hour.values).toEqual([8])
    expect(s.weekday.mode).toBe('specific')
    expect(s.weekday.values).toEqual([1, 2, 3, 4, 5])
  })

  it('parses standard cron syntax variants into the form', async () => {
    const { vm } = await mountTool()
    const s = vm.setupState

    s.expr = '0 9 * * ?'
    await nextTick()
    expect(s.minute.values).toEqual([0])
    expect(s.hour.values).toEqual([9])
    expect(s.weekday.mode).toBe('any')

    s.expr = '*/15 8-18/2 * jan-mar mon-fri'
    await nextTick()
    expect(s.minute.mode).toBe('step')
    expect(s.minute.step).toBe(15)
    expect(s.hour.mode).toBe('specific')
    expect(s.hour.values).toEqual([8, 10, 12, 14, 16, 18])
    expect(s.month.mode).toBe('specific')
    expect(s.month.values).toEqual([1, 2, 3])
    expect(s.weekday.mode).toBe('specific')
    expect(s.weekday.values).toEqual([1, 2, 3, 4, 5])

    s.expr = '5/15 * * * *'
    await nextTick()
    expect(s.minute.mode).toBe('specific')
    expect(s.minute.values).toEqual([5, 20, 35, 50])

    s.expr = '0 0 * * */2'
    await nextTick()
    expect(s.weekday.mode).toBe('step')
    expect(s.weekday.step).toBe(2)
    expect(s.generatedExpr).toBe('0 0 * * */2')

    s.weekday.mode = 'step'
    s.weekday.step = 3
    s.syncFromForm()
    await nextTick()
    expect(s.expr).toBe('0 0 * * */3')

    s.expr = '0-59 * * * *'
    await nextTick()
    expect(s.minute.mode).toBe('any')
  })

  it('renders five field selectors and previews next runs', async () => {
    const { root, vm } = await mountTool()
    const s = vm.setupState
    expect(root.querySelectorAll('.cron-field').length).toBe(5)
    expect(root.textContent).toContain('tools.cronExplainTitle')
    expect(root.textContent).toContain('tools.cronExplain')

    await new Promise(resolve => setTimeout(resolve, 250))
    await nextTick()
    expect(nextRunsMock).toHaveBeenCalledWith('* * * * *', 5)
    expect(s.nextRuns).toEqual(['2026-01-01 00:00:00 UTC'])

    s.expr = '*/5 * * * *'
    await new Promise(resolve => setTimeout(resolve, 250))
    await nextTick()
    expect(nextRunsMock).toHaveBeenCalledWith('*/5 * * * *', 5)
  })
})
