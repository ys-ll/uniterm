//go:build fluidui && !server && !android

package main

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

// --- System Monitor Tab ---

type uiMonitorTab struct {
	nui       *NativeUI
	tab       *uiTab
	sessionID string
	subTab    string // "disks" | "ports" | "services" | "network"
	disks     []session.DiskInfo
	ports     []session.PortInfo
	services  []session.ServiceInfo
	nics      []session.NetCardInfo
	errMsg    string
}

func newUIMonitorTab(nui *NativeUI, tab *uiTab) *uiMonitorTab {
	return &uiMonitorTab{
		nui:    nui,
		tab:    tab,
		subTab: "disks",
	}
}

func (mt *uiMonitorTab) connect() {
	if mt.tab.Conn == nil {
		return
	}
	cfg := *mt.tab.Conn
	info, err := mt.nui.app.CreateSession("monitor", cfg)
	if err != nil {
		mt.nui.post(func() {
			if !mt.tab.closed {
				mt.errMsg = err.Error()
				mt.tab.Status = session.StatusError
				mt.nui.renderActiveTab()
			}
		})
		return
	}
	mt.nui.post(func() {
		if !mt.nui.attachSession(mt.tab, info) {
			return
		}
		mt.sessionID = info.ID
		mt.nui.renderHeader()

	})
}

func (mt *uiMonitorTab) refresh() {
	if mt.sessionID == "" {
		return
	}
	owner := mt
	snapshot := *mt
	go func() {
		mt := &snapshot
		mt.errMsg = ""
		if d, err := mt.nui.app.GetDisks(mt.sessionID); err == nil {
			mt.disks = d
		}
		if p, err := mt.nui.app.GetPorts(mt.sessionID); err == nil {
			mt.ports = p
		}
		if s, err := mt.nui.app.GetServices(mt.sessionID); err == nil {
			mt.services = s
		}
		if nc, err := mt.nui.app.GetNetworkCards(mt.sessionID); err == nil {
			mt.nics = nc
		}
		mt.nui.post(func() {
			if mt.tab.closed {
				return
			}
			owner.disks, owner.ports, owner.services, owner.nics = mt.disks, mt.ports, mt.services, mt.nics
			if mt.nui.activeTabID == mt.tab.ID {
				mt.nui.renderActiveTab()
			}
		})
	}()
}

func (mt *uiMonitorTab) build() fluidui.Element {
	p := mt.nui.palette

	toolbar := fluidui.FlexRow(
		fluidui.NewButton(mt.nui.T("monitor.disks"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "disks"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.ports"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "ports"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.services"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "services"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.NewButton(mt.nui.T("monitor.network"), fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { mt.subTab = "network"; mt.nui.renderActiveTab() }}).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(mt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { mt.refresh() },
		}).Height(fluidui.Px(28)),
	).Gap(6).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	if mt.errMsg != "" {
		rows = append(rows, fluidui.Text(mt.errMsg).Color(p.Error).Padding(16))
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
	).ID("mon-scroll-" + mt.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("mon-tab-" + mt.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// --- Developer Tools Tab ---

type uiToolsTab struct {
	nui    *NativeUI
	active string // "json" | "base64" | "url" | "hash" | "timestamp" | "uuid"
	input  string
	output string
}

func newUIToolsTab(nui *NativeUI) *uiToolsTab {
	return &uiToolsTab{
		nui:    nui,
		active: "json",
	}
}

func (tt *uiToolsTab) build() fluidui.Element {
	p := tt.nui.palette

	tools := []struct{ ID, Label string }{
		{"json", "JSON"},
		{"yaml", "YAML <-> JSON"},
		{"base64", "Base64"},
		{"url", "URL"},
		{"hash", "Hash (MD5/SHA)"},
		{"jwt", "JWT"},
		{"regex", "Regex"},
		{"ipcalc", "IP / CIDR"},
		{"timestamp", "Timestamp"},
		{"cron", "Cron"},
		{"uuid", "UUID"},
	}

	var navBtns []fluidui.Element
	for _, item := range tools {
		it := item
		v := fluidui.Ghost
		if tt.active == it.ID {
			v = fluidui.Secondary
		}
		navBtns = append(navBtns, fluidui.NewButton(it.Label, fluidui.ButtonProps{
			Variant: v,
			OnClick: func() {
				tt.active = it.ID
				tt.output = ""
				tt.nui.renderActiveTab()
			},
		}).ID("tool-nav-"+it.ID).Height(fluidui.Px(30)))
	}
	leftNav := fluidui.FlexColumn(navBtns...).Gap(4).Padding(10).Width(fluidui.Px(170)).NoShrink().
		Background(fluidui.Solid(p.BgTitlebar)).Border(1, fluidui.Solid(p.BorderSubtle))

	inProp := fluidui.NewProperty(tt.input)
	outProp := fluidui.NewProperty(tt.output)
	setOut := func(s string) {
		tt.input = inProp.Get()
		tt.output = s
		outProp.Set(s)
	}

	var actions []fluidui.Element
	switch tt.active {
	case "json":
		actions = append(actions,
			fluidui.NewButton("Format", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					var v any
					if err := json.Unmarshal([]byte(inProp.Get()), &v); err != nil {
						outProp.Set("Invalid JSON: " + err.Error())
						return
					}
					b, _ := json.MarshalIndent(v, "", "  ")
					outProp.Set(string(b))
				},
			}),
			fluidui.NewButton("Minify", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					var v any
					if err := json.Unmarshal([]byte(inProp.Get()), &v); err != nil {
						outProp.Set("Invalid JSON: " + err.Error())
						return
					}
					b, _ := json.Marshal(v)
					outProp.Set(string(b))
				},
			}),
		)
	case "base64":
		actions = append(actions,
			fluidui.NewButton("Encode", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { outProp.Set(base64.StdEncoding.EncodeToString([]byte(inProp.Get()))) },
			}),
			fluidui.NewButton("Decode", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(inProp.Get()))
					if err != nil {
						outProp.Set("Decode error: " + err.Error())
					} else {
						outProp.Set(string(b))
					}
				},
			}),
		)
	case "url":
		actions = append(actions,
			fluidui.NewButton("Encode", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() { outProp.Set(url.QueryEscape(inProp.Get())) },
			}),
			fluidui.NewButton("Decode", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					s, err := url.QueryUnescape(inProp.Get())
					if err != nil {
						outProp.Set("Decode error: " + err.Error())
					} else {
						outProp.Set(s)
					}
				},
			}),
		)
	case "hash":
		actions = append(actions,
			fluidui.NewButton("Compute MD5 / SHA-1 / SHA-256 / SHA-512", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					raw := []byte(inProp.Get())
					m := md5.Sum(raw)
					s1 := sha1.Sum(raw)
					s256 := sha256.Sum256(raw)
					s512 := sha512.Sum512(raw)
					setOut(fmt.Sprintf("MD5:    %s\nSHA1:   %s\nSHA256: %s\nSHA512: %s",
						hex.EncodeToString(m[:]), hex.EncodeToString(s1[:]), hex.EncodeToString(s256[:]), hex.EncodeToString(s512[:])))
				},
			}),
		)
	case "jwt":
		actions = append(actions,
			fluidui.NewButton("Decode JWT", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					parts := strings.Split(strings.TrimSpace(inProp.Get()), ".")
					if len(parts) < 2 {
						setOut("Invalid JWT: expected header.payload[.signature]")
						return
					}
					decodeSeg := func(seg string) string {
						b, err := base64.RawURLEncoding.DecodeString(seg)
						if err != nil {
							return "decode error: " + err.Error()
						}
						var v any
						if json.Unmarshal(b, &v) == nil {
							pretty, _ := json.MarshalIndent(v, "", "  ")
							return string(pretty)
						}
						return string(b)
					}
					setOut(fmt.Sprintf("=== HEADER ===\n%s\n\n=== PAYLOAD ===\n%s", decodeSeg(parts[0]), decodeSeg(parts[1])))
				},
			}),
		)
	case "regex":
		actions = append(actions,
			fluidui.NewButton("Test Regex (line 1 = pattern, rest = text)", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					pat, body, ok := strings.Cut(inProp.Get(), "\n")
					if !ok {
						setOut("Put regex pattern on line 1, test text starting on line 2.")
						return
					}
					re, err := regexp.Compile(strings.TrimSpace(pat))
					if err != nil {
						setOut("Invalid regex: " + err.Error())
						return
					}
					matches := re.FindAllString(body, -1)
					if len(matches) == 0 {
						setOut("0 matches")
						return
					}
					setOut(fmt.Sprintf("%d match(es):\n%s", len(matches), strings.Join(matches, "\n")))
				},
			}),
		)
	case "ipcalc":
		actions = append(actions,
			fluidui.NewButton("Calculate CIDR", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					cidr := strings.TrimSpace(inProp.Get())
					if !strings.Contains(cidr, "/") {
						cidr += "/24"
					}
					ip, ipNet, err := net.ParseCIDR(cidr)
					if err != nil {
						setOut("Invalid CIDR (e.g. 192.168.1.0/24): " + err.Error())
						return
					}
					ones, bits := ipNet.Mask.Size()
					if ip4 := ipNet.IP.To4(); ip4 != nil && bits == 32 {
						start := binary.BigEndian.Uint32(ip4)
						mask := binary.BigEndian.Uint32(ipNet.Mask)
						bcast := start | ^mask
						hosts := uint64(1) << (32 - ones)
						usable := uint64(0)
						if hosts > 2 {
							usable = hosts - 2
						}
						bIP := make(net.IP, 4)
						binary.BigEndian.PutUint32(bIP, bcast)
						firstIP := make(net.IP, 4)
						binary.BigEndian.PutUint32(firstIP, start+1)
						lastIP := make(net.IP, 4)
						binary.BigEndian.PutUint32(lastIP, bcast-1)
						setOut(fmt.Sprintf("Input IP:   %s\nNetwork:    %s/%d\nNetmask:    %s\nBroadcast:  %s\nFirst Host: %s\nLast Host:  %s\nTotal IPs:  %d (Usable: %d)",
							ip.String(), ipNet.IP.String(), ones, net.IP(ipNet.Mask).String(), bIP.String(), firstIP.String(), lastIP.String(), hosts, usable))
						return
					}
					setOut(fmt.Sprintf("IP: %s\nNetwork: %s\nPrefix: /%d", ip.String(), ipNet.String(), ones))
				},
			}),
		)
	case "timestamp":
		actions = append(actions,
			fluidui.NewButton("Now", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					now := time.Now()
					inProp.Set(strconv.FormatInt(now.Unix(), 10))
					outProp.Set(fmt.Sprintf("Unix (s):  %d\nUnix (ms): %d\nRFC3339:   %s\nLocal:     %s",
						now.Unix(), now.UnixMilli(), now.Format(time.RFC3339), now.Format("2006-01-02 15:04:05")))
				},
			}),
			fluidui.NewButton("Parse Unix", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					n, err := strconv.ParseInt(strings.TrimSpace(inProp.Get()), 10, 64)
					if err != nil {
						outProp.Set("Invalid unix timestamp")
						return
					}
					if n > 1e12 {
						n /= 1000
					}
					t := time.Unix(n, 0)
					outProp.Set(fmt.Sprintf("UTC:   %s\nLocal: %s", t.UTC().Format(time.RFC3339), t.Format("2006-01-02 15:04:05")))
				},
			}),
		)
	case "yaml":
		actions = append(actions,
			fluidui.NewButton("YAML -> JSON", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					out, err := tt.nui.app.YamlToJson(inProp.Get())
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(out)
					}
				},
			}),
			fluidui.NewButton("JSON -> YAML", fluidui.ButtonProps{
				Variant: fluidui.Secondary,
				OnClick: func() {
					out, err := tt.nui.app.JsonToYaml(inProp.Get())
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(out)
					}
				},
			}),
		)
	case "cron":
		actions = append(actions,
			fluidui.NewButton("Next 10 Runs", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					runs, err := tt.nui.app.CronNextRuns(strings.TrimSpace(inProp.Get()), 10)
					if err != nil {
						outProp.Set("Error: " + err.Error())
					} else {
						outProp.Set(strings.Join(runs, "\n"))
					}
				},
			}),
		)
	case "uuid":
		actions = append(actions,
			fluidui.NewButton("Generate 5 UUIDs", fluidui.ButtonProps{
				Variant: fluidui.Default,
				OnClick: func() {
					var ids []string
					for i := 0; i < 5; i++ {
						ids = append(ids, uuid.NewString())
					}
					outProp.Set(strings.Join(ids, "\n"))
				},
			}),
		)
	}

	actions = append(actions,
		fluidui.NewButton(tt.nui.T("common.copy"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.Copy, Options: fluidui.IconOptions{}},
			OnClick: func() {
				txt := outProp.Get()
				if txt != "" && tt.nui.w3app != nil {
					tt.nui.w3app.Clipboard.SetText(txt)
					tt.nui.toast(tt.nui.T("common.copy"), "", fluidui.Default)
				}
			},
		}).ID("tools-copy-out"),
	)

	workspace := fluidui.FlexColumn(
		fluidui.Text(tt.nui.T("tools.input")).FontSize(12).Weight(600).Color(p.TextMuted),
		fluidui.Textarea().ID("tools-input").BindValue(inProp).Height(fluidui.Px(180)).Width(fluidui.Percent(100)),
		fluidui.FlexRow(actions...).Wrap().Gap(8),
		fluidui.Text(tt.nui.T("tools.output")).FontSize(12).Weight(600).Color(p.TextMuted),
		fluidui.Textarea().ID("tools-output").BindValue(outProp).Grow(1).Fill(),
	).Gap(10).Padding(16).Grow(1).Fill()

	return fluidui.FlexRow(leftNav, workspace).ID("tools-tab-root").Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// --- Dock Side Panels (Quick Commands, Macros, Notes, Tunnels, History) ---

func (n *NativeUI) sendToActiveTerminal(cmd string) {
	t := n.activeTab()
	if t != nil && t.termCtrl != nil {
		t.termCtrl.sendCommand(cmd)
		return
	}
	n.toast(n.T("header.connections"), "No active terminal tab", fluidui.Default)
}

func (n *NativeUI) buildQuickCommandsPanel() fluidui.Element {
	p := n.palette
	data, err := n.app.LoadQuickCommands()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	addBtn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			n.menuItem("add-cmd", "quickCommands.addCommand", lucide.Plus),
			n.menuItem("add-grp", "quickCommands.addGroup", lucide.BookmarkPlus),
		},
		OnAction: func(act string) {
			switch act {
			case "add-cmd":
				n.showEditQuickCommandDialog(nil, "")
			case "add-grp":
				n.showAddQuickCommandGroupDialog()
			}
		},
	}).ID("qc-add-menu").Size(28, 28).NoShrink()
	addBtn.Widget.Icons.Leading = lucide.Plus
	addBtn.Widget.PopupBounds.W = 156

	header := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.qcSearch,
			Placeholder: n.T("quickCommands.searchPlaceholder"),
			OnChange: func(v string) {
				n.qcSearch = v
				n.renderSidebar()
			},
		}).ID("qc-search-input").Grow(1).Height(fluidui.Px(30)),
		addBtn,
	).Gap(6).Padding(8, 8, 6, 8).Align(fluidui.AlignCenter).NoShrink()

	q := strings.ToLower(strings.TrimSpace(n.qcSearch))
	matches := func(c store.QuickCommand) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(c.Name), q) ||
			strings.Contains(strings.ToLower(c.Command), q) ||
			strings.Contains(strings.ToLower(c.Remark), q)
	}

	deleteCmd := func(c store.QuickCommand) {
		label := c.Name
		if label == "" {
			label = c.Command
		}
		n.confirmAction(n.T("quickCommands.deleteCommand"), label, func() {
			go func() {
				n.storeWrite.Lock()
				defer n.storeWrite.Unlock()
				d, err := n.app.LoadQuickCommands()
				if err != nil {
					return
				}
				var kept []store.QuickCommand
				for _, x := range d.Commands {
					if x.ID != c.ID {
						kept = append(kept, x)
					}
				}
				d.Commands = kept
				_ = n.app.SaveQuickCommands(d)
				n.post(n.renderSidebar)
			}()
		})
	}

	copyCmd := func(c store.QuickCommand) {
		if n.w3app != nil {
			n.w3app.Clipboard.SetText(c.Command)
			n.toast(n.T("quickCommands.copied"), "", fluidui.Default)
		}
	}

	buildCmdRow := func(idx int, c store.QuickCommand, indented bool) fluidui.Element {
		preview := strings.Join(strings.Fields(c.Command), " ")
		var textCol fluidui.Element
		if strings.TrimSpace(c.Name) != "" {
			textCol = fluidui.FlexColumn(
				fluidui.Text(c.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
				fluidui.Text(preview).FontSize(12).Color(p.TextMuted).Truncate(true),
			).Gap(2).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true)
		} else {
			textCol = fluidui.FlexColumn(
				fluidui.Text(preview).FontSize(13).Color(p.TextPrimary).Truncate(true),
			).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true)
		}

		actions := fluidui.FlexRow(
			hoverIconBtn(fmt.Sprintf("qc-run-%d", idx), lucide.Play, 15, 26, p.TextSecondary, p.Accent, n.T("quickCommands.run"), func() {
				n.sendToActiveTerminal(c.Command + "\r")
			}),
			hoverIconBtn(fmt.Sprintf("qc-paste-%d", idx), lucide.Clipboard, 15, 26, p.TextSecondary, p.Accent, n.T("common.paste"), func() {
				n.sendToActiveTerminal(c.Command)
			}),
			hoverIconBtn(fmt.Sprintf("qc-copy-%d", idx), lucide.Copy, 15, 26, p.TextSecondary, p.Accent, n.T("common.copy"), func() {
				copyCmd(c)
			}),
		).ID(fmt.Sprintf("qc-actions-%d", idx)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		leftPad := 10.0
		if indented {
			leftPad = 20.0
		}
		row := fluidui.FlexRow(
			clickable(
				fluidui.FlexRow(textCol).ID(fmt.Sprintf("qc-click-%d", idx)).Height(fluidui.Px(46)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true),
				func() { n.sendToActiveTerminal(c.Command + "\r") },
			),
			actions,
		).ID(fmt.Sprintf("qc-row-%d", idx)).
			Gap(4).Height(fluidui.Px(50)).Padding(0, 8, 0, leftPad).
			Align(fluidui.AlignCenter).Radius(8).ClipContent(true).
			Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = attachHoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.menuItem("run", "quickCommands.run", lucide.Play),
				n.menuItem("paste", "common.paste", lucide.Clipboard),
				n.menuItem("copy", "common.copy", lucide.Copy),
				{Kind: fluidui.MenuSeparator},
				n.menuItem("edit", "quickCommands.editCommand", lucide.Pencil),
				{Value: "delete", Label: n.T("quickCommands.deleteCommand"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					n.sendToActiveTerminal(c.Command + "\r")
				case "paste":
					n.sendToActiveTerminal(c.Command)
				case "copy":
					copyCmd(c)
				case "edit":
					cCopy := c
					n.showEditQuickCommandDialog(&cCopy, c.GroupID)
				case "delete":
					deleteCmd(c)
				}
			},
		}
		return fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("qc-ctx-%d", idx)).Height(fluidui.Px(50)).Fluid().NoShrink()
	}

	var rows []fluidui.Element
	rowIdx := 0
	if len(data.Groups) > 0 {
		validGroups := make(map[string]bool, len(data.Groups))
		for _, g := range data.Groups {
			validGroups[g.ID] = true
			grp := g
			var grpCmds []store.QuickCommand
			for _, c := range data.Commands {
				if c.GroupID == grp.ID && matches(c) {
					grpCmds = append(grpCmds, c)
				}
			}
			if q != "" && len(grpCmds) == 0 {
				continue
			}
			expKey := "qc-grp:" + grp.ID
			expanded := n.groupOpen(expKey)
			if q != "" {
				expanded = true
			}
			chev := lucide.ChevronRight
			if expanded {
				chev = lucide.ChevronDown
			}
			rows = append(rows, clickable(fluidui.FlexRow(
				fluidui.NewIcon(chev, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(grp.Name).FontSize(13).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
				fluidui.Text(fmt.Sprintf("%d", len(grpCmds))).FontSize(11).Color(p.TextDisabled).NoShrink(),
			).ID("qc-grp-hdr-"+grp.ID).Gap(6).Height(fluidui.Px(32)).Padding(0, 8, 0, 6).Align(fluidui.AlignCenter).Radius(6).NoShrink(), func() {
				n.expandedGroups[expKey] = !n.groupOpen(expKey)
				n.renderSidebar()
			}))
			if expanded {
				for _, c := range grpCmds {
					rows = append(rows, buildCmdRow(rowIdx, c, true))
					rowIdx++
				}
			}
		}
		var ungrouped []store.QuickCommand
		for _, c := range data.Commands {
			if (c.GroupID == "" || !validGroups[c.GroupID]) && matches(c) {
				ungrouped = append(ungrouped, c)
			}
		}
		if len(ungrouped) > 0 {
			expKey := "qc-grp:__ungrouped__"
			expanded := n.groupOpen(expKey)
			if q != "" {
				expanded = true
			}
			chev := lucide.ChevronRight
			if expanded {
				chev = lucide.ChevronDown
			}
			rows = append(rows, clickable(fluidui.FlexRow(
				fluidui.NewIcon(chev, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(n.T("quickCommands.noGroup")).FontSize(13).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
				fluidui.Text(fmt.Sprintf("%d", len(ungrouped))).FontSize(11).Color(p.TextDisabled).NoShrink(),
			).ID("qc-grp-hdr-ungrouped").Gap(6).Height(fluidui.Px(32)).Padding(0, 8, 0, 6).Align(fluidui.AlignCenter).Radius(6).NoShrink(), func() {
				n.expandedGroups[expKey] = !n.groupOpen(expKey)
				n.renderSidebar()
			}))
			if expanded {
				for _, c := range ungrouped {
					rows = append(rows, buildCmdRow(rowIdx, c, true))
					rowIdx++
				}
			}
		}
	} else {
		for _, c := range data.Commands {
			if !matches(c) {
				continue
			}
			rows = append(rows, buildCmdRow(rowIdx, c, false))
			rowIdx++
		}
	}

	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("quickCommands.empty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.FlexColumn(
		header,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
			fluidui.FlexColumn(rows...).Gap(2).Padding(2, 8, 8, 8).Fluid(),
		).Grow(1).Fill(),
	).Grow(1).Fill()
}

func (n *NativeUI) showAddQuickCommandDialog() {
	n.showEditQuickCommandDialog(nil, "")
}

func (n *NativeUI) showEditQuickCommandDialog(edit *store.QuickCommand, defaultGroupID string) {
	nameProp := fluidui.NewProperty("")
	cmdProp := fluidui.NewProperty("")
	remarkProp := fluidui.NewProperty("")
	if edit != nil {
		nameProp.Set(edit.Name)
		cmdProp.Set(edit.Command)
		remarkProp.Set(edit.Remark)
	}
	title := n.T("quickCommands.addCommand")
	if edit != nil {
		title = n.T("quickCommands.editCommand")
	}
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.name")}, fluidui.Input().ID("qc-new-name").BindValue(nameProp).Placeholder(n.T("quickCommands.namePlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.command")}, fluidui.Textarea().ID("qc-new-cmd").BindValue(cmdProp).Placeholder(n.T("quickCommands.commandPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(96))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.remark")}, fluidui.Input().ID("qc-new-remark").BindValue(remarkProp).Placeholder(n.T("quickCommands.remarkPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: n.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			cmd := strings.TrimSpace(cmdProp.Get())
			remark := strings.TrimSpace(remarkProp.Get())
			if cmd == "" {
				n.toast(n.T("quickCommands.command"), n.T("quickCommands.commandRequired"), fluidui.Destructive)
				return
			}
			n.closeModal()
			go func() {
				n.storeWrite.Lock()
				defer n.storeWrite.Unlock()
				d, _ := n.app.LoadQuickCommands()
				if edit != nil {
					for i := range d.Commands {
						if d.Commands[i].ID == edit.ID {
							d.Commands[i].Name = name
							d.Commands[i].Command = cmd
							d.Commands[i].Remark = remark
							break
						}
					}
				} else {
					d.Commands = append(d.Commands, store.QuickCommand{
						ID:      "qc-" + uuid.NewString()[:8],
						Name:    name,
						Command: cmd,
						Remark:  remark,
						GroupID: defaultGroupID,
					})
				}
				if err := n.app.SaveQuickCommands(d); err != nil {
					n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
					return
				}
				n.post(n.renderSidebar)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	n.showModal("add-quick-cmd", title, "", 460, body, footer)
}

func (n *NativeUI) showAddQuickCommandGroupDialog() {
	nameProp := fluidui.NewProperty("")
	body := fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.groupName")},
		fluidui.Input().ID("qc-grp-name").BindValue(nameProp).Placeholder(n.T("quickCommands.groupName")).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
	).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: n.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			nm := strings.TrimSpace(nameProp.Get())
			if nm == "" {
				return
			}
			n.closeModal()
			go func() {
				n.storeWrite.Lock()
				defer n.storeWrite.Unlock()
				d, _ := n.app.LoadQuickCommands()
				d.Groups = append(d.Groups, store.QuickCommandGroup{
					ID:        "qcg-" + uuid.NewString()[:8],
					Name:      nm,
					SortOrder: len(d.Groups),
				})
				_ = n.app.SaveQuickCommands(d)
				n.post(n.renderSidebar)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	n.showModal("add-quick-cmd-grp", n.T("quickCommands.addGroup"), "", 380, body, footer)
}

func (n *NativeUI) buildMacrosPanel() fluidui.Element {
	p := n.palette
	data, err := n.app.LoadMacros()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	var rows []fluidui.Element
	for i, m := range data.Macros {
		macro := m
		var joined strings.Builder
		for _, step := range macro.Steps {
			joined.WriteString(step.Text)
		}
		rawText := joined.String()
		runMacro := func() {
			for _, step := range macro.Steps {
				if step.Text != "" {
					n.sendToActiveTerminal(step.Text)
				}
			}
		}
		pasteMacro := func() {
			if rawText != "" {
				n.sendToActiveTerminal(strings.TrimRight(rawText, "\r\n"))
			}
		}
		copyMacro := func() {
			if n.w3app != nil && rawText != "" {
				n.w3app.Clipboard.SetText(rawText)
				n.toast(n.T("quickCommands.copied"), "", fluidui.Default)
			}
		}

		actions := fluidui.FlexRow(
			hoverIconBtn(fmt.Sprintf("macro-run-%d", i), lucide.Play, 15, 26, p.TextSecondary, p.Accent, n.T("quickCommands.run"), runMacro),
			hoverIconBtn(fmt.Sprintf("macro-paste-%d", i), lucide.Clipboard, 15, 26, p.TextSecondary, p.Accent, n.T("common.paste"), pasteMacro),
			hoverIconBtn(fmt.Sprintf("macro-copy-%d", i), lucide.Copy, 15, 26, p.TextSecondary, p.Accent, n.T("common.copy"), copyMacro),
		).ID(fmt.Sprintf("macro-actions-%d", i)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		row := fluidui.FlexRow(
			clickable(fluidui.FlexRow(
				fluidui.NewIcon(lucide.CircleDot, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(macro.Name).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
			).ID(fmt.Sprintf("macro-click-%d", i)).Gap(8).Height(fluidui.Px(42)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true), runMacro),
			actions,
		).ID(fmt.Sprintf("macro-row-%d", i)).Gap(4).Height(fluidui.Px(44)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(8).ClipContent(true).Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = attachHoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.menuItem("run", "quickCommands.run", lucide.Play),
				n.menuItem("paste", "common.paste", lucide.Clipboard),
				n.menuItem("copy", "common.copy", lucide.Copy),
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					runMacro()
				case "paste":
					pasteMacro()
				case "copy":
					copyMacro()
				}
			},
		}
		rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("macro-ctx-%d", i)).Height(fluidui.Px(44)).Fluid().NoShrink())
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("sidebar.noSearchResults")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(2).Padding(6, 8, 8, 8).Fluid(),
	).Grow(1).Fill()
}

func (n *NativeUI) buildNotesPanel() fluidui.Element {
	p := n.palette
	data, err := n.app.LoadNotes()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	activeIdx := 0
	if n.activeNoteID != "" {
		for i, nt := range data.Notes {
			if nt.ID == n.activeNoteID {
				activeIdx = i
				break
			}
		}
	}
	var curID, curTitle, curContent string
	if len(data.Notes) > 0 {
		curID = data.Notes[activeIdx].ID
		curTitle = data.Notes[activeIdx].Title
		curContent = data.Notes[activeIdx].Content
		n.activeNoteID = curID
	}

	var noteOpts []fluidui.SelectOption
	for _, nt := range data.Notes {
		lbl := nt.Title
		if lbl == "" {
			lbl = "Untitled"
		}
		noteOpts = append(noteOpts, fluidui.SelectOption{Value: nt.ID, Label: lbl})
	}

	topControls := []fluidui.Element{}
	if len(noteOpts) > 0 {
		topControls = append(topControls, fluidui.NewSelect(fluidui.SelectProps{
			Value:   curID,
			Options: noteOpts,
			OnChange: func(v string) {
				n.activeNoteID = v
				n.renderSidebar()
			},
		}).ID("notes-selector").Grow(1).Height(fluidui.Px(28)))
	} else {
		topControls = append(topControls, fluidui.Text(n.T("notes.notesTab")).FontSize(12).Color(p.TextSecondary).Grow(1))
	}
	topControls = append(topControls,
		iconBtn("notes-add-btn", lucide.Plus, 14, 24, p.TextSecondary, func() {
			go func() {
				n.storeWrite.Lock()
				defer n.storeWrite.Unlock()
				d, _ := n.app.LoadNotes()
				newID := uuid.NewString()
				d.Notes = append([]store.Note{{ID: newID, Title: fmt.Sprintf("Note %d", len(d.Notes)+1), Content: ""}}, d.Notes...)
				if err := n.app.SaveNotes(d); err != nil {
					n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
					return
				}
				n.post(func() {
					n.activeNoteID = newID
					n.renderSidebar()
				})
			}()
		}),
	)
	if curID != "" {
		delID, delTitle := curID, curTitle
		topControls = append(topControls, iconBtn("notes-del-btn", lucide.Trash, 13, 24, p.Error, func() {
			n.confirmAction(n.T("common.delete"), delTitle, func() {
				go func() {
					n.storeWrite.Lock()
					defer n.storeWrite.Unlock()
					d, err := n.app.LoadNotes()
					if err != nil {
						return
					}
					var kept []store.Note
					for _, x := range d.Notes {
						if x.ID != delID {
							kept = append(kept, x)
						}
					}
					d.Notes = kept
					_ = n.app.SaveNotes(d)
					n.post(func() {
						n.activeNoteID = ""
						n.renderSidebar()
					})
				}()
			})
		}))
	}

	titleProp := fluidui.NewProperty(curTitle)
	noteProp := fluidui.NewProperty(curContent)
	return fluidui.FlexColumn(
		fluidui.FlexRow(topControls...).Gap(4).Align(fluidui.AlignCenter).NoShrink(),
		fluidui.Input().ID("notes-title-input").BindValue(titleProp).Placeholder("Title").Height(fluidui.Px(28)).NoShrink(),
		fluidui.Textarea().ID("notes-area").BindValue(noteProp).Placeholder(n.T("notes.notesTab")).Grow(1).Fill(),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				ttl := strings.TrimSpace(titleProp.Get())
				if ttl == "" {
					ttl = "Notes"
				}
				txt := noteProp.Get()
				targetID := curID
				go func() {
					n.storeWrite.Lock()
					defer n.storeWrite.Unlock()
					d, err := n.app.LoadNotes()
					if err != nil {
						n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						return
					}
					found := false
					for i := range d.Notes {
						if d.Notes[i].ID == targetID {
							d.Notes[i].Title = ttl
							d.Notes[i].Content = txt
							found = true
							break
						}
					}
					if !found {
						newID := uuid.NewString()
						d.Notes = append(d.Notes, store.Note{ID: newID, Title: ttl, Content: txt})
						targetID = newID
					}
					if err := n.app.SaveNotes(d); err != nil {
						n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						return
					}
					n.toast(n.T("common.save"), "", fluidui.Default)
					n.post(func() {
						n.activeNoteID = targetID
						n.renderSidebar()
					})
				}()
			},
		}).ID("notes-save-btn").Height(fluidui.Px(28)),
	).Gap(6).Padding(8).Grow(1).Fill().Background(fluidui.Solid(p.BgTitlebar))
}

func (n *NativeUI) buildTunnelsPanel() fluidui.Element {
	p := n.palette
	data, err := n.app.LoadTunnels()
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
						if _, err := n.app.StartTunnel(t.ID, "", ""); err != nil {
							n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							n.toast(n.T("tunnels.statusRunning"), t.Name, fluidui.Default)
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
						if err := n.app.StopTunnel(t.ID); err != nil {
							n.toast(n.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							n.toast(n.T("tunnels.statusStopped"), t.Name, fluidui.Default)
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
func (n *NativeUI) commandTargets() []*uiTerminalTab {
	var targets []*uiTerminalTab
	seen := map[string]bool{}
	add := func(tc *uiTerminalTab) {
		if tc == nil || tc.tab.closed || tc.sessionID == "" || tc.tab.Status != session.StatusConnected || seen[tc.sessionID] {
			return
		}
		seen[tc.sessionID] = true
		targets = append(targets, tc)
	}
	for _, tab := range n.tabs {
		if n.commandScope != "all" && tab != n.activeTab() {
			continue
		}
		if n.commandScope == "current" {
			current := tab.termCtrl
			for _, tc := range tab.wsPanes {
				if tc == n.lastPane || current == nil {
					current = tc
				}
			}
			add(current)
		} else {
			add(tab.termCtrl)
			for _, tc := range tab.wsPanes {
				add(tc)
			}
		}
	}
	return targets
}
func (n *NativeUI) buildCommandSendPanel() fluidui.Element {
	cmdProp := n.commandDraft
	sendNow := func() {
		payload := cmdProp.Get()
		if strings.TrimSpace(payload) == "" {
			return
		}
		if n.commandAppend && !strings.HasSuffix(payload, "\r") && !strings.HasSuffix(payload, "\n") {
			payload += "\r"
		}
		targets := n.commandTargets()
		if len(targets) == 0 {
			n.toast(n.T("sidebar.commandSend"), n.T("commandSend.noTarget"), fluidui.Default)
			return
		}
		for _, tc := range targets {
			tc.sendCommand(payload)
		}
		if len(targets) > 1 {
			n.toast(n.T("sidebar.commandSend"), n.T("commandSend.sent", "n", strconv.Itoa(len(targets))), fluidui.Default)
		}
	}
	controls := fluidui.FlexRow(
		fluidui.NewSelect(fluidui.SelectProps{
			Value: n.commandScope,
			Options: []fluidui.SelectOption{
				{Value: "current", Label: n.T("commandSend.scopeCurrent")},
				{Value: "workspace", Label: n.T("commandSend.scopeWorkspace")}, {Value: "all", Label: n.T("commandSend.scopeAllTabs")},
			},
			OnChange: func(v string) { n.commandScope = v },
		}).ID("cmdsend-scope").Width(fluidui.Px(160)).Height(fluidui.Px(28)),
		fluidui.NewCheckbox(fluidui.CheckboxProps{Checked: n.commandAppend, OnChange: func(v bool) {
			n.commandAppend = v
			if n.app.localStateStore == nil {
				return
			}
			n.storeWrite.Lock()
			defer n.storeWrite.Unlock()
			ls, err := n.app.localStateStore.Load()
			if err == nil {
				ls.CommandSendAppendEnter = &v
				err = n.app.SaveLocalState(ls)
			}
			if err != nil {
				n.toast(n.T("common.save"), err.Error(), fluidui.Destructive)
			}
		}}).ID("cmdsend-enter"), fluidui.Text(n.T("commandSend.appendEnter")).FontSize(12).Color(n.palette.TextPrimary),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("commandSend.clear"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			OnClick: func() { cmdProp.Set("") },
		}).ID("cmdsend-clear").Height(fluidui.Px(28)),
		fluidui.NewButton(n.T("commandSend.send"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			Icons:   fluidui.IconSlots{Leading: lucide.Send, Options: fluidui.IconOptions{}},
			OnClick: sendNow,
		}).ID("cmdsend-send").Height(fluidui.Px(28)),
	).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()

	return fluidui.FlexColumn(
		fluidui.Textarea().ID("cmdsend-input").BindValue(cmdProp).Placeholder(n.T("quickCommands.commandPlaceholder")).Grow(1).Fill(),
		controls,
	).Gap(8).Padding(10, 12, 10, 12).Grow(1).Fill()
}

func (n *NativeUI) buildHistoryPanel() fluidui.Element {
	p := n.palette
	entries, err := n.app.LoadTerminalHistory()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}

	header := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.historySearch,
			Placeholder: n.T("settings.historySearchPlaceholder"),
			OnChange: func(v string) {
				n.historySearch = v
				n.renderSidebar()
			},
		}).ID("hist-search-input").Grow(1).Height(fluidui.Px(30)),
		hoverIconBtn("hist-clear-all", lucide.Trash, 15, 28, p.TextMuted, p.Error, n.T("settings.historyClearAll"), func() {
			n.confirmAction(n.T("settings.historyClearAll"), n.T("settings.historyClearAllConfirm"), func() {
				go func() {
					_ = n.app.SaveTerminalHistory(nil)
					n.post(n.renderSidebar)
				}()
			})
		}),
	).Gap(6).Padding(8, 8, 6, 8).Align(fluidui.AlignCenter).NoShrink()

	q := strings.ToLower(strings.TrimSpace(n.historySearch))
	var rows []fluidui.Element
	rowIdx := 0
	for _, e := range entries {
		cmd := e.Command
		if q != "" && !strings.Contains(strings.ToLower(cmd), q) {
			continue
		}
		idx := rowIdx
		rowIdx++
		preview := strings.Join(strings.Fields(cmd), " ")

		actions := fluidui.FlexRow(
			hoverIconBtn(fmt.Sprintf("hist-run-%d", idx), lucide.Play, 15, 26, p.TextSecondary, p.Accent, n.T("quickCommands.run"), func() {
				n.sendToActiveTerminal(cmd + "\r")
			}),
			hoverIconBtn(fmt.Sprintf("hist-paste-%d", idx), lucide.Clipboard, 15, 26, p.TextSecondary, p.Accent, n.T("common.paste"), func() {
				n.sendToActiveTerminal(cmd)
			}),
			hoverIconBtn(fmt.Sprintf("hist-copy-%d", idx), lucide.Copy, 15, 26, p.TextSecondary, p.Accent, n.T("common.copy"), func() {
				if n.w3app != nil {
					n.w3app.Clipboard.SetText(cmd)
					n.toast(n.T("quickCommands.copied"), "", fluidui.Default)
				}
			}),
		).ID(fmt.Sprintf("hist-actions-%d", idx)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		row := fluidui.FlexRow(
			clickable(fluidui.FlexRow(
				fluidui.Text(preview).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
			).ID(fmt.Sprintf("hist-click-%d", idx)).Height(fluidui.Px(38)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true), func() {
				n.sendToActiveTerminal(cmd + "\r")
			}),
			actions,
		).ID(fmt.Sprintf("hist-row-%d", idx)).Gap(4).Height(fluidui.Px(40)).Padding(0, 8, 0, 12).Align(fluidui.AlignCenter).Radius(8).ClipContent(true).Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = attachHoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.menuItem("run", "quickCommands.run", lucide.Play),
				n.menuItem("paste", "common.paste", lucide.Clipboard),
				n.menuItem("copy", "common.copy", lucide.Copy),
				{Kind: fluidui.MenuSeparator},
				n.menuItem("save-qc", "quickCommands.saveAs", lucide.Zap),
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					n.sendToActiveTerminal(cmd + "\r")
				case "paste":
					n.sendToActiveTerminal(cmd)
				case "copy":
					if n.w3app != nil {
						n.w3app.Clipboard.SetText(cmd)
						n.toast(n.T("quickCommands.copied"), "", fluidui.Default)
					}
				case "save-qc":
					n.showEditQuickCommandDialog(&store.QuickCommand{Command: cmd}, "")
				}
			},
		}
		rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("hist-ctx-%d", idx)).Height(fluidui.Px(40)).Fluid().NoShrink())
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("settings.historyEmpty")).FontSize(13).Color(p.TextMuted).Padding(16))
	}
	return fluidui.FlexColumn(
		header,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
			fluidui.FlexColumn(rows...).Gap(2).Padding(2, 8, 8, 8).Fluid(),
		).Grow(1).Fill(),
	).Grow(1).Fill()
}

// --- Utility Dialogs (Netscan, PacketCap, Firewall, LocalServices) ---

func (n *NativeUI) showNetscanDialog() {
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
	n.showModal("dlg-netscan", n.T("netscan.title"), "", 540, body, fluidui.FlexRow())
}

func (n *NativeUI) showPacketCapDialog() {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Packet Capture controls are bound to backend/packetcap.").Color(n.palette.TextSecondary),
	).Gap(10).Width(fluidui.Percent(100))
	n.showModal("dlg-packetcap", n.T("packetcap.title"), "", 480, body, fluidui.FlexRow())
}

func (n *NativeUI) showFirewallDialog() {
	body := fluidui.FlexColumn(
		fluidui.Text("Native Firewall manager is bound to backend/firewall.").Color(n.palette.TextSecondary),
	).Gap(10).Width(fluidui.Percent(100))
	n.showModal("dlg-firewall", n.T("firewall.title"), "", 480, body, fluidui.FlexRow())
}

func (n *NativeUI) showLocalServicesDialog() {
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
						id, err := n.app.StartHTTPServer(dirProp.Get(), pVal, true, 0)
						n.post(func() {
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
		fluidui.Text("").BindText(statusProp).FontSize(12).Color(n.palette.Accent),
	).Gap(10).Width(fluidui.Percent(100))
	n.showModal("dlg-localsrv", n.T("localsrv.title"), "", 500, body, fluidui.FlexRow())
}
