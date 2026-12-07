import { defineStore } from 'pinia'
import { ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { loadMirrorNotes, saveMirrorNotes } from '../services/containerClient'
import type { MirrorNotesData, MirrorNote } from '../types/container'

// Device-local labels for Docker registry mirrors. daemon.json has no comment
// field, so notes live in mirrorNotes.json (encrypted at rest) keyed by a
// credential-free host key and then by the exact mirror URL.
export const useMirrorNotesStore = defineStore('mirrorNotes', () => {
  const data = ref<MirrorNotesData>({ version: 1, hosts: {} })
  const loaded = ref(false)

  async function load(force = false) {
    if (loaded.value && !force) return
    try {
      const result = await loadMirrorNotes()
      data.value = {
        version: result?.version || 1,
        hosts: result?.hosts || {},
      }
    } catch (e) {
      console.error('Failed to load mirror notes:', e)
      data.value = { version: 1, hosts: {} }
    }
    loaded.value = true
  }

  function notesFor(hostKey: string): Record<string, MirrorNote> {
    return data.value.hosts[hostKey] || {}
  }

  function noteFor(hostKey: string, url: string): string {
    return notesFor(hostKey)[url]?.note || ''
  }

  async function setNote(hostKey: string, url: string, note: string) {
    await load()
    const hosts = { ...data.value.hosts }
    const bucket = { ...(hosts[hostKey] || {}) }
    const text = note.trim()
    if (text) {
      bucket[url] = { note: text, updatedAt: new Date().toISOString() }
    } else {
      delete bucket[url]
    }
    if (Object.keys(bucket).length === 0) delete hosts[hostKey]
    else hosts[hostKey] = bucket
    const next = { version: 1, hosts }
    await saveMirrorNotes(next)
    data.value = next
  }

  // A sync pull may rewrite mirrorNotes.json wholesale — reload it.
  Events.On('store:mirrorNotes:changed', () => { void load(true) })

  return { data, loaded, load, notesFor, noteFor, setNote }
})

// Build a stable, credential-free key for a container connection's target
// host. Notes survive reconnects and are shared between connections to the
// same host, but never carry a password.
export function mirrorHostKey(runtime: string, host: string, user: string, port: number): string {
  return `${runtime}://${user || 'unknown'}@${host || 'unknown'}:${port || 0}`
}
