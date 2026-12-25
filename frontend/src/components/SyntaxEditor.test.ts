// @vitest-environment jsdom
// Covers SyntaxEditor's default line wrapping and the optional errorLine
// prop backed by a CodeMirror field (used by JSON live validation).
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, reactive } from 'vue'
import { createPinia } from 'pinia'
import SyntaxEditor from './SyntaxEditor.vue'

vi.mock('@wailsio/runtime', () => {
  const stub: any = new Proxy(function () {}, {
    get: (_t, k) => (k === Symbol.toPrimitive ? undefined : stub),
    apply: () => stub,
    construct: () => stub,
  })
  return { Clipboard: { Text: vi.fn() }, Create: stub, ...stub }
})
vi.mock('../composables/useClipboardWrite', () => ({ writeClipboard: vi.fn() }))
vi.mock('../i18n', () => ({ useI18n: () => ({ t: (k: string) => k }) }))
vi.mock('../stores/settingsStore', () => ({
  useSettingsStore: () => ({ resolvedAppTheme: 'light' }),
}))

const mounted: ReturnType<typeof createApp>[] = []

function mountEditor(props: Record<string, any> | (() => Record<string, any>)) {
  if (!window.matchMedia) {
    window.matchMedia = (() => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
      addListener() {},
      removeListener() {},
    })) as any
  }
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp({
    render: () => h(SyntaxEditor, typeof props === 'function' ? props() : props),
  })
  app.use(createPinia())
  mounted.push(app)
  app.mount(root)
  return root
}

// SyntaxEditor loads its CodeMirror core (and grammar) asynchronously, so
// tests wait for the editor DOM to appear instead of a fixed tick count.
async function settle(root: HTMLElement) {
  const deadline = Date.now() + 3000
  while (!root.querySelector('.cm-content')) {
    if (Date.now() > deadline) throw new Error('timed out waiting for editor')
    await new Promise(resolve => setTimeout(resolve, 10))
    await nextTick()
  }
  await nextTick()
}

afterEach(() => {
  mounted.splice(0).forEach(a => a.unmount())
  document.body.innerHTML = ''
})

describe('SyntaxEditor wrap default', () => {
  it('wraps by default when the wrap prop is omitted (notes editor usage)', async () => {
    const root = mountEditor({ modelValue: 'hello\nworld', lang: 'md', compact: true })
    await settle(root)
    const content = root.querySelector('.cm-content') as HTMLElement
    expect(content.className).toContain('cm-lineWrapping')
    expect(getComputedStyle(content).whiteSpace).not.toBe('pre')
  })

  it('still allows explicit opt-out via :wrap="false"', async () => {
    const root = mountEditor({ modelValue: 'a\nb', wrap: false })
    await settle(root)
    const content = root.querySelector('.cm-content') as HTMLElement
    expect(content.className).not.toContain('cm-lineWrapping')
    expect(getComputedStyle(content).whiteSpace).toBe('pre')
  })
})

describe('SyntaxEditor errorLine', () => {
  it('marks the configured line and moves or clears the marker', async () => {
    const state = reactive({ text: 'line1\nline2\nline3', errorLine: 2 })
    const root = mountEditor(() => ({ modelValue: state.text, errorLine: state.errorLine, lang: 'json' }))
    await settle(root)

    let marked = root.querySelectorAll('.cm-line.cm-error-line')
    expect(marked.length).toBe(1)
    expect(marked[0].textContent).toBe('line2')

    state.errorLine = 3
    await settle(root)
    marked = root.querySelectorAll('.cm-line.cm-error-line')
    expect(marked.length).toBe(1)
    expect(marked[0].textContent).toBe('line3')

    state.errorLine = 0
    await settle(root)
    expect(root.querySelectorAll('.cm-line.cm-error-line').length).toBe(0)
  })

  it('keeps the marker on the same line number while the document changes', async () => {
    const state = reactive({ text: 'a\nb\nc', errorLine: 2 })
    const root = mountEditor(() => ({ modelValue: state.text, errorLine: state.errorLine, lang: 'json' }))
    await settle(root)
    expect(root.querySelector('.cm-line.cm-error-line')?.textContent).toBe('b')

    state.text = 'a\n-before-\nb\nc'
    await settle(root)
    const marked = root.querySelectorAll('.cm-line.cm-error-line')
    expect(marked.length).toBe(1)
    // Line 2 of the edited document is now the inserted line.
    expect(marked[0].textContent).toBe('-before-')
  })

  it('ignores out-of-range line numbers', async () => {
    const state = reactive({ text: 'only', errorLine: 9 })
    const root = mountEditor(() => ({ modelValue: state.text, errorLine: state.errorLine, lang: 'json' }))
    await settle(root)
    expect(root.querySelectorAll('.cm-line.cm-error-line').length).toBe(0)
  })
})
