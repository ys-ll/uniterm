//go:build fluidui && fluidpreview && darwin

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	"golang.org/x/crypto/ssh"
)

func TestCapture(t *testing.T) {
	dir := os.Getenv("UNITERM_CAPTURE")
	if dir == "" {
		t.Skip()
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	n := auditUI(t)
	var e error
	n.app.settingsStore, e = store.NewSettingsStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	r, err := fluidui.NewRenderer(1920, 1080, 1, n.view.Theme)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.Font = "PingFang SC"
	n.ui.SetRendererMeasurer(r)
	start := time.Now()
	layout := func() map[string]fluidui.Rect {
		n.ui.Flush()
		n.ui.Update(time.Since(start))
		n.ui.StepMenus()
		return auditLayout(t, n, 1920, 1080)
	}
	shot := func(name string) {
		layout()
		layout()
		r.Clear()
		n.ui.Draw(r)
		f, e := os.Create(filepath.Join(dir, name+".png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, r.Image()); e != nil {
			t.Fatal(e)
		}
		f.Close()
		t.Log("wrote", name)
	}
	click := func(id string) {
		t.Helper()
		b := layout()[id]
		if b.W <= 0 || b.H <= 0 {
			t.Fatal("missing", id, b)
		}
		auditClick(t, n, b)
		layout()
	}
	n.connections[0].Name = "SSH · Demo"
	n.connections[0].Host = "demo.invalid"
	for i, k := range strings.Fields("local redis database k8s vnc docker sftp web") {
		id := fmt.Sprintf("item%d", i)
		n.connections = append(n.connections, session.ConnectionConfig{Type: k, Name: strings.ToUpper(k), ID: id, Host: "example.invalid", DBType: "mysql"})
		n.recents = append(n.recents, id)
	}
	n.renderSidebar()
	n.renderActiveTab()
	shot("home")
	if w := layout()["start-page-content"].W; w != 916 {
		t.Fatalf("expected 868 grid + 48 inset, got %v", w)
	}
	homeRects := layout()
	for _, id := range []string{"start-page-scroll", "start-page-content", "start-search-input", "start-btn-new-conn", "start-grp-g", "start-card-recent-x"} {
		t.Log("geometry", id, homeRects[id])
	}
	click("start-type-filter")
	labels := map[string]bool{}
	for _, row := range n.ui.Inspect() {
		if row.Kind == fluidui.MenuRowKind && !row.Hidden {
			labels[row.Text] = true
		}
	}
	for _, v := range strings.Fields("全部 终端 文件传输 远程桌面 SQL数据库 NoSQL数据库 容器 其他") {
		if !labels[v] {
			t.Fatal("filter missing", v, labels)
		}
	}
	shot("filter")
	n.ui.PointerDown(801, 82)
	n.ui.PointerUp(801, 82)
	layout()
	for id, b := range layout() {
		if strings.HasPrefix(id, "sb-item-") && strings.HasSuffix(id, "x") {
			n.ui.PointerMove(b.X+30, b.Y+b.H/2)
			layout()
			shot("hover")
			break
		}
	}
	n.ui.PointerMove(801, 83)
	layout()
	click("header-main-menu")
	shot("header")
	n.ui.PointerDown(800, 82)
	n.ui.PointerUp(800, 82)
	layout()
	b := layout()["start-context-recent-x"]
	n.ui.SecondaryPointerDown(b.X+30, b.Y+30)
	shot("right-click")
	n.ui.PointerDown(800, 82)
	n.ui.PointerUp(800, 82)
	layout()
	click("start-corner-settings")
	shot("layout")
	click("start-pop-dn-groups")
	t.Log("order after", n.settings.StartPage.Order, "group Y", layout()["start-add-group"].Y, "recent Y", layout()["start-fold-recent"].Y)
	shot("layout-after")
	t.Log("favorites Y", layout()["start-context-fav-x"].Y)
	n.ui.PointerDown(800, 82)
	n.ui.PointerUp(800, 82)
	layout()
	click("start-btn-new-conn")
	shot("new")
	click("cf-cat-sql")
	click("cf-proto-sqlite")
	click("cf-adv-toggle")
	shot("sqlite")
	click("cf-cancel")
	if os.Getenv("UNITERM_FORMS") != "" {
		for _, g := range []string{

			"terminal ssh telnet winrm mosh local serial tcp web",
			"file sftp scp ftp smb s3 webdav local-file",
			"remote rdp vnc spice x11-desktop",
			"sql mysql postgres oracle sqlserver sqlite clickhouse rqlite dm mariadb tidb oceanbase doris starrocks gbase8a gbase8c gbase8s greenplum kingbase opengauss cockroachdb yugabytedb greatsql goldendb highgo vastbase cloudberry",
			"nosql redis valkey mongodb elasticsearch opensearch",
			"container k8s docker podman nerdctl"} {
			group := strings.Fields(g)
			for _, kind := range group[1:] {
				for _, mode := range []string{"new", "edit"} {
					cfg := session.ConnectionConfig{Type: kind, Name: "Demo " + kind, Host: "example.invalid"}
					if group[0] == "sql" {
						cfg.Type = "database"
						cfg.DBType = kind
					}
					if group[0] == "container" && kind != "k8s" {
						cfg.Type = "container"
						cfg.ContainerRuntime = kind
					}
					if mode == "edit" {
						cfg.ID = "fixture"
					}
					n.showConnectionFormDialog(&cfg, "")
					layout()
					before := len(n.ui.Inspect())
					toggle := layout()["cf-adv-toggle"]
					if toggle.Y+toggle.H > 970 {
						_ = n.ui.ScrollTo("dlg-conn-form::scroll", 0, toggle.Y-640)
						layout()
					}
					click("cf-adv-toggle")
					if len(n.ui.Inspect()) <= before {
						t.Log("CHECK ADV", kind, mode)
					}
					if _, ok := n.ui.Lookup("cf-adv-toggle"); !ok {
						t.Fatal("lost toggle", kind)
					}
					_ = n.ui.ScrollTo("dlg-conn-form::scroll", 0, 10000)
					shot("form-" + mode + "-" + kind)
					click("cf-cancel")
					if n.activeDialogID != "" {
						t.Fatal("cancel", kind)
					}
				}
			}
		}
	}
	n.app.skillsStore = store.NewSkillsStore(t.TempDir())
	n.app.commandsStore = store.NewCommandsStore(t.TempDir())
	identityDir := t.TempDir()
	n.app.identityStore, e = store.NewIdentityStore(identityDir)
	if e != nil {
		t.Fatal(e)
	}
	n.app.proxyStore, e = store.NewProxyStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	n.app.tunnelStore = store.NewTunnelStore(t.TempDir())
	n.app.aiConfigStore, e = store.NewAIConfigStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	n.app.identityStore.SetPasswordStore(auditCodec{})
	n.app.proxyStore.SetPasswordStore(auditCodec{})
	n.app.tunnelStore.SetPasswordStore(auditCodec{})
	n.app.aiConfigStore.SetPasswordStore(auditCodec{})
	enabled := false
	if e = n.app.SaveIdentities(session.IdentityStoreData{Identities: []session.Identity{{ID: "demo", Name: "Demo", Username: "user", AuthType: "password", Password: "dummy", KeyContent: "hidden"}}}); e != nil {
		t.Fatal(e)
	}
	if e = n.app.SaveProxies(session.ProxyStoreData{Proxies: []session.Proxy{{ID: "demo", Name: "Demo", Kind: "http", Host: "127.0.0.1", Port: 3128, Pass: "dummy", Enabled: &enabled}}}); e != nil {
		t.Fatal(e)
	}
	if e = n.app.SaveTunnels(session.TunnelStoreData{Tunnels: []session.Tunnel{{ID: "demo", Name: "Demo", Mode: session.TunnelDynamic, SSHConnID: "x", ListenHost: "::1", ListenPort: 10808}}}); e != nil {
		t.Fatal(e)
	}
	if e = n.app.SaveAIModels(store.AIStoreData{Models: []store.AIModelConfig{{ID: "demo", Name: "Demo", Model: "local", Models: []string{"local", "extra"}, APIKey: "dummy", BaseURL: "http://127.0.0.1", Protocol: "openai", Enabled: &enabled}}}); e != nil {
		t.Fatal(e)
	}
	n.openSettingsTab()
	for _, k := range strings.Fields("general terminal shortcuts local-data sync identities proxies tunnels jdbc-plugins ai skills commands mcp-client mcp about") {
		click("set-nav-" + k)
		if n.activeTab().settingsCtrl.section != k {
			t.Fatal(k)
		}
		if k == "skills" || k == "commands" {
			click(k + "-new")
			for _, v := range [][2]string{{"Name", "audit-demo"}, {"Description", "Demo"}, {"Body", "original"}} {
				click("resource-" + v[0])
				n.ui.TextInput(v[1])
			}
			shot(k + "-new")
			click("resource-save")
			id := k + "-audit-demo"
			click(id + "-edit")
			click("resource-Body")
			n.ui.TextInput("edited")
			click("resource-save")
			get := n.app.GetCommandBody
			if k == "skills" {
				get = n.app.GetSkillBody
			}
			if v, e := get("audit-demo"); e != nil || !strings.Contains(v, "edited") || !strings.Contains(v, "original") {
				t.Fatal(k, e, v)
			}
			click(id + "-enabled")
			click(id + "-lock")
			if k == "skills" {
				v, e := n.app.ListSkills()
				if e != nil || len(v) != 1 || !v[0].Locked || v[0].Enabled {
					t.Fatal(k, e, v)
				}
			} else {
				v, e := n.app.ListCommands()
				if e != nil || len(v) != 1 || !v[0].Locked || v[0].Enabled {
					t.Fatal(k, e, v)
				}
			}
		}
		if code := map[string]string{"identities": "id", "proxies": "px", "tunnels": "tun", "ai": "ai"}[k]; code != "" {
			if k == "ai" {
				_ = n.ui.ScrollTo("settings-scroll", 0, 10000)
				layout()
			}
			click("set-" + code + "-edit-demo")
			click(code + "-new-name")
			n.ui.TextInput("edited")
			shot("edit-" + code)
			click("record-save")
			for i := 0; i < 150 && n.activeDialogID != ""; i++ {
				time.Sleep(5 * time.Millisecond)
				layout()
			}
			if n.activeDialogID != "" {
				t.Fatal("save did not close", k)
			}
			switch k {
			case "identities":
				d, err := n.app.LoadIdentities()
				if err != nil || len(d.Identities) != 1 || !strings.Contains(d.Identities[0].Name, "edited") || d.Identities[0].KeyContent != "hidden" || d.Identities[0].Password != "dummy" {
					t.Fatal(k, "round trip")
				}
			case "proxies":
				d, err := n.app.LoadProxies()
				if err != nil || len(d.Proxies) != 1 || !strings.Contains(d.Proxies[0].Name, "edited") || d.Proxies[0].Pass != "dummy" || d.Proxies[0].IsActive() {
					t.Fatal(k, "round trip")
				}
			case "tunnels":
				d, err := n.app.LoadTunnels()
				if err != nil || len(d.Tunnels) != 1 || !strings.Contains(d.Tunnels[0].Name, "edited") || d.Tunnels[0].ListenHost != "::1" {
					t.Fatal(k, "round trip")
				}
			case "ai":
				d, err := n.app.LoadAIModels()
				if err != nil || len(d.Models) != 1 || !strings.Contains(d.Models[0].Name, "edited") || d.Models[0].APIKey != "dummy" || len(d.Models[0].Models) != 2 {
					t.Fatal(k, "round trip")
				}
				_ = n.ui.ScrollTo("settings-scroll", 0, 0)
			}
			t.Log("record round trip", k)
		}
		if k == "mcp-client" {
			if serverMCPClientProcessEnabled() {
				t.Fatal("preview permits external MCP processes")
			}
			click("mcpc-add")
			click("mcpc-name")
			n.ui.TextInput("demo")
			click("mcpc-command")
			n.ui.TextInput("fixture-never-run")
			click("mcpc-save")
			for i := 0; i < 200 && n.activeDialogID != ""; i++ {
				time.Sleep(5 * time.Millisecond)
				layout()
			}
			click("mcpc-edit-demo")
			click("mcpc-name")
			n.ui.TextInput("updated")
			shot("mcp-editor")
			click("mcpc-save")
			for i := 0; i < 200 && n.activeDialogID != ""; i++ {
				time.Sleep(5 * time.Millisecond)
				layout()
			}
			rows, e := n.app.ListMCPClients()
			if e != nil || len(rows) != 1 || !strings.Contains(rows[0].Name, "updated") || rows[0].Enabled {
				t.Fatal("MCP config round trip failed")
			}
		}
		shot("settings-" + k)
		if k == "general" {
			for _, target := range []int{18, 10, 14} {
				current := 14
				if v := n.settings.UiFontSize; v != nil {
					current = *v
				}
				for current != target {
					if current < target {
						click("set-uifont-inc")
						current++
					} else {
						click("set-uifont-dec")
						current--
					}
					if v := n.settings.UiFontSize; v == nil || *v != current {
						t.Fatalf("interface font did not reach %d", current)
					}
				}
				select {
				case <-n.settingsSaveDone:
				case <-time.After(5 * time.Second):
					t.Fatal("settings write timeout")
				}
				saved, err := n.app.LoadSettings()
				if err != nil || saved.UiFontSize == nil || *saved.UiFontSize != target {
					t.Fatalf("font save/read mismatch %d: %v", target, err)
				}
				shot(fmt.Sprintf("settings-font-%d", target))
				t.Log("interface font click, save, read", target)
			}
		}
		if k == "shortcuts" {
			click("kb-edit-0-2")
			shot("shortcut-editor")
			mod := fluidui.Modifiers{Meta: true, Shift: true}
			_ = n.ui.KeyDownWithModifiers(fluidui.KeyY, mod)
			layout()
			saved, err := n.app.LoadSettings()
			if err != nil || saved.Keyboard["newConnection"].Key != "y" {
				t.Fatal("capture shortcut failed", err, n.activeDialogID)
			}
			_ = n.ui.KeyDownWithModifiers(fluidui.KeyY, mod)
			layout()
			if n.activeDialogID != "dlg-conn-form" {
				t.Fatal("new binding not dispatched")
			}
			click("cf-cancel")
			t.Log("shortcut saved, reloaded and dispatched")

			for _, wh := range [][2]int{{1280, 800}, {1024, 700}} {
				small, e := fluidui.NewRenderer(wh[0], wh[1], 1, n.view.Theme)
				if e != nil {
					t.Fatal(e)
				}
				small.Font = r.Font
				n.ui.SetRendererMeasurer(small)
				auditLayout(t, n, float64(wh[0]), float64(wh[1]))
				n.ui.Update(time.Since(start))
				auditLayout(t, n, float64(wh[0]), float64(wh[1]))
				small.Clear()
				n.ui.Draw(small)
				f, e := os.Create(filepath.Join(dir, fmt.Sprintf("width-%d.png", wh[0])))
				if e != nil {
					t.Fatal(e)
				}
				if e = png.Encode(f, small.Image()); e != nil {
					t.Fatal(e)
				}
				f.Close()
				n.ui.SetRendererMeasurer(r)
				small.Close()
			}
			layout()
		}
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ENV", "")
	t.Setenv("BASH_ENV", "")
	n.app.ctx = t.Context()
	n.app.sessionManager = session.NewSessionManager()
	n.app.setUIEventSink(n.routeEvent)
	on := true
	n.settings.Terminal.ShowLineNumbers = &on
	n.openConnection(session.ConnectionConfig{Type: "local", Name: "PTY Demo", ShellPath: "/bin/sh", ShellArgs: `-c "echo ready; while read -r x; do echo received [$x]; done"`, Cwd: home})
	tab := n.activeTab()
	tc := tab.termCtrl
	defer func() {
		if tab.SessionID != "" {
			n.app.CloseSession(tab.SessionID)
		}
		n.app.setUIEventSink(nil)
	}()
	wait := func(marker string) {
		for i := 0; i < 150; i++ {
			time.Sleep(20 * time.Millisecond)
			layout()
			tc.mu.Lock()
			text := strings.Join(tc.plainHistory, " ")
			tc.mu.Unlock()
			if strings.Contains(text, marker) {
				t.Log("PTY", marker)
				return
			}
		}
		shot("pty-error")
		t.Fatal("no PTY response", marker, tab.Status)
	}
	wait("ready")
	n.bottomPanelVisible = true
	n.bottomActiveView = panelCommandSend
	n.renderBottomDock()
	click("cmdsend-input")
	n.ui.TextInput("uniTerm-42")
	click("cmdsend-send")
	wait("received [uniTerm-42]")
	shot("pty")
	sendDock := func(text string) {
		click("cmdsend-clear")
		click("cmdsend-input")
		n.ui.TextInput(text)
		click("cmdsend-send")
	}
	click("cmdsend-enter")
	if n.commandAppend {
		t.Fatal("append enter still on")
	}
	sendDock("prefix-")
	click("cmdsend-enter")
	sendDock("joined")
	wait("received [prefix-joined]")
	b = layout()["tab-context-"+tab.ID]
	n.ui.SecondaryPointerDown(b.X+25, b.Y+15)
	shot("tab-menu")
	for _, row := range n.ui.Inspect() {
		if row.Kind == fluidui.MenuRowKind && !row.Hidden {
			t.Log("tab action", row.Text)
			if row.Text == n.T("tab.duplicateAndSplit") {
				n.ui.PointerMove(row.Bounds.X+30, row.Bounds.Y+12)
			}
		}
	}
	for i := 0; i < 22; i++ {
		time.Sleep(20 * time.Millisecond)
		layout()
	}
	shot("split-menu")
	n.ui.PointerDown(800, 82)
	n.ui.PointerUp(800, 82)
	layout()
	click("ai-link-terminal")
	shot("ai-link")
	for _, row := range n.ui.Inspect() {
		if row.Kind == fluidui.MenuRowKind && !row.Hidden && strings.Contains(row.Text, "PTY Demo") {
			auditClick(t, n, row.Bounds)
			break
		}
	}
	layout()
	if !n.aiCtrl.linked[tab.SessionID] {
		t.Fatal("not linked")
	}
	click("ai-review-policy")
	shot("ai-policy")
	n.ui.PointerDown(800, 82)
	n.ui.PointerUp(800, 82)
	layout()
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(payload), "associated-test") || !strings.Contains(string(payload), "Associated terminal types: local") {
			t.Error("AI prompt or terminal context missing")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"role":"assistant","content":"OK\n\u0060\u0060\u0060bash\npwd\n\u0060\u0060\u0060"},"finish_reason":"stop"}]}

data: [DONE]

`)
	}))
	defer peer.Close()
	models, err := n.app.LoadAIModels()
	if err != nil {
		t.Fatal(err)
	}
	models.Models = append(models.Models, store.AIModelConfig{ID: "test-model", Name: "Local fixture", BaseURL: peer.URL, Protocol: "openai", Model: "fixture", APIKey: "dummy"})
	if e := n.app.SaveAIModels(models); e != nil {
		t.Fatal(e)
	}
	n.renderRightDock()
	if n.aiCtrl.selectedModelID != "test-model" {
		t.Fatal("disabled AI model selected")
	}
	click("ai-prompt-input")
	n.ui.TextInput("associated-test")
	click("ai-send-btn")
	execID := "ai-exec-1-0-" + tab.SessionID
	for i := 0; i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
		if layout()[execID].W > 0 {
			break
		}
	}
	shot("ai-reply")
	click(execID)

	layout()
	if n.activeDialogID != "ai-command-review" {
		t.Fatal("no review")
	}
	shot("ai-confirm")
	click("ai-approve")
	wait("received [pwd]")

	n.bottomPanelVisible = false
	n.bottomDockExplicit = false
	n.bottomActiveView = panelMonitor
	n.renderBottomDock()
	defer n.stopOverview()
	port := fixtureSSH(t)
	n.app.connectionStore.SetPasswordStore(auditCodec{})
	n.showConnectionFormDialog(&session.ConnectionConfig{Type: "ssh", Port: port, Host: "127.0.0.1", AuthType: "password"}, "")
	for _, field := range [][2]string{{"cf-name", "SSH Loopback"}, {"cf-user", "demo"}, {"cf-pass", "fixture"}} {
		click(field[0])
		n.ui.TextInput(field[1])
		layout()
	}
	shot("ssh-new")
	click("cf-save-connect")
	for i := 0; i < 200; i++ {
		time.Sleep(time.Millisecond * 20)
		layout()
		if n.activeTab() != tab && n.activeTab().Status == session.StatusConnected {
			break
		}
	}
	remote := n.activeTab()
	defer func() {
		for _, ss := range n.app.ListSessions() {
			n.app.CloseSession(ss.ID)
		}
	}()
	if remote == tab || remote.Status != session.StatusConnected {
		shot("ssh-error")
		t.Fatal("SSH failed", remote.Status)
	}
	tc = remote.termCtrl
	wait("SSH loopback ready")
	for i := 0; i < 20; i++ {
		time.Sleep(20 * time.Millisecond)
		layout()
	}
	if n.overview == nil || n.overview.source != remote.SessionID {
		t.Fatal("SSH monitor did not start")
	}
	checkWheel := func(pane *uiTerminalTab) {
		t.Helper()
		root := pane.term.Root()
		for _, delta := range []float64{160, -160} {
			b := layout()[root.ID]
			n.ui.HandleScroll(fluidui.ScrollInput{X: b.X + b.W/2, Y: b.Y + b.H/2, DeltaY: delta, Precise: true})
			layout()
			t.Log("wheel", delta, root.ScrollY, root.ContentHeight, b.H)
			if root.ScrollY != 0 || root.ScrollX != 0 || root.ContentHeight > b.H {
				t.Fatal("short output should stay pinned")
			}
		}
	}
	checkWheel(tc)
	shot("ssh")
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		time.Sleep(30 * time.Millisecond)
		layout()
		if m := n.overview; m != nil && m.perf.Network != nil && m.perf.Network.Tx > 0 {
			break
		}
	}
	if n.overview == nil || n.overview.perf.CPU == nil {
		t.Fatal("no default monitor")
	}
	shot("ssh-default")
	if !n.dockShown() || layout()["overview-clock"].H <= 0 {
		t.Fatal("missing default dock or clock")
	}
	click("bottom-dock-close")
	if n.overview != nil || n.dockShown() {
		t.Fatal("monitor survived close")
	}
	click("toggle-bottom-dock")
	if n.overview == nil {
		t.Fatal("reopen failed")
	}
	n.activateTab(tab.ID)
	layout()
	if n.overview != nil {
		t.Fatal("stale SSH monitor on local tab")
	}
	n.activateTab(remote.ID)
	layout()
	n.bottomPanelVisible = true
	n.bottomActiveView = panelCommandSend
	n.renderBottomDock()
	if n.overview != nil {
		t.Fatal("hidden monitor still running")
	}
	b = layout()["tab-context-"+remote.ID]
	n.ui.SecondaryPointerDown(b.X+25, b.Y+15)
	shot("ssh-menu")
	menu := func(key string) fluidui.Rect {
		layout()
		for _, v := range n.ui.Inspect() {
			if v.Kind == fluidui.MenuRowKind && !v.Hidden && v.Text == n.T(key) {
				return v.Bounds
			}
		}
		return fluidui.Rect{}
	}
	for _, key := range strings.Fields("tab.duplicateChannel tab.duplicateAndSplit terminal.transfer sidebar.connectMonitor tab.closeRight") {
		if menu(key).W <= 0 {
			t.Fatal("missing", key)
		}
	}
	b = menu("tab.duplicateAndSplit")
	n.ui.PointerMove(b.X+b.W-14, b.Y+b.H/2)
	for i := 0; i < 25; i++ {
		time.Sleep(20 * time.Millisecond)
		layout()
	}
	splitKey := "workspace.splitRight"
	if os.Getenv("UNITERM_SPLIT_DOWN") == "1" {
		splitKey = "workspace.splitDown"
	}
	t.Log("hover opened split", splitKey, menu(splitKey).W > 0)
	if menu(splitKey).W <= 0 {
		auditClick(t, n, b)
		layout()
	}
	shot("ssh-split-menu")
	b = menu(splitKey)
	if b.W <= 0 {
		t.Fatal("split submenu missing")
	}
	auditClick(t, n, b)
	for i := 0; i < 150; i++ {
		time.Sleep(20 * time.Millisecond)
		layout()
		if len(remote.wsPanes) > 0 && remote.wsPanes[0].tab.Status == session.StatusConnected {
			break
		}
	}
	shot("ssh-split")
	if len(remote.wsPanes) == 0 || remote.vertical != (splitKey == "workspace.splitDown") {
		t.Fatal("split failed")
	}
	tc = remote.wsPanes[0]
	wait("SSH loopback ready")
	shot("ssh-split")
	tc.sendCommand("split-input-42\r")
	wait("split-input-42")
	tc = remote.termCtrl
	tc.sendCommand("primary-input-21\r")
	wait("primary-input-21")
	for _, pane := range []*uiTerminalTab{remote.termCtrl, remote.wsPanes[0]} {
		checkWheel(pane)
		root := pane.term.Root()
		t.Log("split viewport", pane.cols, pane.rows, root.ScrollY, root.ScrollX)
		if root.ScrollY > 0 || root.ScrollX > 0 {
			t.Fatal("fresh SSH output clipped")
		}
	}
	shot("ssh-echo")
	click("term-widget-" + remote.wsPanes[0].tab.ID)
	if v := n.commandTargets(); len(v) != 1 || v[0] != remote.wsPanes[0] {
		t.Fatal("focused pane not selected")
	}
	sendDock("only-right")
	tc = remote.wsPanes[0]
	wait("only-right")
	n.commandScope = "workspace"
	n.renderBottomDock()
	if len(n.commandTargets()) != 2 {
		t.Fatal("workspace count")
	}
	sendDock("both-77")
	wait("both-77")
	tc = remote.termCtrl
	wait("both-77")
	tc.mu.Lock()
	leaked := strings.Contains(strings.Join(tc.plainHistory, " "), "only-right")
	tc.mu.Unlock()
	if leaked {
		t.Fatal("current scope leaked")
	}
	shot("dock-broadcast")
	n.commandScope = "all"
	n.renderBottomDock()
	if len(n.commandTargets()) != 3 {
		t.Fatal("expected local terminal and both SSH panes")
	}
	sendDock("all-tabs-82")
	for _, target := range []*uiTerminalTab{remote.termCtrl, remote.wsPanes[0], tab.termCtrl} {
		tc = target
		wait("all-tabs-82")
	}
	shot("dock-all")
	tc = remote.termCtrl
	for _, key := range []string{"=", "-"} {
		initial := tc.zoom
		if !n.handleGlobalKey(fluidui.Key(key), fluidui.Modifiers{Meta: true}) || tc.zoom == initial {
			t.Fatal("zoom", key)
		}
	}
	if !n.handleGlobalKey(fluidui.Key("i"), fluidui.Modifiers{Meta: true, Shift: true}) || n.bottomActiveView != panelMonitor {
		t.Fatal("monitor shortcut")
	}
	shot("monitor-shortcut")
	defer n.stopOverview()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		time.Sleep(30 * time.Millisecond)
		layout()
		if m := n.overview; m != nil && m.perf.Network != nil && m.perf.Network.Tx > 0 {
			break
		}
	}
	m := n.overview
	if m == nil {
		t.Fatal("overview inactive")
	}
	v := m.perf
	if m.system.System == nil || v.CPU == nil || v.CPU.Usage != 25 || len(v.CPUs) != 2 || v.Memory == nil || v.Memory.Used != 5 || v.Swap == nil || v.Network == nil || v.Network.Tx == 0 || v.Disk == nil || v.Disk.Usage != 50 {
		t.Fatalf("monitor failed=%v system=%+v performance=%+v", m.failed, m.system.System, v)
	}
	if len(m.disks) != 1 || len(v.Nets) != 1 {
		t.Fatalf("disks=%d nets=%d", len(m.disks), len(v.Nets))
	}
	for _, id := range []string{"basic", "cpu", "memory", "network", "disk"} {
		if b := layout()["overview-"+id]; b.W < 180 || b.H < 60 || b.X+b.W > 1470 {
			t.Fatal(id, b)
		}
		t.Log(id, layout()["overview-"+id])
	}
	shot("monitor-live")
	click("overview-toggle-allCpu")
	if !m.expanded["allCpu"] {
		t.Fatal("cpu details")
	}
	shot("monitor-cores")
	for _, id := range []string{"allDisk", "allNet"} {
		click("overview-toggle-" + id)
		if !m.expanded[id] {
			t.Fatal(id)
		}
		shot("monitor-" + id)
	}
	n.renderBottomDock()
	layout()
	if !m.expanded["allCpu"] || !m.expanded["allDisk"] || !m.expanded["allNet"] {
		t.Fatal("independent expansions lost")
	}
	shot("monitor-combined")
	click("overview-toggle-allCpu")
	if m.expanded["allCpu"] || !m.expanded["allDisk"] || !m.expanded["allNet"] {
		t.Fatal("collapse affected siblings")
	}
	for _, pane := range []*uiTerminalTab{remote.termCtrl, remote.wsPanes[0], remote.termCtrl} {
		click("term-widget-" + pane.tab.ID)
		layout()
		if n.overview == nil || n.overview.source != pane.tab.SessionID {
			t.Fatal("wrong monitor after focus", pane.tab.ID)
		}
	}
	t.Log("monitor follows primary, secondary, primary")
	// Use only the test peer's in-memory filesystem.
	cfg := *remote.Conn
	if cfg.Host != "127.0.0.1" || cfg.Port != port {
		t.Fatal("SFTP target must be the test peer")
	}
	cfg.Type = "sftp"
	fs, e := n.app.CreateSession("sftp", cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer n.app.CloseSession(fs.ID)
	ready := false
	for i := 0; i < 250; i++ {
		time.Sleep(20 * time.Millisecond)
		layout()
		if ss, ok := n.app.sessionManager.Get(fs.ID); ok && ss.Status() == session.StatusConnected {
			ready = true
			break
		}
	}
	if !ready {
		t.Fatal("SFTP failed to connect")
	}
	payload := base64.StdEncoding.EncodeToString([]byte("uniTerm · 验证\n"))
	if e := n.app.SftpPutContent(fs.ID, "/demo.txt", payload, "utf-8"); e != nil {
		t.Fatal(e)
	}
	if e := n.app.SftpRename(fs.ID, "/demo.txt", "/renamed.txt"); e != nil {
		t.Fatal(e)
	}
	files, e := n.app.SftpListRemote(fs.ID, "/")
	if e != nil || len(files.Files) != 1 || files.Files[0].Name != "renamed.txt" {
		t.Fatal("SFTP listing", e)
	}
	if v, e := n.app.SftpGetContent(fs.ID, "/renamed.txt"); e != nil || v != payload {
		t.Fatal("SFTP content mismatch", e)
	}
	t.Log("SFTP put, rename, list, read passed on in-memory peer")
}

// A temporary loopback peer with no command execution or filesystem access.
func fixtureSSH(t *testing.T) int {
	var tick atomic.Int64
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if c.User() == "demo" && string(p) == "fixture" {
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected test credentials")
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(time.Minute))
				client, channels, reqs, e := ssh.NewServerConn(c, cfg)
				if e != nil {
					return
				}
				defer client.Close()
				go ssh.DiscardRequests(reqs)
				for ch := range channels {
					if ch.ChannelType() != "session" {
						ch.Reject(ssh.UnknownChannelType, "session only")
						continue
					}
					stream, q, e := ch.Accept()
					if e != nil {
						return
					}
					go func() {
						defer stream.Close()
						for req := range q {
							switch req.Type {
							case "pty-req", "window-change", "env":
								req.Reply(true, nil)
							case "exec":
								var request struct{ Command string }
								if ssh.Unmarshal(req.Payload, &request) != nil {
									req.Reply(false, nil)
									return
								}
								req.Reply(true, nil)
								switch {
								case strings.Contains(request.Command, "lsblk -J"):
									io.WriteString(stream, `{"blockdevices":[{"name":"vda","type":"disk","size":21474836480,"mountpoint":"/","fstype":"ext4"}]}
__SPLIT__
Filesystem Type Size Used Avail Use% Mounted on
/dev/vda ext4 20G 10G 10G 50% /
`)
								case strings.Contains(request.Command, "cat /etc/os-release"):
									io.WriteString(stream, strings.Join([]string{`PRETTY_NAME="Fixture Linux"`, "6", "demo", "UTC", "arm64", "model name: Demo", "2", "1200", "8388608", "20G", "127.0.0.1", "3600", "demo", "1234"}, "\n---\n"))
								case strings.Contains(request.Command, "---S:CPU---"):
									i := tick.Add(1)
									fmt.Fprintf(stream, `---S:CPU---
cpu_total=%d
cpu_idle=%d
cores=2
loadavg=1.20 0.30 0.10
---S:MEM---
mem_total=8388608
mem_avail=3145728
swap_total=1048576
swap_free=524288
---S:DISK---
disk_total=20971520
disk_used=10485760
disk_usage=50
---S:NET---
net_rx=%d
net_tx=%d
---CORE---
cpu0 %d 0 0 %d 0 0 0 0
cpu1 %d 0 0 %d 0 0 0 0
---NETCARDS---
eth0 %d %d
`, 100*i, 75*i, i*3145728, i*6291456, 20*i, 80*i, 30*i, 70*i, i*3145728, i*6291456)
								case request.Command == "pwd":
									io.WriteString(stream, "/demo\n")
								case strings.HasPrefix(request.Command, "ls -la "):
									io.WriteString(stream, "-rw-r--r-- 1 demo demo 4 Jan 01 2026 marker.txt\n")
								default:
									return
								}
								stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								return
							case "shell":
								req.Reply(true, nil)
								io.WriteString(stream, "SSH loopback ready\r\n\r\n\r\nSSH loopback ready · isolated test\r\n")
								go ssh.DiscardRequests(q)
								io.Copy(stream, stream)
								return
							case "subsystem":
								req.Reply(true, nil)
								go ssh.DiscardRequests(q)
								srv := sftp.NewRequestServer(stream, sftp.InMemHandler())
								defer srv.Close()
								srv.Serve()
								return
							default:
								req.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// Exercise the companion independently from terminal authentication. The
// loopback peer refuses the initial credential, then accepts a retry.
func TestFluidUIOverviewRetry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	n := auditUI(t)
	n.app.ctx = t.Context()
	n.app.sessionManager = session.NewSessionManager()
	n.app.connectionStore.SetPasswordStore(auditCodec{})
	cfg := session.ConnectionConfig{Type: "ssh", Port: fixtureSSH(t), Host: "127.0.0.1", User: "demo", AuthType: "password", Password: "invalid"}
	tab := &uiTab{ID: "peer", SessionID: "first", Conn: &cfg, Status: session.StatusConnected, Type: tabTypeTerminal}
	tab.termCtrl = newUITerminalTab(n, tab)
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	defer n.stopOverview()
	wait := func(id string) fluidui.Rect {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			time.Sleep(15 * time.Millisecond)
			n.ui.Flush()
			r := auditLayout(t, n, 1920, 1080)
			if b := r[id]; b.W > 0 {
				return b
			}
		}
		if n.overview != nil {
			t.Log("failed", n.overview.failed, "geometry", auditLayout(t, n, 1920, 1080)[id])
		}
		t.Fatal("timeout", id)
		return fluidui.Rect{}
	}
	retry := wait("monitor-retry")
	if !n.overview.failed {
		t.Fatal("auth rejection not visible")
	}
	cfg.Password = "fixture"
	auditClick(t, n, retry)
	wait("overview-clock")
	if n.overview.failed || n.overview.system.System.OS != "Fixture Linux" {
		t.Fatal("bad retry")
	}
	prior := n.overview
	tab.SessionID = "second"
	n.renderBottomDock()
	if n.overview == prior || n.overview.source != "second" || n.overview.system.System != nil {
		t.Fatal("stale overview")
	}
	n.toggleBottomDock()
	if n.overview != nil {
		t.Fatal("closed panel collecting")
	}
}
