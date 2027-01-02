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

  async function toggleMaximise(platform: string, afterToggle?: () => void) {
    if (platform === 'linux') await linuxMaximise()
    else Window.ToggleMaximise()
    setTimeout(() => {
      void updateMaximisedState()
      afterToggle?.()
    }, 100)
  }

  return { isMaximised, updateMaximisedState, toggleMaximise }
}

async function linuxMaximise() {
  const maximised = await Window.IsMaximised()
  if (maximised) {
    // Restore: use native unmaximise, then clear max size constraint
    Window.UnMaximise()
    Window.SetMaxSize(0, 0)
  } else {
    // Before native maximise, set max size to current screen dimensions
    // to prevent GTK from clamping to the wrong monitor's size.
    try {
      const current = await Window.GetScreen()
      if (current) {
        Window.SetMaxSize(current.Size.Width, current.Size.Height)
      }
    } catch {
      // Fallback: set large max size to disable any constraint
      Window.SetMaxSize(9999, 9999)
    }
    Window.Maximise()
  }
}
