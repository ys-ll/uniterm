//go:build fluidui && !server && !android

package sidebar

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/icons"
)

func (n *Panels) BuildConnectionRow(conn session.ConnectionConfig, prefix string, isFav bool, indented bool) fluidui.Element {
	p := n.Palette
	rowHeight := n.Metrics().Px(46)
	c := conn
	selected := n.SelectedConnID == c.ID
	bg := p.BgElevated
	if selected {
		bg = p.BgActive
	}
	leftPad := 8.0
	if indented {
		leftPad = 20.0
	}
	name := c.Name
	sub := ConnectionSubtitle(c)

	menu := n.ConnectionMenu(c, isFav)
	rowActionMenu := fluidui.NewDropdownMenu("⋯", menu).ID("sb-more-" + prefix + c.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)).NoShrink()

	row := components.Clickable(fluidui.FlexRow(
		icons.Connection(n.Palette, &c, "", n.Metrics().Px(16)),
		fluidui.FlexColumn(
			fluidui.Text(name).ID("sb-name-"+prefix+c.ID).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
			fluidui.Text(sub).ID("sb-sub-"+prefix+c.ID).FontSize(components.Font(11)).Color(p.TextMuted).Truncate(true),
		).Gap(3).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
		rowActionMenu,
	).ID("sb-item-"+prefix+c.ID).
		Gap(9).
		Height(fluidui.Px(rowHeight)).
		Padding(3, 6, 3, leftPad).
		Align(fluidui.AlignCenter).
		Radius(6).
		Background(fluidui.Solid(bg)), func() {
		n.SelectedConnID = c.ID
		n.OpenConnection(c)
	})
	hoverBg := p.BgHover
	if selected {
		hoverBg = p.BgActive
	}
	row = components.HoverReveal(row, rowActionMenu.Widget, bg, hoverBg, selected)
	return fluidui.NewContextMenu(menu, row).ID("sb-context-" + prefix + c.ID).Height(fluidui.Px(rowHeight)).Fluid().NoShrink()
}
