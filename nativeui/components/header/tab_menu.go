//go:build fluidui && !server && !android

package header

import (
	"slices"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
	"github.com/ys-ll/uniterm/nativeui/composables"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func TabMenu(n *workspace.Context, t *workspace.Tab, tc *terminal.Tab, desktop, locked bool, run func(string)) fluidui.ContextMenuProps {
	item := n.MenuItem
	sep := fluidui.SelectOption{Kind: fluidui.MenuSeparator}
	var rows []fluidui.SelectOption

	withShortcut := func(opt fluidui.SelectOption, action string) fluidui.SelectOption {
		if b := n.Shortcut(action); b.Key != "" {
			opt.Shortcut = composables.ShortcutLabel(b)
		}
		return opt
	}
	protocol := ""
	if t.Conn != nil {
		protocol = t.Conn.Type
	}
	ssh := tc != nil && protocol == "ssh"
	if t.Conn != nil && slices.Contains([]string{"terminal", "sftp", "database", "mongodb", "redis", "elasticsearch", "k8s", "web"}, t.Type) {
		rows = append(rows, withShortcut(item("duplicate", "tab.duplicate", lucide.Copy), "duplicateSession"))
	}
	if ssh && t.SessionID != "" && t.Status == session.StatusConnected {
		rows = append(rows, item("channel", "tab.duplicateChannel", lucide.SquarePlus))
	}
	if tc != nil && slices.Contains([]string{"ssh", "telnet", "winrm", "mosh", "serial", "tcp", "local", "wsl"}, protocol) {
		rows = append(rows, item("split", "tab.duplicateAndSplit", lucide.Columns2,
			item("right", "workspace.splitRight", lucide.PanelRight), item("down", "workspace.splitDown", lucide.PanelBottom)))
	}
	ttyReconnect := tc != nil && slices.Contains([]string{"ssh", "telnet", "winrm", "serial", "mosh", "local", "tcp", "container-exec"}, protocol)
	pageReconnect := t.Conn != nil && slices.Contains([]string{"database", "redis", "mongodb", "elasticsearch", "sftp", "monitor", "k8s", "container"}, t.Type)
	if desktop || ttyReconnect || pageReconnect {
		reconnect := item("reconnect", "tab.reconnect", lucide.RefreshCw)
		reconnect.Disabled = t.Status == session.StatusConnecting
		rows = append(rows, reconnect)
	}
	if tc != nil && (ssh || protocol == "local" || protocol == "wsl") || t.Type == "workspace" {
		key := "tab.broadcast"
		if t.Broadcast {
			key = "tab.unbroadcast"
		}
		rows = append(rows, item("broadcast", key, lucide.Radio))
	}
	var labels []fluidui.SelectOption
	if t.Conn != nil && t.Conn.Host != "" {
		labels = append(labels, item("copy-host", "tab.copyHostAddress", lucide.Copy))
	}
	if t.Type != "start" && t.Type != "settings" && t.Type != "netscan" && t.Type != "note" {
		labels = append(labels, item("rename", "tab.rename", lucide.Pencil))
	}
	if t.Conn != nil && t.Conn.ID != "" {
		labels = append(labels, item("locate", "tab.locate", lucide.LocateFixed))
	}
	if t.Type != "start" && t.Type != "settings" && t.Type != "netscan" {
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
	if tc != nil {
		if len(rows) > 0 {
			rows = append(rows, sep)
		}
		logKey, recordKey := "session.startLog", "record.start"
		if tc.LoggingEnabled {
			logKey = "session.stopLog"
		}
		if tc.Cast != "" {
			recordKey = "record.stop"
		}
		numberKey, timeKey := "settings.showLineNumbers", "settings.showTimestamps"
		if v := n.Settings.Terminal.ShowLineNumbers; v != nil && *v {
			numberKey = "settings.hideLineNumbers"
		}
		if v := n.Settings.Terminal.ShowTimestamps; v != nil && *v {
			timeKey = "settings.hideTimestamps"
		}
		var logs []fluidui.SelectOption
		if slices.Contains([]string{"ssh", "telnet", "winrm", "serial", "mosh", "local"}, protocol) {
			logs = append(logs, item("log", logKey, lucide.FileText), item("logdir", "session.openLogDir", lucide.FolderOpen), sep)
		}
		record := item("record", recordKey, lucide.Circle)
		record.Disabled = tc.Cast == "" && (t.SessionID == "" || t.Status != session.StatusConnected)
		logs = append(logs, record, item("casts", "record.openList", lucide.FolderOpen))
		rows = append(rows, withShortcut(item("search", "terminal.searchText", lucide.Search), "terminalSearch"),
			item("display", "terminal.display", lucide.Eye,
				item("toggle-linenum", numberKey, lucide.ListOrdered),
				item("toggle-timestamps", timeKey, lucide.Clock)),
			item("clear", "terminal.clearScreen", lucide.Eraser, item("screen", "terminal.resetOutput", lucide.RotateCcw), item("buffer", "terminal.clearScrollback", lucide.Trash)),
			item("logs", "session.logRecordMenu", lucide.FileText, logs...))
		if ssh {
			rows = append(rows, sep)
			if t.Conn.FileTransferProto != "none" {
				proto := "sftp"
				labelKey := "sidebar.connectSftp"
				if t.Conn.FileTransferProto == "scp" {
					proto = "scp"
					labelKey = "sidebar.connectScp"
				}
				rows = append(rows, item("transfer", "terminal.transfer", lucide.ArrowLeftRight, item(proto, labelKey, lucide.FolderOpen)))
			}
			rows = append(rows, item("monitor", "sidebar.connectMonitor", lucide.Activity))
		}
	} else if t.Type == "sftp" && (protocol == "sftp" || protocol == "scp" || protocol == "ssh") {
		rows = append(rows, sep, item("open-ssh", "tab.openTerminal", lucide.SquareTerminal))
	} else if desktop && (t.Type == "rdp" || t.Type == "vnc" || t.Type == "spice") {
		rows = append(rows, sep, item("fullscreen", "remoteDesktop.fullscreen", lucide.Maximize))
	}
	if len(rows) > 0 {
		rows = append(rows, sep)
	}
	closeTab := withShortcut(item("close", "common.close", lucide.X), "closePanel")
	closeTab.Disabled = locked
	rows = append(rows, closeTab, item("others", "tab.closeOther", lucide.ListX), item("after", "tab.closeRight", lucide.PanelRightClose))
	return fluidui.ContextMenuProps{Options: rows, OnAction: func(action string) {
		if !t.Closed {
			run(action)
		}
	}}
}
