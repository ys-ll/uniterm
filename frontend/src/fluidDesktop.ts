// A tab-local client without the main application, its bindings or profile store.
import { loadWasm } from './utils/rdpWasm'
import { normalizeRdpQuality, qualityExtensions } from './utils/rdpQuality'
import { REMOTE_KEY_SCANCODES } from './utils/remoteKeyboard'
import { proxyAuthToken } from './utils/webSocketUrl'

const screen = document.getElementById('screen')!
const headers = { 'X-Desktop': location.hash.slice(1) }
const post = (path: string) => fetch(path, { method: 'POST', headers, credentials: 'omit', redirect: 'error' })
let finished = false
function report(state: 'connected' | 'error' | 'disconnected') {
  if (finished) return
  finished = state !== 'connected'
  void post('/state/' + state).catch(() => {})
}
const fail = () => report('error')

async function start() {
  const response = await post('/session')
  if (!response.ok) throw new Error()
  const c = await response.json()
  if (c.type === 'vnc') {
    const { default: RFB } = await import('@novnc/novnc')
    const client = new RFB(screen, c.url, {
      credentials: { username: c.user, password: c.password },
      shared: c.shared, repeaterID: c.repeater
    })
    client.scaleViewport = true
    client.addEventListener('connect', () => report('connected'))
    client.addEventListener('securityfailure', fail)
    client.addEventListener('credentialsrequired', fail)
    client.addEventListener('disconnect', (event: any) => report(event.detail.clean ? 'disconnected' : 'error'))
    window.addEventListener('pagehide', () => client.disconnect())
    return
  }
  if (c.type === 'spice') {
    const { SpiceMainConn } = await import('./vendor/spice-html5.js')
    const client = new SpiceMainConn({
      uri: c.url, password: c.password, screen_id: screen.id,
      onerror: fail, onsuccess: () => report('connected')
    })
    window.addEventListener('pagehide', () => client.stop())
    return
  }
  if (c.type !== 'rdp') throw new Error()
  const mod = await loadWasm()
  const canvas = document.createElement('canvas')
  canvas.tabIndex = 0
  screen.append(canvas)
  const builder = new mod.SessionBuilder().username(c.user).password(c.password)
    .destination(c.host).proxyAddress(c.url).authToken(proxyAuthToken(c.url))
    .desktopSize(new mod.DesktopSize(c.width || Math.max(640, innerWidth), c.height || Math.max(480, innerHeight)))
    .renderCanvas(canvas)
  if (c.domain) builder.serverDomain(c.domain)
  builder.extension(new mod.Extension('enable_credssp', c.nla))
  builder.extension(new mod.Extension('enable_standard_rdp_security', c.legacy))
  builder.extension(new mod.Extension('autologon', !!c.password))
  for (const ext of qualityExtensions(normalizeRdpQuality(c.quality))) {
    builder.extension(new mod.Extension(ext.name, ext.value))
  }
  const session = await builder.connect()
  report('connected')
  const device = mod.DeviceEvent
  function send(...events: unknown[]) {
    const tx = new mod.InputTransaction()
    for (const event of events) tx.addEvent(event)
    session.applyInputs(tx)
  }
  function move(e: MouseEvent) {
    const r = canvas.getBoundingClientRect()
    const axis = (p: number, size: number, pixels: number) => Math.max(0, Math.min(pixels - 1, Math.floor(p * pixels / size)))
    return device.mouseMove(axis(e.clientX - r.left, r.width, canvas.width), axis(e.clientY - r.top, r.height, canvas.height))
  }
  canvas.oncontextmenu = e => e.preventDefault()
  canvas.onpointermove = e => send(move(e))
  canvas.onpointerdown = e => {
    canvas.focus()
    canvas.setPointerCapture(e.pointerId)
    send(move(e), device.mouseButtonPressed(e.button))
  }
  canvas.onpointerup = e => send(move(e), device.mouseButtonReleased(e.button))
  canvas.onwheel = e => {
    e.preventDefault()
    send(move(e), device.wheelRotations(true, Math.max(-1000, Math.min(1000, -Math.round(e.deltaY))), mod.RotationUnit.Pixel))
  }
  const pressed = new Set<number>()
  canvas.onkeydown = canvas.onkeyup = (e: KeyboardEvent) => {
    const code = REMOTE_KEY_SCANCODES[e.code]
    if (code === undefined) return
    e.preventDefault()
    if (e.type === 'keydown') {
      pressed.add(code)
      send(device.keyPressed(code))
    } else {
      pressed.delete(code)
      send(device.keyReleased(code))
    }
  }
  canvas.onblur = () => {
    for (const code of pressed) send(device.keyReleased(code))
    pressed.clear()
  }
  canvas.focus()
  await session.run()
  report('disconnected')
}
start().catch(fail)
