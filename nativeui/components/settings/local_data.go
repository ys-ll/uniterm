//go:build fluidui && !server && !android

package settings

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (st *Tab) buildLocalData() fluidui.Element {
	p := st.nui.Palette
	dirInfo, _ := st.nui.App.GetDataDirInfo()
	credStatus, _ := st.nui.App.GetCredentialStatus()

	dirLabel := st.nui.T("dataDir.default")
	switch dirInfo.Type {
	case "portable":
		dirLabel = st.nui.T("dataDir.portable")
	case "custom":
		dirLabel = dirInfo.DataDir
	}

	encMode := "keychain"
	if credStatus.Mode == "master_password" {
		encMode = "master_password"
	}

	card := st.settingGroup(
		st.settingRow(st.nui.T("config.dataDir"), st.nui.T("config.dataDirDesc"),
			fluidui.FlexColumn(
				fluidui.Text(dirLabel).FontSize(12).Color(p.TextPrimary).Truncate(true),
				fluidui.NewButton(st.nui.T("config.changeDir"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
				}).ID("set-change-datadir").Disabled(true).Height(fluidui.Px(30)),
			).Gap(6).Width(fluidui.Px(240)).Align(fluidui.AlignStart),
		),
		st.settingRow(st.nui.T("config.encryption"), "",
			fluidui.NewSelect(fluidui.SelectProps{
				Value: encMode,
				Options: []fluidui.SelectOption{
					{Value: "keychain", Label: st.nui.T("encrypt.keychain")},
					{Value: "master_password", Label: st.nui.T("encrypt.masterPassword")},
				},
			}).ID("set-enc-mode").Disabled(true).Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
	)
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.localData")), fluidui.Text(st.previewNotice()).Color(p.TextMuted).FontSize(13),
		card,
	).Gap(14).Width(fluidui.Percent(100))
}
