//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

func (n *NativeUI) buildStartPage(tab *uiTab) fluidui.Element {
	p := n.palette

	n.mu.RLock()
	conns := append([]session.ConnectionConfig(nil), n.connections...)
	groups := append([]session.ConnectionGroup(nil), n.groups...)
	favs := make(map[string]bool, len(n.favorites))
	for k, v := range n.favorites {
		favs[k] = v
	}
	recents := append([]string(nil), n.recents...)
	shells := append([]string(nil), n.shells...)
	n.mu.RUnlock()

	connByID := make(map[string]session.ConnectionConfig, len(conns))
	for _, c := range conns {
		connByID[c.ID] = c
	}

	blockOrder := []string{"favorites", "recent", "groups"}
	if n.settings.StartPage != nil && len(n.settings.StartPage.Order) > 0 {
		seen := map[string]bool{}
		var ord []string
		for _, k := range n.settings.StartPage.Order {
			if (k == "favorites" || k == "recent" || k == "groups") && !seen[k] {
				ord = append(ord, k)
				seen[k] = true
			}
		}
		for _, k := range []string{"favorites", "recent", "groups"} {
			if !seen[k] {
				ord = append(ord, k)
			}
		}
		blockOrder = ord
	}

	scale := n.uiScale()
	var sections []fluidui.Element

	showLogo := true
	if n.settings.StartPage != nil && n.settings.StartPage.ShowLogo != nil {
		showLogo = *n.settings.StartPage.ShowLogo
	}
	blockVisible := func(key string) bool {
		if n.settings.StartPage != nil && n.settings.StartPage.Visible != nil {
			if v, ok := n.settings.StartPage.Visible[key]; ok {
				return v
			}
		}
		return true
	}

	// 1. Brand header — centered blue "uniTerm" wordmark matching original 1:1
	if showLogo && strings.TrimSpace(n.startSearch) == "" && tab.StartGroupID == "" {
		sections = append(sections,
			fluidui.FlexRow(
				fluidui.Text("uniTerm").FontSize(112.0/3).Weight(600).Color(p.Accent),
			).Justify(fluidui.JustifyCenter).Padding(224.0/3*scale, 0, 26*scale, 0).NoShrink(),
		)
	}

	// 2. Search + Filter bar (left-aligned with cards container)
	searchRow := fluidui.FlexRow(n.typeFilter(false),
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.startSearch,
			Placeholder: n.T("sidebar.searchPlaceholder"),
			OnChange: func(v string) {
				n.startSearch = v
				n.renderActiveTab()
			},
		}).ID("start-search-input").Grow(1).Height(fluidui.Px(40)),
	).Gap(9).Padding(0, 0, 9, 0).Align(fluidui.AlignCenter).NoShrink()
	sections = append(sections, searchRow)

	// 3. Action buttons row — LEFT-aligned matching original uniTerm 1:1
	var shellOpts []fluidui.SelectOption
	for _, sh := range shells {
		shellOpts = append(shellOpts, fluidui.SelectOption{
			Value:   "run:" + sh,
			Label:   shortShellName(sh),
			Checked: n.settings.DefaultLocalShell == sh,
			Icons:   fluidui.IconSlots{Leading: lucide.SquareTerminal},
		})
	}
	if len(shells) > 0 {
		var pinOpts []fluidui.SelectOption
		for _, sh := range shells {
			pinOpts = append(pinOpts, fluidui.SelectOption{
				Value:   "pin:" + sh,
				Label:   shortShellName(sh),
				Checked: n.settings.DefaultLocalShell == sh,
				Icons:   fluidui.IconSlots{Leading: lucide.Pin},
			})
		}
		shellOpts = append(shellOpts,
			fluidui.SelectOption{Kind: fluidui.MenuSeparator},
			fluidui.SelectOption{Value: "pin-menu", Label: n.T("settings.defaultLocalShell"), Icons: fluidui.IconSlots{Leading: lucide.Pin}, Children: pinOpts, SubmenuWidth: 160},
		)
	}

	gid := tab.StartGroupID
	if gid == "__ungrouped__" {
		gid = ""
	}
	newButton := fluidui.NewButton(n.T("header.newConnection"), fluidui.ButtonProps{
		Variant: fluidui.Default,
		Icons:   fluidui.IconSlots{Leading: lucide.Plus, Options: fluidui.IconOptions{}},
		OnClick: func() { n.showConnectionFormDialog(nil, gid) },
	}).ID("start-btn-new-conn").Size(134, 40)
	newMenu := fluidui.ContextMenuProps{Options: []fluidui.SelectOption{
		n.menuItem("new", "header.newConnection", lucide.Plus), n.menuItem("folder", "conn.newGroupTitle", lucide.FolderPlus),
		n.menuItem("workspace", "workspace.newWorkspace", lucide.LayoutGrid), n.menuItem("local", "conn.startLocalTerminal", lucide.SquareTerminal),
		n.menuItem("tools", "tools.title", lucide.Wrench),
	}, OnAction: func(action string) {
		switch action {
		case "new":
			n.showConnectionFormDialog(nil, gid)
		case "tools":
			n.openToolsTab()
		default:
			n.tabAction(tab, action)
		}
	}}
	actionChildren := []fluidui.Element{
		fluidui.NewContextMenu(newMenu, newButton).ID("start-create-menu").Size(134, 40).NoShrink(),
		fluidui.NewButton(n.T("workspace.newWorkspace"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.LayoutGrid, Options: fluidui.IconOptions{}},
			OnClick: func() { n.openWorkspaceTab(nil) },
		}).ID("start-btn-new-ws").Size(148, 40),
		fluidui.NewButton(n.T("conn.startLocalTerminal"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.SquareTerminal, Options: fluidui.IconOptions{}},
			OnClick: func() { n.openLocalTerminal(n.settings.DefaultLocalShell) },
		}).ID("start-btn-local-term").Size(132, 40),
	}
	if len(shellOpts) > 0 {
		shellDropBtn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
			Variant: fluidui.Secondary,
			Options: shellOpts,
			OnAction: func(sh string) {
				if strings.HasPrefix(sh, "pin:") {
					n.settings.DefaultLocalShell = strings.TrimPrefix(sh, "pin:")
					n.saveAndApplySettings()
				} else {
					n.openLocalTerminal(strings.TrimPrefix(sh, "run:"))
				}
			},
		}).ID("start-btn-shell-menu").Size(38, 40)
		shellDropBtn.Widget.Icons.Leading = lucide.ChevronDown
		shellDropBtn.Widget.PopupBounds.W = 190
		actionChildren[2] = fluidui.FlexRow(actionChildren[2], shellDropBtn).Gap(1).NoShrink()
	}

	sections = append(sections,
		fluidui.FlexRow(actionChildren...).Wrap().Gap(11).Padding(0, 0, 10, 0).Align(fluidui.AlignCenter).NoShrink(),
	)

	query := strings.ToLower(strings.TrimSpace(n.startSearch))
	names := groupNames(groups)
	matches := func(c session.ConnectionConfig) bool { return matchesConnection(c, names, query, n.startTypeFilter) }

	// Group drill-down view
	if tab.StartGroupID != "" {
		grpName := n.T("conn.noGroup")
		if tab.StartGroupID != "__ungrouped__" {
			for _, g := range groups {
				if g.ID == tab.StartGroupID {
					grpName = g.Name
					break
				}
			}
		}
		sections = append(sections,
			fluidui.FlexRow(
				fluidui.NewButton(n.T("startTab.backToStart"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					Icons:   fluidui.IconSlots{Leading: lucide.ArrowLeft, Options: fluidui.IconOptions{}},
					OnClick: func() {
						tab.StartGroupID = ""
						n.renderActiveTab()
					},
				}).ID("start-back-home").Height(fluidui.Px(26)),
				fluidui.Text("/").Color(p.TextDisabled),
				fluidui.Text(grpName).FontSize(13).Weight(600).Color(p.TextPrimary),
			).Gap(6).Align(fluidui.AlignCenter).NoShrink(),
		)

		var grpConns []session.ConnectionConfig
		for _, c := range conns {
			gid := connGroupID(c)
			_, known := names[gid]
			if (tab.StartGroupID == "__ungrouped__" && (gid == "" || !known)) || gid == tab.StartGroupID {
				if matches(c) {
					grpConns = append(grpConns, c)
				}
			}
		}
		if len(grpConns) == 0 {
			sections = append(sections, fluidui.Text(n.T("startTab.emptyGroup")).FontSize(13).Color(p.TextMuted).Padding(12, 0, 0, 0).NoShrink())
		} else {
			sections = append(sections, n.buildStartCardsGrid("grp", grpConns, favs))
		}
	} else {
		// Home view: Favorites, Recent (up to 12), Groups (+ Ungrouped)
		blocks := map[string][]fluidui.Element{}
		var favConns []session.ConnectionConfig
		for _, c := range conns {
			if favs[c.ID] && matches(c) {
				favConns = append(favConns, c)
			}
		}
		if blockVisible("favorites") && len(favConns) > 0 {
			blocks["favorites"] = append(blocks["favorites"],
				fluidui.Text(n.T("startTab.favorites")).FontSize(12).Color(p.TextMuted).Padding(6, 0, 0, 0).NoShrink(),
				n.buildStartCardsGrid("fav", favConns, favs),
			)
		}

		var recentConns []session.ConnectionConfig
		seen := map[string]bool{}
		for _, id := range recents {
			if c, ok := connByID[id]; ok && !seen[id] && matches(c) {
				seen[id] = true
				recentConns = append(recentConns, c)
				if len(recentConns) >= 12 {
					break
				}
			}
		}
		if blockVisible("recent") && len(recentConns) > 0 {
			blocks["recent"] = append(blocks["recent"], n.foldHeading("recent", n.T("startTab.recentConnections"), &tab.foldRecent))
			if !tab.foldRecent {
				blocks["recent"] = append(blocks["recent"], n.buildStartCardsGrid("recent", recentConns, favs))
			}
		}
		if blockVisible("groups") && query == "" {
			if n.startTypeFilter != "" && n.startTypeFilter != "all" {
				var visible []session.ConnectionConfig
				used := map[string]bool{}
				for _, c := range conns {
					if matches(c) {
						visible = append(visible, c)
						used[connGroupID(c)] = true
					}
				}
				var visibleGroups []session.ConnectionGroup
				for _, g := range groups {
					if used[g.ID] {
						visibleGroups = append(visibleGroups, g)
					}
				}
				groups = visibleGroups
				conns = visible
			}
			blocks["groups"] = append(blocks["groups"],
				fluidui.FlexRow(
					fluidui.Text(n.T("startTab.groups")).FontSize(12).Color(p.TextMuted),
					iconBtn("start-add-group", lucide.Plus, 15, 24, p.TextMuted, func() { n.showGroupDialog(nil) }),
				).Gap(4).Align(fluidui.AlignCenter).Padding(12, 0, 0, 0).NoShrink(),
				n.buildStartGroupsGrid(tab, groups, conns),
			)
		}

		{
			for _, key := range blockOrder {
				sections = append(sections, blocks[key]...)
			}
			var filtered []session.ConnectionConfig
			for _, c := range conns {
				if matches(c) {
					filtered = append(filtered, c)
				}
			}
			if len(filtered) > 0 {
				sections = append(sections, n.foldHeading("all", fmt.Sprintf("%s · %d", n.T("startTab.allConnections"), len(filtered)), &tab.foldAll))
				if !tab.foldAll {
					sections = append(sections, n.buildStartCardsGrid("all", filtered, favs))
				}
			}
		}
	}

	// Top-right Start Page Layout settings menu (matching StartTabContent.vue 1:1)
	// Top-right corner layout settings popover (1:1 matching StartTab.vue: Logo switch + Favorites/Recent/Groups reorder & switches)
	ensureStartCfg := func() {
		if n.settings.StartPage == nil {
			n.settings.StartPage = &store.StartPageSettings{Visible: map[string]bool{}}
		}
		if n.settings.StartPage.Visible == nil {
			n.settings.StartPage.Visible = map[string]bool{}
		}
		if len(n.settings.StartPage.Order) == 0 {
			n.settings.StartPage.Order = []string{"favorites", "recent", "groups"}
		}
	}
	var popRows []fluidui.Element
	// Row 1: Show Logo toggle
	popRows = append(popRows, fluidui.FlexRow(
		fluidui.NewIcon(lucide.LayoutGrid, fluidui.IconOptions{Color: p.TextSecondary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
		fluidui.Text(n.T("startTab.showLogo")).FontSize(14).Color(p.TextPrimary).Grow(1),
		fluidui.NewSwitch(fluidui.SwitchProps{
			Checked: showLogo,
			OnChange: func(v bool) {
				ensureStartCfg()
				val := v
				n.settings.StartPage.ShowLogo = &val
				n.saveAndApplySettings()
			},
		}).ID("start-pop-logo"),
	).Gap(10).Padding(8, 12, 8, 12).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

	blockMeta := map[string]struct {
		label string
		icon  lucide.Icon
	}{
		"favorites": {n.T("startTab.favorites"), lucide.Star},
		"recent":    {n.T("startTab.recentConnections"), lucide.Clock},
		"groups":    {n.T("startTab.groups"), lucide.FolderTree},
	}
	for idx, key := range blockOrder {
		k := key
		i := idx
		meta := blockMeta[k]
		upCol := p.TextSecondary
		if i == 0 {
			upCol = p.TextDisabled
		}
		downCol := p.TextSecondary
		if i == len(blockOrder)-1 {
			downCol = p.TextDisabled
		}
		popRows = append(popRows, fluidui.FlexRow(
			fluidui.NewIcon(meta.icon, fluidui.IconOptions{Color: p.TextSecondary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
			fluidui.Text(meta.label).FontSize(14).Color(p.TextPrimary).Grow(1),
			iconBtn("start-pop-up-"+k, lucide.ChevronUp, 14, 24, upCol, func() {
				if i <= 0 {
					return
				}
				ensureStartCfg()
				ord := append([]string(nil), blockOrder...)
				ord[i-1], ord[i] = ord[i], ord[i-1]
				n.settings.StartPage.Order = ord
				n.saveAndApplySettings()
			}),
			iconBtn("start-pop-dn-"+k, lucide.ChevronDown, 14, 24, downCol, func() {
				if i >= len(blockOrder)-1 {
					return
				}
				ensureStartCfg()
				ord := append([]string(nil), blockOrder...)
				ord[i], ord[i+1] = ord[i+1], ord[i]
				n.settings.StartPage.Order = ord
				n.saveAndApplySettings()
			}),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: blockVisible(k),
				OnChange: func(v bool) {
					ensureStartCfg()
					n.settings.StartPage.Visible[k] = v
					n.saveAndApplySettings()
				},
			}).ID("start-pop-sw-"+k),
		).Gap(8).Padding(8, 12, 8, 12).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())
	}

	gearBtn := hoverIconBtn("start-corner-settings", lucide.Settings, 16, 28, p.TextMuted, p.TextPrimary, n.T("settings.title"), func() {
		tab.startLayoutOpen = !tab.startLayoutOpen
		n.renderActiveTab()
	})
	layoutPopover := fluidui.NewPopover(fluidui.PopoverProps{
		Open: tab.startLayoutOpen,
		Options: fluidui.PopoverOptions{
			AnchorID:         "start-corner-settings",
			Side:             fluidui.PopoverBottom,
			Align:            fluidui.PopoverEnd,
			CollisionPadding: 8,
		},
		OnOpenChange: func(open bool) {
			tab.startLayoutOpen = open
			n.renderActiveTab()
		},
	}, fluidui.FlexColumn(popRows...).Gap(2).Padding(6, 4, 6, 4).Width(fluidui.Px(264))).ID("start-corner-popover").Width(fluidui.Px(272))

	topBar := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		gearBtn,
		layoutPopover,
	).Padding(8, 12, 0, 12).NoShrink()

	// Match StartTabContent.vue at each breakpoint, including 4rem side padding.
	centerBox := fluidui.FlexColumn(sections...).
		ID("start-page-content").
		Gap(14*scale).
		Padding(0, 24, 40, 24).
		Fluid().MaxWidth(fluidui.Px(1162*scale + 48)).
		NoShrink()

	centerBox.Widget.OnStepPending = func() bool { return false }
	centerBox.Widget.OnStep = func(ui *fluidui.UI, w *fluidui.Widget) bool {
		viewport, ok := ui.Lookup("start-page-scroll")
		if !ok || viewport.Bounds.W <= 0 {
			return false
		}
		cols := max(1, min(4, int((viewport.Bounds.W/scale-448.0/3+14)/294)))
		desired := fluidui.Px(float64(cols*294-14)*scale + 48)
		if w.Flex.MaxWidth == desired {
			return false
		}
		w.Flex.MaxWidth = desired
		return true
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(
			topBar,
			fluidui.FlexRow(centerBox).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100)).NoShrink(),
		).Width(fluidui.Percent(100)),
	).ID("start-page-scroll").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (n *NativeUI) buildStartCardsGrid(prefix string, conns []session.ConnectionConfig, favs map[string]bool) fluidui.Element {
	p := n.palette
	var rowCards []fluidui.Element
	scale := n.uiScale()
	cardW := 280 * scale
	for _, c := range conns {
		name := c.Name
		sub := connectionSubtitle(c)
		card := clickable(fluidui.FlexRow(
			n.startIcon(n.connectionIconEl(&c, "", 77.0/3*scale)),
			fluidui.FlexColumn(
				fluidui.Text(name).FontSize(14).Weight(600).Color(p.TextPrimary).Truncate(true),
				fluidui.Text(sub).FontSize(35.0/3).Color(p.TextMuted).Truncate(true),
			).Gap(2).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
		).ID("start-card-"+prefix+"-"+c.ID).
			Gap(9*scale).
			Padding(8*scale, 14*scale, 8*scale, 14*scale).
			Width(fluidui.Px(cardW)).
			Height(fluidui.Px(63*scale)).
			Align(fluidui.AlignCenter).
			NoShrink().
			ClipContent(true).
			Radius(8).
			Background(fluidui.Solid(p.BgSurface)).
			Border(1, fluidui.Solid(p.BorderSubtle)), func() { n.openConnection(c) })
		menu := fluidui.NewContextMenu(n.connectionMenu(c, favs[c.ID]), card).ID("start-context-" + prefix + "-" + c.ID).Width(fluidui.Px(cardW)).Height(fluidui.Px(63 * scale)).NoShrink()
		rowCards = append(rowCards, menu)
	}
	return fluidui.FlexRow(rowCards...).Wrap().Gap(14 * scale).Fluid().NoShrink()
}

func (n *NativeUI) buildStartGroupsGrid(tab *uiTab, groups []session.ConnectionGroup, conns []session.ConnectionConfig) fluidui.Element {
	p := n.palette
	counts := make(map[string]int)
	ungroupedCount := 0
	validGroup := make(map[string]bool, len(groups))
	for _, g := range groups {
		validGroup[g.ID] = true
	}
	for _, c := range conns {
		gid := connGroupID(c)
		if gid != "" && validGroup[gid] {
			counts[gid]++
		} else {
			ungroupedCount++
		}
	}

	type groupCardItem struct {
		ID    string
		Name  string
		Count int
		Group *session.ConnectionGroup
	}
	var all []groupCardItem
	for i := range groups {
		gCopy := groups[i]
		all = append(all, groupCardItem{ID: gCopy.ID, Name: gCopy.Name, Count: counts[gCopy.ID], Group: &gCopy})
	}
	if ungroupedCount > 0 {
		all = append(all, groupCardItem{ID: "__ungrouped__", Name: n.T("conn.noGroup"), Count: ungroupedCount})
	}

	var rowCards []fluidui.Element
	scale := n.uiScale()
	cardW := 280 * scale
	for _, g := range all {
		countText := n.T("startTab.connectionsCount", "count", fmt.Sprintf("%d", g.Count))
		card := clickable(fluidui.FlexRow(
			n.startIcon(n.groupIconEl(g.Group, false, 77.0/3*scale)),
			fluidui.FlexColumn(
				fluidui.Text(g.Name).FontSize(14).Weight(600).Color(p.TextPrimary).Truncate(true),
				fluidui.Text(countText).FontSize(35.0/3).Color(p.TextMuted).Truncate(true),
			).Gap(2).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true),
		).ID("start-grp-"+g.ID).
			Gap(9*scale).
			Padding(8*scale, 14*scale, 8*scale, 14*scale).
			Width(fluidui.Px(cardW)).
			Height(fluidui.Px(63*scale)).
			Align(fluidui.AlignCenter).
			NoShrink().
			ClipContent(true).
			Radius(8).
			Background(fluidui.Solid(p.BgSurface)).
			Border(1, fluidui.Solid(p.BorderSubtle)), func() {
			tab.StartGroupID = g.ID
			n.renderActiveTab()
		})
		if g.Group != nil {
			grpCopy := *g.Group
			menu := fluidui.NewContextMenu(n.groupContextMenu(&grpCopy), card).ID("start-grp-ctx-" + g.ID).Width(fluidui.Px(cardW)).Height(fluidui.Px(63 * scale)).NoShrink()
			rowCards = append(rowCards, menu)
		} else {
			rowCards = append(rowCards, card)
		}
	}
	return fluidui.FlexRow(rowCards...).Wrap().Gap(14 * scale).Fluid().NoShrink()
}

func (n *NativeUI) foldHeading(id, label string, folded *bool) fluidui.Element {
	icon := lucide.ChevronDown
	if *folded {
		icon = lucide.ChevronRight
	}
	return clickable(fluidui.FlexRow(fluidui.Text(label).FontSize(13).Color(n.palette.TextMuted), fluidui.NewIcon(icon, fluidui.IconOptions{Color: n.palette.TextMuted}).Size(14, 14)).ID("start-fold-"+id).Gap(5).Align(fluidui.AlignCenter).Height(fluidui.Px(22)).NoShrink(), func() { *folded = !*folded; n.renderActiveTab() })
}

func (n *NativeUI) uiScale() float64 {
	if size := n.settings.UiFontSize; size != nil && *size >= 10 && *size <= 18 {
		return float64(*size) / 14
	}
	return 1
}
func (n *NativeUI) startIcon(el fluidui.Element) fluidui.Element {
	size := 42 * n.uiScale()
	return fluidui.FlexRow(el).Size(size, size).NoShrink().Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(n.controlRadius()).Background(fluidui.Solid(n.palette.BgOverlay))
}
