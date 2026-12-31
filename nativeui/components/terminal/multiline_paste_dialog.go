//go:build fluidui && !server && !android

package terminal

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (tc *Tab) showMultilinePasteDialog() {
	text := ""
	if tc.nui.Desktop != nil {
		text, _ = tc.nui.Desktop.Clipboard.Text()
	}
	// Single-line text or direct-paste setting sends straight to terminal without modal interruption.
	if text != "" && (!strings.ContainsAny(text, "\r\n") || tc.nui.Settings.Terminal.MultilinePaste == "direct") {
		if tc.Term != nil {
			_ = tc.Term.SendPaste(text)
		} else {
			tc.SendCommand(text)
		}
		return
	}
	pasteProp := fluidui.NewProperty(text)
	lineCount := strings.Count(text, "\n") + 1
	body := fluidui.FlexColumn(
		fluidui.Text(tc.nui.T("terminal.multilinePasteWarning", "n", fmt.Sprintf("%d", lineCount))).FontSize(12).Color(tc.nui.Palette.TextMuted),
		fluidui.Textarea().ID("term-paste-area").BindValue(pasteProp).Width(fluidui.Percent(100)).Height(fluidui.Px(180)),
	).Gap(8).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(tc.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: tc.nui.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(tc.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				txt := pasteProp.Get()
				tc.nui.CloseModal()
				if txt != "" {
					if tc.Term != nil {
						_ = tc.Term.SendPaste(txt)
					} else {
						tc.SendCommand(txt)
					}
				}
			},
		}),
	).Gap(8).Width(fluidui.Percent(100))
	tc.nui.ShowModal("dlg-term-paste", tc.nui.T("terminal.multilinePasteTitle"), "", 480, body, footer)
}
