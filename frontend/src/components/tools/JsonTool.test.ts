// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createApp, nextTick } from 'vue'
import ElementPlus from 'element-plus'
import JsonTool from './JsonTool.vue'

const { formatMock, yamlToJsonMock, jsonToYamlMock } = vi.hoisted(() => ({
  formatMock: vi.fn(async (input: string, indent: string) => {
    const data = JSON.parse(input)
    if (indent === 'min') return JSON.stringify(data)
    const space = indent === '4' ? '    ' : indent === 'tab' ? '\t' : '  '
    return JSON.stringify(data, null, space)
  }),
  yamlToJsonMock: vi.fn(async (_input: string) => JSON.stringify({ a: 'a' }, null, 2)),
  jsonToYamlMock: vi.fn(async (input: string) => {
    const data = JSON.parse(input) as Record<string, unknown>
    return Object.entries(data).map(([k, v]) => `${k}: ${String(v)}`).join('\n') + '\n'
  }),
}))

vi.mock('../../../bindings/github.com/ys-ll/uniterm/app', () => ({
  FormatJSON: formatMock,
  YamlToJson: yamlToJsonMock,
  JsonToYaml: jsonToYamlMock,
}))

vi.mock('../SyntaxEditor.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: { modelValue: { type: String, default: '' } },
      emits: ['update:modelValue', 'execute'],
      setup(props, { emit }) {
        return () => h('textarea', {
          class: 'stub-editor',
          value: props.modelValue,
          onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLTextAreaElement).value),
        })
      },
    }),
  }
})

vi.mock('./JsonTreeNode.vue', async () => {
  const { defineComponent } = await import('vue')
  return { default: defineComponent({ setup: () => () => null }) }
})

vi.mock('../../i18n', () => ({
  t: (key: string) => key,
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('../../composables/useCopyText', () => ({ useCopyText: () => vi.fn() }))

class RO {
  observe() { /* noop */ }
  unobserve() { /* noop */ }
  disconnect() { /* noop */ }
}
;(globalThis as any).ResizeObserver = RO

const mountedApps: ReturnType<typeof createApp>[] = []
afterEach(() => {
  mountedApps.splice(0).forEach(a => a.unmount())
  formatMock.mockClear()
  yamlToJsonMock.mockClear()
  jsonToYamlMock.mockClear()
})

async function mountTool() {
  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(JsonTool)
  mountedApps.push(app)
  app.use(ElementPlus)
  const mounted = app.mount(root) as any
  await nextTick()
  return { root, vm: mounted.$ }
}

async function waitFormat() {
  await new Promise(resolve => setTimeout(resolve, 300))
  await nextTick()
  await nextTick()
}

describe('JsonTool JSON / YAML conversion', () => {
  it('formats JSON and can output YAML', async () => {
    const { root, vm } = await mountTool()
    const s = vm.setupState
    expect(s.inputFormat).toBe('json')
    expect(s.outputView).toBe('json-tree')

    s.jsonInput = '{"a":"a"}'
    await waitFormat()
    expect(formatMock).toHaveBeenCalledWith('{"a":"a"}', '2')
    expect(s.jsonOutput).toBe('{\n  "a": "a"\n}')

    s.outputView = 'json-text'
    await waitFormat()
    expect((root.querySelectorAll('.stub-editor')[1] as HTMLTextAreaElement | undefined)?.value).toBe('{\n  "a": "a"\n}')

    s.mode = 'minify'
    await waitFormat()
    expect(s.jsonOutput).toBe('{"a":"a"}')
    expect((root.querySelectorAll('.stub-editor')[1] as HTMLTextAreaElement | undefined)?.value).toBe('{"a":"a"}')
    s.mode = 'format'

    s.outputView = 'yaml-text'
    await waitFormat()
    expect(jsonToYamlMock).toHaveBeenCalledWith('{"a":"a"}')
    expect(s.jsonOutput).toBe('a: a\n')
    await nextTick()
    expect((root.querySelectorAll('.stub-editor')[1] as HTMLTextAreaElement | undefined)?.value).toBe('a: a\n')
  })

  it('accepts YAML input and outputs JSON', async () => {
    const { vm } = await mountTool()
    const s = vm.setupState
    s.inputFormat = 'yaml'
    s.jsonInput = 'a: a'
    await waitFormat()
    expect(yamlToJsonMock).toHaveBeenCalledWith('a: a')
    expect(s.jsonOutput).toBe('{\n  "a": "a"\n}')
    expect(s.statusText).toBe('tools.yamlValid')
  })

  it('supports YAML to YAML conversion with key sorting', async () => {
    const { vm } = await mountTool()
    const s = vm.setupState
    yamlToJsonMock.mockResolvedValueOnce(JSON.stringify({ b: 2, a: 1 }))
    s.inputFormat = 'yaml'
    s.outputView = 'yaml-text'
    s.sortKeys = true
    s.jsonInput = 'b: 2\na: 1'
    await waitFormat()
    expect(jsonToYamlMock).toHaveBeenCalledWith('{"a":1,"b":2}')
    expect(s.jsonOutput).toBe('a: 1\nb: 2\n')
  })
})
