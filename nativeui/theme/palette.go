//go:build fluidui && !server && !android

package theme

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/store"
)

// Palette holds the exact uniTerm CSS design tokens from frontend/src/style.css
// so every FluidUI surface, border, text, and category icon matches 1:1.
type Palette struct {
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

func NRGBA(hex uint32, alpha ...uint8) color.NRGBA {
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
	return NRGBA(uint32(v))
}

func darkPalette() Palette {
	return Palette{
		Dark:            true,
		BgBase:          NRGBA(0x101010),
		BgElevated:      NRGBA(0x252525),
		BgSurface:       NRGBA(0x303030),
		BgOverlay:       NRGBA(0x383838),
		BgHover:         NRGBA(0x404040),
		BgActive:        NRGBA(0x484848),
		BgTitlebar:      NRGBA(0x181818),
		TextPrimary:     NRGBA(0xf4f4f4),
		TextSecondary:   NRGBA(0xdedede),
		TextMuted:       NRGBA(0xb8b8b8),
		TextDisabled:    NRGBA(0x888888),
		Accent:          NRGBA(0x3794ff),
		AccentSubtle:    NRGBA(0x3794ff, 31),
		OnAccent:        NRGBA(0xffffff),
		Success:         NRGBA(0x34d399),
		Warning:         NRGBA(0xf59e0b),
		Error:           NRGBA(0xf87171),
		Info:            NRGBA(0x4c9df0),
		BorderSubtle:    NRGBA(0x484848),
		BorderHairline:  NRGBA(0x262626),
		BorderHover:     NRGBA(0x606060),
		CatTerminal:     NRGBA(0x3794ff),
		CatFileTransfer: NRGBA(0x34d399),
		CatRemote:       NRGBA(0xb48bf5),
		CatSQL:          NRGBA(0x2dd4bf),
		CatNoSQL:        NRGBA(0xf472b6),
		CatContainer:    NRGBA(0x8ea6f8),
		CatGroup:        NRGBA(0xf59e0b),
		CatOther:        NRGBA(0xdedede),
		Chart: [5]color.NRGBA{
			NRGBA(0x4ade80),
			NRGBA(0x60a5fa),
			NRGBA(0xfbbf24),
			NRGBA(0xa78bfa),
			NRGBA(0xc4b5fd),
		},
	}
}

func lightPalette() Palette {
	return Palette{
		Dark:            false,
		BgBase:          NRGBA(0xffffff),
		BgElevated:      NRGBA(0xf8f8f8),
		BgSurface:       NRGBA(0xebebeb),
		BgOverlay:       NRGBA(0xf2f2f2),
		BgHover:         NRGBA(0xe2e2e2),
		BgActive:        NRGBA(0xd8d8d8),
		BgTitlebar:      NRGBA(0xededed),
		TextPrimary:     NRGBA(0x101010),
		TextSecondary:   NRGBA(0x262626),
		TextMuted:       NRGBA(0x505050),
		TextDisabled:    NRGBA(0x777777),
		Accent:          NRGBA(0x0078d4),
		AccentSubtle:    NRGBA(0x0078d4, 20),
		OnAccent:        NRGBA(0xffffff),
		Success:         NRGBA(0x107c41),
		Warning:         NRGBA(0xe07b00),
		Error:           NRGBA(0xd13438),
		Info:            NRGBA(0x006ab1),
		BorderSubtle:    NRGBA(0xd4d4d4),
		BorderHairline:  NRGBA(0xe4e4e4),
		BorderHover:     NRGBA(0xb3b3b3),
		CatTerminal:     NRGBA(0x0078d4),
		CatFileTransfer: NRGBA(0x107c41),
		CatRemote:       NRGBA(0x7c3aed),
		CatSQL:          NRGBA(0x0d9488),
		CatNoSQL:        NRGBA(0xdb2777),
		CatContainer:    NRGBA(0x4f46e5),
		CatGroup:        NRGBA(0xe07b00),
		CatOther:        NRGBA(0x262626),
		Chart: [5]color.NRGBA{
			NRGBA(0x16a34a),
			NRGBA(0x2563eb),
			NRGBA(0xd97706),
			NRGBA(0x7c3aed),
			NRGBA(0xa78bfa),
		},
	}
}

type AccentPreset struct {
	ID       string
	LabelKey string
	DarkHex  uint32
	LightHex uint32
}

var AccentPresets = []AccentPreset{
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

func Resolve(s store.AppSettings, systemPrefersDark func() bool) Palette {
	mode := s.Theme
	if mode == "" || mode == "system" {
		if systemPrefersDark() {
			mode = "dark"
		} else {
			mode = "light"
		}
	}
	var p Palette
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
		for _, ap := range AccentPresets {
			if ap.ID == preset {
				if p.Dark {
					p.Accent = NRGBA(ap.DarkHex)
				} else {
					p.Accent = NRGBA(ap.LightHex)
				}
				p.AccentSubtle = color.NRGBA{R: p.Accent.R, G: p.Accent.G, B: p.Accent.B, A: 30}
				break
			}
		}
	}
	return p
}

func (p Palette) FluidTheme(controlRadius float64) fluidui.Theme {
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

func Terminal(name string, p Palette) fluidui.TerminalTheme {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "light", "github-light", "solarized-light", "one-light":
		t := fluidui.TerminalLightTheme()
		return t
	case "dracula":
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x282a36)
		t.Foreground = NRGBA(0xf8f8f2)
		t.Cursor = NRGBA(0xbd93f9)
		return t
	case "nord":
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x2e3440)
		t.Foreground = NRGBA(0xd8dee9)
		t.Cursor = NRGBA(0x88c0d0)
		return t
	case "tokyo-night":
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x1a1b26)
		t.Foreground = NRGBA(0xc0caf5)
		t.Cursor = NRGBA(0x7aa2f7)
		return t
	case "monokai":
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x272822)
		t.Foreground = NRGBA(0xf8f8f2)
		t.Cursor = NRGBA(0xa6e22e)
		return t
	case "solarized-dark":
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x002b36)
		t.Foreground = NRGBA(0x839496)
		t.Cursor = NRGBA(0x268bd2)
		return t
	default:
		if !p.Dark {
			return fluidui.TerminalLightTheme()
		}
		t := fluidui.TerminalDarkTheme()
		t.Background = NRGBA(0x18181b)
		t.Foreground = NRGBA(0xe4e4e7)
		t.Cursor = p.Accent
		return t
	}
}

func (p Palette) CategoryColor(connType string) color.NRGBA {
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
