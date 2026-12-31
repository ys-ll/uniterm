//go:build fluidui && !server && !android

package settings

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildIdentities() fluidui.Element {
	p := st.nui.Palette
	data, _ := st.nui.App.LoadIdentities()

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
				st.nui.Metrics().HoverIconButton("set-id-edit-"+id.ID, lucide.Pencil, 14, 24, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editIdentity(&id) }),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.ConfirmAction(st.nui.T("common.delete"), id.Name, func() {
							go func() {
								st.nui.StoreWrite.Lock()
								defer st.nui.StoreWrite.Unlock()
								cur, loadErr := st.nui.App.LoadIdentities()
								if loadErr != nil {
									st.nui.Toast(st.nui.T("common.save"), loadErr.Error(), fluidui.Destructive)
									return
								}
								var kept []session.Identity
								for _, x := range cur.Identities {
									if x.ID != id.ID {
										kept = append(kept, x)
									}
								}
								cur.Identities = kept
								if err := st.nui.App.SaveIdentities(cur); err != nil {
									st.nui.Toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.Post(st.nui.RenderActiveTab)
							}()
						})
					},
				}).ID("set-id-del-"+id.ID).Height(fluidui.Px(28)),
			).Gap(6).Width(fluidui.Percent(20)).Align(fluidui.AlignCenter).NoShrink(),
		).Gap(12).Padding(12, 16, 12, 16).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgBase)).NoShrink()
		rows = append(rows, components.HoverReveal(row, nil, p.BgBase, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.identities")),
		fluidui.Text(st.nui.T("settings.identitiesDesc")).FontSize(13).Color(p.TextMuted),
		fluidui.FlexRow(
			fluidui.NewButton(st.nui.T("settings.addIdentity"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { st.ShowAddIdentityDialog() },
			}).ID("set-id-add").Height(fluidui.Px(34)),
		).NoShrink(),
		st.settingTable(hdr, rows),
	).Gap(12).Width(fluidui.Percent(100))
}

func (st *Tab) ShowAddIdentityDialog() { st.editIdentity(nil) }
func (st *Tab) editIdentity(editing *session.Identity) {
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
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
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
				cur, err := st.nui.App.LoadIdentities()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Identities = append(cur.Identities, next)
				} else if !ReplaceUnchanged(cur.Identities, original, next, func(v session.Identity) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.App.SaveIdentities(cur)
			}, func() { saving = false }, false)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addIdentity")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.ShowModal("add-identity", title, "", 460, body, footer)
}
