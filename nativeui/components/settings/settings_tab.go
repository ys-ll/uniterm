//go:build fluidui && !server && !android

package settings

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Tab struct {
	nui           *workspace.Context
	Section       string
	resourceQuery map[string]string
}

func New(nui *workspace.Context) *Tab {
	return &Tab{
		nui:     nui,
		Section: "general",
	}
}

func (st *Tab) Build() fluidui.Element {
	p := st.nui.Palette

	type navItem struct {
		ID    string
		Label string
		Icon  lucide.Icon
	}
	type navGroup struct {
		Title string
		Items []navItem
	}
	groups := []navGroup{
		{
			Title: st.nui.T("settings.groupApp"),
			Items: []navItem{
				{"general", st.nui.T("settings.basic"), lucide.Settings},
				{"terminal", st.nui.T("settings.terminal"), lucide.SquareTerminal},
				{"shortcuts", st.nui.T("shortcut.title"), lucide.Keyboard},
			},
		},
		{
			Title: st.nui.T("settings.groupData"),
			Items: []navItem{
				{"local-data", st.nui.T("settings.localData"), lucide.HardDrive},
				{"sync", st.nui.T("settings.sync"), lucide.Cloud},
			},
		},
		{
			Title: st.nui.T("settings.groupNetwork"),
			Items: []navItem{
				{"identities", st.nui.T("settings.identities"), lucide.KeyRound},
				{"proxies", st.nui.T("settings.proxies"), lucide.Globe},
				{"tunnels", st.nui.T("settings.tunnels"), lucide.ArrowLeftRight},
				{"jdbc-plugins", st.nui.T("settings.jdbcPlugins"), lucide.Database},
			},
		},
		{
			Title: st.nui.T("settings.groupAI"),
			Items: []navItem{
				{"ai", st.nui.T("settings.ai"), lucide.Bot},
				{"skills", st.nui.T("settings.skills"), lucide.WandSparkles},
				{"commands", st.nui.T("settings.commands"), lucide.SquareSlash},
				{"mcp-client", st.nui.T("settings.mcpClient"), lucide.Plug},
				{"mcp", st.nui.T("settings.mcp"), lucide.ServerCog},
			},
		},
		{
			Title: st.nui.T("settings.groupOther"),
			Items: []navItem{
				{"about", st.nui.T("settings.about"), lucide.Info},
			},
		},
	}

	var navEls []fluidui.Element
	for gi, grp := range groups {
		topPad := 12.0
		if gi == 0 {
			topPad = 4.0
		}
		navEls = append(navEls,
			fluidui.Text(grp.Title).FontSize(11).Weight(600).Color(p.TextDisabled).Padding(topPad, 10, 4, 10).NoShrink(),
		)
		for _, s := range grp.Items {
			sec := s
			active := st.Section == sec.ID || (sec.ID == "general" && (st.Section == "" || st.Section == "appearance" || st.Section == "basic")) || (sec.ID == "terminal" && st.Section == "fileTransfer")
			bg := p.BgBase
			fg := p.TextSecondary
			icCol := p.TextMuted
			if active {
				bg = p.AccentSubtle
				fg = p.TextPrimary
				icCol = p.Accent
			}
			row := components.Clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(sec.Icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
					fluidui.Text(sec.Label).ID("set-label-"+sec.ID).FontSize(components.Font(12)).Color(fg).Grow(1),
				).ID("set-nav-"+sec.ID).Gap(8).Height(fluidui.Px(st.nui.Metrics().Px(30))).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(bg)).Width(fluidui.Percent(100)),
				func() {
					st.Section = sec.ID
					st.nui.RenderActiveTab()
				},
			)
			if !active {
				row = components.HoverReveal(row, nil, p.BgBase, p.BgHover, false)
			}
			navEls = append(navEls, row)
		}
	}

	leftNav := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(navEls...).Gap(2).Padding(10, 10, 20, 10).Width(fluidui.Percent(100)),
	).ID("settings-nav-scroll").Width(fluidui.Px(196)).NoShrink().Background(fluidui.Solid(p.BgBase))

	var content fluidui.Element
	switch st.Section {
	case "terminal", "fileTransfer":
		content = fluidui.FlexColumn(st.buildTerminal(), st.buildFileTransfer()).Gap(28).Width(fluidui.Percent(100))
	case "local-data":
		content = st.buildLocalData()
	case "shortcuts":
		content = st.buildShortcuts()
	case "identities":
		content = st.buildIdentities()
	case "proxies":
		content = st.buildProxies()
	case "tunnels":
		content = st.buildTunnels()
	case "jdbc-plugins":
		content = st.buildJDBCPlugins()
	case "ai":
		content = st.buildAI()
	case "skills":
		content = st.buildResources("skills")
	case "commands":
		content = st.buildResources("commands")
	case "mcp-client":
		content = st.buildMCPClient()
	case "mcp":
		content = st.buildMCP()
	case "sync":
		content = st.buildSync()
	case "about":
		content = st.buildAbout()
	default:
		content = st.buildGeneral()
	}

	// Center the settings column 1:1 matching original uniTerm SettingsSection.vue (max-width: 1000px, padding: 24px 32px)!
	centered := fluidui.FlexRow(
		fluidui.FlexColumn(content).
			Padding(24, 32, 56, 32).
			MaxWidth(fluidui.Px(1000)).
			Width(fluidui.Percent(100)),
	).Justify(fluidui.JustifyCenter).Width(fluidui.Percent(100))

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, centered).ID("settings-scroll").Grow(1).Fill()

	return fluidui.FlexRow(
		leftNav,
		fluidui.FlexColumn().Width(fluidui.Px(1)).NoShrink().Background(fluidui.Solid(p.BorderHover)),
		scroll,
	).ID("settings-tab-root").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// settingSectionHeading renders an 18px section title matching SettingsSection.vue .Section-title.
func (st *Tab) settingSectionHeading(title string) fluidui.Element {
	return fluidui.Text(title).FontSize(18).Weight(600).Color(st.nui.Palette.TextPrimary).Padding(10, 0, 4, 0).NoShrink()
}

// settingGroup wraps settingRow items in a rounded bordered card separated by 1px hairlines.
func (st *Tab) settingGroup(rows ...fluidui.Element) fluidui.Element {
	p := st.nui.Palette
	var items []fluidui.Element
	for i, r := range rows {
		if i > 0 {
			items = append(items, fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink())
		}
		items = append(items, r)
	}
	return fluidui.FlexColumn(items...).
		Radius(10).
		Background(fluidui.Solid(p.BgElevated)).
		Border(1, fluidui.Solid(p.BorderSubtle)).
		Width(fluidui.Percent(100)).
		ClipContent(true).
		NoShrink()
}

// settingRow renders a two-column SettingCard.vue row: left title + description,
// right control pinned to a fixed 240px column so selects, sliders, inputs,
// and toggle switches all align cleanly on the same vertical axis.
func (st *Tab) settingRow(title, desc string, control fluidui.Element) fluidui.Element {
	p := st.nui.Palette
	var left []fluidui.Element
	left = append(left, fluidui.Text(title).FontSize(14).Weight(500).Color(p.TextPrimary))
	if desc != "" {
		left = append(left, fluidui.Text(desc).FontSize(12).Color(p.TextMuted))
	}
	controlCol := fluidui.FlexRow(control).
		Width(fluidui.Px(240)).
		Align(fluidui.AlignCenter).
		NoShrink()
	row := fluidui.FlexRow(
		fluidui.FlexColumn(left...).Gap(3).Grow(1),
		controlCol,
	).Gap(20).Padding(15, 20, 15, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
	return components.HoverReveal(row, nil, p.BgElevated, p.BgHover, false)
}

func (st *Tab) switchRow(id, label string, checked bool, onChange func(bool)) fluidui.Element {
	return fluidui.FlexRow(
		fluidui.NewSwitch(fluidui.SwitchProps{
			Checked:  checked,
			OnChange: onChange,
		}).ID(id),
		fluidui.Text(label).FontSize(13).Color(st.nui.Palette.TextPrimary),
	).Gap(10).Align(fluidui.AlignCenter)
}
