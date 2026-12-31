//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

type uiAIMessage struct {
	Role    string
	Content string
	targets map[string]bool
}

type uiAIPanel struct {
	nui             *NativeUI
	mu              sync.Mutex
	messages        []uiAIMessage
	draft           *fluidui.Property[string]
	streaming       bool
	requestID       string
	selectedModelID string
	history         [][]uiAIMessage
	linked          map[string]bool
	policy          string
	policyOpen      bool
	searchOpen      bool
	searchQuery     string
}

func newUIAIPanel(nui *NativeUI) *uiAIPanel {
	return &uiAIPanel{
		nui: nui, linked: map[string]bool{}, policy: "ai.confirmAll", draft: fluidui.NewProperty(""),
	}
}

func (ai *uiAIPanel) clear() {
	ai.mu.Lock()
	id := ai.requestID
	ai.requestID = ""
	if len(ai.messages) > 0 {
		ai.history = append([][]uiAIMessage{ai.messages}, ai.history...)
		if len(ai.history) > 20 {
			ai.history = ai.history[:20]
		}
	}
	ai.messages = nil
	ai.linked = map[string]bool{}
	ai.streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.app.CancelAIRequest(id)
	}
	ai.nui.renderRightDock()
}

func (ai *uiAIPanel) handleToken(data []any) {
	if len(data) == 0 {
		return
	}
	var id, text string
	switch v := data[0].(type) {
	case aiTokenEvent:
		id, text = v.RequestID, v.Text
	case map[string]any:
		id, _ = v["requestId"].(string)
		text, _ = v["text"].(string)
	}
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || id != ai.requestID || len(ai.messages) == 0 || text == "" {
		return
	}
	ai.messages[len(ai.messages)-1].Content += text
	ai.nui.post(ai.nui.renderRightDock)
}

func (ai *uiAIPanel) finish(id, resp string, err error) {
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || ai.requestID != id || len(ai.messages) == 0 {
		return
	}
	ai.streaming = false
	ai.requestID = ""
	last := &ai.messages[len(ai.messages)-1]
	if err != nil {
		last.Content += "\n" + err.Error()
	} else if last.Content == "" {
		last.Content = extractAIResponseText(resp)
	}
	ai.nui.post(ai.nui.renderRightDock)
}

func (ai *uiAIPanel) send(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return
	}
	ai.mu.Lock()
	if ai.streaming {
		ai.mu.Unlock()
		return
	}
	targets := map[string]bool{}
	var kinds []string
	for _, t := range ai.targets() {
		targets[t.SessionID] = true
		kinds = append(kinds, t.Conn.Type)
	}
	id := uuid.NewString()
	ai.requestID = id
	ai.messages = append(ai.messages, uiAIMessage{Role: "user", Content: prompt})
	ai.messages = append(ai.messages, uiAIMessage{Role: "assistant", Content: "", targets: targets})
	ai.streaming = true
	ai.draft.Set("")
	history := append([]uiAIMessage(nil), ai.messages[:len(ai.messages)-1]...)
	modelID := ai.selectedModelID
	ai.mu.Unlock()
	ai.nui.renderRightDock()

	go func() {
		cfg, err := ai.nui.app.LoadAIModels()
		if err != nil {
			ai.finish(id, "", err)
			return
		}
		index := -1
		for i, m := range cfg.Models {
			if m.Enabled != nil && !*m.Enabled {
				continue
			}
			if m.ID == modelID || modelID == "" {
				index = i
				break
			}
		}
		if index < 0 {
			ai.finish(id, "", fmt.Errorf("Selected model is missing or disabled"))
			return
		}
		model := cfg.Models[index]
		var apiMsgs []map[string]any
		for _, h := range history {
			apiMsgs = append(apiMsgs, map[string]any{
				"role":    h.Role,
				"content": h.Content,
			})
		}
		req := map[string]any{
			"model":      model.Model,
			"max_tokens": 4096, "client_request_id": id,
			"messages": apiMsgs,
		}
		if len(kinds) > 0 {
			req["system"] = "Associated terminal types: " + strings.Join(kinds, ", ") + ". For suggested shell commands place each single command in its own fenced bash block. Never imply execution or access to output."
		}
		reqBytes, _ := json.Marshal(req)
		ai.mu.Lock()
		active := ai.requestID == id
		ai.mu.Unlock()
		if !active {
			return
		}
		resp, err := ai.nui.app.ChatCompletion(model.APIKey, model.BaseURL, model.Model, string(reqBytes), model.Protocol, "", model.ProxyID, "", "")
		ai.finish(id, resp, err)
	}()
}

func extractAIResponseText(raw string) string {
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
		if len(parsed.Choices) > 0 && parsed.Choices[0].Message.Content != "" {
			return parsed.Choices[0].Message.Content
		}
		if len(parsed.Content) > 0 {
			var parts []string
			for _, c := range parsed.Content {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "\n")
			}
		}
	}
	return raw
}

func (ai *uiAIPanel) build() fluidui.Element {
	p := ai.nui.palette
	ai.mu.Lock()
	msgs := append([]uiAIMessage(nil), ai.messages...)
	streaming := ai.streaming
	ai.mu.Unlock()

	// 1. Session subheader bar (1:1 matching original uniTerm AI: "新建会话" + 新建对话 / 历史 / 搜索)
	searchCol := p.TextMuted
	if ai.searchOpen {
		searchCol = p.Accent
	}
	sessionHeader := fluidui.FlexRow(
		fluidui.Text(ai.nui.T("ai.newSession")).FontSize(14).Weight(600).Color(p.TextPrimary).Grow(1),
		iconBtn("ai-hdr-new", lucide.MessageSquarePlus, 17, 28, p.TextMuted, ai.clear),
		iconBtn("ai-hdr-hist", lucide.Clock, 17, 28, p.TextMuted, func() {
			ai.showHistory()
		}),
		iconBtn("ai-hdr-search", lucide.Search, 17, 28, searchCol, func() {
			ai.searchOpen = !ai.searchOpen
			if !ai.searchOpen {
				ai.searchQuery = ""
			}
			ai.nui.renderRightDock()
			if ai.searchOpen {
				_ = ai.nui.ui.Focus("ai-search-input")
			}
		}),
	).Gap(6).Height(fluidui.Px(38)).Padding(0, 12, 0, 14).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()

	// 2. Scrollable messages area (with optional inline search filter)
	q := strings.ToLower(strings.TrimSpace(ai.searchQuery))
	matchCount := 0
	var msgEls []fluidui.Element
	for i, m := range msgs {
		text := m.Content
		if text == "" && streaming && i == len(msgs)-1 {
			text = ai.nui.T("ai.thinking")
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(text), q) {
				continue
			}
			matchCount++
		}
		bg := p.BgElevated
		roleLabel := "uniTerm AI"
		if m.Role == "user" {
			bg = p.AccentSubtle
			roleLabel = "You"
		}
		msgEls = append(msgEls,
			fluidui.FlexColumn(
				fluidui.Text(roleLabel).FontSize(11).Weight(600).Color(p.TextMuted),
				fluidui.Text(text).FontSize(13).Color(p.TextPrimary),
			).ID(fmt.Sprintf("ai-msg-%d", i)).Gap(4).Padding(10).Radius(8).Width(fluidui.Percent(100)).Background(fluidui.Solid(bg)).Border(1, fluidui.Solid(p.BorderSubtle)),
		)
		if m.Role == "assistant" && !streaming {
			msgEls = append(msgEls, ai.actions(i, m)...)
		}
	}

	var searchBar fluidui.Element
	if ai.searchOpen {
		countText := ""
		if q != "" {
			countText = fmt.Sprintf("%d", matchCount)
		}
		searchBar = fluidui.FlexRow(
			fluidui.NewInput(fluidui.InputProps{
				Value:       ai.searchQuery,
				Placeholder: ai.nui.T("sidebar.searchPlaceholder"),
				OnChange: func(v string) {
					ai.searchQuery = v
					ai.nui.renderRightDock()
				},
			}).ID("ai-search-input").Grow(1).Height(fluidui.Px(28)),
			fluidui.Text(countText).FontSize(11).Color(p.TextMuted).NoShrink(),
			iconBtn("ai-search-close", lucide.X, 14, 24, p.TextMuted, func() {
				ai.searchOpen = false
				ai.searchQuery = ""
				ai.nui.renderRightDock()
			}),
		).Gap(6).Padding(4, 12, 6, 12).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(msgEls...).Gap(8).Padding(10).Width(fluidui.Percent(100)),
	).ID("ai-msg-scroll").Grow(1).Fill()

	ctxRow := ai.linkRow()
	placeholder := ai.nui.T("ai.placeholder")
	if len(ai.targets()) == 0 {
		placeholder = ai.nui.T("ai.noTerminalHint")
	}
	inputProp := ai.draft
	promptInput := fluidui.Textarea().
		ID("ai-prompt-input").
		BindValue(inputProp).
		Placeholder(placeholder).
		Width(fluidui.Percent(100)).
		Height(fluidui.Px(60)).
		NoShrink()
	// Borderless transparent textarea inside composerCard (1:1 matching original uniTerm AI).
	if promptInput.Widget != nil {
		promptInput.Widget.PaintFrame = func(*fluidui.Renderer, *fluidui.Widget, fluidui.ControlState) bool {
			return true
		}
	}

	var modelOpts []fluidui.SelectOption
	if cfg, err := ai.nui.app.LoadAIModels(); err == nil {
		found := false
		for _, m := range cfg.Models {
			if m.Enabled != nil && !*m.Enabled {
				continue
			}
			found = found || m.ID == ai.selectedModelID
			modelOpts = append(modelOpts, fluidui.SelectOption{Value: m.ID, Label: m.Name})
		}
		if !found {
			ai.selectedModelID = ""
		}
		if ai.selectedModelID == "" && len(modelOpts) > 0 {
			ai.selectedModelID = modelOpts[0].Value
		}
	}

	var bottomLeft []fluidui.Element
	attachMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			ai.nui.menuItem("quote-term", "ai.currentTerminal", lucide.SquareTerminal),
			ai.nui.menuItem("new-local", "conn.startLocalTerminal", lucide.Laptop),
			{Kind: fluidui.MenuSeparator},
			ai.nui.menuItem("cfg-ai", "settings.ai", lucide.Bot),
			ai.nui.menuItem("cfg-skills", "settings.skills", lucide.Sparkles),
		},
		OnAction: func(act string) {
			switch act {
			case "quote-term":
				if tab := ai.nui.activeTab(); tab != nil && tab.termCtrl != nil {
					if tab.SessionID != "" {
						ai.linked[tab.SessionID] = true
						ai.nui.renderRightDock()
					}
					ai.draft.Set(strings.TrimSpace(ai.draft.Get() + " #" + tab.Title + " "))
				}
			case "new-local":
				old := ai.nui.activeTab()
				ai.nui.openLocalTerminal(ai.nui.settings.DefaultLocalShell)
				if t := ai.nui.activeTab(); t != nil && t != old && t.termCtrl != nil {
					t.linkWhenReady = true
				}
			case "cfg-ai":
				ai.nui.openSettingsSection("ai")
			case "cfg-skills":
				ai.nui.openSettingsSection("skills")
			}
		},
	}).ID("ai-attach-btn").Size(28, 30).NoShrink()
	attachMenu.Widget.Icons.Leading = lucide.Plus
	attachMenu.Widget.PopupBounds.W = 190
	bottomLeft = append(bottomLeft, attachMenu)
	if len(modelOpts) > 0 {
		activeModelLabel := modelOpts[0].Label
		for _, opt := range modelOpts {
			if opt.Value == ai.selectedModelID {
				activeModelLabel = opt.Label
				break
			}
		}
		modelBtn := fluidui.NewDropdownMenu(activeModelLabel, fluidui.DropdownMenuProps{
			Variant: fluidui.Ghost,
			Options: modelOpts,
			OnAction: func(v string) {
				ai.selectedModelID = v
				ai.nui.renderRightDock()
			},
		}).ID("ai-model-select").Height(fluidui.Px(28)).NoShrink()
		modelBtn.Widget.Icons.Trailing = lucide.ChevronDown
		modelBtn.Widget.PopupBounds.W = 200
		bottomLeft = append(bottomLeft, modelBtn)
	}

	glyph := lucide.ArrowUp
	if streaming {
		glyph = lucide.Square
	}
	sendBtn := clickable(
		fluidui.FlexRow(
			fluidui.NewIcon(glyph, fluidui.IconOptions{Color: p.TextPrimary}).Width(fluidui.Px(16)).Height(fluidui.Px(16)),
		).ID("ai-send-btn").
			Width(fluidui.Px(30)).Height(fluidui.Px(30)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Radius(6).Background(fluidui.Solid(p.BgSurface)).NoShrink(),
		func() {
			if streaming {
				ai.stop()
				return
			}
			ai.send(inputProp.Get())
		},
	)

	bottomRow := fluidui.FlexRow(
		fluidui.FlexRow(bottomLeft...).Gap(4).Align(fluidui.AlignCenter).Grow(1),

		ai.policyMenu(),
		sendBtn,
	).Gap(6).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Height(fluidui.Px(32)).NoShrink()

	composerCard := fluidui.FlexColumn(ctxRow, promptInput, bottomRow).
		ID("ai-composer-card").
		Gap(8).
		Padding(10).
		Radius(10).
		Width(fluidui.Percent(100)).
		Background(fluidui.Solid(p.BgBase)).
		Border(1, fluidui.Solid(p.BorderSubtle)).
		NoShrink()

	composerWrap := fluidui.FlexColumn(composerCard).
		Padding(8, 10, 10, 10).
		Width(fluidui.Percent(100)).
		NoShrink()

	panelChildren := []fluidui.Element{sessionHeader}
	if ai.searchOpen {
		panelChildren = append(panelChildren, searchBar)
	}
	panelChildren = append(panelChildren, scroll, composerWrap)
	return fluidui.FlexColumn(panelChildren...).ID("ai-panel-body").Grow(1).Fill()
}

func (ai *uiAIPanel) stop() {
	ai.mu.Lock()
	id := ai.requestID
	ai.requestID = ""
	ai.streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.app.CancelAIRequest(id)
	}
	ai.nui.renderRightDock()
}
func (ai *uiAIPanel) showHistory() {
	ai.mu.Lock()
	history := append([][]uiAIMessage(nil), ai.history...)
	ai.mu.Unlock()
	var rows []fluidui.Element
	for _, chat := range history {
		label := []rune(chat[0].Content)
		rows = append(rows, fluidui.NewButton(string(label[:min(60, len(label))]), fluidui.ButtonProps{OnClick: func() {
			ai.nui.closeModal()
			ai.clear()
			ai.mu.Lock()
			ai.messages = append([]uiAIMessage(nil), chat...)
			ai.mu.Unlock()
			ai.nui.renderRightDock()
		}}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(ai.nui.T("sidebar.noSearchResults")))
	}
	ai.nui.showModal("ai-history", ai.nui.T("ai.recentSessions"), "", 480, fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.FlexColumn(rows...).Gap(6).Width(fluidui.Percent(100))).Width(fluidui.Percent(100)).Height(fluidui.Px(300)), fluidui.FlexRow())
}
