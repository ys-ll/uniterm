//go:build fluidui && !server && !android

package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/browser"
	"github.com/ys-ll/uniterm/nativeui/components/containers"
	"github.com/ys-ll/uniterm/nativeui/components/database"
	"github.com/ys-ll/uniterm/nativeui/components/desktop"
	"github.com/ys-ll/uniterm/nativeui/components/files"
	"github.com/ys-ll/uniterm/nativeui/components/monitor"
	"github.com/ys-ll/uniterm/nativeui/components/settings"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/components/tools"
	"github.com/ys-ll/uniterm/nativeui/composables"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func (n *NativeUI) activeTab() *uiTab {
	for _, t := range n.tabs {
		if t.ID == n.ActiveTabID {
			return t
		}
	}
	if len(n.tabs) > 0 {
		return n.tabs[0]
	}
	return nil
}

func (n *NativeUI) activateTab(tabID string) {
	if n.ActiveTabID == tabID {
		return
	}
	n.ActiveTabID = tabID
	n.RenderHeader()
	n.RenderActiveTab()
	if n.SidebarVisible {
		n.RenderSidebar()
	}
	if n.RightPanelVisible {
		n.RenderRightDock()
	}
}

func (n *NativeUI) requestTabClose(id string) {
	for _, t := range n.tabs {
		if t.ID == id {
			n.tabAction(t, "close")
			return
		}
	}
}

func (n *NativeUI) closeTab(tabID string) {
	idx := -1
	for i, t := range n.tabs {
		if t.ID == tabID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	tab := n.tabs[idx]
	tab.Closed = true
	n.releaseTerminal(tab)
	if tab.desktopCtrl != nil {
		tab.desktopCtrl.Stop()
	}
	if tab.k8sCtrl != nil && tab.k8sCtrl.ConnID != "" {
		go n.App.K8sDisconnect(tab.k8sCtrl.ConnID)
	}
	// Clean up backend sessions
	if tab.SessionID != "" {
		if tab.termCtrl != nil {
			tab.termCtrl.Detach()
		}
		delete(n.aiCtrl.Linked, tab.SessionID)
		delete(n.sessionToTab, tab.SessionID)
		delete(n.terminalBySess, tab.SessionID)
		n.terminalIDs.Delete(tab.SessionID)
		go func(sid string) { _ = n.App.CloseSession(sid) }(tab.SessionID)
	}
	if tab.WebProxyID != "" {
		go func(pid string) { _ = n.App.WebProxyStop(pid) }(tab.WebProxyID)
	}
	if tab.companionSFTP != nil && tab.companionSFTP.SessionID != "" {
		csid := tab.companionSFTP.SessionID
		delete(n.companionBySess, csid)
		go func(sid string) { _ = n.App.CloseSession(sid) }(csid)
	}
	for _, pane := range tab.wsPanes {
		pane.Tab.Closed = true
		pane.Detach()
		if pane.SessionID != "" {
			delete(n.aiCtrl.Linked, pane.SessionID)
			delete(n.sessionToTab, pane.SessionID)
			delete(n.terminalBySess, pane.SessionID)
			n.terminalIDs.Delete(pane.SessionID)
			go func(sid string) { _ = n.App.CloseSession(sid) }(pane.SessionID)
		}
	}

	n.tabs = append(n.tabs[:idx], n.tabs[idx+1:]...)
	if len(n.tabs) == 0 {
		// Always keep a Start tab when last tab closes
		st := &uiTab{Tab: workspace.Tab{
			ID:    "tab-start-" + uuid.NewString()[:8],
			Type:  tabTypeStart,
			Title: n.T("startTab.defaultName"),
		}}
		n.tabs = []*uiTab{st}
		n.ActiveTabID = st.ID
	} else if n.ActiveTabID == tabID {
		nextIdx := idx
		if nextIdx >= len(n.tabs) {
			nextIdx = len(n.tabs) - 1
		}
		n.ActiveTabID = n.tabs[nextIdx].ID
	}
	n.RenderHeader()
	n.RenderActiveTab()
	if n.SidebarVisible {
		n.RenderSidebar()
	}
	if n.RightPanelVisible {
		n.RenderRightDock()
	}
}

// The drop position is a boundary in the original list, before removal.
// Moving only the pointers preserves live terminal controllers and keyboard focus.
func (n *NativeUI) moveTab(id string, boundary int) {
	from := slices.IndexFunc(n.tabs, func(t *uiTab) bool { return t.ID == id })
	if from < 0 || boundary < 0 || boundary > len(n.tabs) {
		return
	}
	if from < boundary {
		boundary--
	}
	if from == boundary {
		return
	}
	tab := n.tabs[from]
	n.tabs = slices.Insert(slices.Delete(n.tabs, from, from+1), boundary, tab)
	n.RenderHeader()
}

func (n *NativeUI) insertAfterActive(tab *uiTab) {
	index := slices.IndexFunc(n.tabs, func(t *uiTab) bool { return t.ID == n.ActiveTabID })
	if index < 0 {
		index = len(n.tabs) - 1
	}
	n.tabs = slices.Insert(n.tabs, index+1, tab)
}

func (n *NativeUI) openNewTab() {
	if n.Settings.NewTabAction == "localTerminal" {
		n.openLocalTerminal("")
		return
	}
	n.createStartTab()
}

func (n *NativeUI) openStartTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeStart {
			n.activateTab(t.ID)
			return
		}
	}
	n.createStartTab()
}

func (n *NativeUI) createStartTab() {
	t := &uiTab{Tab: workspace.Tab{
		ID:    "tab-start-" + uuid.NewString()[:8],
		Type:  tabTypeStart,
		Title: n.T("startTab.defaultName"),
	}}
	n.insertAfterActive(t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsSection(section string) {
	for _, t := range n.tabs {
		if t.Type == tabTypeSettings {
			if t.settingsCtrl != nil && section != "" {
				t.settingsCtrl.Section = section
			}
			n.activateTab(t.ID)
			n.RenderActiveTab()
			return
		}
	}
	ctrl := settings.New(&n.Context)
	if section != "" {
		ctrl.Section = section
	}
	t := &uiTab{Tab: workspace.Tab{
		ID:    "tab-settings-" + uuid.NewString()[:8],
		Type:  tabTypeSettings,
		Title: n.T("settings.title"),
	}, settingsCtrl: ctrl,
	}
	n.insertAfterActive(t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openSettingsTab() {
	n.openSettingsSection("")
}

func (n *NativeUI) openToolsTab() {
	for _, t := range n.tabs {
		if t.Type == tabTypeTools {
			n.activateTab(t.ID)
			return
		}
	}
	t := &uiTab{Tab: workspace.Tab{
		ID:    "tab-tools-" + uuid.NewString()[:8],
		Type:  tabTypeTools,
		Title: n.T("tools.title"),
	}, toolsCtrl: tools.New(&n.Context),
	}
	n.insertAfterActive(t)
	n.activateTab(t.ID)
}

func (n *NativeUI) openLocalTerminal(shellPath string) {
	cfg := session.ConnectionConfig{
		ID:        "local-" + uuid.NewString()[:8],
		Name:      n.T("conn.localTerminal"),
		Type:      "local",
		ShellPath: shellPath,
	}
	if shellPath != "" {
		cfg.Name = composables.ShellName(shellPath)
	}
	n.OpenConnection(cfg)
}

func (n *NativeUI) OpenConnection(cfg session.ConnectionConfig) {
	if n.Desktop != nil && !n.credentialsReady() {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	if needsCompatibilityWindow(cfg.Type) || (cfg.Type == "ssh" && cfg.IdentityId == "" && (cfg.User == "" || (cfg.AuthType == "password" && cfg.Password == ""))) {
		n.openCompanion("fluid:connect", cfg)
		return
	}
	// Guard against double-click spawning two identical sessions in <500ms
	if cfg.ID != "" && !strings.HasPrefix(cfg.ID, "local-") {
		if n.lastOpenConnID == cfg.Type+":"+cfg.ID && time.Since(n.lastOpenConnAt) < 500*time.Millisecond {
			return
		}
		n.lastOpenConnID = cfg.Type + ":" + cfg.ID
		n.lastOpenConnAt = time.Now()
		go n.App.RecordRecentConnection(cfg.ID)
	}
	title := cfg.Name
	if title == "" {
		if cfg.Host != "" {
			title = cfg.Host
		} else {
			title = strings.ToUpper(cfg.Type)
		}
	}
	cCopy := cfg

	switch cfg.Type {
	case tabTypeRDP, tabTypeVNC, tabTypeSPICE, tabTypeX11Desktop:
		t := &uiTab{Tab: workspace.Tab{ID: "tab-desktop-" + uuid.NewString(), Type: cfg.Type, Title: title, Conn: &cCopy, Status: session.StatusConnecting}}
		t.desktopCtrl = desktop.New(n.page(t), assets, func(id string, add bool) {
			if add {
				n.sessionToTab[id] = t
			} else {
				delete(n.sessionToTab, id)
			}
		})
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		t.desktopCtrl.Start()
	case "scp", "sftp", "ftp", "smb", "webdav", "s3", "local-file":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-sftp-" + uuid.NewString()[:8],
			Type:   tabTypeSFTP,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.sftpCtrl = files.New(n.page(t))
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.sftpCtrl.Connect()

	case "database", "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-db-" + uuid.NewString()[:8],
			Type:   tabTypeDatabase,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.dbCtrl = database.New(n.page(t), "sql")
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.dbCtrl.Connect()

	case "redis", "valkey":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-redis-" + uuid.NewString()[:8],
			Type:   tabTypeRedis,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.dbCtrl = database.New(n.page(t), "redis")
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.dbCtrl.Connect()

	case "mongodb":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-mongo-" + uuid.NewString()[:8],
			Type:   tabTypeMongoDB,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.dbCtrl = database.New(n.page(t), "mongodb")
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.dbCtrl.Connect()

	case "elasticsearch", "opensearch":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-es-" + uuid.NewString()[:8],
			Type:   tabTypeElasticsearch,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.dbCtrl = database.New(n.page(t), "elasticsearch")
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.dbCtrl.Connect()

	case "docker", "podman", "container":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-cont-" + uuid.NewString()[:8],
			Type:   tabTypeContainer,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnected,
		}}
		t.contCtrl = containers.New(n.page(t))
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		t.contCtrl.Refresh()

	case "k8s", "kubernetes":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-k8s-" + uuid.NewString()[:8],
			Type:   tabTypeK8s,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.k8sCtrl = containers.NewK8s(n.page(t))
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		t.k8sCtrl.Connect()

	case "monitor":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-mon-" + uuid.NewString()[:8],
			Type:   tabTypeMonitor,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.monCtrl = monitor.New(n.page(t))
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		go t.monCtrl.Connect()

	case "web":
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-wv-" + uuid.NewString()[:8],
			Type:   cfg.Type,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.webviewCtrl = browser.New(n.page(t))
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		t.webviewCtrl.Connect()

	default:
		// SSH, Local, WSL, Telnet, Serial, Mosh, WinRM -> Native GPU FluidUI Terminal!
		t := &uiTab{Tab: workspace.Tab{
			ID:     "tab-term-" + uuid.NewString()[:8],
			Type:   tabTypeTerminal,
			Title:  title,
			Conn:   &cCopy,
			Status: session.StatusConnecting,
		}}
		t.termCtrl = newUITerminalTab(n, t)
		n.insertAfterActive(t)
		n.activateTab(t.ID)
		t.termCtrl.Connect()
	}
}

func (n *NativeUI) openWorkspaceTab(configs []session.ConnectionConfig) {
	if n.Desktop != nil && !n.credentialsReady() {
		n.openCompanion("", nil)
		return
	}
	t := &uiTab{Tab: workspace.Tab{
		ID:    "tab-ws-" + uuid.NewString()[:8],
		Type:  tabTypeWorkspace,
		Title: n.T("workspace.defaultName"),
	}}
	for _, cfg := range configs {
		cCopy := cfg
		sub := &uiTab{Tab: workspace.Tab{
			ID:    "pane-" + uuid.NewString()[:8],
			Type:  tabTypeTerminal,
			Title: cCopy.Name,
			Conn:  &cCopy,
		}}
		pane := newUITerminalTab(n, sub)
		t.wsPanes = append(t.wsPanes, pane)
	}
	n.insertAfterActive(t)
	n.activateTab(t.ID)
	for _, pane := range t.wsPanes {
		pane.Connect()
	}
}

func (n *NativeUI) RenderActiveTab() {
	tab := n.activeTab()
	if tab == nil {
		return
	}
	view := n.describeTerminal(tab)
	restored := n.switchTerminal(tab, view)
	if n.BottomActiveView == sidebar.PanelMonitor {
		n.renderBottomDock()
	}
	if root, ok := n.UI.Lookup("app-root"); ok && root.Bounds.W > 0 {
		n.fitSettingsDocks(tab.Type == tabTypeSettings, root.Bounds.W)
	}
	// Preserve preferred dock widths, letting settings retain a readable minimum.
	for _, id := range []string{"left-dock-host", "right-dock-host"} {
		if dock, ok := n.UI.Lookup(id); ok {
			dock.Flex.NoShrink = tab.Type != tabTypeSettings
		}
	}
	if center, ok := n.UI.Lookup("center-column"); ok {
		center.Flex.MinWidth = fluidui.Length{}
		if tab.Type == tabTypeSettings {
			center.Flex.MinWidth = fluidui.Px(760)
		}
	}
	if restored {
		return
	}
	var el fluidui.Element
	switch tab.Type {
	case tabTypeStart:
		el = n.home.Build(&tab.Tab)
	case tabTypeTerminal:
		if tab.termCtrl != nil {
			el = tab.termCtrl.Build()
			if len(tab.wsPanes) > 0 {
				panes := []fluidui.Element{el}
				for _, pane := range tab.wsPanes {
					panes = append(panes, pane.Build())
				}
				el = fluidui.NewResizable(fluidui.ResizableProps{Options: fluidui.ResizableOptions{WithHandle: true, Vertical: tab.vertical}}, panes...).ID("split-" + tab.ID).Grow(1).Fill()
			}
		}
	case tabTypeWorkspace:
		el = n.buildWorkspaceTab(tab)
	case tabTypeSFTP:
		if tab.sftpCtrl != nil {
			el = tab.sftpCtrl.Build()
		}
	case tabTypeDatabase, tabTypeRedis, tabTypeMongoDB, tabTypeElasticsearch:
		if tab.dbCtrl != nil {
			el = tab.dbCtrl.Build()
		}
	case tabTypeContainer:
		if tab.contCtrl != nil {
			el = tab.contCtrl.Build()
		}
	case tabTypeK8s:
		if tab.k8sCtrl != nil {
			el = tab.k8sCtrl.Build()
		}
	case tabTypeMonitor:
		if tab.monCtrl != nil {
			el = tab.monCtrl.Build()
		}
	case tabTypeSettings:
		if tab.settingsCtrl != nil {
			el = tab.settingsCtrl.Build()
		}
	case tabTypeTools:
		if tab.toolsCtrl != nil {
			el = tab.toolsCtrl.Build()
		}
	case tabTypeRDP, tabTypeVNC, tabTypeSPICE, tabTypeX11Desktop:
		if tab.desktopCtrl != nil {
			el = tab.desktopCtrl.Build()
		}
	case tabTypeWeb:
		if tab.webviewCtrl != nil {
			el = tab.webviewCtrl.Build()
		}
	default:
		el = fluidui.FlexColumn(
			fluidui.Text(fmt.Sprintf("Unsupported tab type: %s", tab.Type)).Muted(),
		).Padding(24).Grow(1)
	}
	if view != nil {
		n.mountTerminal(tab, view, el)
	} else {
		n.replaceChildren("tab-content-host", el)
	}
}

func (n *NativeUI) closeOtherTabs(keepID string) {
	var toClose []string
	for _, t := range n.tabs {
		if t.ID != keepID {
			toClose = append(toClose, t.ID)
		}
	}
	for _, id := range toClose {
		n.closeTab(id)
	}
}

func (n *NativeUI) duplicateTab(tabID string) {
	for _, t := range n.tabs {
		if t.ID == tabID && t.Conn != nil {
			n.OpenConnection(*t.Conn)
			return
		}
	}
}

func (n *NativeUI) buildWorkspaceTab(tab *uiTab) fluidui.Element {
	p := n.Palette
	if len(tab.wsPanes) == 0 {
		// 1:1 WorkspaceView.vue empty canvas: centered LayoutGrid + "将连接拖动到此处加入工作区"
		// Right-click allows adding any saved connection or a local terminal into this workspace.
		n.StoreMu.RLock()
		conns := append([]session.ConnectionConfig(nil), n.Connections...)
		n.StoreMu.RUnlock()

		var menuOpts []fluidui.SelectOption
		menuOpts = append(menuOpts, n.MenuItem("add-local", "conn.startLocalTerminal", lucide.SquareTerminal))
		if len(conns) > 0 {
			menuOpts = append(menuOpts, fluidui.SelectOption{Kind: fluidui.MenuSeparator})
			for _, c := range conns {
				if sidebar.IsNativeTerminal(c.Type) {
					menuOpts = append(menuOpts, fluidui.SelectOption{
						Value: "add-conn:" + c.ID,
						Label: c.Name,
						Icons: fluidui.IconSlots{Leading: lucide.SquareTerminal},
					})
				}
			}
		}

		empty := fluidui.FlexColumn(
			fluidui.NewIcon(lucide.LayoutGrid, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(36)).Height(fluidui.Px(36)).NoShrink(),
			fluidui.Text(n.T("workspace.dropHint")).FontSize(14).Color(p.TextMuted),
		).ID("ws-empty-" + tab.ID).Gap(12).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))

		return fluidui.NewContextMenu(fluidui.ContextMenuProps{
			Options: menuOpts,
			OnAction: func(act string) {
				if act == "add-local" {
					cfg := session.ConnectionConfig{ID: "local-ws-" + uuid.NewString()[:6], Name: n.T("conn.startLocalTerminal"), Type: "local"}
					n.addWorkspacePane(tab, cfg)
					return
				}
				if cid, ok := strings.CutPrefix(act, "add-conn:"); ok {
					for _, c := range conns {
						if c.ID == cid {
							n.addWorkspacePane(tab, c)
							return
						}
					}
				}
			},
		}, empty).ID("ws-root-" + tab.ID).Grow(1).Fill()
	}

	if len(tab.wsPanes) == 1 {
		return fluidui.FlexColumn(tab.wsPanes[0].Build()).ID("ws-root-" + tab.ID).Grow(1).Fill()
	}
	var panes []fluidui.Element
	for _, pane := range tab.wsPanes {
		panes = append(panes, pane.Build())
	}
	opts := fluidui.ResizableOptions{WithHandle: true, Vertical: tab.vertical}
	return fluidui.NewResizable(fluidui.ResizableProps{
		Options: opts,
	}, panes...).ID("ws-root-" + tab.ID).Grow(1).Fill()
}

func (n *NativeUI) addWorkspacePane(tab *uiTab, cfg session.ConnectionConfig) {
	cCopy := cfg
	sub := &uiTab{Tab: workspace.Tab{
		ID:    "pane-" + uuid.NewString()[:8],
		Type:  tabTypeTerminal,
		Title: cCopy.Name,
		Conn:  &cCopy,
	}}
	pane := newUITerminalTab(n, sub)
	tab.wsPanes = append(tab.wsPanes, pane)
	n.RenderActiveTab()
	pane.Connect()
}

func (n *NativeUI) addPane(target string, c session.ConnectionConfig) {
	for _, tab := range n.tabs {
		if tab.Type == tabTypeWorkspace && tab.ID == target {
			sub := &uiTab{Tab: workspace.Tab{ID: "pane-" + uuid.NewString(), Type: tabTypeTerminal, Title: c.Name, Conn: &c}}
			pane := newUITerminalTab(n, sub)
			tab.wsPanes = append(tab.wsPanes, pane)
			n.activateTab(tab.ID)
			pane.Connect()
			break
		}
	}
}

func (n *NativeUI) workspaces() []*workspace.Tab {
	var out []*workspace.Tab
	for _, t := range n.tabs {
		if t.Type == tabTypeWorkspace {
			out = append(out, &t.Tab)
		}
	}
	return out
}
