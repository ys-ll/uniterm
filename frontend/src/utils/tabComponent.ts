import { h, type Component } from 'vue'

export type TabComponent = Component & { name?: string }

/**
 * Give a tab its own component whose name KeepAlive's `include` can match.
 *
 * This must be a wrapper, not a renamed clone of `base`: for components made
 * with defineAsyncComponent, KeepAlive matches the name of the *resolved*
 * component and ignores the name on the async wrapper. A renamed clone then
 * never matches, so the tab is unmounted on every switch (dropping live RDP
 * connections and terminal state) instead of being cached.
 */
export function createNamedTabComponent(base: Component, name: string): TabComponent {
  return {
    name,
    inheritAttrs: false,
    setup(_props, { attrs }) {
      return () => h(base, attrs)
    },
  }
}
