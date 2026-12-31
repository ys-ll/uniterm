//go:build fluidui && !server && !android

package app

import (
	"maps"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/composables"
)

func (n *NativeUI) Shortcut(id string) store.KeyBinding {
	if v, ok := n.Settings.Keyboard[id]; ok {
		return v
	}
	return composables.Bindings[id]
}

func (n *NativeUI) EditShortcut(id, label string) {
	commit := func(b store.KeyBinding) {
		saved := n.Settings
		saved.Keyboard = maps.Clone(saved.Keyboard)
		if saved.Keyboard == nil {
			saved.Keyboard = map[string]store.KeyBinding{}
		}
		saved.Keyboard[id] = b
		if err := n.App.SaveSettings(saved); err != nil {
			n.Toast(label, err.Error(), fluidui.Destructive)
			return
		}
		n.Settings.Keyboard = saved.Keyboard
		n.CloseModal()
		n.RenderActiveTab()
	}
	n.ShowModal("shortcut-editor", label, "", 420, fluidui.Text(n.T("shortcut.pressModifier")), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}),
		fluidui.NewButton(n.T("shortcut.clear"), fluidui.ButtonProps{OnClick: func() { commit(store.KeyBinding{}) }}),
		fluidui.NewButton(n.T("shortcut.reset"), fluidui.ButtonProps{OnClick: func() { commit(composables.Bindings[id]) }})).Gap(8))
	n.captureShortcut = func(b store.KeyBinding) {
		if !b.Ctrl && !b.Meta && !b.Alt {
			n.Toast(label, n.T("shortcut.needsModifier"), fluidui.Destructive)
			return
		}
		for other := range composables.Bindings {
			if other != id && composables.ShortcutLabel(n.Shortcut(other)) == composables.ShortcutLabel(b) {
				key := "shortcut." + other
				n.Toast(label, n.T(key)+" · "+composables.ShortcutLabel(b), fluidui.Destructive)
				return
			}
		}
		commit(b)
	}
}

func (n *NativeUI) dispatchShortcut(k fluidui.Key, m fluidui.Modifiers) bool {
	b := store.KeyBinding{Key: string(k), Ctrl: m.Control, Meta: m.Meta, Alt: m.Alt, Shift: m.Shift}
	if runtime.GOOS == "darwin" && m.Meta && !m.Control {
		b.Meta = false
		b.Ctrl = true
	}
	if n.captureShortcut != nil {
		if k == fluidui.KeyEscape {
			n.CloseModal()
		} else {
			n.captureShortcut(b)
		}
		return true
	}
	if n.ActiveDialogID != "" || (!b.Ctrl && !b.Meta && !b.Alt) {
		return false
	}
	for id := range composables.Bindings {
		v := n.Shortcut(id)
		if v.Key == "" || (v != b && !(runtime.GOOS == "darwin" && v.Meta && m.Meta && v.Shift == m.Shift && v.Alt == m.Alt && v.Key == b.Key)) {
			continue
		}
		t := n.activeTab()
		switch id {
		case "openSettings":
			n.openSettingsTab()
		case "newConnection":
			connection.Show(&n.Context, nil, "")
		case "toggleSidebar":
			n.toggleSidebar()
		case "focusAI":
			if !n.RightPanelVisible {
				n.toggleRightDock()
			}
			_ = n.UI.Focus("ai-prompt-input")
		case "focusTerminal":
			if t != nil && t.termCtrl != nil {
				_ = n.UI.Focus("term-widget-" + t.ID)
			}
		case "closePanel":
			if t != nil && !t.locked {
				n.tabAction(t, "close")
			}
		case "duplicateSession":
			if t != nil && t.Conn != nil {
				n.tabAction(t, "duplicate")
			}
		case "terminalSearch", "toggleLineNumbers", "toggleTimestamps", "zoomFontIn", "zoomFontOut":
			if t == nil || t.termCtrl == nil {
				return false
			}
			action := map[string]string{"terminalSearch": "search", "toggleLineNumbers": "toggle-linenum", "toggleTimestamps": "toggle-timestamps", "zoomFontIn": "in", "zoomFontOut": "out"}[id]
			n.tabAction(t, action)
		case "nextTab", "prevTab":
			for i, tab := range n.tabs {
				if tab == t {
					step := 1
					if id == "prevTab" {
						step = -1
					}
					n.activateTab(n.tabs[(i+step+len(n.tabs))%len(n.tabs)].ID)
					break
				}
			}
		case "toggleMonitor":
			if n.BottomActiveView != sidebar.PanelMonitor {
				n.bottomDockExplicit = true
				n.BottomPanelVisible = false
				n.BottomActiveView = sidebar.PanelMonitor
			}
			n.toggleBottomDock()
		default:
			target := map[string]string{"toggleFilePanel": sidebar.PanelFiles, "toggleHistory": sidebar.PanelHistory, "toggleNotes": sidebar.PanelNotes, "openQuickCommands": sidebar.PanelQuickCommands}[id]
			if target == "" {
				return false
			}
			if target == sidebar.PanelFiles && (t == nil || t.Conn == nil || t.Conn.Type != "ssh") {
				return false
			}
			if n.SidebarActiveView != target {
				n.SidebarVisible = false
				n.SidebarActiveView = target
			}
			n.toggleSidebar()
		}
		return true
	}
	return false
}

func (n *NativeUI) handleGlobalKey(k fluidui.Key, mods fluidui.Modifiers) bool {
	if n.dispatchShortcut(k, mods) {
		return true
	}
	if n.ActiveDialogID != "" || mods.Alt || mods.Shift {
		return false
	}
	cmdOrCtrl := mods.Control
	if runtime.GOOS == "darwin" {
		cmdOrCtrl = mods.Meta
	}
	if !cmdOrCtrl {
		return false
	}
	switch k {
	case fluidui.KeyT:
		n.openLocalTerminal("")
		return true
	case fluidui.KeyN:
		connection.Show(&n.Context, nil, "")
		return true
	case fluidui.KeyW:
		if t := n.activeTab(); t != nil {
			n.tabAction(t, "close")
		}
		return true
	case fluidui.KeyB:
		n.toggleSidebar()
		return true
	case fluidui.KeyJ:
		n.toggleBottomDock()
		return true
	case fluidui.KeyI:
		n.toggleRightDock()
		return true
	case fluidui.KeyK:
		if !n.SidebarVisible {
			n.SidebarVisible = true
			n.RenderSidebar()
			n.RenderHeader()
		}
		_ = n.UI.Focus("sb-conn-search")
		return true
	case fluidui.Key1, fluidui.Key2, fluidui.Key3, fluidui.Key4, fluidui.Key5,
		fluidui.Key6, fluidui.Key7, fluidui.Key8, fluidui.Key9:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
			idx := int(k[0] - '1')
			if idx >= 0 && idx < len(n.tabs) {
				n.activateTab(n.tabs[idx].ID)
				return true
			}
		}
	}
	return false
}

// onAppEvent handles every event emitted by App.emit() directly in-process.
