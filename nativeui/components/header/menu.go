//go:build fluidui && !server && !android

package header

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
	"github.com/ys-ll/uniterm/nativeui/components/icons"
	"github.com/ys-ll/uniterm/nativeui/components/tools"
	"github.com/ys-ll/uniterm/nativeui/i18n"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func (n *Header) buildHeaderMainMenu() fluidui.Element {
	themeChildren := []fluidui.SelectOption{
		{Value: "theme:system", Label: n.T("settings.themeSystem"), Icons: fluidui.IconSlots{Leading: lucide.Monitor}, Checked: n.Settings.Theme == "" || n.Settings.Theme == "system"},
		{Value: "theme:dark", Label: n.T("settings.themeDark"), Icons: fluidui.IconSlots{Leading: lucide.Moon}, Checked: n.Settings.Theme == "dark"},
		{Value: "theme:light", Label: n.T("settings.themeLight"), Icons: fluidui.IconSlots{Leading: lucide.Sun}, Checked: n.Settings.Theme == "light"},
		{Kind: fluidui.MenuSeparator},
	}
	for _, ap := range uitheme.AccentPresets {
		themeChildren = append(themeChildren, fluidui.SelectOption{
			Value:   "accent:" + ap.ID,
			Label:   n.T(ap.LabelKey),
			Icons:   fluidui.IconSlots{Leading: lucide.Circle, Options: fluidui.IconOptions{Color: uitheme.NRGBA(ap.DarkHex)}},
			Checked: n.Settings.ThemeColorPreset == ap.ID || (ap.ID == "default" && n.Settings.ThemeColorPreset == ""),
		})
	}

	curTermTheme := n.Settings.Terminal.Theme
	if curTermTheme == "" {
		curTermTheme = "follow-app"
	}
	termThemeChildren := []fluidui.SelectOption{
		{Value: "tterm:follow-app", Label: n.T("settings.followAppTheme"), Icons: fluidui.IconSlots{Leading: lucide.Monitor}, Checked: curTermTheme == "follow-app"},
		{Kind: fluidui.MenuSeparator},
	}
	darkTermThemes := [][2]string{
		{"uniterm-dark", "uniTerm Dark"},
		{"uniterm-dark-blue", "uniTerm Dark Blue"},
		{"solarized-dark", "Solarized Dark"},
		{"monokai", "Monokai"},
		{"dracula", "Dracula"},
		{"molokai", "Molokai"},
		{"tomorrow-night", "Tomorrow Night"},
		{"tomorrow-night-bright", "Tomorrow Night Bright"},
		{"one-dark", "One Dark"},
		{"github-dark", "GitHub Dark"},
		{"gotham", "Gotham"},
		{"hybrid", "Hybrid"},
		{"nord", "Nord"},
		{"gruvbox-dark", "Gruvbox Dark"},
		{"catppuccin-mocha", "Catppuccin Mocha"},
		{"tokyo-night", "Tokyo Night"},
		{"rose-pine", "Rosé Pine"},
		{"everforest-dark", "Everforest Dark"},
		{"xshell-xterm", "Xshell XTerm"},
		{"xshell-ansi-black", "Xshell ANSI on Black"},
		{"xshell-new-black", "Xshell New Black"},
		{"mobaxterm-default", "MobaXterm Default"},
		{"ubuntu", "Ubuntu"},
		{"finalshell-dark", "FinalShell Dark"},
	}
	for _, tt := range darkTermThemes {
		termThemeChildren = append(termThemeChildren, fluidui.SelectOption{
			Value:   "tterm:" + tt[0],
			Label:   tt[1],
			Icons:   fluidui.IconSlots{Leading: lucide.Moon},
			Checked: curTermTheme == tt[0],
		})
	}
	termThemeChildren = append(termThemeChildren, fluidui.SelectOption{Kind: fluidui.MenuSeparator})
	lightTermThemes := [][2]string{
		{"uniterm-light", "uniTerm Light"},
		{"solarized-light", "Solarized Light"},
		{"tomorrow", "Tomorrow"},
		{"one-light", "One Light"},
		{"github-light", "GitHub Light"},
		{"gruvbox-light", "Gruvbox Light"},
		{"catppuccin-latte", "Catppuccin Latte"},
		{"tokyo-day", "Tokyo Day"},
		{"rose-pine-dawn", "Rosé Pine Dawn"},
	}
	for _, tt := range lightTermThemes {
		termThemeChildren = append(termThemeChildren, fluidui.SelectOption{
			Value:   "tterm:" + tt[0],
			Label:   tt[1],
			Icons:   fluidui.IconSlots{Leading: lucide.Sun},
			Checked: curTermTheme == tt[0],
		})
	}

	var langChildren []fluidui.SelectOption
	for _, loc := range i18n.SupportedLocales {
		langChildren = append(langChildren, fluidui.SelectOption{
			Value:   "lang:" + loc.Code,
			Label:   loc.Label,
			Checked: n.Settings.Language == loc.Code || (loc.Code == "system" && n.Settings.Language == ""),
		})
	}

	connChildren := []fluidui.SelectOption{
		{Value: "action:new-conn", Label: n.T("header.newConnection"), Icons: fluidui.IconSlots{Leading: lucide.Plus}},
		{Value: "action:new-ws", Label: n.T("workspace.newWorkspace"), Icons: fluidui.IconSlots{Leading: lucide.LayoutGrid}},
		{Value: "set:identities", Label: n.T("settings.identities"), Icons: fluidui.IconSlots{Leading: lucide.KeyRound}},
		{Value: "set:proxies", Label: n.T("settings.proxies"), Icons: fluidui.IconSlots{Leading: lucide.Globe}},
	}

	netChildren := []fluidui.SelectOption{
		{Value: "action:netscan", Label: n.T("netscan.title"), Icons: fluidui.IconSlots{Leading: lucide.Radar}},
		{Value: "action:localsrv", Label: n.T("localsrv.title"), Icons: fluidui.IconSlots{Leading: lucide.Server}},
		{Value: "action:packetcap", Label: n.T("packetcap.title"), Icons: fluidui.IconSlots{Leading: lucide.Activity}},
		{Value: "action:firewall", Label: n.T("firewall.title"), Icons: fluidui.IconSlots{Leading: lucide.Shield}},
		{Value: "set:tunnels", Label: n.T("settings.tunnels"), Icons: fluidui.IconSlots{Leading: lucide.ArrowLeftRight}},
	}

	aiChildren := []fluidui.SelectOption{
		{Value: "set:ai", Label: n.T("settings.ai"), Icons: fluidui.IconSlots{Leading: lucide.Bot}},
		{Value: "set:skills", Label: n.T("settings.skills"), Icons: fluidui.IconSlots{Leading: lucide.WandSparkles}},
		n.MenuItem("set:commands", "settings.commands", lucide.SquareSlash),
		n.MenuItem("set:mcp-client", "settings.mcpClient", lucide.Plug),
		n.MenuItem("set:mcp", "settings.mcp", lucide.ServerCog),
	}

	menuOpts := []fluidui.SelectOption{
		{Value: "menu:theme", Label: n.T("settings.theme"), Icons: fluidui.IconSlots{Leading: lucide.Palette}, Children: themeChildren},
		{Value: "menu:tterm", Label: n.T("settings.terminalTheme"), Icons: fluidui.IconSlots{Leading: lucide.Terminal}, Children: termThemeChildren},
		{Value: "menu:lang", Label: n.T("settings.language"), Icons: fluidui.IconSlots{Leading: lucide.Languages}, Children: langChildren},
		{Kind: fluidui.MenuSeparator},
		{Value: "menu:conn", Label: n.T("header.connections"), Icons: fluidui.IconSlots{Leading: lucide.Plug}, Children: connChildren},
		{Value: "menu:net", Label: n.T("menu.networkToolbox"), Icons: fluidui.IconSlots{Leading: lucide.Network}, Children: netChildren},
		{Value: "action:tools", Label: n.T("tools.title"), Icons: fluidui.IconSlots{Leading: lucide.Wrench}},
		{Value: "menu:ai", Label: n.T("menu.ai"), Icons: fluidui.IconSlots{Leading: lucide.Sparkles}, Children: aiChildren},
		{Kind: fluidui.MenuSeparator},
		n.MenuItem("dialog:import", "importExport.import", lucide.FolderInput),
		n.MenuItem("dialog:export", "importExport.export", lucide.FolderOutput),
		{Kind: fluidui.MenuSeparator},
		{Value: "set:general", Label: n.T("settings.title"), Icons: fluidui.IconSlots{Leading: lucide.Settings}, Shortcut: "⌘,"},
		{Value: "set:sync", Label: n.T("settings.sync"), Icons: fluidui.IconSlots{Leading: lucide.Cloud}},
		{Value: "action:about", Label: n.T("settings.about"), Icons: fluidui.IconSlots{Leading: lucide.Info}},
	}

	menuOpts = append(menuOpts, n.MenuItem("dialog:update", "settings.checkUpdate", lucide.RefreshCw))
	for i := range menuOpts {
		if len(menuOpts[i].Children) > 0 {
			menuOpts[i].SubmenuWidth = 196
		}
	}
	menu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: menuOpts,
		OnAction: func(val string) {
			n.handleHeaderMenuAction(val)
		},
	}).ID("header-main-menu").Size(n.Metrics().Px(26), n.Metrics().Px(28)).NoShrink()
	menu.Widget.PopupBounds.W = 184
	menu.Widget.Icons.Leading = lucide.Menu
	return menu
}

func (n *Header) handleHeaderMenuAction(val string) {
	switch {
	case val == "dialog:export":
		n.ShowExportConnectionsDialog()
	case val == "dialog:import":
		n.OpenCompanion("fluid:header", "import")
	case val == "dialog:update":
		n.ShowCheckUpdateDialog()
	case val == "action:compat":
		n.OpenCompanion("", nil)
	case val == "action:new-conn":
		connection.Show(n.Context, nil, "")
	case val == "action:new-ws":
		n.OpenWorkspaceTab(nil)
	case val == "action:tools":
		n.OpenToolsTab()
	case val == "action:netscan":
		tools.ShowNetscanDialog(n.Context)
	case val == "action:packetcap":
		tools.ShowPacketCapDialog(n.Context)
	case val == "action:firewall":
		tools.ShowFirewallDialog(n.Context)
	case val == "action:localsrv":
		tools.ShowLocalServicesDialog(n.Context)
	case val == "action:about":
		n.OpenSettingsSection("about")
	case len(val) > 4 && val[:4] == "set:":
		n.OpenSettingsSection(val[4:])
	case len(val) > 6 && val[:6] == "theme:":
		n.Settings.Theme = val[6:]
		n.SaveAndApplySettings()
	case len(val) > 7 && val[:7] == "accent:":
		n.Settings.ThemeColorPreset = val[7:]
		n.SaveAndApplySettings()
	case len(val) > 6 && val[:6] == "tterm:":
		n.Settings.Terminal.Theme = val[6:]
		n.SaveAndApplySettings()
	case len(val) > 5 && val[:5] == "lang:":
		n.Settings.Language = val[5:]
		n.I18n.SetLanguage(n.Settings.Language)
		n.SaveAndApplySettings()
	}
}

func tabIconForType(tabType string, conn *session.ConnectionConfig) lucide.Icon {
	t := tabType
	if conn != nil && conn.Type != "" && (tabType == "terminal" || tabType == "sftp") {
		t = conn.Type
	}
	return icons.ForType(t)
}
