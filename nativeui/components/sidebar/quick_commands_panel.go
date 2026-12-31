//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/store"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (n *Panels) BuildQuickCommandsPanel() fluidui.Element {
	p := n.Palette
	data, err := n.App.LoadQuickCommands()
	if err != nil {
		return fluidui.Text(err.Error()).FontSize(12).Color(p.TextMuted).Padding(12)
	}
	addBtn := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			n.MenuItem("add-cmd", "quickCommands.addCommand", lucide.Plus),
			n.MenuItem("add-grp", "quickCommands.addGroup", lucide.BookmarkPlus),
		},
		OnAction: func(act string) {
			switch act {
			case "add-cmd":
				n.showEditQuickCommandDialog(nil, "")
			case "add-grp":
				n.showAddQuickCommandGroupDialog()
			}
		},
	}).ID("qc-add-menu").Size(28, 28).NoShrink()
	addBtn.Widget.Icons.Leading = lucide.Plus
	addBtn.Widget.PopupBounds.W = 156

	header := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       n.QcSearch,
			Placeholder: n.T("quickCommands.searchPlaceholder"),
			OnChange: func(v string) {
				n.QcSearch = v
				n.RenderSidebar()
			},
		}).ID("qc-search-input").Grow(1).Height(fluidui.Px(30)),
		addBtn,
	).Gap(6).Padding(8, 8, 6, 8).Align(fluidui.AlignCenter).NoShrink()

	q := strings.ToLower(strings.TrimSpace(n.QcSearch))
	matches := func(c store.QuickCommand) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(c.Name), q) ||
			strings.Contains(strings.ToLower(c.Command), q) ||
			strings.Contains(strings.ToLower(c.Remark), q)
	}

	deleteCmd := func(c store.QuickCommand) {
		label := c.Name
		if label == "" {
			label = c.Command
		}
		n.ConfirmAction(n.T("quickCommands.deleteCommand"), label, func() {
			go func() {
				n.StoreWrite.Lock()
				defer n.StoreWrite.Unlock()
				d, err := n.App.LoadQuickCommands()
				if err != nil {
					return
				}
				var kept []store.QuickCommand
				for _, x := range d.Commands {
					if x.ID != c.ID {
						kept = append(kept, x)
					}
				}
				d.Commands = kept
				_ = n.App.SaveQuickCommands(d)
				n.Post(n.RenderSidebar)
			}()
		})
	}

	copyCmd := func(c store.QuickCommand) {
		if n.Desktop != nil {
			n.Desktop.Clipboard.SetText(c.Command)
			n.Toast(n.T("quickCommands.copied"), "", fluidui.Default)
		}
	}

	buildCmdRow := func(idx int, c store.QuickCommand, indented bool) fluidui.Element {
		preview := strings.Join(strings.Fields(c.Command), " ")
		var textCol fluidui.Element
		if strings.TrimSpace(c.Name) != "" {
			textCol = fluidui.FlexColumn(
				fluidui.Text(c.Name).FontSize(14).Weight(500).Color(p.TextPrimary).Truncate(true),
				fluidui.Text(preview).FontSize(12).Color(p.TextMuted).Truncate(true),
			).Gap(2).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true)
		} else {
			textCol = fluidui.FlexColumn(
				fluidui.Text(preview).FontSize(13).Color(p.TextPrimary).Truncate(true),
			).Justify(fluidui.JustifyCenter).Grow(1).ClipContent(true)
		}

		actions := fluidui.FlexRow(
			n.Metrics().HoverIconButton(fmt.Sprintf("qc-run-%d", idx), lucide.Play, 14, 24, p.TextSecondary, p.Accent, n.T("quickCommands.run"), func() {
				n.SendToActiveTerminal(c.Command + "\r")
			}),
			n.Metrics().HoverIconButton(fmt.Sprintf("qc-paste-%d", idx), lucide.Clipboard, 14, 24, p.TextSecondary, p.Accent, n.T("common.paste"), func() {
				n.SendToActiveTerminal(c.Command)
			}),
			n.Metrics().HoverIconButton(fmt.Sprintf("qc-copy-%d", idx), lucide.Copy, 14, 24, p.TextSecondary, p.Accent, n.T("common.copy"), func() {
				copyCmd(c)
			}),
		).ID(fmt.Sprintf("qc-actions-%d", idx)).Gap(2).Align(fluidui.AlignCenter).NoShrink()

		leftPad := 10.0
		if indented {
			leftPad = 20.0
		}
		row := fluidui.FlexRow(
			components.Clickable(
				fluidui.FlexRow(textCol).ID(fmt.Sprintf("qc-click-%d", idx)).Height(fluidui.Px(46)).Align(fluidui.AlignCenter).Grow(1).ClipContent(true),
				func() { n.SendToActiveTerminal(c.Command + "\r") },
			),
			actions,
		).ID(fmt.Sprintf("qc-row-%d", idx)).
			Gap(4).Height(fluidui.Px(50)).Padding(0, 8, 0, leftPad).
			Align(fluidui.AlignCenter).Radius(8).ClipContent(true).
			Background(fluidui.Solid(p.BgBase)).NoShrink()
		row = components.HoverReveal(row, actions.Widget, p.BgBase, p.BgHover, false)

		ctxMenu := fluidui.ContextMenuProps{
			Options: []fluidui.SelectOption{
				n.MenuItem("run", "quickCommands.run", lucide.Play),
				n.MenuItem("paste", "common.paste", lucide.Clipboard),
				n.MenuItem("copy", "common.copy", lucide.Copy),
				{Kind: fluidui.MenuSeparator},
				n.MenuItem("edit", "quickCommands.editCommand", lucide.Pencil),
				{Value: "delete", Label: n.T("quickCommands.deleteCommand"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
			},
			OnAction: func(act string) {
				switch act {
				case "run":
					n.SendToActiveTerminal(c.Command + "\r")
				case "paste":
					n.SendToActiveTerminal(c.Command)
				case "copy":
					copyCmd(c)
				case "edit":
					cCopy := c
					n.showEditQuickCommandDialog(&cCopy, c.GroupID)
				case "delete":
					deleteCmd(c)
				}
			},
		}
		return fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("qc-ctx-%d", idx)).Height(fluidui.Px(50)).Fluid().NoShrink()
	}

	var rows []fluidui.Element
	rowIdx := 0
	if len(data.Groups) > 0 {
		validGroups := make(map[string]bool, len(data.Groups))
		for _, g := range data.Groups {
			validGroups[g.ID] = true
			grp := g
			var grpCmds []store.QuickCommand
			for _, c := range data.Commands {
				if c.GroupID == grp.ID && matches(c) {
					grpCmds = append(grpCmds, c)
				}
			}
			if q != "" && len(grpCmds) == 0 {
				continue
			}
			expKey := "qc-grp:" + grp.ID
			expanded := n.groupOpen(expKey)
			if q != "" {
				expanded = true
			}
			chev := lucide.ChevronRight
			if expanded {
				chev = lucide.ChevronDown
			}
			rows = append(rows, components.Clickable(fluidui.FlexRow(
				fluidui.NewIcon(chev, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(grp.Name).FontSize(13).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
				fluidui.Text(fmt.Sprintf("%d", len(grpCmds))).FontSize(11).Color(p.TextDisabled).NoShrink(),
			).ID("qc-grp-hdr-"+grp.ID).Gap(6).Height(fluidui.Px(32)).Padding(0, 8, 0, 6).Align(fluidui.AlignCenter).Radius(6).NoShrink(), func() {
				n.ExpandedGroups[expKey] = !n.groupOpen(expKey)
				n.RenderSidebar()
			}))
			if expanded {
				for _, c := range grpCmds {
					rows = append(rows, buildCmdRow(rowIdx, c, true))
					rowIdx++
				}
			}
		}
		var ungrouped []store.QuickCommand
		for _, c := range data.Commands {
			if (c.GroupID == "" || !validGroups[c.GroupID]) && matches(c) {
				ungrouped = append(ungrouped, c)
			}
		}
		if len(ungrouped) > 0 {
			expKey := "qc-grp:__ungrouped__"
			expanded := n.groupOpen(expKey)
			if q != "" {
				expanded = true
			}
			chev := lucide.ChevronRight
			if expanded {
				chev = lucide.ChevronDown
			}
			rows = append(rows, components.Clickable(fluidui.FlexRow(
				fluidui.NewIcon(chev, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(n.T("quickCommands.noGroup")).FontSize(13).Weight(500).Color(p.TextSecondary).Truncate(true).Grow(1),
				fluidui.Text(fmt.Sprintf("%d", len(ungrouped))).FontSize(11).Color(p.TextDisabled).NoShrink(),
			).ID("qc-grp-hdr-ungrouped").Gap(6).Height(fluidui.Px(32)).Padding(0, 8, 0, 6).Align(fluidui.AlignCenter).Radius(6).NoShrink(), func() {
				n.ExpandedGroups[expKey] = !n.groupOpen(expKey)
				n.RenderSidebar()
			}))
			if expanded {
				for _, c := range ungrouped {
					rows = append(rows, buildCmdRow(rowIdx, c, true))
					rowIdx++
				}
			}
		}
	} else {
		for _, c := range data.Commands {
			if !matches(c) {
				continue
			}
			rows = append(rows, buildCmdRow(rowIdx, c, false))
			rowIdx++
		}
	}

	if len(rows) == 0 {
		rows = append(rows, fluidui.Text(n.T("quickCommands.empty")).FontSize(12).Color(p.TextMuted).Padding(12))
	}
	return fluidui.FlexColumn(
		header,
		fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
			fluidui.FlexColumn(rows...).Gap(2).Padding(2, 8, 8, 8).Fluid(),
		).Grow(1).Fill(),
	).Grow(1).Fill()
}

func (n *Panels) showAddQuickCommandDialog() {
	n.showEditQuickCommandDialog(nil, "")
}

func (n *Panels) showEditQuickCommandDialog(edit *store.QuickCommand, defaultGroupID string) {
	nameProp := fluidui.NewProperty("")
	cmdProp := fluidui.NewProperty("")
	remarkProp := fluidui.NewProperty("")
	if edit != nil {
		nameProp.Set(edit.Name)
		cmdProp.Set(edit.Command)
		remarkProp.Set(edit.Remark)
	}
	title := n.T("quickCommands.addCommand")
	if edit != nil {
		title = n.T("quickCommands.editCommand")
	}
	body := fluidui.FlexColumn(
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.name")}, fluidui.Input().ID("qc-new-name").BindValue(nameProp).Placeholder(n.T("quickCommands.namePlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.command")}, fluidui.Textarea().ID("qc-new-cmd").BindValue(cmdProp).Placeholder(n.T("quickCommands.commandPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(96))).Width(fluidui.Percent(100)),
		fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.remark")}, fluidui.Input().ID("qc-new-remark").BindValue(remarkProp).Placeholder(n.T("quickCommands.remarkPlaceholder")).Width(fluidui.Percent(100)).Height(fluidui.Px(34))).Width(fluidui.Percent(100)),
	).Gap(10).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: n.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			name := strings.TrimSpace(nameProp.Get())
			cmd := strings.TrimSpace(cmdProp.Get())
			remark := strings.TrimSpace(remarkProp.Get())
			if cmd == "" {
				n.Toast(n.T("quickCommands.command"), n.T("quickCommands.commandRequired"), fluidui.Destructive)
				return
			}
			n.CloseModal()
			go func() {
				n.StoreWrite.Lock()
				defer n.StoreWrite.Unlock()
				d, _ := n.App.LoadQuickCommands()
				if edit != nil {
					for i := range d.Commands {
						if d.Commands[i].ID == edit.ID {
							d.Commands[i].Name = name
							d.Commands[i].Command = cmd
							d.Commands[i].Remark = remark
							break
						}
					}
				} else {
					d.Commands = append(d.Commands, store.QuickCommand{
						ID:      "qc-" + uuid.NewString()[:8],
						Name:    name,
						Command: cmd,
						Remark:  remark,
						GroupID: defaultGroupID,
					})
				}
				if err := n.App.SaveQuickCommands(d); err != nil {
					n.Toast(n.T("common.save"), err.Error(), fluidui.Destructive)
					return
				}
				n.Post(n.RenderSidebar)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	n.ShowModal("add-quick-cmd", title, "", 460, body, footer)
}

func (n *Panels) showAddQuickCommandGroupDialog() {
	nameProp := fluidui.NewProperty("")
	body := fluidui.NewField(fluidui.FieldProps{Label: n.T("quickCommands.groupName")},
		fluidui.Input().ID("qc-grp-name").BindValue(nameProp).Placeholder(n.T("quickCommands.groupName")).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
	).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(n.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: n.CloseModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(n.T("common.save"), fluidui.ButtonProps{Variant: fluidui.Default, OnClick: func() {
			nm := strings.TrimSpace(nameProp.Get())
			if nm == "" {
				return
			}
			n.CloseModal()
			go func() {
				n.StoreWrite.Lock()
				defer n.StoreWrite.Unlock()
				d, _ := n.App.LoadQuickCommands()
				d.Groups = append(d.Groups, store.QuickCommandGroup{
					ID:        "qcg-" + uuid.NewString()[:8],
					Name:      nm,
					SortOrder: len(d.Groups),
				})
				_ = n.App.SaveQuickCommands(d)
				n.Post(n.RenderSidebar)
			}()
		}}),
	).Gap(8).Width(fluidui.Percent(100))
	n.ShowModal("add-quick-cmd-grp", n.T("quickCommands.addGroup"), "", 380, body, footer)
}
