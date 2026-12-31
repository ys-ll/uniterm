//go:build fluidui && !server && !android

package sidebar

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
)

func (n *Panels) GroupContextMenu(grp *session.ConnectionGroup) fluidui.ContextMenuProps {
	g := *grp
	return fluidui.ContextMenuProps{
		Options: []fluidui.SelectOption{
			n.MenuItem("new", "header.newConnection", lucide.Plus),
			n.MenuItem("new-ws", "workspace.newWorkspace", lucide.LayoutGrid),
			{Kind: fluidui.MenuSeparator},
			n.MenuItem("edit", "common.edit", lucide.Pencil),
			{Value: "delete", Label: n.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
		},
		OnAction: func(action string) {
			switch action {
			case "new":
				connection.Show(n.Context, nil, g.ID)
			case "new-ws":
				n.StoreMu.RLock()
				var members []session.ConnectionConfig
				for _, c := range n.Connections {
					if connection.GroupID(c) == g.ID && IsNativeTerminal(c.Type) {
						members = append(members, c)
					}
				}
				n.StoreMu.RUnlock()
				n.OpenWorkspaceTab(members)
			case "edit":
				connection.ShowGroup(n.Context, &g)
			case "delete":
				n.ConfirmAction(n.T("common.delete"), g.Name, func() {
					n.deleteGroup(g.ID)
				})
			}
		},
	}
}

func (n *Panels) deleteGroup(groupID string) {
	go func() {
		n.StoreWrite.Lock()
		defer n.StoreWrite.Unlock()
		data, err := n.App.LoadConnections()
		if err != nil {
			n.Toast(n.T("common.delete"), err.Error(), fluidui.Destructive)
			return
		}
		var keptGroups []session.ConnectionGroup
		for _, g := range data.Groups {
			if g.ID != groupID {
				keptGroups = append(keptGroups, g)
			}
		}
		data.Groups = keptGroups
		for i := range data.Connections {
			if connection.GroupID(data.Connections[i]) == groupID {
				data.Connections[i].GroupId = nil
			}
		}
		if err := n.App.SaveConnections(data); err != nil {
			n.Toast(n.T("common.delete"), err.Error(), fluidui.Destructive)
			return
		}
		n.StoreMu.Lock()
		n.Groups = append([]session.ConnectionGroup(nil), data.Groups...)
		n.Connections = append([]session.ConnectionConfig(nil), data.Connections...)
		n.StoreMu.Unlock()
		n.Post(func() {
			n.RenderSidebar()
			if t := n.CurrentTab(); t != nil && t.Type == "start" {
				if t.StartGroupID == groupID {
					t.StartGroupID = ""
				}
				n.RenderActiveTab()
			}
		})
	}()
}
