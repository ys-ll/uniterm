//go:build fluidui && !server && !android

package connection

import (
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func ShowGroup(n *workspace.Context, edit *session.ConnectionGroup) { groupDialog(n, edit, nil) }
func groupDialog(n *workspace.Context, edit *session.ConnectionGroup, done func(*session.ConnectionGroup)) {
	nameProp := fluidui.NewProperty("")
	if edit != nil {
		nameProp.Set(edit.Name)
	}
	initColor := "__none__"
	if edit != nil && edit.Color != "" {
		initColor = edit.Color
	}
	colorProp := fluidui.NewProperty(initColor)
	colorOpts := []fluidui.SelectOption{{Value: "__none__", Label: n.T("conn.colorNone")}}
	for _, k := range []string{"red", "orange", "yellow", "green", "cyan", "blue", "purple", "pink", "brown", "gray"} {
		colorOpts = append(colorOpts, fluidui.SelectOption{Value: k, Label: strings.ToUpper(k[:1]) + k[1:]})
	}
	dlgTitle := n.T("conn.newGroupTitle")
	if edit != nil {
		dlgTitle = n.T("common.edit")
	}
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.groupName")},
			fluidui.Input().ID("grp-name-input").BindValue(nameProp).Placeholder(n.T("conn.groupName")).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("conn.tabColor")},
			fluidui.NewSelect(fluidui.SelectProps{
				Value:    colorProp.Get(),
				Options:  colorOpts,
				OnChange: func(v string) { colorProp.Set(v) },
			}).ID("grp-color-select").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Width(fluidui.Percent(100)),
	).Gap(12).Width(fluidui.Percent(100))

	busy := false
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: n.CloseModal,
		}).ID("grp-cancel").Size(84, 34),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				name := strings.TrimSpace(nameProp.Get())
				if name == "" {
					return
				}
				colVal := colorProp.Get()
				if colVal == "__none__" {
					colVal = ""
				}
				if busy {
					return
				}
				busy = true
				dialog, _ := n.UI.Lookup("dlg-group")
				go func() {
					g := session.ConnectionGroup{ID: uuid.NewString()}
					if edit != nil {
						g = *edit
					}
					g.Name = name
					g.Color = colVal
					if err := n.UpsertGroup(g); err != nil {
						n.Post(func() { busy = false })
						n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
						return
					}
					n.Post(func() {
						if cur, _ := n.UI.Lookup("dlg-group"); cur == dialog {
							n.ModalReturn = nil
							n.CloseModal()
							if done != nil {
								done(&g)
							}
						}
						n.RenderSidebar()
						if n.ActiveType() == "start" {
							n.RenderActiveTab()
						}
					})
				}()
			},
		}).ID("grp-save").Size(84, 34),
	).Gap(8).Width(fluidui.Percent(100))

	n.ShowModal("dlg-group", dlgTitle, "", 400, body, footer)
	if done != nil {
		n.ModalReturn = func() { done(nil) }
	}
}
