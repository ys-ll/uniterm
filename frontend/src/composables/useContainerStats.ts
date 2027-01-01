import { onBeforeUnmount, onMounted, ref, shallowRef, type Ref } from 'vue'
import { stats } from '../services/containerClient'
import type { ContainerInfo, ContainerStats } from '../types/container'

export function useContainerStats(root: Ref<HTMLElement | null>, connId: string) {
  const interval = ref(5)
  const error = ref('')
  const samples = shallowRef(new Map<string, ContainerStats>())
  let visible = false
  let running = false
  let timer: ReturnType<typeof setTimeout> | undefined
  let observer: IntersectionObserver

  function sample(row: ContainerInfo) {
    if (row.state !== 'running') return
    return samples.value.get(row.id.slice(0, 12)) ?? samples.value.get('name:' + row.name)
  }

  function schedule() {
    clearTimeout(timer)
    if (visible && !document.hidden && interval.value > 0 && !running) {
      timer = setTimeout(refresh, interval.value * 1000)
    }
  }

  async function refresh() {
    if (running || !visible || document.hidden) return
    clearTimeout(timer)
    running = true
    try {
      const data = await stats(connId)
      const next = new Map<string, ContainerStats>()
      for (const s of data ?? []) {
        if (s.id) next.set(s.id.slice(0, 12), s)
        if (s.name) next.set('name:' + s.name, s)
      }
      samples.value = next
      error.value = ''
    } catch (e: any) {
      error.value = e?.message || String(e)
      interval.value = 0
    } finally {
      running = false
      schedule()
    }
  }

  function update() {
    clearTimeout(timer)
    if (interval.value) void refresh()
  }

  onMounted(() => {
    observer = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting
      update()
    })
    observer.observe(root.value!)
    document.addEventListener('visibilitychange', update)
  })
  onBeforeUnmount(() => {
    visible = false
    clearTimeout(timer)
    observer?.disconnect()
    document.removeEventListener('visibilitychange', update)
  })
  return { interval, error, sample, refresh, update }
}
