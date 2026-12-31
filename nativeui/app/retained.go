//go:build fluidui && !server && !android

package app

import (
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
)

import "github.com/wailsapp/wails/v3/pkg/fluidui"

// Keep live terminal widgets registered while another tab is in front.
// Replaying a bounded byte prefix cannot restore a PTY's parser state,
// selection, main/alternate screens or the user's scrollback position.
type terminalView struct {
	root            string
	panes           []*terminal.Tab
	focused         *terminal.Tab
	history         int
	vertical, dark  bool
	theme, language string
	scale           float64
}

func (n *NativeUI) describeTerminal(t *uiTab) *terminalView {
	if t == nil || t.Closed || t.termCtrl == nil && len(t.wsPanes) == 0 {
		return nil
	}
	s := n.Settings.Terminal
	v := &terminalView{history: s.MaxHistoryLines, vertical: t.vertical, dark: n.Palette.Dark, theme: s.Theme, language: n.Settings.Language, scale: n.uiScale()}
	add := func(p *terminal.Tab) { v.panes = append(v.panes, p) }
	if t.termCtrl != nil {
		add(t.termCtrl)
	}
	for _, p := range t.wsPanes {
		add(p)
	}
	return v
}

func (v *terminalView) matches(next *terminalView) bool {
	if v == nil || next == nil || len(v.panes) != len(next.panes) || v.history != next.history || v.language != next.language || v.scale != next.scale || v.vertical != next.vertical || v.dark != next.dark || v.theme != next.theme {
		return false
	}
	for i, p := range v.panes {
		if p != next.panes[i] {
			return false
		}
	}
	return true
}

func (n *NativeUI) releaseTerminal(t *uiTab) {
	if v := t.terminalView; v != nil {
		_ = n.UI.RemoveTree(v.root)
		for _, tc := range v.panes {
			tc.Mounted = false
			tc.MountID++
			tc.Term = nil
			if n.lastPane == tc {
				n.lastPane = nil
			}
		}
		t.terminalView = nil
	}
	if n.shownTerminal == t {
		n.shownTerminal = nil
	}
}

func (n *NativeUI) switchTerminal(t *uiTab, next *terminalView) bool {
	previous := n.shownTerminal
	if previous != nil && previous != t {
		v := previous.terminalView
		if w, ok := n.UI.Lookup(v.root); ok {
			for _, tc := range v.panes {
				if n.lastPane == tc {
					v.focused = tc
				}
				if n.UI.Focused() == "term-widget-"+tc.Tab.ID || n.UI.Focused() == "term-search-input-"+tc.Tab.ID {
					n.UI.Blur()
				}
			}
			w.Hidden = true
		}
		n.shownTerminal = nil
	}
	if t.terminalView == nil {
		return false
	}
	v := t.terminalView
	w, ok := n.UI.Lookup(v.root)
	if !ok || !v.matches(next) {
		n.releaseTerminal(t)
		return false
	}
	for _, tc := range v.panes {
		if !tc.ApplyMetrics() {
			n.releaseTerminal(t)
			return false
		}
		if gutter, ok := n.UI.Lookup("term-gutter-" + tc.Tab.ID); ok {
			numbers := n.Settings.Terminal.ShowLineNumbers
			gutter.Hidden = numbers == nil || !*numbers
		}
		if bar, ok := n.UI.Lookup("term-search-bar-" + tc.Tab.ID); ok && bar.Hidden == tc.SearchOpen {
			bar.Hidden = !tc.SearchOpen
			if tc.SearchOpen {
				n.UI.RestoreFocus("term-search-input-" + tc.Tab.ID)
			} else {
				n.UI.RestoreFocus("term-widget-" + tc.Tab.ID)
			}
		}
	}
	if previous != t {
		n.replaceChildren("tab-content-host")
		w.Hidden = false
		n.shownTerminal = t
		tc := v.focused
		if tc == nil {
			tc = v.panes[0]
		}
		n.lastPane = tc
		n.UI.RestoreFocus("term-widget-" + tc.Tab.ID)
	}
	return true
}

func (n *NativeUI) mountTerminal(t *uiTab, v *terminalView, el fluidui.Element) {
	n.replaceChildren("tab-content-host", el)
	ids := n.slotChildren["tab-content-host"]
	if len(ids) != 1 {
		return
	}
	v.root = ids[0]
	t.terminalView = v
	n.shownTerminal = t
	// Ownership moves from the transient content slot to the tab.
	n.slotChildren["tab-content-host"] = nil
}
