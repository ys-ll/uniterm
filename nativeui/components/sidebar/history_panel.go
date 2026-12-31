//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (n *Panels) BuildHistoryPanel() fluidui.Element {
	p := n.Palette
	entries, err := n.App.LoadTerminalHistory()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}

	header := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.HistorySearch,
			Placeholder: n.T("settings.historySearchPlaceholder"),
			OnChange: func(v string) {
				n.HistorySearch = v
				n.RenderSidebar()
			},
		}).ID("hist-search-input").Grow(1).Height(fluidui.Px(30)),
		n.Metrics().HoverIconButton("hist-clear-all", lucide.Trash, 14, 26, p.TextMuted, p.Error, n.T("settings.historyClearAll"), func() {
			n.ConfirmAction(n.T("settings.historyClearAll"), n.T("settings.historyClearAllConfirm"), func() {
				go func() {
					_ = n.App.SaveTerminalHistory(nil)
					n.Post(n.RenderSidebar)
				}()
			})
		}),
	).Gap(6).Padding(8, 8, 6, 8).Align(fluidui.AlignCenter).NoShrink()

	q := strings.ToLower(strings.TrimSpace(n.HistorySearch))
	var rows []fluidui.Element
	rowIdx := 0
	for _, e := range entries {
		cmd := e.Command
		if q != "" && !strings.Contains(strings.ToLower(cmd), q) {
			continue
		}
		idx := rowIdx
		rowIdx++
		preview := strings.Join(strings.Fields(cmd), " ")

		actions := fluidui.FlexRow(
			n.Metrics().HoverIconButton(fmt.Sprintf("hist-run-%d", idx), lucide.Play, 14, 24, p.TextSecondary, p.Accent, n.T("quickCommands.run"), func() {
				n.SendToActiveTerminal(cmd + "\r")
			}),
			n.Metrics().HoverIconButton(fmt.Sprintf("hist-paste-%d", idx), lucide.Clipboard, 14, 24, p.TextSecondary, p.Accent, n.T("common.paste"), func() {
				n.SendToActiveTerminal(cmd)
			}),
			n.Metrics().HoverIconButton(fmt.Sprintf("hist-copy-%d", idx), lucide.Copy, 14, 24, p.TextSecondary, p.Accent, n.T("common.copy"), func() {
				if n.Desktop != nil {
					n.Desktop.Clipboard.SetText(cmd)
					n.Toast(n.T("quickCommands.copied"), "", fluidui.Default)
				}
			}),
		).ID(fmt.Sprintf("hist-actions-%d", idx)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		row := fluidui.FlexRow(
			components.Clickable(fluidui.FlexRow(
				fluidui.Text(preview).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
			).ID(fmt.Sprintf("hist-click-%d", idx)).Height(fluidui.Px(38)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true), func() {
				n.SendToActiveTerminal(cmd + "\r")
			}),
			actions,
		).ID(fmt.Sprintf("hist-row-%d", idx)).Gap(4).Height(fluidui.Px(40)).Padding(0, 8, 0, 12).Align(fluidui.AlignCenter).Radius(8).ClipContent(true).Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = components.HoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.MenuItem("run", "quickCommands.run", lucide.Play),
				n.MenuItem("paste", "common.paste", lucide.Clipboard),
				n.MenuItem("copy", "common.copy", lucide.Copy),
				{Kind: fluidui.MenuSeparator},
				n.MenuItem("save-qc", "quickCommands.saveAs", lucide.Zap),
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					n.SendToActiveTerminal(cmd + "\r")
				case "paste":
					n.SendToActiveTerminal(cmd)
				case "copy":
					if n.Desktop != nil {
						n.Desktop.Clipboard.SetText(cmd)
						n.Toast(n.T("quickCommands.copied"), "", fluidui.Default)
					}
				case "save-qc":
					n.showEditQuickCommandDialog(&store.QuickCommand{Command: cmd}, "")
				}
			},
		}
		rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("hist-ctx-%d", idx)).Height(fluidui.Px(40)).Fluid().NoShrink())
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("settings.historyEmpty")).FontSize(13).Color(p.TextMuted).Padding(16))
	}
	return fluidui.FlexColumn(
		header,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
			fluidui.FlexColumn(rows...).Gap(2).Padding(2, 8, 8, 8).Fluid(),
		).Grow(1).Fill(),
	).Grow(1).Fill()
}

// --- Utility Dialogs (Netscan, PacketCap, Firewall, LocalServices) ---
