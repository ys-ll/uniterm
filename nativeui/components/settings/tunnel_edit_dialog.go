//go:build fluidui && !server && !android

package settings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildTunnels() fluidui.Element {
	p := st.nui.Palette
	data, _ := st.nui.App.LoadTunnels()

	hdr := fluidui.FlexRow(
		fluidui.Text(st.nui.T("tunnels.name")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
		fluidui.Text(st.nui.T("tunnels.modeCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(15)).NoShrink(),
		fluidui.Text(st.nui.T("tunnels.listenCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Grow(1),
		fluidui.Text(st.nui.T("tunnels.statusCol")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(12)).NoShrink(),
		fluidui.Text(st.nui.T("common.actions")).FontSize(13).Weight(600).Color(p.TextSecondary).Width(fluidui.Percent(20)).NoShrink(),
	).Gap(12).Padding(11, 16, 11, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	states := map[string]session.TunnelStatus{}
	for _, state := range st.nui.App.ListTunnelStates() {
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
							defer st.nui.Post(st.nui.RenderActiveTab)
							if v {
								if _, err := st.nui.App.StartTunnel(t.ID, "", ""); err != nil {
									st.nui.Toast(t.Name, err.Error(), fluidui.Destructive)
								} else {
									st.nui.Toast(t.Name, st.nui.T("tunnels.statusRunning"), fluidui.Default)
								}
							} else {
								if err := st.nui.App.StopTunnel(t.ID); err != nil {
									st.nui.Toast(t.Name, err.Error(), fluidui.Destructive)
								} else {
									st.nui.Toast(t.Name, st.nui.T("tunnels.statusStopped"), fluidui.Default)
								}
							}
						}()
					},
				}).ID("set-tun-sw-"+t.ID),
				fluidui.Text(st.nui.T(label)).FontSize(11).Color(p.TextMuted),
			).Gap(2).Width(fluidui.Px(110)).Align(fluidui.AlignStart).NoShrink(),
			fluidui.FlexRow(
				st.nui.Metrics().HoverIconButton("set-tun-edit-"+t.ID, lucide.Pencil, 14, 24, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editTunnel(&t) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.ConfirmAction(st.nui.T("common.delete"), t.Name, func() {
							go func() {
								st.nui.StoreWrite.Lock()
								defer st.nui.StoreWrite.Unlock()
								cur, loadErr := st.nui.App.LoadTunnels()
								if loadErr != nil {
									st.nui.Toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Tunnel
								for _, x := range cur.Tunnels {
									if x.ID != t.ID {
										kept = append(kept, x)
									}
								}
								cur.Tunnels = kept
								if err := st.nui.App.SaveTunnels(cur); err != nil {
									st.nui.Toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.Post(st.nui.RenderActiveTab)
							}()
						})
					},
				}).ID("set-tun-del-"+t.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, components.HoverReveal(row, nil, p.BgBase, p.BgHover, false))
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

func (st *Tab) showAddTunnelDialog() { st.editTunnel(nil) }
func (st *Tab) editTunnel(editing *session.Tunnel) {
	nameProp := fluidui.NewProperty("")
	listenPortProp := fluidui.NewProperty("10808")
	targetHostProp := fluidui.NewProperty("127.0.0.1")
	targetPortProp := fluidui.NewProperty("3306")
	mode := string(session.TunnelDynamic)

	st.nui.StoreMu.RLock()
	var sshOpts []fluidui.SelectOption
	for _, c := range st.nui.Connections {
		if c.Type == "ssh" {
			sshOpts = append(sshOpts, fluidui.SelectOption{Value: c.ID, Label: c.Name})
		}
	}
	st.nui.StoreMu.RUnlock()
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
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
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
				cur, err := st.nui.App.LoadTunnels()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Tunnels = append(cur.Tunnels, next)
				} else if !ReplaceUnchanged(cur.Tunnels, original, next, func(v session.Tunnel) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.App.SaveTunnels(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("tunnels.addTunnel")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.ShowModal("add-tunnel", title, "", 480, body, footer)
}
