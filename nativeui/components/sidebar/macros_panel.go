//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (n *Panels) BuildMacrosPanel() fluidui.Element {
	p := n.Palette
	data, err := n.App.LoadMacros()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	var rows []fluidui.Element
	for i, m := range data.Macros {
		macro := m
		var joined strings.Builder
		for _, step := range macro.Steps {
			joined.WriteString(step.Text)
		}
		rawText := joined.String()
		runMacro := func() {
			for _, step := range macro.Steps {
				if step.Text != "" {
					n.SendToActiveTerminal(step.Text)
				}
			}
		}
		pasteMacro := func() {
			if rawText != "" {
				n.SendToActiveTerminal(strings.TrimRight(rawText, "\r\n"))
			}
		}
		copyMacro := func() {
			if n.Desktop != nil && rawText != "" {
				n.Desktop.Clipboard.SetText(rawText)
				n.Toast(n.T("quickCommands.copied"), "", fluidui.Default)
			}
		}

		actions := fluidui.FlexRow(
			n.Metrics().HoverIconButton(fmt.Sprintf("macro-run-%d", i), lucide.Play, 14, 24, p.TextSecondary, p.Accent, n.T("quickCommands.run"), runMacro),
			n.Metrics().HoverIconButton(fmt.Sprintf("macro-paste-%d", i), lucide.Clipboard, 14, 24, p.TextSecondary, p.Accent, n.T("common.paste"), pasteMacro),
			n.Metrics().HoverIconButton(fmt.Sprintf("macro-copy-%d", i), lucide.Copy, 14, 24, p.TextSecondary, p.Accent, n.T("common.copy"), copyMacro),
		).ID(fmt.Sprintf("macro-actions-%d", i)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		row := fluidui.FlexRow(
			components.Clickable(fluidui.FlexRow(
				fluidui.NewIcon(lucide.CircleDot, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(macro.Name).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
			).ID(fmt.Sprintf("macro-click-%d", i)).Gap(8).Height(fluidui.Px(42)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true), runMacro),
			actions,
		).ID(fmt.Sprintf("macro-row-%d", i)).Gap(4).Height(fluidui.Px(44)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(8).ClipContent(true).Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = components.HoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.MenuItem("run", "quickCommands.run", lucide.Play),
				n.MenuItem("paste", "common.paste", lucide.Clipboard),
				n.MenuItem("copy", "common.copy", lucide.Copy),
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					runMacro()
				case "paste":
					pasteMacro()
				case "copy":
					copyMacro()
				}
			},
		}
		rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("macro-ctx-%d", i)).Height(fluidui.Px(44)).Fluid().NoShrink())
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("sidebar.noSearchResults")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(2).Padding(6, 8, 8, 8).Fluid(),
	).Grow(1).Fill()
}
