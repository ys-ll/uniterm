//go:build fluidui && !server && !android

package ai

import (
	"fmt"
	"image/color"
	"strings"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func (ai *Panel) targets() []*workspace.Tab {
	var out []*workspace.Tab
	for _, t := range ai.Terminals() {
		if ai.Linked[t.SessionID] {
			out = append(out, t)
		}
	}
	return out
}

func (ai *Panel) linkRow() fluidui.Element {
	n := ai.nui
	var opts []fluidui.SelectOption
	var chips []fluidui.Element
	for _, t := range ai.Terminals() {
		id := t.SessionID
		label := t.Title + "  ·  " + strings.ToUpper(t.Conn.Type)
		opts = append(opts, fluidui.SelectOption{Value: id, Label: label, Checked: ai.Linked[id], Icons: fluidui.IconSlots{Leading: lucide.Terminal}})
		if ai.Linked[id] {
			title := []rune(t.Title)
			chips = append(chips, fluidui.NewButton(string(title[:min(16, len(title))])+" ×", fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { delete(ai.Linked, id); n.RenderRightDock() }}).ID("unlink-"+id).Height(fluidui.Px(26)))
		}
	}
	if len(opts) == 0 {
		opts = append(opts, fluidui.SelectOption{Value: "empty", Label: n.T("commandSend.noTarget"), Disabled: true})
	}
	opts = append(opts, fluidui.SelectOption{Kind: fluidui.MenuSeparator}, n.MenuItem("local", "conn.startLocalTerminal", lucide.Laptop))
	btn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{Variant: fluidui.Outline, Options: opts, OnAction: func(id string) {
		if id == "local" {
			ai.LinkLocal("")
			return
		}
		ai.Linked[id] = !ai.Linked[id]
		n.RenderRightDock()
	}}).ID("ai-link-terminal").Size(28, 26).NoShrink()
	btn.Widget.Icons.Leading = lucide.Plus
	btn.Widget.PopupBounds.W = 264
	return fluidui.FlexRow(append([]fluidui.Element{btn}, chips...)...).Wrap().Gap(5).Fluid().NoShrink()
}

func (ai *Panel) policyMenu() fluidui.Element {
	n := ai.nui
	p := n.Palette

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
		if it.key == ai.Policy {
			cur = it
			break
		}
	}

	trigger := components.Clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(cur.icon, fluidui.IconOptions{Color: cur.color}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(n.T(cur.key)).FontSize(12).Weight(500).Color(cur.color).NoShrink(),
		).ID("ai-review-policy").Gap(5).Height(fluidui.Px(28)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(p.BgBase)).NoShrink(),
		func() {
			ai.policyOpen = !ai.policyOpen
			n.RenderRightDock()
		},
	)
	trigger = components.HoverReveal(trigger, nil, p.BgBase, p.BgHover, false)

	var popRows []fluidui.Element
	for _, item := range items {
		it := item
		selected := it.key == ai.Policy
		rowBg := p.BgElevated
		if selected {
			rowBg = p.BgActive
		}
		row := components.Clickable(
			fluidui.FlexRow(
				fluidui.NewIcon(it.icon, fluidui.IconOptions{Color: it.color}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
				fluidui.Text(n.T(it.key)).FontSize(13).Weight(500).Color(it.color).Grow(1),
			).ID("ai-pol-opt-"+it.key).Gap(8).Height(fluidui.Px(34)).Padding(0, 10, 0, 10).Align(fluidui.AlignCenter).Radius(6).Background(fluidui.Solid(rowBg)).Width(fluidui.Percent(100)).NoShrink(),
			func() {
				ai.Policy = it.key
				ai.policyOpen = false
				n.RenderRightDock()
			},
		)
		if !selected {
			row = components.HoverReveal(row, nil, p.BgElevated, p.BgHover, false)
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
			n.RenderRightDock()
		},
	}, fluidui.FlexColumn(popRows...).Gap(2).Padding(4).Width(fluidui.Px(168))).ID("ai-policy-popover").Width(fluidui.Px(176))

	return fluidui.FlexRow(trigger, pop).Align(fluidui.AlignCenter).NoShrink()
}

// Only explicit, single-line shell fences can become actionable. Never execute
// streamed text, prompts, control characters, prose or a multi-line paste.
func ShellSuggestions(text string) []string {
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

func (ai *Panel) NeedsReview(r mcp.RiskClass) bool {
	if r == mcp.RiskDangerous {
		return true
	}
	switch ai.Policy {
	case "ai.bypass":
		return false
	case "ai.confirmDangerous":
		return r == mcp.RiskDangerous
	case "ai.confirmWrite":
		return r != mcp.RiskRead
	}
	return true
}

func (ai *Panel) RequestCommand(id, cmd string) {
	n := ai.nui
	var target *workspace.Tab
	for _, t := range ai.targets() {
		if t.SessionID == id {
			target = t
		}
	}
	if target == nil {
		return
	}
	run := func() {
		if target.Closed || target.SessionID != id || !ai.connected(target, id) || target.Status != session.StatusConnected || !ai.Linked[id] {
			n.Toast(n.T("ai.associatedTerminals"), n.T("commandSend.noTarget"), fluidui.Destructive)
			return
		}
		go func() {
			if err := n.App.SendKey(id, cmd, "", true); err != nil {
				n.Toast(n.T("ai.tool.executeCommand"), err.Error(), fluidui.Destructive)
			}
		}()
	}
	risk := mcp.ClassifyCommand(cmd)
	if !ai.NeedsReview(risk) {
		run()
		return
	}
	n.ShowModal("ai-command-review", n.T("ai.tool.executeCommand"), target.Title+" · "+riskLabel(n, risk), 580,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.Text(cmd).Fluid()).Height(fluidui.Px(140)),
		fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}), fluidui.NewButton(n.T("common.confirm"), fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.CloseModal(); run() }}).ID("ai-approve")).Gap(12))
}

func (ai *Panel) Actions(index int, msg Message) []fluidui.Element {
	var actions []fluidui.Element
	for j, cmd := range ShellSuggestions(msg.Content) {
		shown := false
		for _, t := range ai.targets() {
			id := t.SessionID
			if !msg.Targets[id] {
				continue
			}
			if !shown {
				actions = append(actions, fluidui.Text(cmd).FontSize(13).Fluid())
				shown = true
			}
			label := ai.nui.T("ai.tool.executeCommand") + " · " + t.Title + " · " + riskLabel(ai.nui, mcp.ClassifyCommand(cmd))
			actions = append(actions, fluidui.NewButton(label, fluidui.ButtonProps{Variant: fluidui.Secondary, OnClick: func() { ai.RequestCommand(id, cmd) }}).ID(fmt.Sprintf("ai-exec-%d-%d-%s", index, j, id)).Height(fluidui.Px(32)))
		}
	}
	return actions
}

func (ai *Panel) connected(tab *workspace.Tab, id string) bool {
	for _, live := range ai.Terminals() {
		if live == tab && live.SessionID == id {
			return true
		}
	}
	return false
}

func riskLabel(n *workspace.Context, r mcp.RiskClass) string {
	switch r {
	case mcp.RiskRead:
		return n.T("mcp.approvalRisk.read")
	case mcp.RiskWrite:
		return n.T("mcp.approvalRisk.write")
	default:
		return n.T("mcp.approvalRisk.dangerous")
	}
}
