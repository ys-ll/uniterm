//go:build fluidui && fluidpreview && fluiduitest && !server && !android

package app

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/ys-ll/uniterm/backend/session"
)

func RunFluidUINativeProtocols(t *testing.T, setup IntegrationHost) {
	for _, kind := range []string{"local-file", "tcp", "scp", "valkey", "opensearch"} {
		t.Run(kind, func(t *testing.T) {
			isolateHome(t)

			n := newAuditUI(t, setup(t, auditCodec{}))

			n.App.SetEventSink(n.routeEvent)
			defer n.App.SetEventSink(nil)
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
			n.OpenConnection(c)
			tab := n.activeTab()
			defer n.closeTab(tab.ID)
			start := time.Now()
			sent := false
			for time.Since(start) < 4*time.Second {
				time.Sleep(15 * time.Millisecond)
				n.UI.Flush()
				n.UI.Update(time.Since(start))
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
					if st.ErrMsg != "" {
						t.Fatal(st.ErrMsg)
					}
					if len(st.Files) > 0 && (kind == "scp" && st.Files[0].Name == "marker.txt" || kind == "local-file" && st.Files[0].Name == "right" && len(st.LocalFiles) > 0 && st.LocalFiles[0].Name == "left") {
						return
					}
				case "tcp":
					tc := tab.termCtrl

					text := tc.HistoryText()

					if strings.Contains(text, "hello-tcp") && !sent {
						sent = true
						if e := n.App.SessionWrite(tab.SessionID, "echo-tcp\r\n"); e != nil {
							t.Fatal(e)
						}
					}
					if sent && strings.Contains(text, "echo-tcp") {
						return
					}
				default:
					dt := tab.dbCtrl
					if dt.ErrMsg != "" {
						t.Fatal(dt.ErrMsg)
					}
					if !sent && len(dt.Tables) > 0 && dt.Tables[0] == "marker" {
						auditClick(t, n, bounds["db-obj-"+tab.ID+"-0"])
						sent = true
					}
					if sent && len(dt.ResultRows) == 1 && strings.Contains(strings.Join(dt.ResultRows[0], " "), "ok") {
						return
					}
				}
			}
			t.Fatalf("missing response, status=%s, wrote=%v", tab.Status, sent)
		})
	}
}

func RunFluidUINativeDesktop(t *testing.T, setup IntegrationHost) {
	for _, kind := range []string{"rdp", "vnc", "spice", "x11-desktop"} {
		t.Run(kind, func(t *testing.T) {
			isolateHome(t)
			n := newAuditUI(t, setup(t, auditCodec{}))

			n.App.SetEventSink(n.routeEvent)
			defer n.App.SetEventSink(nil)
			cfg := session.ConnectionConfig{Name: "desktop", Type: kind, Host: "127.0.0.1", Port: 1, Password: "test-only", TOTPSecret: "never-serialize"}
			if kind == tabTypeX11Desktop {
				cfg.ID = "local-test"
				cfg.X11DesktopDesktopType = "custom"
				cfg.Password = ""
				cfg.TOTPSecret = ""
				if err := n.App.SaveConnections(session.ConnectionStoreData{Connections: []session.ConnectionConfig{cfg}}); err != nil {
					t.Fatal(err)
				}
			}
			n.OpenConnection(cfg)
			tab := n.activeTab()
			d := tab.desktopCtrl
			if d == nil {
				t.Fatal("missing controller")
			}
			defer n.closeTab(tab.ID)
			start := time.Now()
			step := func() {
				time.Sleep(time.Millisecond * 15)
				n.UI.Flush()
				n.UI.Update(time.Since(start))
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
				gen := tab.Generation
				retry()
				wait(func() bool { return gen != tab.Generation && tab.Status == session.StatusError })
				if tab.SessionID != "" {
					t.Fatal("session leaked")
				}
				return
			}
			wait(func() bool { return d.URL != "" })
			if tab.Status != session.StatusConnecting {
				t.Fatal("listener mistaken for login")
			}
			origin, key, _ := strings.Cut(d.URL, "/#")
			if strings.Contains(d.URL, cfg.Password) {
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
			if d.Running() || tab.SessionID != "" {
				t.Fatal("cleanup")
			}
			retry()
			wait(func() bool { return d.URL != "" })
			if strings.Contains(d.URL, key) {
				t.Fatal("capability reused")
			}
		})
	}
}
