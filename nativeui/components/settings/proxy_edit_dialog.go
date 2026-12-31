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

func (st *Tab) buildProxies() fluidui.Element {
	p := st.nui.Palette
	data, _ := st.nui.App.LoadProxies()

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
							st.nui.StoreWrite.Lock()
							defer st.nui.StoreWrite.Unlock()
							cur, loadErr := st.nui.App.LoadProxies()
							if loadErr != nil {
								st.nui.Toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
								return
							}
							for i := range cur.Proxies {
								if cur.Proxies[i].ID == px.ID {
									val := v
									cur.Proxies[i].Enabled = &val
									break
								}
							}
							if err := st.nui.App.SaveProxies(cur); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.Post(st.nui.RenderActiveTab)
						}()
					},
				}).ID("set-px-en-"+px.ID),
			).Width(fluidui.Percent(10)).Align(fluidui.AlignCenter).NoShrink(),
			fluidui.FlexRow(
				st.nui.Metrics().HoverIconButton("set-px-edit-"+px.ID, lucide.Pencil, 14, 24, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editProxy(&px) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.ConfirmAction(st.nui.T("common.delete"), px.Name, func() {
							go func() {
								st.nui.StoreWrite.Lock()
								defer st.nui.StoreWrite.Unlock()
								cur, loadErr := st.nui.App.LoadProxies()
								if loadErr != nil {
									st.nui.Toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Proxy
								for _, x := range cur.Proxies {
									if x.ID != px.ID {
										kept = append(kept, x)
									}
								}
								cur.Proxies = kept
								if err := st.nui.App.SaveProxies(cur); err != nil {
									st.nui.Toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.Post(st.nui.RenderActiveTab)
							}()
						})
					},
				}).ID("set-px-del-"+px.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, components.HoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.proxies")),
		fluidui.Text(st.nui.T("settings.proxiesDesc")).FontSize(13).Color(p.TextMuted),
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("settings.addProxy"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { st.ShowAddProxyDialog() },
			}).ID("set-px-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *Tab) ShowAddProxyDialog() { st.editProxy(nil) }
func (st *Tab) editProxy(editing *session.Proxy) {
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
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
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
				cur, err := st.nui.App.LoadProxies()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Proxies = append(cur.Proxies, next)
				} else if !ReplaceUnchanged(cur.Proxies, original, next, func(v session.Proxy) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.App.SaveProxies(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addProxy")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.ShowModal("add-proxy", title, "", 460, body, footer)
}
