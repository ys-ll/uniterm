//go:build fluidui && !server && !android

package settings

import (
	"reflect"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

func (st *Tab) buildAbout() fluidui.Element {
	p := st.nui.Palette
	s := &st.nui.Settings
	updSrc := "auto"
	if s.UpdateSource != nil && *s.UpdateSource != "" {
		updSrc = *s.UpdateSource
	}
	infoCard := st.settingGroup(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Terminal, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(32)).Height(fluidui.Px(32)).NoShrink(),
			fluidui.FlexColumn(
				fluidui.Text("uniTerm").FontSize(20).Weight(700).Color(p.TextPrimary),
				fluidui.Text(st.nui.T("settings.aboutDesc")).FontSize(13).Color(p.TextMuted),
			).Gap(4).Grow(1),
		).Gap(14).Padding(18, 20, 18, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink(),
		st.settingRow(st.nui.T("settings.version"), "Wails v3.2 FluidUI",
			fluidui.Text(st.nui.App.Version).FontSize(13).Weight(600).Color(p.TextSecondary),
		),
		st.settingRow(st.nui.T("settings.autoCheckUpdate"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.AutoCheckUpdate == nil || *s.AutoCheckUpdate,
				OnChange: func(v bool) {
					val := v
					s.AutoCheckUpdate = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-auto-update"),
		),
		st.settingRow(st.nui.T("settings.updateSource"), "",
			fluidui.NewSelect(fluidui.SelectProps{
				Value: updSrc,
				Options: []fluidui.SelectOption{
					{Value: "auto", Label: st.nui.T("settings.updateSourceAuto")},
					{Value: "github", Label: st.nui.T("settings.updateSourceGithub")},
					{Value: "gitee", Label: st.nui.T("settings.updateSourceGitee")},
				},
				OnChange: func(v string) {
					val := v
					s.UpdateSource = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-update-source").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.checkUpdate"), "",
			fluidui.NewButton(st.nui.T("settings.checkUpdate"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: st.nui.ShowCheckUpdateDialog,
			}).ID("set-check-update").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
	)
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.about")),
		infoCard,
	).Gap(14).Width(fluidui.Percent(100))
}

// Reject stale editors, including records removed or changed by another window.
func ReplaceUnchanged[T any](records []T, original, next T, id func(T) string) bool {
	if id(original) == "" || id(original) != id(next) {
		return false
	}
	for i, item := range records {
		if id(item) == id(original) {
			if !reflect.DeepEqual(item, original) {
				return false
			}
			records[i] = next
			return true
		}
	}
	return false
}
