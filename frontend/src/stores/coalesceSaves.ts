// Build the next snapshot only when the previous bridge call has settled.
// Callers arriving during a write share one trailing save of the latest state.
export function coalesceSaves(saveLatest: () => Promise<void>): () => Promise<void> {
  let running: Promise<void> | undefined
  let dirty = false

  async function drain() {
    try {
      do {
        dirty = false
        await saveLatest()
      } while (dirty)
    } finally {
      running = undefined
    }
  }

  return () => {
    dirty = true
    return running ??= drain()
  }
}
