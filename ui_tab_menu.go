//go:build fluidui && !server && !android

package main

import (
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *NativeUI) menuItem(value, key string, icon lucide.Icon, children ...fluidui.SelectOption) fluidui.SelectOption {
	return fluidui.SelectOption{Value: value, Label: n.T(key), Icons: fluidui.IconSlots{Leading: icon}, Children: children, SubmenuWidth: 190}
}

func (n *NativeUI) tabMenu(t *uiTab) fluidui.ContextMenuProps {
	item := n.menuItem
	sep := fluidui.SelectOption{Kind: fluidui.MenuSeparator}
	var rows []fluidui.SelectOption
	tc := t.termCtrl
	ssh := t.Conn != nil && t.Conn.Type == "ssh"
	if tc != nil && t.Conn != nil {
		rows = append(rows, item("duplicate", "tab.duplicate", lucide.Copy))
		if ssh {
			ch := item("channel", "tab.duplicateChannel", lucide.SquarePlus)
			ch.Disabled = t.SessionID == "" || t.Status != session.StatusConnected
			rows = append(rows, ch)
		}
		b := "tab.broadcast"
		if t.broadcast {
			b = "tab.unbroadcast"
		}
		rows = append(rows, item("split", "tab.duplicateAndSplit", lucide.Columns2, item("right", "workspace.splitRight", lucide.PanelRight), item("down", "workspace.splitDown", lucide.PanelBottom)), item("reconnect", "tab.reconnect", lucide.RefreshCw), item("broadcast", b, lucide.Radio))
	} else if t.Type == tabTypeStart {
		rows = append(rows, item("new", "header.newConnection", lucide.Plus), item("folder", "conn.newGroupTitle", lucide.FolderPlus), item("local", "conn.startLocalTerminal", lucide.SquareTerminal), item("workspace", "workspace.newWorkspace", lucide.LayoutGrid))
	} else if t.Conn != nil {
		rows = append(rows, item("duplicate", "tab.duplicate", lucide.Copy))
		if t.desktopCtrl != nil {
			rows = append(rows, item("reconnect", "tab.reconnect", lucide.RefreshCw))
		}
	}
	var colors []fluidui.SelectOption
	for _, c := range uiAccentPresets {
		opt := item("color:"+c.ID, c.LabelKey, lucide.Circle)
		opt.Icons.Options.Color = nrgba(c.DarkHex)
		opt.Checked = t.tint == c.ID || (t.tint == "" && c.ID == "default")
		colors = append(colors, opt)
	}
	var labels []fluidui.SelectOption
	if t.Conn != nil && t.Conn.Host != "" {
		labels = append(labels, item("copy-host", "tab.copyHostAddress", lucide.Copy))
	}
	if t.Type != tabTypeStart && t.Type != tabTypeSettings {
		labels = append(labels, item("rename", "tab.rename", lucide.Pencil))
	}
	if t.Conn != nil {
		labels = append(labels, item("locate", "tab.locate", lucide.Search))
	}
	if t.Type != tabTypeStart && t.Type != tabTypeSettings {
		lockKey, lockIcon := "tab.lock", lucide.Lock
		if t.locked {
			lockKey, lockIcon = "tab.unlock", lucide.LockOpen
		}
		labels = append(labels, item("lock", lockKey, lockIcon))
	}
	if len(labels) > 0 {
		rows = append(rows, item("label", "tab.tabMenu", lucide.PanelTop, labels...))
	}
	rows = append(rows, item("colors", "conn.tabColor", lucide.Palette, colors...), sep)
	if tc != nil {
		logKey, recordKey := "session.startLog", "record.start"
		if tc.loggingEnabled {
			logKey = "session.stopLog"
		}
		if tc.cast != "" {
			recordKey = "record.stop"
		}
		lineNumOpt := item("toggle-linenum", "settings.showLineNumbers", lucide.List)
		lineNumOpt.Checked = n.settings.Terminal.ShowLineNumbers != nil && *n.settings.Terminal.ShowLineNumbers
		tsOpt := item("toggle-timestamps", "settings.showTimestamps", lucide.Clock)
		tsOpt.Checked = n.settings.Terminal.ShowTimestamps != nil && *n.settings.Terminal.ShowTimestamps
		rows = append(rows, item("search", "terminal.searchText", lucide.Search),
			item("display", "settings.displaySection", lucide.Eye,
				item("in", "shortcut.zoomFontIn", lucide.Plus),
				item("out", "shortcut.zoomFontOut", lucide.Minus),
				item("reset", "shortcut.reset", lucide.RefreshCw),
				sep,
				lineNumOpt,
				tsOpt,
			),
			item("clear", "terminal.clearScreen", lucide.Eraser, item("screen", "terminal.clearScreen", lucide.Eraser), item("buffer", "terminal.clearScrollback", lucide.Trash)),
			item("logs", "session.logRecordMenu", lucide.FileText, item("log", logKey, lucide.FileText), item("logdir", "session.openLogDir", lucide.FolderOpen), item("record", recordKey, lucide.Circle), item("casts", "record.openList", lucide.FolderOpen)), sep)
		if ssh {
			if t.Conn.FileTransferProto != "none" {
				proto := "sftp"
				labelKey := "sidebar.connectSftp"
				if t.Conn.FileTransferProto == "scp" {
					proto = "scp"
					labelKey = "sidebar.connectScp"
				}
				rows = append(rows, item("transfer", "terminal.transfer", lucide.ArrowLeftRight, item(proto, labelKey, lucide.FolderOpen)))
			}
			rows = append(rows, item("monitor", "sidebar.connectMonitor", lucide.Activity), sep)
		}
	} else if t.Type == tabTypeSFTP && t.Conn != nil {
		rows = append(rows, item("open-ssh", "tab.openTerminal", lucide.SquareTerminal), sep)
	}
	rows = append(rows, item("close", "common.close", lucide.X), item("others", "tab.closeOther", lucide.X), item("after", "tab.closeRight", lucide.PanelRight))
	return fluidui.ContextMenuProps{Options: rows, OnAction: func(action string) {
		if !t.closed {
			n.tabAction(t, action)
		}
	}}
}

func (n *NativeUI) tabAction(t *uiTab, a string) {
	tc := t.termCtrl
	switch a {
	case "new":
		n.showConnectionFormDialog(nil, "")
	case "folder":
		n.showGroupDialog(nil)
	case "local":
		n.openLocalTerminal("")
	case "workspace":
		n.openWorkspaceTab(nil)
	case "close", "others", "after":
		var ids []string
		connectedCount := 0
		found := false
		for _, x := range n.tabs {
			if (a == "close" && x == t) || (a == "others" && x != t) || (a == "after" && found) {
				if x.locked && a != "close" {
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
		promptClose := n.settings.CloseTabPrompt == nil || *n.settings.CloseTabPrompt
		if connectedCount == 0 || !promptClose {
			for _, id := range ids {
				n.closeTab(id)
			}
			return
		}
		n.confirmAction(n.T("common.close"), n.T("tab.closeConnectedBatchConfirm", "count", connectedCount), func() {
			for _, id := range ids {
				n.closeTab(id)
			}
		})
	case "copy-host":
		if t.Conn != nil && t.Conn.Host != "" && n.w3app != nil {
			n.w3app.Clipboard.SetText(t.Conn.Host)
			n.toast(n.T("common.copy"), t.Conn.Host, fluidui.Default)
		}
	case "lock":
		t.locked = !t.locked
		n.renderHeader()
	case "toggle-linenum":
		next := !(n.settings.Terminal.ShowLineNumbers != nil && *n.settings.Terminal.ShowLineNumbers)
		n.settings.Terminal.ShowLineNumbers = &next
		n.saveAndApplySettings()
	case "toggle-timestamps":
		next := !(n.settings.Terminal.ShowTimestamps != nil && *n.settings.Terminal.ShowTimestamps)
		n.settings.Terminal.ShowTimestamps = &next
		n.saveAndApplySettings()
	case "open-ssh":
		if t.Conn != nil {
			cfg := *t.Conn
			cfg.Type = "ssh"
			n.openConnection(cfg)
		}
	case "rename":
		prop := fluidui.NewProperty(t.Title)
		n.showModal("tab-rename", n.T("tab.rename"), "", 400, fluidui.Input().ID("tab-new-name").BindValue(prop), fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}), fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{OnClick: func() {
			if v := strings.TrimSpace(prop.Get()); v != "" {
				t.Title = v
				n.closeModal()
				n.renderHeader()
			}
		}})))
	case "locate":
		n.sidebarVisible = true
		n.sidebarActiveView = panelConnections
		n.sidebarSearch = t.Conn.Name
		n.sidebarTypeFilter = "all"
		n.selectedConnID = t.Conn.ID
		n.renderSidebar()
		n.renderHeader()
	case "duplicate", "channel", "right", "down":
		if tc == nil {
			n.duplicateTab(t.ID)
			return
		}
		cfg := *t.Conn
		sub := &uiTab{ID: "tab-term-" + uuid.NewString(), Title: t.Title, Type: tabTypeTerminal, Conn: &cfg, Status: session.StatusConnecting}
		sub.termCtrl = newUITerminalTab(n, sub)
		if a == "right" || a == "down" {
			t.vertical = a == "down"
			t.wsPanes = append(t.wsPanes, sub.termCtrl)
			n.activeTabID = t.ID
			n.renderHeader()
			n.renderActiveTab()
		} else {
			if a == "channel" && t.SessionID == "" {
				return
			}
			n.tabs = append(n.tabs, sub)
			n.activateTab(sub.ID)
		}
		if a == "channel" {
			sub.termCtrl.connectFrom(t.SessionID)
		} else {
			sub.termCtrl.connect()
		}
	case "reconnect":
		if t.desktopCtrl != nil {
			t.desktopCtrl.start()
		} else if tc != nil {
			tc.reconnect()
		}
	case "broadcast":
		t.broadcast = !t.broadcast
		n.renderHeader()
	case "search", "in", "out", "reset":
		switch a {
		case "search":
			tc.searchOpen = true
		case "in":
			tc.zoom++
		case "out":
			tc.zoom--
		case "reset":
			tc.zoom = 0
		}
		n.activeTabID = t.ID
		n.renderHeader()
		n.renderActiveTab()
		if a == "search" {
			_ = n.ui.Focus("term-search-input-" + t.ID)
		}
	case "screen":
		tc.writeOutput([]byte("\x1b[2J\x1b[H"))
	case "buffer":
		tc.clearBuffer()
	case "log":
		tc.toggleLogging()
	case "record":
		if tc.cast != "" {
			tc.stopCast()
			n.renderHeader()
			return
		}
		n.confirmAction(n.T("record.start"), n.T("record.sensitiveWarning"), func() {
			if t.closed || t.SessionID == "" {
				return
			}
			path, err := n.app.RecorderStart(t.SessionID, tc.cols, tc.rows, t.Title)
			if err != nil {
				n.toast(n.T("record.menu"), err.Error(), fluidui.Destructive)
				return
			}
			tc.cast = path
			n.renderHeader()
		})
	case "logdir":
		if err := n.app.OpenSessionLogDir(); err != nil {
			n.toast(n.T("session.logRecordMenu"), err.Error(), fluidui.Destructive)
		}
	case "casts":
		if err := n.app.RecorderOpenDir(); err != nil {
			n.toast(n.T("record.menu"), err.Error(), fluidui.Destructive)
		}
	case "sftp", "scp", "monitor":
		cfg := *t.Conn
		cfg.Type = a
		n.openConnection(cfg)
	default:
		if strings.HasPrefix(a, "color:") {
			tint := strings.TrimPrefix(a, "color:")
			if tint == "default" {
				tint = ""
			}
			t.tint = tint
			if t.Conn != nil {
				t.Conn.Color = tint
				n.persistConnectionColor(t.Conn.ID, tint)
			}
			n.renderHeader()
		}
	}
}

func (n *NativeUI) persistConnectionColor(connID, colorKey string) {
	if connID == "" {
		return
	}
	n.mu.Lock()
	for i := range n.connections {
		if n.connections[i].ID == connID {
			n.connections[i].Color = colorKey
			break
		}
	}
	n.mu.Unlock()
	go func() {
		n.storeWrite.Lock()
		defer n.storeWrite.Unlock()
		data, err := n.app.LoadConnections()
		if err != nil {
			return
		}
		for i := range data.Connections {
			if data.Connections[i].ID == connID {
				data.Connections[i].Color = colorKey
				_ = n.app.SaveConnections(data)
				return
			}
		}
	}()
}
func (tc *uiTerminalTab) stopCast() {
	if tc.cast != "" {
		if err := tc.nui.app.RecorderStop(tc.cast); err != nil {
			tc.nui.toast(tc.nui.T("record.menu"), err.Error(), fluidui.Destructive)
		}
		tc.cast = ""
	}
}
func (tc *uiTerminalTab) clearBuffer() {
	if tc.term != nil {
		_ = tc.term.Clear()
	}
	tc.mu.Lock()
	tc.outputRevision++
	tc.replayBuf = terminalReplay{}
	tc.resetGutter()
	tc.plainHistory = nil
	tc.mu.Unlock()
}
