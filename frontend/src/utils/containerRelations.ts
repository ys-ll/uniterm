import type { ContainerInfo, ContainerResource } from '../types/container'

export interface RelatedFilter {
  kind: 'volume' | 'image'
  name: string
  ids: Set<string>
}

// The CLI may show a short ID, a name without :latest, or a complete ref.
function imageKey(ref: string) {
  if (/^(sha256:)?[0-9a-f]{12,64}$/i.test(ref)) return ref.replace(/^sha256:/, '').slice(0, 12)
  return ref.replace(/:latest$/, '').replace(/^docker\.io\/(library\/)?/, '')
}

export function imageRelations(containers: ContainerInfo[]) {
  const index = new Map<string, ContainerInfo[]>()
  for (const c of containers) {
    const k = imageKey(c.image)
    if (!index.has(k)) index.set(k, [])
    index.get(k)!.push(c)
  }
  return (ref: string, id: string) => {
    const first = index.get(imageKey(ref)) || []
    if (!id || imageKey(ref) === imageKey(id)) return first
    return first.concat(index.get(imageKey(id)) || [])
  }
}

export function volumeRelations(containers: ContainerInfo[], volumes: ContainerResource[],
  links: { id: string; volume: string }[]) {
  const ids = new Map(containers.map(c => [c.id.slice(0, 12), c]))
  const names = new Map<string, string>()
  for (const v of volumes) {
    names.set(v.name, v.name)
    if (v.mountpoint) names.set(v.mountpoint, v.name)
  }
  const index = new Map<string, Set<ContainerInfo>>()
  for (const link of links) {
    const c = ids.get(link.id.slice(0, 12))
    const name = names.get(link.volume)
    if (!c || !name) continue
    if (!index.has(name)) index.set(name, new Set())
    index.get(name)!.add(c)
  }
  return new Map([...index].map(([name, rows]) => [name, [...rows]]))
}
