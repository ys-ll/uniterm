//go:build fluidui && !server && !android

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

type uiSFTPTab struct {
	remoteGen, localGen uint64
	nui                 *NativeUI
	tab                 *uiTab
	sessionID           string
	cwd                 string
	files               []session.FileItem
	localCwd            string
	localFiles          []session.FileItem
	dualPane            bool
	sidebarMode         bool
	showHidden          bool
	editingPath         bool
	history             []string
	histIdx             int
	sortBy              string // "name" | "size" | "modTime"
	sortDesc            bool
	filter              string
	loading             bool
	errMsg              string
}

func newUISFTPTab(nui *NativeUI, tab *uiTab) *uiSFTPTab {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "/"
	}
	return &uiSFTPTab{
		nui:      nui,
		tab:      tab,
		cwd:      "/",
		localCwd: home,
		dualPane: true,
		loading:  true,
	}
}

func (st *uiSFTPTab) refreshUI() {
	if st.sidebarMode {
		st.nui.renderSidebar()
		return
	}
	if st.nui.activeTabID == st.tab.ID {
		st.nui.renderActiveTab()
	}
}

func (st *uiSFTPTab) connect() {
	if st.tab.Conn == nil {
		return
	}
	cfg := *st.tab.Conn
	sessType := cfg.Type
	if st.sidebarMode {
		sessType = "sftp"
		if cfg.FileTransferProto == "scp" {
			sessType = "scp"
		}
		cfg.Type = sessType
	} else if sessType == "" {
		sessType = "sftp"
	}
	info, err := st.nui.app.CreateSession(sessType, cfg)
	if err != nil {
		st.nui.post(func() {
			st.loading = false
			st.errMsg = err.Error()
			if !st.sidebarMode {
				st.tab.Status = session.StatusError
				st.nui.renderHeader()
			}
			st.refreshUI()
		})
		return
	}
	st.nui.post(func() {
		if st.tab.closed {
			go func(id string) { _ = st.nui.app.CloseSession(id) }(info.ID)
			return
		}
		st.sessionID = info.ID
		if st.sidebarMode {
			st.nui.companionBySess[info.ID] = st
			if live, ok := st.nui.app.sessionManager.Get(info.ID); ok {
				switch live.Status() {
				case session.StatusConnected:
					st.listDir("")
				case session.StatusError:
					st.loading = false
					st.errMsg = st.nui.T("sftp.error")
				}
			}
			st.refreshUI()
			return
		}
		if !st.nui.attachSession(st.tab, info) {
			return
		}
		st.nui.renderHeader()
	})
}

func (st *uiSFTPTab) listLocal(dir string) {
	if st.sessionID == "" || st.tab.closed {
		return
	}
	st.localGen++
	gen := st.localGen
	go func() {
		res, err := st.nui.app.SftpListLocal(st.sessionID, dir)
		st.nui.post(func() {
			if st.tab.closed || gen != st.localGen {
				return
			}
			if err != nil {
				st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
				return
			}
			if res.Dir != "" {
				st.localCwd = res.Dir
			}
			st.localFiles = res.Files
			if st.nui.activeTabID == st.tab.ID {
				st.nui.renderActiveTab()
			}
		})
	}()
}
func (st *uiSFTPTab) listDir(dir string) {
	st.listDirHist(dir, true)
}

func (st *uiSFTPTab) listDirHist(dir string, recordHistory bool) {
	if st.sessionID == "" || st.tab.closed {
		return
	}
	st.remoteGen++
	gen := st.remoteGen
	st.loading = true
	st.errMsg = ""
	go func() {
		res, err := st.nui.app.SftpListRemote(st.sessionID, dir)
		st.nui.post(func() {
			if st.tab.closed || gen != st.remoteGen {
				return
			}
			st.loading = false
			if err != nil {
				st.errMsg = err.Error()
			} else {
				if res.Dir != "" {
					st.cwd = res.Dir
					if recordHistory {
						if len(st.history) == 0 || st.history[st.histIdx] != res.Dir {
							if st.histIdx+1 < len(st.history) {
								st.history = st.history[:st.histIdx+1]
							}
							st.history = append(st.history, res.Dir)
							st.histIdx = len(st.history) - 1
						}
					}
				}
				st.files = res.Files
			}
			st.refreshUI()
		})
	}()
}

func (st *uiSFTPTab) openFileEditor(item session.FileItem) {
	fullPath := path.Join(st.cwd, item.Name)
	go func() {
		b64, err := st.nui.app.SftpGetContent(st.sessionID, fullPath)
		if err != nil {
			st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
			st.nui.toast(st.nui.T("sftp.error"), "Use Vue to open binary or non-UTF-8 files", fluidui.Destructive)
			return
		}
		contentProp := fluidui.NewProperty(string(raw))
		st.nui.post(func() {
			body := fluidui.FlexColumn(
				fluidui.Textarea().ID("sftp-editor-area").BindValue(contentProp).Width(fluidui.Percent(100)).Height(fluidui.Px(420)),
			).Width(fluidui.Percent(100))
			footer := fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{
					Variant: fluidui.Ghost,
					OnClick: st.nui.closeModal,
				}).ID("sftp-ed-cancel"),
				fluidui.FlexRow().Grow(1),
				fluidui.NewButton(st.nui.T("common.save"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					Icons:   fluidui.IconSlots{Leading: lucide.Save, Options: fluidui.IconOptions{}},
					OnClick: func() {
						encoded := base64.StdEncoding.EncodeToString([]byte(contentProp.Get()))
						st.nui.closeModal()
						go func() {
							if err := st.nui.app.SftpPutContent(st.sessionID, fullPath, encoded, "utf-8"); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("common.save"), fullPath, fluidui.Default)
							}
						}()
					},
				}).ID("sftp-ed-save"),
			).Gap(8).Width(fluidui.Percent(100))
			st.nui.showModal("dlg-sftp-editor", item.Name, fullPath, 720, body, footer)
		})
	}()
}

func (st *uiSFTPTab) showChmodDialog(item session.FileItem) {
	modeProp := fluidui.NewProperty("0644")
	if item.IsDir {
		modeProp.Set("0755")
	}
	fullPath := path.Join(st.cwd, item.Name)
	body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.permission")},
		fluidui.Input().ID("sftp-chmod-input").BindValue(modeProp).Placeholder("0644").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
	).Width(fluidui.Percent(100))
	footer := fluidui.FlexRow(
		fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
			Variant: fluidui.Default,
			OnClick: func() {
				m := strings.TrimSpace(modeProp.Get())
				st.nui.closeModal()
				go func() {
					if err := st.nui.app.SftpChmod(st.sessionID, fullPath, m); err != nil {
						st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
					} else {
						st.nui.post(func() { st.listDir(st.cwd) })
					}
				}()
			},
		}),
	).Gap(8).Width(fluidui.Percent(100))
	st.nui.showModal("dlg-sftp-chmod", st.nui.T("sftp.dialog.chmodTitle")+" · "+item.Name, fullPath, 360, body, footer)
}

func (st *uiSFTPTab) buildLocalPane() fluidui.Element {
	p := st.nui.palette
	localProp := fluidui.NewProperty(st.localCwd)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.local")).FontSize(11).Weight(600).Color(p.Accent).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listLocal(filepath.Dir(st.localCwd)) },
		}).ID("sftp-loc-up-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.localCwd,
			OnCommit: func(v string) { st.listLocal(strings.TrimSpace(v)) },
		}).ID("sftp-loc-path-"+st.tab.ID).BindValue(localProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listLocal(st.localCwd) },
		}).ID("sftp-loc-ref-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	for idx, f := range st.localFiles {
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
		rows = append(rows, clickable(fluidui.FlexRow(
			fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
			fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
			fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(72)).NoShrink(),
			fluidui.NewButton(st.nui.T("sftp.sendToRemote"), fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.Upload, Options: fluidui.IconOptions{Color: p.Accent}},
				OnClick: func() {
					src := filepath.Join(st.localCwd, item.Name)
					dst := path.Join(st.cwd, item.Name)
					go func() {
						if _, err := st.nui.app.SftpPut(st.sessionID, src, dst, item.IsDir); err != nil {
							st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
						} else {
							st.nui.toast(st.nui.T("sftp.sendToRemote"), item.Name, fluidui.Default)
							st.nui.post(func() { st.listDir(st.cwd) })
						}
					}()
				},
			}).ID(fmt.Sprintf("sftp-up-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
		).ID(fmt.Sprintf("sftp-loc-row-%s-%d", st.tab.ID, idx)).
			Gap(6).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Width(fluidui.Percent(100)).Radius(4), func() {
			if item.IsDir {
				st.listLocal(filepath.Join(st.localCwd, item.Name))
			}
		}))
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-loc-list-" + st.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("sftp-loc-pane-" + st.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *uiSFTPTab) buildRemotePane() fluidui.Element {
	p := st.nui.palette
	pathProp := fluidui.NewProperty(st.cwd)

	toolbar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.remote")).FontSize(11).Weight(600).Color(p.CatFileTransfer).NoShrink(),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.ArrowUp, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listDir(path.Dir(st.cwd)) },
		}).ID("sftp-up-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewInput(fluidui.InputProps{
			Value:    st.cwd,
			OnCommit: func(v string) { st.listDir(strings.TrimSpace(v)) },
		}).ID("sftp-path-"+st.tab.ID).BindValue(pathProp).Grow(1).Height(fluidui.Px(26)),
		fluidui.NewInput(fluidui.InputProps{
			Value:       st.filter,
			Placeholder: st.nui.T("sftp.filterByName"),
			OnChange: func(v string) {
				st.filter = v
				st.nui.renderActiveTab()
			},
		}).ID("sftp-filter-"+st.tab.ID).Width(fluidui.Px(120)).Height(fluidui.Px(26)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick:  func() { st.listDir(st.cwd) },
		}).ID("sftp-refresh-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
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
					fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
					fluidui.FlexRow().Grow(1),
					fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
						Variant: fluidui.Default,
						OnClick: func() {
							nm := strings.TrimSpace(nameProp.Get())
							if nm == "" {
								return
							}
							st.nui.closeModal()
							target := path.Join(st.cwd, nm)
							go func() {
								if err := st.nui.app.SftpMakeDir(st.sessionID, target); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						},
					}),
				).Gap(8).Width(fluidui.Percent(100))
				st.nui.showModal("dlg-sftp-mkdir", st.nui.T("sftp.newDirectory"), "", 380, body, footer)
			},
		}).ID("sftp-mkdir-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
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
				st.nui.renderActiveTab()
			},
		}).ID("sftp-hidden-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
		fluidui.NewButton("", fluidui.ButtonProps{
			Variant:  fluidui.Ghost,
			IconOnly: true,
			Icons:    fluidui.IconSlots{Leading: lucide.Columns2, Options: fluidui.IconOptions{}},
			OnClick: func() {
				st.dualPane = !st.dualPane
				st.nui.renderActiveTab()
			},
		}).ID("sftp-dual-"+st.tab.ID).Width(fluidui.Px(24)).Height(fluidui.Px(24)),
	).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	header := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.name")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Grow(1),
		fluidui.Text(st.nui.T("sftp.size")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(75)).NoShrink(),
		fluidui.Text(st.nui.T("sftp.permission")).FontSize(11).Weight(600).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(85)).NoShrink(),
		fluidui.Text("").Width(fluidui.Px(78)).NoShrink(),
	).Gap(6).Padding(5, 10, 5, 10).Width(fluidui.Percent(100)).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var rows []fluidui.Element
	if st.errMsg != "" {
		rows = append(rows, fluidui.Text(st.errMsg).Color(p.Error).Padding(16))
	} else if st.loading && len(st.files) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("companion.connecting")).Color(p.TextMuted).Padding(16))
	} else {
		q := strings.ToLower(strings.TrimSpace(st.filter))
		for idx, f := range st.files {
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
			row := clickable(fluidui.FlexRow(
				fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
				fluidui.Text(item.Name).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
				fluidui.Text(sizeStr).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(75)).NoShrink(),
				fluidui.Text(item.Mode).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(85)).NoShrink(),
				fluidui.NewButton(st.nui.T("sftp.sendToLocal"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Download, Options: fluidui.IconOptions{Color: p.Accent}},
					OnClick: func() {
						src := path.Join(st.cwd, item.Name)
						dst := filepath.Join(st.localCwd, item.Name)
						go func() {
							if _, err := st.nui.app.SftpGet(st.sessionID, src, dst, item.IsDir); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("sftp.sendToLocal"), item.Name, fluidui.Default)
								st.nui.post(func() { st.listLocal(st.localCwd) })
							}
						}()
					},
				}).ID(fmt.Sprintf("sftp-dl-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton(st.nui.T("common.rename"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Pencil, Options: fluidui.IconOptions{}},
					OnClick: func() {
						oldPath := path.Join(st.cwd, item.Name)
						newProp := fluidui.NewProperty(item.Name)
						body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
							fluidui.Input().ID("sftp-rename-input").BindValue(newProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
						).Width(fluidui.Percent(100))
						footer := fluidui.FlexRow(
							fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
							fluidui.FlexRow().Grow(1),
							fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
								Variant: fluidui.Default,
								OnClick: func() {
									nm := strings.TrimSpace(newProp.Get())
									if nm == "" || nm == item.Name {
										st.nui.closeModal()
										return
									}
									st.nui.closeModal()
									newPath := path.Join(st.cwd, nm)
									go func() {
										if err := st.nui.app.SftpRename(st.sessionID, oldPath, newPath); err != nil {
											st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
										} else {
											st.nui.post(func() { st.listDir(st.cwd) })
										}
									}()
								},
							}),
						).Gap(8).Width(fluidui.Percent(100))
						st.nui.showModal("dlg-sftp-rename", st.nui.T("common.rename"), oldPath, 400, body, footer)
					},
				}).ID(fmt.Sprintf("sftp-ren-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton(st.nui.T("common.copy"), fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Copy, Options: fluidui.IconOptions{}},
					OnClick: func() {
						full := path.Join(st.cwd, item.Name)
						if st.nui.w3app != nil {
							st.nui.w3app.Clipboard.SetText(full)
							st.nui.toast(st.nui.T("common.copy"), full, fluidui.Default)
						}
					},
				}).ID(fmt.Sprintf("sftp-cp-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("Chmod", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Shield, Options: fluidui.IconOptions{}},
					OnClick:  func() { st.showChmodDialog(item) },
				}).ID(fmt.Sprintf("sftp-chmod-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						full := path.Join(st.cwd, item.Name)
						st.nui.confirmAction(st.nui.T("common.delete"), full, func() {
							go func() {
								if err := st.nui.app.SftpRemove(st.sessionID, full, item.IsDir); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						})
					},
				}).ID(fmt.Sprintf("sftp-del-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(24)).Height(fluidui.Px(22)),
			).ID(fmt.Sprintf("sftp-row-%s-%d", st.tab.ID, idx)).
				Gap(6).
				Padding(4, 10, 4, 10).
				Align(fluidui.AlignCenter).
				Radius(4), func() {
				if item.IsDir {
					st.listDir(path.Join(st.cwd, item.Name))
				} else {
					st.openFileEditor(item)
				}
			})
			rows = append(rows, row)
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(1).Padding(4).Fill(),
	).ID("sftp-list-" + st.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, header, scroll).ID("sftp-rem-pane-" + st.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

func (st *uiSFTPTab) build() fluidui.Element {
	if !st.dualPane {
		return st.buildRemotePane()
	}
	return fluidui.NewResizable(fluidui.ResizableProps{
		Options: fluidui.ResizableOptions{WithHandle: true},
	}, st.buildLocalPane(), st.buildRemotePane()).ID("sftp-dual-split-" + st.tab.ID).Grow(1).Fill()
}

// buildSidebarCompact renders the 1:1 FileSidebar.vue + FileList.vue compact remote SFTP browser
// inside the left sidebar when an SSH terminal tab is active.
func (st *uiSFTPTab) buildSidebarCompact() fluidui.Element {
	p := st.nui.palette

	canBack := st.histIdx > 0
	canForward := st.histIdx >= 0 && st.histIdx+1 < len(st.history)

	backOpt := st.nui.menuItem("back", "sftp.back", lucide.ChevronLeft)
	backOpt.Disabled = !canBack
	fwdOpt := st.nui.menuItem("forward", "sftp.forward", lucide.ChevronRight)
	fwdOpt.Disabled = !canForward
	upOpt := st.nui.menuItem("up", "sftp.goUp", lucide.CornerLeftUp)
	newMenuOpt := st.nui.menuItem("new-menu", "sftp.newMenu", lucide.FolderPlus,
		st.nui.menuItem("new-file", "sftp.newFile", lucide.FilePlus),
		st.nui.menuItem("mkdir", "sftp.newDirectory", lucide.FolderPlus),
	)
	hiddenKey := "sftp.showHidden"
	if st.showHidden {
		hiddenKey = "sftp.hideHidden"
	}
	hiddenOpt := st.nui.menuItem("hidden", hiddenKey, lucide.Eye)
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
				st.listDir(path.Dir(st.cwd))
			case "new-file":
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sb-sftp-newfile-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
				).Width(fluidui.Percent(100))
				footer := fluidui.FlexRow(
					fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
					fluidui.FlexRow().Grow(1),
					fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
						Variant: fluidui.Default,
						OnClick: func() {
							nm := strings.TrimSpace(nameProp.Get())
							if nm == "" {
								return
							}
							st.nui.closeModal()
							target := path.Join(st.cwd, nm)
							go func() {
								if err := st.nui.app.SftpPutContent(st.sessionID, target, "", ""); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						},
					}),
				).Gap(8).Width(fluidui.Percent(100))
				st.nui.showModal("dlg-sb-sftp-newfile", st.nui.T("sftp.newFile"), "", 380, body, footer)
			case "mkdir":
				nameProp := fluidui.NewProperty("")
				body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
					fluidui.Input().ID("sb-sftp-mkdir-name").BindValue(nameProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
				).Width(fluidui.Percent(100))
				footer := fluidui.FlexRow(
					fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
					fluidui.FlexRow().Grow(1),
					fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
						Variant: fluidui.Default,
						OnClick: func() {
							nm := strings.TrimSpace(nameProp.Get())
							if nm == "" {
								return
							}
							st.nui.closeModal()
							target := path.Join(st.cwd, nm)
							go func() {
								if err := st.nui.app.SftpMakeDir(st.sessionID, target); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						},
					}),
				).Gap(8).Width(fluidui.Percent(100))
				st.nui.showModal("dlg-sb-sftp-mkdir", st.nui.T("sftp.newDirectory"), "", 380, body, footer)
			case "hidden":
				st.showHidden = !st.showHidden
				st.refreshUI()
			}
		},
	}).ID("sb-sftp-more-"+st.tab.ID).Size(28, 30).NoShrink()
	moreMenu.Widget.Icons.Leading = lucide.Ellipsis
	moreMenu.Widget.PopupBounds.W = 190

	// 1. Filter bar: [按名称过滤] [刷新] [上传] [⋯] — exact 1:1 match with FileList.vue!
	topBar := fluidui.FlexRow(
		fluidui.NewInput(fluidui.InputProps{
			Value:       st.filter,
			Placeholder: st.nui.T("sftp.filterByName"),
			OnChange: func(v string) {
				st.filter = v
				st.refreshUI()
			},
		}).ID("sb-sftp-filter-"+st.tab.ID).Grow(1).Height(fluidui.Px(34)),
		iconBtn("sb-sftp-refresh-"+st.tab.ID, lucide.RefreshCw, 16, 28, p.TextMuted, func() { st.listDir(st.cwd) }),
		iconBtn("sb-sftp-upload-"+st.tab.ID, lucide.Upload, 16, 28, p.TextMuted, func() {
			localProp := fluidui.NewProperty(st.localCwd)
			body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.local")},
				fluidui.Input().ID("sb-sftp-up-path").BindValue(localProp).Placeholder("/path/to/local/file").Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
			).Width(fluidui.Percent(100))
			footer := fluidui.FlexRow(
				fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
				fluidui.FlexRow().Grow(1),
				fluidui.NewButton(st.nui.T("sftp.upload"), fluidui.ButtonProps{
					Variant: fluidui.Default,
					OnClick: func() {
						src := strings.TrimSpace(localProp.Get())
						if src == "" {
							return
						}
						st.nui.closeModal()
						dst := path.Join(st.cwd, filepath.Base(src))
						go func() {
							fi, err := os.Stat(src)
							if err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							if _, err := st.nui.app.SftpPut(st.sessionID, src, dst, fi.IsDir()); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("sftp.upload"), filepath.Base(src), fluidui.Default)
								st.nui.post(func() { st.listDir(st.cwd) })
							}
						}()
					},
				}),
			).Gap(8).Width(fluidui.Percent(100))
			st.nui.showModal("dlg-sb-sftp-upload", st.nui.T("sftp.upload"), st.cwd, 420, body, footer)
		}),
		moreMenu,
	).Gap(4).Padding(8, 8, 8, 8).Align(fluidui.AlignCenter).NoShrink()

	// 2. PathBreadcrumb bar: clickable segments + click empty area to edit path + Bookmark dropdown!
	isBookmarked := false
	for _, bp := range st.nui.settings.SFTPBookmarks.RemotePaths {
		if bp == st.cwd {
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
	if len(st.nui.settings.SFTPBookmarks.RemotePaths) == 0 {
		bmOpts = append(bmOpts, fluidui.SelectOption{Value: "empty", Label: st.nui.T("sftp.bookmark.empty"), Disabled: true, Icons: fluidui.IconSlots{Leading: lucide.Bookmark}})
	} else {
		for _, bp := range st.nui.settings.SFTPBookmarks.RemotePaths {
			bmOpts = append(bmOpts, fluidui.SelectOption{Value: "go:" + bp, Label: bp, Checked: bp == st.cwd, Icons: fluidui.IconSlots{Leading: lucide.Bookmark}})
		}
	}
	bmMenu := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{
		Variant: fluidui.Ghost,
		Options: bmOpts,
		OnAction: func(act string) {
			switch {
			case act == "save":
				st.nui.settings.SFTPBookmarks.RemotePaths = append(st.nui.settings.SFTPBookmarks.RemotePaths, st.cwd)
				st.nui.saveAndApplySettings()
			case act == "remove-cur":
				var kept []string
				for _, x := range st.nui.settings.SFTPBookmarks.RemotePaths {
					if x != st.cwd {
						kept = append(kept, x)
					}
				}
				st.nui.settings.SFTPBookmarks.RemotePaths = kept
				st.nui.saveAndApplySettings()
			case strings.HasPrefix(act, "go:"):
				st.listDir(strings.TrimPrefix(act, "go:"))
			}
		},
	}).ID("sb-sftp-bm-"+st.tab.ID).Size(28, 28).NoShrink()
	bmMenu.Widget.Icons.Leading = lucide.Bookmark
	if isBookmarked {
		bmMenu.Widget.Icons.Options.Color = p.Accent
	}
	bmMenu.Widget.PopupBounds.W = 240

	var pathBar fluidui.Element
	if st.editingPath {
		pathProp := fluidui.NewProperty(st.cwd)
		pathBar = fluidui.FlexRow(
			fluidui.NewInput(fluidui.InputProps{
				Value: st.cwd,
				OnCommit: func(v string) {
					st.editingPath = false
					target := strings.TrimSpace(v)
					if target != "" {
						st.listDir(target)
					} else {
						st.refreshUI()
					}
				},
			}).ID("sb-sftp-path-edit-"+st.tab.ID).BindValue(pathProp).Grow(1).Height(fluidui.Px(28)),
			iconBtn("sb-sftp-path-cancel-"+st.tab.ID, lucide.X, 14, 24, p.TextMuted, func() {
				st.editingPath = false
				st.refreshUI()
			}),
		).Gap(4).Height(fluidui.Px(36)).Padding(0, 8, 0, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()
	} else {
		var crumbEls []fluidui.Element
		crumbEls = append(crumbEls, clickable(
			fluidui.FlexRow(fluidui.Text("/").FontSize(14).Weight(600).Color(p.TextPrimary)).ID("sb-crumb-root-"+st.tab.ID).Padding(2, 4, 2, 4).Radius(4),
			func() { st.listDir("/") },
		))
		cleanPath := strings.Trim(st.cwd, "/")
		if cleanPath != "" {
			segs := strings.Split(cleanPath, "/")
			acc := ""
			for si, seg := range segs {
				acc += "/" + seg
				target := acc
				crumbEls = append(crumbEls,
					fluidui.NewIcon(lucide.ChevronRight, fluidui.IconOptions{Color: p.TextDisabled}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
					clickable(
						fluidui.FlexRow(fluidui.Text(seg).FontSize(14).Color(p.TextPrimary)).ID(fmt.Sprintf("sb-crumb-%s-%d", st.tab.ID, si)).Padding(2, 4, 2, 4).Radius(4),
						func() { st.listDir(target) },
					),
				)
			}
		}
		// Clicking the trailing empty area switches breadcrumb into editable path Input!
		crumbEls = append(crumbEls, clickable(
			fluidui.FlexRow().ID("sb-crumb-edit-hit-"+st.tab.ID).Height(fluidui.Px(28)).Grow(1),
			func() {
				st.editingPath = true
				st.refreshUI()
				_ = st.nui.ui.Focus("sb-sftp-path-edit-" + st.tab.ID)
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
	tableW := max(420.0, st.nui.sidebarWidth-12)
	colNameW := tableW - colSizeW - colModW - 36

	colHdr := fluidui.FlexRow(
		clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.name")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-name-"+st.tab.ID).Gap(4).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).NoShrink(), func() {
			if st.sortBy == "" || st.sortBy == "name" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "name"
				st.sortDesc = false
			}
			st.refreshUI()
		}),
		fluidui.FlexColumn().Width(fluidui.Px(1)).Height(fluidui.Px(20)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.size")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-size-"+st.tab.ID).Gap(4).Align(fluidui.AlignCenter).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW)).NoShrink(), func() {
			if st.sortBy == "size" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "size"
				st.sortDesc = true
			}
			st.refreshUI()
		}),
		fluidui.FlexColumn().Width(fluidui.Px(1)).Height(fluidui.Px(20)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		clickable(fluidui.FlexRow(
			fluidui.Text(st.nui.T("sftp.modified")).FontSize(13).Weight(600).Color(p.TextPrimary).Truncate(true),
			fluidui.NewIcon(lucide.ChevronsUpDown, fluidui.IconOptions{Color: p.TextMuted}).Width(fluidui.Px(13)).Height(fluidui.Px(13)).NoShrink(),
		).ID("sb-sftp-sort-mod-"+st.tab.ID).Gap(4).Align(fluidui.AlignCenter).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW)).NoShrink(), func() {
			if st.sortBy == "modTime" {
				st.sortDesc = !st.sortDesc
			} else {
				st.sortBy = "modTime"
				st.sortDesc = true
			}
			st.refreshUI()
		}),
	).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(34)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgTitlebar)).NoShrink()

	var rows []fluidui.Element
	visibleCount := 0
	if st.errMsg != "" {
		rows = append(rows, fluidui.Text(st.errMsg).FontSize(13).Color(p.Error).Padding(12))
	} else if st.loading && len(st.files) == 0 {
		rows = append(rows, fluidui.Text(st.nui.T("companion.connecting")).FontSize(13).Color(p.TextMuted).Padding(12))
	} else {
		if st.cwd != "/" && st.cwd != "" {
			rows = append(rows, clickable(fluidui.FlexRow(
				fluidui.FlexRow(
					fluidui.NewIcon(lucide.Folder, fluidui.IconOptions{Color: p.CatGroup}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
					fluidui.Text("..").FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
				).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).ClipContent(true).NoShrink(),
				fluidui.FlexRow(fluidui.Text("-").FontSize(13).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW+7)).NoShrink(),
				fluidui.FlexRow(fluidui.Text("-").FontSize(12).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW+7)).NoShrink(),
			).ID("sb-sftp-parent-"+st.tab.ID).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(4), func() {
				st.listDir(path.Dir(st.cwd))
			}))
		}
		q := strings.ToLower(strings.TrimSpace(st.filter))
		sorted := make([]session.FileItem, 0, len(st.files))
		for _, f := range st.files {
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
			row := clickable(fluidui.FlexRow(
				fluidui.FlexRow(
					fluidui.NewIcon(ic, fluidui.IconOptions{Color: icColor}).Width(fluidui.Px(16)).Height(fluidui.Px(16)).NoShrink(),
					fluidui.Text(dispName).FontSize(14).Color(p.TextPrimary).Truncate(true).Grow(1),
				).Gap(8).Align(fluidui.AlignCenter).Width(fluidui.Px(colNameW)).ClipContent(true).NoShrink(),
				fluidui.FlexRow(fluidui.Text(sizeStr).FontSize(13).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colSizeW+7)).NoShrink(),
				fluidui.FlexRow(fluidui.Text(modStr).FontSize(12).Color(p.TextMuted).Truncate(true)).Justify(fluidui.JustifyEnd).Width(fluidui.Px(colModW+7)).NoShrink(),
			).ID(fmt.Sprintf("sb-sftp-row-%s-%d", st.tab.ID, idx)).Gap(6).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).Padding(0, 8, 0, 10).Align(fluidui.AlignCenter).Radius(4).Background(fluidui.Solid(p.BgBase)).ClipContent(true), func() {
				if item.IsDir {
					st.listDir(path.Join(st.cwd, item.Name))
				} else {
					st.openFileEditor(item)
				}
			})
			row = attachHoverReveal(row, nil, p.BgBase, p.BgHover, false)
			ctxMenu := fluidui.ContextMenuProps{
				Options: []fluidui.SelectOption{
					st.nui.menuItem("download", "sftp.sendToLocal", lucide.Download),
					st.nui.menuItem("rename", "common.rename", lucide.Pencil),
					st.nui.menuItem("copy-path", "sftp.copyPath", lucide.Copy),
					st.nui.menuItem("copy-path-term", "sftp.copyPathToTerminal", lucide.SquareTerminal),
					st.nui.menuItem("chmod", "sftp.changePermission", lucide.Shield),
					{Kind: fluidui.MenuSeparator},
					{Value: "delete", Label: st.nui.T("common.delete"), Icons: fluidui.IconSlots{Leading: lucide.Trash}, Variant: fluidui.Destructive},
				},
				OnAction: func(act string) {
					full := path.Join(st.cwd, item.Name)
					switch act {
					case "download":
						dst := filepath.Join(st.localCwd, item.Name)
						go func() {
							if _, err := st.nui.app.SftpGet(st.sessionID, full, dst, item.IsDir); err != nil {
								st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
							} else {
								st.nui.toast(st.nui.T("sftp.sendToLocal"), dst, fluidui.Default)
							}
						}()
					case "rename":
						newProp := fluidui.NewProperty(item.Name)
						body := fluidui.NewField(fluidui.FieldProps{Label: st.nui.T("sftp.name")},
							fluidui.Input().ID("sb-sftp-ren-input").BindValue(newProp).Width(fluidui.Percent(100)).Height(fluidui.Px(34)),
						).Width(fluidui.Percent(100))
						footer := fluidui.FlexRow(
							fluidui.NewButton(st.nui.T("common.cancel"), fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: st.nui.closeModal}),
							fluidui.FlexRow().Grow(1),
							fluidui.NewButton(st.nui.T("common.confirm"), fluidui.ButtonProps{
								Variant: fluidui.Default,
								OnClick: func() {
									nm := strings.TrimSpace(newProp.Get())
									if nm == "" || nm == item.Name {
										st.nui.closeModal()
										return
									}
									st.nui.closeModal()
									newPath := path.Join(st.cwd, nm)
									go func() {
										if err := st.nui.app.SftpRename(st.sessionID, full, newPath); err != nil {
											st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
										} else {
											st.nui.post(func() { st.listDir(st.cwd) })
										}
									}()
								},
							}),
						).Gap(8).Width(fluidui.Percent(100))
						st.nui.showModal("dlg-sb-sftp-ren", st.nui.T("common.rename"), full, 400, body, footer)
					case "copy-path":
						if st.nui.w3app != nil {
							st.nui.w3app.Clipboard.SetText(full)
							st.nui.toast(st.nui.T("sftp.copyPath"), full, fluidui.Default)
						}
					case "copy-path-term":
						st.nui.sendToActiveTerminal(full)
					case "chmod":
						st.showChmodDialog(item)
					case "delete":
						st.nui.confirmAction(st.nui.T("common.delete"), full, func() {
							go func() {
								if err := st.nui.app.SftpRemove(st.sessionID, full, item.IsDir); err != nil {
									st.nui.toast(st.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								} else {
									st.nui.post(func() { st.listDir(st.cwd) })
								}
							}()
						})
					}
				},
			}
			rows = append(rows, fluidui.NewContextMenu(ctxMenu, row).ID(fmt.Sprintf("sb-sftp-ctx-%s-%d", st.tab.ID, idx)).Width(fluidui.Px(tableW)).Height(fluidui.Px(32)).NoShrink())
		}
	}

	tableContent := fluidui.FlexColumn(
		colHdr,
		fluidui.FlexRow().Width(fluidui.Px(tableW)).Height(fluidui.Px(1)).Background(fluidui.Solid(p.BorderHairline)).NoShrink(),
		fluidui.FlexColumn(rows...).Gap(1).Padding(4, 0, 12, 0).Width(fluidui.Px(tableW)),
	).Width(fluidui.Px(tableW))

	list := fluidui.NewScrollArea(fluidui.ScrollAreaProps{
		ContentWidth: tableW,
	}, tableContent).ID("sb-sftp-list-" + st.tab.ID).Grow(1).Fill()

	// 4. Bottom footer bar: item count + Follow Terminal Path toggle + Open Standalone SFTP Tab!
	followOn := st.nui.settings.Terminal.FollowTerminalPath != nil && *st.nui.settings.Terminal.FollowTerminalPath
	followCol := p.TextMuted
	if followOn {
		followCol = p.Accent
	}
	footerBar := fluidui.FlexRow(
		fluidui.Text(st.nui.T("sftp.itemCount", "count", fmt.Sprintf("%d", visibleCount))).FontSize(12).Color(p.TextMuted).Grow(1),
		iconBtn("sb-sftp-follow-"+st.tab.ID, lucide.FolderSync, 15, 26, followCol, func() {
			next := !followOn
			st.nui.settings.Terminal.FollowTerminalPath = &next
			st.nui.saveAndApplySettings()
		}),
		iconBtn("sb-sftp-ext-"+st.tab.ID, lucide.ExternalLink, 15, 26, p.TextMuted, func() {
			if st.tab.Conn != nil {
				cfg := *st.tab.Conn
				cfg.Type = "sftp"
				st.nui.openConnection(cfg)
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
	).ID("sb-sftp-panel-" + st.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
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
