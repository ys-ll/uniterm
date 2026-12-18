// ── WASM module (lazy: the ~4MB engine only loads on the first ironrdp
// connect; when the package is absent the stub throws a friendly error). ──
export type RDPModule = any

// The pending load is shared by every RDP tab. The wasm-bindgen init function
// only skips work once an instance exists, so overlapping calls (for example
// several tabs restored at once) would each instantiate the engine. The later
// instance then replaces the earlier one under objects that still point into
// its memory, which traps with "memory access out of bounds".
let pending: Promise<RDPModule> | null = null

async function initWasm(): Promise<RDPModule> {
  const mod: any = await import('@ys-ll/ironrdp-wasm')
  await mod.default()
  try {
    // Keep protocol tracing quiet during normal use; retain warnings/errors.
    mod.setup?.('warn')
  } catch (_) {}
  return mod
}

export function loadWasm(): Promise<RDPModule> {
  pending ??= initWasm().catch(error => {
    pending = null // let the next connect try again
    throw error
  })
  return pending
}
