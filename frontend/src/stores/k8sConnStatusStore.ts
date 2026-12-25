import { defineStore } from 'pinia'
import { ref } from 'vue'

// Per-connection connect status surfaced on the k8s tab. Split from k8sStore
// so TabItem (rendered for every tab) does not pull the resource catalog into
// the initial bundle.
export const useK8sConnStatusStore = defineStore('k8sConnStatus', () => {
  const connStatus = ref<Map<string, 'connecting' | 'connected' | 'error'>>(new Map())

  function setConnStatus(connectionId: string, status: 'connecting' | 'connected' | 'error') {
    connStatus.value.set(connectionId, status)
    connStatus.value = new Map(connStatus.value)
  }

  function getConnStatus(connectionId: string): '' | 'connecting' | 'connected' | 'error' {
    return connStatus.value.get(connectionId) || ''
  }

  return { connStatus, setConnStatus, getConnStatus }
})
