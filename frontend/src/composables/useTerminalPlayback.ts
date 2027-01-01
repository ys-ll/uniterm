import { computed, ref, shallowRef, watch } from 'vue'
import type { CastEvent } from '../services/terminalRecorder'

const idleLimit = 2

export function useTerminalPlayback(write: (data: string) => void, reset: () => void) {
  const events = shallowRef<CastEvent[]>([])
  const playing = ref(false)
  const currentTime = ref(0)
  const duration = ref(0)
  const speed = ref(1)
  const skipIdle = ref(false)
  const next = ref(0)
  const hasNext = computed(() => next.value < events.value.length)
  const progressPercent = computed(() => duration.value
    ? currentTime.value / duration.value * 100
    : next.value ? 100 : 0)
  let frame: number | undefined
  let lastTick = 0

  function pause() {
    if (frame !== undefined) cancelAnimationFrame(frame)
    frame = undefined
    if (playing.value) tick()
    playing.value = false
  }

  function load(rows: CastEvent[], seconds: number) {
    pause()
    events.value = rows.filter(e => e.type === 'o' || e.type === 'i')
    duration.value = seconds
    currentTime.value = next.value = 0
  }

  function renderUntil(target: number) {
    let i = next.value
    while (i < events.value.length && events.value[i].time <= target) {
      write(events.value[i++].data)
    }
    next.value = i
    currentTime.value = target
    if (!hasNext.value && target >= duration.value) {
      playing.value = false
      if (frame !== undefined) cancelAnimationFrame(frame)
      frame = undefined
    }
  }

  function tick(rate = speed.value, skip = skipIdle.value) {
    const now = performance.now()
    let target = currentTime.value + (now - lastTick) * rate / 1000
    lastTick = now
    if (skip) {
      // Keep original timestamps and carry any excess frame time across gaps.
      for (let i = next.value; i < events.value.length; i++) {
        const end = events.value[i].time
        const start = i ? events.value[i - 1].time : 0
        const cutoff = Math.max(currentTime.value, start + idleLimit)
        if (end > cutoff && target >= cutoff) target = end + (target - cutoff)
        if (target < end) break
      }
    }
    renderUntil(Math.min(target, duration.value))
  }

  watch([speed, skipIdle], (_, [rate, skip]) => {
    if (playing.value) tick(rate, skip)
  }, { flush: 'sync' })

  function animate() {
    frame = undefined
    if (!playing.value) return
    tick()
    if (playing.value) frame = requestAnimationFrame(animate)
  }

  function seek(seconds: number) {
    pause()
    reset()
    next.value = 0
    renderUntil(seconds)
  }

  function togglePlay() {
    if (playing.value) return pause()
    if (!events.value.length) return
    if (!hasNext.value && currentTime.value >= duration.value) seek(0)
    playing.value = true
    lastTick = performance.now()
    animate()
  }

  function jumpToNext() {
    if (!hasNext.value) return
    lastTick = performance.now()
    renderUntil(events.value[next.value].time)
  }

  return {
    events, playing, currentTime, duration, speed, skipIdle, progressPercent, hasNext,
    load, togglePlay, pause, seek, jumpToNext,
  }
}
