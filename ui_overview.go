//go:build fluidui && !server && !android

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
)

type monitorMemory struct{ Used, Total, Usage float64 }
type monitorPacket struct {
	Type   string
	System *struct {
		Hostname, OS, Arch, Timezone string
		EpochSec                     int64
		UptimeSec                    int64
	}
	CPU *struct {
		Usage, Load1, Load5, Load15 float64
		Cores                       int
	}
	Memory, Swap *monitorMemory
	Network      *struct{ Tx, Rx float64 }
	Disk         *struct {
		Used, Total string
		Usage       float64
	}
	CPUs []struct {
		Core  int
		Usage float64
	}
	Nets []struct {
		Name   string
		Tx, Rx float64
	}
}
type monitorOverview struct {
	source       string
	cancel       context.CancelFunc
	sections     map[string]bool
	system, perf monitorPacket
	disks        []session.DiskInfo
	failed       bool
	expanded     map[string]bool
	sampled      time.Time
}

func (n *NativeUI) monitorTarget() *uiTab {
	t := n.activeTab()
	if t == nil {
		return nil
	}
	for _, pane := range t.wsPanes {
		if pane == n.lastPane {
			return pane.tab
		}
	}
	if t.termCtrl == nil && len(t.wsPanes) > 0 {
		return t.wsPanes[0].tab
	}
	return t
}

func (n *NativeUI) stopOverview() {
	if n.overview != nil {
		n.overview.cancel()
		n.overview = nil
	}
}

func (n *NativeUI) syncOverview() {
	tab := n.monitorTarget()
	if !n.dockShown() || n.bottomActiveView != panelMonitor || tab == nil || tab.closed || tab.Conn == nil || tab.Conn.Type != "ssh" || tab.SessionID == "" || tab.Status != session.StatusConnected || n.app.sessionManager == nil {
		n.stopOverview()
		return
	}
	if m := n.overview; m != nil && m.source == tab.SessionID && maps.Equal(m.sections, n.settings.MonitorSections) {
		return
	}
	n.stopOverview()
	ctx, cancel := context.WithCancel(context.Background())
	m := &monitorOverview{source: tab.SessionID, cancel: cancel, sections: maps.Clone(n.settings.MonitorSections)}
	n.overview = m
	go m.run(ctx, n, *tab.Conn)
}

func (m *monitorOverview) enabled(key string) bool {
	v, ok := m.sections[key]
	return !ok || v
}

// Own the companion independently of the terminal. Attach the data callback
// before Connect sends its one-shot system packet. Only the UI thread paints.
func (m *monitorOverview) run(ctx context.Context, n *NativeUI, cfg session.ConnectionConfig) {
	defer m.cancel()
	post := func(f func()) {
		if ctx.Err() == nil {
			n.post(func() {
				if n.overview == m {
					var offset float64
					if w, ok := n.ui.Lookup("overview-grid"); ok {
						offset = w.ScrollY
					}
					f()
					n.renderBottomDock()
					if offset > 0 {
						n.post(func() {
							if n.overview == m {
								_ = n.ui.ScrollTo("overview-grid", 0, offset)
							}
						})
					}
				}
			})
		}
	}
	fail := func() { post(func() { m.failed = true }) }
	cfg.Type = "monitor"
	cfg, err := n.app.materializeIdentity(cfg)
	if err != nil {
		fail()
		return
	}
	cfg, err = n.app.materializeProxy(cfg)
	if err != nil {
		fail()
		return
	}
	if ctx.Err() != nil {
		return
	}
	s := session.NewMonitorSession(uuid.NewString())
	if cfg.TunnelSSHConnID != "" && n.app.tunnelService != nil {
		defer n.app.tunnelService.Stop(s.ID())
	}
	if err = n.app.setupJumpHostTunnel(s.ID(), "monitor", &cfg); err != nil {
		fail()
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.SetMonitorSections(m.sections)
	s.SetActiveTab("overview")
	updates := make(chan monitorPacket, 8)
	s.SetOnDataCallback(func(data []byte) {
		decoder := json.NewDecoder(bytes.NewReader(data))
		for {
			var v monitorPacket
			if decoder.Decode(&v) != nil {
				return
			}
			select {
			case updates <- v:
			case <-ctx.Done():
				return
			}
		}
	})
	defer s.Disconnect()
	if err = s.Connect(cfg); err != nil {
		fail()
		return
	}
	if ctx.Err() != nil {
		return
	}
	if m.enabled("disk") && m.enabled("allDisk") {
		go func() {
			if d, e := s.GetDisks(); e == nil {
				post(func() { m.disks = slices.DeleteFunc(d, func(d session.DiskInfo) bool { return d.MountPoint == "" }) })
			}
		}()
	}
	watchdog := time.NewTimer(15 * time.Second)
	defer watchdog.Stop()
	if !m.enabled("cpu") && !m.enabled("memory") && !m.enabled("network") && !m.enabled("disk") {
		watchdog.Stop()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-watchdog.C:
			fail()
			return
		case v := <-updates:
			switch v.Type {
			case "system":
				post(func() { m.system = v; m.sampled = time.Now() })
			case "performance":
				watchdog.Reset(15 * time.Second)
				post(func() { m.perf = v })
			}
		}
	}
}

func monitorUptime(sec int64) string {
	if sec >= 86400 {
		return fmt.Sprintf("%dd %dh %dm", sec/86400, sec/3600%24, sec/60%60)
	}
	return fmt.Sprintf("%dh %dm", sec/3600, sec/60%60)
}

func monitorRate(b float64) string {
	for _, unit := range []string{"B/s", "KB/s", "MB/s", "GB/s", "TB/s"} {
		if b < 1024 || unit == "TB/s" {
			return fmt.Sprintf("%g %s", math.Round(b*10)/10, unit)
		}
		b /= 1024
	}
	return "—"
}

func (n *NativeUI) buildBottomMonitorPanel() fluidui.Element {
	p := n.palette
	m, t := n.overview, n.monitorTarget()
	if m == nil {
		msg := n.T("companion.needSsh")
		if t != nil && t.Conn != nil && t.Conn.Type == "ssh" && t.Status == session.StatusConnecting {
			msg = n.T("companion.connecting")
		}
		return fluidui.FlexColumn(fluidui.Text(msg).Color(p.TextMuted).FontSize(13)).Grow(1).Fill().Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter)
	}
	if m.failed {
		return fluidui.FlexRow(fluidui.Text(n.T("sftp.error")).Color(p.Error), fluidui.NewButton(n.T("tab.reconnect"), fluidui.ButtonProps{OnClick: func() { n.stopOverview(); n.renderBottomDock() }}).ID("monitor-retry").Width(fluidui.Px(120)).Height(fluidui.Px(30))).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Gap(10).Grow(1).Fill()
	}
	var cards []fluidui.Element
	row := func(label, value string) fluidui.Element {
		return fluidui.FlexRow(fluidui.Text(label).Color(p.TextMuted).FontSize(12).NoShrink(), fluidui.Text(value).Color(p.TextPrimary).FontSize(13).Weight(500).TextAlign(fluidui.TextAlignEnd).Truncate(true).Grow(1)).Gap(8).Align(fluidui.AlignCenter).Height(fluidui.Px(19)).NoShrink()
	}
	bar := func(usage float64, c color.NRGBA) fluidui.Element {
		return fluidui.NewCustom(func(r *fluidui.Renderer, b fluidui.Rect) {
			r.Fill(b, 4, p.BorderHover)
			b.W *= max(0, min(100, usage)) / 100
			if b.W > 0 {
				r.Fill(b, 4, c)
			}
		}).Height(fluidui.Px(8)).Width(fluidui.Percent(100)).NoShrink()
	}
	card := func(id string, items ...fluidui.Element) {
		if !m.enabled(id) {
			return
		}
		cards = append(cards, fluidui.FlexColumn(items...).ID("overview-"+id).Gap(6).Padding(12).Basis(fluidui.Px(190)).Grow(1).MinWidth(fluidui.Px(190)).Background(fluidui.Solid(p.BgSurface)).Border(1, fluidui.Solid(p.BorderHover)).Radius(6))
	}
	expand := func(id, key string, count int, lines []string) []fluidui.Element {
		if !m.enabled(id) {
			return nil
		}
		arrow := "› "
		if m.expanded[id] {
			arrow = "⌄ "
		}
		label := fmt.Sprintf("%s%s (%d)", arrow, n.T(key), count)
		items := []fluidui.Element{fluidui.NewButton(label, fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() {
			if m.expanded == nil {
				m.expanded = make(map[string]bool)
			}
			m.expanded[id] = !m.expanded[id]
			n.renderBottomDock()
		}}).ID("overview-toggle-" + id).Height(fluidui.Px(24)).NoShrink()}
		if m.expanded[id] {
			for _, line := range lines {
				items = append(items, fluidui.Text(line).FontSize(12).Height(fluidui.Px(19)).NoShrink())
			}
		}
		return items
	}
	waiting := n.T("monitor.loading")
	sys := m.system.System
	host := t.Conn.Host
	if sys != nil {
		card("basic", row(n.T("companion.host"), host), row(n.T("monitor.os"), sys.OS), row(n.T("monitor.arch"), sys.Arch), row(n.T("companion.uptime"), monitorUptime(sys.UptimeSec)))
	} else {
		card("basic", row(n.T("companion.host"), host), row("", waiting))
	}
	v := m.perf
	if c := v.CPU; c != nil {
		items := []fluidui.Element{row("CPU", fmt.Sprintf("%.1f%%", c.Usage)), bar(c.Usage, nrgba(0x818cf8)), row("1m / 5m / 15m", fmt.Sprintf("%.2f  %.2f  %.2f", c.Load1, c.Load5, c.Load15))}
		var lines []string
		if m.expanded["allCpu"] {
			for _, x := range v.CPUs {
				lines = append(lines, fmt.Sprintf("CPU %d   %.1f%%", x.Core, x.Usage))
			}
		}
		card("cpu", append(items, expand("allCpu", "monitor.allCores", max(c.Cores, len(v.CPUs)), lines)...)...)
	} else {
		card("cpu", row("CPU", waiting))
	}
	if v.Memory != nil {
		var items []fluidui.Element
		for i, z := range []*monitorMemory{v.Memory, v.Swap} {
			if z != nil {
				items = append(items, row(n.T([]string{"companion.physMem", "companion.swapMem"}[i]), fmt.Sprintf("%.3g / %.3g GB", z.Used, z.Total)), bar(z.Usage, p.Accent))
			}
		}
		card("memory", items...)
	} else {
		card("memory", row(n.T("monitor.memory"), waiting))
	}
	if net := v.Network; net != nil {
		rate := func(key string, b float64, c color.NRGBA) fluidui.Element {
			return fluidui.FlexColumn(fluidui.Text(n.T(key)).Color(p.TextMuted).FontSize(12), fluidui.Text(monitorRate(b)).Color(c).FontSize(15).Weight(600)).Grow(1)
		}
		items := []fluidui.Element{fluidui.FlexRow(rate("companion.netTxRate", net.Tx, nrgba(0xf6ad36)), rate("companion.netRxRate", net.Rx, nrgba(0x52ce98))).Height(fluidui.Px(42))}
		var lines []string
		if m.expanded["allNet"] {
			for _, x := range v.Nets {
				lines = append(lines, x.Name+" ↑"+monitorRate(x.Tx)+" ↓"+monitorRate(x.Rx))
			}
		}
		card("network", append(items, expand("allNet", "monitor.allNetworks", len(v.Nets), lines)...)...)
	} else {
		card("network", row(n.T("monitor.network"), waiting))
	}
	if d := v.Disk; d != nil {
		items := []fluidui.Element{row(n.T("monitor.disk"), d.Used+" / "+d.Total), bar(d.Usage, nrgba(0xa78bfa))}
		var lines []string
		if m.expanded["allDisk"] {
			for _, x := range m.disks {
				lines = append(lines, fmt.Sprintf("%s  %s  %d%%", x.Name, x.MountPoint, x.Usage))
			}
		}
		card("disk", append(items, expand("allDisk", "monitor.allDisks", len(m.disks), lines)...)...)
	} else {
		card("disk", row(n.T("monitor.disk"), waiting))
	}
	if sys != nil && m.enabled("clock") {
		clock := "—"
		if loc, err := time.LoadLocation(sys.Timezone); err == nil && sys.EpochSec > 0 {
			clock = time.Unix(sys.EpochSec, 0).Add(time.Since(m.sampled)).In(loc).Format("15:04:05")
		}
		card("clock", row(n.T("monitor.timezone"), sys.Timezone), row(n.T("monitor.clock"), clock))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.FlexRow(cards...).Wrap().Gap(10).Padding(8).Width(fluidui.Percent(100))).ID("overview-grid").Grow(1).Fill()
}
