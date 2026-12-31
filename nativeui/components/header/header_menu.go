//go:build fluidui && !server && !android

package header

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

func (n *Header) preferencesMenu() fluidui.ContextMenuProps {
	choice := func(value, key string, checked bool) fluidui.SelectOption {
		return fluidui.SelectOption{Value: value, Label: n.T(key), Checked: checked}
	}
	s := &n.Settings
	split := n.PanelToggleLayout == "split"
	left, right := s.TabCloseButton == "left", s.TabCloseButton == "right"
	local := s.NewTabAction == "localTerminal"
	hints := s.ShowTabShortcutHints == nil || *s.ShowTabShortcutHints
	return fluidui.ContextMenuProps{Options: []fluidui.SelectOption{
		n.MenuItem("layout", "settings.panelToggleLayout", lucide.PanelLeft,
			choice("layout:right", "sidebar.togglesAllRight", !split),
			choice("layout:split", "sidebar.togglesSplit", split)),
		n.MenuItem("side", "settings.tabCloseButton", lucide.CircleX,
			choice("side:auto", "settings.tabCloseButtonAuto", !left && !right),
			choice("side:left", "settings.tabCloseButtonLeft", left),
			choice("side:right", "settings.tabCloseButtonRight", right)),
		n.MenuItem("new", "settings.newTabAction", lucide.SquarePlus,
			choice("new:startPage", "settings.newTabActionStartPage", !local),
			choice("new:localTerminal", "settings.newTabActionLocalTerminal", local)),
		choice("hints", "settings.showTabShortcutHints", hints),
	}, OnAction: func(action string) {
		kind, value, _ := strings.Cut(action, ":")
		switch kind {
		case "layout":
			n.SetPanelToggleLayout(value)
			return
		case "side":
			if s.TabCloseButton == value || (value != "auto" && value != "left" && value != "right") {
				return
			}
			s.TabCloseButton = value
		case "new":
			if s.NewTabAction == value || (value != "startPage" && value != "localTerminal") {
				return
			}
			s.NewTabAction = value
		case "hints":
			next := !hints
			s.ShowTabShortcutHints = &next
		default:
			return
		}
		n.SaveAndApplySettings()
	}}
}
