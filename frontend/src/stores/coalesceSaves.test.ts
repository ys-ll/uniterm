import { expect, it } from 'vitest'
import { coalesceSaves } from './coalesceSaves'

it('bounds full snapshots during a burst and persists the final state', async () => {
  let release!: () => void
  const slow = new Promise<void>(resolve => { release = resolve })
  const writes: number[] = []
  let state = 0
  const save = coalesceSaves(async () => {
    writes.push(state)
    await slow
  })
  const first = save()
  for (let i = 1; i <= 100; i++) {
    state = i
    expect(save()).toBe(first)
  }
  expect(writes).toEqual([0])
  release()
  await first
  expect(writes).toEqual([0, 100])
  state++
  await save()
  expect(writes).toEqual([0, 100, 101])
})
