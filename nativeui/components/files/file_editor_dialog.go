//go:build fluidui && !server && !android

package files

import (
	"encoding/base64"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

func (st *Tab) openFileEditor(item session.FileItem) {
	fullPath := path.Join(st.CWD, item.Name)
	go func() {
		b64, err := st.nui.App.SftpGetContent(st.SessionID, fullPath)
		if err != nil {
			st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
			st.nui.Toast(st.nui.T("sftp.error"), "Use Vue to open binary or non-UTF-8 files", fluidui.Destructive)
			return
		}
		contentProp := fluidui.NewProperty(string(raw))
		st.nui.Post(func() {
			body := fluidui.FlexColumn(
				fluidui.Textarea().ID("sftp-editor-area").BindValue(contentProp).Width(fluidui.Percent(100)).Height(fluidui.Px(420)),
			).Width(fluidui.Percent(100))
			footer := fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					OnClick: st.nui.CloseModal,
				}).ID("sftp-ed-cancel"),
				fluidui.FlexRow().Grow(1),
				fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					Icons:   fluidui.IconSlots{Leading: lucide.Save, Options: fluidui.IconOptions{}},
					OnClick: func() {
						encoded := base64.StdEncoding.EncodeToString([]byte(contentProp.Get()))
						st.nui.CloseModal()
						go func() {
							if err := st.nui.App.SftpPutContent(st.SessionID, fullPath, encoded, "utf-8"); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.Toast(st.nui.T("common.save"), fullPath, fluidui.Default)
							}
						}()
					},
				}).ID("sftp-ed-save"),
			).Gap(8).Width(fluidui.Percent(100))
			st.nui.ShowModal("dlg-sftp-editor", item.Name, fullPath, 720, body, footer)
		})
	}()
}
