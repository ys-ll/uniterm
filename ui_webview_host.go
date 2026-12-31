//go:build fluidui && !server && !android

package main

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/backend/session"
)

type uiWebViewTab struct {
	nui       *NativeUI
	tab       *uiTab
	sessionID string
	targetURL string
	errMsg    string
	urlProp   *fluidui.Property[string]
}

func newUIWebViewTab(nui *NativeUI, tab *uiTab) *uiWebViewTab {
	initial := ""
	if tab.Conn != nil && tab.Conn.Host != "" {
		initial = tab.Conn.Host
	}
	return &uiWebViewTab{
		nui:     nui,
		tab:     tab,
		urlProp: fluidui.NewProperty(initial),
	}
}

func (wt *uiWebViewTab) updateAddress(u string) {
	if wt.urlProp != nil && u != "" {
		wt.urlProp.Set(u)
	}
}

func (wt *uiWebViewTab) connect() {
	if wt.tab.Conn == nil {
		return
	}
	cfg := *wt.tab.Conn

	wt.tab.generation++
	gen := wt.tab.generation
	go func() {
		rawURL := strings.TrimSpace(cfg.Host)
		if rawURL != "" && !strings.Contains(rawURL, "://") {
			rawURL = "https://" + rawURL
		}
		info, err := wt.nui.app.WebProxyStart(rawURL, cfg.TunnelSSHConnID, cfg.ProxyId, cfg.WebInsecureTLS, nil, nil)
		wt.nui.post(func() {
			if wt.tab.closed || gen != wt.tab.generation {
				if err == nil {
					go wt.nui.app.WebProxyStop(info.ID)
				}
				return
			}
			wt.errMsg = ""
			if err != nil {
				wt.errMsg = err.Error()
				wt.tab.Status = session.StatusError
			} else {
				wt.tab.WebProxyID = info.ID
				wt.tab.WebURL = rawURL
				wt.targetURL = info.URL
				wt.urlProp.Set(rawURL)
				wt.tab.Status = session.StatusConnected
			}
			wt.nui.renderHeader()
			if wt.nui.activeTabID == wt.tab.ID {
				wt.nui.renderActiveTab()
			}
		})
	}()
}

func (wt *uiWebViewTab) build() fluidui.Element {
	p := wt.nui.palette
	wvID := "sys-webview-" + wt.tab.ID

	var toolbar fluidui.Element
	if wt.tab.Type == tabTypeWeb {
		toolbar = fluidui.FlexRow(
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.ArrowLeft, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.tab.WebProxyID != "" {
						if u, err := wt.nui.app.WebProxyHistoryBack(wt.tab.WebProxyID); err == nil && u != "" {
							_ = wt.nui.ui.SetSystemWebViewContent(wvID, u, "")
						}
					}
				},
			}).ID("wv-back-"+wt.tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.ArrowRight, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.tab.WebProxyID != "" {
						if u, err := wt.nui.app.WebProxyHistoryForward(wt.tab.WebProxyID); err == nil && u != "" {
							_ = wt.nui.ui.SetSystemWebViewContent(wvID, u, "")
						}
					}
				},
			}).ID("wv-fwd-"+wt.tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewButton("", fluidui.ButtonProps{
				Variant:  fluidui.Ghost,
				IconOnly: true,
				Icons:    fluidui.IconSlots{Leading: lucide.RefreshCw, Options: fluidui.IconOptions{}},
				OnClick: func() {
					if wt.targetURL != "" {
						_ = wt.nui.ui.SetSystemWebViewContent(wvID, wt.targetURL, "")
					}
				},
			}).ID("wv-reload-"+wt.tab.ID).Width(fluidui.Px(28)).Height(fluidui.Px(28)),
			fluidui.NewInput(fluidui.InputProps{
				Placeholder: "https://...",
				OnCommit: func(v string) {
					v = strings.TrimSpace(v)
					if v == "" {
						return
					}
					if wt.tab.Conn != nil {
						wt.tab.Conn.Host = v
					}
					if wt.tab.WebProxyID != "" {
						old := wt.tab.WebProxyID
						wt.tab.WebProxyID = ""
						go func() { _ = wt.nui.app.WebProxyStop(old) }()
					}
					wt.connect()
				},
			}).ID("wv-url-"+wt.tab.ID).BindValue(wt.urlProp).Grow(1).Height(fluidui.Px(28)),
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
				wt.nui.toast(wt.nui.T("sftp.error"), err.Error(), fluidui.Destructive)
			},
		}).ID(wvID).Grow(1).Fill()
	}

	return fluidui.FlexColumn(toolbar, body).ID("wv-tab-" + wt.tab.ID).Grow(1).Fill().Background(fluidui.Solid(p.BgBase))
}
