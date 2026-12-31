//go:build fluidui && !server && !android

package settings

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
)

type settingsResource struct {
	name, description, hint   string
	enabled, locked, readOnly bool
}

func (st *Tab) buildResources(kind string) fluidui.Element {
	n := st.nui
	app := n.App
	prefix := "settings." + kind
	if st.resourceQuery == nil {
		st.resourceQuery = make(map[string]string)
	}
	var entries []settingsResource
	var err error
	icon := lucide.SquareSlash
	lock, enable, remove := app.SetCommandLocked, app.SetCommandEnabled, app.DeleteCommand
	if kind == "commands" {
		list, e := app.ListCommands()
		err = e
		for _, c := range list {
			entries = append(entries, settingsResource{c.Name, c.Description, c.ArgumentHint, c.Enabled, c.Locked, c.Origin == "imported"})
		}
	} else {
		icon = lucide.Sparkles
		lock, enable, remove = app.SetSkillLocked, app.SetSkillEnabled, app.DeleteSkill
		list, e := app.ListSkills()
		err = e
		for _, c := range list {
			entries = append(entries, settingsResource{c.Name, c.Description, "", c.Enabled, c.Locked, c.IsSystem || c.Origin == "imported"})
		}
	}
	if err != nil {
		return fluidui.Text(err.Error()).Color(n.Palette.TextMuted)
	}
	apply := func(err error) {
		if err != nil {
			n.Toast(n.T(prefix), err.Error(), fluidui.Destructive)
		}
		n.RenderActiveTab()
	}
	query := fluidui.NewProperty(st.resourceQuery[kind])
	search := fluidui.Input().ID(kind + "-search").Placeholder(n.T(prefix + "Search")).BindValue(query).OnChange(func(v string) {
		st.resourceQuery[kind] = v
		n.RenderActiveTab()
	}).Grow(1).Height(fluidui.Px(32))
	header := fluidui.FlexRow(search, fluidui.NewButton(n.T("settings.commandsCreate"), fluidui.ButtonProps{Icons: fluidui.IconSlots{Leading: lucide.Plus}, OnClick: func() { st.resourceEditor(kind, settingsResource{}) }}).ID(kind+"-new")).Gap(8).Width(fluidui.Percent(100))
	var rows []fluidui.Element
	for _, c := range entries {
		if !strings.Contains(strings.ToLower(c.name+" "+c.description), strings.ToLower(strings.TrimSpace(query.Get()))) {
			continue
		}
		label := c.name
		if kind == "commands" {
			label = "/" + label
		}
		state := "Unlocked"
		if c.locked {
			state = "Locked"
		}
		id := kind + "-" + c.name
		row := fluidui.FlexRow(
			fluidui.NewIcon(icon, fluidui.IconOptions{Color: n.Palette.Accent}).Width(fluidui.Px(16)).Height(fluidui.Px(16)),
			fluidui.FlexColumn(fluidui.Text(label).Weight(500).FontSize(14).Truncate(true), fluidui.Text(c.description).FontSize(12).Color(n.Palette.TextMuted).Truncate(true)).Grow(1).ClipContent(true),
			fluidui.NewSwitch(fluidui.SwitchProps{Checked: c.enabled, OnChange: func(v bool) { apply(enable(c.name, v)) }}).ID(id+"-enabled"),
			fluidui.NewButton(n.T(prefix+state), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { apply(lock(c.name, !c.locked)) }}).ID(id+"-lock"),
			fluidui.NewButton(n.T("common.edit"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { st.resourceEditor(kind, c) }}).ID(id+"-edit").Disabled(c.locked || c.readOnly),
			fluidui.NewButton(n.T("common.delete"), fluidui.ButtonProps{Variant: fluidui.Destructive, OnClick: func() { n.ConfirmAction(n.T("common.delete"), c.name, func() { apply(remove(c.name)) }) }}).ID(id+"-delete").Disabled(c.locked || c.readOnly),
		).Align(fluidui.AlignCenter).Gap(8).Padding(12, 14, 12, 14).Width(fluidui.Percent(100)).NoShrink()
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("sidebar.noSearchResults")).Color(n.Palette.TextMuted).Padding(18, 20, 18, 20))
	}
	return fluidui.FlexColumn(st.settingSectionHeading(n.T(prefix)), header, st.settingGroup(rows...)).Gap(14).Width(fluidui.Percent(100))
}

func (st *Tab) resourceEditor(kind string, c settingsResource) {
	n := st.nui
	prefix := "settings." + kind
	if c.locked || c.readOnly {
		return
	}
	editing := c.name != ""
	title := n.T("settings.commandsCreate") + " · " + n.T(prefix)
	var text string
	if editing {
		title = n.T("common.edit") + " · " + c.name
		get := n.App.GetCommandBody
		if kind == "skills" {
			get = n.App.GetSkillBody
		}
		v, err := get(c.name)
		if err != nil {
			n.Toast(title, err.Error(), fluidui.Destructive)
			return
		}
		text = v
	}
	name, desc, hint, body := fluidui.NewProperty(c.name), fluidui.NewProperty(c.description), fluidui.NewProperty(c.hint), fluidui.NewProperty(text)
	var fields []fluidui.Element
	add := func(key string, e fluidui.Element) {
		fields = append(fields, fluidui.NewField(fluidui.FieldProps{Label: n.T(prefix + key)}, e.ID("resource-"+key).Width(fluidui.Percent(100))).Width(fluidui.Percent(100)))
	}
	add("Name", fluidui.Input().BindValue(name).Disabled(editing).Height(fluidui.Px(32)))
	add("Description", fluidui.Input().BindValue(desc).Height(fluidui.Px(32)))
	if kind == "commands" {
		add("ArgumentHint", fluidui.Input().BindValue(hint).Height(fluidui.Px(32)))
	}
	add("Body", fluidui.Textarea().BindValue(body).Height(fluidui.Px(190)))
	save := func() {
		key := strings.TrimSpace(name.Get())
		var err error
		if kind == "commands" {
			put := n.App.CreateCommand
			if editing {
				put = n.App.SaveCommand
			}
			err = put(key, desc.Get(), hint.Get(), body.Get())
		} else {
			put := n.App.CreateSkill
			if editing {
				put = n.App.SaveSkill
			}
			err = put(key, desc.Get(), body.Get())
		}
		if err != nil {
			n.Toast(title, err.Error(), fluidui.Destructive)
			return
		}
		st.resourceQuery[kind] = ""
		n.CloseModal()
		n.RenderActiveTab()
	}
	n.ShowModal("resource-editor", title, "", 540, fluidui.FlexColumn(fields...).Gap(10).Width(fluidui.Percent(100)), fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: n.CloseModal}),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{OnClick: save}).ID("resource-save")).Gap(8))
}

// Edit transport settings without displaying environment variables, arguments
// or HTTP credentials as plaintext. An untouched field preserves its exact value.
func (st *Tab) mcpEditor(c store.MCPClientConfig) {
	n := st.nui
	name, cmd, url := fluidui.NewProperty(c.Name), fluidui.NewProperty(c.Command), fluidui.NewProperty(c.URL)
	encode := func(v any) string {
		raw, _ := json.Marshal(v)
		if string(raw) == "null" {
			return ""
		}
		return string(raw)
	}
	args, env, headers := fluidui.NewProperty(encode(c.Args)), fluidui.NewProperty(encode(c.Env)), fluidui.NewProperty(encode(c.Headers))
	next := c
	busy := false
	field := func(label string, control fluidui.Element) fluidui.Element {
		return fluidui.NewField(fluidui.FieldProps{Label: label}, control.Width(fluidui.Percent(100)).Height(fluidui.Px(32))).Width(fluidui.Percent(100))
	}
	title := n.T("settings.mcpClientAdd")
	if c.Name != "" {
		title = n.T("settings.mcpClientEdit")
	}
	body := fluidui.FlexColumn(
		field(n.T("settings.mcpClientName"), fluidui.Input().ID("mcpc-name").BindValue(name)),
		field(n.T("settings.mcpClientTransport"), fluidui.NewSelect(fluidui.SelectProps{Value: c.Transport, Options: []fluidui.SelectOption{
			{Value: "stdio", Label: "stdio"}, {Value: "streamable-http", Label: "Streamable HTTP"}, {Value: "sse", Label: "SSE"},
		}, OnChange: func(v string) { next.Transport = v }}).ID("mcpc-transport")),
		field(n.T("settings.mcpClientCommand"), fluidui.Input().ID("mcpc-command").BindValue(cmd)),
		field("Args · JSON", components.PasswordInput("mcpc-args", args)),
		field("Env · JSON", components.PasswordInput("mcpc-env", env)),
		field(n.T("settings.mcpClientUrl"), components.PasswordInput("mcpc-url", url)),
		field(n.T("settings.mcpClientHeaders"), components.PasswordInput("mcpc-headers", headers)),
		fluidui.FlexRow(fluidui.Text(n.T("settings.enabled")), fluidui.NewSwitch(fluidui.SwitchProps{Checked: c.Enabled, OnChange: func(v bool) { next.Enabled = v }}).ID("mcpc-enabled")).Gap(8),
	).Gap(8).Width(fluidui.Percent(100))
	save := func() {
		if busy {
			return
		}
		draft := next
		draft.Name = strings.TrimSpace(name.Get())
		draft.Command = cmd.Get()
		draft.URL = url.Get()
		// Decode into new allocations, never mutate maps shared with the original.
		draft.Args = nil
		draft.Env = nil
		draft.Headers = nil
		decode := func(v string, dst any) bool {
			return strings.TrimSpace(v) == "" || json.Unmarshal([]byte(v), dst) == nil
		}
		if !decode(args.Get(), &draft.Args) || !decode(env.Get(), &draft.Env) || !decode(headers.Get(), &draft.Headers) {
			n.Toast(title, "Args · JSON [] / Env, Headers · JSON {}", fluidui.Destructive)
			return
		}
		if err := draft.Validate(); err != nil {
			n.Toast(title, err.Error(), fluidui.Destructive)
			return
		}
		duplicate := errors.New(n.T("settings.mcpClientNameExists"))
		stale := errors.New(n.T("sync.conflictTitle"))
		busy = true
		st.saveRecord(func() error {
			list, err := n.App.ListMCPClients()
			if err != nil {
				return err
			}
			for _, row := range list {
				if row.Name == draft.Name && row.Name != c.Name {
					return duplicate
				}
				if row.Name == c.Name && !reflect.DeepEqual(row, c) {
					return stale
				}
			}
			if c.Name != "" {
				return n.App.UpdateMCPClient(c.Name, draft)
			}
			return n.App.SaveMCPClient(draft)
		}, func() { busy = false }, false)
	}
	n.ShowModal("mcpc-editor", title, "", 510, body, fluidui.FlexRow(fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{OnClick: n.CloseModal}), fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{OnClick: save}).ID("mcpc-save")).Gap(8))
}
