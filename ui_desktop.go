//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
)

type uiDesktopTab struct {
	n      *NativeUI
	tab    *uiTab
	server *http.Server
	url    string
}

// A private origin per tab. Do not expose Wails bindings, the profile, or any
// credentials in the URL. Only the fragment holder may request client fields.
func desktopClient(c session.ConnectionConfig, proxy string, notify func(session.SessionStatus)) (*http.Server, string, error) {
	if _, err := assets.ReadFile("frontend/dist/desktop.html"); err != nil {
		return nil, "", errors.New("desktop.html missing: rebuild frontend")
	}
	if !strings.HasPrefix(proxy, "ws://127.0.0.1:") {
		return nil, "", errors.New("invalid desktop proxy")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, "", err
	}
	host := ln.Addr().String()
	origin := "http://" + host
	key := uuid.NewString()
	fields := map[string]any{"type": c.Type, "url": proxy, "password": c.Password}
	switch c.Type {
	case tabTypeRDP:
		fields["host"], fields["user"], fields["domain"] = c.Host, c.User, c.RdpDomain
		fields["width"], fields["height"] = c.RdpFixedWidth, c.RdpFixedHeight
		fields["quality"], fields["nla"], fields["legacy"] = c.RdpQuality, c.SecurityOffersCredSSP(), c.RdpSecurityMode == "unencrypted"
	case tabTypeVNC:
		fields["user"], fields["shared"], fields["repeater"] = c.User, c.VncShared, c.VncRepeaterID
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'unsafe-inline'; connect-src 'self' ws://127.0.0.1:*; img-src data: blob:; media-src blob:; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != host {
			w.WriteHeader(403)
			return
		}
		if r.Method == "GET" {
			name := r.URL.Path
			if name == "/" {
				name = "/desktop.html"
			} else if path.Dir(name) != "/assets" || (path.Ext(name) != ".js" && path.Ext(name) != ".wasm") {
				http.NotFound(w, r)
				return
			}
			data, err := assets.ReadFile("frontend/dist" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript", ".wasm": "application/wasm"}[path.Ext(name)])
			w.Write(data)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != origin || r.Header.Get("X-Desktop") != key {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/session":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(fields)
			return
		case "/state/connected":
			notify(session.StatusConnected)
		case "/state/disconnected":
			notify(session.StatusDisconnected)
		case "/state/error":
			notify(session.StatusError)
		default:
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(204)
	})
	srv := &http.Server{Handler: handler, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go srv.Serve(ln)
	return srv, origin + "/#" + key, nil
}

func (d *uiDesktopTab) stop() {
	t := d.tab
	t.generation++
	if d.server != nil {
		d.server.Close()
		d.server = nil
	}
	d.url = ""
	if t.SessionID != "" {
		delete(d.n.sessionToTab, t.SessionID)
		go d.n.app.CloseSession(t.SessionID)
		t.SessionID = ""
	}
}
func (d *uiDesktopTab) state(status session.SessionStatus, msg string) {
	t, n := d.tab, d.n
	t.Status = status
	t.StatusErr = msg
	if status == session.StatusError || status == session.StatusDisconnected {
		d.stop()
	}
	n.renderHeader()
	if n.activeTabID == t.ID && (status != session.StatusConnected || t.Type == tabTypeX11Desktop) {
		n.renderActiveTab()
	}
}
func (d *uiDesktopTab) start() {
	d.stop()
	t, n := d.tab, d.n
	gen, c := t.generation, *t.Conn
	d.state(session.StatusConnecting, "")
	go func() {
		cfg, err := n.app.materializeIdentity(c)
		var info *session.SessionInfo
		if err == nil {
			info, err = n.app.CreateSession(cfg.Type, cfg)
		}
		n.post(func() {
			if t.closed || gen != t.generation {
				if info != nil {
					go n.app.CloseSession(info.ID)
				}
				return
			}
			if err != nil {
				d.state(session.StatusError, err.Error())
				return
			}
			t.SessionID = info.ID
			n.sessionToTab[info.ID] = t
			if cfg.Type == tabTypeX11Desktop {
				go func() {
					if e := n.app.X11DesktopConnect(cfg.ID, info.ID); e != nil {
						n.post(func() {
							if !t.closed && gen == t.generation {
								d.state(session.StatusError, e.Error())
							}
						})
					}
				}()
				return
			}
			srv, url, e := desktopClient(cfg, info.ProxyAddr, func(s session.SessionStatus) {
				n.post(func() {
					if !t.closed && gen == t.generation {
						d.state(s, "")
					}
				})
			})
			if e != nil {
				d.state(session.StatusError, e.Error())
				return
			}
			d.server, d.url = srv, url
			if n.activeTabID == t.ID {
				n.renderActiveTab()
			}
		})
	}()
}
func (d *uiDesktopTab) build() fluidui.Element {
	t, n := d.tab, d.n
	gen := t.generation
	if d.url != "" {
		return fluidui.NewSystemWebView(fluidui.SystemWebViewProps{URL: d.url, JavaScript: true, OnError: func(error) {
			n.post(func() {
				if !t.closed && gen == t.generation {
					d.state(session.StatusError, "")
				}
			})
		}}).ID("desktop-" + t.ID).Grow(1).Fill()
	}
	label := n.T("companion.connecting")
	hint := t.StatusErr
	action := n.T("tab.reconnect")
	run := d.start
	if t.Type == tabTypeX11Desktop {
		switch t.Status {
		case session.StatusConnecting:
			label = n.T("x11.tab.connecting")
		case session.StatusConnected:
			label = n.T("x11.tab.connected")
		case session.StatusDisconnected:
			label = n.T("x11.tab.disconnected")
		case session.StatusError:
			label = n.T("x11.tab.error")
		}
		if t.Status == session.StatusConnected {
			hint = n.T("x11.tab.localXHint")
		}
		if t.Status == session.StatusError {
			action = n.T("x11.tab.retry")
		}
	} else if t.Status != session.StatusConnecting {
		label = n.T(t.Type + "." + string(t.Status))
	}
	if t.Status == session.StatusConnected || t.Status == session.StatusConnecting {
		action = n.T("x11.tab.disconnect")
		run = func() { d.state(session.StatusDisconnected, "") }
	}
	return fluidui.FlexColumn(
		fluidui.Text(t.Title).FontSize(16).Height(fluidui.Px(24)),
		fluidui.Text(label).Height(fluidui.Px(20)),
		fluidui.Text(hint).Muted().Height(fluidui.Px(44)),
		fluidui.NewButton(action, fluidui.ButtonProps{OnClick: run}).ID("desktop-action-"+t.ID).Height(fluidui.Px(32)).Width(fluidui.Px(130)),
	).Gap(12).Padding(24).Grow(1).Fill()
}
