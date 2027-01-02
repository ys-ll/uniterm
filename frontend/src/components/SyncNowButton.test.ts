// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import SyncNowButton from './SyncNowButton.vue'

it('renders both buttons and sends one command per click without global UI plugins', async () => {
  const onSync = vi.fn()
  const syncing = ref(false)
  const host = document.body.appendChild(document.createElement('div'))
  const app = createApp(() => h(SyncNowButton, { onSync, syncing: syncing.value, disabled: false }))
  app.mount(host)
  try {
    const buttons = host.querySelectorAll('button')
    expect(buttons).toHaveLength(2)
    const [main, toggle] = Array.from(buttons)
    main.click()
    for (const index of [0, 1, 2]) {
      toggle.click()
      await nextTick()
      expect(toggle.getAttribute('aria-expanded')).toBe('true')
      const items = document.querySelectorAll<HTMLElement>('[role="menuitem"]')
      expect(items).toHaveLength(3)
      items[index].click()
      await nextTick()
      expect(toggle.getAttribute('aria-expanded')).toBe('false')
    }
    main.click()
    syncing.value = true
    await nextTick()
    expect(main.disabled && toggle.disabled).toBe(true)
    expect(onSync.mock.calls).toEqual([['auto'], ['auto'], ['push'], ['pull'], ['auto']])
  } finally {
    app.unmount()
    host.remove()
  }
})
