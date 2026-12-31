//go:build fluidui && !server && !android

package settings

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildSync() fluidui.Element {
	p := st.nui.Palette
	cfg, _ := st.nui.App.SyncGetConfig()
	statusProp := fluidui.NewProperty("")

	repoConfigured := strings.TrimSpace(cfg.RepoURL) != "" || strings.TrimSpace(cfg.Remote.Server) != ""

	var repoBody fluidui.Element
	if !st.nui.App.SyncEnabled() {
		repoBody = fluidui.Text(st.previewNotice()).FontSize(13).Color(p.TextMuted).Padding(20, 20, 20, 20)
	} else if !repoConfigured {
		repoBody = fluidui.FlexColumn(
			fluidui.Text(st.nui.T("settings.syncEmptyDesc")).FontSize(13).Color(p.TextMuted),
			fluidui.NewButton(st.nui.T("settings.syncAddRepo"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					st.showAddSyncRepoDialog()
				},
			}).ID("set-sync-add-repo").Height(fluidui.Px(34)),
		).Gap(12).Padding(28, 20, 28, 20).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100))
	} else {
		urlStr := cfg.RepoURL
		if urlStr == "" {
			urlStr = cfg.Remote.Server
		}
		repoBody = fluidui.FlexColumn(
			st.settingRow(st.nui.T("settings.syncRepoUrl"), urlStr,
				fluidui.NewButton(st.nui.T("settings.syncNow"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
					OnClick: func() {
						statusProp.Set(st.nui.T("companion.connecting"))
						go func() {
							res, err := st.nui.App.SyncNow()
							if err != nil {
								st.nui.Post(func() { statusProp.Set(st.nui.T("settings.syncFailed") + ": " + err.Error()) })
							} else if res != nil {
								st.nui.Post(func() { statusProp.Set(st.nui.T("settings.syncSuccess")) })
							}
						}()
					},
				}).ID("set-sync-now").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
			),
			fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
			st.settingRow(st.nui.T("settings.testConnection"), "",
				fluidui.NewButton(st.nui.T("settings.testConnection"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					OnClick: func() {
						statusProp.Set(st.nui.T("companion.connecting"))
						go func() {
							if err := st.nui.App.SyncTestConnection(); err != nil {
								st.nui.Post(func() { statusProp.Set(st.nui.T("settings.testFailed") + ": " + err.Error()) })
							} else {
								st.nui.Post(func() { statusProp.Set(st.nui.T("settings.testSuccess")) })
							}
						}()
					},
				}).ID("set-sync-test").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
			),
		).Width(fluidui.Percent(100))
	}

	repoCard := st.settingGroup(
		fluidui.FlexRow(
			fluidui.Text(st.nui.T("settings.syncRepoCard")).FontSize(14).Weight(600).Color(p.TextPrimary),
		).Padding(12, 20, 12, 20).Background(fluidui.Solid(p.BgTitlebar)).Width(fluidui.Percent(100)).NoShrink(),
		repoBody,
	)

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.sync")),
		fluidui.Text(st.nui.T("settings.syncDesc")).FontSize(13).Color(p.TextMuted),
		repoCard,
		fluidui.Text("").BindText(statusProp).FontSize(12).Color(p.Accent),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) showAddSyncRepoDialog() {
	urlProp := fluidui.NewProperty("")
	userProp := fluidui.NewProperty("")
	tokenProp := fluidui.NewProperty("")
	passProp := fluidui.NewProperty("")

	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.syncRepoUrl")}, fluidui.Input().ID("sync-new-url").BindValue(urlProp).Placeholder("https://github.com/user/repo.git").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.syncUsername")}, fluidui.Input().ID("sync-new-user").BindValue(userProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: "Token"}, components.PasswordInput("sync-new-token", tokenProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("encrypt.password")}, components.PasswordInput("sync-new-pass", passProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			u := strings.TrimSpace(urlProp.Get())
			if u == "" {
				return
			}
			st.nui.CloseModal()
			go func() {
				if _, err := st.nui.App.SyncConfigureRepo(u, strings.TrimSpace(userProp.Get()), tokenProp.Get(), passProp.Get()); err != nil {
					st.nui.Toast(st.nui.T("settings.sync"), err.Error(), fluidui.Destructive)
					return
				}
				st.nui.Toast(st.nui.T("settings.sync"), st.nui.T("sync.result.configured"), fluidui.Default)
				st.nui.Post(st.nui.RenderActiveTab)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.ShowModal("add-sync-repo", st.nui.T("settings.syncAddRepo"), "", 460, body, footer)
}
