import { createApp } from 'vue'
import { createPinia } from 'pinia'
import {
  ElAutocomplete,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElConfigProvider,
  ElDialog,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElInputNumber,
  ElLoading,
  ElOption,
  ElPopover,
  ElRadio,
  ElRadioButton,
  ElRadioGroup,
  ElSelect,
  ElSlider,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
  ElTooltip,
  ElTreeSelect,
} from 'element-plus'
import 'element-plus/dist/index.css'
import '@fontsource-variable/jetbrains-mono'
import App from './App.vue'
import './style.css'
import './tools.css'
import { Window } from '@wailsio/runtime'
import { useSettingsStore } from './stores/settingsStore'
import { setLocale } from './i18n'
import { ensureFontsLoaded } from './utils/fontPreload'

Window.SetTitle('uniTerm')

// Warm the bundled UI/terminal webfont before mount. DOM font loading is
// lazy — without this explicit request the 'JetBrains Mono Variable' fetch
// only starts when some element first lays out with the face, and anything
// measuring the font before then (xterm's char-size measurement on a
// restored-session terminal) reads fallback metrics. Requesting it here puts
// the fetch in flight for both the --font-mono UI text and the terminal, so
// the first paint already uses the real face and cell sizes measure correctly.
void ensureFontsLoaded('JetBrains Mono Variable', 13, 400)

// Set ElDialog draggable by default
if (ElDialog.props) {
  ElDialog.props.draggable = { type: Boolean, default: true }
}

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
// Register only the Element Plus components used by templates (plus the
// v-loading directive) instead of the full plugin, so unused components stay
// out of the bundle. Keep this list in sync with <el-*> tags in the templates.
for (const component of [
  ElAutocomplete,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElConfigProvider,
  ElDialog,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElInputNumber,
  ElOption,
  ElPopover,
  ElRadio,
  ElRadioButton,
  ElRadioGroup,
  ElSelect,
  ElSlider,
  ElSwitch,
  ElTable,
  ElTableColumn,
  ElTag,
  ElTooltip,
  ElTreeSelect,
  ElLoading,
]) {
  app.use(component)
}

const settingsStore = useSettingsStore()
// Load the active locale chunk before mount (default 'system' → resolves from
// navigator.language, zero IPC) so the first paint is already in the user's
// language; init() re-resolves with the persisted preference once loaded.
// Not a top-level await: blocking module completion delays the page load event
// and Wails' window Show(). The promise chain only defers mount until the
// locale chunk is ready, and falls back to mounting even if that load fails.
const mountApp = () => app.mount('#app')
setLocale('system').then(mountApp, mountApp)
// Fire settings init without awaiting: top-level await here used to block the
// module's completion, which delayed the page load event, which delayed Wails'
// window Show() — seconds of dock-icon-but-no-window on slow first paint. All
// settings consumers are reactive (computed/watch/template), so values apply
// themselves once init lands. applyTheme() on the loaded defaults runs before
// mount anyway (init() calls it synchronously after its awaits settle).
settingsStore.init()

// Global IME guard: swallow keydown/keyup events consumed by an IME
// composition (e.g. Enter confirming a candidate word) before any
// element-level handler mistakes them for app shortcuts. xterm terminals are
// exempt — they manage their own IME pipeline.
//
// keydown: isComposing is the standard signal; keyCode 229 is the phantom code
// WKWebView reports for composition keystrokes where isComposing is unreliable.
//
// keyup: the commit key's keyup arrives AFTER compositionend, so isComposing
// is already false there. Track state via composition events instead: while
// composing, keyups are blocked; on compositionend exactly one keyup (the
// commit key's) is blocked. A real (non-IME) keydown disarms the pending
// swallow, so a mouse-click commit (no keyup) cannot swallow the user's next
// keystroke.
{
  const inTerminal = (t: EventTarget | null) =>
    !!(t as Element | null)?.closest?.('.xterm, [data-remote-keyboard="true"], [data-remote-ime="true"]')
  let inComposition = false
  let swallowNextKeyup = false

  document.addEventListener('keydown', (e) => {
    if (inTerminal(e.target)) return
    // keyCode is deprecated, but 229 is kept deliberately: WKWebView (macOS)
    // reports composition keystrokes as the phantom keyCode 229, and `key`
    // ("Process") is not reliably set there.
    if (e.isComposing || e.key === 'Process' || e.keyCode === 229) {
      e.stopPropagation()
      return
    }
    // A real keystroke invalidates a pending swallow.
    swallowNextKeyup = false
  }, true)

  document.addEventListener('compositionstart', () => {
    inComposition = true
    swallowNextKeyup = false
  }, true)

  document.addEventListener('compositionend', () => {
    inComposition = false
    swallowNextKeyup = true
  }, true)

  document.addEventListener('keyup', (e) => {
    if (inTerminal(e.target)) return
    if (inComposition || swallowNextKeyup) {
      swallowNextKeyup = false
      e.stopPropagation()
    }
  }, true)
}

// Global context menu closer: broadcast to all menu components via window event.
// A right-click landing on one of our own menus must NOT close it — the menu
// stays put and nothing happens (same as native menus), so skip the broadcast
// for events targeting our menu surfaces (.stop on the menu root can't do this
// because this listener runs in the capture phase, before the event gets there).
document.addEventListener('contextmenu', (e) => {
  const t = e.target as HTMLElement | null
  if (t?.closest('.conn-context-menu') || t?.closest('.menu-submenu')) return
  window.dispatchEvent(new CustomEvent('global:close-context-menus'))
}, true)

// Native-drag promotion guard (WebView2 renderer-kill mitigation).
//
// An un-preventDefaulted mouse drag whose default action stays alive can
// promote into a native OLE drag mid-gesture. On WebView2 131.x that drag
// sequence can end with Edge killing the renderer over a failed proprietary
// LocalFrameHost message deserialization — a silent kind=1 renderer exit with
// no dump, and the webview reloads (the "UI quits and reloads" symptom seen
// when dragging the ZMODEM transfer panel). See commit d9386261 for the
// original resizer investigation; every custom resizer already calls
// preventDefault on its mousedown, this net covers everything that does not.
//
// Default-deny dragstart: a drag starting anywhere outside the explicit
// draggable surfaces is cancelled at capture phase. Every legitimate HTML5
// drag source in the app (tabs, SFTP file rows, quick commands, sidebar trees,
// dock panels, …) carries draggable="true", so the allowlist is a single
// selector. Trade-off: dragging selected text inside editors is disabled —
// those gestures are rare and were the remaining promotion path.
document.addEventListener('dragstart', (e) => {
  const t = e.target as Element | null
  if (t?.closest?.('[draggable="true"]')) return
  e.preventDefault()
}, true)

// Element Plus's useDraggable starts dialog-header drags with a raw mousedown
// (no preventDefault — third-party code we cannot patch in place). The header
// drag itself is pure JS translation and does not need the default action, so
// kill it in capture phase: the dialog still drags normally, the
// native-drag promotion path is cut. Clicks (e.g. the close button) are
// unaffected — preventDefault on mousedown does not suppress click.
document.addEventListener('mousedown', (e) => {
  const t = e.target as Element | null
  if (t?.closest?.('.el-dialog__header')) e.preventDefault()
}, true)

interface EditableSelectionSnapshot {
  target: HTMLElement
  start?: number | null
  end?: number | null
  range?: Range
}

const isEditableTarget = (target: EventTarget | null): target is HTMLElement => {
  if (!(target instanceof HTMLElement)) return false
  return target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable
}

let rightClickSelection: EditableSelectionSnapshot | null = null

function captureEditableSelection(target: HTMLElement): EditableSelectionSnapshot {
  if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA') {
    const input = target as HTMLInputElement | HTMLTextAreaElement
    return { target, start: input.selectionStart, end: input.selectionEnd }
  }
  const selection = window.getSelection()
  if (selection && selection.rangeCount > 0) {
    const range = selection.getRangeAt(0)
    if (target.contains(range.commonAncestorContainer)) {
      return { target, range: range.cloneRange() }
    }
  }
  return { target }
}

function restoreEditableSelection(snapshot: EditableSelectionSnapshot) {
  const { target } = snapshot
  target.focus()
  if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA') {
    const input = target as HTMLInputElement | HTMLTextAreaElement
    if (typeof snapshot.start === 'number' && typeof snapshot.end === 'number') {
      input.setSelectionRange(snapshot.start, snapshot.end)
    }
    return
  }
  if (snapshot.range) {
    const selection = window.getSelection()
    selection?.removeAllRanges()
    selection?.addRange(snapshot.range.cloneRange())
  }
}

document.addEventListener('mousedown', (e) => {
  if (e.button !== 2 || !isEditableTarget(e.target)) {
    if (e.button === 0) rightClickSelection = null
    return
  }
  const target = e.target
  rightClickSelection = captureEditableSelection(target)
  e.preventDefault()
}, true)

document.addEventListener('select', (e) => {
  const target = e.target
  if (rightClickSelection?.target === target &&
      (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement)) {
    const sel = target as HTMLInputElement | HTMLTextAreaElement
    if (typeof rightClickSelection.start === 'number' &&
        typeof rightClickSelection.end === 'number' &&
        (sel.selectionStart !== rightClickSelection.start ||
         sel.selectionEnd !== rightClickSelection.end)) {
      restoreEditableSelection(rightClickSelection)
    }
  }
}, true)

document.addEventListener('contextmenu', (e) => {
  const target = e.target as HTMLElement
  // Read-only log-path toast and selectable plain-text hints (.copyable-text,
  // e.g. the delete-confirm name): offer the in-app copy/select-all menu.
  const copyable = target.closest('.msg-copyable, .copyable-text') as HTMLElement | null
  if (copyable) {
    e.preventDefault()
    const content = (copyable.querySelector('.el-message__content') as HTMLElement) || copyable
    window.dispatchEvent(new CustomEvent('input:contextmenu', {
      detail: { x: e.clientX, y: e.clientY, target: content, readonly: true }
    }))
    return
  }
  const tag = target.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || target.isContentEditable) {
    e.preventDefault()
    if (rightClickSelection?.target === target) {
      restoreEditableSelection(rightClickSelection)
    }
    rightClickSelection = null
    window.dispatchEvent(new CustomEvent('input:contextmenu', {
      detail: { x: e.clientX, y: e.clientY, target }
    }))
    return
  }
  e.preventDefault()
})
