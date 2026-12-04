// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { observeRdpCanvas } from './rdpDiagnostics'

afterEach(() => { vi.useRealTimers() })

function canvasWith(getContext: Function) {
  const canvas = document.createElement('canvas')
  Object.defineProperty(canvas, 'getContext', { configurable: true, value: getContext })
  return canvas
}

function webgl() {
  return {
    MAX_TEXTURE_SIZE: 0x0d33,
    MAX_VIEWPORT_DIMS: 0x0d3a,
    drawingBufferWidth: 3194,
    drawingBufferHeight: 1910,
    getParameter: vi.fn((key: number) => key === 0x0d33 ? 4096 : [4096, 4096]),
    getError: vi.fn(() => 0),
    isContextLost: vi.fn(() => false),
    texImage2D: vi.fn((..._args: unknown[]) => {}),
    texSubImage2D: vi.fn((..._args: unknown[]) => {}),
    drawArrays: vi.fn((..._args: unknown[]) => {}),
  }
}

describe('RDP canvas diagnostics', () => {
  it('lets the engine select its context and preserves Canvas2D fallback and native calls', () => {
    const marker = Symbol('return value')
    const putImageData = vi.fn(function (this: unknown, ..._args: unknown[]) { expect(this).toBe(context); return marker })
    const context = { putImageData }
    const getContext = vi.fn((kind: string) => kind === '2d' ? context : null)
    const canvas = canvasWith(getContext)
    const log = vi.fn()
    const diagnostics = observeRdpCanvas(canvas, log)
    expect(getContext).not.toHaveBeenCalled()
    expect(canvas.getContext('webgl2')).toBeNull()
    expect(canvas.getContext('2d')).toBe(context)
    const image = { width: 640, height: 480, data: 'private pixel data' }
    expect(context.putImageData(image, 0, 0)).toBe(marker)
    context.putImageData(image, 0, 0)
    expect(putImageData).toHaveBeenCalledTimes(2)
    expect(putImageData).toHaveBeenCalledWith(image, 0, 0)
    expect(log).toHaveBeenCalledWith('renderer context unavailable: webgl2')
    expect(log.mock.calls.filter(([message]) => message.startsWith('first bitmap submitted'))).toHaveLength(1)
    expect(JSON.stringify(log.mock.calls)).not.toContain('private pixel data')
    expect(context.putImageData).toBe(putImageData)
    diagnostics.dispose()
    expect(canvas.getContext).toBe(getContext)
  })

  it('records the first upload and draw separately, including silent GL errors, without wrapping other canvases', () => {
    const originalGetContext = HTMLCanvasElement.prototype.getContext
    const gl = webgl()
    const upload = gl.texSubImage2D
    const draw = gl.drawArrays
    const canvas = canvasWith(() => gl)
    const log = vi.fn()
    const diagnostics = observeRdpCanvas(canvas, log)
    canvas.getContext('webgl2')
    expect(HTMLCanvasElement.prototype.getContext).toBe(originalGetContext)
    gl.texImage2D(0, 0, 0, 3194, 1910, 0, 0, 0, null)
    gl.getError.mockReturnValueOnce(0x0505)
    gl.texSubImage2D(0, 0, 10, 20, 100, 200, 0, 0, new Uint8Array(4), 0)
    expect(log).toHaveBeenCalledWith('first framebuffer upload: rect=10,20,100,200 pendingGlError=0x505 contextLost=false')
    expect(log.mock.calls.some(([message]) => message.startsWith('first draw submitted'))).toBe(false)
    gl.drawArrays(5, 0, 4)
    gl.drawArrays(5, 0, 4)
    expect(log.mock.calls.filter(([message]) => message.startsWith('first draw submitted'))).toHaveLength(1)
    expect(gl.texSubImage2D).toBe(upload)
    expect(gl.drawArrays).toBe(draw)
    expect(draw).toHaveBeenCalledTimes(2)
    diagnostics.dispose()
  })

  it('preserves renderer exceptions even when the log sink throws', () => {
    const failure = new Error('GPU allocation failed')
    const original = vi.fn(() => { throw failure })
    const context = { putImageData: original }
    const canvas = canvasWith(() => context)
    const diagnostics = observeRdpCanvas(canvas, () => { throw new Error('log unavailable') })
    expect(canvas.getContext('2d')).toBe(context)
    expect(() => context.putImageData()).toThrow(failure)
    expect(context.putImageData).toBe(original)
    diagnostics.dispose()
  })

  it('reports a missing first frame, then removes timers, hooks and event listeners on teardown', () => {
    vi.useFakeTimers()
    const gl = webgl()
    const originalDraw = gl.drawArrays
    const canvas = canvasWith(() => gl)
    const log = vi.fn()
    const diagnostics = observeRdpCanvas(canvas, log)
    canvas.getContext('webgl2')
    canvas.dispatchEvent(new Event('webglcontextlost'))
    expect(log).toHaveBeenCalledWith('canvas webglcontextlost: ')
    vi.advanceTimersByTime(10_000)
    expect(log.mock.calls.some(([message]) => message.startsWith('no frame submitted after 10s: renderer=webgl2 upload=false submitted=false'))).toBe(true)
    diagnostics.dispose()
    expect(gl.drawArrays).toBe(originalDraw)
    const calls = log.mock.calls.length
    canvas.dispatchEvent(new Event('webglcontextlost'))
    vi.advanceTimersByTime(10_000)
    diagnostics.dispose()
    expect(log).toHaveBeenCalledTimes(calls)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('cancels the first-frame deadline on early teardown and can observe the same canvas on reconnect', () => {
    vi.useFakeTimers()
    const gl = webgl()
    const canvas = canvasWith(() => gl)
    const firstLog = vi.fn()
    const first = observeRdpCanvas(canvas, firstLog)
    canvas.getContext('webgl2')
    first.dispose()
    const secondLog = vi.fn()
    const second = observeRdpCanvas(canvas, secondLog)
    canvas.getContext('webgl2')
    gl.drawArrays()
    vi.advanceTimersByTime(10_000)
    expect(firstLog.mock.calls.some(([message]) => message.startsWith('no frame submitted'))).toBe(false)
    expect(secondLog.mock.calls.some(([message]) => message.startsWith('no frame submitted'))).toBe(false)
    expect(secondLog.mock.calls.filter(([message]) => message.startsWith('first draw submitted'))).toHaveLength(1)
    second.dispose()
  })
})
