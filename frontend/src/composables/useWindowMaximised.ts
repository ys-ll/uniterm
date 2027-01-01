import { onMounted, onUnmounted, ref } from 'vue'
import { Window } from '@wailsio/runtime'

export function useWindowMaximised() {
  const isMaximised = ref(false)
  let revision = 0

  async function updateMaximisedState() {
    // Hiding invalidates pending reads. Windows clears WS_MAXIMIZE while minimised.
    const current = ++revision
    if (document.hidden) return
    try {
      const maximised = await Window.IsMaximised()
      if (!maximised && isMaximised.value && await Window.IsMinimised()) return
      if (current === revision && !document.hidden) isMaximised.value = maximised
    } catch {
      // Keep the last known state if the native window is unavailable.
    }
  }

  onMounted(() => {
    // Restoring to the same size can leave the WebView without a resize event.
    document.addEventListener('visibilitychange', updateMaximisedState)
    window.addEventListener('resize', updateMaximisedState)
    updateMaximisedState()
  })
  onUnmounted(() => {
    revision++
    document.removeEventListener('visibilitychange', updateMaximisedState)
    window.removeEventListener('resize', updateMaximisedState)
  })

  return { isMaximised, updateMaximisedState }
}
