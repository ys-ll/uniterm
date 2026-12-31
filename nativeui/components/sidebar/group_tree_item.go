//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/icons"
)

func (n *Panels) BuildGroupRow(grp *session.ConnectionGroup, groupID, name string, count int, expanded bool) fluidui.Element {
	p := n.Palette
	chevron := lucide.ChevronRight
	if expanded {
		chevron = lucide.ChevronDown
	}
	row := components.Clickable(fluidui.FlexRow(
		fluidui.NewIcon(chevron, fluidui.IconOptions{Color: p.TextMuted}).Size(n.Metrics().Px(14), n.Metrics().Px(14)).NoShrink(),
		icons.Group(n.Palette, grp, expanded, n.Metrics().Px(14)),
		fluidui.Text(name).FontSize(14).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
		fluidui.Text(fmt.Sprintf("%d", count)).FontSize(components.Font(10)).Color(p.TextDisabled).NoShrink(),
	).ID("sb-grp-"+groupID).
		Gap(7).
		Height(fluidui.Px(n.Metrics().Px(32))).
		Padding(0, 10, 0, 8).
		Align(fluidui.AlignCenter).
		Radius(5), func() {
		n.ExpandedGroups[groupID] = !n.groupOpen(groupID)
		n.SaveLocalUIState()
		n.RenderSidebar()
	})
	if grp == nil || grp.ID == "" {
		return row
	}
	return fluidui.NewContextMenu(n.GroupContextMenu(grp), row).ID("group-context-" + groupID).Height(fluidui.Px(n.Metrics().Px(32))).Fluid().NoShrink()
}
