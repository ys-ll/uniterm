//go:build fluidui && !server && !android

package browser

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

type Tab struct {
	nui *workspace.Page

	sessionID string
	targetURL string
	errMsg    string
	urlProp   *fluidui.Property[string]
}

func New(nui *workspace.Page) *Tab {
	initial := ""
	if nui.Tab.Conn != nil && nui.Tab.Conn.Host != "" {
		initial = nui.Tab.Conn.Host
	}
	return &Tab{
		nui: nui,

		urlProp: fluidui.NewProperty(initial),
	}
}

func (wt *Tab) UpdateAddress(u string) {
	if wt.urlProp != nil && u != "" {
		wt.urlProp.Set(u)
	}
}

func (wt *Tab) Connect() {
	if wt.nui.Tab.Conn == nil {
		return
	}
	cfg := *wt.nui.Tab.Conn

	wt.nui.Tab.Generation++
	gen := wt.nui.Tab.Generation
	go func() {
		rawURL := strings.TrimSpace(cfg.Host)
		if rawURL != "" && !strings.Contains(rawURL, "://") {
			rawURL = "https://" + rawURL
		}
		info, err := wt.nui.App.WebProxyStart(rawURL, cfg.TunnelSSHConnID, cfg.ProxyId, cfg.WebInsecureTLS, nil, nil)
		wt.nui.Post(func() {
			if wt.nui.Tab.Closed || gen != wt.nui.Tab.Generation {
				if err == nil {
					go wt.nui.App.WebProxyStop(info.ID)
				}
				return
			}
			wt.errMsg = ""
			if err != nil {
				wt.errMsg = err.Error()
				wt.nui.Tab.Status = session.StatusError
			} else {
				wt.nui.Tab.WebProxyID = info.ID
				wt.nui.Tab.WebURL = rawURL
				wt.targetURL = info.URL
				wt.urlProp.Set(rawURL)
				wt.nui.Tab.Status = session.StatusConnected
			}
			wt.nui.RenderHeader()
			if wt.nui.ActiveTabID == wt.nui.Tab.ID {
				wt.nui.RenderActiveTab()
			}
		})
	}()
}

func (wt *Tab) Build() fluidui.Element {
	p := wt.nui.Palette
	wvID := "sys-webview-" + wt.nui.Tab.ID

	var toolbar fluidui.Element
	if wt.nui.Tab.Type == "web" {
		toolbar = fluidui.FlexRow(
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.ArrowLeft, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.nui.Tab.WebProxyID != "" {
						if u, err := wt.nui.App.WebProxyHistoryBack(wt.nui.Tab.WebProxyID); err == nil && u != "" {
							_ = wt.nui.UI.SetSystemWebViewContent(wvID, u, "")
						}
					}
				},
			}).ID("wv-back-"+wt.nui.Tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.ArrowRight, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.nui.Tab.WebProxyID != "" {
						if u, err := wt.nui.App.WebProxyHistoryForward(wt.nui.Tab.WebProxyID); err == nil && u != "" {
							_ = wt.nui.UI.SetSystemWebViewContent(wvID, u, "")
						}
					}
				},
			}).ID("wv-fwd-"+wt.nui.Tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.targetURL != "" {
						_ = wt.nui.UI.SetSystemWebViewContent(wvID, wt.targetURL, "")
					}
				},
			}).ID("wv-reload-"+wt.nui.Tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewInput(fluidui.InputProps{
				Placeholder: "https://...",
				OnCommit: func(v string) {
					v = strings.TrimSpace(v)
					if v == "" {
						return
					}
					if wt.nui.Tab.Conn != nil {
						wt.nui.Tab.Conn.Host = v
					}
					if wt.nui.Tab.WebProxyID != "" {
						old := wt.nui.Tab.WebProxyID
						wt.nui.Tab.WebProxyID = ""
						go func() { _ = wt.nui.App.WebProxyStop(old) }()
					}
					wt.Connect()
				},
			}).ID("wv-url-"+wt.nui.Tab.ID).BindValue(wt.urlProp).Grow(1).Height(fluidui.Px(28)),
		).Gap(4).Padding(4, 8, 4, 8).Align(fluidui.AlignCenter).Background(fluidui.Solid(p.BgElevated)).Border(1, fluidui.Solid(p.BorderSubtle)).NoShrink()
	}
	var body fluidui.Element
	if wt.errMsg != "" {
		body = fluidui.FlexColumn(
			fluidui.Text(wt.errMsg).Color(p.Error).FontSize(13),
		).Padding(24).Grow(1).Fill()
	} else if wt.targetURL == "" {
		body = fluidui.FlexColumn(
			fluidui.Text(wt.nui.T("companion.connecting")).Color(p.TextMuted).FontSize(13),
		).Padding(24).Grow(1).Fill()
	} else {
		body = fluidui.NewSystemWebView(fluidui.SystemWebViewProps{
			URL:        wt.targetURL,
			JavaScript: true,
			OnError: func(err error) {
				wt.nui.Toast(wt.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			},
		}).ID(wvID).Grow(1).Fill()
	}

	return fluidui.FlexColumn(toolbar, body).ID("wv-tab-" + wt.nui.Tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
