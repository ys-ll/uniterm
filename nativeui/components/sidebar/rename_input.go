//go:build fluidui && !server && !android

package sidebar

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
)

func (n *Panels) renameConnection(c session.ConnectionConfig) {
	prop := fluidui.NewProperty(c.Name)
	n.ShowModal("connection-rename", n.T("common.rename"), c.Name, 420, fluidui.Input().ID("rename-input").BindValue(prop),
		fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}),
			fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{OnClick: func() {
				name := strings.TrimSpace(prop.Get())
				if name == "" {
					return
				}
				n.CloseModal()
				go func() {
					n.StoreWrite.Lock()
					defer n.StoreWrite.Unlock()
					data, err := n.App.LoadConnections()
					if err == nil {
						for i := range data.Connections {
							if data.Connections[i].ID == c.ID {
								data.Connections[i].Name = name
								err = n.App.SaveConnections(data)
								break
							}
						}
					}
					if err != nil {
						n.Toast(n.T("common.rename"), err.Error(), fluidui.Destructive)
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
			}})).Gap(8))
}
