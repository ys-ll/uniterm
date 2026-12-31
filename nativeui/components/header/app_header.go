//go:build fluidui && !server && !android

package header

import (
	"fmt"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/components/icons"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Item struct {
	*workspace.Tab
	Tint string
	Menu fluidui.ContextMenuProps
}

type Header struct {
	*workspace.Context
	Tabs                                                        []Item
	Frameless, SidebarVisible, BottomVisible, RightPanelVisible bool
	ActivateTab, CloseTab, OpenSettingsSection                  func(string)
	OpenStartTab, OpenToolsTab                                  func()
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
	} else {
		items = append(items,
			n.Metrics().IconButton("header-brand", lucide.Terminal, 18, 24, p.Accent, n.OpenStartTab),
		)
	}

	// 2. Tab strip
	var tabEls []fluidui.Element
	for i, t := range n.Tabs {
		tab := t
		active := tab.ID == n.ActiveTabID
		bg := p.BgTitlebar
		fg := p.TextMuted
		if active {
			bg = p.BgSurface
			fg = p.TextPrimary
		}
		for _, c := range uitheme.AccentPresets {
			if tab.Tint == c.ID && c.ID != "default" {
				fg = uitheme.NRGBA(c.DarkHex)
			}
		}
		var tabParts []fluidui.Element
		if tab.Broadcast {
			tabParts = append(tabParts, fluidui.NewIcon(lucide.Radio, fluidui.IconOptions{Color: p.Error}).Size(px(16), px(16)))
		}
		if tab.Conn != nil && tab.Type != "monitor" {
			tabParts = append(tabParts, icons.Connection(n.Palette, tab.Conn, tab.RemoteDistro, px(16)))
		} else {
			iconColor := p.TextMuted
			if tab.Type == "monitor" {
				iconColor = p.CatOther
			} else if active {
				iconColor = p.TextSecondary
			}
			tabParts = append(tabParts,
				fluidui.NewIcon(tabIconForType(tab.Type, tab.Conn), fluidui.IconOptions{
					Color: iconColor,
				}).Width(fluidui.Px(px(16))).Height(fluidui.Px(px(16))).NoShrink(),
			)
		}

		if tab.SessionID != "" || tab.Status == session.StatusConnecting || tab.Status == session.StatusError {
			dotColor := p.TextDisabled
			switch tab.Status {
			case session.StatusConnected:
				dotColor = p.Success
			case session.StatusConnecting:
				dotColor = p.Warning
			case session.StatusError:
				dotColor = p.Error
			}
			tabParts = append(tabParts,
				fluidui.FlexRow().Width(fluidui.Px(px(6))).Height(fluidui.Px(px(6))).Radius(4).Background(fluidui.Solid(dotColor)).NoShrink(),
			)
		}

		title := tab.Title
		if len([]rune(title)) > 18 {
			title = string([]rune(title)[:17]) + "…"
		}
		tabParts = append(tabParts,
			fluidui.Text(title).FontSize(14).Color(fg).NoShrink(),
		)

		if i < 9 {
			hint := fmt.Sprintf("⌘%d", i+1)
			if runtime.GOOS != "darwin" {
				hint = fmt.Sprintf("^%d", i+1)
			}
			tabParts = append(tabParts,
				fluidui.Text(hint).FontSize(components.Font(10)).Color(p.TextDisabled).NoShrink(),
			)
		}

		if len(n.Tabs) > 1 || tab.Type != "start" {
			tabParts = append(tabParts,
				n.Metrics().IconButton("tab-close-"+tab.ID, lucide.X, 14, 16, p.TextMuted, func() { n.CloseTab(tab.ID) }),
			)
		}

		tabItem := components.Clickable(fluidui.FlexRow(tabParts...).
			ID("tab-pill-"+tab.ID).
			Gap(px(6)).
			Padding(0, px(12), 0, px(12)).
			Height(fluidui.Px(px(components.HeaderButton))).
			Align(fluidui.AlignCenter).
			Radius(7).
			Background(fluidui.Solid(bg)).
			NoShrink(), func() { n.ActivateTab(tab.ID) })
		if active {
			tabItem = tabItem.Border(1, fluidui.Solid(p.BorderSubtle))
		}
		tabEls = append(tabEls, fluidui.NewContextMenu(tab.Menu, tabItem).ID("tab-context-"+tab.ID).Height(fluidui.Px(px(components.HeaderButton))).NoShrink())
	}

	// Put WindowDrag() ONLY on the trailing empty drag spacer so every tab pill,
	// close icon, "+" button, and dock toggle receives clicks cleanly on macOS!
	tabEls = append(tabEls,
		n.Metrics().IconButton("header-new-tab", lucide.Plus, 14, 24, p.TextSecondary, n.OpenStartTab),
		fluidui.FlexRow().ID("header-drag-spacer").Height(fluidui.Px(px(components.HeaderButton))).Grow(1).WindowDrag(),
	)

	items = append(items,
		fluidui.FlexRow(tabEls...).ID("header-tab-strip").Gap(4).Align(fluidui.AlignCenter).Grow(1),
	)

	// 3. Dock panel toggles
	leftCol := p.TextMuted
	if n.SidebarVisible {
		leftCol = p.TextPrimary
	}
	botCol := p.TextMuted
	if n.BottomVisible {
		botCol = p.TextPrimary
	}
	rightCol := p.TextMuted
	if n.RightPanelVisible {
		rightCol = p.TextPrimary
	}

	items = append(items, fluidui.FlexRow(
		n.Metrics().IconButton("toggle-left-dock", lucide.PanelLeft, components.ToolbarIcon, components.ToolbarButton, leftCol, n.ToggleSidebar),
		n.Metrics().IconButton("toggle-bottom-dock", lucide.PanelBottom, components.ToolbarIcon, components.ToolbarButton, botCol, n.ToggleBottomDock),
		n.Metrics().IconButton("toggle-right-dock", lucide.PanelRight, components.ToolbarIcon, components.ToolbarButton, rightCol, n.ToggleRightDock),
	).Gap(px(2)).Align(fluidui.AlignCenter).NoShrink())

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

	return bar
}
