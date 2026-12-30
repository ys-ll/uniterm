import { selectionAsSingleLine } from '../services/terminalCommandWrap'
import { ref } from 'vue'
import type { Ref } from 'vue'
import { useSettingsStore } from '../stores/settingsStore'
import { writeClipboard, readClipboardText } from './useClipboardWrite'
export interface UseTerminalMenuOptions {
  getSelection: () => string
  onPaste: (text: string) => Promise<void> | void
  /** Host-provided clipboard paste path (may include image upload). When
   *  absent, pasteFromClipboard falls back to reading clipboard text. */
  onPasteFromClipboard?: () => Promise<void> | void
  onAskAI?: (text: string) => void
  onSaveToNote?: (text: string) => void
  /** Select the entire scrollback buffer. Host wires it to term.selectAll(). */
  onSelectAll?: () => void
  /** Clear the current selection (used by the "copyOrPaste" right-click mode,
   *  issue #1329: copy on right-click must also drop the highlight). */
  clearSelection?: () => void
  /** Position + open the actual menu. The host wires this to its <Menu>
   *  instance (openAt), so the composable stays decoupled from the component
   *  and its viewport clamping lives in Menu. */
  openAt?: (x: number, y: number) => void
}

export interface UseTerminalMenuReturn {
  menuVisible: Ref<boolean>
  hasSelection: Ref<boolean>
  onContextMenu: (e: MouseEvent) => void
  openMenu: (e: MouseEvent) => void
  closeMenu: () => void
  copySelection: () => void
  copySingleLine: () => void
  selectAll: () => void
  copyAndPaste: () => Promise<void>
  pasteFromClipboard: () => Promise<void>
  askAI: () => void
  saveToNote: () => void
}

export function useTerminalMenu(options: UseTerminalMenuOptions): UseTerminalMenuReturn {
  const settingsStore = useSettingsStore()

  const menuVisible = ref(false)
  const hasSelection = ref(false)

  function closeMenu() {
    menuVisible.value = false
  }

  function onContextMenu(e: MouseEvent) {
    const rightClickAction = settingsStore.settings.terminal.rightClickAction
    // Ctrl/Cmd + right-click always opens the menu, even when right-click is
    // bound to paste — it's the escape hatch to reach copy/search/export etc.
    // Either modifier is accepted so the intent reads the same on macOS (Cmd)
    // and Windows/Linux (Ctrl).
    const forceMenu = e.ctrlKey || e.metaKey
    if (rightClickAction === 'none' && !forceMenu) {
      // Issue #1088: leave the click to mouse-tracking terminal apps, but still
      // swallow the event so the WebView's own context menu doesn't appear.
      e.preventDefault()
      e.stopPropagation()
      return
    }
    if (rightClickAction === 'paste' && !forceMenu) {
      e.preventDefault()
      e.stopPropagation()
      pasteFromClipboard()
      return
    }
    // Windows Terminal style (issue #1329): right-click on a selection copies
    // it and clears the highlight, right-click with nothing selected pastes.
    if (rightClickAction === 'copyOrPaste' && !forceMenu) {
      e.preventDefault()
      e.stopPropagation()
      const text = options.getSelection()
      if (text) {
        writeClipboard(text)
        options.clearSelection?.()
      } else {
        pasteFromClipboard()
      }
      return
    }
    openMenu(e)
  }

  // Unconditionally open the context menu at the cursor. Shared by right-click
  // and the middle-click "show menu" action; unlike onContextMenu it ignores
  // rightClickAction entirely so a middle-click menu never falls through to paste.
  function openMenu(e: MouseEvent) {
    e.preventDefault()
    e.stopPropagation()
    hasSelection.value = !!options.getSelection()
    // menuVisible drives the host <Menu>.v-model; openAt positions it (and
    // flips it on). In isolation (tests) openAt is absent so we set it here.
    menuVisible.value = true
    options.openAt?.(e.clientX, e.clientY)
  }

  function copySelection() {
    // Trust getSelection() at click time; the contextmenu-captured ref can
    // be stale in WKWebView (right-click mousedown clears the xterm selection).
    const text = options.getSelection()
    if (text) {
      writeClipboard(text)
    }
    closeMenu()
  }

  function copySingleLine() {
    const text = options.getSelection()
    if (text) writeClipboard(selectionAsSingleLine(text))
    closeMenu()
  }

  function selectAll() {
    options.onSelectAll?.()
    closeMenu()
  }

  async function copyAndPaste() {
    const text = options.getSelection()
    // Close before awaiting: onPaste may open the multi-line paste dialog
    // (issue #1370) and wait on it — closing afterwards would leave the menu
    // floating over that dialog (issue #1481).
    closeMenu()
    if (text) {
      await writeClipboard(text)
      await options.onPaste(text)
    }
  }

  function askAI() {
    const text = options.getSelection()
    if (text && options.onAskAI) {
      options.onAskAI(text)
    }
    closeMenu()
  }

  function saveToNote() {
    const text = options.getSelection()
    if (text && options.onSaveToNote) {
      options.onSaveToNote(text)
    }
    closeMenu()
  }

  async function pasteFromClipboard() {
    // Close before the paste, not after: onPaste may open the multi-line paste
    // dialog and wait on it, and a menu that lingers until the dialog resolves
    // floats over the dialog (issue #1481). Closing first also covers the
    // clipboard-read failure path.
    closeMenu()
    if (options.onPasteFromClipboard) {
      try {
        await options.onPasteFromClipboard()
      } catch {
        // host handles clipboard errors
      }
      return
    }
    try {
      // readClipboardText, not navigator.clipboard.readText() — the latter pops
      // a system "Paste" confirmation on macOS WKWebView. It also retries once
      // on empty so a transient clipboard lock doesn't kill the paste.
      const text = await readClipboardText()
      if (text) {
        await options.onPaste(text)
      }
    } catch {
      // clipboard read failed
    }
  }

  return {
    menuVisible,
    hasSelection,
    onContextMenu,
    openMenu,
    closeMenu,
    copySelection,
    copySingleLine,
    selectAll,
    copyAndPaste,
    pasteFromClipboard,
    askAI,
    saveToNote,
  }
}