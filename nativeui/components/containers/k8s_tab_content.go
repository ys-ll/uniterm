//go:build fluidui && !server && !android

package containers

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

// K8sTab renders Kubernetes cluster resources natively in FluidUI.
type K8sTab struct {
	nui *workspace.Page

	ConnID    string
	namespace string
	resource  string // "pods", "deployments", "services", "nodes"
	items     []map[string]any
	errMsg    string
}

func NewK8s(nui *workspace.Page) *K8sTab {
	return &K8sTab{
		nui: nui,

		namespace: nui.Tab.Conn.K8sNamespace,
		resource:  "pods",
	}
}

func (kt *K8sTab) Reconnect() {
	if old := kt.ConnID; old != "" {
		go kt.nui.App.K8sDisconnect(old)
	}
	kt.ConnID, kt.errMsg = "", ""
	kt.Connect()
}

func (kt *K8sTab) Connect() {
	cfg := *kt.nui.Tab.Conn
	source, isPath := cfg.K8sConfigInline, false
	if source == "" {
		source, isPath = cfg.K8sConfigPath, true
	}
	go func() {
		id, err := kt.nui.App.K8sConnect(source, isPath, cfg.K8sContext, cfg.ProxyId, cfg.TunnelSSHConnID, "", "")
		kt.nui.Post(func() {
			if kt.nui.Tab.Closed {
				if err == nil {
					go kt.nui.App.K8sDisconnect(id)
				}
				return
			}
			if err != nil {
				kt.errMsg = err.Error()
				kt.nui.Tab.Status = session.StatusError
				kt.nui.RenderHeader()
				kt.nui.RenderActiveTab()
				return
			}
			kt.ConnID = id
			kt.nui.Tab.Status = session.StatusConnected
			kt.nui.RenderHeader()
			kt.Refresh()
		})
	}()
}

var namespacePattern = regexp.MustCompile("^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$")

func ListPath(ns, kind string) (string, error) {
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

func (kt *K8sTab) Refresh() {
	if kt.nui.Tab.Closed {
		return
	}
	if kt.ConnID == "" {
		if kt.nui.Tab.Status == session.StatusError {
			kt.nui.Tab.Status = session.StatusConnecting
			kt.Connect()
		}
		return
	}
	kt.nui.Tab.Generation++
	gen := kt.nui.Tab.Generation
	path, err := ListPath(kt.namespace, kt.resource)
	if err != nil {
		kt.errMsg = err.Error()
		kt.nui.RenderActiveTab()
		return
	}
	id := kt.ConnID
	go func() {
		var parsed struct{ Items []map[string]any }
		resp, err := kt.nui.App.K8sRequest(id, "GET", path, "", "")
		if err == nil && (resp.Status < 200 || resp.Status >= 300) {
			err = fmt.Errorf("Kubernetes HTTP %d: %.400s", resp.Status, resp.Body)
		}
		if err == nil {
			err = json.Unmarshal([]byte(resp.Body), &parsed)
		}
		kt.nui.Post(func() {
			if kt.nui.Tab.Closed || gen != kt.nui.Tab.Generation {
				return
			}
			kt.errMsg = ""
			kt.items = parsed.Items
			if err != nil {
				kt.errMsg = err.Error()
			}
			if kt.nui.ActiveTabID == kt.nui.Tab.ID {
				kt.nui.RenderActiveTab()
			}
		})
	}()
}

func (kt *K8sTab) logs(ns, pod, container string) {
	id := kt.ConnID
	go func() {
		path := "/api/v1/namespaces/" + url.PathEscape(ns) + "/pods/" + url.PathEscape(pod) + "/log?tailLines=200&limitBytes=131072&timestamps=true&container=" + url.QueryEscape(container)
		resp, err := kt.nui.App.K8sRequest(id, "GET", path, "", "")
		kt.nui.Post(func() {
			if kt.nui.Tab.Closed || kt.nui.ActiveTabID != kt.nui.Tab.ID {
				return
			}
			if err != nil {
				kt.nui.Toast("Logs", err.Error(), fluidui.Destructive)
				return
			}
			kt.nui.ShowModal("pod-log", pod, ns+" / "+container, 850, fluidui.Textarea().BindValue(fluidui.NewProperty(resp.Body)).Width(fluidui.Percent(100)).Height(fluidui.Px(460)), fluidui.FlexRow())
		})
	}()
}

func (kt *K8sTab) Build() fluidui.Element {
	p := kt.nui.Palette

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
				kt.Refresh()
			},
		}).ID("k8s-res-"+kt.nui.Tab.ID).Width(fluidui.Px(140)),
		fluidui.NewInput(fluidui.InputProps{
			Value:       kt.namespace,
			Placeholder: kt.nui.T("conn.k8sShowAllNamespaces"),
			OnCommit: func(v string) {
				kt.namespace = strings.TrimSpace(v)
				kt.Refresh()
			},
		}).ID("k8s-ns-"+kt.nui.Tab.ID).Width(fluidui.Px(140)).Height(fluidui.Px(28)),
		fluidui.FlexRow().Grow(1),
		fluidui.NewButton(kt.nui.T("common.refresh"), fluidui.ButtonProps{
			Variant: fluidui.Ghost,
			Icons:   fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
			OnClick: func() { kt.Refresh() },
		}).ID("k8s-refresh-"+kt.nui.Tab.ID).Height(fluidui.Px(28)),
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
				components.Clickable(fluidui.FlexRow(
					fluidui.NewIcon(lucide.Boxes, fluidui.IconOptions{Color: p.CatContainer}).Width(fluidui.Px(14)).Height(fluidui.Px(14)).NoShrink(),
					fluidui.Text(name).FontSize(12).Weight(600).Color(p.TextPrimary).Truncate(true).Grow(1),
					fluidui.Text(ns).FontSize(11).Color(p.TextMuted).Truncate(true).Width(fluidui.Px(110)).NoShrink(),
					fluidui.Text(phase).FontSize(11).Color(p.Success).Truncate(true).Width(fluidui.Px(90)).NoShrink(),
				).Gap(8).Align(fluidui.AlignCenter).Grow(1), func() {
					b, _ := json.MarshalIndent(rawItem, "", "  ")
					txtProp := fluidui.NewProperty(string(b))
					body := fluidui.Textarea().ID("k8s-yaml-txt").BindValue(txtProp).Width(fluidui.Percent(100)).Height(fluidui.Px(420))
					kt.nui.ShowModal("dlg-k8s-detail", name, ns+"/"+kt.resource, 660, body, fluidui.FlexRow())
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
	).ID("k8s-scroll-" + kt.nui.Tab.ID).Grow(1).Fill()

	return fluidui.FlexColumn(toolbar, scroll).ID("k8s-tab-" + kt.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
