// RDP tabs restored in the background are mounted hidden, so their viewport
// measures 0x0 and the adaptive size would fall back to 1280x720. Every tab
// lives in the same pane, so the last size measured by a visible tab is the
// right size for the hidden ones. Connecting at it avoids the resize (and,
// when the server ignores Display Control, the full reconnect) on first click.
export interface ViewportSize { width: number; height: number }

let last: ViewportSize | null = null

export function rememberViewport(width: number, height: number): void {
  if (Number.isFinite(width) && Number.isFinite(height) && width > 0 && height > 0) {
    last = { width, height }
  }
}

export function lastKnownViewport(): ViewportSize | null {
  return last
}

export function resetViewportMemory(): void {
  last = null
}

// Tabs restored together can start before the visible one has measured its
// pane. Give it a moment instead of guessing a default size.
export async function waitForViewport(timeoutMs: number, stepMs = 50): Promise<ViewportSize | null> {
  const deadline = Date.now() + timeoutMs
  while (!last && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, stepMs))
  }
  return last
}
