//go:build fluidui && !server && !android

package main

import (
	"maps"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/store"
)

// Use the same action names and persisted key format as the Vue client.
var nativeBindings = map[string]store.KeyBinding{
	"newConnection": {Ctrl: true, Shift: true, Key: "n"},
	"nextTab":       {Ctrl: true, Key: "tab"}, "prevTab": {Ctrl: true, Shift: true, Key: "tab"},
	"closePanel": {Ctrl: true, Shift: true, Key: "q"}, "duplicateSession": {Ctrl: true, Shift: true, Key: "d"},
	"toggleSidebar": {Ctrl: true, Shift: true, Key: "h"}, "openQuickCommands": {Ctrl: true, Shift: true, Key: "m"},
	"toggleNotes": {}, "toggleHistory": {}, "toggleMonitor": {Ctrl: true, Shift: true, Key: "i"},
	"toggleFilePanel": {Ctrl: true, Shift: true, Key: "b"}, "focusAI": {Ctrl: true, Shift: true, Key: "k"},
	"openSettings": {Ctrl: true, Key: ","}, "terminalSearch": {Ctrl: true, Shift: true, Key: "f"},
	"toggleLineNumbers": {Ctrl: true, Shift: true, Key: "g"},
	"toggleTimestamps":  {Ctrl: true, Shift: true, Key: "t"},
	"zoomFontIn":        {Ctrl: true, Key: "="},
	"zoomFontOut":       {Ctrl: true, Key: "-"},
	"focusTerminal":     {Ctrl: true, Shift: true, Key: "j"},
}

func (n *NativeUI) shortcut(id string) store.KeyBinding {
	if v, ok := n.settings.Keyboard[id]; ok {
		return v
	}
	return nativeBindings[id]
}
func shortcutLabel(v store.KeyBinding) string {
	if v.Key == "" {
		return "—"
	}
	s := ""
	if runtime.GOOS == "darwin" {
		if v.Ctrl || v.Meta {
			s += "⌘"
		}
		if v.Alt {
			s += "⌥"
		}
		if v.Shift {
			s += "⇧"
		}
	} else {
		if v.Ctrl {
			s += "Ctrl+"
		}
		if v.Meta {
			s += "Meta+"
		}
		if v.Alt {
			s += "Alt+"
		}
		if v.Shift {
			s += "Shift+"
		}
	}
	return s + strings.ToUpper(v.Key)
}
func (n *NativeUI) editShortcut(id, label string) {
	commit := func(b store.KeyBinding) {
		saved := n.settings
		saved.Keyboard = maps.Clone(saved.Keyboard)
		if saved.Keyboard == nil {
			saved.Keyboard = map[string]store.KeyBinding{}
		}
		saved.Keyboard[id] = b
		if err := n.app.SaveSettings(saved); err != nil {
			n.toast(label, err.Error(), fluidui.Destructive)
			return
		}
		n.settings.Keyboard = saved.Keyboard
		n.closeModal()
		n.renderActiveTab()
	}
	n.showModal("shortcut-editor", label, "", 420, fluidui.Text(n.T("shortcut.pressModifier")), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}),
		fluidui.NewButton(n.T("shortcut.clear"), fluidui.ButtonProps{OnClick: func() { commit(store.KeyBinding{}) }}),
		fluidui.NewButton(n.T("shortcut.reset"), fluidui.ButtonProps{OnClick: func() { commit(nativeBindings[id]) }})).Gap(8))
	n.captureShortcut = func(b store.KeyBinding) {
		if !b.Ctrl && !b.Meta && !b.Alt {
			n.toast(label, n.T("shortcut.needsModifier"), fluidui.Destructive)
			return
		}
		for other := range nativeBindings {
			if other != id && shortcutLabel(n.shortcut(other)) == shortcutLabel(b) {
				key := "shortcut." + other
				n.toast(label, n.T(key)+" · "+shortcutLabel(b), fluidui.Destructive)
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
			n.closeModal()
		} else {
			n.captureShortcut(b)
		}
		return true
	}
	if n.activeDialogID != "" || (!b.Ctrl && !b.Meta && !b.Alt) {
		return false
	}
	for id := range nativeBindings {
		v := n.shortcut(id)
		if v.Key == "" || (v != b && !(runtime.GOOS == "darwin" && v.Meta && m.Meta && v.Shift == m.Shift && v.Alt == m.Alt && v.Key == b.Key)) {
			continue
		}
		t := n.activeTab()
		switch id {
		case "openSettings":
			n.openSettingsTab()
		case "newConnection":
			n.showConnectionFormDialog(nil, "")
		case "toggleSidebar":
			n.toggleSidebar()
		case "focusAI":
			if !n.rightPanelVisible {
				n.toggleRightDock()
			}
			_ = n.ui.Focus("ai-prompt-input")
		case "focusTerminal":
			if t != nil && t.termCtrl != nil {
				_ = n.ui.Focus("term-widget-" + t.ID)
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
			if n.bottomActiveView != panelMonitor {
				n.bottomDockExplicit = true
				n.bottomPanelVisible = false
				n.bottomActiveView = panelMonitor
			}
			n.toggleBottomDock()
		default:
			target := map[string]string{"toggleFilePanel": panelFiles, "toggleHistory": panelHistory, "toggleNotes": panelNotes, "openQuickCommands": panelQuickCommands}[id]
			if target == "" {
				return false
			}
			if target == panelFiles && (t == nil || t.Conn == nil || t.Conn.Type != "ssh") {
				return false
			}
			if n.sidebarActiveView != target {
				n.sidebarVisible = false
				n.sidebarActiveView = target
			}
			n.toggleSidebar()
		}
		return true
	}
	return false
}
