interface VncCursorTarget {
  _canvas: HTMLCanvasElement
  _cursor: {
    _canvas: HTMLCanvasElement
    _target: HTMLCanvasElement | null
    _hotSpot: { x: number; y: number }
    change(...args: any[]): void
    clear(): void
    detach(): void
    move(clientX: number, clientY: number): void
  }
}

// WebView2 does not reliably render noVNC's data-URI OS cursor (and can drop
// custom cursors entirely during fullscreen). We therefore force the software
// cursor path ourselves: a fixed, pointer-events-none canvas that mirrors
// whatever noVNC paints into its `_cursor._canvas`, shown both in and out of
// fullscreen and always following the pointer.
export function installVncCursor(rfb: VncCursorTarget, fullscreenRoot: HTMLElement): () => void {
  const target = rfb._canvas
  const cursor = rfb._cursor
  const overlay = document.createElement('canvas')
  overlay.setAttribute('aria-hidden', 'true')
  Object.assign(overlay.style, {
    position: 'fixed', pointerEvents: 'none', zIndex: '65535',
    userSelect: 'none', WebkitUserSelect: 'none', visibility: 'hidden',
  })
  fullscreenRoot.appendChild(overlay)

  let position: { x: number; y: number } | null = null
  // noVNC always clears the cursor (image size 0) when standing still over
  // the desktop; but then there is nothing to paint personale the OS cursor
  // would be hidden. We keep the last known position so a freshly-painted
  // image is shown immediately, while a cursor image drawn by the server on
  // pointer move is mirrored as-is.
  let hasImage = false

  function sync() {
    // Show the mirror whenever the pointer is inside the window AND a remote
    // cursor shape has been drawn; the native cursor on `target` is then
    // suppressed so the mirror is the only cursor. When no shape has been
    // delivered (some servers never send one), fall back to the system
    // default arrow on `target` so the pointer is still visible.
    const showMirror = !!position && hasImage && cursor._target === target
    overlay.style.visibility = showMirror ? 'visible' : 'hidden'
    // Setting a non-'' cursor keeps Chrome/WebView2 from resetting it to
    // 'auto' and re-showing the broken data-URI cursor.
    target.style.cursor = showMirror ? 'none' : 'default'
    if (showMirror) {
      overlay.style.left = `${position!.x - cursor._hotSpot.x}px`
      overlay.style.top = `${position!.y - cursor._hotSpot.y}px`
    }
  }

  function updateImage() {
    const w = cursor._canvas.width
    const h = cursor._canvas.height
    hasImage = w > 0 && h > 0
    if (hasImage) {
      overlay.width = w
      overlay.height = h
      overlay.getContext('2d')?.drawImage(cursor._canvas, 0, 0)
    }
    sync()
  }

  const originalChange = cursor.change
  const originalClear = cursor.clear
  const originalDetach = cursor.detach
  const originalMove = cursor.move
  const change = function (this: typeof cursor, ...args: any[]) {
    originalChange.apply(this, args)
    updateImage()
  }
  const clear = function (this: typeof cursor) {
    originalClear.call(this)
    updateImage()
  }
  const detach = function (this: typeof cursor) {
    originalDetach.call(this)
    sync()
  }
  const move = function (this: typeof cursor, clientX: number, clientY: number) {
    originalMove.call(this, clientX, clientY)
    position = { x: clientX, y: clientY }
    sync()
  }
  cursor.change = change
  cursor.clear = clear
  cursor.detach = detach
  cursor.move = move

  function onMove(event: MouseEvent) {
    position = { x: event.clientX, y: event.clientY }
    sync()
  }
  function onLeave(event: MouseEvent) {
    if (!event.relatedTarget) {
      position = null
      sync()
    }
  }
  // The remote cursor image has to be drawn on the mirror, so the native
  // (broken on WebView2) data-URI cursor must not fight over the canvas.
  target.style.cursor = 'none'
  document.addEventListener('fullscreenchange', sync)
  document.addEventListener('scroll', sync, true)
  window.addEventListener('mousemove', onMove, { passive: true, capture: true })
  window.addEventListener('mouseout', onLeave, { passive: true, capture: true })
  updateImage()

  return () => {
    document.removeEventListener('fullscreenchange', sync)
    document.removeEventListener('scroll', sync, true)
    window.removeEventListener('mousemove', onMove, true)
    window.removeEventListener('mouseout', onLeave, true)
    if (cursor.change === change) cursor.change = originalChange
    if (cursor.clear === clear) cursor.clear = originalClear
    if (cursor.detach === detach) cursor.detach = originalDetach
    if (cursor.move === move) cursor.move = originalMove
    target.style.cursor = ''
    overlay.remove()
  }
}
