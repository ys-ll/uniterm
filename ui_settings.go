//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/database"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

type uiSettingsTab struct {
	nui           *NativeUI
	section       string
	resourceQuery map[string]string
}

func newUISettingsTab(nui *NativeUI) *uiSettingsTab {
	return &uiSettingsTab{
		nui:     nui,
		section: "general",
	}
}

func (st *uiSettingsTab) build() fluidui.Element {
	p := st.nui.palette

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
			active := st.section == sec.ID || (sec.ID == "general" && (st.section == "" || st.section == "appearance" || st.section == "basic")) || (sec.ID == "terminal" && st.section == "fileTransfer")
			bg := p.BgBase
			fg := p.TextSecondary
			icCol := p.TextMuted
			if active {
				bg = p.AccentSubtle
				fg = p.TextPrimary
				icCol = p.Accent
			}
			row := clickable(
				fluidui.FlexRow(
					fluidui.NewIcon(sec.Icon, fluidui.IconOptions{Color: icCol}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
					fluidui.Text(sec.Label).ID("set-label-"+sec.ID).FontSize(13).Color(fg).Grow(1),
				).ID("set-nav-"+sec.ID).Gap(9).Height(fluidui.Px(34)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(bg)).Width(fluidui.Percent(100)),
				func() {
					st.section = sec.ID
					st.nui.renderActiveTab()
				},
			)
			if !active {
				row = attachHoverReveal(row, nil, p.BgBase, p.BgHover, false)
			}
			navEls = append(navEls, row)
		}
	}

	leftNav := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(navEls...).Gap(2).Padding(10, 10, 20, 10).Width(fluidui.Percent(100)),
	).ID("settings-nav-scroll").Width(fluidui.Px(196)).NoShrink().Background(fluidui.Solid(p.BgBase))

	var content fluidui.Element
	switch st.section {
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

// settingSectionHeading renders an 18px section title matching SettingsSection.vue .section-title.
func (st *uiSettingsTab) settingSectionHeading(title string) fluidui.Element {
	return fluidui.Text(title).FontSize(18).Weight(600).Color(st.nui.palette.TextPrimary).Padding(10, 0, 4, 0).NoShrink()
}

// settingGroup wraps settingRow items in a rounded bordered card separated by 1px hairlines.
func (st *uiSettingsTab) settingGroup(rows ...fluidui.Element) fluidui.Element {
	p := st.nui.palette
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
func (st *uiSettingsTab) settingRow(title, desc string, control fluidui.Element) fluidui.Element {
	p := st.nui.palette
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
	return attachHoverReveal(row, nil, p.BgElevated, p.BgHover, false)
}

func (st *uiSettingsTab) switchRow(id, label string, checked bool, onChange func(bool)) fluidui.Element {
	return fluidui.FlexRow(
		fluidui.NewSwitch(fluidui.SwitchProps{
			Checked:  checked,
			OnChange: onChange,
		}).ID(id),
		fluidui.Text(label).FontSize(13).Color(st.nui.palette.TextPrimary),
	).Gap(10).Align(fluidui.AlignCenter)
}

func (st *uiSettingsTab) buildGeneral() fluidui.Element {
	p := st.nui.palette
	s := &st.nui.settings

	// Load local-only state (systemTitleBar, backgroundEnabled, etc.)
	var ls store.LocalState
	if st.nui.app != nil && st.nui.app.localStateStore != nil {
		if loaded, err := st.nui.app.localStateStore.Load(); err == nil {
			ls = loaded
		}
	}
	saveLocal := func(mutate func(*store.LocalState)) {
		go func() {
			if st.nui.app == nil || st.nui.app.localStateStore == nil {
				return
			}
			st.nui.storeWrite.Lock()
			defer st.nui.storeWrite.Unlock()
			cur, err := st.nui.app.localStateStore.Load()
			if err != nil {
				st.nui.toast(st.nui.T("common.save"), err.Error(), fluidui.Destructive)
				return
			}
			mutate(&cur)
			if err := st.nui.app.SaveLocalState(cur); err != nil {
				st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
				return
			}
			st.nui.post(st.nui.renderActiveTab)
		}()
	}

	themeMode := s.Theme
	if themeMode == "" {
		themeMode = "system"
	}
	curAccent := s.ThemeColorPreset
	if curAccent == "" {
		curAccent = "default"
	}
	curLang := s.Language
	if curLang == "" {
		curLang = "system"
	}
	var langOpts []fluidui.SelectOption
	for _, l := range uiSupportedLocales {
		langOpts = append(langOpts, fluidui.SelectOption{Value: l.Code, Label: l.Label})
	}
	uiFontSize := 14
	if s.UiFontSize != nil && *s.UiFontSize >= 10 && *s.UiFontSize <= 18 {
		uiFontSize = *s.UiFontSize
	}
	ctrlRadius := 6
	if s.UiControlRadius != nil {
		ctrlRadius = *s.UiControlRadius
	}
	panelRadius := 8
	if s.UiPanelRadius != nil {
		panelRadius = *s.UiPanelRadius
	}
	uiFontStr := ""
	if s.UiFontFamily != nil {
		uiFontStr = *s.UiFontFamily
	}
	uiFallbackStr := ""
	if s.UiFallbackFont != nil {
		uiFallbackStr = *s.UiFallbackFont
	}
	uiMonoStr := ""
	if s.UiMonoFontFamily != nil {
		uiMonoStr = *s.UiMonoFontFamily
	}

	// Build 2x5 theme color swatch grid matching Screenshot 1!
	var swatchRow1, swatchRow2 []fluidui.Element
	for i, ap := range uiAccentPresets {
		preset := ap
		active := curAccent == preset.ID
		var inner []fluidui.Element
		if active {
			inner = append(inner, fluidui.NewIcon(lucide.Check, fluidui.IconOptions{Color: nrgba(0xffffff)}).Width(fluidui.Px(12)).Height(fluidui.Px(12)))
		}
		dot := clickable(
			fluidui.FlexRow(inner...).
				ID("set-swatch-"+preset.ID).
				Width(fluidui.Px(24)).Height(fluidui.Px(24)).
				Radius(12).
				Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
				Background(fluidui.Solid(nrgba(preset.DarkHex))).
				NoShrink(),
			func() {
				s.ThemeColorPreset = preset.ID
				st.nui.saveAndApplySettings()
			},
		)
		if active {
			dot = dot.Border(2, fluidui.Solid(p.TextPrimary))
		}
		if i < 5 {
			swatchRow1 = append(swatchRow1, dot)
		} else {
			swatchRow2 = append(swatchRow2, dot)
		}
	}
	swatchGrid := fluidui.FlexColumn(
		fluidui.FlexRow(swatchRow1...).Gap(8),
		fluidui.FlexRow(swatchRow2...).Gap(8),
	).Gap(8).Width(fluidui.Px(240)).Align(fluidui.AlignEnd).NoShrink()

	// UI Font Size stepper (10-18)
	fontStepper := fluidui.FlexRow(
		fluidui.NewButton("-", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() {
			if uiFontSize > 10 {
				v := uiFontSize - 1
				s.UiFontSize = &v
				st.nui.saveAndApplySettings()
			}
		}}).ID("set-uifont-dec").Size(32, 32),
		fluidui.FlexRow(fluidui.Text(strconv.Itoa(uiFontSize)).FontSize(14).Weight(600).Color(p.TextPrimary)).Justify(fluidui.JustifyCenter).Grow(1),
		fluidui.NewButton("+", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() {
			if uiFontSize < 18 {
				v := uiFontSize + 1
				s.UiFontSize = &v
				st.nui.saveAndApplySettings()
			}
		}}).ID("set-uifont-inc").Size(32, 32),
	).Gap(6).Width(fluidui.Px(240)).Align(fluidui.AlignCenter).NoShrink()

	// Control Radius & Panel Radius sliders (0..12 step 2)
	ctrlRadCtrl := fluidui.FlexRow(
		fluidui.NewSlider(fluidui.SliderProps{
			Value: float64(ctrlRadius), Min: 0, Max: 12, Step: 2,
			OnCommit: func(v float64) {
				iv := int(v)
				s.UiControlRadius = &iv
				st.nui.saveAndApplySettings()
			},
		}).ID("set-ctrl-radius-slider").Width(fluidui.Px(204)),
		fluidui.Text(strconv.Itoa(ctrlRadius)).FontSize(13).Color(p.TextSecondary).Width(fluidui.Px(24)),
	).Gap(12).Width(fluidui.Px(240)).Align(fluidui.AlignCenter).NoShrink()

	panelRadCtrl := fluidui.FlexRow(
		fluidui.NewSlider(fluidui.SliderProps{
			Value: float64(panelRadius), Min: 0, Max: 12, Step: 2,
			OnCommit: func(v float64) {
				iv := int(v)
				s.UiPanelRadius = &iv
				st.nui.saveAndApplySettings()
			},
		}).ID("set-panel-radius-slider").Width(fluidui.Px(204)),
		fluidui.Text(strconv.Itoa(panelRadius)).FontSize(13).Color(p.TextSecondary).Width(fluidui.Px(24)),
	).Gap(12).Width(fluidui.Px(240)).Align(fluidui.AlignCenter).NoShrink()

	// Appearance Card
	appearanceCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.theme"), st.nui.T("settings.themeDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: themeMode,
				Options: []fluidui.SelectOption{
					{Value: "system", Label: st.nui.T("settings.themeSystem")},
					{Value: "dark", Label: st.nui.T("settings.themeDark")},
					{Value: "light", Label: st.nui.T("settings.themeLight")},
				},
				OnChange: func(v string) {
					s.Theme = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-theme-mode").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.themeColor"), st.nui.T("settings.themeColorDesc"), swatchGrid),
		st.settingRow(st.nui.T("settings.language"), st.nui.T("settings.languageDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   curLang,
				Options: langOpts,
				OnChange: func(v string) {
					s.Language = v
					st.nui.i18n.SetLanguage(v)
					st.nui.saveAndApplySettings()
				},
			}).ID("set-lang-select").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.uiFontSize"), st.nui.T("settings.uiFontSizeDesc"), fontStepper),
		st.settingRow(st.nui.T("settings.uiControlRadius"), st.nui.T("settings.uiControlRadiusDesc"), ctrlRadCtrl),
		st.settingRow(st.nui.T("settings.uiPanelRadius"), st.nui.T("settings.uiPanelRadiusDesc"), panelRadCtrl),
		st.settingRow(st.nui.T("settings.uiFontFamily"), st.nui.T("settings.uiFontFamilyDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: uiFontStr, Placeholder: st.nui.T("settings.uiFontDefault"),
				OnCommit: func(v string) {
					val := strings.TrimSpace(v)
					s.UiFontFamily = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-ui-font").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.uiFontFallback"), st.nui.T("settings.uiFontFallbackDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: uiFallbackStr, Placeholder: st.nui.T("settings.fontNone"),
				OnCommit: func(v string) {
					val := strings.TrimSpace(v)
					s.UiFallbackFont = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-ui-fallback-font").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.uiMonoFontFamily"), st.nui.T("settings.uiMonoFontDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: uiMonoStr, Placeholder: st.nui.T("settings.uiFontDefault"),
				OnCommit: func(v string) {
					val := strings.TrimSpace(v)
					s.UiMonoFontFamily = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-ui-mono-font").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.systemTitleBar"), st.nui.T("settings.systemTitleBarDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: ls.SystemTitleBar,
				OnChange: func(v bool) {
					saveLocal(func(cur *store.LocalState) { cur.SystemTitleBar = v })
				},
			}).ID("set-system-titlebar"),
		),
	)

	// Background Card
	bgRows := []fluidui.Element{
		st.settingRow(st.nui.T("settings.bgEnable"), st.nui.T("settings.bgEnableDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: ls.BackgroundEnabled,
				OnChange: func(v bool) {
					saveLocal(func(cur *store.LocalState) { cur.BackgroundEnabled = v })
				},
			}).ID("set-bg-enable"),
		),
	}
	if ls.BackgroundEnabled {
		bgFit := ls.BackgroundFit
		if bgFit == "" {
			bgFit = "cover"
		}
		bgRows = append(bgRows,
			st.settingRow(st.nui.T("settings.bgImage"), "",
				fluidui.NewInput(fluidui.InputProps{
					Value: ls.BackgroundImage, Placeholder: "/path/to/wallpaper.png",
					OnCommit: func(v string) {
						saveLocal(func(cur *store.LocalState) { cur.BackgroundImage = strings.TrimSpace(v) })
					},
				}).ID("set-bg-img").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
			),
			st.settingRow(st.nui.T("settings.bgOpacity"), "",
				fluidui.NewSlider(fluidui.SliderProps{
					Value: float64(ls.BackgroundOpacity), Min: 0, Max: 100, Step: 5,
					OnCommit: func(v float64) {
						saveLocal(func(cur *store.LocalState) { cur.BackgroundOpacity = int(v) })
					},
				}).ID("set-bg-opacity").Width(fluidui.Px(240)),
			),
			st.settingRow(st.nui.T("settings.bgBlur"), "",
				fluidui.NewSlider(fluidui.SliderProps{
					Value: float64(ls.BackgroundBlur), Min: 0, Max: 20, Step: 1,
					OnCommit: func(v float64) {
						saveLocal(func(cur *store.LocalState) { cur.BackgroundBlur = int(v) })
					},
				}).ID("set-bg-blur").Width(fluidui.Px(240)),
			),
			st.settingRow(st.nui.T("settings.bgFit"), "",
				fluidui.NewSelect(fluidui.SelectProps{
					Value: bgFit,
					Options: []fluidui.SelectOption{
						{Value: "cover", Label: st.nui.T("settings.bgFitCover")},
						{Value: "contain", Label: st.nui.T("settings.bgFitContain")},
						{Value: "center", Label: st.nui.T("settings.bgFitCenter")},
						{Value: "tile", Label: st.nui.T("settings.bgFitTile")},
					},
					OnChange: func(v string) {
						saveLocal(func(cur *store.LocalState) { cur.BackgroundFit = v })
					},
				}).ID("set-bg-fit").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
			),
		)
	}
	bgCard := st.settingGroup(bgRows...)

	// Tabs Card
	newTabAct := s.NewTabAction
	if newTabAct == "" {
		newTabAct = "startPage"
	}
	tabClosePos := s.TabCloseButton
	if tabClosePos == "" {
		tabClosePos = "right"
	}
	tabsCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.tabCloseButton"), st.nui.T("settings.tabCloseButtonDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: tabClosePos,
				Options: []fluidui.SelectOption{
					{Value: "left", Label: st.nui.T("settings.tabCloseButtonLeft")},
					{Value: "right", Label: st.nui.T("settings.tabCloseButtonRight")},
				},
				OnChange: func(v string) {
					s.TabCloseButton = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-tab-close-pos").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.closeTabPrompt"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseTabPrompt == nil || *s.CloseTabPrompt,
				OnChange: func(v bool) {
					val := v
					s.CloseTabPrompt = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-close-tab-prompt"),
		),
		st.settingRow(st.nui.T("settings.closeAppPrompt"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseAppPrompt == nil || *s.CloseAppPrompt,
				OnChange: func(v bool) {
					val := v
					s.CloseAppPrompt = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-close-app-prompt"),
		),
		st.settingRow(st.nui.T("settings.showTabShortcutHints"), st.nui.T("settings.showTabShortcutHintsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.ShowTabShortcutHints == nil || *s.ShowTabShortcutHints,
				OnChange: func(v bool) {
					val := v
					s.ShowTabShortcutHints = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-show-tab-hints"),
		),
		st.settingRow(st.nui.T("settings.newTabAction"), st.nui.T("settings.newTabActionDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: newTabAct,
				Options: []fluidui.SelectOption{
					{Value: "startPage", Label: st.nui.T("settings.newTabActionStartPage")},
					{Value: "localTerminal", Label: st.nui.T("settings.newTabActionLocalTerminal")},
				},
				OnChange: func(v string) {
					s.NewTabAction = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-newtab-action").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.restoreTabsPrompt"), st.nui.T("settings.restoreTabsPromptDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.RestoreTabsPrompt == nil || *s.RestoreTabsPrompt,
				OnChange: func(v bool) {
					val := v
					s.RestoreTabsPrompt = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-restore-tabs-prompt"),
		),
	)

	// Tray Card
	trayCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.showTrayIcon"), st.nui.T("settings.showTrayIconDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.ShowTrayIcon == nil || *s.ShowTrayIcon,
				OnChange: func(v bool) {
					val := v
					s.ShowTrayIcon = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-show-tray"),
		),
		st.settingRow(st.nui.T("settings.minimizeToTray"), st.nui.T("settings.minimizeToTrayDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.MinimizeToTray != nil && *s.MinimizeToTray,
				OnChange: func(v bool) {
					val := v
					s.MinimizeToTray = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-min-tray"),
		),
		st.settingRow(st.nui.T("settings.closeToTray"), st.nui.T("settings.closeToTrayDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseToTray,
				OnChange: func(v bool) {
					s.CloseToTray = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-close-tray"),
		),
	)

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.appearance")),
		appearanceCard,
		st.settingSectionHeading(st.nui.T("settings.backgroundSection")),
		bgCard,
		st.settingSectionHeading(st.nui.T("settings.tabsSection")),
		tabsCard,
		st.settingSectionHeading(st.nui.T("settings.traySection")),
		trayCard,
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildTerminal() fluidui.Element {
	s := &st.nui.settings
	fontSize := s.Terminal.FontSize
	if fontSize <= 0 {
		fontSize = 14
	}
	scrollback := s.Terminal.MaxHistoryLines
	if scrollback <= 0 {
		scrollback = 5000
	}
	termTheme := s.Terminal.Theme
	if termTheme == "" {
		termTheme = "follow-app"
	}
	cursorStyle := s.Terminal.CursorStyle
	if cursorStyle == "" {
		cursorStyle = "block"
	}
	multilinePaste := s.Terminal.MultilinePaste
	if multilinePaste == "" {
		multilinePaste = "confirm"
	}

	appearanceCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.terminalTheme"), "",
			fluidui.NewSelect(fluidui.SelectProps{
				Value: termTheme,
				Options: []fluidui.SelectOption{
					{Value: "follow-app", Label: st.nui.T("settings.followAppTheme")},
					{Value: "dracula", Label: "Dracula"},
					{Value: "nord", Label: "Nord"},
					{Value: "tokyo-night", Label: "Tokyo Night"},
					{Value: "monokai", Label: "Monokai"},
					{Value: "solarized-dark", Label: "Solarized Dark"},
					{Value: "light", Label: "Light"},
				},
				OnChange: func(v string) {
					s.Terminal.Theme = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-theme").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.fontSize"), st.nui.T("settings.fontSizeDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(fontSize),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 8 && n <= 40 {
						s.Terminal.FontSize = n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-term-fontsize").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.cursorStyle"), st.nui.T("settings.cursorStyleDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: cursorStyle,
				Options: []fluidui.SelectOption{
					{Value: "block", Label: st.nui.T("settings.cursorStyleBlock")},
					{Value: "underline", Label: st.nui.T("settings.cursorStyleUnderline")},
					{Value: "bar", Label: st.nui.T("settings.cursorStyleBar")},
				},
				OnChange: func(v string) {
					s.Terminal.CursorStyle = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-cursor").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.cursorBlink"), st.nui.T("settings.cursorBlinkDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.CursorBlink == nil || *s.Terminal.CursorBlink,
				OnChange: func(v bool) {
					val := v
					s.Terminal.CursorBlink = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-blink"),
		),
		st.settingRow(st.nui.T("settings.maxHistory"), st.nui.T("settings.maxHistoryDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(scrollback),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 100 {
						s.Terminal.MaxHistoryLines = n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-term-scrollback").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.showLineNumbers"), st.nui.T("settings.showLineNumbersDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.ShowLineNumbers != nil && *s.Terminal.ShowLineNumbers,
				OnChange: func(v bool) {
					val := v
					s.Terminal.ShowLineNumbers = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-linenum"),
		),
		st.settingRow(st.nui.T("settings.showTimestamps"), st.nui.T("settings.showTimestampsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.ShowTimestamps != nil && *s.Terminal.ShowTimestamps,
				OnChange: func(v bool) {
					val := v
					s.Terminal.ShowTimestamps = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-timestamps"),
		),
		st.settingRow(st.nui.T("settings.highlightEnable"), st.nui.T("settings.highlightDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.HighlightEnabled == nil || *s.Terminal.HighlightEnabled,
				OnChange: func(v bool) {
					val := v
					s.Terminal.HighlightEnabled = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-highlight"),
		),
		st.settingRow(st.nui.T("settings.ctrlWheelZoom"), st.nui.T("settings.ctrlWheelZoomDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.CtrlWheelZoom == nil || *s.Terminal.CtrlWheelZoom,
				OnChange: func(v bool) {
					val := v
					s.Terminal.CtrlWheelZoom = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-wheelzoom"),
		),
		st.settingRow(st.nui.T("settings.passwordPromptOffer"), st.nui.T("settings.passwordPromptOfferDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.PasswordPromptOffer == nil || *s.Terminal.PasswordPromptOffer,
				OnChange: func(v bool) {
					val := v
					s.Terminal.PasswordPromptOffer = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-passprompt"),
		),
		st.settingRow(st.nui.T("settings.clearToScrollback"), st.nui.T("settings.clearToScrollbackDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.ClearToScrollback == nil || *s.Terminal.ClearToScrollback,
				OnChange: func(v bool) {
					val := v
					s.Terminal.ClearToScrollback = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-clearscroll"),
		),
		st.settingRow(st.nui.T("settings.smartCompletion"), st.nui.T("settings.smartCompletionDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SmartCompletion == nil || *s.Terminal.SmartCompletion,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SmartCompletion = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-smartcomp"),
		),
		st.settingRow(st.nui.T("settings.multilinePaste"), st.nui.T("settings.multilinePasteDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: multilinePaste,
				Options: []fluidui.SelectOption{
					{Value: "confirm", Label: st.nui.T("settings.multilinePasteConfirm")},
					{Value: "direct", Label: st.nui.T("settings.multilinePasteDirect")},
				},
				OnChange: func(v string) {
					s.Terminal.MultilinePaste = v
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-multiline").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
	)

	logCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.sessionLogDir"), st.nui.T("settings.sessionLogDirDesc", "path", st.nui.app.DefaultSessionLogDir()),
			fluidui.NewInput(fluidui.InputProps{
				Value:       s.Terminal.SessionLogDir,
				Placeholder: st.nui.app.DefaultSessionLogDir(),
				OnCommit: func(v string) {
					s.Terminal.SessionLogDir = strings.TrimSpace(v)
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-logdir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.sessionLogAutoStart"), st.nui.T("settings.sessionLogAutoStartDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SessionLogAutoStart != nil && *s.Terminal.SessionLogAutoStart,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SessionLogAutoStart = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-logauto"),
		),
		st.settingRow(st.nui.T("settings.sessionLogTimestamps"), st.nui.T("settings.sessionLogTimestampsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SessionLogTimestamps != nil && *s.Terminal.SessionLogTimestamps,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SessionLogTimestamps = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-term-logts"),
		),
	)

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.terminal")),
		appearanceCard,
		st.settingSectionHeading(st.nui.T("settings.sessionLogSection")),
		logCard,
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildFileTransfer() fluidui.Element {
	s := &st.nui.settings
	timeout := s.Terminal.ZmodemIdleTimeoutSec
	if timeout <= 0 {
		timeout = 20
	}
	card := st.settingGroup(
		st.settingRow(st.nui.T("settings.sftpDownloadDir"), st.nui.T("settings.sftpDownloadDirDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value:       s.Terminal.SftpDownloadDir,
				Placeholder: st.nui.T("settings.sftpDownloadDirPlaceholder"),
				OnCommit: func(v string) {
					s.Terminal.SftpDownloadDir = strings.TrimSpace(v)
					st.nui.saveAndApplySettings()
				},
			}).ID("set-sftp-dir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.zmodemDownloadDir"), st.nui.T("settings.zmodemDownloadDirDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value:       s.Terminal.ZmodemDownloadDir,
				Placeholder: st.nui.T("settings.zmodemDownloadDirPlaceholder"),
				OnCommit: func(v string) {
					s.Terminal.ZmodemDownloadDir = strings.TrimSpace(v)
					st.nui.saveAndApplySettings()
				},
			}).ID("set-zmodem-dir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.zmodemIdleTimeoutSec"), st.nui.T("settings.zmodemIdleTimeoutSecDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(timeout),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 5 && n <= 600 {
						s.Terminal.ZmodemIdleTimeoutSec = n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-zmodem-timeout").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.followTerminalPath"), st.nui.T("settings.followTerminalPathDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.FollowTerminalPath != nil && *s.Terminal.FollowTerminalPath,
				OnChange: func(v bool) {
					val := v
					s.Terminal.FollowTerminalPath = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-follow-term-path"),
		),
	)
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.fileTransferSection")),
		card,
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildLocalData() fluidui.Element {
	p := st.nui.palette
	dirInfo, _ := st.nui.app.GetDataDirInfo()
	credStatus, _ := st.nui.app.GetCredentialStatus()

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

func (st *uiSettingsTab) buildShortcuts() fluidui.Element {
	p := st.nui.palette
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
			_, supported := nativeBindings[r.action]
			if supported {
				rowItem.binding = shortcutLabel(st.nui.shortcut(r.action))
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
							st.nui.editShortcut(rowItem.action, rowItem.label)
						},
					}).Disabled(!supported).ID(fmt.Sprintf("kb-edit-%d-%d", ci, ri)).Height(fluidui.Px(28)),
				).Width(fluidui.Percent(15)).Align(fluidui.AlignCenter).NoShrink(),
			).Gap(12).Padding(10, 14, 10, 14).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
			tblRows = append(tblRows,
				fluidui.FlexRow().Height(fluidui.Px(1)).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
				attachHoverReveal(rowEl, nil, p.BgBase, p.BgHover, false),
			)
		}
		sections = append(sections, fluidui.FlexColumn(tblRows...).Width(fluidui.Percent(100)).NoShrink())
	}
	return fluidui.FlexColumn(sections...).Gap(12).Width(fluidui.Percent(100))
}

// settingTable builds a clean 1:1 uniTerm settings table (rounded header bar + hairline rows + empty state).
func (st *uiSettingsTab) settingTable(header fluidui.Element, rows []fluidui.Element) fluidui.Element {
	p := st.nui.palette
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

func (st *uiSettingsTab) buildIdentities() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadIdentities()

	hdr := fluidui.FlexRow(
		fluidui.Text(st.nui.T("conn.name")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
		fluidui.Text(st.nui.T("conn.user")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(18)).NoShrink(),
		fluidui.Text(st.nui.T("conn.authType")).FontSize(13).Weight(600).Color(p.TextSecondary).Grow(1),
		fluidui.Text(st.nui.T("common.actions")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
	).Gap(12).Padding(11, 16, 11, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for _, item := range data.Identities {
		id := item
		row := fluidui.FlexRow(
			fluidui.Text(id.Name).FontSize(13).Weight(500).Color(p.TextPrimary).Truncate(true).Width(fluidui.Percent(20)).NoShrink(),
			fluidui.Text(id.Username).FontSize(13).Color(p.TextSecondary).Truncate(true).Width(fluidui.Percent(18)).NoShrink(),
			fluidui.Text(id.AuthType).FontSize(13).Color(p.TextSecondary).Truncate(true).Grow(1),
			fluidui.FlexRow(
				hoverIconBtn("set-id-edit-"+id.ID, lucide.Pencil, 15, 28, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editIdentity(&id) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.confirmAction(st.nui.T("common.delete"), id.Name, func() {
							go func() {
								st.nui.storeWrite.Lock()
								defer st.nui.storeWrite.Unlock()
								cur, loadErr := st.nui.app.LoadIdentities()
								if loadErr != nil {
									st.nui.toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Identity
								for _, x := range cur.Identities {
									if x.ID != id.ID {
										kept = append(kept, x)
									}
								}
								cur.Identities = kept
								if err := st.nui.app.SaveIdentities(cur); err != nil {
									st.nui.toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.post(st.nui.renderActiveTab)
							}()
						})
					},
				}).ID("set-id-del-"+id.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, attachHoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.identities")),
		fluidui.Text(st.nui.T("settings.identitiesDesc")).FontSize(13).Color(p.TextMuted),
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("settings.addIdentity"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { st.showAddIdentityDialog() },
			}).ID("set-id-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) showAddIdentityDialog() { st.editIdentity(nil) }
func (st *uiSettingsTab) editIdentity(editing *session.Identity) {
	nameProp := fluidui.NewProperty("")
	userProp := fluidui.NewProperty("root")
	passProp := fluidui.NewProperty("")
	keyProp := fluidui.NewProperty("")
	authType := "password"
	var original session.Identity
	if editing != nil {
		original = *editing
		nameProp.Set(original.Name)
		userProp.Set(original.Username)
		passProp.Set(original.Password)
		keyProp.Set(original.KeyPath)
		authType = original.AuthType
	}
	saving := false
	passInput := fluidui.Input().ID("id-new-pass").BindValue(passProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))
	passInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.name")}, fluidui.Input().ID("id-new-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.user")}, fluidui.Input().ID("id-new-user").BindValue(userProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.authType")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: authType,
			Options: []fluidui.SelectOption{
				{Value: "password", Label: st.nui.T("conn.password")},
				{Value: "key", Label: st.nui.T("conn.keyPath")},
			},
			OnChange: func(v string) { authType = v },
		}).ID("id-new-auth").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.password")}, passInput).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.keyPath")}, fluidui.Input().ID("id-new-key").BindValue(keyProp).Placeholder("~/.ssh/id_ed25519").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			if name == "" {
				return
			}
			if saving {
				return
			}
			next := original
			if editing == nil {
				next.ID = "id-" + uuid.NewString()[:8]
			}
			next.Name = name
			next.Username = strings.TrimSpace(userProp.Get())
			next.AuthType = authType
			next.Password = passProp.Get()
			next.KeyPath = strings.TrimSpace(keyProp.Get())
			saving = true
			st.saveRecord(func() error {
				cur, err := st.nui.app.LoadIdentities()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Identities = append(cur.Identities, next)
				} else if !replaceUnchanged(cur.Identities, original, next, func(v session.Identity) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.app.SaveIdentities(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addIdentity")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.showModal("add-identity", title, "", 460, body, footer)
}

func (st *uiSettingsTab) buildProxies() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadProxies()

	hdr := fluidui.FlexRow(
		fluidui.Text(st.nui.T("conn.name")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
		fluidui.Text(st.nui.T("conn.proxyType")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(12)).NoShrink(),
		fluidui.Text(st.nui.T("settings.proxyHost")).FontSize(13).Weight(600).Color(p.TextSecondary).Grow(1),
		fluidui.Text(st.nui.T("settings.enabled")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(10)).NoShrink(),
		fluidui.Text(st.nui.T("common.actions")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
	).Gap(12).Padding(11, 16, 11, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for _, item := range data.Proxies {
		px := item
		row := fluidui.FlexRow(
			fluidui.Text(px.Name).FontSize(13).Weight(500).Color(p.TextPrimary).Truncate(true).Width(fluidui.Percent(20)).NoShrink(),
			fluidui.Text(px.Kind).FontSize(13).Color(p.TextSecondary).Truncate(true).Width(fluidui.Percent(12)).NoShrink(),
			fluidui.Text(fmt.Sprintf("%s:%d", px.Host, px.Port)).FontSize(13).Color(p.TextPrimary).Truncate(true).Grow(1),
			fluidui.FlexRow(
				fluidui.NewSwitch(fluidui.SwitchProps{
					Checked: px.IsActive(),
					OnChange: func(v bool) {
						go func() {
							st.nui.storeWrite.Lock()
							defer st.nui.storeWrite.Unlock()
							cur, loadErr := st.nui.app.LoadProxies()
							if loadErr != nil {
								st.nui.toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
								return
							}
							for i := range cur.Proxies {
								if cur.Proxies[i].ID == px.ID {
									val := v
									cur.Proxies[i].Enabled = &val
									break
								}
							}
							if err := st.nui.app.SaveProxies(cur); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.post(st.nui.renderActiveTab)
						}()
					},
				}).ID("set-px-en-"+px.ID),
			).Width(fluidui.Percent(10)).Align(fluidui.AlignCenter).NoShrink(),
			fluidui.FlexRow(
				hoverIconBtn("set-px-edit-"+px.ID, lucide.Pencil, 15, 28, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editProxy(&px) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.confirmAction(st.nui.T("common.delete"), px.Name, func() {
							go func() {
								st.nui.storeWrite.Lock()
								defer st.nui.storeWrite.Unlock()
								cur, loadErr := st.nui.app.LoadProxies()
								if loadErr != nil {
									st.nui.toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Proxy
								for _, x := range cur.Proxies {
									if x.ID != px.ID {
										kept = append(kept, x)
									}
								}
								cur.Proxies = kept
								if err := st.nui.app.SaveProxies(cur); err != nil {
									st.nui.toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.post(st.nui.renderActiveTab)
							}()
						})
					},
				}).ID("set-px-del-"+px.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, attachHoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.proxies")),
		fluidui.Text(st.nui.T("settings.proxiesDesc")).FontSize(13).Color(p.TextMuted),
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("settings.addProxy"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { st.showAddProxyDialog() },
			}).ID("set-px-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) showAddProxyDialog() { st.editProxy(nil) }
func (st *uiSettingsTab) editProxy(editing *session.Proxy) {
	nameProp := fluidui.NewProperty("")
	hostProp := fluidui.NewProperty("127.0.0.1")
	portProp := fluidui.NewProperty("1080")
	userProp := fluidui.NewProperty("")
	passProp := fluidui.NewProperty("")
	kind := "socks5"
	var original session.Proxy
	if editing != nil {
		original = *editing
		nameProp.Set(original.Name)
		hostProp.Set(original.Host)
		portProp.Set(strconv.Itoa(original.Port))
		userProp.Set(original.User)
		passProp.Set(original.Pass)
		kind = original.Kind
	}
	saving := false
	passInput := fluidui.Input().ID("px-new-pass").BindValue(passProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))
	passInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.name")}, fluidui.Input().ID("px-new-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.proxyType")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: kind,
			Options: []fluidui.SelectOption{
				{Value: "socks5", Label: "SOCKS5"},
				{Value: "http", Label: "HTTP"},
			},
			OnChange: func(v string) { kind = v },
		}).ID("px-new-kind").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.host")}, fluidui.Input().ID("px-new-host").BindValue(hostProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.port")}, fluidui.Input().ID("px-new-port").BindValue(portProp).Width(fluidui.Px(100)).Height(fluidui.Px(34))).Width(fluidui.Px(100)),
		).Gap(8).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.user")}, fluidui.Input().ID("px-new-user").BindValue(userProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.password")}, passInput).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			host := strings.TrimSpace(hostProp.Get())
			port, _ := strconv.Atoi(strings.TrimSpace(portProp.Get()))
			if name == "" || host == "" || port <= 0 || port > 65535 {
				return
			}
			if saving {
				return
			}
			next := original
			if editing == nil {
				next.ID = "px-" + uuid.NewString()[:8]
			}
			next.Name = name
			next.Kind = kind
			next.Host = host
			next.Port = port
			next.User = strings.TrimSpace(userProp.Get())
			next.Pass = passProp.Get()
			saving = true
			st.saveRecord(func() error {
				cur, err := st.nui.app.LoadProxies()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Proxies = append(cur.Proxies, next)
				} else if !replaceUnchanged(cur.Proxies, original, next, func(v session.Proxy) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.app.SaveProxies(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addProxy")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.showModal("add-proxy", title, "", 460, body, footer)
}

func (st *uiSettingsTab) buildTunnels() fluidui.Element {
	p := st.nui.palette
	data, _ := st.nui.app.LoadTunnels()

	hdr := fluidui.FlexRow(
		fluidui.Text(st.nui.T("tunnels.name")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
		fluidui.Text(st.nui.T("tunnels.modeCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(15)).NoShrink(),
		fluidui.Text(st.nui.T("tunnels.listenCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Grow(1),
		fluidui.Text(st.nui.T("tunnels.statusCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(12)).NoShrink(),
		fluidui.Text(st.nui.T("common.actions")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
	).Gap(12).Padding(11, 16, 11, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	states := map[string]session.TunnelStatus{}
	for _, state := range st.nui.app.ListTunnelStates() {
		states[state.ID] = state.Status
	}
	for _, tun := range data.Tunnels {
		status := states[tun.ID]
		label := "tunnels.statusStopped"
		switch status {
		case session.TunnelRunning:
			label = "tunnels.statusRunning"
		case session.TunnelError:
			label = "tunnels.statusError"
		case session.TunnelConnecting:
			label = "tunnels.statusConnecting"
		case session.TunnelReconnecting:
			label = "tunnels.statusReconnecting"
		}
		t := tun
		modeLabel := st.nui.T("tunnels.mode.local")
		switch t.Mode {
		case session.TunnelDynamic:
			modeLabel = st.nui.T("tunnels.mode.dynamic")
		case session.TunnelRemote:
			modeLabel = st.nui.T("tunnels.mode.remote")
		}
		listenStr := fmt.Sprintf(":%d", t.ListenPort)
		if t.ListenHost != "" && t.ListenHost != "127.0.0.1" {
			listenStr = fmt.Sprintf("%s:%d", t.ListenHost, t.ListenPort)
		}
		row := fluidui.FlexRow(
			fluidui.Text(t.Name).FontSize(13).Weight(500).Color(p.TextPrimary).Truncate(true).Width(fluidui.Percent(20)).NoShrink(),
			fluidui.Text(modeLabel).FontSize(13).Color(p.TextSecondary).Truncate(true).Width(fluidui.Percent(15)).NoShrink(),
			fluidui.Text(listenStr).FontSize(13).Color(p.TextPrimary).Truncate(true).Grow(1),
			fluidui.FlexColumn(
				fluidui.NewSwitch(fluidui.SwitchProps{
					Checked: status == session.TunnelRunning || status == session.TunnelConnecting || status == session.TunnelReconnecting,
					OnChange: func(v bool) {
						go func() {
							defer st.nui.post(st.nui.renderActiveTab)
							if v {
								if _, err := st.nui.app.StartTunnel(t.ID, "", ""); err != nil {
									st.nui.toast(t.Name, err.Error(), fluidui.Destructive)
								} else {
									st.nui.toast(t.Name, st.nui.T("tunnels.statusRunning"), fluidui.Default)
								}
							} else {
								if err := st.nui.app.StopTunnel(t.ID); err != nil {
									st.nui.toast(t.Name, err.Error(), fluidui.Destructive)
								} else {
									st.nui.toast(t.Name, st.nui.T("tunnels.statusStopped"), fluidui.Default)
								}
							}
						}()
					},
				}).ID("set-tun-sw-"+t.ID),
				fluidui.Text(st.nui.T(label)).FontSize(11).Color(p.TextMuted),
			).Gap(2).Width(fluidui.Px(110)).Align(fluidui.AlignStart).NoShrink(),
			fluidui.FlexRow(
				hoverIconBtn("set-tun-edit-"+t.ID, lucide.Pencil, 15, 28, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editTunnel(&t) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.confirmAction(st.nui.T("common.delete"), t.Name, func() {
							go func() {
								st.nui.storeWrite.Lock()
								defer st.nui.storeWrite.Unlock()
								cur, loadErr := st.nui.app.LoadTunnels()
								if loadErr != nil {
									st.nui.toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Tunnel
								for _, x := range cur.Tunnels {
									if x.ID != t.ID {
										kept = append(kept, x)
									}
								}
								cur.Tunnels = kept
								if err := st.nui.app.SaveTunnels(cur); err != nil {
									st.nui.toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.post(st.nui.renderActiveTab)
							}()
						})
					},
				}).ID("set-tun-del-"+t.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, attachHoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.tunnels")),
		fluidui.Text(st.nui.T("settings.tunnelsDesc")).FontSize(13).Color(p.TextMuted),
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("tunnels.addTunnel"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					st.showAddTunnelDialog()
				},
			}).ID("set-tun-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) showAddTunnelDialog() { st.editTunnel(nil) }
func (st *uiSettingsTab) editTunnel(editing *session.Tunnel) {
	nameProp := fluidui.NewProperty("")
	listenPortProp := fluidui.NewProperty("10808")
	targetHostProp := fluidui.NewProperty("127.0.0.1")
	targetPortProp := fluidui.NewProperty("3306")
	mode := string(session.TunnelDynamic)

	st.nui.mu.RLock()
	var sshOpts []fluidui.SelectOption
	for _, c := range st.nui.connections {
		if c.Type == "ssh" {
			sshOpts = append(sshOpts, fluidui.SelectOption{Value: c.ID, Label: c.Name})
		}
	}
	st.nui.mu.RUnlock()
	if len(sshOpts) == 0 {
		sshOpts = append(sshOpts, fluidui.SelectOption{Value: "__none__", Label: st.nui.T("companion.needSsh")})
	}
	sshConnID := sshOpts[0].Value

	var original session.Tunnel
	if editing != nil {
		original = *editing
		nameProp.Set(original.Name)
		listenPortProp.Set(strconv.Itoa(original.ListenPort))
		targetHostProp.Set(original.TargetHost)
		targetPortProp.Set(strconv.Itoa(original.TargetPort))
		mode = string(original.Mode)
		sshConnID = original.SSHConnID
	}
	saving := false
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("tunnels.name")}, fluidui.Input().ID("tun-new-name").BindValue(nameProp).Placeholder(st.nui.T("tunnels.namePlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("tunnels.modeCol")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: mode,
			Options: []fluidui.SelectOption{
				{Value: string(session.TunnelDynamic), Label: st.nui.T("tunnels.mode.dynamic")},
				{Value: string(session.TunnelLocal), Label: st.nui.T("tunnels.mode.local")},
				{Value: string(session.TunnelRemote), Label: st.nui.T("tunnels.mode.remote")},
			},
			OnChange: func(v string) { mode = v },
		}).ID("tun-new-mode").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: "SSH"}, fluidui.NewSelect(fluidui.SelectProps{
			Value:    sshConnID,
			Options:  sshOpts,
			OnChange: func(v string) { sshConnID = v },
		}).ID("tun-new-ssh").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("tunnels.listenCol")}, fluidui.Input().ID("tun-new-lport").BindValue(listenPortProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.host")}, fluidui.Input().ID("tun-new-thost").BindValue(targetHostProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("conn.port")}, fluidui.Input().ID("tun-new-tport").BindValue(targetPortProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Px(90)),
		).Gap(8).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			nm := strings.TrimSpace(nameProp.Get())
			lp, _ := strconv.Atoi(strings.TrimSpace(listenPortProp.Get()))
			tp, _ := strconv.Atoi(strings.TrimSpace(targetPortProp.Get()))
			if nm == "" || lp <= 0 || lp > 65535 || sshConnID == "" || (mode != string(session.TunnelDynamic) && (tp < 1 || tp > 65535 || strings.TrimSpace(targetHostProp.Get()) == "")) || sshConnID == "__none__" {
				return
			}
			if saving {
				return
			}
			next := original
			if editing == nil {
				next.ID = "tun-" + uuid.NewString()[:8]
			}
			next.Name = nm
			next.Mode = session.TunnelMode(mode)
			next.SSHConnID = sshConnID
			if editing == nil {
				next.ListenHost = "127.0.0.1"
			}
			next.ListenPort = lp
			next.TargetHost = strings.TrimSpace(targetHostProp.Get())
			next.TargetPort = tp
			saving = true
			st.saveRecord(func() error {
				cur, err := st.nui.app.LoadTunnels()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Tunnels = append(cur.Tunnels, next)
				} else if !replaceUnchanged(cur.Tunnels, original, next, func(v session.Tunnel) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.app.SaveTunnels(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("tunnels.addTunnel")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.showModal("add-tunnel", title, "", 480, body, footer)
}

func (st *uiSettingsTab) buildJDBCPlugins() fluidui.Element {
	p := st.nui.palette
	env := st.nui.app.JdbcGetEnv()
	plugins, _ := st.nui.app.JdbcGetPlugins()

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
							if err := st.nui.app.JdbcOpenPluginDir(); err != nil {
								st.nui.toast(st.nui.T("settings.jdbcPlugins"), err.Error(), fluidui.Destructive)
							}
						}()
					},
				}).ID("set-jdbc-opendir").Height(fluidui.Px(32)),
				fluidui.NewButton(st.nui.T("settings.jdbcReload"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					OnClick: func() { st.nui.renderActiveTab() },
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
						st.nui.confirmAction(st.nui.T("common.delete"), item.Name, func() {
							go func() {
								if err := st.nui.app.JdbcDeletePlugin(item.DBType); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.post(st.nui.renderActiveTab)
							}()
						})
					},
				}).ID("set-jdbc-del-"+item.DBType).Height(fluidui.Px(28)),
			).Width(fluidui.Percent(15)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, attachHoverReveal(row, nil, p.BgBase, p.BgHover, false))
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

func (st *uiSettingsTab) showAddJDBCPluginDialog() {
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
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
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
			st.nui.closeModal()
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
				if err := st.nui.app.JdbcSavePlugin(pl); err != nil {
					st.nui.toast(st.nui.T("settings.jdbcPlugins"), err.Error(), fluidui.Destructive)
					return
				}
				st.nui.toast(st.nui.T("settings.jdbcSaved"), nm, fluidui.Default)
				st.nui.post(st.nui.renderActiveTab)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.showModal("add-jdbc-plugin", st.nui.T("settings.jdbcAddPlugin"), "", 520, body, footer)
}

func (st *uiSettingsTab) buildAI() fluidui.Element {
	p := st.nui.palette
	s := &st.nui.settings
	cfg, _ := st.nui.app.LoadAIModels()

	budget := s.AI.ContextTokenBudget
	if budget <= 0 {
		budget = 96000
	}
	retryCount := 5
	if s.AI.RetryCount != nil {
		retryCount = *s.AI.RetryCount
	}
	retryInterval := 2
	if s.AI.RetryIntervalSeconds != nil {
		retryInterval = *s.AI.RetryIntervalSeconds
	}
	maxTurns := 20
	if s.AI.MaxTurns != nil {
		maxTurns = *s.AI.MaxTurns
	}
	msgStyle := s.AI.UserMessageStyle
	if msgStyle == "" {
		msgStyle = "plain"
	}
	sendKey := s.AI.SendKey
	if sendKey == "" {
		sendKey = "enter"
	}

	summaryVal := s.AI.SummaryModelID
	if summaryVal == "" {
		summaryVal = "__current__"
	}
	summaryOpts := []fluidui.SelectOption{{Value: "__current__", Label: st.nui.T("settings.summaryModelCurrent")}}
	for _, m := range cfg.Models {
		if m.ID != "" {
			summaryOpts = append(summaryOpts, fluidui.SelectOption{Value: m.ID, Label: m.Name})
		}
	}

	segBtn := func(id, label string, active bool, onClick func()) fluidui.Element {
		v := fluidui.Secondary
		if active {
			v = fluidui.Default
		}
		return fluidui.NewButton(label, fluidui.ButtonProps{
			Variant: v,
			OnClick: onClick,
		}).ID(id).Height(fluidui.Px(32)).Grow(1)
	}

	msgStyleSeg := fluidui.FlexRow(
		segBtn("set-ai-style-plain", st.nui.T("settings.userMessageStylePlain"), msgStyle == "plain", func() {
			s.AI.UserMessageStyle = "plain"
			st.nui.saveAndApplySettings()
		}),
		segBtn("set-ai-style-bubble", st.nui.T("settings.userMessageStyleBubble"), msgStyle == "bubble", func() {
			s.AI.UserMessageStyle = "bubble"
			st.nui.saveAndApplySettings()
		}),
	).Gap(4).Width(fluidui.Px(240)).NoShrink()

	sendKeySeg := fluidui.FlexRow(
		segBtn("set-ai-send-enter", st.nui.T("settings.sendKeyEnter"), sendKey == "enter", func() {
			s.AI.SendKey = "enter"
			st.nui.saveAndApplySettings()
		}),
		segBtn("set-ai-send-ctrl", st.nui.T("settings.sendKeyCtrlEnter"), sendKey == "ctrl-enter", func() {
			s.AI.SendKey = "ctrl-enter"
			st.nui.saveAndApplySettings()
		}),
	).Gap(4).Width(fluidui.Px(240)).NoShrink()

	prefsCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.autoCompact"), st.nui.T("settings.autoCompactDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.AI.AutoCompact == nil || *s.AI.AutoCompact,
				OnChange: func(v bool) {
					val := v
					s.AI.AutoCompact = &val
					st.nui.saveAndApplySettings()
				},
			}).ID("set-ai-autocompact"),
		),
		st.settingRow(st.nui.T("settings.contextTokenBudget"), st.nui.T("settings.contextTokenBudgetDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(budget),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 4000 {
						s.AI.ContextTokenBudget = n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-ai-budget").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.summaryModel"), st.nui.T("settings.summaryModelDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   summaryVal,
				Options: summaryOpts,
				OnChange: func(v string) {
					if v == "__current__" {
						s.AI.SummaryModelID = ""
					} else {
						s.AI.SummaryModelID = v
					}
					st.nui.saveAndApplySettings()
				},
			}).ID("set-ai-summary-model").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.aiRetryCount"), st.nui.T("settings.aiRetryDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(retryCount),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n <= 20 {
						s.AI.RetryCount = &n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-ai-retry").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.aiRetryInterval"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(retryInterval),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 60 {
						s.AI.RetryIntervalSeconds = &n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-ai-retry-interval").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.maxTurns"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(maxTurns),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n <= 200 {
						s.AI.MaxTurns = &n
						st.nui.saveAndApplySettings()
					}
				},
			}).ID("set-ai-max-turns").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.userMessageStyle"), st.nui.T("settings.userMessageStyleDesc"), msgStyleSeg),
		st.settingRow(st.nui.T("settings.sendKey"), st.nui.T("settings.sendKeyDesc"), sendKeySeg),
	)

	// Model List Card matching Screenshot 8
	var modelRows []fluidui.Element
	modelRows = append(modelRows, fluidui.FlexRow(
		fluidui.Text(st.nui.T("settings.modelListDesc")).FontSize(13).Color(p.TextMuted).Grow(1),
		fluidui.NewButton("+ "+st.nui.T("settings.addModel"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() { st.showAddAIModelDialog() },
		}).ID("set-ai-add-model").Height(fluidui.Px(30)),
	).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

	if len(cfg.Models) == 0 {
		modelRows = append(modelRows, fluidui.Text(st.nui.T("db.noData")).FontSize(13).Color(p.TextMuted).Padding(18, 20, 18, 20))
	} else {
		for _, m := range cfg.Models {
			model := m
			enabled := model.Enabled == nil || *model.Enabled
			sub := model.Model
			if model.BaseURL != "" {
				sub = model.Model + " @ " + model.BaseURL
			}
			row := fluidui.FlexRow(
				fluidui.FlexColumn(
					fluidui.FlexRow(
						fluidui.NewIcon(lucide.Bot, fluidui.IconOptions{Color: p.TextSecondary}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
						fluidui.Text(model.Name).FontSize(14).Weight(600).Color(p.TextPrimary).Truncate(true),
					).Gap(8).Align(fluidui.AlignCenter),
					fluidui.Text(sub).FontSize(12).Color(p.TextMuted).Truncate(true),
				).Gap(3).Grow(1).ClipContent(true),
				fluidui.NewSwitch(fluidui.SwitchProps{
					Checked: enabled,
					OnChange: func(v bool) {
						go func() {
							st.nui.storeWrite.Lock()
							defer st.nui.storeWrite.Unlock()
							cur, err := st.nui.app.LoadAIModels()
							if err != nil {
								return
							}
							for i := range cur.Models {
								if cur.Models[i].ID == model.ID {
									val := v
									cur.Models[i].Enabled = &val
									break
								}
							}
							if err := st.nui.app.SaveAIModels(cur); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.post(func() {
								st.nui.renderActiveTab()
								st.nui.renderRightDock()
							})
						}()
					},
				}).ID("set-ai-en-"+model.ID),
				hoverIconBtn("set-ai-edit-"+model.ID, lucide.Pencil, 15, 28, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editAIModel(&model) }),
				hoverIconBtn("set-ai-dup-"+model.ID, lucide.Copy, 15, 28, p.TextMuted, p.TextPrimary, st.nui.T("sidebar.duplicate"), func() {
					go func() {
						st.nui.storeWrite.Lock()
						defer st.nui.storeWrite.Unlock()
						cur, err := st.nui.app.LoadAIModels()
						if err != nil {
							return
						}
						dup := model
						dup.ID = uuid.NewString()
						dup.Name = model.Name + " (copy)"
						cur.Models = append(cur.Models, dup)
						if err := st.nui.app.SaveAIModels(cur); err != nil {
							st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							return
						}
						st.nui.post(func() {
							st.nui.renderActiveTab()
							st.nui.renderRightDock()
						})
					}()
				}),
				hoverIconBtn("set-ai-del-"+model.ID, lucide.Trash, 15, 28, p.Error, p.Error, st.nui.T("common.delete"), func() {
					st.nui.confirmAction(st.nui.T("common.delete"), model.Name, func() {
						go func() {
							st.nui.storeWrite.Lock()
							defer st.nui.storeWrite.Unlock()
							cur, err := st.nui.app.LoadAIModels()
							if err != nil {
								return
							}
							var kept []store.AIModelConfig
							for _, item := range cur.Models {
								if item.ID != model.ID {
									kept = append(kept, item)
								}
							}
							cur.Models = kept
							if err := st.nui.app.SaveAIModels(cur); err != nil {
								st.nui.toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.post(func() {
								st.nui.renderActiveTab()
								st.nui.renderRightDock()
							})
						}()
					})
				}),
			).Gap(10).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
			modelRows = append(modelRows, attachHoverReveal(row, nil, p.BgElevated, p.BgHover, false))
		}
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.ai")),
		prefsCard,
		st.settingSectionHeading(st.nui.T("settings.modelList")),
		st.settingGroup(modelRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) showAddAIModelDialog() { st.editAIModel(nil) }
func (st *uiSettingsTab) editAIModel(editing *store.AIModelConfig) {
	nameProp := fluidui.NewProperty("")
	urlProp := fluidui.NewProperty("https://api.openai.com/v1")
	modelProp := fluidui.NewProperty("")
	keyProp := fluidui.NewProperty("")
	proto := "openai"
	var original store.AIModelConfig
	if editing != nil {
		original = *editing
		nameProp.Set(original.Name)
		urlProp.Set(original.BaseURL)
		modelProp.Set(original.Model)
		keyProp.Set(original.APIKey)
		proto = original.Protocol
	}
	saving := false
	keyInput := fluidui.Input().ID("ai-new-key").BindValue(keyProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))
	keyInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelName")}, fluidui.Input().ID("ai-new-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelProtocol")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: proto,
			Options: []fluidui.SelectOption{
				{Value: "openai", Label: "OpenAI Compatible"},
				{Value: "anthropic", Label: "Anthropic"},
				{Value: "gemini", Label: "Gemini"},
			},
			OnChange: func(v string) { proto = v },
		}).ID("ai-new-proto").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelBaseURL")}, fluidui.Input().ID("ai-new-url").BindValue(urlProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelModel")}, fluidui.Input().ID("ai-new-model").BindValue(modelProp).Placeholder(st.nui.T("settings.modelModelPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelApiKey")}, keyInput).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			mod := strings.TrimSpace(modelProp.Get())
			if name == "" || mod == "" {
				return
			}
			if saving {
				return
			}
			next := original
			if editing == nil {
				next.ID = uuid.NewString()
			}
			next.Name = name
			next.Protocol = proto
			next.BaseURL = strings.TrimSpace(urlProp.Get())
			if next.Model != mod && len(next.Models) > 0 {
				next.Models = append([]string(nil), next.Models...)
				next.Models[0] = mod
			}
			next.Model = mod
			next.APIKey = keyProp.Get()
			saving = true
			st.saveRecord(func() error {
				cur, err := st.nui.app.LoadAIModels()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Models = append(cur.Models, next)
				} else if !replaceUnchanged(cur.Models, original, next, func(v store.AIModelConfig) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.app.SaveAIModels(cur)
			}, func() { saving = false }, true)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addModel")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.showModal("add-ai-model", title, "", 460, body, footer)
}

func (st *uiSettingsTab) buildMCPClient() fluidui.Element {
	p := st.nui.palette
	clients, err := st.nui.app.ListMCPClients()
	if err != nil {
		return fluidui.Text(err.Error())
	}
	var cardRows []fluidui.Element
	if len(clients) == 0 {
		cardRows = append(cardRows, fluidui.Text(st.nui.T("settings.mcpClientSectionDesc")).FontSize(13).Color(p.TextMuted).Padding(18, 20, 18, 20))
	} else {
		for _, cl := range clients {
			c := cl
			row := fluidui.FlexRow(
				fluidui.NewIcon(lucide.Plug, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
				fluidui.FlexColumn(
					fluidui.Text(c.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
					fluidui.Text(c.Transport).FontSize(12).Color(p.TextMuted).Truncate(true),
				).Gap(2).Grow(1).ClipContent(true),
				fluidui.NewButton(st.nui.T("common.edit"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { st.mcpEditor(c) }}).ID("mcpc-edit-"+c.Name),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.confirmAction(st.nui.T("settings.mcpClientRemove"), c.Name, func() {
							go func() {
								st.nui.storeWrite.Lock()
								defer st.nui.storeWrite.Unlock()
								if err := st.nui.app.RemoveMCPClient(c.Name); err != nil {
									st.nui.toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.post(st.nui.renderActiveTab)
							}()
						})
					},
				}).ID("set-mcpc-del-"+c.Name).Height(fluidui.Px(28)).NoShrink(),
			).Gap(12).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
			cardRows = append(cardRows, attachHoverReveal(row, nil, p.BgElevated, p.BgHover, false))
		}
	}
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.mcpClientSection")),
		fluidui.NewButton(st.nui.T("settings.mcpClientAddButton"), fluidui.ButtonProps{OnClick: func() { st.mcpEditor(store.MCPClientConfig{Transport: store.MCPTransportStdio}) }}).ID("mcpc-add"),
		st.settingGroup(cardRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) buildMCP() fluidui.Element {
	p := st.nui.palette
	cfg := st.nui.app.mcpSettings()
	status := st.nui.app.GetMCPStatus()
	tokens, _ := st.nui.app.ListMCPTokens()

	port := cfg.Port
	if port <= 0 {
		port = 18339
	}
	maxConc := cfg.MaxConcurrentCommands
	if maxConc <= 0 {
		maxConc = 4
	}
	policy := cfg.Policy
	if policy == "" {
		policy = "confirm_write"
	}
	execMode := cfg.ExecMode
	if execMode == "" {
		execMode = "background"
	}

	saveMCP := func(next store.MCPSettings) {
		go func() {
			if st.nui.app.localStateStore == nil {
				return
			}
			ls, err := st.nui.app.localStateStore.Load()
			if err != nil {
				ls = store.LocalState{}
			}
			ls.MCP = &next
			if err := st.nui.app.SaveLocalState(ls); err != nil {
				st.nui.toast(st.nui.T("settings.mcpSection"), err.Error(), fluidui.Destructive)
				return
			}
			st.nui.post(st.nui.renderActiveTab)
		}()
	}

	statusStr := st.nui.T("settings.mcpNotRunning")
	if status.Running {
		statusStr = st.nui.T("settings.mcpRunningOn", "host", status.BindHost, "port", strconv.Itoa(status.Port))
	}

	mcpCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.mcpEnabled"), st.nui.T("settings.mcpEnabledDesc")+" ("+statusStr+")",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.Enabled,
				OnChange: func(v bool) {
					next := cfg
					next.Enabled = v
					saveMCP(next)
				},
			}).ID("set-mcp-enabled"),
		),
		st.settingRow(st.nui.T("settings.mcpPort"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(port),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 && n < 65536 {
						next := cfg
						next.Port = n
						saveMCP(next)
					}
				},
			}).ID("set-mcp-port").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpAllowRemote"), st.nui.T("settings.mcpAllowRemoteDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.AllowRemote,
				OnChange: func(v bool) {
					next := cfg
					next.AllowRemote = v
					saveMCP(next)
				},
			}).ID("set-mcp-remote"),
		),
		st.settingRow(st.nui.T("settings.mcpExecMode"), st.nui.T("settings.mcpExecModeDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: execMode,
				Options: []fluidui.SelectOption{
					{Value: "background", Label: st.nui.T("settings.mcpExecModeBackground")},
					{Value: "foreground", Label: st.nui.T("settings.mcpExecModeForeground")},
				},
				OnChange: func(v string) {
					next := cfg
					next.ExecMode = v
					saveMCP(next)
				},
			}).ID("set-mcp-execmode").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpPolicy"), st.nui.T("settings.mcpPolicyDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: policy,
				Options: []fluidui.SelectOption{
					{Value: "confirm_all", Label: st.nui.T("ai.confirmAll")},
					{Value: "confirm_write", Label: st.nui.T("ai.confirmWrite")},
					{Value: "confirm_dangerous", Label: st.nui.T("ai.confirmDangerous")},
					{Value: "bypass", Label: st.nui.T("ai.bypass")},
				},
				OnChange: func(v string) {
					next := cfg
					next.Policy = v
					saveMCP(next)
				},
			}).ID("set-mcp-policy").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpMaxConcurrentCommands"), st.nui.T("settings.mcpMaxConcurrentCommandsDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(maxConc),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 64 {
						next := cfg
						next.MaxConcurrentCommands = n
						saveMCP(next)
					}
				},
			}).ID("set-mcp-conc").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpFocusNewTab"), st.nui.T("settings.mcpFocusNewTabDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.FocusNewTab,
				OnChange: func(v bool) {
					next := cfg
					next.FocusNewTab = v
					saveMCP(next)
				},
			}).ID("set-mcp-focus-tab"),
		),
		st.settingRow(st.nui.T("settings.mcpFocusOnApproval"), st.nui.T("settings.mcpFocusOnApprovalDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.IsFocusOnApproval(),
				OnChange: func(v bool) {
					next := cfg
					val := v
					next.FocusOnApproval = &val
					saveMCP(next)
				},
			}).ID("set-mcp-focus-approval"),
		),
	)

	// 1:1 SettingsTab.vue 客户端令牌区：内联 令牌名称 + 权限范围 + 生成令牌 -> 弹出一次性令牌与客户端接入命令向导
	tokNameProp := fluidui.NewProperty("")
	tokScope := "full"
	var tokRows []fluidui.Element
	tokRows = append(tokRows, fluidui.FlexRow(
		fluidui.Text(st.nui.T("settings.mcpGenerateToken")).FontSize(14).Weight(500).Color(p.TextPrimary).Grow(1),
		fluidui.Input().ID("set-mcp-tok-name").BindValue(tokNameProp).Placeholder(st.nui.T("settings.mcpTokenName")).Width(fluidui.Px(160)).Height(fluidui.Px(34)),
		fluidui.NewSelect(fluidui.SelectProps{
			Value: tokScope,
			Options: []fluidui.SelectOption{
				{Value: "full", Label: st.nui.T("settings.mcpTokenScopeFull")},
				{Value: "read", Label: st.nui.T("settings.mcpTokenScopeRead")},
			},
			OnChange: func(v string) { tokScope = v },
		}).ID("set-mcp-tok-scope").Width(fluidui.Px(130)).Height(fluidui.Px(34)),
		fluidui.NewButton(st.nui.T("settings.mcpGenerateToken"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				name := strings.TrimSpace(tokNameProp.Get())
				if name == "" {
					name = "client-" + uuid.NewString()[:6]
				}
				scope := tokScope
				activePort := status.Port
				if activePort <= 0 {
					activePort = port
				}
				go func() {
					tok, err := st.nui.app.GenerateMCPTokenWithScope(name, scope)
					if err != nil {
						st.nui.toast(st.nui.T("settings.mcpGenerateToken"), err.Error(), fluidui.Destructive)
						return
					}
					st.nui.post(func() {
						st.nui.renderActiveTab()
						st.showMCPTokenSetupDialog(name, tok, activePort)
					})
				}()
			},
		}).ID("set-mcp-gen-token").Height(fluidui.Px(34)),
	).Gap(10).Padding(15, 20, 15, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

	for _, tk := range tokens {
		tok := tk
		var nameParts []fluidui.Element
		nameParts = append(nameParts,
			fluidui.NewIcon(lucide.KeyRound, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
			fluidui.Text(tok.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
		)
		if tok.Scope == "read" {
			nameParts = append(nameParts,
				fluidui.FlexRow(fluidui.Text(st.nui.T("settings.mcpTokenScopeRead")).FontSize(11).Color(p.TextSecondary)).
					Padding(2, 8, 2, 8).Radius(4).Background(fluidui.Solid(p.BgBase)).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink(),
			)
		}
		row := fluidui.FlexRow(
			fluidui.FlexRow(nameParts...).Gap(8).Align(fluidui.AlignCenter).Grow(1).ClipContent(true),
			hoverIconBtn("set-mcp-rev-"+tok.Name, lucide.Trash, 15, 28, p.Error, p.Error, st.nui.T("settings.mcpRevoke"), func() {
				st.nui.confirmAction(st.nui.T("settings.mcpRevoke"), tok.Name, func() {
					go func() {
						if err := st.nui.app.RevokeMCPToken(tok.Name); err != nil {
							st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							return
						}
						st.nui.post(st.nui.renderActiveTab)
					}()
				})
			}),
		).Gap(12).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
		tokRows = append(tokRows, attachHoverReveal(row, nil, p.BgElevated, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.mcpSection")),
		fluidui.Text(st.nui.T("settings.mcpSectionDesc")).FontSize(13).Color(p.TextMuted),
		mcpCard,
		st.settingSectionHeading(st.nui.T("settings.mcpClientTokens")),
		fluidui.Text(st.nui.T("settings.mcpTokensDesc")).FontSize(13).Color(p.TextMuted),
		st.settingGroup(tokRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *uiSettingsTab) showMCPTokenSetupDialog(name, token string, port int) {
	p := st.nui.palette
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	claudeCmd := fmt.Sprintf(`claude mcp add --transport http uniterm %s --header "Authorization: Bearer %s"`, endpoint, token)
	codexCmd := fmt.Sprintf(`codex mcp add uniterm --url %s --bearer-token-env-var UNITERM_MCP_TOKEN`, endpoint)

	copySnippet := func(id, title, code string) fluidui.Element {
		prop := fluidui.NewProperty(code)
		return fluidui.FlexColumn(
			fluidui.FlexRow(
				fluidui.Text(title).FontSize(12).Weight(600).Color(p.TextSecondary).Grow(1),
				fluidui.NewButton(st.nui.T("common.copy"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					Icons:   fluidui.IconSlots{Leading: lucide.Copy, Options: fluidui.IconOptions{}},
					OnClick: func() {
						if st.nui.w3app != nil {
							st.nui.w3app.Clipboard.SetText(code)
							st.nui.toast(st.nui.T("tools.copied"), title, fluidui.Default)
						}
					},
				}).ID(id+"-copy").Height(fluidui.Px(26)),
			).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)),
			fluidui.Input().ID(id).BindValue(prop).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Gap(4).Width(fluidui.Percent(100))
	}

	body := fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.mcpTokenOnce")).FontSize(12).Color(p.Warning),
		copySnippet("mcp-setup-tok", name, token),
		fluidui.Text(st.nui.T("settings.mcpConnectCmds")).FontSize(13).Weight(600).Color(p.TextPrimary).Padding(8, 0, 0, 0),
		fluidui.Text(st.nui.T("settings.mcpConnectCmdsDesc")).FontSize(12).Color(p.TextMuted),
		copySnippet("mcp-setup-claude", "Claude Code", claudeCmd),
		copySnippet("mcp-setup-codex", "Codex CLI", codexCmd),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.close"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: st.nui.closeModal,
		}).ID("mcp-setup-close"),
	).Width(fluidui.Percent(100))

	st.nui.showModal("dlg-mcp-setup", st.nui.T("settings.mcpClientTokens"), endpoint, 560, body, footer)
}

func (st *uiSettingsTab) buildSync() fluidui.Element {
	p := st.nui.palette
	cfg, _ := st.nui.app.SyncGetConfig()
	statusProp := fluidui.NewProperty("")

	repoConfigured := strings.TrimSpace(cfg.RepoURL) != "" || strings.TrimSpace(cfg.Remote.Server) != ""

	var repoBody fluidui.Element
	if st.nui.app.syncService == nil {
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
							res, err := st.nui.app.SyncNow()
							if err != nil {
								st.nui.post(func() { statusProp.Set(st.nui.T("settings.syncFailed") + ": " + err.Error()) })
							} else if res != nil {
								st.nui.post(func() { statusProp.Set(st.nui.T("settings.syncSuccess")) })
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
							if err := st.nui.app.SyncTestConnection(); err != nil {
								st.nui.post(func() { statusProp.Set(st.nui.T("settings.testFailed") + ": " + err.Error()) })
							} else {
								st.nui.post(func() { statusProp.Set(st.nui.T("settings.testSuccess")) })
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

func (st *uiSettingsTab) showAddSyncRepoDialog() {
	urlProp := fluidui.NewProperty("")
	userProp := fluidui.NewProperty("")
	tokenProp := fluidui.NewProperty("")
	passProp := fluidui.NewProperty("")

	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.syncRepoUrl")}, fluidui.Input().ID("sync-new-url").BindValue(urlProp).Placeholder("https://github.com/user/repo.git").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.syncUsername")}, fluidui.Input().ID("sync-new-user").BindValue(userProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: "Token"}, passwordInput("sync-new-token", tokenProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("encrypt.password")}, passwordInput("sync-new-pass", passProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			u := strings.TrimSpace(urlProp.Get())
			if u == "" {
				return
			}
			st.nui.closeModal()
			go func() {
				if _, err := st.nui.app.SyncConfigureRepo(u, strings.TrimSpace(userProp.Get()), tokenProp.Get(), passProp.Get()); err != nil {
					st.nui.toast(st.nui.T("settings.sync"), err.Error(), fluidui.Destructive)
					return
				}
				st.nui.toast(st.nui.T("settings.sync"), st.nui.T("sync.result.configured"), fluidui.Default)
				st.nui.post(st.nui.renderActiveTab)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.showModal("add-sync-repo", st.nui.T("settings.syncAddRepo"), "", 460, body, footer)
}

func (st *uiSettingsTab) buildAbout() fluidui.Element {
	p := st.nui.palette
	s := &st.nui.settings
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
			fluidui.Text(Version).FontSize(13).Weight(600).Color(p.TextSecondary),
		),
		st.settingRow(st.nui.T("settings.autoCheckUpdate"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.AutoCheckUpdate == nil || *s.AutoCheckUpdate,
				OnChange: func(v bool) {
					val := v
					s.AutoCheckUpdate = &val
					st.nui.saveAndApplySettings()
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
					st.nui.saveAndApplySettings()
				},
			}).ID("set-update-source").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.checkUpdate"), "",
			fluidui.NewButton(st.nui.T("settings.checkUpdate"), fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: st.nui.showCheckUpdateDialog,
			}).ID("set-check-update").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
	)
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.about")),
		infoCard,
	).Gap(14).Width(fluidui.Percent(100))
}

// Reject stale editors, including records removed or changed by another window.
func replaceUnchanged[T any](records []T, original, next T, id func(T) string) bool {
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

func (st *uiSettingsTab) saveRecord(write func() error, finish func(), refreshAI bool) {
	n := st.nui
	token := n.modalGeneration
	go func() {
		n.storeWrite.Lock()
		err := write()
		n.storeWrite.Unlock()
		n.post(func() {
			finish()
			if err != nil {
				n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
				return
			}
			if token == n.modalGeneration && n.activeDialogID != "" {
				n.closeModal()
			}
			n.renderActiveTab()
			if refreshAI {
				n.renderRightDock()
			}
		})
	}()
}

func (st *uiSettingsTab) previewNotice() string {
	if strings.HasPrefix(st.nui.settings.Language, "zh") {
		return "当前版本仅供查看。请在原版中更改这些设置。"
	}
	return "Read-only in this version. Use the original app to change these settings."
}
