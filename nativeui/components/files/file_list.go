//go:build fluidui && !server && !android

package files

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
)

func (st *Tab) buildLocalPane() fluidui.Element {
	p := st.nui.Palette
	localProp := fluidui.NewProperty(st.localCwd)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.local")).FontSize(11).Weight(600).Color(p.Accent).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.ListLocal(filepath.Dir(st.localCwd)) },
		}).ID("sftp-loc-up-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.localCwd,
			OnCommit: func(v string) { st.ListLocal(strings.TrimSpace(v)) },
		}).ID("sftp-loc-path-"+st.nui.Tab.ID).BindValue(localProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.ListLocal(st.localCwd) },
		}).ID("sftp-loc-ref-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for idx, f := range st.LocalFiles {
		item := f
		ic := lucide.File
		icColor := p.TextSecondary
		if item.IsDir {
			ic = lucide.Folder
			icColor = p.CatGroup
		}
		sizeStr := "-"
		if !item.IsDir {
			sizeStr = formatByteSize(item.Size)
		}
		rows = append(rows, components.Clickable(fluidui.FlexRow(
			fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
			fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(72)).NoShrink(),
			fluidui.NewButton(st.nui.T("sftp.sendToRemote"), fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Upload, Options: fluidui.IconOptions{Color: p.Accent}},
				OnClick: func() {
					src := filepath.Join(st.localCwd, item.Name)
					dst := path.Join(st.CWD, item.Name)
					go func() {
						if _, err := st.nui.App.SftpPut(st.SessionID, src, dst, item.IsDir); err != nil {
							st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							st.nui.Toast(st.nui.T("sftp.sendToRemote"), item.Name, fluidui.Default)
							st.nui.Post(func() { st.ListDir(st.CWD) })
						}
					}()
				},
			}).ID(fmt.Sprintf("sftp-up-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
		).ID(fmt.Sprintf("sftp-loc-row-%s-%d", st.nui.Tab.ID, idx)).
			Gap(6).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Radius(4), func() {
			if item.IsDir {
				st.ListLocal(filepath.Join(st.localCwd, item.Name))
			}
		}))
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-loc-list-" + st.nui.Tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("sftp-loc-pane-" + st.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *Tab) buildRemotePane() fluidui.Element {
	p := st.nui.Palette
	pathProp := fluidui.NewProperty(st.CWD)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.remote")).FontSize(11).Weight(600).Color(p.CatFileTransfer).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.ListDir(path.Dir(st.CWD)) },
		}).ID("sftp-up-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.CWD,
			OnCommit: func(v string) { st.ListDir(strings.TrimSpace(v)) },
		}).ID("sftp-path-"+st.nui.Tab.ID).BindValue(pathProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewInput(fluidui.InputProps{
			Value:       st.filter,
			Placeholder: st.nui.T("sftp.filterByName"),
			OnChange: func(v string) {
				st.filter = v
				st.nui.RenderActiveTab()
			},
		}).ID("sftp-filter-"+st.nui.Tab.ID).Width(fluidui.Px(120)).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.ListDir(st.CWD) },
		}).ID("sftp-refresh-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.FolderPlus, Options: fluidui.IconOptions{}},
			OnClick: func() {
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sftp-mkdir-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
				).Width(fluidui.Percent(100))
				footer := fluidui.FlexRow(
					fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
					fluidui.FlexRow().Grow(1),
					fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
						Variant: fluidui.Default,
						OnClick: func() {
							nm := strings.TrimSpace(nameProp.Get())
							if nm == "" {
								return
							}
							st.nui.CloseModal()
							target := path.Join(st.CWD, nm)
							go func() {
								if err := st.nui.App.SftpMakeDir(st.SessionID, target); err != nil {
									st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.Post(func() { st.ListDir(st.CWD) })
								}
							}()
						},
					}),
				).Gap(8).Width(fluidui.Percent(100))
				st.nui.ShowModal("dlg-sftp-mkdir", st.nui.T("sftp.newDirectory"), "", 380, body, footer)
			},
		}).ID("sftp-mkdir-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons: fluidui.IconSlots{Leading: func() lucide.Icon {
				if st.showHidden {
					return lucide.Eye
				}
				return lucide.EyeOff
			}(), Options: fluidui.IconOptions{}},
			OnClick: func() {
				st.showHidden = !st.showHidden
				st.nui.RenderActiveTab()
			},
		}).ID("sftp-hidden-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.Columns2, Options: fluidui.IconOptions{}},
			OnClick: func() {
				st.dualPane = !st.dualPane
				st.nui.RenderActiveTab()
			},
		}).ID("sftp-dual-"+st.nui.Tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	header := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.name")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Grow(1),
		fluidui.Text(st.nui.T("sftp.size")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(75)).NoShrink(),
		fluidui.Text(st.nui.T("sftp.permission")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(85)).NoShrink(),
		fluidui.Text("").Width(fluidui.Px(78)).NoShrink(),
	).Gap(6).Padding(5, 10, 5, 10).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var rows []fluidui.Element
	if st.ErrMsg != "" {
		rows = append(rows, fluidui.Text(st.ErrMsg).Color(p.Error).Padding(16))
	} else if st.Loading && len(st.Files) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("companion.connecting")).Color(p.TextMuted).Padding(16))
	} else {
		q := strings.ToLower(strings.TrimSpace(st.filter))
		for idx, f := range st.Files {
			item := f
			if !st.showHidden && strings.HasPrefix(item.Name, ".") {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
				continue
			}
			ic := lucide.File
			icColor := p.TextSecondary
			if item.IsDir {
				ic = lucide.Folder
				icColor = p.CatGroup
			}
			sizeStr := "-"
			if !item.IsDir {
				sizeStr = formatByteSize(item.Size)
			}
			row := components.Clickable(fluidui.FlexRow(
				fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
				fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(75)).NoShrink(),
				fluidui.Text(item.Mode).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(85)).NoShrink(),
				fluidui.NewButton(st.nui.T("sftp.sendToLocal"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Download, Options: fluidui.IconOptions{Color: p.Accent}},
					OnClick: func() {
						src := path.Join(st.CWD, item.Name)
						dst := filepath.Join(st.localCwd, item.Name)
						go func() {
							if _, err := st.nui.App.SftpGet(st.SessionID, src, dst, item.IsDir); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.Toast(st.nui.T("sftp.sendToLocal"), item.Name, fluidui.Default)
								st.nui.Post(func() { st.ListLocal(st.localCwd) })
							}
						}()
					},
				}).ID(fmt.Sprintf("sftp-dl-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton(st.nui.T("common.rename"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Pencil, Options: fluidui.IconOptions{}},
					OnClick: func() {
						oldPath := path.Join(st.CWD, item.Name)
						newProp := fluidui.NewProperty(item.Name)
						body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
							fluidui.Input().ID("sftp-rename-input").BindValue(newProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
						).Width(fluidui.Percent(100))
						footer := fluidui.FlexRow(
							fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
							fluidui.FlexRow().Grow(1),
							fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
								Variant: fluidui.Default,
								OnClick: func() {
									nm := strings.TrimSpace(newProp.Get())
									if nm == "" || nm == item.Name {
										st.nui.CloseModal()
										return
									}
									st.nui.CloseModal()
									newPath := path.Join(st.CWD, nm)
									go func() {
										if err := st.nui.App.SftpRename(st.SessionID, oldPath, newPath); err != nil {
											st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
										} else {
											st.nui.Post(func() { st.ListDir(st.CWD) })
										}
									}()
								},
							}),
						).Gap(8).Width(fluidui.Percent(100))
						st.nui.ShowModal("dlg-sftp-rename", st.nui.T("common.rename"), oldPath, 400, body, footer)
					},
				}).ID(fmt.Sprintf("sftp-ren-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton(st.nui.T("common.copy"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Copy, Options: fluidui.IconOptions{}},
					OnClick: func() {
						full := path.Join(st.CWD, item.Name)
						if st.nui.Desktop != nil {
							st.nui.Desktop.Clipboard.SetText(full)
							st.nui.Toast(st.nui.T("common.copy"), full, fluidui.Default)
						}
					},
				}).ID(fmt.Sprintf("sftp-cp-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("Chmod", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Shield, Options: fluidui.IconOptions{}},
					OnClick:  func() { st.showChmodDialog(item) },
				}).ID(fmt.Sprintf("sftp-chmod-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						full := path.Join(st.CWD, item.Name)
						st.nui.ConfirmAction(st.nui.T("common.delete"), full, func() {
							go func() {
								if err := st.nui.App.SftpRemove(st.SessionID, full, item.IsDir); err != nil {
									st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.Post(func() { st.ListDir(st.CWD) })
								}
							}()
						})
					},
				}).ID(fmt.Sprintf("sftp-del-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
			).ID(fmt.Sprintf("sftp-row-%s-%d", st.nui.Tab.ID, idx)).
				Gap(6).
				Padding(4, 10, 4, 10).
				Align(fluidui.AlignCenter).
				Radius(4), func() {
				if item.IsDir {
					st.ListDir(path.Join(st.CWD, item.Name))
				} else {
					st.openFileEditor(item)
				}
			})
			rows = append(rows, row)
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-list-" + st.nui.Tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, header, scroll).ID("sftp-rem-pane-" + st.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *Tab) Build() fluidui.Element {
	if !st.dualPane {
		return st.buildRemotePane()
	}
	return fluidui.NewResizable(fluidui.ResizableProps{
		Options: fluidui.ResizableOptions{WithHandle: true},
	}, st.buildLocalPane(), st.buildRemotePane()).ID("sftp-dual-split-" + st.nui.Tab.ID).Grow(1).Fill()
}
