//go:build fluidui && !server && !android

package header

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Item struct {
	*workspace.Tab
	Locked, Recording bool
	Menu              fluidui.ContextMenuProps
}

type Header struct {
	*workspace.Context
	Tabs                                                        []Item
	Frameless, SidebarVisible, BottomVisible, RightPanelVisible bool
	ActivateTab, CloseTab, OpenSettingsSection                  func(string)
	OpenNewTab, OpenToolsTab                                    func()
	ToggleSidebar, ToggleBottomDock, ToggleRightDock            func()
	ShowExportConnectionsDialog                                 func()
	OpenWorkspaceTab                                            func([]session.ConnectionConfig)
	OpenCompanion                                               func(string, any)
}

func (n *Header) Build() fluidui.Element {
	p := n.Palette
	px := n.Metrics().Px
	if host, ok := n.UI.Lookup("app-header-host"); ok && host.Flex != nil {
		host.Flex.Height = fluidui.Px(px(components.HeaderHeight))
	}
	var items []fluidui.Element

	// 1. macOS: reserve 74px on the left for native AppKit traffic lights
	if runtime.GOOS == "darwin" {
		items = append(items,
			fluidui.FlexRow().ID("mac-traffic-light-spacer").Width(fluidui.Px(78)).Height(fluidui.Px(px(components.HeaderButton))).NoShrink().WindowDrag(),
		)
	} else if n.Frameless {
		items = append(items,
			fluidui.NewIcon(lucide.Terminal, fluidui.IconOptions{Color: p.Accent}).ID("header-brand").Size(px(24), px(24)).NoShrink().WithTooltip("uniTerm"),
		)
	}

	leftCol := p.TextMuted
	if n.SidebarVisible {
		leftCol = p.TextPrimary
	}
	leftToggle := n.Metrics().IconButton("toggle-left-dock", lucide.PanelLeft, components.ToolbarIcon, components.ToolbarButton, leftCol, n.ToggleSidebar).WithTooltip(n.T("sidebar.locSidebar"))
	split := n.PanelToggleLayout == "split"
	if split {
		items = append(items, leftToggle)
	}

	// 2. Tab strip
	var tabEls []fluidui.Element
	for i, tab := range n.Tabs {
		tabEls = append(tabEls, n.tabItem(tab, i))
	}

	// Put WindowDrag() ONLY on the trailing empty drag spacer so every tab pill,
	// close icon, "+" button, and dock toggle receives clicks cleanly on macOS!
	tabEls = append(tabEls,
		n.Metrics().IconButton("header-new-tab", lucide.Plus, 14, components.HeaderButton, p.TextSecondary, n.OpenNewTab),
		fluidui.FlexRow().ID("header-drag-spacer").Height(fluidui.Px(px(components.HeaderButton))).Grow(1).WindowDrag(),
	)

	items = append(items,
		fluidui.FlexRow(tabEls...).ID("header-tab-strip").Gap(px(2)).Align(fluidui.AlignCenter).Grow(1),
	)

	// 3. Dock panel toggles
	var toggles []fluidui.Element
	if !split {
		toggles = append(toggles, leftToggle)
	}
	botCol := p.TextMuted
	if n.BottomVisible {
		botCol = p.TextPrimary
	}
	rightCol := p.TextMuted
	if n.RightPanelVisible {
		rightCol = p.TextPrimary
	}

	toggles = append(toggles,
		n.Metrics().IconButton("toggle-bottom-dock", lucide.PanelBottom, components.ToolbarIcon, components.ToolbarButton, botCol, n.ToggleBottomDock).WithTooltip(n.T("sidebar.locBottom")),
		n.Metrics().IconButton("toggle-right-dock", lucide.PanelRight, components.ToolbarIcon, components.ToolbarButton, rightCol, n.ToggleRightDock).WithTooltip(n.T("sidebar.locRight")),
	)
	items = append(items, fluidui.FlexRow(toggles...).Gap(px(2)).Align(fluidui.AlignCenter).NoShrink())

	// 4. Main Menu Dropdown (1:1 matching original uniTerm ☰ menu)
	items = append(items, n.buildHeaderMainMenu())

	// 5. Windows/Linux frameless window controls
	if n.Frameless && runtime.GOOS != "darwin" {
		items = append(items, fluidui.FlexRow(
			n.Metrics().IconButton("win-min", lucide.Minus, 14, 28, p.TextSecondary, func() {
				if n.App.Window() == nil {
					return
				}
				minTray := n.Settings.MinimizeToTray != nil && *n.Settings.MinimizeToTray
				showTray := n.Settings.ShowTrayIcon == nil || *n.Settings.ShowTrayIcon
				if minTray && showTray {
					n.App.Window().Hide()
				} else {
					n.App.Window().Minimise()
				}
			}),
			n.Metrics().IconButton("win-max", lucide.Square, 14, 28, p.TextSecondary, func() {
				if n.App.Window() != nil {
					n.App.Window().ToggleMaximise()
				}
			}),
			n.Metrics().IconButton("win-close", lucide.X, 14, 28, p.TextSecondary, func() {
				if n.App.Window() == nil {
					return
				}
				showTray := n.Settings.ShowTrayIcon == nil || *n.Settings.ShowTrayIcon
				if n.Settings.CloseToTray && showTray {
					n.App.Window().Hide()
					return
				}
				activeCount := 0
				for _, t := range n.Tabs {
					if t.SessionID != "" && t.Status == session.StatusConnected {
						activeCount++
					}
				}
				promptClose := n.Settings.CloseAppPrompt == nil || *n.Settings.CloseAppPrompt
				if activeCount > 0 && promptClose {
					n.ConfirmAction(n.T("common.close"), n.T("tab.closeConnectedBatchConfirm", "count", activeCount), func() {
						n.App.Window().Close()
					})
					return
				}
				n.App.Window().Close()
			}),
		).Gap(0).Align(fluidui.AlignCenter).NoShrink())
	}

	bar := fluidui.FlexRow(items...).
		ID("app-header-bar").
		Gap(px(2)).
		Padding(px(8), px(8), px(6), px(8)).
		Align(fluidui.AlignCenter).
		Fill().
		Background(fluidui.Solid(p.BgTitlebar))

	return fluidui.NewContextMenu(n.preferencesMenu(), bar).ID("header-preferences").Fill()
}
