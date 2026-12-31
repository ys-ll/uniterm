//go:build fluidui && !server && !android

package app

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

func (n *NativeUI) CloseModal() {
	n.captureShortcut = nil
	n.ActiveDialogID = ""
	n.replaceChildren("modal-host")
	if ret := n.ModalReturn; ret != nil {
		n.ModalReturn = nil
		ret()
	}
}

func (n *NativeUI) ShowModal(id, title, desc string, widthPx float64, body fluidui.Element, footer fluidui.Element) {
	n.ModalReturn = nil
	n.CloseModal()
	n.ModalGeneration++
	n.ActiveDialogID = id

	contentID := id + "-content"
	footerID := id + "-footer"
	bodyEl := fluidui.FlexColumn(body).ID(contentID).Width(fluidui.Percent(100))
	children := []fluidui.Element{bodyEl}

	opts := fluidui.DialogOptions{ContentID: contentID}
	if footer.Widget != nil {
		footerEl := fluidui.FlexRow(footer).ID(footerID).Width(fluidui.Percent(100))
		children = append(children, footerEl)
		opts.FooterID = footerID
	}

	dlg := fluidui.NewDialog(fluidui.DialogProps{
		Title:       title,
		Description: desc,
		Options:     opts,
		Open:        true,
		OnOpenChange: func(open bool) {
			if !open {
				n.CloseModal()
			}
		},
	}, children...).ID(id)
	if widthPx > 0 {
		dlg = dlg.Width(fluidui.Px(widthPx)).MaxWidth(fluidui.Px(widthPx))
	}

	n.replaceChildren("modal-host", dlg)
}

func (n *NativeUI) showAboutDialog() {
	p := n.Palette
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewIcon(lucide.Terminal, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.FlexColumn(
				fluidui.Text("uniTerm").FontSize(20).Weight(700).Color(p.TextPrimary),
				fluidui.Text(fmt.Sprintf("Version %s · Native FluidUI (Wails v3.2)", n.App.Version)).FontSize(12).Color(p.TextMuted),
			).Gap(2),
		).Gap(12).Align(fluidui.AlignCenter),
		fluidui.Text("All-in-one native GPU-rendered terminal, SFTP, database, container, Kubernetes, and AI operations workstation.").FontSize(13).Color(p.TextSecondary),
	).Gap(12).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.close"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: n.CloseModal,
		}).ID("about-close"),
	).Width(fluidui.Percent(100))

	n.ShowModal("dlg-about", n.T("settings.about"), "", 460, body, footer)
}

func (n *NativeUI) ConfirmAction(title, target string, run func()) {
	n.ShowModal("native-confirm", title, "", 450, fluidui.Text(target), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}),
		fluidui.NewButton(title, fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.CloseModal(); run() }}),
	).Gap(10))
}

func (n *NativeUI) ShowCheckUpdateDialog() {
	statusProp := fluidui.NewProperty(n.T("settings.checking"))
	body := fluidui.FlexColumn(
		fluidui.Text("").BindText(statusProp).FontSize(13).Color(n.Palette.TextPrimary),
	).Gap(10).Padding(8, 0)
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.close"), fluidui.ButtonProps{OnClick: n.CloseModal}),
	).Justify(fluidui.JustifyEnd)
	n.ShowModal("check-update", n.T("settings.checkUpdate"), "uniTerm", 460, body, footer)
	go func() {
		src := "auto"
		if n.Settings.UpdateSource != nil && *n.Settings.UpdateSource != "" {
			src = *n.Settings.UpdateSource
		}
		info, err := n.App.CheckForUpdate(src)
		n.Post(func() {
			if err != nil {
				statusProp.Set(err.Error())
				return
			}
			if info == nil || !info.HasUpdate {
				statusProp.Set(fmt.Sprintf("%s (v%s)", n.T("settings.upToDate"), n.App.Version))
				return
			}
			statusProp.Set(fmt.Sprintf("v%s -> v%s\n%s", info.Current, info.Latest, info.ReleaseURL))
		})
	}()
}

func (n *NativeUI) showExportConnectionsDialog() {
	pathProp := fluidui.NewProperty("uniterm-connections.json")
	passProp := fluidui.NewProperty("")
	passInput := fluidui.Input().ID("export-pass").BindValue(passProp).Placeholder("••••••••").Height(fluidui.Px(34))
	passInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.Text(n.T("importExport.export")).FontSize(12).Color(n.Palette.TextMuted),
		fluidui.Input().ID("export-path").BindValue(pathProp).Placeholder("/path/to/uniterm-export.json").Height(fluidui.Px(34)),
		fluidui.Text(n.T("conn.password")).FontSize(12).Color(n.Palette.TextMuted),
		passInput,
	).Gap(8)
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}),
		fluidui.NewButton(n.T("importExport.export"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			dest := strings.TrimSpace(pathProp.Get())
			if dest == "" {
				return
			}
			pass := passProp.Get()
			n.CloseModal()
			go func() {
				if err := n.App.ExportConnections(dest, pass); err != nil {
					n.Toast(n.T("importExport.export"), err.Error(), fluidui.Destructive)
					return
				}
				n.Toast(n.T("importExport.export"), dest, fluidui.Default)
			}()
		}}),
	).Gap(8).Justify(fluidui.JustifyEnd)
	n.ShowModal("export-conns", n.T("importExport.export"), "", 460, body, footer)
}
