//go:build fluidui && !server && !android

package settings

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (st *Tab) saveRecord(write func() error, finish func(), refreshAI bool) {
	n := st.nui
	token := n.ModalGeneration
	go func() {
		n.StoreWrite.Lock()
		err := write()
		n.StoreWrite.Unlock()
		n.Post(func() {
			finish()
			if err != nil {
				n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
				return
			}
			if token == n.ModalGeneration && n.ActiveDialogID != "" {
				n.CloseModal()
			}
			n.RenderActiveTab()
			if refreshAI {
				n.RenderRightDock()
			}
		})
	}()
}

func (st *Tab) previewNotice() string {
	if strings.HasPrefix(st.nui.Settings.Language, "zh") {
		return "当前版本仅供查看。请在原版中更改这些设置。"
	}
	return "Read-only in this version. Use the original app to change these settings."
}
