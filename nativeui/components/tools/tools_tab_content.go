//go:build fluidui && !server && !android

package tools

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
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Tab struct {
	nui    *workspace.Context
	active string // "json" | "base64" | "url" | "hash" | "timestamp" | "uuid"
	input  string
	output string
}

func New(nui *workspace.Context) *Tab {
	return &Tab{
		nui:    nui,
		active: "json",
	}
}

func (tt *Tab) Build() fluidui.Element {
	p := tt.nui.Palette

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
				tt.nui.RenderActiveTab()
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
					out, err := tt.nui.App.YamlToJson(inProp.Get())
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
					out, err := tt.nui.App.JsonToYaml(inProp.Get())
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
					runs, err := tt.nui.App.CronNextRuns(strings.TrimSpace(inProp.Get()), 10)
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
				if txt != "" && tt.nui.Desktop != nil {
					tt.nui.Desktop.Clipboard.SetText(txt)
					tt.nui.Toast(tt.nui.T("common.copy"), "", fluidui.Default)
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
