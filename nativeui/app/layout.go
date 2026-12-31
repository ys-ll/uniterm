//go:build fluidui && !server && !android

package app

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/files"
	"github.com/ys-ll/uniterm/nativeui/components/header"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
)

func (n *NativeUI) RenderHeader() {
	tabs := make([]header.Item, 0, len(n.tabs))
	for _, t := range n.tabs {
		item := header.Item{Tab: &t.Tab, Locked: t.locked, Menu: n.tabMenu(t)}
		if t.termCtrl != nil {
			item.Recording = t.termCtrl.LoggingEnabled || t.termCtrl.Cast != ""
		}
		tabs = append(tabs, item)
	}
	bar := header.Header{
		Context: &n.Context, Tabs: tabs, Strip: &n.tabStrip, MoveTab: n.moveTab, Frameless: n.frameless,
		SidebarVisible: n.SidebarVisible, BottomVisible: n.dockShown(), RightPanelVisible: n.RightPanelVisible,
		ActivateTab: n.activateTab, CloseTab: n.requestTabClose, OpenSettingsSection: n.openSettingsSection,
		OpenNewTab: n.openNewTab, OpenToolsTab: n.openToolsTab, OpenWorkspaceTab: n.openWorkspaceTab,
		ToggleSidebar: n.toggleSidebar, ToggleBottomDock: n.toggleBottomDock, ToggleRightDock: n.toggleRightDock,
		ShowExportConnectionsDialog: n.showExportConnectionsDialog, OpenCompanion: n.openCompanion,
	}
	n.replaceChildren("app-header-host", bar.Build())
}

func (n *NativeUI) buildSidebarFilesPanel(tab *uiTab) fluidui.Element {
	if tab == nil || tab.Conn == nil {
		return fluidui.Text(n.T("sidebar.noConnections")).FontSize(12).Color(n.Palette.TextMuted).Padding(12)
	}
	if tab.companionSFTP == nil {
		st := files.NewSidebar(n.page(tab), func(id string, side *files.Tab) { n.companionBySess[id] = side })
		tab.companionSFTP = st
		go st.Connect()
	}
	return tab.companionSFTP.BuildSidebarCompact()
}

func (n *NativeUI) commandTargets() []*terminal.Tab {
	var targets []*terminal.Tab
	seen := map[string]bool{}
	add := func(tc *terminal.Tab) {
		if tc == nil || tc.Tab.Closed || tc.SessionID == "" || tc.Tab.Status != session.StatusConnected || seen[tc.SessionID] {
			return
		}
		seen[tc.SessionID] = true
		targets = append(targets, tc)
	}
	for _, tab := range n.tabs {
		if n.CommandScope != "all" && tab != n.activeTab() {
			continue
		}
		if n.CommandScope == "current" {
			current := tab.termCtrl
			for _, tc := range tab.wsPanes {
				if tc == n.lastPane || current == nil {
					current = tc
				}
			}
			add(current)
		} else {
			add(tab.termCtrl)
			for _, tc := range tab.wsPanes {
				add(tc)
			}
		}
	}
	return targets
}

func (n *NativeUI) RenderSidebar()    { n.docks.RenderSidebar() }
func (n *NativeUI) RenderRightDock()  { n.docks.RenderRightDock() }
func (n *NativeUI) renderBottomDock() { n.docks.RenderBottomDock() }

// Hide docks temporarily instead of crushing their controls into a narrow column.
// Keep user visibility and preferred widths unchanged when switching tabs.
func (n *NativeUI) fitSettingsDocks(settings bool, width float64) bool {
	available := width - 760 - 24
	left, right := n.SidebarVisible, n.RightPanelVisible
	if settings {
		if left && available < n.SidebarWidth {
			left = false
		}
		if left {
			available -= n.SidebarWidth
		}
		if available < n.RightPanelWidth {
			right = false
		}
	}
	changed := false
	for _, side := range []struct {
		id      string
		visible bool
	}{{"left", left}, {"right", right}} {
		for _, suffix := range []string{"-dock-host", "-dock-sep"} {
			if w, ok := n.UI.Lookup(side.id + suffix); ok && w.Hidden == side.visible {
				w.Hidden = !side.visible
				changed = true
			}
		}
	}
	return changed
}

func (n *NativeUI) panelRadius() float64 {
	if n.Settings.UiPanelRadius != nil {
		r := float64(*n.Settings.UiPanelRadius)
		if r >= 0 && r <= 16 {
			return r
		}
	}
	return 8
}

func (n *NativeUI) dockResizeHandle(sepID, hostID string, isLeft bool) fluidui.Element {
	el := fluidui.FlexColumn().
		ID(sepID).
		Width(fluidui.Px(6)).
		NoShrink()
	if el.Widget != nil {
		cur := fluidui.CursorEWResize
		el.Widget.CursorOverride = &cur
		var dragging bool
		var startX float64
		el.Widget.OnPointer = func(ev fluidui.PointerEvent) bool {
			switch ev.Phase {
			case fluidui.PointerPress:
				dragging = true
				startX = ev.X
				return true
			case fluidui.PointerMove:
				if !dragging {
					return false
				}
				dx := ev.X - startX
				if isLeft {
					w := n.SidebarWidth + dx
					if w < 200 {
						w = 200
					} else if w > 640 {
						w = 640
					}
					n.SidebarWidth = w
					if host, ok := n.UI.Lookup(hostID); ok && host != nil && host.Flex != nil {
						host.Flex.Width = fluidui.Px(w)
					}
				} else {
					w := n.RightPanelWidth - dx
					if w < 280 {
						w = 280
					} else if w > 720 {
						w = 720
					}
					n.RightPanelWidth = w
					if host, ok := n.UI.Lookup(hostID); ok && host != nil && host.Flex != nil {
						host.Flex.Width = fluidui.Px(w)
					}
				}
				return true
			case fluidui.PointerRelease, fluidui.PointerCancel:
				if dragging {
					dragging = false
					n.saveLocalUIState()
					return true
				}
			}
			return false
		}
	}
	return el
}

func (n *NativeUI) SetPanelToggleLayout(layout string) {
	if layout != "right" && layout != "split" || n.PanelToggleLayout == layout {
		return
	}
	n.PanelToggleLayout = layout
	n.saveLocalUIState()
	n.RenderHeader()
	if t := n.activeTab(); t != nil && t.Type == tabTypeSettings {
		n.RenderActiveTab()
	}
}

func (n *NativeUI) saveLocalUIState() {
	if n.App == nil || n.App.LocalState() == nil {
		return
	}
	toggleLayout := n.PanelToggleLayout
	sidebarVis := n.SidebarVisible
	bottomVis, explicit := n.BottomPanelVisible, n.bottomDockExplicit
	rightVis := n.RightPanelVisible
	sbW := int(n.SidebarWidth)
	aiW := int(n.RightPanelWidth)
	n.StoreMu.RLock()
	var collapsed []string
	for id, open := range n.panels.ExpandedGroups {
		if !open {
			collapsed = append(collapsed, id)
		}
	}
	n.StoreMu.RUnlock()
	// Preserve the order of rapid layout changes without blocking input.
	previous, done := n.layoutSaveDone, make(chan struct{})
	n.layoutSaveDone = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		n.StoreWrite.Lock()
		defer n.StoreWrite.Unlock()
		ls, err := n.App.LocalState().Load()
		if err != nil {
			return
		}
		ls.PanelToggleLayout = toggleLayout
		ls.SidebarVisible = sidebarVis
		if explicit {
			ls.NativeDockVisible = &bottomVis
		}
		ls.AISidebarVisible = rightVis
		ls.SidebarWidth = sbW
		ls.AISidebarWidth = aiW
		ls.CollapsedGroupIds = collapsed
		if err := n.App.LocalState().Save(ls); err != nil {
			n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
		}
	}()
}

func (n *NativeUI) toggleSidebar() {
	n.SidebarVisible = !n.SidebarVisible
	n.saveLocalUIState()
	n.RenderSidebar()
	n.RenderHeader()
}

func (n *NativeUI) dockShown() bool {
	if n.bottomDockExplicit || n.BottomPanelVisible || n.BottomActiveView != sidebar.PanelMonitor {
		return n.BottomPanelVisible
	}
	t := n.monitorTarget()
	return t != nil && t.Conn != nil && t.Conn.Type == "ssh"
}

func (n *NativeUI) toggleBottomDock() {
	n.BottomPanelVisible = !n.dockShown()
	n.bottomDockExplicit = true
	n.saveLocalUIState()
	n.renderBottomDock()
	n.RenderHeader()
}

func (n *NativeUI) toggleRightDock() {
	n.RightPanelVisible = !n.RightPanelVisible
	n.saveLocalUIState()
	n.RenderRightDock()
	n.RenderHeader()
}
