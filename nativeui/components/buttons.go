//go:build fluidui && !server && !android

package components

import (
	"image/color"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

// Clickable makes a FlexRow/FlexColumn container genuinely interactive in
// FluidUI (FlexKind is a decoration by default, so acceptsInput() is false
// unless OnPointer is set) and displays a pointer hand cursor on hover.
func Clickable(el fluidui.Element, fn func()) fluidui.Element {
	if el.Widget != nil {
		cur := fluidui.CursorPointer
		el.Widget.CursorOverride = &cur
		el.Widget.OnPointer = func(ev fluidui.PointerEvent) bool {
			if ev.Phase == fluidui.PointerRelease && fn != nil {
				fn()
				return true
			}
			return ev.Phase == fluidui.PointerPress
		}
	}
	return el
}

// IconButton renders a crisp, un-squished icon button (avoiding FluidUI Button's
// inner horizontal padding that shrinks small IconOnly buttons to tiny specks).
func (m Metrics) IconButton(id string, glyph lucide.Icon, iconPx, boxPx float64, col color.Color, onClick func()) fluidui.Element {
	iconPx, boxPx = m.Px(iconPx), m.Px(boxPx)
	return Clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(glyph, fluidui.IconOptions{Color: col}).
				Width(fluidui.Px(iconPx)).Height(fluidui.Px(iconPx)).NoShrink(),
		).ID(id).
			Width(fluidui.Px(boxPx)).Height(fluidui.Px(boxPx)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(5).NoShrink(),
		onClick,
	)
}

// HoverIconButton is like IconButton with a tooltip and hover icon color highlight.
func (m Metrics) HoverIconButton(id string, glyph lucide.Icon, iconPx, boxPx float64, normalCol, hoverCol color.Color, tooltip string, onClick func()) fluidui.Element {
	btn := m.IconButton(id, glyph, iconPx, boxPx, normalCol, onClick)
	ic := btn.Children[0]
	if tooltip != "" {
		btn = btn.WithTooltip(tooltip)
	}
	if btn.Widget != nil && ic.Widget != nil {
		lastHov := false
		btn.Widget.OnStepPending = func() bool { return false }
		btn.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
			hov := HoveredWithin(ui, w.ID)
			if hov == lastHov {
				return false
			}
			lastHov = hov
			if hov {
				ic.Widget.IconOptions.Color = hoverCol
			} else {
				ic.Widget.IconOptions.Color = normalCol
			}
			return true
		}
	}
	return btn
}

// HoveredWithin reports whether the currently hovered widget in ui is
// ancestorID, any descendant of it, or a ContextMenuKind wrapper immediately
// enclosing ancestorID (FluidUI's ContextMenu sits in paint order above its
// child row and receives hitFor hover).
func HoveredWithin(ui *fluidui.UI, ancestorID string) bool {
	if ui == nil || ancestorID == "" {
		return false
	}
	hov := ui.Hovered()
	if hov == "" {
		return false
	}
	cur := hov
	for depth := 0; cur != "" && depth < 64; depth++ {
		if cur == ancestorID {
			return true
		}
		w, ok := ui.Lookup(cur)
		if !ok || w == nil {
			break
		}
		cur = w.Parent
	}
	if anc, ok := ui.Lookup(ancestorID); ok && anc != nil && anc.Parent == hov {
		if pw, ok := ui.Lookup(hov); ok && pw != nil && pw.Kind == fluidui.ContextMenuKind {
			return true
		}
	}
	return false
}

// HoverReveal wires mouse-hover detection onto a row container in
// FluidUI without idle polling (OnStepPending=false). When the pointer hovers
// anywhere inside the row (or its child action buttons), revealTarget (if
// non-nil) is shown/hidden directly via Widget.Hidden, and the row surface
// background switches from normalBg to hoverBg.
func HoverReveal(row fluidui.Element, revealTarget *fluidui.Widget, normalBg, hoverBg color.Color, pinned bool) fluidui.Element {
	if row.Widget == nil {
		return row
	}
	if row.Widget.OnPointer == nil {
		row.Widget.OnPointer = func(fluidui.PointerEvent) bool { return false }
	}
	if revealTarget != nil {
		revealTarget.Hidden = !pinned
	}
	lastShow := pinned
	row.Widget.OnStepPending = func() bool { return false }
	row.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		wantShow := pinned || HoveredWithin(ui, w.ID)
		if wantShow == lastShow {
			return false
		}
		lastShow = wantShow
		if revealTarget != nil {
			revealTarget.Hidden = !wantShow
		}
		if hoverBg != nil && normalBg != nil {
			if w.Surface == nil {
				w.Surface = &fluidui.SurfaceStyle{}
			}
			if wantShow {
				w.Surface.Fill = fluidui.Solid(hoverBg)
			} else {
				w.Surface.Fill = fluidui.Solid(normalBg)
			}
		}
		return true
	}
	return row
}
