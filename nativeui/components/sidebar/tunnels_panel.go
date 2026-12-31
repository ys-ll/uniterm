//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

func (n *Panels) BuildTunnelsPanel() fluidui.Element {
	p := n.Palette
	data, err := n.App.LoadTunnels()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	var rows []fluidui.Element
	for i, tun := range data.Tunnels {
		t := tun
		rows = append(rows, fluidui.FlexRow(
			fluidui.NewIcon(lucide.Network, fluidui.IconOptions{Color: p.Info}).NoShrink(),
			fluidui.FlexColumn(
				fluidui.Text(t.Name).FontSize(12).Color(p.TextPrimary),
				fluidui.Text(fmt.Sprintf("%s:%d -> %s:%d", t.ListenHost, t.ListenPort, t.TargetHost, t.TargetPort)).FontSize(10).Color(p.TextMuted),
			).Gap(1).Grow(1),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Play, Options: fluidui.IconOptions{Color: p.Success}},
				OnClick: func() {
					go func() {
						if _, err := n.App.StartTunnel(t.ID, "", ""); err != nil {
							n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							n.Toast(n.T("tunnels.statusRunning"), t.Name, fluidui.Default)
						}
					}()
				},
			}).ID(fmt.Sprintf("tun-start-%d", i)).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Square, Options: fluidui.IconOptions{Color: p.Error}},
				OnClick: func() {
					go func() {
						if err := n.App.StopTunnel(t.ID); err != nil {
							n.Toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							n.Toast(n.T("tunnels.statusStopped"), t.Name, fluidui.Default)
						}
					}()
				},
			}).ID(fmt.Sprintf("tun-stop-%d", i)).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		).Gap(6).Padding(5, 8, 5, 8).Align(fluidui.AlignCenter).Radius(4).Background(fluidui.Solid(p.BgElevated)))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("tunnels.empty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(6).Fluid(),
	).Grow(1).Fill()
}

// buildCommandSendPanel renders the 1:1 bottom-dock Command Send panel.
