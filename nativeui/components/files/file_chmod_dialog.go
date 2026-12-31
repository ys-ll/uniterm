//go:build fluidui && !server && !android

package files

import (
	"path"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
)

func (st *Tab) showChmodDialog(item session.FileItem) {
	modeProp := fluidui.NewProperty("0644")
	if item.IsDir {
		modeProp.Set("0755")
	}
	fullPath := path.Join(st.CWD, item.Name)
	body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.permission")},
		fluidui.Input().ID("sftp-chmod-input").BindValue(modeProp).Placeholder("0644").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
	).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				m := strings.TrimSpace(modeProp.Get())
				st.nui.CloseModal()
				go func() {
					if err := st.nui.App.SftpChmod(st.SessionID, fullPath, m); err != nil {
						st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
					} else {
						st.nui.Post(func() { st.ListDir(st.CWD) })
					}
				}()
			},
		}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.ShowModal("dlg-sftp-chmod", st.nui.T("sftp.dialog.chmodTitle")+" · "+item.Name, fullPath, 360, body, footer)
}
