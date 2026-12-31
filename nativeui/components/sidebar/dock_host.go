//go:build fluidui && !server && !android

package sidebar

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (n *Docks) RenderBottomDock() {
	px := n.Metrics().Px
	host, ok := n.UI.Lookup("bottom-dock-host")
	if !ok || host == nil {
		return
	}
	n.Overview.Sync()
	if !n.DockShown() {
		host.Hidden = true
		host.Flex.Height = fluidui.Px(0)
		n.ReplaceChildren("bottom-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Height = fluidui.Px(220)
	p := n.Palette

	type bTab struct {
		id    string
		label string
		icon  lucide.Icon
	}
	bTabs := []bTab{
		{PanelMonitor, n.T("header.monitor"), lucide.Activity},
		{PanelCommandSend, n.T("sidebar.commandSend"), lucide.Send},
		{PanelNotes, n.T("notes.notesTab"), lucide.NotebookPen},
	}

	var stripItems []fluidui.Element
	for _, bt := range bTabs {
		t := bt
		active := n.BottomActiveView == t.id
		bg := p.BgElevated
		fg := p.TextSecondary
		icCol := p.TextMuted
		if active {
			bg = p.BgActive
			fg = p.TextPrimary
			icCol = p.TextPrimary
		}
		pill := components.Clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(t.icon, fluidui.IconOptions{Color: icCol}).Size(px(12), px(12)).NoShrink(),
				fluidui.Text(t.label).FontSize(components.Font(12)).Weight(500).Color(fg),
			).ID("bottom-tab-"+t.id).Gap(px(4)).Height(fluidui.Px(px(26))).Padding(0, px(8), 0, px(8)).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(bg)).NoShrink(),
			func() {
				n.BottomPanelVisible = true
				n.BottomActiveView = t.id
				n.RenderBottomDock()
			},
		)
		if !active {
			pill = components.HoverReveal(pill, nil, p.BgElevated, p.BgHover, false)
		}
		stripItems = append(stripItems, pill)
	}

	moreMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			n.MenuItem(PanelMonitor, "header.monitor", lucide.Activity),
			n.MenuItem(PanelCommandSend, "sidebar.commandSend", lucide.Send),
			n.MenuItem(PanelNotes, "notes.notesTab", lucide.NotebookPen),
			{Kind: fluidui.MenuSeparator},
			n.MenuItem(PanelQuickCommands, "quickCommands.quickCommandsTab", lucide.SquareTerminal),
			n.MenuItem(PanelHistory, "quickCommands.historyTab", lucide.Clock),
		},
		OnAction: func(act string) {
			n.BottomPanelVisible = true
			n.BottomActiveView = act
			n.RenderBottomDock()
		},
	}).ID("bottom-dock-more").Size(px(26), px(26)).NoShrink()
	moreMenu.Widget.Icons.Leading = lucide.Ellipsis
	moreMenu.Widget.PopupBounds.W = 160

	stripItems = append(stripItems,
		fluidui.FlexRow().Grow(1),
		moreMenu,
		n.Metrics().HoverIconButton("bottom-dock-close", lucide.X, 14, 26, p.TextMuted, p.TextPrimary, n.T("common.collapse"), n.ToggleBottomDock),
	)

	strip := fluidui.FlexRow(stripItems...).
		Gap(px(2)).Padding(px(6), px(6), px(4), px(6)).Align(fluidui.AlignCenter).
		Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var body fluidui.Element
	switch n.BottomActiveView {
	case PanelCommandSend:
		body = n.buildCommandSendPanel()
	case PanelNotes:
		body = n.BuildNotesPanel()
	case PanelQuickCommands:
		body = n.BuildQuickCommandsPanel()
	case PanelHistory:
		body = n.BuildHistoryPanel()
	default:
		body = n.Overview.Build()
	}

	dock := fluidui.FlexColumn(
		strip,
		fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		body,
	).
		ID("bottom-dock-panel").
		Fill().
		Radius(n.PanelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgBase)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.ReplaceChildren("bottom-dock-host", dock)
}

func (n *Docks) RenderRightDock() {
	px := n.Metrics().Px
	host, ok := n.UI.Lookup("right-dock-host")
	if !ok || host == nil {
		return
	}
	if !n.RightPanelVisible {
		host.Hidden = true
		host.Flex.Width = fluidui.Px(0)
		if sep, ok := n.UI.Lookup("right-dock-sep"); ok && sep.Flex != nil {
			sep.Hidden = true
			sep.Flex.Width = fluidui.Px(0)
		}
		n.ReplaceChildren("right-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Width = fluidui.Px(n.RightPanelWidth)
	if sep, ok := n.UI.Lookup("right-dock-sep"); ok && sep.Flex != nil {
		sep.Hidden = false
		sep.Flex.Width = fluidui.Px(6)
	}
	p := n.Palette

	strip := fluidui.FlexRow(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Sparkles, fluidui.IconOptions{Color: p.TextPrimary}).Size(px(14), px(14)).NoShrink(),
			fluidui.Text(n.T("ai.title")).FontSize(components.Font(12)).Weight(600).Color(p.TextPrimary).NoShrink(),
		).Gap(px(4)).Height(fluidui.Px(px(26))).Padding(0, px(8), 0, px(8)).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
		fluidui.FlexRow().Grow(1),
		n.Metrics().IconButton("right-dock-close", lucide.X, 14, 26, p.TextMuted, n.ToggleRightDock),
	).Gap(px(2)).Height(fluidui.Px(px(32))).Padding(px(6), px(6), 0, px(6)).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	body := n.BuildAI()

	dock := fluidui.FlexColumn(strip, body).
		ID("right-dock-panel").
		Fill().
		Radius(n.PanelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.ReplaceChildren("right-dock-host", dock)
}

// Preserve explicit folds across rerenders, but show every folder on first open.
