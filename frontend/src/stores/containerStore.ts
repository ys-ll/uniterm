import { defineStore } from 'pinia'
import * as client from '../services/containerClient'
import type { ContainerConnectCreds } from '../services/containerClient'
import { usePanelStore } from './panelStore'
import { useTabStore } from './tabStore'
import { useSessionStore } from './sessionStore'
import type { ContainerTab, ContainerInfo, ContainerImage, InspectResult, ImageLayer, RuntimeInfo, ContainerCapabilities, ContainerResource, ResourceKind } from '../types/container'

export interface ContainerSession {
  connId: string
  runtime: ContainerTab['runtime']
  containers: ContainerInfo[]
  images: ContainerImage[]
  namespaces: string[]
  namespace: string
  batchBusy: boolean
  switching: boolean
  caps: ContainerCapabilities | null
  volume: ContainerResource[]
  network: ContainerResource[]
  errors: Partial<Record<ListKey, string>>
  pending: Partial<Record<ListKey, boolean>>
  loading: boolean
  error: string
  info: RuntimeInfo | null
}

type ListKey = 'containers' | 'images' | ResourceKind
const requests = new WeakMap<ContainerSession, Partial<Record<ListKey, Promise<void>>>>()

// A new namespace invalidates all outstanding reads, even when switching back to the same name.
function loadList<K extends ListKey>(s: ContainerSession, key: K, fetch: () => Promise<ContainerSession[K]>, force = false) {
  const active = requests.get(s) ?? {}
  requests.set(s, active)
  if (!force && active[key]) return active[key]
  s.pending[key] = true
  const task = fetch().then(rows => {
    if (requests.get(s)?.[key] !== task) return
    s[key] = rows ?? []
    delete s.errors[key]
  }).catch(err => {
    if (requests.get(s)?.[key] === task) s.errors[key] = err?.message || String(err)
  }).finally(() => {
    if (requests.get(s)?.[key] !== task) return
    delete active[key]
    s.pending[key] = false
  })
  active[key] = task
  return task
}

export const useContainerStore = defineStore('container', {
  state: () => ({ sessions: {} as Record<string, ContainerSession> }),
  actions: {
    async open(tab: ContainerTab, creds?: ContainerConnectCreds) {
      this.sessions[tab.id] = {
        connId: tab.connectionId, runtime: tab.runtime,
        containers: [], images: [], namespaces: [], namespace: 'default',
        loading: true, error: '', batchBusy: false, switching: false, caps: null,
        volume: [], network: [], pending: {}, errors: {},
        info: null,
      }
      // 读回响应式代理再操作：直接改闭包里的原始对象不会触发视图更新
      const s = this.sessions[tab.id]
      // 用户在凭据补全弹窗里点了取消：不发起连接，展示取消状态
      if (creds?.error) {
        s.error = creds.error
        s.loading = false
        return
      }
      try {
        await client.connect(tab.connectionId, creds)
        if (this.sessions[tab.id] !== s) {
          // 连接期间 tab 已关闭：回收后端连接
          client.disconnect(tab.connectionId)
          return
        }
        // 连接成功即结束"连接中"状态，列表各自异步加载：
        // 大节点上 docker ps -a 可能要几十秒，不能让整页卡在加载屏。
        s.caps = await client.capabilities(s.connId)
        if (this.sessions[tab.id] !== s) return
        s.loading = false
        if (s.caps.namespaces) {
          this.loadNamespaces(tab.id)
        }
        await this.refresh(tab.id)
      } catch (e: any) {
        s.error = e?.message || String(e)
      } finally {
        s.loading = false
      }
    },
    async refresh(tabId: string, force = false) {
      const s = this.sessions[tabId]
      if (s) await loadList(s, 'containers', () => client.list(s.connId), force)
    },
    async action(tabId: string, cid: string, act: string) {
      const s = this.sessions[tabId]
      if (!s) return
      await client.action(s.connId, cid, act)
      await this.refresh(tabId, true)
    },
    async rename(tabId: string, cid: string, name: string) {
      const s = this.sessions[tabId]
      if (!s) return
      await client.rename(s.connId, cid, name)
      await this.refresh(tabId, true)
    },
    async loadDetail(tabId: string, cid: string): Promise<InspectResult | null> {
      const s = this.sessions[tabId]
      if (!s) return null
      return await client.inspect(s.connId, cid)
    },
    async loadImages(tabId: string, force = false) {
      const s = this.sessions[tabId]
      if (s) await loadList(s, 'images', () => client.images(s.connId), force)
    },
    async loadResources(tabId: string, kind: ResourceKind, force = false) {
      const s = this.sessions[tabId]
      if (s) await loadList(s, kind, () => client.resources(s.connId, kind), force)
    },
    async loadInfo(tabId: string) {
      const s = this.sessions[tabId]
      if (!s) return
      try {
        s.info = await client.runtimeInfo(s.connId)
      } catch {
        s.info = null
      }
    },
    async loadImageInspect(tabId: string, imageId: string): Promise<string | null> {
      const s = this.sessions[tabId]
      if (!s) return null
      return await client.imageInspect(s.connId, imageId)
    },
    async loadImageHistory(tabId: string, imageId: string): Promise<ImageLayer[]> {
      const s = this.sessions[tabId]
      if (!s) return []
      return await client.imageHistory(s.connId, imageId)
    },
    async loadNamespaces(tabId: string) {
      const s = this.sessions[tabId]
      if (!s) return
      try {
        s.namespaces = await client.namespaces(s.connId)
      } catch {
        s.namespaces = []
      }
    },
    async setNamespace(tabId: string, ns: string) {
      const s = this.sessions[tabId]
      if (!s || !ns || s.batchBusy || s.switching || s.namespace === ns) return
      s.switching = true
      try {
        await client.setNamespace(s.connId, ns)
        if (this.sessions[tabId] !== s) return
        requests.delete(s)
        s.pending = {}
        s.errors = {}
        s.containers = []
        s.images = []
        s.volume = []
        s.network = []
        s.namespace = ns
        await Promise.all([this.refresh(tabId), this.loadImages(tabId),
          this.loadResources(tabId, 'volume'), this.loadResources(tabId, 'network')])
      } finally {
        s.switching = false
      }
    },
    async createContainer(tabId: string, opts: Parameters<typeof client.create>[1]) {
      const s = this.sessions[tabId]
      if (!s) return
      await client.create(s.connId, opts)
      await this.refresh(tabId, true)
    },
    // Mirrors K8sTabContent.openTerminal: exec params go on the panel config so
    // Panel.vue / TabItem.vue can redial the stream on reconnect / duplicate.
    async openContainerExec(tab: ContainerTab, c: ContainerInfo, shell = 'sh') {
      const info = await client.execSession(tab.connectionId, c.id, shell)
      const cfg = {
        id: '', name: c.name, type: 'container-exec' as any, host: '', port: 0, user: '', authType: 'password' as any,
        containerExecConnId: tab.connectionId, containerExecContainerId: c.id, containerExecShell: shell,
      }
      const panelStore = usePanelStore()
      const tabStore = useTabStore()
      const sessionStore = useSessionStore()
      const panel = panelStore.createPanel(cfg as any, 'container-exec')
      panelStore.updateTitle(panel.id, c.name)
      panelStore.bindSession(panel.id, info.id)
      sessionStore.initSession(info.id)
      sessionStore.updateStatus(info.id, 'connected')
      const termTab = tabStore.createTerminalTab(panel.title, panel.id)
      panelStore.movePanelToTab(panel.id, termTab.id)
    },
    // 打开容器文件浏览器：container-file 会话走 CreateSession（App 层拦截），
    // 面板/标签复用协议无关的 'sftp' 双栏文件浏览器（同 wsl-file 模式）。
    async openContainerFiles(tab: ContainerTab, c: ContainerInfo) {
      const { launchContainerFileBrowser } = await import('../composables/connectionLauncher')
      const config = {
        id: tab.connectionId, name: c.name, type: 'container-file' as any, host: '', port: 0, user: '', authType: 'password' as any,
        containerId: c.id,
      }
      await launchContainerFileBrowser(config as any, { persist: false })
    },
    close(tabId: string) {
      const s = this.sessions[tabId]
      if (!s) return
      client.disconnect(s.connId)
      delete this.sessions[tabId]
    },
  },
})
