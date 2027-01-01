// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { createApp } from 'vue'
import { Window } from '@wailsio/runtime'
import { useWindowMaximised } from './useWindowMaximised'

vi.mock('@wailsio/runtime', () => ({
  Window: { IsMaximised: vi.fn(), IsMinimised: vi.fn() },
}))

let unmount: () => void

function mountWindow() {
  let state!: ReturnType<typeof useWindowMaximised>
  const app = createApp({
    setup() {
      state = useWindowMaximised()
      return () => null
    },
  })
  app.mount(document.createElement('div'))
  unmount = () => app.unmount()
  return state
}

afterEach(() => {
  unmount()
  vi.restoreAllMocks()
  vi.resetAllMocks()
})

it('ignores delayed checks while hidden and refreshes on restore without resize', async () => {
  const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  vi.mocked(Window.IsMaximised).mockResolvedValue(true)
  const state = mountWindow()
  await Promise.resolve()
  expect(state.isMaximised.value).toBe(true)

  hidden.mockReturnValue(true)
  document.dispatchEvent(new Event('visibilitychange'))
  vi.mocked(Window.IsMaximised).mockResolvedValue(false)
  await state.updateMaximisedState()
  expect(state.isMaximised.value).toBe(true)
  expect(Window.IsMaximised).toHaveBeenCalledTimes(1)

  vi.mocked(Window.IsMaximised).mockResolvedValue(true)
  hidden.mockReturnValue(false)
  document.dispatchEvent(new Event('visibilitychange'))
  await Promise.resolve()
  expect(Window.IsMaximised).toHaveBeenCalledTimes(2)
  expect(state.isMaximised.value).toBe(true)
})

it('distinguishes minimising from returning to normal size', async () => {
  vi.mocked(Window.IsMaximised).mockResolvedValueOnce(true).mockResolvedValue(false)
  vi.mocked(Window.IsMinimised).mockResolvedValueOnce(true).mockResolvedValue(false)
  const state = mountWindow()
  await Promise.resolve()
  await state.updateMaximisedState()
  expect(state.isMaximised.value).toBe(true)
  await state.updateMaximisedState()
  expect(state.isMaximised.value).toBe(false)
})

it('discards a stale response that arrives after a newer resize', async () => {
  let resolve!: (value: boolean) => void
  vi.mocked(Window.IsMaximised).mockImplementationOnce(() => new Promise(done => { resolve = done }))
    .mockResolvedValue(false)
  const state = mountWindow()
  window.dispatchEvent(new Event('resize'))
  await Promise.resolve()
  resolve(true)
  await Promise.resolve()
  expect(state.isMaximised.value).toBe(false)
})
