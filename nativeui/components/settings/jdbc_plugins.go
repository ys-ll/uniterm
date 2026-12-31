//go:build fluidui && !server && !android

package settings

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildJDBCPlugins() fluidui.Element {
	p := st.nui.Palette
	env := st.nui.App.JdbcGetEnv()
	plugins, _ := st.nui.App.JdbcGetPlugins()

	javaDesc := st.nui.T("settings.jdbcJavaMissing")
	if avail, _ := env["available"].(bool); avail {
		ver, _ := env["version"].(string)
		jp, _ := env["path"].(string)
		javaDesc = st.nui.T("settings.jdbcJavaFound", "version", ver, "path", jp)
	}

	javaCard := st.settingGroup(
		fluidui.FlexRow(
			fluidui.FlexColumn(
				fluidui.Text(st.nui.T("settings.jdbcJavaRuntime")).FontSize(14).Weight(500).Color(p.TextPrimary),
				fluidui.Text(javaDesc).FontSize(12).Color(p.TextMuted),
			).Gap(3).Grow(1),
			fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("settings.jdbcOpenDir"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					OnClick: func() {
						go func() {
							if err := st.nui.App.JdbcOpenPluginDir(); err != nil {
								st.nui.Toast(st.nui.T("settings.jdbcPlugins"), err.Error(), fluidui.Destructive)
							}
						}()
					},
				}).ID("set-jdbc-opendir").Height(fluidui.Px(32)),
				fluidui.NewButton(st.nui.T("settings.jdbcReload"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					OnClick: func() { st.nui.RenderActiveTab() },
				}).ID("set-jdbc-reload").Height(fluidui.Px(32)),
			).Gap(8).NoShrink(),
		).Gap(16).Padding(16, 20, 16, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink(),
	)

	hdr := fluidui.FlexRow(
		fluidui.Text(st.nui.T("settings.jdbcIcon")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(8)).NoShrink(),
		fluidui.Text(st.nui.T("settings.jdbcPluginName")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(18)).NoShrink(),
		fluidui.Text(st.nui.T("settings.jdbcDialect")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(15)).NoShrink(),
		fluidui.Text(st.nui.T("settings.jdbcJar")).FontSize(13).Weight(600).Color(p.TextSecondary).Grow(1),
		fluidui.Text(st.nui.T("common.actions")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(15)).NoShrink(),
	).Gap(12).Padding(11, 16, 11, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for _, pl := range plugins {
		item := pl
		row := fluidui.FlexRow(
			fluidui.NewIcon(lucide.Database, fluidui.IconOptions{Color: p.CatSQL}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
			fluidui.Text(item.Name).FontSize(13).Weight(500).Color(p.TextPrimary).Truncate(true).Width(fluidui.Percent(18)).NoShrink(),
			fluidui.Text(item.Dialect).FontSize(13).Color(p.TextSecondary).Truncate(true).Width(fluidui.Percent(15)).NoShrink(),
			fluidui.Text(item.Jar).FontSize(12).Color(p.TextMuted).Truncate(true).Grow(1),
			fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.ConfirmAction(st.nui.T("common.delete"), item.Name, func() {
							go func() {
								if err := st.nui.App.JdbcDeletePlugin(item.DBType); err != nil {
									st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.Post(st.nui.RenderActiveTab)
							}()
						})
					},
				}).ID("set-jdbc-del-"+item.DBType).Height(fluidui.Px(28)),
			).Width(fluidui.Percent(15)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, components.HoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.jdbcPlugins")),
		fluidui.Text(st.nui.T("settings.jdbcPluginsDesc")).FontSize(13).Color(p.TextMuted),
		javaCard,
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("settings.jdbcAddPlugin"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					st.showAddJDBCPluginDialog()
				},
			}).ID("set-jdbc-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) showAddJDBCPluginDialog() {
	nameProp := fluidui.NewProperty("")
	jarProp := fluidui.NewProperty("")
	clsProp := fluidui.NewProperty("")
	urlProp := fluidui.NewProperty("")
	portProp := fluidui.NewProperty("5432")
	dialect := "postgres"

	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcPluginName")}, fluidui.Input().ID("jdbc-new-name").BindValue(nameProp).Placeholder(st.nui.T("settings.jdbcPluginNamePlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcDialect")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: dialect,
			Options: []fluidui.SelectOption{
				{Value: "mysql", Label: "MySQL"},
				{Value: "postgres", Label: "PostgreSQL"},
				{Value: "oracle", Label: "Oracle"},
				{Value: "mssql", Label: "SQL Server"},
				{Value: "generic", Label: "Generic SQL"},
			},
			OnChange: func(v string) { dialect = v },
		}).ID("jdbc-new-dialect").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcJar")}, fluidui.Input().ID("jdbc-new-jar").BindValue(jarProp).Placeholder("/path/to/driver.jar").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcDriverClass")}, fluidui.Input().ID("jdbc-new-cls").BindValue(clsProp).Placeholder(st.nui.T("settings.jdbcDriverClassPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcUrlTemplate")}, fluidui.Input().ID("jdbc-new-url").BindValue(urlProp).Placeholder(st.nui.T("settings.jdbcUrlTemplatePlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.jdbcDefaultPort")}, fluidui.Input().ID("jdbc-new-port").BindValue(portProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Px(90)),
		).Gap(8).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			nm := strings.TrimSpace(nameProp.Get())
			jar := strings.TrimSpace(jarProp.Get())
			cls := strings.TrimSpace(clsProp.Get())
			tpl := strings.TrimSpace(urlProp.Get())
			dp, _ := strconv.Atoi(strings.TrimSpace(portProp.Get()))
			if nm == "" || jar == "" || cls == "" || tpl == "" {
				return
			}
			st.nui.CloseModal()
			go func() {
				pl := database.JDBCPluginConfig{
					DBType:      "jdbc_" + uuid.NewString()[:8],
					Name:        nm,
					Jar:         jar,
					DriverClass: cls,
					URLTemplate: tpl,
					Dialect:     dialect,
					DefaultPort: dp,
					Enabled:     true,
				}
				if err := st.nui.App.JdbcSavePlugin(pl); err != nil {
					st.nui.Toast(st.nui.T("settings.jdbcPlugins"), err.Error(), fluidui.Destructive)
					return
				}
				st.nui.Toast(st.nui.T("settings.jdbcSaved"), nm, fluidui.Default)
				st.nui.Post(st.nui.RenderActiveTab)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.ShowModal("add-jdbc-plugin", st.nui.T("settings.jdbcAddPlugin"), "", 520, body, footer)
}
