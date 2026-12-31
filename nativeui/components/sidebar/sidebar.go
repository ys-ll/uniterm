//go:build fluidui && !server && !android

package sidebar

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/monitor"
)

// Dock panel views matching frontend/src/components/Sidebar.vue.
const (
	PanelConnections   = "connections"
	PanelFiles         = "files"
	PanelTunnels       = "tunnels"
	PanelQuickCommands = "quickCommands"
	PanelMacros        = "macros"
	PanelNotes         = "notes"
	PanelHistory       = "history"
	PanelMonitor       = "monitor"
	PanelCommandSend   = "commandSend"
	PanelAI            = "ai"
)

type State struct {
	SidebarVisible     bool
	SidebarActiveView  string
	BottomActiveView   string
	BottomPanelVisible bool
	RightPanelVisible  bool
	RightPanelWidth    float64
	CommandDraft       *fluidui.Property[string]
	CommandScope       string
	CommandAppend      bool
}

type Docks struct {
	*Panels
	*State
	Overview                                         *monitor.Overview
	PanelRadius                                      func() float64
	DockShown                                        func() bool
	ReplaceChildren                                  func(string, ...fluidui.Element)
	BuildFiles, BuildAI                              func() fluidui.Element
	ToggleSidebar, ToggleBottomDock, ToggleRightDock func()
	Send                                             func(string) int
}

type dockViewMeta struct {
	Key      string
	TitleKey string
	Icon     lucide.Icon
}

var leftDockViews = []dockViewMeta{
	{PanelConnections, "header.connections", lucide.Network},
	{PanelTunnels, "tunnels.tunnelsTab", lucide.ArrowLeftRight},
	{PanelQuickCommands, "quickCommands.quickCommandsTab", lucide.Zap},
	{PanelHistory, "quickCommands.historyTab", lucide.Clock},
	{PanelMacros, "macros.macrosTab", lucide.CircleDot},
}

func (n *Docks) RenderSidebar() {
	px := n.Metrics().Px
	host, ok := n.UI.Lookup("left-dock-host")
	if !ok || host == nil {
		return
	}
	if !n.SidebarVisible {
		host.Hidden = true
		host.Flex.Width = fluidui.Px(0)
		if sep, ok := n.UI.Lookup("left-dock-sep"); ok && sep.Flex != nil {
			sep.Hidden = true
			sep.Flex.Width = fluidui.Px(0)
		}
		n.ReplaceChildren("left-dock-host")
		return
	}
	host.Hidden = false
	host.Flex.Width = fluidui.Px(n.SidebarWidth)
	if sep, ok := n.UI.Lookup("left-dock-sep"); ok && sep.Flex != nil {
		sep.Hidden = false
		sep.Flex.Width = fluidui.Px(6)
	}
	p := n.Palette

	// Build active dock view list — dynamically include MobaXterm-style PanelFiles panel for SSH tabs!
	activeTab := n.CurrentTab()
	hasSSHFiles := activeTab != nil && activeTab.Type == "terminal" && activeTab.Conn != nil &&
		activeTab.Conn.Type == "ssh" && activeTab.Conn.FileTransferProto != "none"
	if !hasSSHFiles && n.SidebarActiveView == PanelFiles {
		n.SidebarActiveView = PanelConnections
	}

	views := make([]dockViewMeta, 0, len(leftDockViews)+1)
	for i, vm := range leftDockViews {
		views = append(views, vm)
		if i == 0 && hasSSHFiles {
			views = append(views, dockViewMeta{PanelFiles, "header.files", lucide.FolderTree})
		}
	}

	// Top dock strip: keep all icons + close button cleanly visible without horizontal overflow!
	// Use compact icon-only pill when 6+ tabs are present (matching Screenshot 1 1:1).
	compactStrip := len(views) >= 6 || n.SidebarWidth < 250 || n.Metrics().TextScale() > 1.15
	var stripBtns []fluidui.Element
	for _, vm := range views {
		v := vm
		active := n.SidebarActiveView == v.Key
		if active && !compactStrip {
			stripBtns = append(stripBtns, components.Clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(v.Icon, fluidui.IconOptions{Color: p.TextPrimary}).Size(px(14), px(14)).NoShrink(),
					fluidui.Text(n.T(v.TitleKey)).FontSize(components.Font(12)).Weight(600).Color(p.TextPrimary).NoShrink(),
				).ID("left-strip-"+v.Key).Gap(px(4)).Height(fluidui.Px(px(26))).Padding(0, px(8), 0, px(8)).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
				func() { n.SidebarActiveView = v.Key; n.RenderSidebar() },
			))
		} else if active {
			stripBtns = append(stripBtns, components.Clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(v.Icon, fluidui.IconOptions{Color: p.TextPrimary}).Size(px(14), px(14)).NoShrink(),
				).ID("left-strip-"+v.Key).Size(px(26), px(26)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
				func() { n.SidebarActiveView = v.Key; n.RenderSidebar() },
			))
		} else {
			stripBtns = append(stripBtns,
				n.Metrics().IconButton("left-strip-"+v.Key, v.Icon, 14, 26, p.TextMuted, func() {
					n.SidebarActiveView = v.Key
					n.RenderSidebar()
				}),
			)
		}
	}
	stripBtns = append(stripBtns,
		fluidui.FlexRow().Grow(1),
		n.Metrics().IconButton("left-dock-collapse", lucide.X, 14, 26, p.TextMuted, n.ToggleSidebar),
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
		Gap(px(2)).
		Height(fluidui.Px(px(32))).
		Padding(px(6), px(6), 0, px(6)).
		Align(fluidui.AlignCenter).
		Background(fluidui.Solid(p.BgElevated)).
		NoShrink()

	var body fluidui.Element
	switch n.SidebarActiveView {
	case PanelConnections:
		body = n.BuildConnectionsPanel()
	case PanelFiles:
		body = n.BuildFiles()
	case PanelQuickCommands:
		body = n.BuildQuickCommandsPanel()
	case PanelMacros:
		body = n.BuildMacrosPanel()
	case PanelNotes:
		body = n.BuildNotesPanel()
	case PanelTunnels:
		body = n.BuildTunnelsPanel()
	case PanelHistory:
		body = n.BuildHistoryPanel()
	default:
		body = n.BuildConnectionsPanel()
	}

	panel := fluidui.FlexColumn(strip, body).
		ID("left-dock-panel").
		Fill().
		Radius(n.PanelRadius()).
		ClipContent(true).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderHover))

	n.ReplaceChildren("left-dock-host", panel)
}
