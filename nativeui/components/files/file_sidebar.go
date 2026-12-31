//go:build fluidui && !server && !android

package files

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
)

// buildSidebarCompact renders the 1:1 FileSidebar.vue + FileList.vue compact remote SFTP browser
// inside the left sidebar when an SSH terminal tab is active.
func (st *Tab) BuildSidebarCompact() fluidui.Element {
	p := st.nui.Palette

	canBack := st.histIdx > 0
	canForward := st.histIdx >= 0 && st.histIdx+1 < len(st.history)

	backOpt := st.nui.MenuItem("back", "sftp.back", lucide.ChevronLeft)
	backOpt.Disabled = !canBack
	fwdOpt := st.nui.MenuItem("forward", "sftp.forward", lucide.ChevronRight)
	fwdOpt.Disabled = !canForward
	upOpt := st.nui.MenuItem("up", "sftp.goUp", lucide.CornerLeftUp)
	newMenuOpt := st.nui.MenuItem("new-menu", "sftp.newMenu", lucide.FolderPlus,
		st.nui.MenuItem("new-file", "sftp.newFile", lucide.FilePlus),
		st.nui.MenuItem("mkdir", "sftp.newDirectory", lucide.FolderPlus),
	)
	hiddenKey := "sftp.showHidden"
	if st.showHidden {
		hiddenKey = "sftp.hideHidden"
	}
	hiddenOpt := st.nui.MenuItem("hidden", hiddenKey, lucide.Eye)
	hiddenOpt.Checked = st.showHidden

	moreMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: []fluidui.SelectOption{
			backOpt,
			fwdOpt,
			upOpt,
			{Kind: fluidui.MenuSeparator},
			newMenuOpt,
			{Kind: fluidui.MenuSeparator},
			hiddenOpt,
		},
		OnAction: func(act string) {
			switch act {
			case "back":
				if st.histIdx > 0 {
					st.histIdx--
					st.listDirHist(st.history[st.histIdx], false)
				}
			case "forward":
				if st.histIdx+1 < len(st.history) {
					st.histIdx++
					st.listDirHist(st.history[st.histIdx], false)
				}
			case "up":
				st.ListDir(path.Dir(st.CWD))
			case "new-file":
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sb-sftp-newfile-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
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
								if err := st.nui.App.SftpPutContent(st.SessionID, target, "", ""); err != nil {
									st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.Post(func() { st.ListDir(st.CWD) })
								}
							}()
						},
					}),
				).Gap(8).Width(fluidui.Percent(100))
				st.nui.ShowModal("dlg-sb-sftp-newfile", st.nui.T("sftp.newFile"), "", 380, body, footer)
			case "mkdir":
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sb-sftp-mkdir-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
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
				st.nui.ShowModal("dlg-sb-sftp-mkdir", st.nui.T("sftp.newDirectory"), "", 380, body, footer)
			case "hidden":
				st.showHidden = !st.showHidden
				st.RefreshUI()
			}
		},
	}).ID("sb-sftp-more-"+st.nui.Tab.ID).Size(st.nui.Metrics().Px(26), st.nui.Metrics().Px(26)).NoShrink()
	moreMenu.Widget.Icons.Leading = lucide.Ellipsis
	moreMenu.Widget.PopupBounds.W = 190

	// 1. Filter bar: [按名称过滤] [刷新] [上传] [⋯] — exact 1:1 match with FileList.vue!
	topBar := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       st.filter,
			Placeholder: st.nui.T("sftp.filterByName"),
			OnChange: func(v string) {
				st.filter = v
				st.RefreshUI()
			},
		}).ID("sb-sftp-filter-"+st.nui.Tab.ID).Grow(1).Height(fluidui.Px(34)),
		st.nui.Metrics().IconButton("sb-sftp-refresh-"+st.nui.Tab.ID, lucide.RefreshCw, 14, 26, p.TextMuted, func() { st.ListDir(st.CWD) }),
		st.nui.Metrics().IconButton("sb-sftp-upload-"+st.nui.Tab.ID, lucide.Upload, 14, 26, p.TextMuted, func() {
			localProp := fluidui.NewProperty(st.localCwd)
			body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.local")},
				fluidui.Input().ID("sb-sftp-up-path").BindValue(localProp).Placeholder("/path/to/local/file").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
			).Width(fluidui.Percent(100))
			footer := fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.CloseModal}),
				fluidui.FlexRow().Grow(1),
				fluidui.NewButton(st.nui.T("sftp.upload"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					OnClick: func() {
						src := strings.TrimSpace(localProp.Get())
						if src == "" {
							return
						}
						st.nui.CloseModal()
						dst := path.Join(st.CWD, filepath.Base(src))
						go func() {
							fi, err := os.Stat(src)
							if err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							if _, err := st.nui.App.SftpPut(st.SessionID, src, dst, fi.IsDir()); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.Toast(st.nui.T("sftp.upload"), filepath.Base(src), fluidui.Default)
								st.nui.Post(func() { st.ListDir(st.CWD) })
							}
						}()
					},
				}),
			).Gap(8).Width(fluidui.Percent(100))
			st.nui.ShowModal("dlg-sb-sftp-upload", st.nui.T("sftp.upload"), st.CWD, 420, body, footer)
		}),
		moreMenu,
	).Gap(4).Padding(8, 8, 8, 8).Align(fluidui.AlignCenter).NoShrink()

	// 2. PathBreadcrumb bar: clickable segments + click empty area to edit path + Bookmark dropdown!
	isBookmarked := false
	for _, bp := range st.nui.Settings.SFTPBookmarks.RemotePaths {
		if bp == st.CWD {
			isBookmarked = true
			break
		}
	}
	var bmOpts []fluidui.SelectOption
	if !isBookmarked {
		bmOpts = append(bmOpts, fluidui.SelectOption{Value: "save", Label: st.nui.T("sftp.bookmark.saveCurrent"), Icons: fluidui.IconSlots{Leading: lucide.BookmarkPlus}})
	} else {
		bmOpts = append(bmOpts,
			fluidui.SelectOption{Value: "saved-hint", Label: st.nui.T("sftp.bookmark.saved"), Disabled: true, Icons: fluidui.IconSlots{Leading: lucide.BookmarkCheck}},
			fluidui.SelectOption{Value: "remove-cur", Label: st.nui.T("sftp.bookmark.remove"), Icons: fluidui.IconSlots{Leading: lucide.Trash}},
		)
	}
	bmOpts = append(bmOpts, fluidui.SelectOption{Kind: fluidui.MenuSeparator})
	if len(st.nui.Settings.SFTPBookmarks.RemotePaths) == 0 {
		bmOpts = append(bmOpts, fluidui.SelectOption{Value: "empty", Label: st.nui.T("sftp.bookmark.empty"), Disabled: true, Icons: fluidui.IconSlots{Leading: lucide.Bookmark}})
	} else {
		for _, bp := range st.nui.Settings.SFTPBookmarks.RemotePaths {
			bmOpts = append(bmOpts, fluidui.SelectOption{Value: "go:" + bp, Label: bp, Checked: bp == st.CWD, Icons: fluidui.IconSlots{Leading: lucide.Bookmark}})
		}
	}
	bmMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: bmOpts,
		OnAction: func(act string) {
			switch {
			case act == "save":
				st.nui.Settings.SFTPBookmarks.RemotePaths = append(st.nui.Settings.SFTPBookmarks.RemotePaths, st.CWD)
				st.nui.SaveAndApplySettings()
			case act == "remove-cur":
				var kept []string
				for _, x := range st.nui.Settings.SFTPBookmarks.RemotePaths {
					if x != st.CWD {
						kept = append(kept, x)
					}
				}
				st.nui.Settings.SFTPBookmarks.RemotePaths = kept
				st.nui.SaveAndApplySettings()
			case strings.HasPrefix(act, "go:"):
				st.ListDir(strings.TrimPrefix(act, "go:"))
			}
		},
	}).ID("sb-sftp-bm-"+st.nui.Tab.ID).Size(28, 28).NoShrink()
	bmMenu.Widget.Icons.Leading = lucide.Bookmark
	if isBookmarked {
		bmMenu.Widget.Icons.Options.Color = p.Accent
	}
	bmMenu.Widget.PopupBounds.W = 240

	var pathBar fluidui.Element
	if st.editingPath {
		pathProp := fluidui.NewProperty(st.CWD)
		pathBar = fluidui.FlexRow(
			fluidui.NewInput(fluidui.InputProps{
				Value: st.CWD,
				OnCommit: func(v string) {
					st.editingPath = false
					target := strings.TrimSpace(v)
					if target != "" {
						st.ListDir(target)
					} else {
						st.RefreshUI()
					}
				},
			}).ID("sb-sftp-path-edit-"+st.nui.Tab.ID).BindValue(pathProp).Grow(1).Height(fluidui.Px(28)),
			st.nui.Metrics().IconButton("sb-sftp-path-cancel-"+st.nui.Tab.ID, lucide.X, 14, 24, p.TextMuted, func() {
				st.editingPath = false
				st.RefreshUI()
			}),
		).Gap(4).Height(fluidui.Px(36)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()
	} else {
		var crumbEls []fluidui.Element
		crumbEls = append(crumbEls, components.Clickable(
			fluidui.FlexRow(fluidui.Text("/").FontSize(14).Weight(600).Color(p.TextPrimary)).ID("sb-crumb-root-"+st.nui.Tab.ID).Padding(2, 4, 2, 4).Radius(4),
			func() { st.ListDir("/") },
		))
		cleanPath := strings.Trim(st.CWD, "/")
		if cleanPath != "" {
			segs := strings.Split(cleanPath, "/")
			acc := ""
			for si, seg := range segs {
				acc += "/" + seg
				target := acc
				crumbEls = append(crumbEls,
					fluidui.NewIcon(lucide.ChevronRight, fluidui.IconOptions{Color: p.TextDisabled}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
					components.Clickable(
						fluidui.FlexRow(fluidui.Text(seg).FontSize(14).Color(p.TextPrimary)).ID(fmt.Sprintf("sb-crumb-%s-%d", st.nui.Tab.ID, si)).Padding(2, 4, 2, 4).Radius(4),
						func() { st.ListDir(target) },
					),
				)
			}
		}
		// Clicking the trailing empty area switches breadcrumb into editable path Input!
		crumbEls = append(crumbEls, components.Clickable(
			fluidui.FlexRow().ID("sb-crumb-edit-hit-"+st.nui.Tab.ID).Height(fluidui.Px(28)).Grow(1),
			func() {
				st.editingPath = true
				st.RefreshUI()
				_ = st.nui.UI.Focus("sb-sftp-path-edit-" + st.nui.Tab.ID)
			},
		))
		crumbEls = append(crumbEls, bmMenu)
		pathBar = fluidui.FlexRow(crumbEls...).
			Gap(2).Height(fluidui.Px(36)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).
			Background(fluidui.Solid(p.BgTitlebar)).ClipContent(true).NoShrink()
	}

	// 3. Pixel-aligned table (header + rows share exact column widths matching FileList.vue:
	//    name >= 184px (single-line Truncate), size = 72px right-aligned, modTime = 144px).
	//    Total table width >= 420px inside a horizontally+vertically scrollable ScrollArea so
	//    filenames NEVER wrap or crush at 290px sidebar width, and dragging sidebar wider reveals
	//    the full 修改时间 column seamlessly!
	const (
		colSizeW = 72.0
		colModW  = 144.0
	)
	tableW := max(420.0, st.nui.SidebarWidth-12)
	colNameW := tableW - colSizeW - colModW - 36

	colHdr := fluidui.FlexRow(
		components.Clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.name")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-name-"+st.nui.Tab.ID).Gap(4).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).NoShrink(), func() {
			if st.sortBy == "" || st.sortBy == "name" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "name"
				st.sortDesc = false
			}
			st.RefreshUI()
		}),
		fluidui.FlexColumn().Width(fluidui.Px(1)).Height(fluidui.Px(20)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		components.Clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.size")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-size-"+st.nui.Tab.ID).Gap(4).Align(fluidui.AlignCenter).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW)).NoShrink(), func() {
			if st.sortBy == "size" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "size"
				st.sortDesc = true
			}
			st.RefreshUI()
		}),
		fluidui.FlexColumn().Width(fluidui.Px(1)).Height(fluidui.Px(20)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		components.Clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.modified")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-mod-"+st.nui.Tab.ID).Gap(4).Align(fluidui.AlignCenter).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW)).NoShrink(), func() {
			if st.sortBy == "modTime" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "modTime"
				st.sortDesc = true
			}
			st.RefreshUI()
		}),
	).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(34)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var rows []fluidui.Element
	visibleCount := 0
	if st.ErrMsg != "" {
		rows = append(rows, fluidui.Text(st.ErrMsg).FontSize(13).Color(p.Error).Padding(12))
	} else if st.Loading && len(st.Files) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("companion.connecting")).FontSize(13).Color(p.TextMuted).Padding(12))
	} else {
		if st.CWD != "/" && st.CWD != "" {
			rows = append(rows, components.Clickable(fluidui.FlexRow(
				fluidui.FlexRow(
					fluidui.NewIcon(lucide.Folder, fluidui.IconOptions{Color: p.CatGroup}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
					fluidui.Text("..").FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
				).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).ClipContent(true).NoShrink(),
				fluidui.FlexRow(fluidui.Text("-").FontSize(13).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW+7)).NoShrink(),
				fluidui.FlexRow(fluidui.Text("-").FontSize(12).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW+7)).NoShrink(),
			).ID("sb-sftp-parent-"+st.nui.Tab.ID).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(4), func() {
				st.ListDir(path.Dir(st.CWD))
			}))
		}
		q := strings.ToLower(strings.TrimSpace(st.filter))
		sorted := make([]session.FileItem, 0, len(st.Files))
		for _, f := range st.Files {
			if !st.showHidden && strings.HasPrefix(f.Name, ".") {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(f.Name), q) {
				continue
			}
			sorted = append(sorted, f)
		}
		visibleCount = len(sorted)
		sort.SliceStable(sorted, func(i, j int) bool {
			if sorted[i].IsDir != sorted[j].IsDir {
				return sorted[i].IsDir
			}
			switch st.sortBy {
			case "size":
				if st.sortDesc {
					return sorted[i].Size > sorted[j].Size
				}
				return sorted[i].Size < sorted[j].Size
			case "modTime":
				if st.sortDesc {
					return sorted[i].ModTime > sorted[j].ModTime
				}
				return sorted[i].ModTime < sorted[j].ModTime
			default:
				a, b := strings.ToLower(sorted[i].Name), strings.ToLower(sorted[j].Name)
				if st.sortDesc {
					return a > b
				}
				return a < b
			}
		})

		for idx, f := range sorted {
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
			modStr := "-"
			if item.ModTime != "" {
				modStr = strings.Replace(item.ModTime, "T", " ", 1)
				if len(modStr) > 16 {
					modStr = modStr[:16]
				}
			}
			dispName := item.Name
			row := components.Clickable(fluidui.FlexRow(
				fluidui.FlexRow(
					fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
					fluidui.Text(dispName).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
				).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).ClipContent(true).NoShrink(),
				fluidui.FlexRow(fluidui.Text(sizeStr).FontSize(13).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW+7)).NoShrink(),
				fluidui.FlexRow(fluidui.Text(modStr).FontSize(12).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW+7)).NoShrink(),
			).ID(fmt.Sprintf("sb-sftp-row-%s-%d", st.nui.Tab.ID, idx)).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(4).Background(fluidui.Solid(p.BgBase)).ClipContent(true), func() {
				if item.IsDir {
					st.ListDir(path.Join(st.CWD, item.Name))
				} else {
					st.openFileEditor(item)
				}
			})
			row = components.HoverReveal(row, nil, p.BgBase, p.BgHover, false)
			ctxMenu := fluidui.ContextMenuProps{
				Options: []fluidui.SelectOption{
					st.nui.MenuItem("download", "sftp.sendToLocal", lucide.Download),
					st.nui.MenuItem("rename", "common.rename", lucide.Pencil),
					st.nui.MenuItem("copy-path", "sftp.copyPath", lucide.Copy),
					st.nui.MenuItem("copy-path-term", "sftp.copyPathToTerminal", lucide.SquareTerminal),
					st.nui.MenuItem("chmod", "sftp.changePermission", lucide.Shield),
					{Kind: fluidui.MenuSeparator},
					{Value: "delete", Label: st.nui.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
				},
				OnAction: func(act string) {
					full := path.Join(st.CWD, item.Name)
					switch act {
					case "download":
						dst := filepath.Join(st.localCwd, item.Name)
						go func() {
							if _, err := st.nui.App.SftpGet(st.SessionID, full, dst, item.IsDir); err != nil {
								st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.Toast(st.nui.T("sftp.sendToLocal"), dst, fluidui.Default)
							}
						}()
					case "rename":
						newProp := fluidui.NewProperty(item.Name)
						body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
							fluidui.Input().ID("sb-sftp-ren-input").BindValue(newProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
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
										if err := st.nui.App.SftpRename(st.SessionID, full, newPath); err != nil {
											st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
										} else {
											st.nui.Post(func() { st.ListDir(st.CWD) })
										}
									}()
								},
							}),
						).Gap(8).Width(fluidui.Percent(100))
						st.nui.ShowModal("dlg-sb-sftp-ren", st.nui.T("common.rename"), full, 400, body, footer)
					case "copy-path":
						if st.nui.Desktop != nil {
							st.nui.Desktop.Clipboard.SetText(full)
							st.nui.Toast(st.nui.T("sftp.copyPath"), full, fluidui.Default)
						}
					case "copy-path-term":
						st.nui.SendToActiveTerminal(full)
					case "chmod":
						st.showChmodDialog(item)
					case "delete":
						st.nui.ConfirmAction(st.nui.T("common.delete"), full, func() {
							go func() {
								if err := st.nui.App.SftpRemove(st.SessionID, full, item.IsDir); err != nil {
									st.nui.Toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.Post(func() { st.ListDir(st.CWD) })
								}
							}()
						})
					}
				},
			}
			rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("sb-sftp-ctx-%s-%d", st.nui.Tab.ID, idx)).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).NoShrink())
		}
	}

	tableContent := fluidui.FlexColumn(
		colHdr,
		fluidui.FlexRow().Width(fluidui.Px(tableW)).Height(fluidui.Px(1)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		fluidui.FlexColumn(rows...).Gap(1).Padding(4, 0, 12, 0).Width(fluidui.Px(tableW)),
	).Width(fluidui.Px(tableW))

	list := fluidui.NewScrollArea(fluidui.ScrollAreaProps{
		ContentWidth: tableW,
	}, tableContent).ID("sb-sftp-list-" + st.nui.Tab.ID).Grow(1).Fill()

	// 4. Bottom footer bar: item count + Follow Terminal Path toggle + Open Standalone SFTP Tab!
	followOn := st.nui.Settings.Terminal.FollowTerminalPath != nil && *st.nui.Settings.Terminal.FollowTerminalPath
	followCol := p.TextMuted
	if followOn {
		followCol = p.Accent
	}
	footerBar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.itemCount", "count", fmt.Sprintf("%d", visibleCount))).FontSize(12).Color(p.TextMuted).Grow(1),
		st.nui.Metrics().IconButton("sb-sftp-follow-"+st.nui.Tab.ID, lucide.FolderSync, 14, 26, followCol, func() {
			next := !followOn
			st.nui.Settings.Terminal.FollowTerminalPath = &next
			st.nui.SaveAndApplySettings()
		}),
		st.nui.Metrics().IconButton("sb-sftp-ext-"+st.nui.Tab.ID, lucide.ExternalLink, 14, 26, p.TextMuted, func() {
			if st.nui.Tab.Conn != nil {
				cfg := *st.nui.Tab.Conn
				cfg.Type = "sftp"
				st.nui.OpenConnection(cfg)
			}
		}),
	).Gap(6).Height(fluidui.Px(32)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	return fluidui.FlexColumn(
		topBar,
		fluidui.FlexRow().Height(fluidui.Px(1)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		pathBar,
		fluidui.FlexRow().Height(fluidui.Px(1)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		list,
		fluidui.FlexRow().Height(fluidui.Px(1)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		footerBar,
	).ID("sb-sftp-panel-" + st.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func formatByteSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
