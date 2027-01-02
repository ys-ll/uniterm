import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import { SaveConnections, LoadConnections, SaveJumpChains } from '../../bindings/github.com/ys-ll/uniterm/app'
import { Events } from '@wailsio/runtime'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'
import { warmPinyinCache, compareByName } from '../utils/pinyinSearch'
import type { ConnectionConfig, ConnectionGroup, JumpChain } from '../types/session'

// Module-level un-subscriber for the cross-window store:connections:changed listener.
// Tracked at module scope so re-imports under HMR can detach the previous
// listener before re-subscribing (FE-03).
let unsubChainsChanged: (() => void) | null = null
let unsubConnectionsChanged: (() => void) | null = null

export interface GroupTreeNode {
  group: ConnectionGroup
  connections: ConnectionConfig[]
  children: GroupTreeNode[]
}

export interface GroupedConnections {
  roots: GroupTreeNode[]
  ungrouped: ConnectionConfig[]
}

// One-time migration of legacy configs: Redis/MongoDB/Elasticsearch used to be
// stored as type "database" with a dbType discriminator; they are standalone
// types now. Idempotent — already-migrated configs pass through untouched.
// Applied on load and on add so imports/synced stores are covered too.
export function migrateLegacyDatabaseTypes(connections: ConnectionConfig[]): ConnectionConfig[] {
  for (const c of connections) {
    if (c.type === 'database' && (c.dbType === 'redis' || c.dbType === 'mongodb' || c.dbType === 'elasticsearch' || c.dbType === 'opensearch' || c.dbType === 'valkey')) {
      c.type = c.dbType
      delete c.dbType
    }
  }
  return connections
}

export const useConnectionStore = defineStore('connection', () => {
  const connections = ref<ConnectionConfig[]>([])
  const jumpChains = ref<JumpChain[]>([])
  const groups = ref<ConnectionGroup[]>([])
  const loading = ref(false)

  // Pre-convert pinyin search forms (full + initials) whenever the connection
  // or group list changes, so pinyin search never converts while the user
  // is typing. Cached by name string, so renames only convert the new name.
  watch(
    () => [connections.value.map(c => c.name), groups.value.map(g => g.name)] as const,
    ([connNames, groupNames]) => warmPinyinCache([...connNames, ...groupNames]),
    { immediate: true }
  )

  async function load() {
    loading.value = true
    try {
      const data = await LoadConnections() as { jumpChains?: JumpChain[]; groups?: ConnectionGroup[]; connections?: ConnectionConfig[] }
      const loadedGroups = data.groups || []
      // Repair data written by the #1683 bug: the "(无分组)" sentinel could
      // land in parentId as a literal "__none__", hiding the group from every
      // view that filters root groups by `!parentId`. Normalize on load so
      // affected installs self-heal.
      for (const g of loadedGroups) {
        if ((g as any).parentId === '__none__') (g as any).parentId = undefined
      }
      groups.value = loadedGroups
      jumpChains.value = data.jumpChains ?? []
      connections.value = migrateLegacyDatabaseTypes((data.connections || []) as ConnectionConfig[])
    } catch (e) {
      console.error('Failed to load connections:', e)
    } finally {
      loading.value = false
    }
  }

  async function save(): Promise<boolean> {
    try {
      await SaveConnections({
        groups: groups.value,
        connections: connections.value
      } as any)
      return true
    } catch (e) {
      // A failed save must be loud: the entry is already in the in-memory
      // list, and a silent failure makes it look saved until the next reload
      // drops it (the server-mode wiring regression in issue #1423).
      console.error('Failed to save connections:', e)
      msg.error(backendErrorText(e) || String(e))
      return false
    }
  }

  async function add(config: ConnectionConfig) {
    migrateLegacyDatabaseTypes([config])
    if (!config.id) {
      config.id = `conn-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
    }
    if (connections.value.some(c => c.id === config.id)) {
      return true
    }
    connections.value.push(config)
    return save()
  }

  async function update(id: string, config: Partial<ConnectionConfig>) {
    const idx = connections.value.findIndex(c => c.id === id)
    if (idx >= 0) {
      connections.value[idx] = { ...connections.value[idx], ...config }
      return save()
    }
    return false
  }

  // Persist the distro id the backend detected for this connection's first
  // session (SSH banner classification + os-release probe). No-op when the
  // record is unknown (quick-connect) or the value is unchanged, so a probe
  // re-firing on reconnect never rewrites the store.
  function applyDetectedOS(id: string, os: string) {
    const c = connections.value.find(c => c.id === id)
    if (!c || c.detectedOS === os) return
    update(id, { detectedOS: os })
  }

  async function remove(id: string) {
    connections.value = connections.value.filter(c => c.id !== id)
    await save()
  }

  async function removeMany(ids: string[]) {
    const set = new Set(ids)
    connections.value = connections.value.filter(c => !set.has(c.id))
    await save()
  }

  // ── Group CRUD ──

  function generateGroupId(): string {
    return `grp-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
  }

  function uniqueGroupName(baseName: string, parentId: string | undefined, excludeId?: string): string {
    const siblings = groups.value.filter(g => g.parentId === parentId && g.id !== excludeId)
    if (!siblings.some(g => g.name === baseName)) return baseName
    let n = 1
    while (siblings.some(g => g.name === `${baseName} (${n})`)) n++
    return `${baseName} (${n})`
  }

  async function addGroup(
    name: string,
    parentId?: string,
    color?: ConnectionGroup['color'],
    icon?: ConnectionGroup['icon']
  ): Promise<ConnectionGroup> {
    const uniqueName = uniqueGroupName(name, parentId)
    const group: ConnectionGroup = {
      id: generateGroupId(),
      name: uniqueName,
      parentId,
      ...(color ? { color } : {}),
      ...(icon ? { icon } : {}),
    }
    groups.value.push(group)
    await save()
    return group
  }

  async function renameGroup(id: string, name: string) {
    const g = groups.value.find(g => g.id === id)
    if (g) {
      g.name = uniqueGroupName(name, g.parentId, id)
      await save()
    }
  }

  async function editGroup(
    id: string,
    name: string,
    color: ConnectionGroup['color'],
    icon?: ConnectionGroup['icon'],
    parentId?: string
  ) {
    const group = groups.value.find(g => g.id === id)
    if (!group) return false

    const nextParentId = parentId === '__none__' ? undefined : parentId
    if (nextParentId === id) return false
    if (nextParentId && isDescendantOf(id, nextParentId)) return false

    const previousGroups = groups.value.map(g => ({ ...g }))
    const parentChanged = nextParentId !== group.parentId
    const nextName = uniqueGroupName(name, nextParentId, id)
    group.name = nextName
    group.color = color
    group.icon = icon
    if (parentChanged) {
      group.parentId = nextParentId
      // Same ordering as moveGroup: append after the new parent's last child.
      const rest = groups.value.filter(g => g.id !== id)
      let insertAt = rest.length
      for (let i = 0; i < rest.length; i++) {
        if (rest[i].parentId === nextParentId) insertAt = i + 1
      }
      rest.splice(insertAt, 0, group)
      groups.value = rest
    }

    const saved = await save()
    if (!saved) groups.value = previousGroups
    return saved
  }

  async function deleteGroup(id: string, connAction: 'delete-connections' | 'move-out', childAction: 'move-up' | 'delete-all' = 'move-up') {
    const targetGroup = groups.value.find(g => g.id === id)
    const parentId = targetGroup?.parentId

    // Handle child groups
    if (childAction === 'move-up') {
      for (const g of groups.value) {
        if (g.parentId === id) {
          g.parentId = parentId
        }
      }
    } else {
      // Cascade delete: collect all descendant group IDs
      const toDelete = new Set<string>()
      function collectDescendants(gid: string) {
        for (const g of groups.value) {
          if (g.parentId === gid) {
            toDelete.add(g.id)
            collectDescendants(g.id)
          }
        }
      }
      toDelete.add(id)
      collectDescendants(id)
      connections.value = connections.value.filter(c => {
        const gid = c.groupId
        return !gid || !toDelete.has(gid)
      })
      groups.value = groups.value.filter(g => !toDelete.has(g.id))
      await save()
      return
    }

    // Handle connections
    if (connAction === 'delete-connections') {
      connections.value = connections.value.filter(c => c.groupId !== id)
    } else {
      for (const c of connections.value) {
        if (c.groupId === id) {
          c.groupId = undefined
        }
      }
    }
    groups.value = groups.value.filter(g => g.id !== id)
    await save()
  }

  async function reparentGroup(groupId: string, newParentId: string | undefined) {
    // The "(无分组)" tree-select sentinel means the root level — never a
    // literal parent id (issue #1683).
    if (newParentId === '__none__') newParentId = undefined
    // Prevent self-parenting and cycles
    if (newParentId === groupId) return
    if (newParentId && isDescendantOf(groupId, newParentId)) return

    const g = groups.value.find(g => g.id === groupId)
    if (!g) return

    // Compute new name BEFORE changing parent (check against new siblings)
    const newName = uniqueGroupName(g.name, newParentId, groupId)
    g.parentId = newParentId
    g.name = newName
    await save()
  }

  function isDescendantOf(ancestorId: string, targetId: string): boolean {
    const children = groups.value.filter(g => g.parentId === ancestorId)
    for (const child of children) {
      if (child.id === targetId) return true
      if (isDescendantOf(child.id, targetId)) return true
    }
    return false
  }

  function getChildGroups(parentId: string): ConnectionGroup[] {
    return groups.value.filter(g => g.parentId === parentId)
  }

  async function setConnectionGroup(connectionId: string, groupId: string | undefined) {
    const c = connections.value.find(c => c.id === connectionId)
    if (c) {
      c.groupId = groupId
      await save()
    }
  }

  async function setConnectionsGroup(connectionIds: string[], groupId: string | undefined) {
    for (const id of connectionIds) {
      const c = connections.value.find(c => c.id === id)
      if (c) {
        c.groupId = groupId
      }
    }
    await save()
  }

  // Move connections into targetGroupId and reorder within the connections
  // array so they land right before beforeId (or at the group's end when
  // beforeId is omitted). Preserves the relative order of the moved ids.
  async function moveConnections(connectionIds: string[], targetGroupId: string | undefined, beforeId?: string) {
    const moveSet = new Set(connectionIds)
    // Grab moved items in their current array order, apply the new group
    const moved = connections.value.filter(c => moveSet.has(c.id))
    if (moved.length === 0) return
    for (const c of moved) c.groupId = targetGroupId

    const rest = connections.value.filter(c => !moveSet.has(c.id))

    let insertAt: number
    if (beforeId && !moveSet.has(beforeId)) {
      const idx = rest.findIndex(c => c.id === beforeId)
      insertAt = idx >= 0 ? idx : rest.length
    } else {
      // Append after the last connection already in the target group
      let lastIdx = -1
      for (let i = 0; i < rest.length; i++) {
        if (rest[i].groupId === targetGroupId) lastIdx = i
      }
      insertAt = lastIdx >= 0 ? lastIdx + 1 : rest.length
    }

    rest.splice(insertAt, 0, ...moved)
    connections.value = rest
    await save()
  }

  // One-shot alphabetize: reorders the groups and connections arrays by name
  // so every sibling set displays in name order, then persists — the new
  // array order simply becomes the manual drag order.
  async function sortByName() {
    groups.value.sort((a, b) => compareByName(a.name, b.name))
    connections.value.sort((a, b) => compareByName(a.name, b.name))
    await save()
  }

  // Alphabetize the ungrouped (No Group) connections only.
  async function sortUngroupedByName() {
    const conns = connections.value.filter(c => !c.groupId)
    conns.sort((a, b) => compareByName(a.name, b.name))
    connections.value = [...connections.value.filter(c => !!c.groupId), ...conns]
    await save()
  }

  // Alphabetize the root level only: top-level groups and ungrouped
  // connections. Nested groups' contents keep their manual order.
  async function sortRootByName() {
    const rootGroups = groups.value.filter(g => !g.parentId)
    rootGroups.sort((a, b) => compareByName(a.name, b.name))
    groups.value = [...groups.value.filter(g => g.parentId), ...rootGroups]
    const rootConns = connections.value.filter(c => !c.groupId)
    rootConns.sort((a, b) => compareByName(a.name, b.name))
    connections.value = [...connections.value.filter(c => !!c.groupId), ...rootConns]
    await save()
  }

  // Same, scoped to one group's subtree: its child groups and every
  // descendant's connections are reordered by name; the rest of the tree
  // keeps its manual order.
  async function sortGroupByName(groupId: string) {
    // Collect the subtree (root included) via parentId closure.
    const ids = new Set<string>([groupId])
    let changed = true
    while (changed) {
      changed = false
      for (const g of groups.value) {
        if (g.parentId && ids.has(g.parentId) && !ids.has(g.id)) {
          ids.add(g.id)
          changed = true
        }
      }
    }
    // Rebuild the arrays: untouched entries keep their relative order, the
    // subtree entries land sorted at the end. Per-sibling display order is
    // derived from relative array order, so this yields name order inside
    // the subtree and leaves everything else untouched.
    const subGroups = groups.value.filter(g => g.id !== groupId && ids.has(g.id))
    subGroups.sort((a, b) => compareByName(a.name, b.name))
    groups.value = [...groups.value.filter(g => g.id === groupId || !ids.has(g.id)), ...subGroups]
    const subConns = connections.value.filter(c => !!c.groupId && ids.has(c.groupId))
    subConns.sort((a, b) => compareByName(a.name, b.name))
    connections.value = [...connections.value.filter(c => !c.groupId || !ids.has(c.groupId)), ...subConns]
    await save()
  }

  // Reparent a group (reusing reparentGroup's cycle/name guards) and reorder
  // it within the groups array so it lands right before beforeId sibling
  // (or at the end of its new parent when beforeId is omitted).
  async function moveGroup(groupId: string, newParentId: string | undefined, beforeId?: string) {
    if (newParentId === '__none__') newParentId = undefined
    if (newParentId === groupId) return
    if (newParentId && isDescendantOf(groupId, newParentId)) return

    const g = groups.value.find(g => g.id === groupId)
    if (!g) return

    const newName = uniqueGroupName(g.name, newParentId, groupId)
    g.parentId = newParentId
    g.name = newName

    const rest = groups.value.filter(x => x.id !== groupId)
    let insertAt: number
    if (beforeId && beforeId !== groupId) {
      const idx = rest.findIndex(x => x.id === beforeId)
      insertAt = idx >= 0 ? idx : rest.length
    } else {
      let lastIdx = -1
      for (let i = 0; i < rest.length; i++) {
        if (rest[i].parentId === newParentId) lastIdx = i
      }
      insertAt = lastIdx >= 0 ? lastIdx + 1 : rest.length
    }
    rest.splice(insertAt, 0, g)
    groups.value = rest
    await save()
  }

  // ── Derived: tree structure ──

  const groupedConnections = computed<GroupedConnections>(() => {
    const nodeMap = new Map<string, GroupTreeNode>()
    for (const g of groups.value) {
      nodeMap.set(g.id, { group: g, connections: [], children: [] })
    }

    // Build tree: identify roots vs children
    const roots: GroupTreeNode[] = []
    for (const g of groups.value) {
      const node = nodeMap.get(g.id)!
      if (g.parentId && nodeMap.has(g.parentId)) {
        nodeMap.get(g.parentId)!.children.push(node)
      } else {
        roots.push(node)
      }
    }

    // Assign connections to their group nodes
    const ungrouped: ConnectionConfig[] = []
    for (const c of connections.value) {
      if (c.groupId && nodeMap.has(c.groupId)) {
        nodeMap.get(c.groupId)!.connections.push(c)
      } else {
        ungrouped.push(c)
      }
    }

    // Display order follows the underlying array order (manual sort).
    // No name-based sorting: drag & drop reorders the arrays directly.
    return { roots, ungrouped }
  })

  // Flat list of all group IDs (for Sidebar expand/collapse management)
  const allGroupIds = computed<string[]>(() => {
    const ids: string[] = []
    function collect(nodes: GroupTreeNode[]) {
      for (const node of nodes) {
        ids.push(node.group.id)
        collect(node.children)
      }
    }
    collect(groupedConnections.value.roots)
    return ids
  })

  // Listen for cross-window connection sync
  unsubConnectionsChanged?.()
  unsubConnectionsChanged = Events.On('store:connections:changed', (ev) => {
    if (ev.data?.groups) groups.value = ev.data.groups
    if (ev.data?.connections) connections.value = ev.data.connections
  })
  unsubChainsChanged?.()
  unsubChainsChanged = Events.On('store:jumpChains:changed', (ev) => {
    jumpChains.value = ev.data ?? []
  })

  function dispose() {
    unsubConnectionsChanged?.()
    unsubConnectionsChanged = null
    unsubChainsChanged?.()
    unsubChainsChanged = null
  }

  async function saveJumpChains(next: JumpChain[]) {
    try {
      await SaveJumpChains(next)
      jumpChains.value = next
      return true
    } catch (e) {
      msg.error(backendErrorText(e) || String(e))
      return false
    }
  }

  return {
    jumpChains,
    saveJumpChains,
    connections,
    groups,
    loading,
    load,
    save,
    add,
    update,
    applyDetectedOS,
    remove,
    removeMany,
    addGroup,
    renameGroup,
    editGroup,
    deleteGroup,
    reparentGroup,
    isDescendantOf,
    getChildGroups,
    setConnectionGroup,
    setConnectionsGroup,
    moveConnections,
    moveGroup,
    sortByName,
    sortRootByName,
    sortUngroupedByName,
    sortGroupByName,
    groupedConnections,
    allGroupIds,
    dispose
  }
})
