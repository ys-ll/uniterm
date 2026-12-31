//go:build fluidui && !server && !android

package settings

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// settingTable builds a clean 1:1 uniTerm settings table (rounded header bar + hairline rows + empty state).
func (st *Tab) settingTable(header fluidui.Element, rows []fluidui.Element) fluidui.Element {
	p := st.nui.Palette
	var items []fluidui.Element
	items = append(items, header)
	if len(rows) == 0 {
		items = append(items,
			fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
			fluidui.FlexRow(
				fluidui.Text(st.nui.T("db.noData")).FontSize(13).Color(p.TextMuted),
			).Justify(fluidui.JustifyCenter).Align(fluidui.AlignCenter).Padding(24, 16, 24, 16).Width(fluidui.Percent(100)).NoShrink(),
		)
	} else {
		for _, r := range rows {
			items = append(items,
				fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
				r,
			)
		}
	}
	return fluidui.FlexColumn(items...).
		Radius(8).
		Background(fluidui.Solid(p.BgBase)).
		Border(1, fluidui.Solid(p.BorderSubtle)).
		Width(fluidui.Percent(100)).
		ClipContent(true).
		NoShrink()
}
