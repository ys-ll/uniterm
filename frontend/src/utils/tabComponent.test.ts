// @vitest-environment jsdom
import { describe, expect, it, vi } from 'vitest'
import { createApp, defineAsyncComponent, defineComponent, h, KeepAlive, nextTick, onActivated, onMounted, onUnmounted, ref, type Component } from 'vue'
import { createNamedTabComponent } from './tabComponent'

function probe(name: string) {
  const calls = { mounted: 0, unmounted: 0, activated: 0 }
  const component = defineComponent({
    name,
    props: { label: String },
    emits: ['close'],
    setup(props, { emit }) {
      onMounted(() => { calls.mounted++ })
      onUnmounted(() => { calls.unmounted++ })
      onActivated(() => { calls.activated++ })
      return () => h('button', { onClick: () => emit('close', props.label) }, props.label)
    },
  })
  return { calls, component }
}

const lazy = (component: Component) => defineAsyncComponent(() => Promise.resolve(component))

async function settle() {
  for (let i = 0; i < 5; i++) { await Promise.resolve(); await nextTick() }
}

describe('createNamedTabComponent', () => {
  it('keeps async tabs cached across switches and evicts them on close', async () => {
    const a = probe('TerminalTabContent')
    const b = probe('RDPTabContent')
    const tabs: Record<string, Component> = {
      a: createNamedTabComponent(lazy(a.component), 'tab-a'),
      b: createNamedTabComponent(lazy(b.component), 'tab-b'),
    }
    const active = ref('a')
    const include = ref(['tab-a', 'tab-b'])
    const onClose = vi.fn()
    const root = document.createElement('div')
    const app = createApp({
      render: () => h(KeepAlive, { include: include.value }, () =>
        h(tabs[active.value], { key: active.value, label: active.value, onClose })),
    })
    app.mount(root)
    await settle()

    for (const id of ['b', 'a', 'b', 'a']) {
      active.value = id
      await settle()
    }
    expect(a.calls).toMatchObject({ mounted: 1, unmounted: 0 })
    expect(b.calls).toMatchObject({ mounted: 1, unmounted: 0 })
    expect(b.calls.activated).toBeGreaterThan(0)

    // Props and listeners still reach the real component.
    root.querySelector('button')!.click()
    expect(onClose).toHaveBeenCalledWith('a')

    // Closing the hidden tab must still tear it down.
    include.value = ['tab-a']
    await settle()
    expect(b.calls.unmounted).toBe(1)
    app.unmount()
  })
})
