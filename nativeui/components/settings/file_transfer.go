//go:build fluidui && !server && !android

package settings

import (
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func (st *Tab) buildFileTransfer() fluidui.Element {
	s := &st.nui.Settings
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-sftp-dir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.zmodemDownloadDir"), st.nui.T("settings.zmodemDownloadDirDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value:       s.Terminal.ZmodemDownloadDir,
				Placeholder: st.nui.T("settings.zmodemDownloadDirPlaceholder"),
				OnCommit: func(v string) {
					s.Terminal.ZmodemDownloadDir = strings.TrimSpace(v)
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-zmodem-dir").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.zmodemIdleTimeoutSec"), st.nui.T("settings.zmodemIdleTimeoutSecDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(timeout),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 5 && n <= 600 {
						s.Terminal.ZmodemIdleTimeoutSec = n
						st.nui.SaveAndApplySettings()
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
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-follow-term-path"),
		),
	)
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.fileTransferSection")),
		card,
	).Gap(14).Width(fluidui.Percent(100))
}
