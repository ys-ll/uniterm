//go:build fluidui && !server && !android

package main

import (
	"fmt"
	"image/color"
	"strings"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/session"
)

// Session IDs, never tab positions, bind a suggestion to the original terminal.
func (ai *uiAIPanel) terminals() []*uiTab {
	var out []*uiTab
	add := func(t *uiTab) {
		if !t.closed && t.termCtrl != nil && t.Conn != nil && t.Status == session.StatusConnected && t.SessionID != "" && t.termCtrl.sessionID == t.SessionID {
			out = append(out, t)
		}
	}
	for _, t := range ai.nui.tabs {
		add(t)
		for _, pane := range t.wsPanes {
			add(pane.tab)
		}
	}
	return out
}
func (ai *uiAIPanel) targets() []*uiTab {
	var out []*uiTab
	for _, t := range ai.terminals() {
		if ai.linked[t.SessionID] {
			out = append(out, t)
		}
	}
	return out
}
func (ai *uiAIPanel) linkRow() fluidui.Element {
	n := ai.nui
	var opts []fluidui.SelectOption
	var chips []fluidui.Element
	for _, t := range ai.terminals() {
		id := t.SessionID
		label := t.Title + "  ·  " + strings.ToUpper(t.Conn.Type)
		opts = append(opts, fluidui.SelectOption{Value: id, Label: label, Checked: ai.linked[id], Icons: fluidui.IconSlots{Leading: lucide.Terminal}})
		if ai.linked[id] {
			title := []rune(t.Title)
			chips = append(chips, fluidui.NewButton(string(title[:min(16, len(title))])+" ×", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { delete(ai.linked, id); n.renderRightDock() }}).ID("unlink-"+id).Height(fluidui.Px(26)))
		}
	}
	if len(opts) == 0 {
		opts = append(opts, fluidui.SelectOption{Value: "empty", Label: n.T("commandSend.noTarget"), Disabled: true})
	}
	opts = append(opts, fluidui.SelectOption{Kind: fluidui.MenuSeparator}, n.menuItem("local", "conn.startLocalTerminal", lucide.Laptop))
	btn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{Variant: fluidui.Outline, Options: opts, OnAction: func(id string) {
		if id == "local" {
			old := n.activeTab()
			n.openLocalTerminal("")
			if t := n.activeTab(); t != nil && t != old && t.termCtrl != nil {
				t.linkWhenReady = true
			}
			return
		}
		ai.linked[id] = !ai.linked[id]
		n.renderRightDock()
	}}).ID("ai-link-terminal").Size(28, 26).NoShrink()
	btn.Widget.Icons.Leading = lucide.Plus
	btn.Widget.PopupBounds.W = 264
	return fluidui.FlexRow(append([]fluidui.Element{btn}, chips...)...).Wrap().Gap(5).Fluid().NoShrink()
}
func (ai *uiAIPanel) policyMenu() fluidui.Element {
	n := ai.nui
	p := n.palette

	type policyItem struct {
		key   string
		icon  lucide.Icon
		color color.NRGBA
	}
	items := []policyItem{
		{"ai.confirmAll", lucide.ShieldCheck, p.Success},
		{"ai.confirmWrite", lucide.Pencil, p.Accent},
		{"ai.confirmDangerous", lucide.TriangleAlert, p.Warning},
		{"ai.bypass", lucide.Zap, p.Error},
	}

	cur := items[2]
	for _, it := range items {
		if it.key == ai.policy {
			cur = it
			break
		}
	}

	trigger := clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(cur.icon, fluidui.IconOptions{Color: cur.color}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(n.T(cur.key)).FontSize(12).Weight(500).Color(cur.color).NoShrink(),
		).ID("ai-review-policy").Gap(5).Height(fluidui.Px(28)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgBase)).NoShrink(),
		func() {
			ai.policyOpen = !ai.policyOpen
			n.renderRightDock()
		},
	)
	trigger = attachHoverReveal(trigger, nil, p.BgBase, p.BgHover, false)

	var popRows []fluidui.Element
	for _, item := range items {
		it := item
		selected := it.key == ai.policy
		rowBg := p.BgElevated
		if selected {
			rowBg = p.BgActive
		}
		row := clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(it.icon, fluidui.IconOptions{Color: it.color}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
				fluidui.Text(n.T(it.key)).FontSize(13).Weight(500).Color(it.color).Grow(1),
			).ID("ai-pol-opt-"+it.key).Gap(8).Height(fluidui.Px(34)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(rowBg)).Width(fluidui.Percent(100)).NoShrink(),
			func() {
				ai.policy = it.key
				ai.policyOpen = false
				n.renderRightDock()
			},
		)
		if !selected {
			row = attachHoverReveal(row, nil, p.BgElevated, p.BgHover, false)
		}
		popRows = append(popRows, row)
	}

	pop := fluidui.NewPopover(fluidui.PopoverProps{
		Open: ai.policyOpen,
		Options: fluidui.PopoverOptions{
			AnchorID:         "ai-review-policy",
			Side:             fluidui.PopoverTop,
			Align:            fluidui.PopoverEnd,
			CollisionPadding: 8,
		},
		OnOpenChange: func(open bool) {
			ai.policyOpen = open
			n.renderRightDock()
		},
	}, fluidui.FlexColumn(popRows...).Gap(2).Padding(4).Width(fluidui.Px(168))).ID("ai-policy-popover").Width(fluidui.Px(176))

	return fluidui.FlexRow(trigger, pop).Align(fluidui.AlignCenter).NoShrink()
}

// Only explicit, single-line shell fences can become actionable. Never execute
// streamed text, prompts, control characters, prose or a multi-line paste.
func shellSuggestions(text string) []string {
	var result []string
	parts := strings.Split(text, "```")
	for i := 1; i+1 < len(parts); i += 2 {
		lang, body, ok := strings.Cut(parts[i], "\n")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(lang)) {
		case "sh", "bash", "shell", "zsh":
		default:
			continue
		}
		cmd := strings.TrimSpace(body)
		if cmd == "" || len(cmd) > 512 || strings.IndexFunc(cmd, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			continue
		}
		result = append(result, cmd)
	}
	return result
}
func (ai *uiAIPanel) needsReview(r mcp.RiskClass) bool {
	if r == mcp.RiskDangerous {
		return true
	}
	switch ai.policy {
	case "ai.bypass":
		return false
	case "ai.confirmDangerous":
		return r == mcp.RiskDangerous
	case "ai.confirmWrite":
		return r != mcp.RiskRead
	}
	return true
}
func (ai *uiAIPanel) requestCommand(id, cmd string) {
	n := ai.nui
	var target *uiTab
	for _, t := range ai.targets() {
		if t.SessionID == id {
			target = t
		}
	}
	if target == nil {
		return
	}
	run := func() {
		if target.closed || target.SessionID != id || target.termCtrl.sessionID != id || target.Status != session.StatusConnected || !ai.linked[id] {
			n.toast(n.T("ai.associatedTerminals"), n.T("commandSend.noTarget"), fluidui.Destructive)
			return
		}
		go func() {
			if err := n.app.SendKey(id, cmd, "", true); err != nil {
				n.toast(n.T("ai.tool.executeCommand"), err.Error(), fluidui.Destructive)
			}
		}()
	}
	risk := mcp.ClassifyCommand(cmd)
	if !ai.needsReview(risk) {
		run()
		return
	}
	n.showModal("ai-command-review", n.T("ai.tool.executeCommand"), target.Title+" · "+n.riskLabel(risk), 580,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.Text(cmd).Fluid()).Height(fluidui.Px(140)),
		fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.closeModal}), fluidui.NewButton(n.T("common.confirm"), fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.closeModal(); run() }}).ID("ai-approve")).Gap(12))
}
func (ai *uiAIPanel) actions(index int, msg uiAIMessage) []fluidui.Element {
	var actions []fluidui.Element
	for j, cmd := range shellSuggestions(msg.Content) {
		shown := false
		for _, t := range ai.targets() {
			id := t.SessionID
			if !msg.targets[id] {
				continue
			}
			if !shown {
				actions = append(actions, fluidui.Text(cmd).FontSize(13).Fluid())
				shown = true
			}
			label := ai.nui.T("ai.tool.executeCommand") + " · " + t.Title + " · " + ai.nui.riskLabel(mcp.ClassifyCommand(cmd))
			actions = append(actions, fluidui.NewButton(label, fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { ai.requestCommand(id, cmd) }}).ID(fmt.Sprintf("ai-exec-%d-%d-%s", index, j, id)).Height(fluidui.Px(32)))
		}
	}
	return actions
}

func (n *NativeUI) riskLabel(r mcp.RiskClass) string {
	switch r {
	case mcp.RiskRead:
		return n.T("mcp.approvalRisk.read")
	case mcp.RiskWrite:
		return n.T("mcp.approvalRisk.write")
	default:
		return n.T("mcp.approvalRisk.dangerous")
	}
}
