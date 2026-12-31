//go:build fluidui && !server && !android

package containers

import (
	"encoding/json"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/container"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

// Tab renders Docker / Podman containers and images natively in FluidUI.
type Tab struct {
	nui *workspace.Page

	viewMode   string // "containers" | "images"
	containers []container.Container
	images     []container.Image
	errMsg     string
}

func New(nui *workspace.Page) *Tab {
	return &Tab{
		nui: nui,

		viewMode: "containers",
	}
}

func (ct *Tab) Refresh() {
	if ct.nui.Tab.Conn == nil {
		return
	}
	owner := ct
	snapshot := *ct
	go func() {
		ct := &snapshot
		connID := ct.nui.Tab.Conn.ID
		if err := ct.nui.App.ContainerConnect(connID, ct.nui.Tab.Conn.User, ct.nui.Tab.Conn.Password, "", ""); err != nil {
			ct.errMsg = err.Error()
		} else {
			ct.errMsg = ""
			if list, err := ct.nui.App.ContainerList(connID); err == nil {
				ct.containers = list
			} else {
				ct.errMsg = err.Error()
			}
			if imgs, err := ct.nui.App.ContainerImages(connID); err == nil {
				ct.images = imgs
			}
		}
		ct.nui.Post(func() {
			if ct.nui.Tab.Closed {
				return
			}
			owner.containers, owner.images, owner.errMsg = ct.containers, ct.images, ct.errMsg
			if ct.nui.ActiveTabID == ct.nui.Tab.ID {
				ct.nui.RenderActiveTab()
			}
		})
	}()
}

func (ct *Tab) Build() fluidui.Element {
	p := ct.nui.Palette
	connID := ""
	if ct.nui.Tab.Conn != nil {
		connID = ct.nui.Tab.Conn.ID
	}

	toolbar := fluidui.FlexRow(
		fluidui.NewButton(ct.nui.T("container.containers"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.Box, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.viewMode = "containers"; ct.nui.RenderActiveTab() },
		}).ID("cont-mode-c-"+ct.nui.Tab.ID).Height(fluidui.Px(28)),
		fluidui.NewButton(ct.nui.T("container.images"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.Layers, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.viewMode = "images"; ct.nui.RenderActiveTab() },
		}).ID("cont-mode-i-"+ct.nui.Tab.ID).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(ct.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.Refresh() },
		}).ID("cont-refresh-"+ct.nui.Tab.ID).Height(fluidui.Px(28)),
	).Gap(6).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	if ct.errMsg != "" {
		rows = append(rows, fluidui.Text(ct.errMsg).Color(p.Error).Padding(16))
	} else if ct.viewMode == "images" {
		for idx, img := range ct.images {
			im := img
			rows = append(rows, fluidui.FlexRow(
				fluidui.NewIcon(lucide.Layers, fluidui.IconOptions{Color: p.CatContainer}).NoShrink(),
				fluidui.Text(fmt.Sprintf("%s:%s", im.Repository, im.Tag)).FontSize(12).Color(p.TextPrimary).Truncate(true).Grow(1),
				fluidui.Text(im.Size).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(90)).NoShrink(),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						ct.nui.ConfirmAction(ct.nui.T("common.delete"), im.Repository+":"+im.Tag, func() {
							go func() {
								if err := ct.nui.App.ContainerRemoveImage(connID, im.ID); err != nil {
									ct.nui.Toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.Post(ct.Refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-img-del-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
			).Gap(8).Padding(6, 12, 6, 12).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).Radius(4))
		}
	} else {
		for idx, c := range ct.containers {
			item := c
			stColor := p.TextMuted
			if item.State == "running" {
				stColor = p.Success
			}
			rows = append(rows, fluidui.FlexRow(
				fluidui.FlexRow().Width(fluidui.Px(8)).Height(fluidui.Px(8)).Radius(4).Background(fluidui.Solid(stColor)).NoShrink(),
				fluidui.Text(item.Name).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Width(fluidui.Px(180)).NoShrink(),
				fluidui.Text(item.Image).FontSize(12).Color(p.TextSecondary).Truncate(true).Grow(1),
				fluidui.Text(item.Status).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(130)).NoShrink(),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Play, Options: fluidui.IconOptions{Color: p.Success}},
					OnClick: func() {
						ct.nui.ConfirmAction(ct.nui.T("container.start"), item.Name, func() {
							go func() {
								if err := ct.nui.App.ContainerAction(connID, item.ID, "start"); err != nil {
									ct.nui.Toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.Post(ct.Refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-start-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Square, Options: fluidui.IconOptions{Color: p.Warning}},
					OnClick: func() {
						ct.nui.ConfirmAction(ct.nui.T("container.stop"), item.Name, func() {
							go func() {
								if err := ct.nui.App.ContainerAction(connID, item.ID, "stop"); err != nil {
									ct.nui.Toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.Post(ct.Refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-stop-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.RotateCw, Options: fluidui.IconOptions{}},
					OnClick: func() {
						ct.nui.ConfirmAction(ct.nui.T("container.restart"), item.Name, func() {
							go func() {
								if err := ct.nui.App.ContainerAction(connID, item.ID, "restart"); err != nil {
									ct.nui.Toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.Post(ct.Refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-restart-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("Inspect", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.FileText, Options: fluidui.IconOptions{Color: p.Accent}},
					OnClick: func() {
						go func() {
							res, err := ct.nui.App.ContainerInspect(connID, item.ID)
							if err != nil {
								ct.nui.Toast(ct.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							b, _ := json.MarshalIndent(res, "", "  ")
							txtProp := fluidui.NewProperty(string(b))
							ct.nui.Post(func() {
								body := fluidui.Textarea().ID("cont-inspect-txt").BindValue(txtProp).Width(fluidui.Percent(100)).Height(fluidui.Px(400))
								ct.nui.ShowModal("dlg-cont-inspect", item.Name, item.Image, 640, body, fluidui.FlexRow())
							})
						}()
					},
				}).ID(fmt.Sprintf("cont-inspect-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						ct.nui.ConfirmAction(ct.nui.T("common.delete"), item.Name, func() {
							go func() {
								if err := ct.nui.App.ContainerAction(connID, item.ID, "rm"); err != nil {
									ct.nui.Toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.Post(ct.Refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-rm-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
			).Gap(8).Padding(6, 12, 6, 12).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).Radius(4))
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(8).Fill(),
	).ID("cont-scroll-" + ct.nui.Tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("cont-tab-" + ct.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
