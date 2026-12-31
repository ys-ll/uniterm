//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"github.com/google/uuid"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

type dockViewMeta struct {
	Key      string
	TitleKey string
	Icon     lucide.Icon
}

var leftDockViews = []dockViewMeta{
	{panelConnections, "header.connections", lucide.Network},
	{panelTunnels, "tunnels.tunnelsTab", lucide.ArrowLeftRight},
	{panelQuickCommands, "quickCommands.quickCommandsTab", lucide.Zap},
	{panelHistory, "quickCommands.historyTab", lucide.Clock},
	{panelMacros, "macros.macrosTab", lucide.CircleDot},
}

func connGroupID(c session.ConnectionConfig) string {
	if c.GroupId == nil {
		return ""
	}
	return *c.GroupId
}

func (n *NativeUI) renderSidebar() {
	host, ok := n.ui.Lookup("left-dock-host")
	if !ok || host == nil {
		return
	}
	if !n.sidebarVisible {
		host.Hidden = true
		host.Flex.Width = fluidui.Px(0)
		if sep, ok := n.ui.Lookup("left-dock-sep"); ok && sep.Flex != nil {
			sep.Hidden = true
			sep.Flex.Width = fluidui.Px(0)
		}
		n.replaceChildren("left-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Width = fluidui.Px(n.sidebarWidth)
	if sep, ok := n.ui.Lookup("left-dock-sep"); ok && sep.Flex != nil {
		sep.Hidden = false
		sep.Flex.Width = fluidui.Px(6)
	}
	p := n.palette

	// Build active dock view list — dynamically include MobaXterm-style Files panel for SSH tabs!
	activeTab := n.activeTab()
	hasSSHFiles := activeTab != nil && activeTab.Type == tabTypeTerminal && activeTab.Conn != nil &&
		activeTab.Conn.Type == "ssh" && activeTab.Conn.FileTransferProto != "none"
	if !hasSSHFiles && n.sidebarActiveView == panelFiles {
		n.sidebarActiveView = panelConnections
	}

	views := make([]dockViewMeta, 0, len(leftDockViews)+1)
	for i, vm := range leftDockViews {
		views = append(views, vm)
		if i == 0 && hasSSHFiles {
			views = append(views, dockViewMeta{panelFiles, "header.files", lucide.FolderTree})
		}
	}

	// Top dock strip: keep all icons + close button cleanly visible without horizontal overflow!
	// Use compact icon-only pill when 6+ tabs are present (matching Screenshot 1 1:1).
	compactStrip := len(views) >= 6 || n.sidebarWidth < 250 || n.uiScale() > 1.15
	var stripBtns []fluidui.Element
	for _, vm := range views {
		v := vm
		active := n.sidebarActiveView == v.Key
		if active && !compactStrip {
			stripBtns = append(stripBtns, clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(v.Icon, fluidui.IconOptions{Color: p.TextPrimary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
					fluidui.Text(n.T(v.TitleKey)).FontSize(13).Weight(600).Color(p.TextPrimary).NoShrink(),
				).ID("left-strip-"+v.Key).Gap(6).Height(fluidui.Px(30)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
				func() { n.sidebarActiveView = v.Key; n.renderSidebar() },
			))
		} else if active {
			stripBtns = append(stripBtns, clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(v.Icon, fluidui.IconOptions{Color: p.TextPrimary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
				).ID("left-strip-"+v.Key).Width(fluidui.Px(30)).Height(fluidui.Px(30)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
				func() { n.sidebarActiveView = v.Key; n.renderSidebar() },
			))
		} else {
			stripBtns = append(stripBtns,
				iconBtn("left-strip-"+v.Key, v.Icon, 16, 28, p.TextMuted, func() {
					n.sidebarActiveView = v.Key
					n.renderSidebar()
				}),
			)
		}
	}
	stripBtns = append(stripBtns,
		fluidui.FlexRow().Grow(1),
		iconBtn("left-dock-collapse", lucide.X, 15, 26, p.TextMuted, n.toggleSidebar),
	)

	// A settings pane can temporarily leave less room than the saved
	// sidebar width. Share that shortage among icons, keeping Close reachable.
	for _, button := range stripBtns {
		if w := button.Widget; w != nil && w.Flex != nil && strings.HasPrefix(w.ID, "left-strip-") {
			w.Flex.NoShrink = false
			w.Flex.MinWidth = fluidui.Px(20)
		}
	}
	strip := fluidui.FlexRow(stripBtns...).
		ID("left-dock-strip").
		Gap(3).
		Height(fluidui.Px(40)).
		Padding(4, 8, 4, 8).
		Align(fluidui.AlignCenter).
		Background(fluidui.Solid(p.BgElevated)).
		NoShrink()

	var body fluidui.Element
	switch n.sidebarActiveView {
	case panelConnections:
		body = n.buildConnectionsPanel()
	case panelFiles:
		body = n.buildSidebarFilesPanel(activeTab)
	case panelQuickCommands:
		body = n.buildQuickCommandsPanel()
	case panelMacros:
		body = n.buildMacrosPanel()
	case panelNotes:
		body = n.buildNotesPanel()
	case panelTunnels:
		body = n.buildTunnelsPanel()
	case panelHistory:
		body = n.buildHistoryPanel()
	default:
		body = n.buildConnectionsPanel()
	}

	panel := fluidui.FlexColumn(strip, body).
		ID("left-dock-panel").
		Fill().
		Radius(n.panelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.replaceChildren("left-dock-host", panel)
}

func (n *NativeUI) buildSidebarFilesPanel(tab *uiTab) fluidui.Element {
	if tab == nil || tab.Conn == nil {
		return fluidui.Text(n.T("sidebar.noConnections")).FontSize(12).Color(n.palette.TextMuted).Padding(12)
	}
	if tab.companionSFTP == nil {
		st := newUISFTPTab(n, tab)
		st.dualPane = false
		st.sidebarMode = true
		tab.companionSFTP = st
		go st.connect()
	}
	return tab.companionSFTP.buildSidebarCompact()
}

func (n *NativeUI) renderBottomDock() {
	host, ok := n.ui.Lookup("bottom-dock-host")
	if !ok || host == nil {
		return
	}
	n.syncOverview()
	if !n.dockShown() {
		host.Hidden = true
		host.Flex.Height = fluidui.Px(0)
		n.replaceChildren("bottom-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Height = fluidui.Px(220)
	p := n.palette

	type bTab struct {
		id    string
		label string
		icon  lucide.Icon
	}
	bTabs := []bTab{
		{panelMonitor, n.T("header.monitor"), lucide.Activity},
		{panelCommandSend, n.T("sidebar.commandSend"), lucide.Send},
		{panelNotes, n.T("notes.notesTab"), lucide.NotebookPen},
	}

	var stripItems []fluidui.Element
	for _, bt := range bTabs {
		t := bt
		active := n.bottomActiveView == t.id
		bg := p.BgElevated
		fg := p.TextSecondary
		icCol := p.TextMuted
		if active {
			bg = p.BgActive
			fg = p.TextPrimary
			icCol = p.TextPrimary
		}
		pill := clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(t.icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(t.label).FontSize(13).Weight(500).Color(fg),
			).ID("bottom-tab-"+t.id).Gap(6).Height(fluidui.Px(28)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(bg)).NoShrink(),
			func() {
				n.bottomPanelVisible = true
				n.bottomActiveView = t.id
				n.renderBottomDock()
			},
		)
		if !active {
			pill = attachHoverReveal(pill, nil, p.BgElevated, p.BgHover, false)
		}
		stripItems = append(stripItems, pill)
	}

	moreMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			n.menuItem(panelMonitor, "header.monitor", lucide.Activity),
			n.menuItem(panelCommandSend, "sidebar.commandSend", lucide.Send),
			n.menuItem(panelNotes, "notes.notesTab", lucide.NotebookPen),
			{Kind: fluidui.MenuSeparator},
			n.menuItem(panelQuickCommands, "quickCommands.quickCommandsTab", lucide.SquareTerminal),
			n.menuItem(panelHistory, "quickCommands.historyTab", lucide.Clock),
		},
		OnAction: func(act string) {
			n.bottomPanelVisible = true
			n.bottomActiveView = act
			n.renderBottomDock()
		},
	}).ID("bottom-dock-more").Size(26, 26).NoShrink()
	moreMenu.Widget.Icons.Leading = lucide.Ellipsis
	moreMenu.Widget.PopupBounds.W = 160

	stripItems = append(stripItems,
		fluidui.FlexRow().Grow(1),
		moreMenu,
		hoverIconBtn("bottom-dock-close", lucide.X, 15, 26, p.TextMuted, p.TextPrimary, n.T("common.collapse"), n.toggleBottomDock),
	)

	strip := fluidui.FlexRow(stripItems...).
		Gap(4).Padding(5, 10, 5, 10).Align(fluidui.AlignCenter).
		Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var body fluidui.Element
	switch n.bottomActiveView {
	case panelCommandSend:
		body = n.buildCommandSendPanel()
	case panelNotes:
		body = n.buildNotesPanel()
	case panelQuickCommands:
		body = n.buildQuickCommandsPanel()
	case panelHistory:
		body = n.buildHistoryPanel()
	default:
		body = n.buildBottomMonitorPanel()
	}

	dock := fluidui.FlexColumn(
		strip,
		fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		body,
	).
		ID("bottom-dock-panel").
		Fill().
		Radius(n.panelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgBase)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.replaceChildren("bottom-dock-host", dock)
}

func (n *NativeUI) renderRightDock() {
	host, ok := n.ui.Lookup("right-dock-host")
	if !ok || host == nil {
		return
	}
	if !n.rightPanelVisible {
		host.Hidden = true
		host.Flex.Width = fluidui.Px(0)
		if sep, ok := n.ui.Lookup("right-dock-sep"); ok && sep.Flex != nil {
			sep.Hidden = true
			sep.Flex.Width = fluidui.Px(0)
		}
		n.replaceChildren("right-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Width = fluidui.Px(n.rightPanelWidth)
	if sep, ok := n.ui.Lookup("right-dock-sep"); ok && sep.Flex != nil {
		sep.Hidden = false
		sep.Flex.Width = fluidui.Px(6)
	}
	p := n.palette

	strip := fluidui.FlexRow(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Sparkles, fluidui.IconOptions{Color: p.TextPrimary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
			fluidui.Text(n.T("ai.title")).FontSize(13).Weight(600).Color(p.TextPrimary).NoShrink(),
		).Gap(6).Height(fluidui.Px(30)).Padding(0, 12, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
		fluidui.FlexRow().Grow(1),
		iconBtn("right-dock-close", lucide.X, 15, 26, p.TextMuted, n.toggleRightDock),
	).Gap(6).Height(fluidui.Px(40)).Padding(4, 10, 4, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	body := n.aiCtrl.build()

	dock := fluidui.FlexColumn(strip, body).
		ID("right-dock-panel").
		Fill().
		Radius(n.panelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.replaceChildren("right-dock-host", dock)
}

// Preserve explicit folds across rerenders, but show every folder on first open.
func (n *NativeUI) groupOpen(id string) bool {
	open, set := n.expandedGroups[id]
	return !set || open
}

func groupNames(groups []session.ConnectionGroup) map[string]string {
	names := make(map[string]string, len(groups))
	for _, g := range groups {
		names[g.ID] = strings.ToLower(g.Name)
	}
	return names
}

func matchesConnection(c session.ConnectionConfig, names map[string]string, query, kind string) bool {
	if kind != "" && kind != "all" {
		if c.Type != kind && connectionFilterKey(c) != kind && connectionFilterCategory(c) != kind {
			return false
		}
	}
	if query == "" || strings.Contains(names[connGroupID(c)], query) {
		return true
	}
	for _, field := range []string{c.Name, c.Host, c.User, c.Type, c.Remark} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func (n *NativeUI) buildConnectionsPanel() fluidui.Element {
	p := n.palette

	// Search + Expand/Collapse + New menu row
	searchInput := fluidui.NewInput(fluidui.InputProps{
		Value:       n.sidebarSearch,
		Placeholder: n.T("sidebar.searchPlaceholder"),
		OnChange: func(val string) {
			n.sidebarSearch = val
			n.renderSidebar()
		},
	}).ID("sb-conn-search").Grow(1).Height(fluidui.Px(28))

	expandAllBtn := iconBtn("sb-expand-all", lucide.ChevronsUpDown, 15, 26, p.TextMuted, func() {
		anyClosed := !n.groupOpen("__ungrouped__") || !n.groupOpen("__favorites__")
		n.mu.Lock()
		for _, g := range n.groups {
			if !n.groupOpen(g.ID) {
				anyClosed = true
				break
			}
		}
		for _, g := range n.groups {
			n.expandedGroups[g.ID] = anyClosed
		}
		n.expandedGroups["__ungrouped__"] = anyClosed
		n.expandedGroups["__favorites__"] = anyClosed
		n.mu.Unlock()
		n.saveLocalUIState()
		n.renderSidebar()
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
				n.showConnectionFormDialog(nil, "")
			case "new-ws":
				n.openWorkspaceTab(nil)
			case "new-group":
				n.showGroupDialog(nil)
			case "netscan":
				n.showNetscanDialog()
			}
		},
	}).ID("sb-new-menu").Size(28, 28).NoShrink()
	newBtn.Widget.Icons.Leading = lucide.Plus
	newBtn.Widget.PopupBounds.W = 184

	searchRow := fluidui.FlexRow(searchInput, n.typeFilter(true), expandAllBtn, newBtn).
		Gap(2).Padding(6, 6, 4, 8).Align(fluidui.AlignCenter).NoShrink()

	// Snapshot store data
	n.mu.RLock()
	conns := append([]session.ConnectionConfig(nil), n.connections...)
	groups := append([]session.ConnectionGroup(nil), n.groups...)
	favs := make(map[string]bool, len(n.favorites))
	for k, v := range n.favorites {
		favs[k] = v
	}
	n.mu.RUnlock()

	query := strings.ToLower(strings.TrimSpace(n.sidebarSearch))
	names := groupNames(groups)
	filterMatch := func(c session.ConnectionConfig) bool { return matchesConnection(c, names, query, n.sidebarTypeFilter) }

	var rows []fluidui.Element

	// 1. Virtual Favorites Group
	var favConns []session.ConnectionConfig
	for _, c := range conns {
		if favs[c.ID] && filterMatch(c) {
			favConns = append(favConns, c)
		}
	}
	if len(favConns) > 0 {
		expanded := n.expandedGroups["__favorites__"]
		rows = append(rows, n.buildGroupRow(&session.ConnectionGroup{Icon: "lucide:star", Color: "yellow"}, "__favorites__", n.T("sidebar.favorites"), len(favConns), expanded))
		if expanded {
			for _, c := range favConns {
				rows = append(rows, n.buildConnectionRow(c, "fav-", true, true))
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
		gid := connGroupID(c)
		if gid != "" && validGroups[gid] {
			byGroup[gid] = append(byGroup[gid], c)
		} else {
			ungrouped = append(ungrouped, c)
		}
	}

	for _, g := range groups {
		grp := g
		items := byGroup[grp.ID]
		if (n.sidebarTypeFilter != "" && n.sidebarTypeFilter != "all") && len(items) == 0 {
			continue
		}
		if query != "" && len(items) == 0 && !strings.Contains(strings.ToLower(grp.Name), query) {
			continue
		}
		expanded := n.groupOpen(grp.ID)
		if query != "" || (n.sidebarTypeFilter != "" && n.sidebarTypeFilter != "all") {
			expanded = true
		}
		rows = append(rows, n.buildGroupRow(&grp, grp.ID, grp.Name, len(items), expanded))
		if expanded {
			for _, c := range items {
				rows = append(rows, n.buildConnectionRow(c, "grp-", favs[c.ID], true))
			}
		}
	}

	// 3. Ungrouped connections
	if len(ungrouped) > 0 {
		if len(groups) > 0 {
			expanded := n.expandedGroups["__ungrouped__"]
			if query != "" || (n.sidebarTypeFilter != "" && n.sidebarTypeFilter != "all") {
				expanded = true
			}
			rows = append(rows, n.buildGroupRow(nil, "__ungrouped__", n.T("conn.noGroup"), len(ungrouped), expanded))
			if expanded {
				for _, c := range ungrouped {
					rows = append(rows, n.buildConnectionRow(c, "ung-", favs[c.ID], true))
				}
			}
		} else {
			for _, c := range ungrouped {
				rows = append(rows, n.buildConnectionRow(c, "ung-", favs[c.ID], false))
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
					OnClick: func() { n.showConnectionFormDialog(nil, "") },
				}).ID("sb-empty-new-conn"),
			).Gap(8).Padding(16).Align(fluidui.AlignCenter),
		)
	}

	list := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(2, 4, 8, 4).Fluid(),
	).ID("sb-conn-scroll").Grow(1).Fill()

	label := fmt.Sprintf("%s · %d", n.T("startTab.allConnections"), len(conns))
	if previewDir != "" {
		label += " · Preview"
	}
	summary := fluidui.Text(label).ID("sb-total").FontSize(12).Color(p.TextMuted).Padding(3, 8).NoShrink()
	return fluidui.FlexColumn(searchRow, summary, list).ID("sb-conn-panel").Grow(1).Fill()
}

func (n *NativeUI) buildGroupRow(grp *session.ConnectionGroup, groupID, name string, count int, expanded bool) fluidui.Element {
	p := n.palette
	chevron := lucide.ChevronRight
	if expanded {
		chevron = lucide.ChevronDown
	}
	row := clickable(fluidui.FlexRow(
		fluidui.NewIcon(chevron, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
		n.groupIconEl(grp, expanded, 16),
		fluidui.Text(name).FontSize(14).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
		fluidui.Text(fmt.Sprintf("%d", count)).FontSize(12).Color(p.TextDisabled).NoShrink(),
	).ID("sb-grp-"+groupID).
		Gap(7).
		Height(fluidui.Px(36)).
		Padding(0, 10, 0, 8).
		Align(fluidui.AlignCenter).
		Radius(5), func() {
		n.expandedGroups[groupID] = !n.groupOpen(groupID)
		n.saveLocalUIState()
		n.renderSidebar()
	})
	if grp == nil || grp.ID == "" {
		return row
	}
	return fluidui.NewContextMenu(n.groupContextMenu(grp), row).ID("group-context-" + groupID).Height(fluidui.Px(36)).Fluid().NoShrink()
}

func (n *NativeUI) groupContextMenu(grp *session.ConnectionGroup) fluidui.ContextMenuProps {
	g := *grp
	return fluidui.ContextMenuProps{
		Options: []fluidui.SelectOption{
			n.menuItem("new", "header.newConnection", lucide.Plus),
			n.menuItem("new-ws", "workspace.newWorkspace", lucide.LayoutGrid),
			{Kind: fluidui.MenuSeparator},
			n.menuItem("edit", "common.edit", lucide.Pencil),
			{Value: "delete", Label: n.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
		},
		OnAction: func(action string) {
			switch action {
			case "new":
				n.showConnectionFormDialog(nil, g.ID)
			case "new-ws":
				n.mu.RLock()
				var members []session.ConnectionConfig
				for _, c := range n.connections {
					if connGroupID(c) == g.ID && isNativeTerminal(c.Type) {
						members = append(members, c)
					}
				}
				n.mu.RUnlock()
				n.openWorkspaceTab(members)
			case "edit":
				n.showGroupDialog(&g)
			case "delete":
				n.confirmAction(n.T("common.delete"), g.Name, func() {
					n.deleteGroup(g.ID)
				})
			}
		},
	}
}

func (n *NativeUI) deleteGroup(groupID string) {
	go func() {
		n.storeWrite.Lock()
		defer n.storeWrite.Unlock()
		data, err := n.app.LoadConnections()
		if err != nil {
			n.toast(n.T("common.delete"), err.Error(), fluidui.Destructive)
			return
		}
		var keptGroups []session.ConnectionGroup
		for _, g := range data.Groups {
			if g.ID != groupID {
				keptGroups = append(keptGroups, g)
			}
		}
		data.Groups = keptGroups
		for i := range data.Connections {
			if connGroupID(data.Connections[i]) == groupID {
				data.Connections[i].GroupId = nil
			}
		}
		if err := n.app.SaveConnections(data); err != nil {
			n.toast(n.T("common.delete"), err.Error(), fluidui.Destructive)
			return
		}
		n.mu.Lock()
		n.groups = append([]session.ConnectionGroup(nil), data.Groups...)
		n.connections = append([]session.ConnectionConfig(nil), data.Connections...)
		n.mu.Unlock()
		n.post(func() {
			n.renderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				if t.StartGroupID == groupID {
					t.StartGroupID = ""
				}
				n.renderActiveTab()
			}
		})
	}()
}

func (n *NativeUI) buildConnectionRow(conn session.ConnectionConfig, prefix string, isFav bool, indented bool) fluidui.Element {
	p := n.palette
	rowHeight := max(54.0, 54*n.uiScale())
	c := conn
	selected := n.selectedConnID == c.ID
	bg := p.BgElevated
	if selected {
		bg = p.BgActive
	}
	leftPad := 8.0
	if indented {
		leftPad = 20.0
	}
	name := c.Name
	sub := connectionSubtitle(c)

	menu := n.connectionMenu(c, isFav)
	rowActionMenu := fluidui.NewDropdownMenu("⋯", menu).ID("sb-more-" + prefix + c.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)).NoShrink()

	row := clickable(fluidui.FlexRow(
		n.connectionIconEl(&c, "", 16),
		fluidui.FlexColumn(
			fluidui.Text(name).ID("sb-name-"+prefix+c.ID).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
			fluidui.Text(sub).ID("sb-sub-"+prefix+c.ID).FontSize(12).Color(p.TextMuted).Truncate(true),
		).Gap(3).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
		rowActionMenu,
	).ID("sb-item-"+prefix+c.ID).
		Gap(9).
		Height(fluidui.Px(rowHeight)).
		Padding(5, 6, 5, leftPad).
		Align(fluidui.AlignCenter).
		Radius(6).
		Background(fluidui.Solid(bg)), func() {
		n.selectedConnID = c.ID
		n.openConnection(c)
	})
	hoverBg := p.BgHover
	if selected {
		hoverBg = p.BgActive
	}
	row = attachHoverReveal(row, rowActionMenu.Widget, bg, hoverBg, selected)
	return fluidui.NewContextMenu(menu, row).ID("sb-context-" + prefix + c.ID).Height(fluidui.Px(rowHeight)).Fluid().NoShrink()
}

func (n *NativeUI) connectionMenu(c session.ConnectionConfig, isFav bool) fluidui.ContextMenuProps {
	// Build Move-to-Group submenu
	n.mu.RLock()
	moveChildren := []fluidui.SelectOption{{Value: "move:__none__", Label: n.T("conn.noGroup")}}
	for _, g := range n.groups {
		moveChildren = append(moveChildren, fluidui.SelectOption{Value: "move:" + g.ID, Label: g.Name, Checked: connGroupID(c) == g.ID})
	}
	n.mu.RUnlock()

	menuOpts := []fluidui.SelectOption{
		{Value: "connect", Label: n.T("sidebar.connect"), Icons: fluidui.IconSlots{Leading: lucide.Play}},
	}
	if isNativeTerminal(c.Type) {
		choices := []fluidui.SelectOption{{Value: "workspace", Label: n.T("workspace.newWorkspace")}}
		for _, tab := range n.tabs {
			if tab.Type == tabTypeWorkspace {
				choices = append(choices, fluidui.SelectOption{Value: "pane:" + tab.ID, Label: tab.Title})
			}
		}
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "workspaces", Label: n.T("sidebar.connectToWorkspace"), Children: choices, Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}})
	}
	if c.Type == "ssh" {
		if c.FileTransferProto != "none" {
			key := n.T("sidebar.connectSftp")
			if c.FileTransferProto == "scp" {
				key = n.T("sidebar.connectScp")
			}
			menuOpts = append(menuOpts, fluidui.SelectOption{Value: "sftp", Label: key, Icons: fluidui.IconSlots{Leading: lucide.FolderOpen}})
		}
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "monitor", Label: n.T("sidebar.connectMonitor"), Icons: fluidui.IconSlots{Leading: lucide.Activity}})
	}
	if c.Type == "wsl" {
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "wsl-file", Label: n.T("sidebar.connectWslFile")})
	}
	favLabel := n.T("sidebar.addToFavorites")
	if isFav {
		favLabel = n.T("sidebar.removeFromFavorites")
	}
	menuOpts = append(menuOpts,
		fluidui.SelectOption{Value: "edit", Label: n.T("sidebar.edit"), Icons: fluidui.IconSlots{Leading: lucide.Pencil}},
		fluidui.SelectOption{Value: "rename", Label: n.T("common.rename")},
		fluidui.SelectOption{Value: "group", Label: n.T("conn.newGroupTitle")},
		fluidui.SelectOption{Value: "duplicate", Label: n.T("sidebar.duplicate"), Icons: fluidui.IconSlots{Leading: lucide.Copy}},
		fluidui.SelectOption{Value: "move-group", Label: n.T("conn.moveTo"), Icons: fluidui.IconSlots{Leading: lucide.Folder}, Children: moveChildren},
		fluidui.SelectOption{Value: "fav", Label: favLabel, Icons: fluidui.IconSlots{Leading: lucide.Star}, Checked: isFav},
		fluidui.SelectOption{Value: "delete", Label: n.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
	)

	return fluidui.ContextMenuProps{
		Variant: fluidui.Ghost,
		Options: menuOpts,
		OnAction: func(val string) {
			switch {
			case val == "connect":
				n.openConnection(c)
			case val == "workspace":
				n.openWorkspaceTab([]session.ConnectionConfig{c})
			case val == "group":
				n.showGroupDialog(nil)
			case val == "rename":
				n.renameConnection(c)
			case val == "vue":
				n.openCompanion("fluid:connect", c)
			case val == "wsl-file":
				cc := c
				cc.Type = "wsl-file"
				n.openConnection(cc)
			case strings.HasPrefix(val, "pane:"):
				for _, tab := range n.tabs {
					if tab.Type == tabTypeWorkspace && tab.ID == strings.TrimPrefix(val, "pane:") {
						sub := &uiTab{ID: "pane-" + uuid.NewString(), Type: tabTypeTerminal, Title: c.Name, Conn: &c}
						pane := newUITerminalTab(n, sub)
						tab.wsPanes = append(tab.wsPanes, pane)
						n.activateTab(tab.ID)
						pane.connect()
						break
					}
				}
			case val == "sftp":
				cc := c
				cc.Type = "sftp"
				if c.FileTransferProto == "scp" {
					cc.Type = "scp"
				}
				n.openConnection(cc)
			case val == "monitor":
				cc := c
				cc.Type = "monitor"
				n.openConnection(cc)
			case val == "edit":
				cc := c
				n.showConnectionFormDialog(&cc, connGroupID(c))
			case val == "duplicate":
				cc := c
				cc.ID = uuid.NewString()
				cc.Name = c.Name + " (Copy)"
				go func() {
					if err := n.upsertConnection(cc); err != nil {
						n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			case strings.HasPrefix(val, "move:"):
				target := strings.TrimPrefix(val, "move:")
				cc := c
				if target == "__none__" {
					cc.GroupId = nil
				} else {
					cc.GroupId = &target
				}
				go func() {
					if err := n.upsertConnection(cc); err != nil {
						n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.post(func() {
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			case val == "fav":
				n.toggleFavorite(c.ID)
			case val == "delete":
				n.confirmAction(n.T("common.delete"), c.Name+" · "+c.Host, func() { n.deleteConnection(c.ID) })
			}
		},
	}
}

func (n *NativeUI) toggleFavorite(connID string) {
	go func() {
		n.mu.Lock()
		if n.favorites[connID] {
			delete(n.favorites, connID)
		} else {
			n.favorites[connID] = true
		}
		var list []string
		for id := range n.favorites {
			list = append(list, id)
		}
		n.mu.Unlock()
		if err := n.app.SaveFavoriteConnections(list); err != nil {
			n.toast(n.T("sidebar.favorites"), err.Error(), fluidui.Destructive)
			n.post(n.hydrate)
			return
		}
		n.post(func() {
			n.renderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				n.renderActiveTab()
			}
		})
	}()
}

func (n *NativeUI) deleteConnection(connID string) {
	go func() {
		n.storeWrite.Lock()
		defer n.storeWrite.Unlock()
		data, err := n.app.LoadConnections()
		if err != nil {
			n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		var kept []session.ConnectionConfig
		for _, c := range data.Connections {
			if c.ID != connID {
				kept = append(kept, c)
			}
		}
		data.Connections = kept
		if err := n.app.SaveConnections(data); err != nil {
			n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		n.mu.Lock()
		n.connections = append([]session.ConnectionConfig(nil), data.Connections...)
		n.mu.Unlock()
		n.post(func() {
			n.renderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				n.renderActiveTab()
			}
		})
	}()
}

func connectionSubtitle(c session.ConnectionConfig) string {
	switch c.Type {
	case "local":
		if c.ShellPath != "" {
			return shortShellName(c.ShellPath)
		}
		return "Local Shell"
	case "web":
		return c.Host
	case "serial":
		if c.SerialPort != "" {
			return c.SerialPort
		}
		return "Serial"
	default:
		defaultPort := 0
		if c.Type == "ssh" || c.Type == "sftp" || c.Type == "mosh" {
			defaultPort = 22
		}
		if c.User != "" && c.Host != "" {
			if c.Port > 0 && c.Port != defaultPort {
				return fmt.Sprintf("%s@%s:%d", c.User, c.Host, c.Port)
			}
			return fmt.Sprintf("%s@%s", c.User, c.Host)
		}
		if c.Host != "" {
			if c.Port > 0 && c.Port != defaultPort {
				return fmt.Sprintf("%s:%d", c.Host, c.Port)
			}
			return c.Host
		}
		return strings.ToUpper(c.Type)
	}
}

func isNativeTerminal(kind string) bool {
	switch kind {
	case "ssh", "local", "wsl", "telnet", "mosh", "serial", "winrm", "tcp":
		return true
	}
	return false
}
func (n *NativeUI) renameConnection(c session.ConnectionConfig) {
	prop := fluidui.NewProperty(c.Name)
	n.showModal("connection-rename", n.T("common.rename"), c.Name, 420, fluidui.Input().ID("rename-input").BindValue(prop),
		fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}),
			fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{OnClick: func() {
				name := strings.TrimSpace(prop.Get())
				if name == "" {
					return
				}
				n.closeModal()
				go func() {
					n.storeWrite.Lock()
					defer n.storeWrite.Unlock()
					data, err := n.app.LoadConnections()
					if err == nil {
						for i := range data.Connections {
							if data.Connections[i].ID == c.ID {
								data.Connections[i].Name = name
								err = n.app.SaveConnections(data)
								break
							}
						}
					}
					if err != nil {
						n.toast(n.T("common.rename"), err.Error(), fluidui.Destructive)
						return
					}
					n.mu.Lock()
					n.connections = append([]session.ConnectionConfig(nil), data.Connections...)
					n.mu.Unlock()
					n.post(func() {
						n.renderSidebar()
						if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
							n.renderActiveTab()
						}
					})
				}()
			}})).Gap(8))
}
