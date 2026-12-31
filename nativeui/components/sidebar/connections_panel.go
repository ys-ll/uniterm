//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
	"github.com/ys-ll/uniterm/nativeui/components/tools"
)

func (n *Panels) groupOpen(id string) bool {
	open, set := n.ExpandedGroups[id]
	return !set || open
}

func GroupNames(groups []session.ConnectionGroup) map[string]string {
	names := make(map[string]string, len(groups))
	for _, g := range groups {
		names[g.ID] = strings.ToLower(g.Name)
	}
	return names
}

func MatchesConnection(c session.ConnectionConfig, names map[string]string, query, kind string) bool {
	if kind != "" && kind != "all" {
		if c.Type != kind && connectionFilterKey(c) != kind && connectionFilterCategory(c) != kind {
			return false
		}
	}
	if query == "" || strings.Contains(names[connection.GroupID(c)], query) {
		return true
	}
	for _, field := range []string{c.Name, c.Host, c.User, c.Type, c.Remark} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func (n *Panels) BuildConnectionsPanel() fluidui.Element {
	px := n.Metrics().Px
	p := n.Palette

	// Search + Expand/Collapse + New menu row
	searchInput := fluidui.NewInput(fluidui.InputProps{
		Value:       n.SidebarSearch,
		Placeholder: n.T("sidebar.searchPlaceholder"),
		OnChange: func(val string) {
			n.SidebarSearch = val
			n.RenderSidebar()
		},
	}).ID("sb-conn-search").Grow(1).Height(fluidui.Px(px(28)))

	expandAllBtn := n.Metrics().IconButton("sb-expand-all", lucide.ChevronsUpDown, 15, 26, p.TextMuted, func() {
		anyClosed := !n.groupOpen("__ungrouped__") || !n.groupOpen("__favorites__")
		n.StoreMu.Lock()
		for _, g := range n.Groups {
			if !n.groupOpen(g.ID) {
				anyClosed = true
				break
			}
		}
		for _, g := range n.Groups {
			n.ExpandedGroups[g.ID] = anyClosed
		}
		n.ExpandedGroups["__ungrouped__"] = anyClosed
		n.ExpandedGroups["__favorites__"] = anyClosed
		n.StoreMu.Unlock()
		n.SaveLocalUIState()
		n.RenderSidebar()
	})

	newBtn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			{Value: "new-conn", Label: n.T("header.newConnection"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
			{Value: "new-ws", Label: n.T("workspace.newWorkspace"), Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}},
			{Value: "new-group", Label: n.T("conn.newGroupTitle"), Icons: fluidui.IconSlots{Leading: lucide.FolderPlus}},
			{Value: "netscan", Label: n.T("netscan.title"), Icons: fluidui.IconSlots{Leading: lucide.Radar}},
		},
		OnAction: func(val string) {
			switch val {
			case "new-conn":
				connection.Show(n.Context, nil, "")
			case "new-ws":
				n.OpenWorkspaceTab(nil)
			case "new-group":
				connection.ShowGroup(n.Context, nil)
			case "netscan":
				tools.ShowNetscanDialog(n.Context)
			}
		},
	}).ID("sb-new-menu").Size(px(26), px(26)).NoShrink()
	newBtn.Widget.Icons.Leading = lucide.Plus
	newBtn.Widget.PopupBounds.W = 184

	searchRow := fluidui.FlexRow(searchInput, n.TypeFilter(true), expandAllBtn, newBtn).
		Gap(px(2)).Padding(px(6)).Align(fluidui.AlignCenter).NoShrink()

	// Snapshot store data
	n.StoreMu.RLock()
	conns := append([]session.ConnectionConfig(nil), n.Connections...)
	groups := append([]session.ConnectionGroup(nil), n.Groups...)
	favs := make(map[string]bool, len(n.Favorites))
	for k, v := range n.Favorites {
		favs[k] = v
	}
	n.StoreMu.RUnlock()

	query := strings.ToLower(strings.TrimSpace(n.SidebarSearch))
	names := GroupNames(groups)
	filterMatch := func(c session.ConnectionConfig) bool { return MatchesConnection(c, names, query, n.SidebarTypeFilter) }

	var rows []fluidui.Element

	// 1. Virtual Favorites Group
	var favConns []session.ConnectionConfig
	for _, c := range conns {
		if favs[c.ID] && filterMatch(c) {
			favConns = append(favConns, c)
		}
	}
	if len(favConns) > 0 {
		expanded := n.ExpandedGroups["__favorites__"]
		rows = append(rows, n.BuildGroupRow(&session.ConnectionGroup{Icon: "lucide:star", Color: "yellow"}, "__favorites__", n.T("sidebar.favorites"), len(favConns), expanded))
		if expanded {
			for _, c := range favConns {
				rows = append(rows, n.BuildConnectionRow(c, "fav-", true, true))
			}
		}
	}

	// 2. Named Groups
	byGroup := make(map[string][]session.ConnectionConfig)
	var ungrouped []session.ConnectionConfig
	validGroups := make(map[string]bool, len(groups))
	for _, g := range groups {
		validGroups[g.ID] = true
	}
	for _, c := range conns {
		if !filterMatch(c) {
			continue
		}
		gid := connection.GroupID(c)
		if gid != "" && validGroups[gid] {
			byGroup[gid] = append(byGroup[gid], c)
		} else {
			ungrouped = append(ungrouped, c)
		}
	}

	for _, g := range groups {
		grp := g
		items := byGroup[grp.ID]
		if (n.SidebarTypeFilter != "" && n.SidebarTypeFilter != "all") && len(items) == 0 {
			continue
		}
		if query != "" && len(items) == 0 && !strings.Contains(strings.ToLower(grp.Name), query) {
			continue
		}
		expanded := n.groupOpen(grp.ID)
		if query != "" || (n.SidebarTypeFilter != "" && n.SidebarTypeFilter != "all") {
			expanded = true
		}
		rows = append(rows, n.BuildGroupRow(&grp, grp.ID, grp.Name, len(items), expanded))
		if expanded {
			for _, c := range items {
				rows = append(rows, n.BuildConnectionRow(c, "grp-", favs[c.ID], true))
			}
		}
	}

	// 3. Ungrouped connections
	if len(ungrouped) > 0 {
		if len(groups) > 0 {
			expanded := n.ExpandedGroups["__ungrouped__"]
			if query != "" || (n.SidebarTypeFilter != "" && n.SidebarTypeFilter != "all") {
				expanded = true
			}
			rows = append(rows, n.BuildGroupRow(nil, "__ungrouped__", n.T("conn.noGroup"), len(ungrouped), expanded))
			if expanded {
				for _, c := range ungrouped {
					rows = append(rows, n.BuildConnectionRow(c, "ung-", favs[c.ID], true))
				}
			}
		} else {
			for _, c := range ungrouped {
				rows = append(rows, n.BuildConnectionRow(c, "ung-", favs[c.ID], false))
			}
		}
	}

	if len(rows) == 0 {
		rows = append(rows,
			fluidui.FlexColumn(
				fluidui.Text(n.T("sidebar.noConnections")).FontSize(12).Color(p.TextMuted),
				fluidui.NewButton(n.T("header.newConnection"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					Icons:   fluidui.IconSlots{Leading: lucide.Plus, Options: fluidui.IconOptions{}},
					OnClick: func() { connection.Show(n.Context, nil, "") },
				}).ID("sb-empty-new-conn"),
			).Gap(8).Padding(16).Align(fluidui.AlignCenter),
		)
	}

	list := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(2, 4, 8, 4).Fluid(),
	).ID("sb-conn-scroll").Grow(1).Fill()

	label := fmt.Sprintf("%s · %d", n.T("startTab.allConnections"), len(conns))
	if n.App.Preview {
		label += " · Preview"
	}
	summary := fluidui.Text(label).ID("sb-total").FontSize(components.Font(11)).Color(p.TextMuted).Padding(3, 8).NoShrink()
	return fluidui.FlexColumn(searchRow, summary, list).ID("sb-conn-panel").Grow(1).Fill()
}
