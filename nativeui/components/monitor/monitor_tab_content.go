//go:build fluidui && !server && !android

package monitor

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Tab struct {
	nui *workspace.Page

	sessionID string
	subTab    string // "disks" | "ports" | "services" | "network"
	disks     []session.DiskInfo
	ports     []session.PortInfo
	services  []session.ServiceInfo
	nics      []session.NetCardInfo
	ErrMsg    string
}

func New(nui *workspace.Page) *Tab {
	return &Tab{
		nui: nui,

		subTab: "disks",
	}
}

func (mt *Tab) Reconnect() {
	mt.sessionID, mt.ErrMsg = "", ""
	go mt.Connect()
}

func (mt *Tab) Connect() {
	if mt.nui.Tab.Conn == nil {
		return
	}
	cfg := *mt.nui.Tab.Conn
	info, err := mt.nui.App.CreateSession("monitor", cfg)
	if err != nil {
		mt.nui.Post(func() {
			if !mt.nui.Tab.Closed {
				mt.ErrMsg = err.Error()
				mt.nui.Tab.Status = session.StatusError
				mt.nui.RenderHeader()
				if mt.nui.ActiveTabID == mt.nui.Tab.ID {
					mt.nui.RenderActiveTab()
				}
			}
		})
		return
	}
	mt.nui.Post(func() {
		if !mt.nui.AttachSession(info) {
			return
		}
		mt.sessionID = info.ID
		mt.nui.RenderHeader()

	})
}

func (mt *Tab) Refresh() {
	if mt.sessionID == "" {
		return
	}
	owner := mt
	snapshot := *mt
	go func() {
		mt := &snapshot
		mt.ErrMsg = ""
		if d, err := mt.nui.App.GetDisks(mt.sessionID); err == nil {
			mt.disks = d
		}
		if p, err := mt.nui.App.GetPorts(mt.sessionID); err == nil {
			mt.ports = p
		}
		if s, err := mt.nui.App.GetServices(mt.sessionID); err == nil {
			mt.services = s
		}
		if nc, err := mt.nui.App.GetNetworkCards(mt.sessionID); err == nil {
			mt.nics = nc
		}
		mt.nui.Post(func() {
			if mt.nui.Tab.Closed || owner.sessionID != mt.sessionID {
				return
			}
			owner.disks, owner.ports, owner.services, owner.nics = mt.disks, mt.ports, mt.services, mt.nics
			if mt.nui.ActiveTabID == mt.nui.Tab.ID {
				mt.nui.RenderActiveTab()
			}
		})
	}()
}

func (mt *Tab) Build() fluidui.Element {
	p := mt.nui.Palette

	toolbar := fluidui.FlexRow(
		fluidui.NewButton(mt.nui.T("monitor.disks"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "disks"; mt.nui.RenderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.ports"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "ports"; mt.nui.RenderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.services"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "services"; mt.nui.RenderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.network"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "network"; mt.nui.RenderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(mt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { mt.Refresh() },
		}).Height(fluidui.Px(28)),
	).Gap(6).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	if mt.ErrMsg != "" {
		rows = append(rows, fluidui.Text(mt.ErrMsg).Color(p.Error).Padding(16))
	} else {
		switch mt.subTab {
		case "disks":
			for _, d := range mt.disks {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(d.MountPoint).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Width(fluidui.Px(160)).NoShrink(),
					fluidui.Text(d.Name).FontSize(11).Color(p.TextMuted).Truncate(true).Grow(1),
					fluidui.Text(fmt.Sprintf("%d%%", d.Usage)).FontSize(12).Color(p.Accent).Truncate(true).Width(fluidui.Px(70)).NoShrink(),
				).Gap(8).Padding(6, 12, 6, 12).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "ports":
			for _, pt := range mt.ports {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(pt.Protocol).FontSize(11).Color(p.Accent).Truncate(true).Width(fluidui.Px(60)).NoShrink(),
					fluidui.Text(pt.LocalAddr).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
					fluidui.Text(pt.Process).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(140)).NoShrink(),
					fluidui.Text(pt.State).FontSize(11).Color(p.Success).Truncate(true).Width(fluidui.Px(90)).NoShrink(),
				).Gap(8).Padding(6, 12, 6, 12).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "services":
			for _, sv := range mt.services {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(sv.Name).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Width(fluidui.Px(200)).NoShrink(),
					fluidui.Text(sv.Active).FontSize(11).Color(p.Success).Truncate(true).Width(fluidui.Px(100)).NoShrink(),
					fluidui.Text(sv.Description).FontSize(11).Color(p.TextMuted).Truncate(true).Grow(1),
				).Gap(8).Padding(6, 12, 6, 12).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		case "network":
			for _, nc := range mt.nics {
				rows = append(rows, fluidui.FlexRow(
					fluidui.Text(nc.Name).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Width(fluidui.Px(120)).NoShrink(),
					fluidui.Text(strings.Join(nc.IPAddrs, ", ")).FontSize(12).Color(p.Accent).Truncate(true).Width(fluidui.Px(160)).NoShrink(),
					fluidui.Text(nc.MAC).FontSize(11).Color(p.TextMuted).Truncate(true).Grow(1),
				).Gap(8).Padding(6, 12, 6, 12).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).Radius(4))
			}
		}
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(mt.nui.T("sidebar.noSearchResults")).Color(p.TextMuted).Padding(16))
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(8).Fill(),
	).ID("mon-scroll-" + mt.nui.Tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("mon-tab-" + mt.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// --- Developer Tools Tab ---
