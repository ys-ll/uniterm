//go:build fluidui && !server && !android

package settings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildMCPClient() fluidui.Element {
	p := st.nui.Palette
	clients, err := st.nui.App.ListMCPClients()
	if err != nil {
		return fluidui.Text(err.Error())
	}
	var cardRows []fluidui.Element
	if len(clients) == 0 {
		cardRows = append(cardRows, fluidui.Text(st.nui.T("settings.mcpClientSectionDesc")).FontSize(13).Color(p.TextMuted).Padding(18, 20, 18, 20))
	} else {
		for _, cl := range clients {
			c := cl
			row := fluidui.FlexRow(
				fluidui.NewIcon(lucide.Plug, fluidui.IconOptions{Color: p.Accent}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
				fluidui.FlexColumn(
					fluidui.Text(c.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
					fluidui.Text(c.Transport).FontSize(12).Color(p.TextMuted).Truncate(true),
				).Gap(2).Grow(1).ClipContent(true),
				fluidui.NewButton(st.nui.T("common.edit"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { st.mcpEditor(c) }}).ID("mcpc-edit-"+c.Name),
				fluidui.NewButton(st.nui.T("common.delete"), fluidui.ButtonProps{
					Variant: fluidui.Destructive,
					OnClick: func() {
						st.nui.ConfirmAction(st.nui.T("settings.mcpClientRemove"), c.Name, func() {
							go func() {
								st.nui.StoreWrite.Lock()
								defer st.nui.StoreWrite.Unlock()
								if err := st.nui.App.RemoveMCPClient(c.Name); err != nil {
									st.nui.Toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
									return
								}
								st.nui.Post(st.nui.RenderActiveTab)
							}()
						})
					},
				}).ID("set-mcpc-del-"+c.Name).Height(fluidui.Px(28)).NoShrink(),
			).Gap(12).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
			cardRows = append(cardRows, components.HoverReveal(row, nil, p.BgElevated, p.BgHover, false))
		}
	}
	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.mcpClientSection")),
		fluidui.NewButton(st.nui.T("settings.mcpClientAddButton"), fluidui.ButtonProps{OnClick: func() { st.mcpEditor(store.MCPClientConfig{Transport: store.MCPTransportStdio}) }}).ID("mcpc-add"),
		st.settingGroup(cardRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) buildMCP() fluidui.Element {
	p := st.nui.Palette
	cfg := st.nui.App.MCPSettings()
	status := st.nui.App.GetMCPStatus()
	tokens, _ := st.nui.App.ListMCPTokens()

	port := cfg.Port
	if port <= 0 {
		port = 18339
	}
	maxConc := cfg.MaxConcurrentCommands
	if maxConc <= 0 {
		maxConc = 4
	}
	policy := cfg.Policy
	if policy == "" {
		policy = "confirm_write"
	}
	execMode := cfg.ExecMode
	if execMode == "" {
		execMode = "background"
	}

	saveMCP := func(next store.MCPSettings) {
		go func() {
			if st.nui.App.LocalState() == nil {
				return
			}
			ls, err := st.nui.App.LocalState().Load()
			if err != nil {
				ls = store.LocalState{}
			}
			ls.MCP = &next
			if err := st.nui.App.SaveLocalState(ls); err != nil {
				st.nui.Toast(st.nui.T("settings.mcpSection"), err.Error(), fluidui.Destructive)
				return
			}
			st.nui.Post(st.nui.RenderActiveTab)
		}()
	}

	statusStr := st.nui.T("settings.mcpNotRunning")
	if status.Running {
		statusStr = st.nui.T("settings.mcpRunningOn", "host", status.BindHost, "port", strconv.Itoa(status.Port))
	}

	mcpCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.mcpEnabled"), st.nui.T("settings.mcpEnabledDesc")+" ("+statusStr+")",
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.Enabled,
				OnChange: func(v bool) {
					next := cfg
					next.Enabled = v
					saveMCP(next)
				},
			}).ID("set-mcp-enabled"),
		),
		st.settingRow(st.nui.T("settings.mcpPort"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(port),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 && n < 65536 {
						next := cfg
						next.Port = n
						saveMCP(next)
					}
				},
			}).ID("set-mcp-port").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpAllowRemote"), st.nui.T("settings.mcpAllowRemoteDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.AllowRemote,
				OnChange: func(v bool) {
					next := cfg
					next.AllowRemote = v
					saveMCP(next)
				},
			}).ID("set-mcp-remote"),
		),
		st.settingRow(st.nui.T("settings.mcpExecMode"), st.nui.T("settings.mcpExecModeDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: execMode,
				Options: []fluidui.SelectOption{
					{Value: "background", Label: st.nui.T("settings.mcpExecModeBackground")},
					{Value: "foreground", Label: st.nui.T("settings.mcpExecModeForeground")},
				},
				OnChange: func(v string) {
					next := cfg
					next.ExecMode = v
					saveMCP(next)
				},
			}).ID("set-mcp-execmode").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpPolicy"), st.nui.T("settings.mcpPolicyDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value: policy,
				Options: []fluidui.SelectOption{
					{Value: "confirm_all", Label: st.nui.T("ai.confirmAll")},
					{Value: "confirm_write", Label: st.nui.T("ai.confirmWrite")},
					{Value: "confirm_dangerous", Label: st.nui.T("ai.confirmDangerous")},
					{Value: "bypass", Label: st.nui.T("ai.bypass")},
				},
				OnChange: func(v string) {
					next := cfg
					next.Policy = v
					saveMCP(next)
				},
			}).ID("set-mcp-policy").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpMaxConcurrentCommands"), st.nui.T("settings.mcpMaxConcurrentCommandsDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(maxConc),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 64 {
						next := cfg
						next.MaxConcurrentCommands = n
						saveMCP(next)
					}
				},
			}).ID("set-mcp-conc").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.mcpFocusNewTab"), st.nui.T("settings.mcpFocusNewTabDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.FocusNewTab,
				OnChange: func(v bool) {
					next := cfg
					next.FocusNewTab = v
					saveMCP(next)
				},
			}).ID("set-mcp-focus-tab"),
		),
		st.settingRow(st.nui.T("settings.mcpFocusOnApproval"), st.nui.T("settings.mcpFocusOnApprovalDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: cfg.IsFocusOnApproval(),
				OnChange: func(v bool) {
					next := cfg
					val := v
					next.FocusOnApproval = &val
					saveMCP(next)
				},
			}).ID("set-mcp-focus-approval"),
		),
	)

	// 1:1 SettingsTab.vue 客户端令牌区：内联 令牌名称 + 权限范围 + 生成令牌 -> 弹出一次性令牌与客户端接入命令向导
	tokNameProp := fluidui.NewProperty("")
	tokScope := "full"
	var tokRows []fluidui.Element
	tokRows = append(tokRows, fluidui.FlexRow(
		fluidui.Text(st.nui.T("settings.mcpGenerateToken")).FontSize(14).Weight(500).Color(p.TextPrimary).Grow(1),
		fluidui.Input().ID("set-mcp-tok-name").BindValue(tokNameProp).Placeholder(st.nui.T("settings.mcpTokenName")).Width(fluidui.Px(160)).Height(fluidui.Px(34)),
		fluidui.NewSelect(fluidui.SelectProps{
			Value: tokScope,
			Options: []fluidui.SelectOption{
				{Value: "full", Label: st.nui.T("settings.mcpTokenScopeFull")},
				{Value: "read", Label: st.nui.T("settings.mcpTokenScopeRead")},
			},
			OnChange: func(v string) { tokScope = v },
		}).ID("set-mcp-tok-scope").Width(fluidui.Px(130)).Height(fluidui.Px(34)),
		fluidui.NewButton(st.nui.T("settings.mcpGenerateToken"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() {
				name := strings.TrimSpace(tokNameProp.Get())
				if name == "" {
					name = "client-" + uuid.NewString()[:6]
				}
				scope := tokScope
				activePort := status.Port
				if activePort <= 0 {
					activePort = port
				}
				go func() {
					tok, err := st.nui.App.GenerateMCPTokenWithScope(name, scope)
					if err != nil {
						st.nui.Toast(st.nui.T("settings.mcpGenerateToken"), err.Error(), fluidui.Destructive)
						return
					}
					st.nui.Post(func() {
						st.nui.RenderActiveTab()
						st.showMCPTokenSetupDialog(name, tok, activePort)
					})
				}()
			},
		}).ID("set-mcp-gen-token").Height(fluidui.Px(34)),
	).Gap(10).Padding(15, 20, 15, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

	for _, tk := range tokens {
		tok := tk
		var nameParts []fluidui.Element
		nameParts = append(nameParts,
			fluidui.NewIcon(lucide.KeyRound, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
			fluidui.Text(tok.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
		)
		if tok.Scope == "read" {
			nameParts = append(nameParts,
				fluidui.FlexRow(fluidui.Text(st.nui.T("settings.mcpTokenScopeRead")).FontSize(11).Color(p.TextSecondary)).
					Padding(2, 8, 2, 8).Radius(4).Background(fluidui.Solid(p.BgBase)).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink(),
			)
		}
		row := fluidui.FlexRow(
			fluidui.FlexRow(nameParts...).Gap(8).Align(fluidui.AlignCenter).Grow(1).ClipContent(true),
			st.nui.Metrics().HoverIconButton("set-mcp-rev-"+tok.Name, lucide.Trash, 14, 24, p.Error, p.Error, st.nui.T("settings.mcpRevoke"), func() {
				st.nui.ConfirmAction(st.nui.T("settings.mcpRevoke"), tok.Name, func() {
					go func() {
						if err := st.nui.App.RevokeMCPToken(tok.Name); err != nil {
							st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							return
						}
						st.nui.Post(st.nui.RenderActiveTab)
					}()
				})
			}),
		).Gap(12).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
		tokRows = append(tokRows, components.HoverReveal(row, nil, p.BgElevated, p.BgHover, false))
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.mcpSection")),
		fluidui.Text(st.nui.T("settings.mcpSectionDesc")).FontSize(13).Color(p.TextMuted),
		mcpCard,
		st.settingSectionHeading(st.nui.T("settings.mcpClientTokens")),
		fluidui.Text(st.nui.T("settings.mcpTokensDesc")).FontSize(13).Color(p.TextMuted),
		st.settingGroup(tokRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) showMCPTokenSetupDialog(name, token string, port int) {
	p := st.nui.Palette
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	claudeCmd := fmt.Sprintf(`claude mcp add --transport http uniterm %s --header "Authorization: Bearer %s"`, endpoint, token)
	codexCmd := fmt.Sprintf(`codex mcp add uniterm --url %s --bearer-token-env-var UNITERM_MCP_TOKEN`, endpoint)

	copySnippet := func(id, title, code string) fluidui.Element {
		prop := fluidui.NewProperty(code)
		return fluidui.FlexColumn(
			fluidui.FlexRow(
				fluidui.Text(title).FontSize(12).Weight(600).Color(p.TextSecondary).Grow(1),
				fluidui.NewButton(st.nui.T("common.copy"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					Icons:   fluidui.IconSlots{Leading: lucide.Copy, Options: fluidui.IconOptions{}},
					OnClick: func() {
						if st.nui.Desktop != nil {
							st.nui.Desktop.Clipboard.SetText(code)
							st.nui.Toast(st.nui.T("tools.copied"), title, fluidui.Default)
						}
					},
				}).ID(id+"-copy").Height(fluidui.Px(26)),
			).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)),
			fluidui.Input().ID(id).BindValue(prop).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
		).Gap(4).Width(fluidui.Percent(100))
	}

	body := fluidui.FlexColumn(
		fluidui.Text(st.nui.T("settings.mcpTokenOnce")).FontSize(12).Color(p.Warning),
		copySnippet("mcp-setup-tok", name, token),
		fluidui.Text(st.nui.T("settings.mcpConnectCmds")).FontSize(13).Weight(600).Color(p.TextPrimary).Padding(8, 0, 0, 0),
		fluidui.Text(st.nui.T("settings.mcpConnectCmdsDesc")).FontSize(12).Color(p.TextMuted),
		copySnippet("mcp-setup-claude", "Claude Code", claudeCmd),
		copySnippet("mcp-setup-codex", "Codex CLI", codexCmd),
	).Gap(10).Width(fluidui.Percent(100))

	footer := fluidui.FlexRow(
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.close"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: st.nui.CloseModal,
		}).ID("mcp-setup-close"),
	).Width(fluidui.Percent(100))

	st.nui.ShowModal("dlg-mcp-setup", st.nui.T("settings.mcpClientTokens"), endpoint, 560, body, footer)
}
