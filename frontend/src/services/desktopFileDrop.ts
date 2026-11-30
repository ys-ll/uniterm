// Windows archive drops may expose a File whose native path WebView2 refuses
// to share. Sending that File through postMessageWithAdditionalObjects kills
// the renderer. Stream its content instead; File.name keeps the archive name.
export function stageWindowsFileDrop(event: DragEvent): Promise<string[]> | null {
  const webview = (window as any).chrome?.webview
  const dt = event.dataTransfer
  if (!webview?.postMessageWithAdditionalObjects || !dt?.types.includes('Files')) return null

  // Must happen synchronously, before Wails' document-level drop listener.
  event.preventDefault()
  event.stopPropagation()

  // DataTransfer is protected once the event returns: capture handles now.
  const items = Array.from(dt.items || []).filter(item => item.kind === 'file')
  const entries = items.map(item => ({ file: item.getAsFile(), entry: item.webkitGetAsEntry?.() }))
  const fallback = Array.from(dt.files || [])
  return stage(entries, fallback)
}

async function stage(entries: { file: File | null; entry?: FileSystemEntry | null }[], fallback: File[]): Promise<string[]> {
  const body = new FormData()
  function append(file: File, path: string) {
    body.append('path', path)
    body.append('file', file, path.split('/').pop()!)
  }
  async function walk(entry: FileSystemEntry, path: string): Promise<void> {
    if (entry.isDirectory) {
      body.append('directory', path)
      const reader = (entry as FileSystemDirectoryEntry).createReader()
      for (;;) {
        const children = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject))
        if (!children.length) break
        for (const child of children) await walk(child, `${path}/${child.name}`)
      }
    } else {
      const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject))
      append(file, path)
    }
  }
  if (entries.length) {
    for (const { file, entry } of entries) {
      if (entry?.isDirectory) await walk(entry, entry.name)
      else if (file) append(file, file.name)
      else throw new Error('Unable to read dropped file')
    }
  } else {
    for (const file of fallback) append(file, file.name)
  }
  const response = await fetch('/api/desktop/file-drop', {
    method: 'POST', headers: { 'X-UniTerm-File-Drop': '1' }, body,
  })
  if (!response.ok) throw new Error(await response.text() || 'Unable to stage dropped files')
  return response.json()
}
