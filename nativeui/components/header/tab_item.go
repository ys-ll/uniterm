//go:build fluidui && !server && !android

package header

import (
	"image/color"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/icons"
	"github.com/ys-ll/uniterm/nativeui/composables"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func (n *Header) tabSurface(tab Item, active, hover bool) color.NRGBA {
	if tab.Conn != nil && tab.Conn.Color != "" {
		for _, c := range uitheme.TabColors {
			if c.ID != tab.Conn.Color {
				continue
			}
			col := uitheme.NRGBA(c.Hex)
			col.A = 41
			if active {
				col.A = 97
			} else if hover {
				col.A = 71
			}
			return col
		}
	}
	if active {
		return n.Palette.BgActive
	}
	if hover {
		return n.Palette.BgHover
	}
	return n.Palette.BgTitlebar
}

func closeOnLeft(setting string) bool {
	switch setting {
	case "left":
		return true
	case "right":
		return false
	default:
		return runtime.GOOS == "darwin"
	}
}

func (n *Header) tabIcon(tab Item) fluidui.Element {
	p := n.Palette
	size := n.Metrics().Px(16)
	if tab.Conn != nil && tab.Type != "monitor" && !tab.Locked {
		return icons.Connection(p, tab.Conn, tab.RemoteDistro, size)
	}
	glyph, col := tabIconForType(tab.Type, tab.Conn), p.TextMuted
	if tab.Locked {
		glyph = lucide.Lock
	} else if tab.Type == "monitor" {
		col = p.CatOther
	}
	return fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).Size(size, size).NoShrink()
}

func (n *Header) tabItem(tab Item, index int) fluidui.Element {
	px, p := n.Metrics().Px, n.Palette
	active := tab.ID == n.ActiveTabID
	bg, hover := n.tabSurface(tab, active, false), n.tabSurface(tab, active, true)
	fg := p.TextSecondary
	if active {
		fg = p.TextPrimary
	}
	if tab.SessionID != "" && tab.Status == session.StatusDisconnected {
		fg = p.TextMuted
	}
	left := closeOnLeft(n.Settings.TabCloseButton)
	// The leading slot swaps the type icon for the close button on macOS.
	// A fixed trailing slot keeps the title still when the button is on the right.
	icon := n.tabIcon(tab).ID("tab-icon-" + tab.ID)
	closeBtn := n.Metrics().IconButton("tab-close-"+tab.ID, lucide.X, 14, 16, p.TextSecondary, func() { n.CloseTab(tab.ID) }).WithTooltip(n.T("common.close"))
	closeBtn.Widget.Hidden = true
	var leading, trailing []fluidui.Element
	leading = append(leading, icon)
	if !tab.Locked {
		if left {
			leading = append(leading, closeBtn)
		} else {
			trailing = append(trailing, closeBtn)
		}
	}
	var broadcast fluidui.Element
	if tab.Broadcast {
		broadcast = fluidui.NewIcon(lucide.Radio, fluidui.IconOptions{Color: p.Error}).Size(px(16), px(16)).NoShrink()
		trailing = append(trailing, broadcast)
	}
	slot := func(els []fluidui.Element) fluidui.Element {
		return fluidui.FlexRow(els...).Size(px(16), px(16)).Align(fluidui.AlignCenter).NoShrink()
	}
	parts := []fluidui.Element{slot(leading)}
	if tab.Recording || tab.Status == session.StatusConnecting || tab.Status == session.StatusError {
		col := p.Error
		if tab.Status == session.StatusConnecting && !tab.Recording {
			col = p.Warning
		}
		parts = append(parts, fluidui.FlexRow().ID("tab-dot-"+tab.ID).Size(px(6), px(6)).Radius(px(3)).Background(fluidui.Solid(col)).NoShrink())
	}
	hint := composables.TabDigitLabel(n.Settings.Keyboard, index+1)
	tooltip := tab.Title
	if hint != "" {
		tooltip += " (" + hint + ")"
	}
	title := fluidui.Text(tab.Title).Truncate().ID("tab-title-" + tab.ID).FontSize(components.Font(12)).Color(fg).MaxWidth(fluidui.Px(px(300))).WithTooltip(tooltip)
	if n.Strip.editing == tab.ID {
		parts = append(parts, n.nameEditor(tab))
	} else {
		parts = append(parts, title)
	}
	if hint != "" && (n.Settings.ShowTabShortcutHints == nil || *n.Settings.ShowTabShortcutHints) {
		parts = append(parts, fluidui.Text(hint).ID("tab-hint-"+tab.ID).FontSize(components.Font(10)).Color(p.TextMuted).Padding(0, 0, 0, px(4)).NoShrink())
	}
	if !left || tab.Broadcast {
		parts = append(parts, slot(trailing))
	}
	row := fluidui.FlexRow(parts...).ID("tab-pill-"+tab.ID).Gap(px(2)).Padding(0, px(12)).
		Height(fluidui.Px(px(28))).MinWidth(fluidui.Px(px(144))).Align(fluidui.AlignCenter).Radius(px(5)).
		Background(fluidui.Solid(bg)).NoShrink()
	cursor := fluidui.CursorPointer
	row.Widget.CursorOverride = &cursor
	// Returning false on press lets FluidUI distinguish clicks from drags.
	row.Widget.Draggable = true
	row.Widget.DragType = tabDragType
	row.Widget.DragData = tab.ID
	row.Widget.OnEvent = func(e fluidui.Event) {
		if e.Type == "uniterm-middle-click" && !tab.Closed {
			n.CloseTab(tab.ID)
		}
	}
	row.Widget.OnPointer = func(e fluidui.PointerEvent) bool {
		if e.Phase != fluidui.PointerRelease {
			return false
		}
		if e.Bounds.Contains(e.X, e.Y) && !tab.Closed && n.Strip.editing != tab.ID {
			n.clickTab(tab, e)
		}
		return true
	}
	hovered := false
	row.Widget.OnStepPending = func() bool { return false }
	row.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		now := components.HoveredWithin(ui, w.ID)
		if now == hovered {
			return false
		}
		hovered = now
		if now {
			w.Surface.Fill = fluidui.Solid(hover)
		} else {
			w.Surface.Fill = fluidui.Solid(bg)
		}
		if !tab.Locked {
			closeBtn.Widget.Hidden = !now
			if left {
				icon.Widget.Hidden = now
			} else if tab.Broadcast {
				broadcast.Widget.Hidden = now
			}
		}
		return true
	}
	return fluidui.NewContextMenu(tab.Menu, row).ID("tab-context-" + tab.ID).Height(fluidui.Px(px(28))).NoShrink()
}
