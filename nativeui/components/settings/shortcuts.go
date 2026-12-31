//go:build fluidui && !server && !android

package settings

import (
	"fmt"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/composables"
)

func (st *Tab) buildShortcuts() fluidui.Element {
	p := st.nui.Palette
	mod := "Ctrl+"
	alt := "Alt+"
	shift := "Shift+"
	if runtime.GOOS == "darwin" {
		mod = "⌘"
		alt = "⌥"
		shift = "⇧"
	}

	type kbRow struct {
		action  string
		label   string
		binding string
	}
	type kbCat struct {
		title string
		rows  []kbRow
	}
	cats := []kbCat{
		{
			title: st.nui.T("shortcut.catTabs"),
			rows: []kbRow{
				{"switchToTabByIndex", st.nui.T("shortcut.switchToTabByIndex"), mod + " + " + st.nui.T("shortcut.digitKeys")},
				{"switchToPanelByIndex", st.nui.T("shortcut.switchToPanelByIndex"), alt + " + " + st.nui.T("shortcut.digitKeys")},
				{"newConnection", st.nui.T("shortcut.newConnection"), mod + shift + "N"},
				{"nextTab", st.nui.T("shortcut.nextTab"), mod + "⇥"},
				{"prevTab", st.nui.T("shortcut.prevTab"), mod + shift + "⇥"},
				{"navigatePrev", st.nui.T("shortcut.navigatePrev"), alt + "←"},
				{"navigateNext", st.nui.T("shortcut.navigateNext"), alt + "→"},
				{"closePanel", st.nui.T("shortcut.closePanel"), mod + shift + "Q"},
				{"duplicateSession", st.nui.T("shortcut.duplicateSession"), mod + shift + "D"},
				{"maximizePanel", st.nui.T("shortcut.maximizePanel"), mod + shift + "↩"},
			},
		},
		{
			title: st.nui.T("shortcut.catSidebar"),
			rows: []kbRow{
				{"toggleSidebar", st.nui.T("shortcut.toggleSidebar"), mod + shift + "H"},
				{"openQuickCommands", st.nui.T("shortcut.openQuickCommands"), mod + shift + "M"},
				{"toggleNotes", st.nui.T("shortcut.toggleNotes"), "—"},
				{"focusAI", st.nui.T("shortcut.focusAI"), mod + shift + "K"},
				{"toggleFilePanel", st.nui.T("shortcut.toggleFilePanel"), mod + shift + "B"},
				{"toggleHistory", st.nui.T("shortcut.toggleHistory"), "—"},
				{"toggleMonitor", st.nui.T("shortcut.toggleMonitor"), mod + shift + "I"},
				{"openSettings", st.nui.T("shortcut.openSettings"), mod + ","},
			},
		},
		{
			title: st.nui.T("shortcut.catTerminal"),
			rows: []kbRow{
				{"terminalSearch", st.nui.T("shortcut.terminalSearch"), mod + shift + "F"},
				{"toggleLineNumbers", st.nui.T("shortcut.toggleLineNumbers"), mod + shift + "G"},
				{"toggleTimestamps", st.nui.T("shortcut.toggleTimestamps"), mod + shift + "T"},
				{"zoomFontIn", st.nui.T("shortcut.zoomFontIn"), mod + "="},
				{"zoomFontOut", st.nui.T("shortcut.zoomFontOut"), mod + "-"},
				{"copy", st.nui.T("shortcut.copy"), mod + "C"},
				{"paste", st.nui.T("shortcut.paste"), mod + "V"},
				{"clearScrollback", st.nui.T("shortcut.clearScrollback"), mod + "K"},
				{"focusTerminal", st.nui.T("shortcut.focusTerminal"), mod + shift + "J"},
			},
		},
	}

	var sections []fluidui.Element
	if runtime.GOOS == "darwin" {
		sections = append(sections, fluidui.Text(st.nui.T("shortcut.modifierNote")).FontSize(12).Color(p.TextMuted).NoShrink())
	}
	for ci, cat := range cats {
		sections = append(sections, st.settingSectionHeading(cat.title))
		var tblRows []fluidui.Element
		tblRows = append(tblRows, fluidui.FlexRow(
			fluidui.Text(st.nui.T("shortcut.colFunction")).FontSize(12).Weight(600).Color(p.TextMuted).Grow(1),
			fluidui.Text(st.nui.T("shortcut.colBinding")).FontSize(12).Weight(600).Color(p.TextMuted).Width(fluidui.Percent(32)).NoShrink(),
			fluidui.Text(st.nui.T("common.actions")).FontSize(12).Weight(600).Color(p.TextMuted).Width(fluidui.Percent(15)).NoShrink(),
		).Gap(12).Padding(10, 14, 10, 14).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

		for ri, r := range cat.rows {
			rowItem := r
			_, supported := composables.Bindings[r.action]
			if supported {
				rowItem.binding = composables.ShortcutLabel(st.nui.Shortcut(r.action))
			}
			rowEl := fluidui.FlexRow(
				fluidui.Text(rowItem.label).FontSize(13).Color(p.TextPrimary).Truncate(true).Grow(1),
				fluidui.FlexRow(
					fluidui.FlexRow(
						fluidui.Text(rowItem.binding).FontSize(12).Color(p.TextPrimary),
					).Padding(3, 8, 3, 8).Radius(5).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink(),
				).Width(fluidui.Percent(32)).Align(fluidui.AlignCenter).NoShrink(),
				fluidui.FlexRow(
					fluidui.NewButton(st.nui.T("shortcut.edit"), fluidui.ButtonProps{
						Variant: fluidui.Secondary,
						OnClick: func() {
							st.nui.EditShortcut(rowItem.action, rowItem.label)
						},
					}).Disabled(!supported).ID(fmt.Sprintf("kb-edit-%d-%d", ci, ri)).Height(fluidui.Px(28)),
				).Width(fluidui.Percent(15)).Align(fluidui.AlignCenter).NoShrink(),
			).Gap(12).Padding(10, 14, 10, 14).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
			tblRows = append(tblRows,
				fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
				components.HoverReveal(rowEl, nil, p.BgBase, p.BgHover, false),
			)
		}
		sections = append(sections, fluidui.FlexColumn(tblRows...).Width(fluidui.Percent(100)).NoShrink())
	}
	return fluidui.FlexColumn(sections...).Gap(12).Width(fluidui.Percent(100))
}
