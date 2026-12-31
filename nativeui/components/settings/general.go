//go:build fluidui && !server && !android

package settings

import (
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/i18n"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func (st *Tab) buildGeneral() fluidui.Element {
	p := st.nui.Palette
	s := &st.nui.Settings

	// Load local-only state (systemTitleBar, backgroundEnabled, etc.)
	var ls store.LocalState
	if st.nui.App != nil && st.nui.App.LocalState() != nil {
		if loaded, err := st.nui.App.LocalState().Load(); err == nil {
			ls = loaded
		}
	}
	saveLocal := func(mutate func(*store.LocalState)) {
		go func() {
			if st.nui.App == nil || st.nui.App.LocalState() == nil {
				return
			}
			st.nui.StoreWrite.Lock()
			defer st.nui.StoreWrite.Unlock()
			cur, err := st.nui.App.LocalState().Load()
			if err != nil {
				st.nui.Toast(st.nui.T("common.save"), err.Error(), fluidui.Destructive)
				return
			}
			mutate(&cur)
			if err := st.nui.App.SaveLocalState(cur); err != nil {
				st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
				return
			}
			st.nui.Post(st.nui.RenderActiveTab)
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
	for _, l := range i18n.SupportedLocales {
		langOpts = append(langOpts, fluidui.SelectOption{Value: l.Code, Label: l.Label})
	}
	uiFontSize := components.InterfaceSize(s.UiFontSize)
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
	for i, ap := range uitheme.AccentPresets {
		preset := ap
		active := curAccent == preset.ID
		var inner []fluidui.Element
		if active {
			inner = append(inner, fluidui.NewIcon(lucide.Check, fluidui.IconOptions{Color: uitheme.NRGBA(0xffffff)}).Width(fluidui.Px(12)).Height(fluidui.Px(12)))
		}
		dot := components.Clickable(
			fluidui.FlexRow(inner...).
				ID("set-swatch-"+preset.ID).
				Width(fluidui.Px(24)).Height(fluidui.Px(24)).
				Radius(12).
				Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
				Background(fluidui.Solid(uitheme.NRGBA(preset.DarkHex))).
				NoShrink(),
			func() {
				s.ThemeColorPreset = preset.ID
				st.nui.SaveAndApplySettings()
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
				st.nui.SaveAndApplySettings()
			}
		}}).ID("set-uifont-dec").Size(st.nui.Metrics().Px(28), st.nui.Metrics().Px(28)),
		fluidui.FlexRow(fluidui.Text(strconv.Itoa(uiFontSize)).FontSize(14).Weight(600).Color(p.TextPrimary)).Justify(fluidui.JustifyCenter).Grow(1),
		fluidui.NewButton("+", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() {
			if uiFontSize < 18 {
				v := uiFontSize + 1
				s.UiFontSize = &v
				st.nui.SaveAndApplySettings()
			}
		}}).ID("set-uifont-inc").Size(st.nui.Metrics().Px(28), st.nui.Metrics().Px(28)),
	).Gap(6).Width(fluidui.Px(240)).Align(fluidui.AlignCenter).NoShrink()

	// Control Radius & Panel Radius sliders (0..12 step 2)
	ctrlRadCtrl := fluidui.FlexRow(
		fluidui.NewSlider(fluidui.SliderProps{
			Value: float64(ctrlRadius), Min: 0, Max: 12, Step: 2,
			OnCommit: func(v float64) {
				iv := int(v)
				s.UiControlRadius = &iv
				st.nui.SaveAndApplySettings()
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
				st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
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
					st.nui.I18n.SetLanguage(v)
					st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-ui-font").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.uiFontFallback"), st.nui.T("settings.uiFontFallbackDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: uiFallbackStr, Placeholder: st.nui.T("settings.fontNone"),
				OnCommit: func(v string) {
					val := strings.TrimSpace(v)
					s.UiFallbackFont = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-ui-fallback-font").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.uiMonoFontFamily"), st.nui.T("settings.uiMonoFontDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: uiMonoStr, Placeholder: st.nui.T("settings.uiFontDefault"),
				OnCommit: func(v string) {
					val := strings.TrimSpace(v)
					s.UiMonoFontFamily = &val
					st.nui.SaveAndApplySettings()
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
		tabClosePos = "auto"
	}
	layout := st.nui.PanelToggleLayout
	if layout == "" {
		layout = "right"
	}
	tabsCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.panelToggleLayout"), st.nui.T("settings.panelToggleLayoutDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: layout,
				Options: []fluidui.SelectOption{
					{Value: "right", Label: st.nui.T("sidebar.togglesAllRight")},
					{Value: "split", Label: st.nui.T("sidebar.togglesSplit")},
				},
				OnChange: st.nui.SetPanelToggleLayout,
			}).ID("set-panel-toggles").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.tabCloseButton"), st.nui.T("settings.tabCloseButtonDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: tabClosePos,
				Options: []fluidui.SelectOption{
					{Value: "auto", Label: st.nui.T("settings.tabCloseButtonAuto")},
					{Value: "left", Label: st.nui.T("settings.tabCloseButtonLeft")},
					{Value: "right", Label: st.nui.T("settings.tabCloseButtonRight")},
				},
				OnChange: func(v string) {
					s.TabCloseButton = v
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-tab-close-pos").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.closeTabPrompt"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseTabPrompt == nil || *s.CloseTabPrompt,
				OnChange: func(v bool) {
					val := v
					s.CloseTabPrompt = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-close-tab-prompt"),
		),
		st.settingRow(st.nui.T("settings.closeAppPrompt"), "",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseAppPrompt == nil || *s.CloseAppPrompt,
				OnChange: func(v bool) {
					val := v
					s.CloseAppPrompt = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-close-app-prompt"),
		),
		st.settingRow(st.nui.T("settings.showTabShortcutHints"), st.nui.T("settings.showTabShortcutHintsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.ShowTabShortcutHints == nil || *s.ShowTabShortcutHints,
				OnChange: func(v bool) {
					val := v
					s.ShowTabShortcutHints = &val
					st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-newtab-action").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.restoreTabsPrompt"), st.nui.T("settings.restoreTabsPromptDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.RestoreTabsPrompt == nil || *s.RestoreTabsPrompt,
				OnChange: func(v bool) {
					val := v
					s.RestoreTabsPrompt = &val
					st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-show-tray"),
		),
		st.settingRow(st.nui.T("settings.minimizeToTray"), st.nui.T("settings.minimizeToTrayDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.MinimizeToTray != nil && *s.MinimizeToTray,
				OnChange: func(v bool) {
					val := v
					s.MinimizeToTray = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-min-tray"),
		),
		st.settingRow(st.nui.T("settings.closeToTray"), st.nui.T("settings.closeToTrayDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.CloseToTray,
				OnChange: func(v bool) {
					s.CloseToTray = v
					st.nui.SaveAndApplySettings()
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
