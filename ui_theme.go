//go:build fluidui && !server && !android

package main

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/store"
)

// uiPalette holds the exact uniTerm CSS design tokens from frontend/src/style.css
// so every FluidUI surface, border, text, and category icon matches 1:1.
type uiPalette struct {
	Dark bool

	BgBase     color.NRGBA
	BgElevated color.NRGBA
	BgSurface  color.NRGBA
	BgOverlay  color.NRGBA
	BgHover    color.NRGBA
	BgActive   color.NRGBA
	BgTitlebar color.NRGBA

	TextPrimary   color.NRGBA
	TextSecondary color.NRGBA
	TextMuted     color.NRGBA
	TextDisabled  color.NRGBA

	Accent       color.NRGBA
	AccentSubtle color.NRGBA
	OnAccent     color.NRGBA

	Success color.NRGBA
	Warning color.NRGBA
	Error   color.NRGBA
	Info    color.NRGBA

	BorderSubtle   color.NRGBA
	BorderHairline color.NRGBA
	BorderHover    color.NRGBA

	CatTerminal     color.NRGBA
	CatFileTransfer color.NRGBA
	CatRemote       color.NRGBA
	CatSQL          color.NRGBA
	CatNoSQL        color.NRGBA
	CatContainer    color.NRGBA
	CatGroup        color.NRGBA
	CatOther        color.NRGBA

	Chart [5]color.NRGBA
}

func nrgba(hex uint32, alpha ...uint8) color.NRGBA {
	a := uint8(255)
	if len(alpha) > 0 {
		a = alpha[0]
	}
	return color.NRGBA{
		R: uint8((hex >> 16) & 0xff),
		G: uint8((hex >> 8) & 0xff),
		B: uint8(hex & 0xff),
		A: a,
	}
}

func parseHexNRGBA(s string, fallback color.NRGBA) color.NRGBA {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	if len(s) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	return nrgba(uint32(v))
}

func darkPalette() uiPalette {
	return uiPalette{
		Dark:            true,
		BgBase:          nrgba(0x101010),
		BgElevated:      nrgba(0x252525),
		BgSurface:       nrgba(0x303030),
		BgOverlay:       nrgba(0x383838),
		BgHover:         nrgba(0x404040),
		BgActive:        nrgba(0x484848),
		BgTitlebar:      nrgba(0x181818),
		TextPrimary:     nrgba(0xf4f4f4),
		TextSecondary:   nrgba(0xdedede),
		TextMuted:       nrgba(0xb8b8b8),
		TextDisabled:    nrgba(0x888888),
		Accent:          nrgba(0x3794ff),
		AccentSubtle:    nrgba(0x3794ff, 31),
		OnAccent:        nrgba(0xffffff),
		Success:         nrgba(0x34d399),
		Warning:         nrgba(0xf59e0b),
		Error:           nrgba(0xf87171),
		Info:            nrgba(0x4c9df0),
		BorderSubtle:    nrgba(0x484848),
		BorderHairline:  nrgba(0x262626),
		BorderHover:     nrgba(0x606060),
		CatTerminal:     nrgba(0x3794ff),
		CatFileTransfer: nrgba(0x34d399),
		CatRemote:       nrgba(0xb48bf5),
		CatSQL:          nrgba(0x2dd4bf),
		CatNoSQL:        nrgba(0xf472b6),
		CatContainer:    nrgba(0x8ea6f8),
		CatGroup:        nrgba(0xf59e0b),
		CatOther:        nrgba(0xdedede),
		Chart: [5]color.NRGBA{
			nrgba(0x4ade80),
			nrgba(0x60a5fa),
			nrgba(0xfbbf24),
			nrgba(0xa78bfa),
			nrgba(0xc4b5fd),
		},
	}
}

func lightPalette() uiPalette {
	return uiPalette{
		Dark:            false,
		BgBase:          nrgba(0xffffff),
		BgElevated:      nrgba(0xf8f8f8),
		BgSurface:       nrgba(0xebebeb),
		BgOverlay:       nrgba(0xf2f2f2),
		BgHover:         nrgba(0xe2e2e2),
		BgActive:        nrgba(0xd8d8d8),
		BgTitlebar:      nrgba(0xededed),
		TextPrimary:     nrgba(0x101010),
		TextSecondary:   nrgba(0x262626),
		TextMuted:       nrgba(0x505050),
		TextDisabled:    nrgba(0x777777),
		Accent:          nrgba(0x0078d4),
		AccentSubtle:    nrgba(0x0078d4, 20),
		OnAccent:        nrgba(0xffffff),
		Success:         nrgba(0x107c41),
		Warning:         nrgba(0xe07b00),
		Error:           nrgba(0xd13438),
		Info:            nrgba(0x006ab1),
		BorderSubtle:    nrgba(0xd4d4d4),
		BorderHairline:  nrgba(0xe4e4e4),
		BorderHover:     nrgba(0xb3b3b3),
		CatTerminal:     nrgba(0x0078d4),
		CatFileTransfer: nrgba(0x107c41),
		CatRemote:       nrgba(0x7c3aed),
		CatSQL:          nrgba(0x0d9488),
		CatNoSQL:        nrgba(0xdb2777),
		CatContainer:    nrgba(0x4f46e5),
		CatGroup:        nrgba(0xe07b00),
		CatOther:        nrgba(0x262626),
		Chart: [5]color.NRGBA{
			nrgba(0x16a34a),
			nrgba(0x2563eb),
			nrgba(0xd97706),
			nrgba(0x7c3aed),
			nrgba(0xa78bfa),
		},
	}
}

type uiAccentPreset struct {
	ID       string
	LabelKey string
	DarkHex  uint32
	LightHex uint32
}

var uiAccentPresets = []uiAccentPreset{
	{ID: "default", LabelKey: "settings.themeColorDefault", DarkHex: 0x3794ff, LightHex: 0x0078d4},
	{ID: "blue", LabelKey: "settings.themeColorBlue", DarkHex: 0x3b82f6, LightHex: 0x2563eb},
	{ID: "cyan", LabelKey: "settings.themeColorCyan", DarkHex: 0x06b6d4, LightHex: 0x0891b2},
	{ID: "green", LabelKey: "settings.themeColorGreen", DarkHex: 0x10b981, LightHex: 0x059669},
	{ID: "purple", LabelKey: "settings.themeColorPurple", DarkHex: 0x8b5cf6, LightHex: 0x7c3aed},
	{ID: "pink", LabelKey: "settings.themeColorPink", DarkHex: 0xec4899, LightHex: 0xdb2777},
	{ID: "red", LabelKey: "settings.themeColorRed", DarkHex: 0xf43f5e, LightHex: 0xe11d48},
	{ID: "orange", LabelKey: "settings.themeColorOrange", DarkHex: 0xf97316, LightHex: 0xea580c},
	{ID: "yellow", LabelKey: "settings.themeColorYellow", DarkHex: 0xeab308, LightHex: 0xca8a04},
}

func resolvePalette(s store.AppSettings) uiPalette {
	mode := s.Theme
	if mode == "" || mode == "system" {
		if systemPrefersDark() {
			mode = "dark"
		} else {
			mode = "light"
		}
	}
	var p uiPalette
	if mode == "light" {
		p = lightPalette()
	} else {
		p = darkPalette()
	}
	preset := s.ThemeColorPreset
	if preset == "custom" && s.ThemeCustomColor != "" {
		p.Accent = parseHexNRGBA(s.ThemeCustomColor, p.Accent)
		p.AccentSubtle = color.NRGBA{R: p.Accent.R, G: p.Accent.G, B: p.Accent.B, A: 30}
	} else {
		for _, ap := range uiAccentPresets {
			if ap.ID == preset {
				if p.Dark {
					p.Accent = nrgba(ap.DarkHex)
				} else {
					p.Accent = nrgba(ap.LightHex)
				}
				p.AccentSubtle = color.NRGBA{R: p.Accent.R, G: p.Accent.G, B: p.Accent.B, A: 30}
				break
			}
		}
	}
	return p
}

func (p uiPalette) toFluidTheme(controlRadius float64) fluidui.Theme {
	if controlRadius <= 0 {
		controlRadius = 6
	}
	return fluidui.Theme{
		Background:               p.BgBase,
		Foreground:               p.TextPrimary,
		Card:                     p.BgElevated,
		CardForeground:           p.TextPrimary,
		Popover:                  p.BgOverlay,
		PopoverForeground:        p.TextPrimary,
		Primary:                  p.Accent,
		PrimaryForeground:        p.OnAccent,
		Secondary:                p.BgSurface,
		SecondaryForeground:      p.TextSecondary,
		Muted:                    p.BgSurface,
		MutedForeground:          p.TextMuted,
		Accent:                   p.BgHover,
		AccentForeground:         p.TextPrimary,
		Destructive:              p.Error,
		DestructiveForeground:    p.OnAccent,
		Border:                   p.BorderSubtle,
		Input:                    p.BorderSubtle,
		Ring:                     p.Accent,
		Chart:                    p.Chart,
		Sidebar:                  p.BgTitlebar,
		SidebarForeground:        p.TextSecondary,
		SidebarPrimary:           p.Accent,
		SidebarPrimaryForeground: p.OnAccent,
		SidebarAccent:            p.BgHover,
		SidebarAccentForeground:  p.TextPrimary,
		SidebarBorder:            p.BorderSubtle,
		SidebarRing:              p.Accent,
		Radius:                   controlRadius,
		Dark:                     p.Dark,
	}
}

func resolveTerminalTheme(name string, p uiPalette) fluidui.TerminalTheme {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "light", "github-light", "solarized-light", "one-light":
		t := fluidui.TerminalLightTheme()
		return t
	case "dracula":
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x282a36)
		t.Foreground = nrgba(0xf8f8f2)
		t.Cursor = nrgba(0xbd93f9)
		return t
	case "nord":
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x2e3440)
		t.Foreground = nrgba(0xd8dee9)
		t.Cursor = nrgba(0x88c0d0)
		return t
	case "tokyo-night":
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x1a1b26)
		t.Foreground = nrgba(0xc0caf5)
		t.Cursor = nrgba(0x7aa2f7)
		return t
	case "monokai":
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x272822)
		t.Foreground = nrgba(0xf8f8f2)
		t.Cursor = nrgba(0xa6e22e)
		return t
	case "solarized-dark":
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x002b36)
		t.Foreground = nrgba(0x839496)
		t.Cursor = nrgba(0x268bd2)
		return t
	default:
		if !p.Dark {
			return fluidui.TerminalLightTheme()
		}
		t := fluidui.TerminalDarkTheme()
		t.Background = nrgba(0x18181b)
		t.Foreground = nrgba(0xe4e4e7)
		t.Cursor = p.Accent
		return t
	}
}

func (p uiPalette) categoryColor(connType string) color.NRGBA {
	switch connType {
	case "ssh", "local", "wsl", "telnet", "serial", "mosh", "winrm", "tcp":
		return p.CatTerminal
	case "sftp", "scp", "ftp", "smb", "webdav", "s3", "local-file":
		return p.CatFileTransfer
	case "rdp", "vnc", "spice", "x11-desktop", "web":
		return p.CatRemote
	case "database", "mysql", "postgres", "postgresql", "sqlite", "mssql", "oracle", "clickhouse":
		return p.CatSQL
	case "redis", "valkey", "mongodb", "elasticsearch", "opensearch":
		return p.CatNoSQL
	case "docker", "podman", "container", "k8s", "kubernetes":
		return p.CatContainer
	case "group":
		return p.CatGroup
	default:
		return p.CatOther
	}
}
