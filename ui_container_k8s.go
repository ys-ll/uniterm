//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/container"
	"github.com/ys-ll/uniterm/backend/session"
)

// uiContainerTab renders Docker / Podman containers and images natively in FluidUI.
type uiContainerTab struct {
	nui        *NativeUI
	tab        *uiTab
	viewMode   string // "containers" | "images"
	containers []container.Container
	images     []container.Image
	errMsg     string
}

func newUIContainerTab(nui *NativeUI, tab *uiTab) *uiContainerTab {
	return &uiContainerTab{
		nui:      nui,
		tab:      tab,
		viewMode: "containers",
	}
}

func (ct *uiContainerTab) refresh() {
	if ct.tab.Conn == nil {
		return
	}
	owner := ct
	snapshot := *ct
	go func() {
		ct := &snapshot
		connID := ct.tab.Conn.ID
		if err := ct.nui.app.ContainerConnect(connID, ct.tab.Conn.User, ct.tab.Conn.Password, "", ""); err != nil {
			ct.errMsg = err.Error()
		} else {
			ct.errMsg = ""
			if list, err := ct.nui.app.ContainerList(connID); err == nil {
				ct.containers = list
			} else {
				ct.errMsg = err.Error()
			}
			if imgs, err := ct.nui.app.ContainerImages(connID); err == nil {
				ct.images = imgs
			}
		}
		ct.nui.post(func() {
			if ct.tab.closed {
				return
			}
			owner.containers, owner.images, owner.errMsg = ct.containers, ct.images, ct.errMsg
			if ct.nui.activeTabID == ct.tab.ID {
				ct.nui.renderActiveTab()
			}
		})
	}()
}

func (ct *uiContainerTab) build() fluidui.Element {
	p := ct.nui.palette
	connID := ""
	if ct.tab.Conn != nil {
		connID = ct.tab.Conn.ID
	}

	toolbar := fluidui.FlexRow(
		fluidui.NewButton(ct.nui.T("container.containers"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.Box, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.viewMode = "containers"; ct.nui.renderActiveTab() },
		}).ID("cont-mode-c-"+ct.tab.ID).Height(fluidui.Px(28)),
		fluidui.NewButton(ct.nui.T("container.images"), fluidui.ButtonProps{
			Variant: fluidui.Secondary,
			Icons:   fluidui.IconSlots{Leading: lucide.Layers, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.viewMode = "images"; ct.nui.renderActiveTab() },
		}).ID("cont-mode-i-"+ct.tab.ID).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(ct.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { ct.refresh() },
		}).ID("cont-refresh-"+ct.tab.ID).Height(fluidui.Px(28)),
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
						ct.nui.confirmAction(ct.nui.T("common.delete"), im.Repository+":"+im.Tag, func() {
							go func() {
								if err := ct.nui.app.ContainerRemoveImage(connID, im.ID); err != nil {
									ct.nui.toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.post(ct.refresh)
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
						ct.nui.confirmAction(ct.nui.T("container.start"), item.Name, func() {
							go func() {
								if err := ct.nui.app.ContainerAction(connID, item.ID, "start"); err != nil {
									ct.nui.toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.post(ct.refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-start-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Square, Options: fluidui.IconOptions{Color: p.Warning}},
					OnClick: func() {
						ct.nui.confirmAction(ct.nui.T("container.stop"), item.Name, func() {
							go func() {
								if err := ct.nui.app.ContainerAction(connID, item.ID, "stop"); err != nil {
									ct.nui.toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.post(ct.refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-stop-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.RotateCw, Options: fluidui.IconOptions{}},
					OnClick: func() {
						ct.nui.confirmAction(ct.nui.T("container.restart"), item.Name, func() {
							go func() {
								if err := ct.nui.app.ContainerAction(connID, item.ID, "restart"); err != nil {
									ct.nui.toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.post(ct.refresh)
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
							res, err := ct.nui.app.ContainerInspect(connID, item.ID)
							if err != nil {
								ct.nui.toast(ct.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
								return
							}
							b, _ := json.MarshalIndent(res, "", "  ")
							txtProp := fluidui.NewProperty(string(b))
							ct.nui.post(func() {
								body := fluidui.Textarea().ID("cont-inspect-txt").BindValue(txtProp).Width(fluidui.Percent(100)).Height(fluidui.Px(400))
								ct.nui.showModal("dlg-cont-inspect", item.Name, item.Image, 640, body, fluidui.FlexRow())
							})
						}()
					},
				}).ID(fmt.Sprintf("cont-inspect-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
				fluidui.NewButton("", fluidui.ButtonProps{
					Variant:  fluidui.Ghost,
					IconOnly: true,
					Icons:    fluidui.IconSlots{Leading: lucide.Trash, Options: fluidui.IconOptions{Color: p.Error}},
					OnClick: func() {
						ct.nui.confirmAction(ct.nui.T("common.delete"), item.Name, func() {
							go func() {
								if err := ct.nui.app.ContainerAction(connID, item.ID, "rm"); err != nil {
									ct.nui.toast("Container", err.Error(), fluidui.Destructive)
									return
								}
								ct.nui.post(ct.refresh)
							}()
						})
					},
				}).ID(fmt.Sprintf("cont-rm-%d", idx)).Width(fluidui.Px(26)).Height(fluidui.Px(24)),
			).Gap(8).Padding(6, 12, 6, 12).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).Radius(4))
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(8).Fill(),
	).ID("cont-scroll-" + ct.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("cont-tab-" + ct.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}

// uiK8sTab renders Kubernetes cluster resources natively in FluidUI.
type uiK8sTab struct {
	nui       *NativeUI
	tab       *uiTab
	connID    string
	namespace string
	resource  string // "pods", "deployments", "services", "nodes"
	items     []map[string]any
	errMsg    string
}

func newUIK8sTab(nui *NativeUI, tab *uiTab) *uiK8sTab {
	return &uiK8sTab{
		nui:       nui,
		tab:       tab,
		namespace: tab.Conn.K8sNamespace,
		resource:  "pods",
	}
}

func (kt *uiK8sTab) connect() {
	cfg := *kt.tab.Conn
	source, isPath := cfg.K8sConfigInline, false
	if source == "" {
		source, isPath = cfg.K8sConfigPath, true
	}
	go func() {
		id, err := kt.nui.app.K8sConnect(source, isPath, cfg.K8sContext, cfg.ProxyId, cfg.TunnelSSHConnID, "", "")
		kt.nui.post(func() {
			if kt.tab.closed {
				if err == nil {
					go kt.nui.app.K8sDisconnect(id)
				}
				return
			}
			if err != nil {
				kt.errMsg = err.Error()
				kt.tab.Status = session.StatusError
				kt.nui.renderHeader()
				kt.nui.renderActiveTab()
				return
			}
			kt.connID = id
			kt.tab.Status = session.StatusConnected
			kt.nui.renderHeader()
			kt.refresh()
		})
	}()
}

var namespacePattern = regexp.MustCompile("^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$")

func k8sListPath(ns, kind string) (string, error) {
	prefix := "/api/v1/"
	switch kind {
	case "nodes", "namespaces":
		return prefix + kind, nil
	case "deployments", "statefulsets", "daemonsets", "replicasets":
		prefix = "/apis/apps/v1/"
	case "jobs", "cronjobs":
		prefix = "/apis/batch/v1/"
	case "pods", "services", "events", "persistentvolumeclaims", "configmaps":
	default:
		return "", fmt.Errorf("unsupported resource %q", kind)
	}
	if ns != "" {
		if !namespacePattern.MatchString(ns) {
			return "", fmt.Errorf("invalid namespace %q", ns)
		}
		prefix += "namespaces/" + ns + "/"
	}
	return prefix + kind, nil
}
func (kt *uiK8sTab) refresh() {
	if kt.tab.closed {
		return
	}
	if kt.connID == "" {
		if kt.tab.Status == session.StatusError {
			kt.tab.Status = session.StatusConnecting
			kt.connect()
		}
		return
	}
	kt.tab.generation++
	gen := kt.tab.generation
	path, err := k8sListPath(kt.namespace, kt.resource)
	if err != nil {
		kt.errMsg = err.Error()
		kt.nui.renderActiveTab()
		return
	}
	id := kt.connID
	go func() {
		var parsed struct{ Items []map[string]any }
		resp, err := kt.nui.app.K8sRequest(id, "GET", path, "", "")
		if err == nil && (resp.Status < 200 || resp.Status >= 300) {
			err = fmt.Errorf("Kubernetes HTTP %d: %.400s", resp.Status, resp.Body)
		}
		if err == nil {
			err = json.Unmarshal([]byte(resp.Body), &parsed)
		}
		kt.nui.post(func() {
			if kt.tab.closed || gen != kt.tab.generation {
				return
			}
			kt.errMsg = ""
			kt.items = parsed.Items
			if err != nil {
				kt.errMsg = err.Error()
			}
			if kt.nui.activeTabID == kt.tab.ID {
				kt.nui.renderActiveTab()
			}
		})
	}()
}

func (kt *uiK8sTab) logs(ns, pod, container string) {
	id := kt.connID
	go func() {
		path := "/api/v1/namespaces/" + url.PathEscape(ns) + "/pods/" + url.PathEscape(pod) + "/log?tailLines=200&limitBytes=131072&timestamps=true&container=" + url.QueryEscape(container)
		resp, err := kt.nui.app.K8sRequest(id, "GET", path, "", "")
		kt.nui.post(func() {
			if kt.tab.closed || kt.nui.activeTabID != kt.tab.ID {
				return
			}
			if err != nil {
				kt.nui.toast("Logs", err.Error(), fluidui.Destructive)
				return
			}
			kt.nui.showModal("pod-log", pod, ns+" / "+container, 850, fluidui.Textarea().BindValue(fluidui.NewProperty(resp.Body)).Width(fluidui.Percent(100)).Height(fluidui.Px(460)), fluidui.FlexRow())
		})
	}()
}

func (kt *uiK8sTab) build() fluidui.Element {
	p := kt.nui.palette

	resOpts := []fluidui.SelectOption{
		{Value: "pods", Label: "Pods"},
		{Value: "deployments", Label: "Deployments"},
		{Value: "services", Label: "Services"},
		{Value: "nodes", Label: "Nodes"},
	}

	for _, kind := range []string{"namespaces", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs", "events", "persistentvolumeclaims", "configmaps"} {
		resOpts = append(resOpts, fluidui.SelectOption{Value: kind, Label: kind})
	}
	toolbar := fluidui.FlexRow(
		fluidui.NewSelect(fluidui.SelectProps{
			Value:   kt.resource,
			Options: resOpts,
			OnChange: func(v string) {
				kt.resource = v
				kt.refresh()
			},
		}).ID("k8s-res-"+kt.tab.ID).Width(fluidui.Px(140)),
		fluidui.NewInput(fluidui.InputProps{
			Value:       kt.namespace,
			Placeholder: kt.nui.T("conn.k8sShowAllNamespaces"),
			OnCommit: func(v string) {
				kt.namespace = strings.TrimSpace(v)
				kt.refresh()
			},
		}).ID("k8s-ns-"+kt.tab.ID).Width(fluidui.Px(140)).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(kt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { kt.refresh() },
		}).ID("k8s-refresh-"+kt.tab.ID).Height(fluidui.Px(28)),
	).Gap(8).Padding(6, 10, 6, 10).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).NoShrink()

	var rows []fluidui.Element
	if kt.errMsg != "" {
		rows = append(rows, fluidui.Text(kt.errMsg).Color(p.Error).Padding(16))
	} else if len(kt.items) == 0 {
		rows = append(rows, fluidui.Text(kt.nui.T("sidebar.noSearchResults")).Color(p.TextMuted).Padding(16))
	} else {
		for idx, item := range kt.items {
			meta, _ := item["metadata"].(map[string]any)
			name, _ := meta["name"].(string)
			ns, _ := meta["namespace"].(string)
			phase := ""
			if st, ok := item["status"].(map[string]any); ok {
				phase, _ = st["phase"].(string)
			}
			firstContainer := ""
			if kt.resource == "pods" {
				if spec, ok := item["spec"].(map[string]any); ok {
					if containers, ok := spec["containers"].([]any); ok && len(containers) > 0 {
						if m, ok := containers[0].(map[string]any); ok {
							firstContainer, _ = m["name"].(string)
						}
					}
				}
			}
			rawItem := item
			rowParts := []fluidui.Element{
				clickable(fluidui.FlexRow(
					fluidui.NewIcon(lucide.Boxes, fluidui.IconOptions{Color: p.CatContainer}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
					fluidui.Text(name).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Grow(1),
					fluidui.Text(ns).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(110)).NoShrink(),
					fluidui.Text(phase).FontSize(11).Color(p.Success).Truncate(true).Width(fluidui.Px(90)).NoShrink(),
				).Gap(8).Align(fluidui.AlignCenter).Grow(1), func() {
					b, _ := json.MarshalIndent(rawItem, "", "  ")
					txtProp := fluidui.NewProperty(string(b))
					body := fluidui.Textarea().ID("k8s-yaml-txt").BindValue(txtProp).Width(fluidui.Percent(100)).Height(fluidui.Px(420))
					kt.nui.showModal("dlg-k8s-detail", name, ns+"/"+kt.resource, 660, body, fluidui.FlexRow())
				}),
			}
			if kt.resource == "pods" && firstContainer != "" {
				cName := firstContainer
				rowParts = append(rowParts, fluidui.NewButton(kt.nui.T("k8s.actionLogs"), fluidui.ButtonProps{
					Variant: fluidui.Secondary,
					OnClick: func() { kt.logs(ns, name, cName) },
				}).ID(fmt.Sprintf("k8s-logs-%d", idx)).Height(fluidui.Px(24)))
			}
			rows = append(rows, fluidui.FlexRow(rowParts...).Gap(8).Padding(6, 12, 6, 12).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).Radius(4))
		}
	}

	scroll := fluidui.NewScrollArea(fluidui.ScrollAreaProps{},
		fluidui.FlexColumn(rows...).Gap(4).Padding(8).Fill(),
	).ID("k8s-scroll-" + kt.tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("k8s-tab-" + kt.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
