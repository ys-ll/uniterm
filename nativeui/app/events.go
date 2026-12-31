//go:build fluidui && !server && !android

package app

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func (n *NativeUI) onAppEvent(name string, data []any) {
	switch name {
	case "session:status":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["id"].(string)
		status, _ := m["status"].(session.SessionStatus)
		errMsg, _ := m["errorMessage"].(string)
		proxyAddr, _ := m["proxyAddr"].(string)
		remoteDistro, _ := m["remoteDistro"].(string)
		n.Post(func() {
			if st, ok := n.companionBySess[sid]; ok {
				if status == session.StatusConnected {
					st.ListDir("")
				} else if status == session.StatusError {
					st.Loading = false
					st.ErrMsg = errMsg
					st.RefreshUI()
				}
				return
			}
			if tab, ok := n.sessionToTab[sid]; ok {
				if tab.desktopCtrl != nil {
					// The proxy listener is not a successful client handshake.
					// X11DesktopConnect returns a detailed error after its empty status event.
					if tab.Type == tabTypeX11Desktop && status == session.StatusError && errMsg == "" {
						return
					}
					if tab.Type == tabTypeX11Desktop || status == session.StatusDisconnected || status == session.StatusError {
						tab.desktopCtrl.State(status, errMsg)
					}
					return
				}
				wasConnected := tab.Status == session.StatusConnected
				if status != "" {
					tab.Status = status
					if n.BottomActiveView == sidebar.PanelMonitor && tab.Conn != nil && tab.Conn.Type == "ssh" {
						n.renderBottomDock()
					}
				}
				if errMsg != "" {
					tab.StatusErr = errMsg
				}
				if proxyAddr != "" {
					tab.ProxyAddr = proxyAddr
				}
				if remoteDistro != "" && tab.RemoteDistro != remoteDistro {
					tab.RemoteDistro = remoteDistro
					if tab.Conn != nil && tab.Conn.DetectedOS != remoteDistro {
						tab.Conn.DetectedOS = remoteDistro
						n.updateConnectionDetectedOS(tab.Conn.ID, remoteDistro)
					}
					n.RenderSidebar()
					if active := n.activeTab(); active != nil && active.Type == tabTypeStart {
						n.RenderActiveTab()
					}
				}
				n.RenderHeader()
				if tab.termCtrl != nil {
					tab.termCtrl.UpdateStatus(status, errMsg)
					if tab.linkWhenReady && status == session.StatusConnected {
						n.aiCtrl.Linked[sid] = true
						tab.linkWhenReady = false
					}
					if status == session.StatusDisconnected || status == session.StatusError {
						tab.Broadcast = false
						tab.linkWhenReady = false
						delete(n.aiCtrl.Linked, sid)
					}
					if n.RightPanelVisible {
						n.RenderRightDock()
					}
				}
				if status == session.StatusConnected && !wasConnected {
					if tab.dbCtrl != nil {
						tab.dbCtrl.LoadObjects()
					}
					if tab.monCtrl != nil {
						tab.monCtrl.Refresh()
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.ListLocal("")
						tab.sftpCtrl.ListDir("")
					}
					// MobaXterm-style: automatically switch left sidebar to SSH companion SFTP files when SSH connects!
					if tab.termCtrl != nil && tab.Conn != nil && tab.Conn.Type == "ssh" && tab.Conn.FileTransferProto != "none" {
						if n.ActiveTabID == tab.ID && n.SidebarVisible {
							n.SidebarActiveView = sidebar.PanelFiles
							n.RenderSidebar()
						}
					}
				} else if status == session.StatusError {
					if tab.dbCtrl != nil {
						tab.dbCtrl.ErrMsg = errMsg
						tab.dbCtrl.StatusMsg = n.T("sftp.error")
						if n.ActiveTabID == tab.ID {
							n.RenderActiveTab()
						}
					}
					if tab.monCtrl != nil {
						tab.monCtrl.ErrMsg = errMsg
						if n.ActiveTabID == tab.ID {
							n.RenderActiveTab()
						}
					}
					if tab.sftpCtrl != nil {
						tab.sftpCtrl.Loading = false
						tab.sftpCtrl.ErrMsg = errMsg
						if n.ActiveTabID == tab.ID {
							n.RenderActiveTab()
						}
					}
				}
			}
		})

	case "terminal:cwd":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]any)
		if !ok {
			return
		}
		sid, _ := m["sessionId"].(string)
		cwd, _ := m["cwd"].(string)
		n.Post(func() {
			if tab, ok := n.sessionToTab[sid]; ok {
				tab.CWD = cwd
				if tab.termCtrl != nil {
					tab.termCtrl.UpdateCWD(cwd)
				}
				if tab.companionSFTP != nil && cwd != "" && cwd != tab.companionSFTP.CWD &&
					n.Settings.Terminal.FollowTerminalPath != nil && *n.Settings.Terminal.FollowTerminalPath {
					tab.companionSFTP.ListDir(cwd)
				}
			}
		})

	case "webproxy:page":
		if len(data) == 0 {
			return
		}
		m, ok := data[0].(map[string]string)
		if !ok {
			return
		}
		pid := m["id"]
		title := m["title"]
		pageURL := m["url"]
		n.Post(func() {
			for _, tab := range n.tabs {
				if tab.WebProxyID == pid {
					if title != "" {
						tab.Title = title
					}
					if pageURL != "" {
						tab.WebURL = pageURL
					}
					n.RenderHeader()
					if tab.webviewCtrl != nil {
						tab.webviewCtrl.UpdateAddress(pageURL)
					}
					break
				}
			}
		})

	case "app:open-settings":
		n.Post(n.openSettingsTab)

	case "app:open-about":
		n.Post(n.showAboutDialog)

	case "store:connections:changed", "store:connections:delta":
		n.Post(func() {
			if !n.credentialsReady() {
				return
			}
			n.reloadStoreData()
			n.RenderSidebar()
			if t := n.activeTab(); t != nil && t.Type == tabTypeStart {
				n.RenderActiveTab()
			}
		})
	case "ai:token":
		n.aiCtrl.HandleToken(data)
	}
}

func (n *NativeUI) updateConnectionDetectedOS(connID, distro string) {
	if connID == "" || distro == "" {
		return
	}
	n.StoreMu.Lock()
	for i := range n.Connections {
		if n.Connections[i].ID == connID {
			n.Connections[i].DetectedOS = distro
			break
		}
	}
	n.StoreMu.Unlock()
	// Detection is informational. Never rewrite the credential store or
	// trigger sync merely because a terminal reported its OS.
}

// Register on the UI thread before reconciling the current backend state.
// Fast file/monitor connections can finish before the create call returns.
func (n *NativeUI) attachSession(tab *uiTab, info *session.SessionInfo) bool {
	if tab.Closed {
		go n.App.CloseSession(info.ID)
		return false
	}
	tab.SessionID = info.ID
	n.sessionToTab[info.ID] = tab
	state := info.Status
	if n.App.Sessions() != nil {
		if live, ok := n.App.Sessions().Get(info.ID); ok {
			state = live.Status()
		}
	}
	if state == session.StatusConnected || state == session.StatusError {
		msg := ""
		if state == session.StatusError {
			msg = "Connection failed"
		}
		n.onAppEvent("session:status", []any{map[string]any{"id": info.ID, "status": state, "errorMessage": msg}})
	}
	return true
}

// Queue one UI callback per burst instead of one callback per PTY read.
type terminalBatch struct {
	mu   sync.Mutex
	data []byte
}

func (b *terminalBatch) enqueue(n *NativeUI, id, chunk string) {
	if chunk == "" {
		return
	}
	b.mu.Lock()
	pending := len(b.data) > 0
	b.data = append(b.data, chunk...)
	b.mu.Unlock()
	if pending {
		return
	}
	n.Post(func() {
		b.mu.Lock()
		data := b.data
		b.data = nil
		b.mu.Unlock()
		if tc := n.terminalBySess[id]; tc != nil && !tc.Tab.Closed {
			tc.WriteOutput(data)
		}
	})
}

func newUITerminalTab(n *NativeUI, tab *uiTab) *terminal.Tab {
	return terminal.New(&n.Context, &tab.Tab, terminal.Events{
		OnConnect: func(id string, tc *terminal.Tab) {
			n.sessionToTab[id] = tab
			n.terminalBySess[id] = tc
			n.terminalIDs.Store(id, &terminalBatch{})
		},
		OnDisconnect: func(old string) {
			delete(n.aiCtrl.Linked, old)
			tab.Status = session.StatusConnecting
			if n.RightPanelVisible {
				n.RenderRightDock()
			}
			n.App.UnregisterSession(old)
			delete(n.sessionToTab, old)
			delete(n.terminalBySess, old)
			n.terminalIDs.Delete(old)

		},
		RefreshMonitor: func() {
			if n.BottomActiveView == sidebar.PanelMonitor {
				n.renderBottomDock()
			}
		},
		OpenStartTab: n.openStartTab, Focus: n.focusPane, Broadcast: n.broadcast,
	})
}

func (n *NativeUI) focusPane(tc *terminal.Tab) {
	if n.lastPane != tc {
		n.lastPane = tc
		n.Post(func() {
			if n.lastPane == tc && n.BottomActiveView == sidebar.PanelMonitor {
				n.renderBottomDock()
			}
		})
	}
}

func (n *NativeUI) broadcast(tc *terminal.Tab, data string) {
	for _, target := range n.tabs {
		if !target.Broadcast {
			continue
		}
		if target.termCtrl != nil && target.termCtrl != tc && target.Status == session.StatusConnected {
			target.termCtrl.SendCommand(data)
		}
		if target.Type == tabTypeWorkspace {
			for _, pane := range target.wsPanes {
				if pane != tc && !pane.Tab.Closed && pane.Tab.Status == session.StatusConnected {
					pane.SendCommand(data)
				}
			}
		}
	}
}

func (n *NativeUI) SendToActiveTerminal(cmd string) {
	t := n.activeTab()
	if t != nil && t.termCtrl != nil {
		t.termCtrl.SendCommand(cmd)
		return
	}
	n.Toast(n.T("header.connections"), "No active terminal tab", fluidui.Default)
}

// Session IDs, never tab positions, bind a suggestion to the original terminal.
func (n *NativeUI) linkedTerminals() []*workspace.Tab {
	var out []*workspace.Tab
	add := func(t *uiTab) {
		if !t.Closed && t.termCtrl != nil && t.Conn != nil && t.Status == session.StatusConnected && t.SessionID != "" && t.termCtrl.SessionID == t.SessionID {
			out = append(out, &t.Tab)
		}
	}
	for _, t := range n.tabs {
		add(t)
		for _, pane := range t.wsPanes {
			if !pane.Tab.Closed && pane.Tab.Conn != nil && pane.Tab.Status == session.StatusConnected && pane.SessionID != "" && pane.SessionID == pane.Tab.SessionID {
				out = append(out, pane.Tab)
			}
		}
	}
	return out
}

func (n *NativeUI) monitorTarget() *workspace.Tab {
	t := n.activeTab()
	if t == nil {
		return nil
	}
	for _, pane := range t.wsPanes {
		if pane == n.lastPane {
			return pane.Tab
		}
	}
	if t.termCtrl == nil && len(t.wsPanes) > 0 {
		return t.wsPanes[0].Tab
	}
	return &t.Tab
}
