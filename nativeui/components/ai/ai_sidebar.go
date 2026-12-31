//go:build fluidui && !server && !android

package ai

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/services"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Message struct {
	Role    string
	Content string
	Targets map[string]bool
}

type Panel struct {
	Terminals       func() []*workspace.Tab
	LinkLocal       func(string)
	OpenSettings    func(string)
	nui             *workspace.Context
	mu              sync.Mutex
	Messages        []Message
	draft           *fluidui.Property[string]
	Streaming       bool
	RequestID       string
	SelectedModelID string
	history         [][]Message
	Linked          map[string]bool
	Policy          string
	policyOpen      bool
	searchOpen      bool
	searchQuery     string
}

func New(nui *workspace.Context) *Panel {
	return &Panel{
		nui: nui, Linked: map[string]bool{}, Policy: "ai.confirmAll", draft: fluidui.NewProperty(""),
	}
}

func (ai *Panel) clear() {
	ai.mu.Lock()
	id := ai.RequestID
	ai.RequestID = ""
	if len(ai.Messages) > 0 {
		ai.history = append([][]Message{ai.Messages}, ai.history...)
		if len(ai.history) > 20 {
			ai.history = ai.history[:20]
		}
	}
	ai.Messages = nil
	ai.Linked = map[string]bool{}
	ai.Streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.App.CancelAIRequest(id)
	}
	ai.nui.RenderRightDock()
}

func (ai *Panel) HandleToken(data []any) {
	if len(data) == 0 {
		return
	}
	var id, text string
	switch v := data[0].(type) {
	case services.TokenEvent:
		id, text = v.RequestID, v.Text
	case map[string]any:
		id, _ = v["requestId"].(string)
		text, _ = v["text"].(string)
	}
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || id != ai.RequestID || len(ai.Messages) == 0 || text == "" {
		return
	}
	ai.Messages[len(ai.Messages)-1].Content += text
	ai.nui.Post(ai.nui.RenderRightDock)
}

func (ai *Panel) Finish(id, resp string, err error) {
	ai.mu.Lock()
	defer ai.mu.Unlock()
	if id == "" || ai.RequestID != id || len(ai.Messages) == 0 {
		return
	}
	ai.Streaming = false
	ai.RequestID = ""
	last := &ai.Messages[len(ai.Messages)-1]
	if err != nil {
		last.Content += "\n" + err.Error()
	} else if last.Content == "" {
		last.Content = extractAIResponseText(resp)
	}
	ai.nui.Post(ai.nui.RenderRightDock)
}

func (ai *Panel) send(prompt string) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return
	}
	ai.mu.Lock()
	if ai.Streaming {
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
	ai.RequestID = id
	ai.Messages = append(ai.Messages, Message{Role: "user", Content: prompt})
	ai.Messages = append(ai.Messages, Message{Role: "assistant", Content: "", Targets: targets})
	ai.Streaming = true
	ai.draft.Set("")
	history := append([]Message(nil), ai.Messages[:len(ai.Messages)-1]...)
	modelID := ai.SelectedModelID
	ai.mu.Unlock()
	ai.nui.RenderRightDock()

	go func() {
		cfg, err := ai.nui.App.LoadAIModels()
		if err != nil {
			ai.Finish(id, "", err)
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
			ai.Finish(id, "", fmt.Errorf("Selected model is missing or disabled"))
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
		active := ai.RequestID == id
		ai.mu.Unlock()
		if !active {
			return
		}
		resp, err := ai.nui.App.ChatCompletion(model.APIKey, model.BaseURL, model.Model, string(reqBytes), model.Protocol, "", model.ProxyID, "", "")
		ai.Finish(id, resp, err)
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

func (ai *Panel) Build() fluidui.Element {
	p := ai.nui.Palette
	ai.mu.Lock()
	msgs := append([]Message(nil), ai.Messages...)
	streaming := ai.Streaming
	ai.mu.Unlock()

	// 1. Session subheader bar (1:1 matching original uniTerm AI: "新建会话" + 新建对话 / 历史 / 搜索)
	searchCol := p.TextMuted
	if ai.searchOpen {
		searchCol = p.Accent
	}
	sessionHeader := fluidui.FlexRow(
		fluidui.Text(ai.nui.T("ai.newSession")).FontSize(14).Weight(600).Color(p.TextPrimary).Grow(1),
		ai.nui.Metrics().IconButton("ai-hdr-new", lucide.MessageSquarePlus, 14, 26, p.TextMuted, ai.clear),
		ai.nui.Metrics().IconButton("ai-hdr-hist", lucide.Clock, 14, 26, p.TextMuted, func() {
			ai.showHistory()
		}),
		ai.nui.Metrics().IconButton("ai-hdr-search", lucide.Search, 14, 26, searchCol, func() {
			ai.searchOpen = !ai.searchOpen
			if !ai.searchOpen {
				ai.searchQuery = ""
			}
			ai.nui.RenderRightDock()
			if ai.searchOpen {
				_ = ai.nui.UI.Focus("ai-search-input")
			}
		}),
	).Gap(ai.nui.Metrics().Px(2)).Height(fluidui.Px(ai.nui.Metrics().Px(38))).Padding(0, 6, 0, 10).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink()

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
				fluidui.Text(text).FontSize(components.Font(12)).Color(p.TextPrimary),
			).ID(fmt.Sprintf("ai-msg-%d", i)).Gap(4).Padding(10).Radius(8).Width(fluidui.Percent(100)).Background(fluidui.Solid(bg)).Border(1, fluidui.Solid(p.BorderSubtle)),
		)
		if m.Role == "assistant" && !streaming {
			msgEls = append(msgEls, ai.Actions(i, m)...)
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
					ai.nui.RenderRightDock()
				},
			}).ID("ai-search-input").Grow(1).Height(fluidui.Px(28)),
			fluidui.Text(countText).FontSize(11).Color(p.TextMuted).NoShrink(),
			ai.nui.Metrics().IconButton("ai-search-close", lucide.X, 12, 24, p.TextMuted, func() {
				ai.searchOpen = false
				ai.searchQuery = ""
				ai.nui.RenderRightDock()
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
	if cfg, err := ai.nui.App.LoadAIModels(); err == nil {
		found := false
		for _, m := range cfg.Models {
			if m.Enabled != nil && !*m.Enabled {
				continue
			}
			found = found || m.ID == ai.SelectedModelID
			modelOpts = append(modelOpts, fluidui.SelectOption{Value: m.ID, Label: m.Name})
		}
		if !found {
			ai.SelectedModelID = ""
		}
		if ai.SelectedModelID == "" && len(modelOpts) > 0 {
			ai.SelectedModelID = modelOpts[0].Value
		}
	}

	var bottomLeft []fluidui.Element
	attachMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			ai.nui.MenuItem("quote-term", "ai.currentTerminal", lucide.SquareTerminal),
			ai.nui.MenuItem("new-local", "conn.startLocalTerminal", lucide.Laptop),
			{Kind: fluidui.MenuSeparator},
			ai.nui.MenuItem("cfg-ai", "settings.ai", lucide.Bot),
			ai.nui.MenuItem("cfg-skills", "settings.skills", lucide.Sparkles),
		},
		OnAction: func(act string) {
			switch act {
			case "quote-term":
				if tab := ai.nui.CurrentTab(); tab != nil && tab.Type == "terminal" {
					if tab.SessionID != "" {
						ai.Linked[tab.SessionID] = true
						ai.nui.RenderRightDock()
					}
					ai.draft.Set(strings.TrimSpace(ai.draft.Get() + " #" + tab.Title + " "))
				}
			case "new-local":
				ai.LinkLocal(ai.nui.Settings.DefaultLocalShell)
			case "cfg-ai":
				ai.OpenSettings("ai")
			case "cfg-skills":
				ai.OpenSettings("skills")
			}
		},
	}).ID("ai-attach-btn").Size(ai.nui.Metrics().Px(26), ai.nui.Metrics().Px(26)).NoShrink()
	attachMenu.Widget.Icons.Leading = lucide.Plus
	attachMenu.Widget.PopupBounds.W = 190
	bottomLeft = append(bottomLeft, attachMenu)
	if len(modelOpts) > 0 {
		activeModelLabel := modelOpts[0].Label
		for _, opt := range modelOpts {
			if opt.Value == ai.SelectedModelID {
				activeModelLabel = opt.Label
				break
			}
		}
		modelBtn := fluidui.NewDropdownMenu(activeModelLabel, fluidui.DropdownMenuProps{
			Variant: fluidui.Ghost,
			Options: modelOpts,
			OnAction: func(v string) {
				ai.SelectedModelID = v
				ai.nui.RenderRightDock()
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
	sendBtn := components.Clickable(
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

func (ai *Panel) stop() {
	ai.mu.Lock()
	id := ai.RequestID
	ai.RequestID = ""
	ai.Streaming = false
	ai.mu.Unlock()
	if id != "" {
		ai.nui.App.CancelAIRequest(id)
	}
	ai.nui.RenderRightDock()
}

func (ai *Panel) showHistory() {
	ai.mu.Lock()
	history := append([][]Message(nil), ai.history...)
	ai.mu.Unlock()
	var rows []fluidui.Element
	for _, chat := range history {
		label := []rune(chat[0].Content)
		rows = append(rows, fluidui.NewButton(string(label[:min(60, len(label))]), fluidui.ButtonProps{OnClick: func() {
			ai.nui.CloseModal()
			ai.clear()
			ai.mu.Lock()
			ai.Messages = append([]Message(nil), chat...)
			ai.mu.Unlock()
			ai.nui.RenderRightDock()
		}}))
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(ai.nui.T("sidebar.noSearchResults")))
	}
	ai.nui.ShowModal("ai-history", ai.nui.T("ai.recentSessions"), "", 480, fluidui.NewScrollArea(fluidui.ScrollAreaProps{}, fluidui.FlexColumn(rows...).Gap(6).Width(fluidui.Percent(100))).Width(fluidui.Percent(100)).Height(fluidui.Px(300)), fluidui.FlexRow())
}
