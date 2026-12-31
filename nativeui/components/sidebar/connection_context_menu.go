//go:build fluidui && !server && !android

package sidebar

import (
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
)

func (n *Panels) ConnectionMenu(c session.ConnectionConfig, isFav bool) fluidui.ContextMenuProps {
	// Build Move-to-Group submenu
	n.StoreMu.RLock()
	moveChildren := []fluidui.SelectOption{{Value: "move:__none__", Label: n.T("conn.noGroup")}}
	for _, g := range n.Groups {
		moveChildren = append(moveChildren, fluidui.SelectOption{Value: "move:" + g.ID, Label: g.Name, Checked: connection.GroupID(c) == g.ID})
	}
	n.StoreMu.RUnlock()

	menuOpts := []fluidui.SelectOption{
		{Value: "connect", Label: n.T("sidebar.connect"), Icons: fluidui.IconSlots{Leading: lucide.Play}},
	}
	if IsNativeTerminal(c.Type) {
		choices := []fluidui.SelectOption{{Value: "workspace", Label: n.T("workspace.newWorkspace")}}
		for _, tab := range n.Workspaces() {
			if tab.Type == "workspace" {
				choices = append(choices, fluidui.SelectOption{Value: "pane:" + tab.ID, Label: tab.Title})
			}
		}
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "workspaces", Label: n.T("sidebar.connectToWorkspace"), Children: choices, Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}})
	}
	if c.Type == "ssh" {
		if c.FileTransferProto != "none" {
			key := n.T("sidebar.connectSftp")
			if c.FileTransferProto == "scp" {
				key = n.T("sidebar.connectScp")
			}
			menuOpts = append(menuOpts, fluidui.SelectOption{Value: "sftp", Label: key, Icons: fluidui.IconSlots{Leading: lucide.FolderOpen}})
		}
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "monitor", Label: n.T("sidebar.connectMonitor"), Icons: fluidui.IconSlots{Leading: lucide.Activity}})
	}
	if c.Type == "wsl" {
		menuOpts = append(menuOpts, fluidui.SelectOption{Value: "wsl-file", Label: n.T("sidebar.connectWslFile")})
	}
	favLabel := n.T("sidebar.addToFavorites")
	if isFav {
		favLabel = n.T("sidebar.removeFromFavorites")
	}
	menuOpts = append(menuOpts,
		fluidui.SelectOption{Value: "edit", Label: n.T("sidebar.edit"), Icons: fluidui.IconSlots{Leading: lucide.Pencil}},
		fluidui.SelectOption{Value: "rename", Label: n.T("common.rename")},
		fluidui.SelectOption{Value: "group", Label: n.T("conn.newGroupTitle")},
		fluidui.SelectOption{Value: "duplicate", Label: n.T("sidebar.duplicate"), Icons: fluidui.IconSlots{Leading: lucide.Copy}},
		fluidui.SelectOption{Value: "move-group", Label: n.T("conn.moveTo"), Icons: fluidui.IconSlots{Leading: lucide.Folder}, Children: moveChildren},
		fluidui.SelectOption{Value: "fav", Label: favLabel, Icons: fluidui.IconSlots{Leading: lucide.Star}, Checked: isFav},
		fluidui.SelectOption{Value: "delete", Label: n.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
	)

	return fluidui.ContextMenuProps{
		Variant: fluidui.Ghost,
		Options: menuOpts,
		OnAction: func(val string) {
			switch {
			case val == "connect":
				n.OpenConnection(c)
			case val == "workspace":
				n.OpenWorkspaceTab([]session.ConnectionConfig{c})
			case val == "group":
				connection.ShowGroup(n.Context, nil)
			case val == "rename":
				n.renameConnection(c)
			case val == "vue":
				n.OpenCompanion("fluid:connect", c)
			case val == "wsl-file":
				cc := c
				cc.Type = "wsl-file"
				n.OpenConnection(cc)
			case strings.HasPrefix(val, "pane:"):
				n.AddPane(strings.TrimPrefix(val, "pane:"), c)
			case val == "sftp":
				cc := c
				cc.Type = "sftp"
				if c.FileTransferProto == "scp" {
					cc.Type = "scp"
				}
				n.OpenConnection(cc)
			case val == "monitor":
				cc := c
				cc.Type = "monitor"
				n.OpenConnection(cc)
			case val == "edit":
				cc := c
				connection.Show(n.Context, &cc, connection.GroupID(c))
			case val == "duplicate":
				cc := c
				cc.ID = uuid.NewString()
				cc.Name = c.Name + " (Copy)"
				go func() {
					if err := n.UpsertConnection(cc); err != nil {
						n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.Post(func() {
						n.RenderSidebar()
						if n.ActiveType() == "start" {
							n.RenderActiveTab()
						}
					})
				}()
			case strings.HasPrefix(val, "move:"):
				target := strings.TrimPrefix(val, "move:")
				cc := c
				if target == "__none__" {
					cc.GroupId = nil
				} else {
					cc.GroupId = &target
				}
				go func() {
					if err := n.UpsertConnection(cc); err != nil {
						n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.Post(func() {
						n.RenderSidebar()
						if n.ActiveType() == "start" {
							n.RenderActiveTab()
						}
					})
				}()
			case val == "fav":
				n.toggleFavorite(c.ID)
			case val == "delete":
				n.ConfirmAction(n.T("common.delete"), c.Name+" · "+c.Host, func() { n.deleteConnection(c.ID) })
			}
		},
	}
}

func (n *Panels) toggleFavorite(connID string) {
	go func() {
		n.StoreMu.Lock()
		if n.Favorites[connID] {
			delete(n.Favorites, connID)
		} else {
			n.Favorites[connID] = true
		}
		var list []string
		for id := range n.Favorites {
			list = append(list, id)
		}
		n.StoreMu.Unlock()
		if err := n.App.SaveFavoriteConnections(list); err != nil {
			n.Toast(n.T("sidebar.favorites"), err.Error(), fluidui.Destructive)
			n.Post(n.Hydrate)
			return
		}
		n.Post(func() {
			n.RenderSidebar()
			if n.ActiveType() == "start" {
				n.RenderActiveTab()
			}
		})
	}()
}

func (n *Panels) deleteConnection(connID string) {
	go func() {
		n.StoreWrite.Lock()
		defer n.StoreWrite.Unlock()
		data, err := n.App.LoadConnections()
		if err != nil {
			n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		var kept []session.ConnectionConfig
		for _, c := range data.Connections {
			if c.ID != connID {
				kept = append(kept, c)
			}
		}
		data.Connections = kept
		if err := n.App.SaveConnections(data); err != nil {
			n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		n.StoreMu.Lock()
		n.Connections = append([]session.ConnectionConfig(nil), data.Connections...)
		n.StoreMu.Unlock()
		n.Post(func() {
			n.RenderSidebar()
			if n.ActiveType() == "start" {
				n.RenderActiveTab()
			}
		})
	}()
}
