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

func (st *Tab) buildAI() fluidui.Element {
	p := st.nui.Palette
	s := &st.nui.Settings
	cfg, _ := st.nui.App.LoadAIModels()

	budget := s.AI.ContextTokenBudget
	if budget <= 0 {
		budget = 96000
	}
	retryCount := 5
	if s.AI.RetryCount != nil {
		retryCount = *s.AI.RetryCount
	}
	retryInterval := 2
	if s.AI.RetryIntervalSeconds != nil {
		retryInterval = *s.AI.RetryIntervalSeconds
	}
	maxTurns := 20
	if s.AI.MaxTurns != nil {
		maxTurns = *s.AI.MaxTurns
	}
	msgStyle := s.AI.UserMessageStyle
	if msgStyle == "" {
		msgStyle = "plain"
	}
	sendKey := s.AI.SendKey
	if sendKey == "" {
		sendKey = "enter"
	}

	summaryVal := s.AI.SummaryModelID
	if summaryVal == "" {
		summaryVal = "__current__"
	}
	summaryOpts := []fluidui.SelectOption{{Value: "__current__", Label: st.nui.T("settings.summaryModelCurrent")}}
	for _, m := range cfg.Models {
		if m.ID != "" {
			summaryOpts = append(summaryOpts, fluidui.SelectOption{Value: m.ID, Label: m.Name})
		}
	}

	segBtn := func(id, label string, active bool, onClick func()) fluidui.Element {
		v := fluidui.Secondary
		if active {
			v = fluidui.Default
		}
		return fluidui.NewButton(label, fluidui.ButtonProps{
			Variant: v,
			OnClick: onClick,
		}).ID(id).Height(fluidui.Px(32)).Grow(1)
	}

	msgStyleSeg := fluidui.FlexRow(
		segBtn("set-ai-style-plain", st.nui.T("settings.userMessageStylePlain"), msgStyle == "plain", func() {
			s.AI.UserMessageStyle = "plain"
			st.nui.SaveAndApplySettings()
		}),
		segBtn("set-ai-style-bubble", st.nui.T("settings.userMessageStyleBubble"), msgStyle == "bubble", func() {
			s.AI.UserMessageStyle = "bubble"
			st.nui.SaveAndApplySettings()
		}),
	).Gap(4).Width(fluidui.Px(240)).NoShrink()

	sendKeySeg := fluidui.FlexRow(
		segBtn("set-ai-send-enter", st.nui.T("settings.sendKeyEnter"), sendKey == "enter", func() {
			s.AI.SendKey = "enter"
			st.nui.SaveAndApplySettings()
		}),
		segBtn("set-ai-send-ctrl", st.nui.T("settings.sendKeyCtrlEnter"), sendKey == "ctrl-enter", func() {
			s.AI.SendKey = "ctrl-enter"
			st.nui.SaveAndApplySettings()
		}),
	).Gap(4).Width(fluidui.Px(240)).NoShrink()

	prefsCard := st.settingGroup(
		st.settingRow(st.nui.T("settings.autoCompact"), st.nui.T("settings.autoCompactDesc"),
			fluidui.NewSwitch(fluidui.SwitchProps{
				Checked: s.AI.AutoCompact == nil || *s.AI.AutoCompact,
				OnChange: func(v bool) {
					val := v
					s.AI.AutoCompact = &val
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-ai-autocompact"),
		),
		st.settingRow(st.nui.T("settings.contextTokenBudget"), st.nui.T("settings.contextTokenBudgetDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(budget),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 4000 {
						s.AI.ContextTokenBudget = n
						st.nui.SaveAndApplySettings()
					}
				},
			}).ID("set-ai-budget").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.summaryModel"), st.nui.T("settings.summaryModelDesc"),
			fluidui.NewSelect(fluidui.SelectProps{
				Value:   summaryVal,
				Options: summaryOpts,
				OnChange: func(v string) {
					if v == "__current__" {
						s.AI.SummaryModelID = ""
					} else {
						s.AI.SummaryModelID = v
					}
					st.nui.SaveAndApplySettings()
				},
			}).ID("set-ai-summary-model").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.aiRetryCount"), st.nui.T("settings.aiRetryDesc"),
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(retryCount),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n <= 20 {
						s.AI.RetryCount = &n
						st.nui.SaveAndApplySettings()
					}
				},
			}).ID("set-ai-retry").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.aiRetryInterval"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(retryInterval),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 1 && n <= 60 {
						s.AI.RetryIntervalSeconds = &n
						st.nui.SaveAndApplySettings()
					}
				},
			}).ID("set-ai-retry-interval").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.maxTurns"), "",
			fluidui.NewInput(fluidui.InputProps{
				Value: strconv.Itoa(maxTurns),
				OnCommit: func(v string) {
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && n <= 200 {
						s.AI.MaxTurns = &n
						st.nui.SaveAndApplySettings()
					}
				},
			}).ID("set-ai-max-turns").Width(fluidui.Px(240)).Height(fluidui.Px(34)),
		),
		st.settingRow(st.nui.T("settings.userMessageStyle"), st.nui.T("settings.userMessageStyleDesc"), msgStyleSeg),
		st.settingRow(st.nui.T("settings.sendKey"), st.nui.T("settings.sendKeyDesc"), sendKeySeg),
	)

	// Model List Card matching Screenshot 8
	var modelRows []fluidui.Element
	modelRows = append(modelRows, fluidui.FlexRow(
		fluidui.Text(st.nui.T("settings.modelListDesc")).FontSize(13).Color(p.TextMuted).Grow(1),
		fluidui.NewButton("+ "+st.nui.T("settings.addModel"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			OnClick: func() { st.showAddAIModelDialog() },
		}).ID("set-ai-add-model").Height(fluidui.Px(30)),
	).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).NoShrink())

	if len(cfg.Models) == 0 {
		modelRows = append(modelRows, fluidui.Text(st.nui.T("db.noData")).FontSize(13).Color(p.TextMuted).Padding(18, 20, 18, 20))
	} else {
		for _, m := range cfg.Models {
			model := m
			enabled := model.Enabled == nil || *model.Enabled
			sub := model.Model
			if model.BaseURL != "" {
				sub = model.Model + " @ " + model.BaseURL
			}
			row := fluidui.FlexRow(
				fluidui.FlexColumn(
					fluidui.FlexRow(
						fluidui.NewIcon(lucide.Bot, fluidui.IconOptions{Color: p.TextSecondary}).Width(fluidui.Px(15)).Height(fluidui.Px(15)).NoShrink(),
						fluidui.Text(model.Name).FontSize(14).Weight(600).Color(p.TextPrimary).Truncate(true),
					).Gap(8).Align(fluidui.AlignCenter),
					fluidui.Text(sub).FontSize(12).Color(p.TextMuted).Truncate(true),
				).Gap(3).Grow(1).ClipContent(true),
				fluidui.NewSwitch(fluidui.SwitchProps{
					Checked: enabled,
					OnChange: func(v bool) {
						go func() {
							st.nui.StoreWrite.Lock()
							defer st.nui.StoreWrite.Unlock()
							cur, err := st.nui.App.LoadAIModels()
							if err != nil {
								return
							}
							for i := range cur.Models {
								if cur.Models[i].ID == model.ID {
									val := v
									cur.Models[i].Enabled = &val
									break
								}
							}
							if err := st.nui.App.SaveAIModels(cur); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.Post(func() {
								st.nui.RenderActiveTab()
								st.nui.RenderRightDock()
							})
						}()
					},
				}).ID("set-ai-en-"+model.ID),
				st.nui.Metrics().HoverIconButton("set-ai-edit-"+model.ID, lucide.Pencil, 14, 24, p.TextMuted, p.TextPrimary, st.nui.T("common.edit"), func() { st.editAIModel(&model) }),
				st.nui.Metrics().HoverIconButton("set-ai-dup-"+model.ID, lucide.Copy, 14, 24, p.TextMuted, p.TextPrimary, st.nui.T("sidebar.duplicate"), func() {
					go func() {
						st.nui.StoreWrite.Lock()
						defer st.nui.StoreWrite.Unlock()
						cur, err := st.nui.App.LoadAIModels()
						if err != nil {
							return
						}
						dup := model
						dup.ID = uuid.NewString()
						dup.Name = model.Name + " (copy)"
						cur.Models = append(cur.Models, dup)
						if err := st.nui.App.SaveAIModels(cur); err != nil {
							st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							return
						}
						st.nui.Post(func() {
							st.nui.RenderActiveTab()
							st.nui.RenderRightDock()
						})
					}()
				}),
				st.nui.Metrics().HoverIconButton("set-ai-del-"+model.ID, lucide.Trash, 14, 24, p.Error, p.Error, st.nui.T("common.delete"), func() {
					st.nui.ConfirmAction(st.nui.T("common.delete"), model.Name, func() {
						go func() {
							st.nui.StoreWrite.Lock()
							defer st.nui.StoreWrite.Unlock()
							cur, err := st.nui.App.LoadAIModels()
							if err != nil {
								return
							}
							var kept []store.AIModelConfig
							for _, item := range cur.Models {
								if item.ID != model.ID {
									kept = append(kept, item)
								}
							}
							cur.Models = kept
							if err := st.nui.App.SaveAIModels(cur); err != nil {
								st.nui.Toast(st.nui.T("common.delete"), err.Error(), fluidui.Destructive)
								return
							}
							st.nui.Post(func() {
								st.nui.RenderActiveTab()
								st.nui.RenderRightDock()
							})
						}()
					})
				}),
			).Gap(10).Padding(14, 20, 14, 20).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgElevated)).NoShrink()
			modelRows = append(modelRows, components.HoverReveal(row, nil, p.BgElevated, p.BgHover, false))
		}
	}

	return fluidui.FlexColumn(
		st.settingSectionHeading(st.nui.T("settings.ai")),
		prefsCard,
		st.settingSectionHeading(st.nui.T("settings.modelList")),
		st.settingGroup(modelRows...),
	).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) showAddAIModelDialog() { st.editAIModel(nil) }
func (st *Tab) editAIModel(editing *store.AIModelConfig) {
	nameProp := fluidui.NewProperty("")
	urlProp := fluidui.NewProperty("https://api.openai.com/v1")
	modelProp := fluidui.NewProperty("")
	keyProp := fluidui.NewProperty("")
	proto := "openai"
	var original store.AIModelConfig
	if editing != nil {
		original = *editing
		nameProp.Set(original.Name)
		urlProp.Set(original.BaseURL)
		modelProp.Set(original.Model)
		keyProp.Set(original.APIKey)
		proto = original.Protocol
	}
	saving := false
	keyInput := fluidui.Input().ID("ai-new-key").BindValue(keyProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))
	keyInput.Widget.Password = true
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelName")}, fluidui.Input().ID("ai-new-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelProtocol")}, fluidui.NewSelect(fluidui.SelectProps{
			Value: proto,
			Options: []fluidui.SelectOption{
				{Value: "openai", Label: "OpenAI Compatible"},
				{Value: "anthropic", Label: "Anthropic"},
				{Value: "gemini", Label: "Gemini"},
			},
			OnChange: func(v string) { proto = v },
		}).ID("ai-new-proto").Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelBaseURL")}, fluidui.Input().ID("ai-new-url").BindValue(urlProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelModel")}, fluidui.Input().ID("ai-new-model").BindValue(modelProp).Placeholder(st.nui.T("settings.modelModelPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("settings.modelApiKey")}, keyInput).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			mod := strings.TrimSpace(modelProp.Get())
			if name == "" || mod == "" {
				return
			}
			if saving {
				return
			}
			next := original
			if editing == nil {
				next.ID = uuid.NewString()
			}
			next.Name = name
			next.Protocol = proto
			next.BaseURL = strings.TrimSpace(urlProp.Get())
			if next.Model != mod && len(next.Models) > 0 {
				next.Models = append([]string(nil), next.Models...)
				next.Models[0] = mod
			}
			next.Model = mod
			next.APIKey = keyProp.Get()
			saving = true
			st.saveRecord(func() error {
				cur, err := st.nui.App.LoadAIModels()
				if err != nil {
					return err
				}
				if editing == nil {
					cur.Models = append(cur.Models, next)
				} else if !ReplaceUnchanged(cur.Models, original, next, func(v store.AIModelConfig) string { return v.ID }) {
					return fmt.Errorf("%s", st.nui.T("sync.conflictTitle"))
				}
				return st.nui.App.SaveAIModels(cur)
			}, func() { saving = false }, true)
		}}).ID("record-save"),
	).Gap(8).Width(fluidui.Percent(100))
	title := st.nui.T("settings.addModel")
	if editing != nil {
		title = st.nui.T("common.edit") + " · " + original.Name
	}
	st.nui.ShowModal("add-ai-model", title, "", 460, body, footer)
}
