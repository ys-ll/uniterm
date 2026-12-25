import { ref, watch, type Ref, type WatchSource } from 'vue'

// Keep a component mounted once its visibility flag has become true. Used to
// defer loading heavy dialogs/panels until they are first opened while keeping
// their open/close lifecycle intact afterwards.
export function useLazyMount(visible: WatchSource<boolean>): Ref<boolean> {
  const mounted = ref(false)
  watch(visible, (open) => {
    if (open) mounted.value = true
  }, { immediate: true })
  return mounted
}
