// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { ElCheckbox, ElButton, ElInput, ElForm, ElFormItem } from 'element-plus'
import ExportDialog from './ExportDialog.vue'
import { ExportConnectionsData } from '../../bindings/github.com/ys-ll/uniterm/app'

vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('../services/message', () => ({ msg: { success: vi.fn(), error: vi.fn() } }))
vi.mock('../services/webSftpBridge', () => ({ isWebServerMode: async () => true, saveBase64FileInBrowser: vi.fn() }))
vi.mock('../utils/androidSave', () => ({ androidSaveAvailable: () => false }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ExportConnectionsData: vi.fn(async () => ''),
  LoadProxies: async () => ({ proxies: [{ id: 'px1', name: 'Office' }] }),
  LoadTunnels: async () => ({
    groups: [{ id: 'tg1', name: 'Forwarding' }],
    tunnels: [
      { id: 'one', name: 'Tunnel One', sshConnId: 'exit', groupId: 'tg1' },
      { id: 'two', name: 'Tunnel Two', sshConnId: 'other' },
    ],
  }),
  LoadIdentities: async () => ({ identities: [{ id: 'first', name: 'Alice' }, { id: 'second', name: 'Bob' }] }),
}))
vi.mock('../stores/connectionStore', () => ({ useConnectionStore: () => {
  const exit = { id: 'exit', name: 'Exit', tunnelSSHConnId: 'jump', authType: 'identity', identityId: 'second' }
  const jump = { id: 'jump', name: 'Jump', tunnelSSHConnId: 'jumpchain-1', proxyId: 'px1' }
  const other = { id: 'other', name: 'Other' }
  return {
    connections: [exit, jump, other],
    jumpChains: [{ id: 'jumpchain-1', name: 'Bastions', hops: [] }],
    groupedConnections: {
      roots: [{ group: { id: 'group', name: 'Group' }, connections: [exit, other], children: [] }],
      ungrouped: [jump],
    },
  }
} }))

it('exports only reviewed connections and requires explicit inclusion of jump hosts', async () => {
  const root = document.createElement('div')
  document.body.append(root)
  const visible = ref(true)
  const app = createApp({ render: () => h(ExportDialog, { visible: visible.value }) })
  app.component('ElDialog', defineComponent({
    setup: (_, { slots }) => () => h('section', [slots.default?.(), slots.footer?.()]),
  }))
  for (const component of [ElCheckbox, ElButton, ElInput, ElForm, ElFormItem]) app.component(component.name!, component)
  app.mount(root)
  try {
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('.export-options input')?.checked).toBe(true))
    const submit = () => root.querySelector<HTMLButtonElement>('.el-button--primary:not(.is-link)')!
    const [all, connections, , tunnels] = Array.from(root.querySelectorAll<HTMLInputElement>('.export-options input'))
    const tree = root.querySelector<HTMLElement>('.export-tree')!
    expect(all.checked).toBe(true)
    expect(tree.style.display).not.toBe('none')
    all.click()
    await nextTick()
    expect(tree.style.display).toBe('none')
    expect(submit().disabled).toBe(true)
    visible.value = false
    await nextTick()
    visible.value = true
    await vi.waitFor(() => expect(all.checked).toBe(true))
    expect(all.checked).toBe(true)
    expect(connections.checked).toBe(true)
    expect(tree.style.display).not.toBe('none')
    expect(submit().disabled).toBe(false)
    all.click()
    await nextTick()
    expect(tree.style.display).toBe('none')
    tunnels.click()
    await nextTick()
    expect(tree.style.display).not.toBe('none')
    const clickNode = async (name: string) => {
      const label = Array.from(tree.querySelectorAll('.el-tree-node__label')).find(el => el.textContent === name)
      label!.closest('.el-tree-node__content')!.querySelector('input')!.click()
      await nextTick()
    }
    await clickNode('Tunnel Two')
    expect(root.querySelector('.vault-hint')?.textContent).not.toContain('Other')
    root.querySelector<HTMLButtonElement>('.vault-hint button')!.click()
    await nextTick()
    expect(connections.checked).toBe(true)
    expect(tree.style.display).not.toBe('none')
    expect(submit().disabled).toBe(false)
    const vault = root.querySelectorAll<HTMLInputElement>('.export-options input')[4]
    vault.click()
    await nextTick()
    expect(root.textContent).not.toContain('importExport.inlineCredentials')
    await clickNode('Bob')
    expect(root.textContent).toContain('importExport.inlineCredentials')
    for (const input of root.querySelectorAll<HTMLInputElement>('input[type=password]')) {
      input.value = 'pass'
      input.dispatchEvent(new Event('input'))
    }
    await nextTick()
    submit().click()
    await nextTick()
    expect(ExportConnectionsData).toHaveBeenCalledWith('pass', {
      connectionIds: ['exit', 'jump'], groupIds: [], quickCommands: false, identityIds: ['first'],
      jumpChainIds: ['jumpchain-1'], proxyIds: ['px1'],
      tunnelIds: ['one'], tunnelGroupIds: ['tg1'],
    })
    all.click()
    await nextTick()
    all.click()
    await nextTick()
    expect(tree.style.display).toBe('none')
    expect(submit().disabled).toBe(true)
    connections.click()
    await nextTick()
    expect(tree.style.display).not.toBe('none')
    expect(submit().disabled).toBe(true)
    const group = root.querySelectorAll<HTMLElement>('.el-tree-node__content')[1]
    group.querySelector<HTMLElement>('.el-tree-node__expand-icon')!.click()
    await nextTick()
    group.querySelector('input')!.click()
    await nextTick()
    root.querySelectorAll<HTMLElement>('.el-tree-node__content')[3].querySelector('input')!.click()
    await nextTick()
    expect(submit().disabled).toBe(true)
    expect(root.querySelector('.vault-hint')?.textContent).toContain('Jump')
    root.querySelector<HTMLButtonElement>('.vault-hint button')!.click()
    await nextTick()
    expect(submit().disabled).toBe(false)
    for (const input of root.querySelectorAll<HTMLInputElement>('input[type=password]')) {
      input.value = 'pass'
      input.dispatchEvent(new Event('input'))
    }
    await nextTick()
    submit().click()
    await nextTick()
    expect(ExportConnectionsData).toHaveBeenCalledWith('pass', {
      jumpChainIds: ['jumpchain-1'], proxyIds: ['px1'],
      connectionIds: ['exit', 'jump'], groupIds: [], quickCommands: false, identityIds: [], tunnelIds: [], tunnelGroupIds: [],
    })
  } finally {
    app.unmount()
    root.remove()
  }
})
