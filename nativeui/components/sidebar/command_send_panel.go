//go:build fluidui && !server && !android

package sidebar

import (
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

func (n *Docks) buildCommandSendPanel() fluidui.Element {
	cmdProp := n.CommandDraft
	sendNow := func() {
		payload := cmdProp.Get()
		if strings.TrimSpace(payload) == "" {
			return
		}
		if n.CommandAppend && !strings.HasSuffix(payload, "\r") && !strings.HasSuffix(payload, "\n") {
			payload += "\r"
		}
		sent := n.Send(payload)
		if sent == 0 {
			n.Toast(n.T("sidebar.commandSend"), n.T("commandSend.noTarget"), fluidui.Default)
			return
		}
		if sent > 1 {
			n.Toast(n.T("sidebar.commandSend"), n.T("commandSend.sent", "n", strconv.Itoa(sent)), fluidui.Default)
		}
	}
	controls := fluidui.FlexRow(
		fluidui.NewSelect(fluidui.SelectProps{
			Value: n.CommandScope,
			Options: []fluidui.SelectOption{
				{Value: "current", Label: n.T("commandSend.scopeCurrent")},
				{Value: "workspace", Label: n.T("commandSend.scopeWorkspace")}, {Value: "all", Label: n.T("commandSend.scopeAllTabs")},
			},
			OnChange: func(v string) { n.CommandScope = v },
		}).ID("cmdsend-scope").Width(fluidui.Px(160)).Height(fluidui.Px(28)),
		fluidui.NewCheckbox(fluidui.CheckboxProps{Checked: n.CommandAppend, OnChange: func(v bool) {
			n.CommandAppend = v
			if n.App.LocalState() == nil {
				return
			}
			n.StoreWrite.Lock()
			defer n.StoreWrite.Unlock()
			ls, err := n.App.LocalState().Load()
			if err == nil {
				ls.CommandSendAppendEnter = &v
				err = n.App.SaveLocalState(ls)
			}
			if err != nil {
				n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
			}
		}}).ID("cmdsend-enter"), fluidui.Text(n.T("commandSend.appendEnter")).FontSize(12).Color(n.Palette.TextPrimary),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("commandSend.clear"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: func() { cmdProp.Set("") },
		}).ID("cmdsend-clear").Height(fluidui.Px(28)),
		fluidui.NewButton(n.T("commandSend.send"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			Icons:   fluidui.IconSlots{Leading: lucide.Send, Options: fluidui.IconOptions{}},
			OnClick: sendNow,
		}).ID("cmdsend-send").Height(fluidui.Px(28)),
	).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()

	return fluidui.FlexColumn(
		fluidui.Textarea().ID("cmdsend-input").BindValue(cmdProp).Placeholder(n.T("quickCommands.commandPlaceholder")).Grow(1).Fill(),
		controls,
	).Gap(8).Padding(10, 12, 10, 12).Grow(1).Fill()
}
