import { computed, h, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useContainerStore } from '../stores/containerStore'
import { batch } from '../services/containerClient'
import { useI18n } from '../i18n'
import type { ContainerInfo, ContainerImage, ContainerResource, ResourceKind } from '../types/container'

type Row = ContainerInfo | ContainerImage | ContainerResource
type Kind = 'image' | 'container' | ResourceKind
type Action = 'start' | 'stop' | 'restart' | 'rm'

export function imageRef(row: ContainerImage) {
  if (row.reference) return row.reference
  if (row.tag && row.tag !== '<none>') return row.repository + ':' + row.tag
  return row.id
}

function target(row: Row) {
  if ('repository' in row) return imageRef(row)
  if ('state' in row) return row.id
  return row.name
}

function key(row: Row) {
  return JSON.stringify([target(row), row.id])
}

function label(row: Row) {
  return 'repository' in row ? imageRef(row) : row.name || row.id
}

function eligible(row: Row, action: Action) {
  if (action === 'rm') return true
  if (!('state' in row)) return false
  return action === 'start' ? ['created', 'exited', 'stopped'].includes(row.state) : row.state === 'running'
}

function listMessage(text: string, lines: string[]) {
  return h('div', [h('div', text), h('div', {
    style: { maxHeight: '40vh', overflow: 'auto', whiteSpace: 'pre-wrap', overflowWrap: 'anywhere', marginTop: '0.5rem', userSelect: 'text' },
  }, lines.join('\n'))])
}

export function useContainerBatch(tabId: string, kind: Kind, visible: () => Row[]) {
  const store = useContainerStore()
  const { t } = useI18n()
  const session = computed(() => store.sessions[tabId])
  const keys = ref(new Set<string>())
  const selectable = (row: Row) => !!target(row) && !('protected' in row && row.protected)
  const available = computed(() => new Map(visible().filter(selectable).map(row => [key(row), row])))
  const selected = computed(() => [...available.value].filter(([id]) => keys.value.has(id)).map(([, row]) => row))
  const count = computed(() => selected.value.length)
  const busy = computed(() => !!session.value?.batchBusy || !!session.value?.switching)
  const actions = computed(() => {
    const actions: Action[] = []
    if (kind === 'container') {
      actions.push('start', 'stop')
      if (session.value?.caps?.restart) actions.push('restart')
    }
    actions.push('rm')
    return actions.map(action => ({
      action, label: t(action === 'rm' ? 'common.delete' : 'container.' + action),
      count: selected.value.filter(row => eligible(row, action)).length,
    }))
  })

  function clear() { keys.value.clear() }
  watch(() => session.value?.namespace, clear, { flush: 'sync' })
  watch(available, rows => {
    for (const id of keys.value) if (!rows.has(id)) keys.value.delete(id)
  })
  function toggle(row: Row) {
    if (busy.value || !selectable(row)) return
    const id = key(row)
    if (keys.value.has(id)) keys.value.delete(id)
    else keys.value.add(id)
  }
  function toggleAll() {
    if (busy.value) return
    keys.value = count.value === available.value.size ? new Set() : new Set(available.value.keys())
  }

  async function run(action: Action) {
    const s = session.value
    const op = actions.value.find(a => a.action === action)
    if (!s || busy.value || !op?.count) return
    const ns = s.namespace
    const rows = selected.value.filter(row => eligible(row, action))
    const names = rows.map(label)
    const title = op.label + ' · ' + t('container.' + kind + 's')
    const summary = t('sftp.selectionStats', { count: rows.length })
    let message = summary
    if (kind === 'volume') message = t('container.removeVolume', { name: '(' + rows.length + ')' })
    if (kind === 'container' && action === 'rm' && rows.some(r => 'state' in r && r.state === 'running')) {
      message += ' ' + t('container.batchRunning')
    }
    const confirmed = await ElMessageBox.confirm(listMessage(message, names), title, {
      type: 'warning', confirmButtonText: op.label, cancelButtonText: t('common.cancel'),
    }).catch(() => false)
    if (!confirmed || session.value !== s || s.namespace !== ns || busy.value) return
    if (rows.some(row => !available.value.has(key(row)))) return
    s.batchBusy = true
    try {
      const failures = await batch(s.connId, ns, kind, action, rows.map(target))
      const errors = new Map(failures.map(f => [f.target, f.error]))
      const lines: string[] = []
      for (const row of rows) {
        const error = errors.get(target(row))
        if (error) lines.push(label(row) + ' — ' + error)
        else keys.value.delete(key(row))
      }
      if (session.value === s && s.namespace === ns) {
        if (kind === 'container') await store.refresh(tabId, true)
        else if (kind === 'image') await store.loadImages(tabId, true)
        else await store.loadResources(tabId, kind, true)
      }
      const result = t('batch.completed', { success: rows.length - lines.length, failed: lines.length })
      if (lines.length) {
        await ElMessageBox.alert(listMessage(result, lines), title, { type: 'warning' }).catch(() => {})
      } else ElMessage.success(result)
    } catch (e: any) {
      ElMessage.error(e?.message || String(e))
    } finally {
      s.batchBusy = false
    }
  }
  return reactive({
    actions, busy, count, total: computed(() => available.value.size), selectable, toggle, toggleAll,
    checked: (row: Row) => keys.value.has(key(row)), label, clear, run,
  })
}

export type ContainerBatch = ReturnType<typeof useContainerBatch>
