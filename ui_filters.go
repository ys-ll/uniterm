//go:build fluidui && !server && !android

package main

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func connectionFilterKey(c session.ConnectionConfig) string {
	if c.Type == "database" && c.DBType != "" {
		return "database:" + c.DBType
	}
	if c.Type == "container" {
		if c.ContainerRuntime == "" {
			return "container:docker"
		}
		return "container:" + c.ContainerRuntime
	}
	return c.Type
}

func connectionFilterCategory(c session.ConnectionConfig) string {
	switch strings.ToLower(c.Type) {
	case "ssh", "local", "telnet", "serial", "wsl", "mosh", "winrm", "tcp", "web":
		return "terminals"
	case "sftp", "scp", "ftp", "smb", "s3", "webdav", "local-file", "wsl-file":
		return "filetransfers"
	case "rdp", "vnc", "spice", "x11-desktop":
		return "desktops"
	case "database":
		sub := strings.ToLower(c.DBType)
		if sub == "redis" || sub == "valkey" || sub == "mongodb" || sub == "elasticsearch" || sub == "opensearch" {
			return "nosqls"
		}
		return "sqls"
	case "redis", "valkey", "mongodb", "elasticsearch", "opensearch":
		return "nosqls"
	case "container", "docker", "podman", "k8s", "kubernetes":
		return "containers"
	default:
		return "others"
	}
}

func (n *NativeUI) typeFilter(compact bool) fluidui.Element {
	selected, id := n.startTypeFilter, "start-type-filter"
	if compact {
		selected, id = n.sidebarTypeFilter, "sb-type-filter"
	}
	if selected == "" {
		selected = "all"
	}
	item := n.menuItem
	opts := []fluidui.SelectOption{item("all", "sidebar.filterAll", lucide.List),
		item("terminals", "conn.categoryTerminal", lucide.SquareTerminal),
		item("filetransfers", "conn.categoryFileTransfer", lucide.FolderUp),
		item("desktops", "conn.categoryRemote", lucide.Monitor),
		item("sqls", "db.categorySQL", lucide.Database),
		item("nosqls", "db.categoryNoSQL", lucide.DatabaseZap),
		item("containers", "conn.categoryContainer", lucide.Boxes),
		item("others", "conn.categoryOther", lucide.Ellipsis)}
	for i := range opts {
		if opts[i].Value == selected {
			opts[i].Checked = true
		}
	}
	label := opts[0].Label
	for _, o := range opts {
		if o.Value == selected {
			label = o.Label
			break
		}
	}
	seen := map[string]bool{"all": true, "": true}
	add := func(group int, k, name string, icon lucide.Icon) {
		if seen[k] {
			return
		}
		seen[k] = true
		if k == selected {
			label = name
		}
		opts[group].Children = append(opts[group].Children, fluidui.SelectOption{Value: k, Label: name, Checked: k == selected, Icons: fluidui.IconSlots{Leading: icon}})
	}
	catalog, _ := n.protocolCatalog()
	for i, category := range catalog {
		for _, pr := range category.protos {
			key := pr.id
			if category.id == "sql" {
				key = "database:" + key
			}
			if category.id == "container" && key != "k8s" {
				key = "container:" + key
			}
			add(i+1, key, pr.label, pr.icon)
		}
	}
	// Legacy connection kinds that are absent from the form remain selectable.
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, c := range n.connections {
		key := connectionFilterKey(c)
		if !seen[key] {
			add(7, key, strings.ToUpper(key), connectionTypeIcon(c.Type))
		}
	}
	visible := opts[:1]
	for _, opt := range opts[1:] {
		if len(opt.Children) > 0 || opt.Value == selected {
			visible = append(visible, opt)
		}
	}
	opts = visible
	w, h := max(82., float64(len([]rune(label)))*10+48), 40.
	if compact {
		label = ""
		w, h = 28, 28
	}
	btn := fluidui.NewDropdownMenu(label, fluidui.DropdownMenuProps{Variant: fluidui.Secondary, Options: opts, OnAction: func(v string) {
		if compact {
			n.sidebarTypeFilter = v
			n.renderSidebar()
		} else {
			n.startTypeFilter = v
			n.renderActiveTab()
		}
	}}).ID(id).Size(w, h).NoShrink()
	btn.Widget.Icons.Leading = lucide.Funnel
	if selected != "all" {
		btn.Widget.Icons.Options.Color = n.palette.Accent
	}
	btn.Widget.PopupBounds.W = 188
	return btn
}
