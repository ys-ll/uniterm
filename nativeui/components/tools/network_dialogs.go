//go:build fluidui && !server && !android

package tools

import (
	"fmt"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func ShowNetscanDialog(n *workspace.Context) {
	cidrProp := fluidui.NewProperty("192.168.1.0/24")
	resProp := fluidui.NewProperty("Enter CIDR and click Scan.")
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.Input().ID("netscan-cidr").BindValue(cidrProp).Grow(1),
			fluidui.NewButton(n.T("tunnels.start"), fluidui.ButtonProps{
				Variant: fluidui.Default,
				Icons:   fluidui.IconSlots{Leading: lucide.Radar, Options: fluidui.IconOptions{}},
				OnClick: func() {
					resProp.Set("Scanning " + cidrProp.Get() + "...")
				},
			}),
		).Gap(8).Width(fluidui.Percent(100)),
		fluidui.Textarea().ID("netscan-out").BindValue(resProp).Width(fluidui.Percent(100)).Height(fluidui.Px(260)),
	).Gap(10).Width(fluidui.Percent(100))
	n.ShowModal("dlg-netscan", n.T("netscan.title"), "", 540, body, fluidui.FlexRow())
}

func ShowPacketCapDialog(n *workspace.Context) {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Packet Capture controls are bound to backend/packetcap.").Color(n.Palette.TextSecondary),
	).Gap(10).Width(fluidui.Percent(100))
	n.ShowModal("dlg-packetcap", n.T("packetcap.title"), "", 480, body, fluidui.FlexRow())
}

func ShowFirewallDialog(n *workspace.Context) {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Firewall manager is bound to backend/firewall.").Color(n.Palette.TextSecondary),
	).Gap(10).Width(fluidui.Percent(100))
	n.ShowModal("dlg-firewall", n.T("firewall.title"), "", 480, body, fluidui.FlexRow())
}

func ShowLocalServicesDialog(n *workspace.Context) {
	dirProp := fluidui.NewProperty("/tmp")
	portProp := fluidui.NewProperty("8088")
	statusProp := fluidui.NewProperty("Idle")
	body := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.NewField(fluidui.FieldProps{Label: "Root Dir"},
				fluidui.Input().ID("lsrv-dir").BindValue(dirProp),
			).Grow(1),
			fluidui.NewField(fluidui.FieldProps{Label: "Port"},
				fluidui.Input().ID("lsrv-port").BindValue(portProp),
			).Width(fluidui.Px(90)),
		).Gap(8).Width(fluidui.Percent(100)),
		fluidui.FlexRow(
			fluidui.NewButton("Start HTTP Server", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					pVal, _ := strconv.Atoi(portProp.Get())
					if pVal <= 0 {
						pVal = 8088
					}
					go func() {
						id, err := n.App.StartHTTPServer(dirProp.Get(), pVal, true, 0)
						n.Post(func() {
							if err != nil {
								statusProp.Set("Error: " + err.Error())
							} else {
								statusProp.Set(fmt.Sprintf("HTTP Server running on :%d (id=%s)", pVal, id))
							}
						})
					}()
				},
			}),
		).Gap(8),
		fluidui.Text("").BindText(statusProp).FontSize(12).Color(n.Palette.Accent),
	).Gap(10).Width(fluidui.Percent(100))
	n.ShowModal("dlg-localsrv", n.T("localsrv.title"), "", 500, body, fluidui.FlexRow())
}
