import { afterEach, expect, it, vi } from 'vitest'
import { useTerminalPlayback } from './useTerminalPlayback'

function setup() {
  let now = 0
  let pending: (() => void) | undefined
  vi.spyOn(performance, 'now').mockImplementation(() => now)
  vi.stubGlobal('requestAnimationFrame', (fn: () => void) => {
    pending = fn
    return 1
  })
  vi.stubGlobal('cancelAnimationFrame', () => { pending = undefined })
  const output: string[] = []
  const player = useTerminalPlayback(data => output.push(data), () => { output.length = 0 })
  player.load([0, 18, 50, 50, 51].map((time, i) => ({ time, type: 'o', data: String(i) })), 51)
  function advance(ms: number, draw = true) {
    now += ms
    if (draw) {
      const frame = pending
      pending = undefined
      frame?.()
    }
  }
  return { ...player, output, advance }
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('updates elapsed time during silence and resumes from the precise pause time', () => {
  const p = setup()
  p.togglePlay()
  p.advance(35000)
  expect(p.currentTime.value).toBe(35)
  expect(p.progressPercent.value).toBeCloseTo(3500 / 51)
  expect(p.output).toEqual(['0', '1'])
  p.advance(500, false)
  p.pause()
  p.advance(10000)
  expect(p.currentTime.value).toBe(35.5)
  p.togglePlay()
  p.advance(14500)
  expect(p.output).toEqual(['0', '1', '2', '3'])
})

it('settles elapsed time at the old speed before switching rates', () => {
  const p = setup()
  p.togglePlay()
  p.advance(35000, false)
  p.speed.value = 2
  p.advance(7500)
  expect(p.currentTime.value).toBe(50)
})

it('caps each gap at two seconds and carries frame overshoot across gaps', () => {
  const p = setup()
  p.skipIdle.value = true
  p.togglePlay()
  p.advance(4250)
  expect(p.currentTime.value).toBe(50.25)
  expect(p.duration.value).toBe(51)
  p.advance(750)
  expect(p.playing.value).toBe(false)
  expect(p.progressPercent.value).toBe(100)
  p.togglePlay()
  expect(p.output).toEqual(['0'])
})

it('seeks on the original timeline and preserves playback state on jumps', () => {
  const p = setup()
  p.togglePlay()
  p.seek(35)
  expect(p.output).toEqual(['0', '1'])
  p.jumpToNext()
  expect(p.playing.value).toBe(false)
  expect(p.currentTime.value).toBe(50)
  p.seek(1)
  p.togglePlay()
  p.jumpToNext()
  expect(p.playing.value).toBe(true)
  p.advance(1000)
  expect(p.currentTime.value).toBe(19)
  p.jumpToNext()
  p.jumpToNext()
  expect(p.playing.value).toBe(false)
  expect(p.output).toEqual(['0', '1', '2', '3', '4'])
})
