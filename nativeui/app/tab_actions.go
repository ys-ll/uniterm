//go:build fluidui && !server && !android

package app

import (
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/header"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func (n *NativeUI) MenuItem(value, key string, icon lucide.Icon, children ...fluidui.SelectOption) fluidui.SelectOption {
	return fluidui.SelectOption{Value: value, Label: n.T(key), Icons: fluidui.IconSlots{Leading: icon}, Children: children, SubmenuWidth: 190}
}

func (n *NativeUI) tabMenu(t *uiTab) fluidui.ContextMenuProps {
	return header.TabMenu(&n.Context, &t.Tab, t.termCtrl, t.desktopCtrl != nil, t.locked, func(a string) { n.tabAction(t, a) })
}

func (n *NativeUI) tabAction(t *uiTab, a string) {
	if t == nil || t.Closed {
		return
	}
	tc := t.termCtrl
	switch a {
	case "close", "others", "after":
		var ids []string
		connectedCount := 0
		found := false
		for _, x := range n.tabs {
			if (a == "close" && x == t) || (a == "others" && x != t) || (a == "after" && found) {
				if x.locked {
					continue
				}
				ids = append(ids, x.ID)
				if x.SessionID != "" && x.Status == session.StatusConnected {
					connectedCount++
				}
			}
			if x == t {
				found = true
			}
		}
		if len(ids) == 0 {
			return
		}
		promptClose := n.Settings.CloseTabPrompt == nil || *n.Settings.CloseTabPrompt
		if connectedCount == 0 || !promptClose {
			for _, id := range ids {
				n.closeTab(id)
			}
			return
		}
		n.ConfirmAction(n.T("common.close"), n.T("tab.closeConnectedBatchConfirm", "count", connectedCount), func() {
			for _, id := range ids {
				n.closeTab(id)
			}
		})
	case "copy-host":
		if t.Conn != nil && t.Conn.Host != "" && n.Desktop != nil {
			n.Desktop.Clipboard.SetText(t.Conn.Host)
			n.Toast(n.T("common.copy"), t.Conn.Host, fluidui.Default)
		}
	case "lock":
		t.locked = !t.locked
		n.RenderHeader()
	case "toggle-linenum":
		next := !(n.Settings.Terminal.ShowLineNumbers != nil && *n.Settings.Terminal.ShowLineNumbers)
		n.Settings.Terminal.ShowLineNumbers = &next
		n.SaveAndApplySettings()
	case "toggle-timestamps":
		next := !(n.Settings.Terminal.ShowTimestamps != nil && *n.Settings.Terminal.ShowTimestamps)
		n.Settings.Terminal.ShowTimestamps = &next
		n.SaveAndApplySettings()
	case "open-ssh":
		if t.Conn != nil {
			cfg := *t.Conn
			cfg.Type = "ssh"
			n.OpenConnection(cfg)
		}
	case "rename":
		n.tabStrip.Rename(&n.Context, &t.Tab)
	case "locate":
		n.SidebarVisible = true
		n.SidebarActiveView = sidebar.PanelConnections
		n.panels.SidebarSearch = t.Conn.Name
		n.panels.SidebarTypeFilter = "all"
		n.panels.SelectedConnID = t.Conn.ID
		n.RenderSidebar()
		n.RenderHeader()
	case "duplicate", "channel", "right", "down":
		if tc == nil {
			n.duplicateTab(t.ID)
			return
		}
		cfg := *t.Conn
		sub := &uiTab{Tab: workspace.Tab{ID: "tab-term-" + uuid.NewString(), Title: t.Title, Type: tabTypeTerminal, Conn: &cfg, Status: session.StatusConnecting}}
		sub.termCtrl = newUITerminalTab(n, sub)
		if a == "right" || a == "down" {
			t.vertical = a == "down"
			t.wsPanes = append(t.wsPanes, sub.termCtrl)
			n.ActiveTabID = t.ID
			n.RenderHeader()
			n.RenderActiveTab()
		} else {
			if a == "channel" && t.SessionID == "" {
				return
			}
			n.insertAfterActive(sub)
			n.activateTab(sub.ID)
		}
		if a == "channel" {
			sub.termCtrl.ConnectFrom(t.SessionID)
		} else {
			sub.termCtrl.Connect()
		}
	case "reconnect":
		n.reconnectTab(t)
	case "fullscreen":
		if t.desktopCtrl != nil && n.App.Window() != nil {
			n.activateTab(t.ID)
			n.App.Window().Fullscreen()
		}
	case "broadcast":
		t.Broadcast = !t.Broadcast
		n.RenderHeader()
	case "search", "in", "out", "reset":
		switch a {
		case "search":
			tc.SearchOpen = true
		case "in":
			tc.Zoom++
		case "out":
			tc.Zoom--
		case "reset":
			tc.Zoom = 0
		}
		n.ActiveTabID = t.ID
		n.RenderHeader()
		n.RenderActiveTab()
		if a == "search" {
			_ = n.UI.Focus("term-search-input-" + t.ID)
		}
	case "screen":
		tc.WriteOutput([]byte("\x1b[2J\x1b[H"))
	case "buffer":
		tc.ClearBuffer()
	case "log":
		tc.ToggleLogging()
	case "record":
		if tc.Cast != "" {
			tc.StopCast()
			n.RenderHeader()
			return
		}
		n.ConfirmAction(n.T("record.start"), n.T("record.sensitiveWarning"), func() {
			if t.Closed || t.SessionID == "" {
				return
			}
			path, err := n.App.RecorderStart(t.SessionID, tc.Cols, tc.Rows, t.Title)
			if err != nil {
				n.Toast(n.T("record.menu"), err.Error(), fluidui.Destructive)
				return
			}
			tc.Cast = path
			n.RenderHeader()
		})
	case "logdir":
		if err := n.App.OpenSessionLogDir(); err != nil {
			n.Toast(n.T("session.logRecordMenu"), err.Error(), fluidui.Destructive)
		}
	case "casts":
		if err := n.App.RecorderOpenDir(); err != nil {
			n.Toast(n.T("record.menu"), err.Error(), fluidui.Destructive)
		}
	case "sftp", "scp", "monitor":
		cfg := *t.Conn
		cfg.Type = a
		n.OpenConnection(cfg)
	default:
		if strings.HasPrefix(a, "color:") {
			tint := strings.TrimPrefix(a, "color:")
			if tint == "default" {
				tint = ""
			}
			if t.Conn != nil {
				t.Conn.Color = tint
				n.persistConnectionColor(t.Conn.ID, tint)
			}
			n.RenderHeader()
		}
	}
}

func (n *NativeUI) persistConnectionColor(connID, colorKey string) {
	if connID == "" {
		return
	}
	n.StoreMu.Lock()
	for i := range n.Connections {
		if n.Connections[i].ID == connID {
			n.Connections[i].Color = colorKey
			break
		}
	}
	n.StoreMu.Unlock()
	go func() {
		n.StoreWrite.Lock()
		defer n.StoreWrite.Unlock()
		data, err := n.App.LoadConnections()
		if err != nil {
			return
		}
		for i := range data.Connections {
			if data.Connections[i].ID == connID {
				data.Connections[i].Color = colorKey
				_ = n.App.SaveConnections(data)
				return
			}
		}
	}()
}

// A reconnect keeps the tab and its controller, including unsaved SQL text.
// Detach the old session before accepting status events from the replacement.
func (n *NativeUI) reconnectTab(t *uiTab) {
	if t.Conn == nil || t.Closed || t.Status == session.StatusConnecting {
		return
	}
	switch {
	case t.desktopCtrl != nil:
		t.desktopCtrl.Start()
		return
	case t.termCtrl != nil:
		t.termCtrl.Reconnect()
		return
	case t.contCtrl != nil:
		t.contCtrl.Refresh()
		return
	}
	if t.dbCtrl == nil && t.monCtrl == nil && t.sftpCtrl == nil && t.k8sCtrl == nil {
		return
	}
	if sid := t.SessionID; sid != "" {
		delete(n.sessionToTab, sid)
		t.SessionID = ""
		go n.App.CloseSession(sid)
	}
	t.Generation++
	t.Status, t.StatusErr = session.StatusConnecting, ""
	switch {
	case t.dbCtrl != nil:
		t.dbCtrl.Reconnect()
	case t.monCtrl != nil:
		t.monCtrl.Reconnect()
	case t.sftpCtrl != nil:
		t.sftpCtrl.Reconnect()
	case t.k8sCtrl != nil:
		t.k8sCtrl.Reconnect()
	}
	n.RenderHeader()
	if n.ActiveTabID == t.ID {
		n.RenderActiveTab()
	}
}
