//go:build fluidui && !server && !android

package composables

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"runtime"
	"strconv"
	"strings"

	"github.com/ys-ll/uniterm/backend/store"
)

// Use the same action names and persisted key format as the Vue client.
var Bindings = map[string]store.KeyBinding{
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

func ShortcutLabel(v store.KeyBinding) string {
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

// An absent binding uses the system default. An explicitly empty one disables
// the whole digit family. Keep the keyboard handler and badges in sync.
func tabDigitModifiers(keyboard map[string]store.KeyBinding) store.KeyBinding {
	b, ok := keyboard["tabSwitchModifier"]
	if !ok {
		b.Ctrl = true
	}
	return b
}

func TabDigitMatches(keyboard map[string]store.KeyBinding, m fluidui.Modifiers) bool {
	b := tabDigitModifiers(keyboard)
	ctrl := m.Control || runtime.GOOS == "darwin" && m.Meta
	return (b.Ctrl || b.Alt || b.Shift) && b.Ctrl == ctrl && b.Shift == m.Shift && b.Alt == m.Alt && (!m.Meta || runtime.GOOS == "darwin")
}

func TabDigitLabel(keyboard map[string]store.KeyBinding, index int) string {
	b := tabDigitModifiers(keyboard)
	if index < 1 || index > 9 || !(b.Ctrl || b.Alt || b.Shift) {
		return ""
	}
	b.Key = strconv.Itoa(index)
	b.Meta = false
	if runtime.GOOS == "darwin" {
		return ShortcutLabel(b)
	}
	var prefix string
	if b.Ctrl {
		prefix += "Ctrl+"
	}
	if b.Shift {
		prefix += "Shift+"
	}
	if b.Alt {
		prefix += "Alt+"
	}
	return prefix + b.Key
}
