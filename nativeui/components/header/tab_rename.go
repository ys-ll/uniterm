//go:build fluidui && !server && !android

package header

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func (n *Header) clickTab(tab Item, e fluidui.PointerEvent) {
	pill, _ := n.UI.Bounds("tab-pill-" + tab.ID)
	title, ok := n.UI.Bounds("tab-title-" + tab.ID)
	s := n.Strip
	now := time.Now()
	if ok && title.Contains(pill.X+e.X, pill.Y+e.Y) {
		if s.lastTab == tab.ID && now.Sub(s.lastClick) <= 450*time.Millisecond {
			s.Rename(n.Context, tab.Tab)
			return
		}
		s.lastClick, s.lastTab = now, tab.ID
	} else {
		s.lastTab = ""
	}
	n.ActivateTab(tab.ID)
}

// The menu can target a background tab. Editing its title must not switch
// the session that is receiving terminal input.
func (s *StripState) Rename(n *workspace.Context, tab *workspace.Tab) {
	if tab.Closed {
		return
	}
	s.lastTab = ""
	s.editing = tab.ID
	n.RenderHeader()
	id := "tab-edit-" + tab.ID
	if err := n.UI.Focus(id); err != nil {
		s.editing = ""
		return
	}
	_ = n.UI.SetSelection(id, 0, utf8.RuneCountInString(tab.Title))
}

func (n *Header) nameEditor(tab Item) fluidui.Element {
	px := n.Metrics().Px
	input := fluidui.NewInput(fluidui.InputProps{Value: tab.Title}).ID("tab-edit-"+tab.ID).
		Size(px(120), px(24)).FontSize(components.Font(12)).NoShrink()
	w := input.Widget
	finish := func(save bool) {
		if n.Strip.editing != tab.ID {
			return
		}
		n.Strip.editing = ""
		if value := strings.TrimSpace(w.Text); save && value != "" && !tab.Closed {
			tab.Title = value
		}
		// A blur may run inside pointer dispatch, while the next hit target
		// still belongs to this tree. Defer replacement until dispatch ends.
		n.Post(func() {
			if current, _ := n.UI.Lookup(w.ID); current == w {
				n.RenderHeader()
			}
		})
	}
	w.OnKey = func(k fluidui.Key, mods fluidui.Modifiers) bool {
		if k != fluidui.KeyEscape {
			return false
		}
		finish(false)
		return true
	}
	previous := w.OnEvent
	w.OnEvent = func(e fluidui.Event) {
		if previous != nil {
			previous(e)
		}
		if e.Type == fluidui.Commit || e.Type == fluidui.Blur {
			finish(true)
		}
	}
	return input
}
