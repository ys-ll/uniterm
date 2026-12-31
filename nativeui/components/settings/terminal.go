//go:build fluidui && !server && !android

package settings

import (
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (st *Tab) buildTerminal() fluidui.Element {
	s := &st.nui.Settings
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

	timestampFormat := s.Terminal.TimestampFormat
	if timestampFormat == "" {
		timestampFormat = "HH:mm:ss"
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-theme").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.fontSize"), st.nui.T("settings.fontSizeDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(fontSize),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 8 && n <= 40 {
						s.Terminal.FontSize = n
						st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-cursor").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.cursorBlink"), st.nui.T("settings.cursorBlinkDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.CursorBlink == nil || *s.Terminal.CursorBlink,
				OnChange: func(v bool) {
					val := v
					s.Terminal.CursorBlink = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-blink"),
		),
		st.settingRow(st.nui.T("settings.maxHistory"), st.nui.T("settings.maxHistoryDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(scrollback),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 100 {
						s.Terminal.MaxHistoryLines = n
						st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-linenum"),
		),
		st.settingRow(st.nui.T("settings.showTimestamps"), st.nui.T("settings.showTimestampsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.ShowTimestamps != nil && *s.Terminal.ShowTimestamps,
				OnChange: func(v bool) {
					val := v
					s.Terminal.ShowTimestamps = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-timestamps"),
		),
		st.settingRow(st.nui.T("settings.timestampFormat"), "",
			fluidui.NewSelect(fluidui.SelectProps{
				Value: timestampFormat,
				Options: []fluidui.SelectOption{
					{Value: "HH:mm:ss", Label: st.nui.T("settings.timestampFormatTime") + " (HH:mm:ss)"},
					{Value: "HH:mm:ss.SSS", Label: st.nui.T("settings.timestampFormatTimeMs") + " (HH:mm:ss.SSS)"},
					{Value: "YYYY-MM-DD HH:mm:ss", Label: st.nui.T("settings.timestampFormatDateTime") + " (YYYY-MM-DD HH:mm:ss)"},
				},
				OnChange: func(v string) { s.Terminal.TimestampFormat = v; st.nui.SaveAndApplySettings() },
			}).ID("set-term-timestamp-format").Width(fluidui.Px(260)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.highlightEnable"), st.nui.T("settings.highlightDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.HighlightEnabled == nil || *s.Terminal.HighlightEnabled,
				OnChange: func(v bool) {
					val := v
					s.Terminal.HighlightEnabled = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-highlight"),
		),
		st.settingRow(st.nui.T("settings.ctrlWheelZoom"), st.nui.T("settings.ctrlWheelZoomDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.CtrlWheelZoom == nil || *s.Terminal.CtrlWheelZoom,
				OnChange: func(v bool) {
					val := v
					s.Terminal.CtrlWheelZoom = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-wheelzoom"),
		),
		st.settingRow(st.nui.T("settings.passwordPromptOffer"), st.nui.T("settings.passwordPromptOfferDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.PasswordPromptOffer == nil || *s.Terminal.PasswordPromptOffer,
				OnChange: func(v bool) {
					val := v
					s.Terminal.PasswordPromptOffer = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-passprompt"),
		),
		st.settingRow(st.nui.T("settings.clearToScrollback"), st.nui.T("settings.clearToScrollbackDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.ClearToScrollback == nil || *s.Terminal.ClearToScrollback,
				OnChange: func(v bool) {
					val := v
					s.Terminal.ClearToScrollback = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-clearscroll"),
		),
		st.settingRow(st.nui.T("settings.smartCompletion"), st.nui.T("settings.smartCompletionDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SmartCompletion == nil || *s.Terminal.SmartCompletion,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SmartCompletion = &val
					st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-multiline").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
	)

	logCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.sessionLogDir"), st.nui.T("settings.sessionLogDirDesc", "path", st.nui.App.DefaultSessionLogDir()),
			fluidui.NewInput(fluidui.InputProps{
				Value:       s.Terminal.SessionLogDir,
				Placeholder: st.nui.App.DefaultSessionLogDir(),
				OnCommit: func(v string) {
					s.Terminal.SessionLogDir = strings.TrimSpace(v)
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-logdir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.sessionLogAutoStart"), st.nui.T("settings.sessionLogAutoStartDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SessionLogAutoStart != nil && *s.Terminal.SessionLogAutoStart,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SessionLogAutoStart = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-term-logauto"),
		),
		st.settingRow(st.nui.T("settings.sessionLogTimestamps"), st.nui.T("settings.sessionLogTimestampsDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.Terminal.SessionLogTimestamps != nil && *s.Terminal.SessionLogTimestamps,
				OnChange: func(v bool) {
					val := v
					s.Terminal.SessionLogTimestamps = &val
					st.nui.SaveAndApplySettings()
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
