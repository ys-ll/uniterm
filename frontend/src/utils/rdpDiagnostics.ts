// Observe only the canvas owned by this session. Do not acquire a context
// here: doing so would choose the renderer before IronRDP gets to choose it.
export function observeRdpCanvas(canvas: HTMLCanvasElement, log: (message: string) => void) {
  let disposed = false
  let uploaded = false
  let submitted = false
  let renderer = 'uninitialized'
  const restores: (() => void)[] = []
  const contexts = new Set<RenderingContext>()
  const emit = (message: string) => {
    // A diagnostic must never turn a successful renderer call into a failure.
    try { log(message) } catch (_) {}
  }

  function snapshot(event: string) {
    try {
      const bounds = canvas.getBoundingClientRect()
      const style = getComputedStyle(canvas)
      emit(`${event}: renderer=${renderer} upload=${uploaded} submitted=${submitted} canvas=${canvas.width}x${canvas.height} css=${Math.round(bounds.width)}x${Math.round(bounds.height)} display=${style.display} visibility=${style.visibility} page=${document.visibilityState} focused=${document.hasFocus()}`)
    } catch (_) {}
  }

  // Restore the original property descriptor (usually inherited). Temporary
  // wrappers on native methods must preserve their receiver and return value.
  function wrap(target: object, name: string, make: (original: Function, restore: () => void) => Function) {
    const object = target as Record<string, any>
    const original = object[name]
    if (typeof original !== 'function') return
    const descriptor = Object.getOwnPropertyDescriptor(target, name)
    let wrapper: Function
    const restore = () => {
      if (object[name] !== wrapper) return
      if (descriptor) Object.defineProperty(target, name, descriptor)
      else delete object[name]
    }
    try {
      wrapper = make(original, restore)
      Object.defineProperty(target, name, { configurable: true, writable: true, value: wrapper })
      restores.push(restore)
    } catch (_) { emit(`canvas diagnostics unavailable: ${name}`) }
  }

  function once(target: object, name: string, after: (args: any[]) => void) {
    wrap(target, name, (original, restore) => function (this: unknown, ...args: any[]) {
      let result: unknown
      try {
        result = original.apply(this, args)
      } catch (error) {
        emit(`renderer ${name} threw: ${String(error)}`)
        throw error
      } finally { restore() }
      try { after(args) } catch (_) {}
      return result
    })
  }

  function observeContext(kind: string, context: RenderingContext) {
    if (contexts.has(context)) return
    contexts.add(context)
    renderer = kind
    emit(`renderer selected: ${kind}`)
    if (kind === 'webgl2' || kind === 'webgl' || kind === 'experimental-webgl') {
      const gl = context as WebGLRenderingContext
      // Reading a pending GL error once at each startup milestone also catches
      // failures which WebGL reports without throwing a JavaScript exception.
      const glState = () => `pendingGlError=0x${gl.getError().toString(16)} contextLost=${gl.isContextLost()}`
      try {
        emit(`renderer limits: maxTextureSize=${gl.getParameter(gl.MAX_TEXTURE_SIZE)} maxViewport=${String(gl.getParameter(gl.MAX_VIEWPORT_DIMS))} drawingBuffer=${gl.drawingBufferWidth}x${gl.drawingBufferHeight}`)
      } catch (_) {}
      once(gl, 'texImage2D', args => emit(`texture allocation: size=${args[3]}x${args[4]} ${glState()}`))
      once(gl, 'texSubImage2D', args => {
        uploaded = true
        emit(`first framebuffer upload: rect=${args[2]},${args[3]},${args[4]},${args[5]} ${glState()}`)
      })
      once(gl, 'drawArrays', () => {
        submitted = true
        emit(`first draw submitted: ${glState()}`)
        snapshot('first draw layout')
      })
    } else if (kind === '2d') {
      once(context, 'putImageData', args => {
        uploaded = submitted = true
        emit(`first bitmap submitted: size=${args[0]?.width}x${args[0]?.height}`)
        snapshot('first draw layout')
      })
    }
  }

  wrap(canvas, 'getContext', original => function (this: HTMLCanvasElement, ...args: any[]) {
    const kind = String(args[0])
    let context: RenderingContext | null
    try { context = original.apply(this, args) }
    catch (error) {
      emit(`renderer context failed: ${kind}: ${String(error)}`)
      throw error
    }
    // Leave both a successful context and a renderer's fallback path intact.
    try {
      if (context) observeContext(kind, context)
      else emit(`renderer context unavailable: ${kind}`)
    } catch (_) {}
    return context
  })

  const contextEvent = (event: Event) => {
    const detail = (event as WebGLContextEvent).statusMessage || ''
    emit(`canvas ${event.type}: ${detail}`)
    snapshot(event.type)
  }
  const events = ['webglcontextcreationerror', 'webglcontextlost', 'webglcontextrestored', 'contextlost', 'contextrestored']
  for (const event of events) canvas.addEventListener(event, contextEvent)

  // This is a diagnostic deadline, not a connection timeout. A hidden page may
  // throttle requestAnimationFrame; include visibility instead of disconnecting.
  const timer = setTimeout(() => {
    if (!submitted) snapshot('no frame submitted after 10s')
  }, 10_000)

  return {
    snapshot,
    dispose() {
      if (disposed) return
      disposed = true
      clearTimeout(timer)
      snapshot('renderer stopped')
      for (const restore of restores.reverse()) restore()
      for (const event of events) canvas.removeEventListener(event, contextEvent)
    },
  }
}

const RDP_ENGINE_LOG_PATTERN = /ironrdp|egfx|drdynvc|cliprdr|fastpath|rdp|webgl|canvas|tex(?:sub)?image|bitmap|surface|progressive|clearcodec|rfx|pdu|panicked|unreachable|wasm|memory access out of bounds/i
const MAX_ENGINE_LOGS = 40
const MAX_ENGINE_LOG_LENGTH = 400

function formatDiagnosticArg(arg: unknown): string {
  if (typeof arg === 'string') return arg
  if (arg instanceof Error) return arg.stack ? `${arg.message} (${arg.stack.split('\n')[0]})` : arg.message
  try {
    return typeof arg === 'object' && arg !== null ? JSON.stringify(arg) : String(arg)
  } catch (_) {
    return String(arg)
  }
}

function formatDiagnosticLine(args: unknown[]): string {
  // Strip CSS %c format directives that tracing-wasm injects into console calls.
  const parts: string[] = []
  let skipNextStyle = 0
  for (const arg of args) {
    if (skipNextStyle > 0 && typeof arg === 'string') {
      skipNextStyle--
      continue
    }
    if (typeof arg === 'string' && arg.includes('%c')) {
      const count = (arg.match(/%c/g) || []).length
      skipNextStyle += count
      const cleaned = arg.replace(/%c/g, '').trim()
      if (cleaned) parts.push(cleaned)
      continue
    }
    const formatted = formatDiagnosticArg(arg).trim()
    if (formatted) parts.push(formatted)
  }
  const text = parts.join(' ').replace(/\s+/g, ' ').trim()
  return text.length > MAX_ENGINE_LOG_LENGTH ? `${text.slice(0, MAX_ENGINE_LOG_LENGTH)}...` : text
}

/**
 * Forwards IronRDP WASM warnings/errors (tracing-wasm & console_error_panic_hook)
 * and uncaught runtime/WASM errors into the app's RDP diagnostic log while a
 * session is active. Bounded so noisy streams cannot flood ~/.uniterm/uniterm.log.
 */
export function observeRdpEngineLogs(log: (message: string) => void) {
  let disposed = false
  let count = 0
  const emit = (prefix: string, text: string) => {
    if (disposed || !text || count >= MAX_ENGINE_LOGS) return
    count++
    const suffix = count === MAX_ENGINE_LOGS ? ' (engine log limit reached)' : ''
    try { log(`${prefix}: ${text}${suffix}`) } catch (_) {}
  }

  const restores: (() => void)[] = []
  for (const level of ['warn', 'error'] as const) {
    const original = console[level]
    if (typeof original !== 'function') continue
    const descriptor = Object.getOwnPropertyDescriptor(console, level)
    const wrapper = function (this: unknown, ...args: unknown[]) {
      try {
        const text = formatDiagnosticLine(args)
        if (RDP_ENGINE_LOG_PATTERN.test(text)) emit(`engine ${level}`, text)
      } catch (_) {}
      return original.apply(this, args)
    }
    try {
      Object.defineProperty(console, level, { configurable: true, writable: true, value: wrapper })
      restores.push(() => {
        if (console[level] !== wrapper) return
        if (descriptor) Object.defineProperty(console, level, descriptor)
        else delete (console as unknown as Record<string, unknown>)[level]
      })
    } catch (_) {}
  }

  const onError = (event: ErrorEvent) => {
    const text = formatDiagnosticLine([event.message || event.error])
    if (text) emit('window error', text)
  }
  const onRejection = (event: PromiseRejectionEvent) => {
    const text = formatDiagnosticLine([event.reason])
    if (text && RDP_ENGINE_LOG_PATTERN.test(text)) emit('unhandled rejection', text)
  }
  window.addEventListener('error', onError)
  window.addEventListener('unhandledrejection', onRejection)

  return {
    dispose() {
      if (disposed) return
      disposed = true
      for (const restore of restores.reverse()) restore()
      window.removeEventListener('error', onError)
      window.removeEventListener('unhandledrejection', onRejection)
    },
  }
}
