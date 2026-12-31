//go:build fluidui && !server && !android

package terminal

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (tc *Tab) Detach() {
	tc.StopCast()
	if tc.SessionID != "" {
		tc.nui.App.UnregisterSession(tc.SessionID)
	}
	go tc.nui.App.DisableSessionOutputLog(tc.Tab.ID)
}

func (tc *Tab) resetGutter() {
	if tc.Gutter != nil {
		tc.Gutter = NewRows(tc.Cols, tc.Rows, tc.Gutter.History())
	}
}

func (tc *Tab) StopCast() {
	if tc.Cast != "" {
		if err := tc.nui.App.RecorderStop(tc.Cast); err != nil {
			tc.nui.Toast(tc.nui.T("record.menu"), err.Error(), fluidui.Destructive)
		}
		tc.Cast = ""
	}
}

func (tc *Tab) ClearBuffer() {
	if tc.Term != nil {
		_ = tc.Term.Clear()
	}
	tc.mu.Lock()
	tc.outputRevision++
	tc.ReplayBuf = Replay{}
	tc.resetGutter()
	tc.plainHistory = nil
	tc.mu.Unlock()
}
