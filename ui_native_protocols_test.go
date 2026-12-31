//go:build fluidui && fluidpreview && darwin

package main

import (
	"github.com/alicebob/miniredis/v2"
	"github.com/ys-ll/uniterm/backend/session"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFluidUINativeProtocols(t *testing.T) {
	for _, kind := range []string{"local-file", "tcp", "scp", "valkey", "opensearch"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("SSH_AUTH_SOCK", "")
			n := auditUI(t)
			n.app.ctx = t.Context()
			n.app.sessionManager = session.NewSessionManager()
			n.app.setUIEventSink(n.routeEvent)
			defer n.app.setUIEventSink(nil)
			c := session.ConnectionConfig{Type: kind, Name: kind, Host: "127.0.0.1"}
			switch kind {
			case "local-file":
				c.LocalDir = t.TempDir()
				c.Cwd = t.TempDir()
				for dir, file := range map[string]string{c.LocalDir: "left", c.Cwd: "right"} {
					if err := os.WriteFile(filepath.Join(dir, file), nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "tcp":
				l, e := net.Listen("tcp", "127.0.0.1:0")
				if e != nil {
					t.Fatal(e)
				}
				defer l.Close()
				c.Port = l.Addr().(*net.TCPAddr).Port
				go func() {
					s, e := l.Accept()
					if e != nil {
						return
					}
					defer s.Close()
					io.WriteString(s, "hello-tcp\r\n")
					io.Copy(s, s)
				}()
			case "scp":
				c.Port = fixtureSSH(t)
				c.User = "demo"
				c.Password = "fixture"
				c.AuthType = "password"
			case "valkey":
				m := miniredis.RunT(t)
				if e := m.Set("marker", "ok"); e != nil {
					t.Fatal(e)
				}
				c.Port = m.Server().Addr().Port
			case "opensearch":
				s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.URL.Path == "/marker/_search" {
						io.WriteString(w, `{"hits":{"total":{"value":1},"hits":[{"_id":"id","_source":{"test":"ok"}}]}}`)
						return
					}
					if strings.HasPrefix(r.URL.Path, "/_cat/indices") {
						io.WriteString(w, `[{"index":"marker"}]`)
						return
					}
					io.WriteString(w, `{"version":{"number":"2.0.0","distribution":"opensearch"}}`)
				}))
				defer s.Close()
				c.Port = s.Listener.Addr().(*net.TCPAddr).Port
			}
			n.openConnection(c)
			tab := n.activeTab()
			defer n.closeTab(tab.ID)
			start := time.Now()
			sent := false
			for time.Since(start) < 4*time.Second {
				time.Sleep(15 * time.Millisecond)
				n.ui.Flush()
				n.ui.Update(time.Since(start))
				bounds := auditLayout(t, n, 1400, 900)
				if tab.Status == session.StatusError {
					t.Fatal(tab.StatusErr)
				}
				if tab.Status != session.StatusConnected {
					continue
				}
				switch kind {
				case "local-file", "scp":
					st := tab.sftpCtrl
					if st.errMsg != "" {
						t.Fatal(st.errMsg)
					}
					if len(st.files) > 0 && (kind == "scp" && st.files[0].Name == "marker.txt" || kind == "local-file" && st.files[0].Name == "right" && len(st.localFiles) > 0 && st.localFiles[0].Name == "left") {
						return
					}
				case "tcp":
					tc := tab.termCtrl
					tc.mu.Lock()
					text := strings.Join(tc.plainHistory, " ")
					tc.mu.Unlock()
					if strings.Contains(text, "hello-tcp") && !sent {
						sent = true
						if e := n.app.SessionWrite(tab.SessionID, "echo-tcp\r\n"); e != nil {
							t.Fatal(e)
						}
					}
					if sent && strings.Contains(text, "echo-tcp") {
						return
					}
				default:
					dt := tab.dbCtrl
					if dt.errMsg != "" {
						t.Fatal(dt.errMsg)
					}
					if !sent && len(dt.tables) > 0 && dt.tables[0] == "marker" {
						auditClick(t, n, bounds["db-obj-"+tab.ID+"-0"])
						sent = true
					}
					if sent && len(dt.resultRows) == 1 && strings.Contains(strings.Join(dt.resultRows[0], " "), "ok") {
						return
					}
				}
			}
			t.Fatalf("missing response, status=%s, wrote=%v", tab.Status, sent)
		})
	}
}

func TestFluidUINativeDesktop(t *testing.T) {
	for _, kind := range []string{"rdp", "vnc", "spice", "x11-desktop"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			n := auditUI(t)
			n.app.ctx = t.Context()
			n.app.sessionManager = session.NewSessionManager()
			n.app.setUIEventSink(n.routeEvent)
			defer n.app.setUIEventSink(nil)
			cfg := session.ConnectionConfig{Name: "desktop", Type: kind, Host: "127.0.0.1", Port: 1, Password: "test-only", TOTPSecret: "never-serialize"}
			if kind == tabTypeX11Desktop {
				cfg.ID = "local-test"
				cfg.X11DesktopDesktopType = "custom"
				cfg.Password = ""
				cfg.TOTPSecret = ""
				if err := n.app.connectionStore.Save(session.ConnectionStoreData{Connections: []session.ConnectionConfig{cfg}}); err != nil {
					t.Fatal(err)
				}
			}
			n.openConnection(cfg)
			tab := n.activeTab()
			d := tab.desktopCtrl
			if d == nil {
				t.Fatal("missing controller")
			}
			defer n.closeTab(tab.ID)
			start := time.Now()
			step := func() {
				time.Sleep(time.Millisecond * 15)
				n.ui.Flush()
				n.ui.Update(time.Since(start))
				auditLayout(t, n, 1400, 900)
			}
			wait := func(ok func() bool) {
				deadline := time.Now().Add(3 * time.Second)
				for !ok() && time.Now().Before(deadline) {
					step()
				}
				if !ok() {
					t.Fatalf("timeout: %s %s", tab.Status, tab.StatusErr)
				}
			}
			retry := func() {
				step()
				auditClick(t, n, auditLayout(t, n, 1400, 900)["desktop-action-"+tab.ID])
				step()
			}
			if kind == tabTypeX11Desktop {
				wait(func() bool { return tab.Status == session.StatusError })
				if !strings.Contains(tab.StatusErr, "custom command is empty") {
					t.Fatal("missing X11 validation detail", tab.StatusErr)
				}
				gen := tab.generation
				retry()
				wait(func() bool { return gen != tab.generation && tab.Status == session.StatusError })
				if tab.SessionID != "" {
					t.Fatal("session leaked")
				}
				return
			}
			wait(func() bool { return d.url != "" })
			if tab.Status != session.StatusConnecting {
				t.Fatal("listener mistaken for login")
			}
			origin, key, _ := strings.Cut(d.url, "/#")
			if strings.Contains(d.url, cfg.Password) {
				t.Fatal("secret in URL")
			}
			client := http.Client{Timeout: 2 * time.Second}
			request := func(method, p, src, k string, code int) string {
				req, _ := http.NewRequest(method, origin+p, nil)
				req.Header.Set("Origin", src)
				req.Header.Set("X-Desktop", k)
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal("client request failed")
				}
				defer resp.Body.Close()
				if resp.StatusCode != code {
					t.Fatalf("%s status %d expected %d", p, resp.StatusCode, code)
				}
				data, _ := io.ReadAll(resp.Body)
				return string(data)
			}
			html := request("GET", "/", "", "", 200)
			if !strings.Contains(html, "/assets/desktop-") || strings.Contains(html, cfg.Password) {
				t.Fatal("client asset invalid")
			}
			request("POST", "/session", origin, "", 403)
			request("POST", "/session", "https://other.invalid", key, 403)
			data := request("POST", "/session", origin, key, 200)
			if !strings.Contains(data, cfg.Password) || strings.Contains(data, cfg.TOTPSecret) {
				t.Fatal("client fields")
			}
			request("POST", "/state/connected", origin, key, 204)
			wait(func() bool { return tab.Status == session.StatusConnected })
			request("POST", "/state/error", origin, key, 204)
			wait(func() bool { return tab.Status == session.StatusError })
			if d.server != nil || tab.SessionID != "" {
				t.Fatal("cleanup")
			}
			retry()
			wait(func() bool { return d.url != "" })
			if strings.Contains(d.url, key) {
				t.Fatal("capability reused")
			}
		})
	}
}
