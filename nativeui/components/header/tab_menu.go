//go:build fluidui && !server && !android

package header

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func TabMenu(n *workspace.Context, t *workspace.Tab, tc *terminal.Tab, desktop, locked bool, run func(string)) fluidui.ContextMenuProps {
	item := n.MenuItem
	sep := fluidui.SelectOption{Kind: fluidui.MenuSeparator}
	var rows []fluidui.SelectOption

	ssh := t.Conn != nil && t.Conn.Type == "ssh"
	if tc != nil && t.Conn != nil {
		rows = append(rows, item("duplicate", "tab.duplicate", lucide.Copy))
		if ssh {
			ch := item("channel", "tab.duplicateChannel", lucide.SquarePlus)
			ch.Disabled = t.SessionID == "" || t.Status != session.StatusConnected
			rows = append(rows, ch)
		}
		b := "tab.broadcast"
		if t.Broadcast {
			b = "tab.unbroadcast"
		}
		rows = append(rows, item("split", "tab.duplicateAndSplit", lucide.Columns2, item("right", "workspace.splitRight", lucide.PanelRight), item("down", "workspace.splitDown", lucide.PanelBottom)), item("reconnect", "tab.reconnect", lucide.RefreshCw), item("broadcast", b, lucide.Radio))
	} else if t.Type == "start" {
		rows = append(rows, item("new", "header.newConnection", lucide.Plus), item("folder", "conn.newGroupTitle", lucide.FolderPlus), item("local", "conn.startLocalTerminal", lucide.SquareTerminal), item("workspace", "workspace.newWorkspace", lucide.LayoutGrid))
	} else if t.Conn != nil {
		rows = append(rows, item("duplicate", "tab.duplicate", lucide.Copy))
		if desktop {
			rows = append(rows, item("reconnect", "tab.reconnect", lucide.RefreshCw))
		}
	}
	var labels []fluidui.SelectOption
	if t.Conn != nil && t.Conn.Host != "" {
		labels = append(labels, item("copy-host", "tab.copyHostAddress", lucide.Copy))
	}
	if t.Type != "start" && t.Type != "settings" {
		labels = append(labels, item("rename", "tab.rename", lucide.Pencil))
	}
	if t.Conn != nil {
		labels = append(labels, item("locate", "tab.locate", lucide.Search))
	}
	if t.Type != "start" && t.Type != "settings" {
		lockKey, lockIcon := "tab.lock", lucide.Lock
		if locked {
			lockKey, lockIcon = "tab.unlock", lucide.LockOpen
		}
		labels = append(labels, item("lock", lockKey, lockIcon))
	}
	if len(labels) > 0 {
		rows = append(rows, item("label", "tab.tabMenu", lucide.PanelTop, labels...))
	}
	if t.Conn != nil {
		none := item("color:default", "conn.colorNone", lucide.Circle)
		none.Checked = t.Conn.Color == ""
		colors := []fluidui.SelectOption{none}
		for _, c := range uitheme.TabColors {
			opt := item("color:"+c.ID, c.LabelKey, lucide.Circle)
			opt.Icons.Options.Color = uitheme.NRGBA(c.Hex)
			opt.Checked = t.Conn.Color == c.ID
			colors = append(colors, opt)
		}
		rows = append(rows, item("colors", "conn.tabColor", lucide.Palette, colors...))
	}
	if len(rows) > 0 {
		rows = append(rows, sep)
	}
	if tc != nil {
		logKey, recordKey := "session.startLog", "record.start"
		if tc.LoggingEnabled {
			logKey = "session.stopLog"
		}
		if tc.Cast != "" {
			recordKey = "record.stop"
		}
		lineNumOpt := item("toggle-linenum", "settings.showLineNumbers", lucide.List)
		lineNumOpt.Checked = n.Settings.Terminal.ShowLineNumbers != nil && *n.Settings.Terminal.ShowLineNumbers
		tsOpt := item("toggle-timestamps", "settings.showTimestamps", lucide.Clock)
		tsOpt.Checked = n.Settings.Terminal.ShowTimestamps != nil && *n.Settings.Terminal.ShowTimestamps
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
	} else if t.Type == "sftp" && t.Conn != nil {
		rows = append(rows, item("open-ssh", "tab.openTerminal", lucide.SquareTerminal), sep)
	}
	closeTab := item("close", "common.close", lucide.X)
	closeTab.Disabled = locked
	rows = append(rows, closeTab, item("others", "tab.closeOther", lucide.X), item("after", "tab.closeRight", lucide.PanelRight))
	return fluidui.ContextMenuProps{Options: rows, OnAction: func(action string) {
		if !t.Closed {
			run(action)
		}
	}}
}
