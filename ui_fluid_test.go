//go:build fluidui && !server && !android

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestFluidUIAllI18nKeysExist(t *testing.T) {
	raw, err := os.ReadFile("frontend/src/i18n/locales/zh-CN.json")
	if err != nil {
		t.Fatalf("read zh-CN.json: %v", err)
	}
	var zh map[string]string
	if err := json.Unmarshal(raw, &zh); err != nil {
		t.Fatalf("parse zh-CN.json: %v", err)
	}
	re := regexp.MustCompile(`\.T\("([^"]+)"`)
	files, _ := filepath.Glob("ui_*.go")
	for _, f := range files {
		if f == "ui_fluid_test.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if _, ok := zh[m[1]]; !ok {
				t.Errorf("%s references missing i18n key %q", f, m[1])
			}
		}
	}
}

func TestFluidUI18nAndTheme(t *testing.T) {
	i18n := newUII18n("zh-CN")
	if got := i18n.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected localized zh-CN translation for header.newConnection, got %q", got)
	}
	i18n.SetLanguage("en")
	if got := i18n.T("header.newConnection"); got == "" || got == "header.newConnection" {
		t.Fatalf("expected en translation for header.newConnection, got %q", got)
	}

	for _, mode := range []string{"dark", "light"} {
		for _, preset := range uiAccentPresets {
			p := resolvePalette(store.AppSettings{
				Theme:            mode,
				ThemeColorPreset: preset.ID,
			})
			th := p.toFluidTheme(6)
			if err := th.Validate(); err != nil {
				t.Fatalf("theme %s/%s invalid: %v", mode, preset.ID, err)
			}
		}
	}
}

func TestFluidUIShellBuildAndTabSwitching(t *testing.T) {
	app := NewApp("")
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView failed: %v", err)
	}
	if view == nil || view.UI == nil {
		t.Fatalf("expected non-nil view and UI")
	}

	// Verify core layout containers exist in retained tree
	for _, id := range []string{"app-root", "app-header-host", "left-dock-host", "tab-content-host", "bottom-dock-host", "right-dock-host", "modal-host"} {
		if _, ok := view.UI.Lookup(id); !ok {
			t.Fatalf("expected widget %q in retained UI tree", id)
		}
	}

	// Verify dock toggles and tab types render cleanly without widget ID collisions
	nui.toggleBottomDock()
	nui.toggleRightDock()
	nui.openSettingsTab()
	nui.openToolsTab()
	nui.showConnectionFormDialog(nil, "")
	nui.closeModal()
	nui.showAboutDialog()
	nui.closeModal()

	// Verify terminal tab widget builds cleanly
	termTab := &uiTab{
		ID:    "tab-test-term",
		Type:  tabTypeTerminal,
		Title: "Local",
		Conn:  &session.ConnectionConfig{ID: "c1", Name: "Local", Type: "local"},
	}
	termTab.termCtrl = newUITerminalTab(nui, termTab)
	nui.tabs = append(nui.tabs, termTab)
	nui.activateTab(termTab.ID)
	if termTab.termCtrl.term == nil {
		t.Fatalf("expected fluidui.Terminal controller to be mounted")
	}
}

func TestFluidUIBrandIconsDecode(t *testing.T) {
	raw := loadBrandSVGRawMap()
	if len(raw) < 100 {
		t.Fatalf("expected >=100 embedded brand SVGs, got %d", len(raw))
	}
	col := nrgba(0x3b82f6)
	for _, key := range []string{"centos", "kylinos", "mysql", "postgresql", "ubuntu", "debian", "docker", "kubernetes", "redis", "mongodb", "zsh", "bash"} {
		bmp := brandIconBitmap(key, col)
		if bmp == nil {
			t.Fatalf("expected brand SVG %q to decode into non-nil Bitmap", key)
		}
	}
}

func TestFluidUIHoverReveal(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(dir)
	app.quickCommandsStore = store.NewQuickCommandsStore(dir)
	if err := app.SaveQuickCommands(store.QuickCommandData{
		Version: 1,
		Commands: []store.QuickCommand{
			{ID: "qc-1", Name: "查看opt 目录", Command: "du -sh /opt"},
		},
	}); err != nil {
		t.Fatalf("SaveQuickCommands: %v", err)
	}
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView: %v", err)
	}
	nui.sidebarActiveView = panelQuickCommands
	nui.renderSidebar()
	_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})

	if view.UI.Visible("qc-actions-0") {
		t.Fatalf("expected qc-actions-0 to be hidden before hover")
	}

	var rowBounds fluidui.Rect
	for _, info := range view.UI.Inspect() {
		if info.ID == "qc-row-0" {
			rowBounds = info.Bounds
			break
		}
	}
	if rowBounds.W <= 0 || rowBounds.H <= 0 {
		t.Fatalf("expected non-empty bounds for qc-row-0, got %+v", rowBounds)
	}

	view.UI.PointerMove(rowBounds.X+20, rowBounds.Y+rowBounds.H/2)
	view.UI.Update(16 * time.Millisecond)
	_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})
	if !view.UI.Visible("qc-actions-0") {
		t.Fatalf("expected qc-actions-0 to become visible on hover (hovered=%q)", view.UI.Hovered())
	}

	view.UI.PointerMove(900, 700)
	view.UI.Update(32 * time.Millisecond)
	_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})
	if view.UI.Visible("qc-actions-0") {
		t.Fatalf("expected qc-actions-0 to hide when pointer leaves")
	}
}

func TestFluidUIAllSettingsSectionsMount(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(dir)
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView: %v", err)
	}
	nui.openSettingsTab()
	tab := nui.activeTab()
	if tab == nil || tab.settingsCtrl == nil {
		t.Fatalf("expected settings tab")
	}
	sections := []string{
		"general", "terminal", "shortcuts",
		"local-data", "sync",
		"identities", "proxies", "tunnels", "jdbc-plugins",
		"ai", "skills", "commands", "mcp-client", "mcp",
		"about",
	}
	for _, sec := range sections {
		tab.settingsCtrl.section = sec
		nui.renderActiveTab()
		if _, ok := view.UI.Lookup("settings-tab-root"); !ok {
			t.Fatalf("settings section %q failed to mount (black screen!)", sec)
		}
	}
}

func TestFluidUIConnectionFormModalWidth(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(dir)
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView: %v", err)
	}
	nui.showConnectionFormDialog(nil, "")
	_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})

	byID := map[string]fluidui.Rect{}
	for _, info := range view.UI.Inspect() {
		byID[info.ID] = info.Bounds
	}
	dlg, ok := byID["dlg-conn-form"]
	if !ok {
		t.Fatalf("expected dlg-conn-form to be mounted")
	}
	if dlg.W < 780 {
		t.Fatalf("expected dlg-conn-form width >= 780, got %.1f (clamped by MaxWidth?)", dlg.W)
	}
	// All 8 terminal protocol tiles must sit on one single row.
	sshY := byID["cf-proto-ssh"].Y
	for _, id := range []string{"cf-proto-telnet", "cf-proto-winrm", "cf-proto-mosh", "cf-proto-local", "cf-proto-serial", "cf-proto-tcp", "cf-proto-web"} {
		if byID[id].Y != sshY {
			t.Fatalf("expected %s on same row as cf-proto-ssh (y=%.1f), got y=%.1f", id, sshY, byID[id].Y)
		}
	}
	// All 9 color swatches + none button must sit on one single row.
	noneY := byID["cf-col-none"].Y
	for _, id := range []string{"cf-col-red", "cf-col-orange", "cf-col-yellow", "cf-col-green", "cf-col-cyan", "cf-col-blue", "cf-col-purple", "cf-col-pink", "cf-col-brown"} {
		if byID[id].Y != noneY {
			t.Fatalf("expected %s on same row as cf-col-none (y=%.1f), got y=%.1f", id, noneY, byID[id].Y)
		}
	}
	// All 6 auth segments must fit on one row with non-squished widths.
	authY := byID["cf-auth-identity"].Y
	for _, id := range []string{"cf-auth-password", "cf-auth-key", "cf-auth-keyText", "cf-auth-kerberos", "cf-auth-agent"} {
		b := byID[id]
		if b.Y != authY {
			t.Fatalf("expected %s on same row as cf-auth-identity (y=%.1f), got y=%.1f", id, authY, b.Y)
		}
		if b.W < 40 {
			t.Fatalf("expected %s width >= 40, got %.1f", id, b.W)
		}
	}
}

func TestFluidUIConnectionFormAllProtocolsAdvanced(t *testing.T) {
	dir := t.TempDir()
	app := NewApp(dir)
	nui := newNativeUI(nil, app, store.AppSettings{Theme: "dark", Language: "zh-CN"}, true)
	view, err := nui.buildView()
	if err != nil {
		t.Fatalf("buildView: %v", err)
	}

	cases := []struct {
		name      string
		cfg       session.ConnectionConfig
		mustHave  []string
		mustNot   []string
	}{
		{"ssh", session.ConnectionConfig{Type: "ssh"}, []string{"cf-ssh-algo-compatible", "cf-agent-fwd", "cf-ssh-ka", "cf-ft-proto-sftp", "cf-encoding", "cf-tunnel", "cf-proxy"}, []string{"cf-local-dir"}},
		{"telnet", session.ConnectionConfig{Type: "telnet"}, []string{"cf-telnet-neg", "cf-telnet-send", "cf-encoding", "cf-local-echo", "cf-tunnel", "cf-proxy"}, nil},
		{"winrm", session.ConnectionConfig{Type: "winrm"}, []string{"cf-winrm-auth-ntlm", "cf-winrm-https", "cf-tunnel", "cf-proxy"}, nil},
		{"mosh", session.ConnectionConfig{Type: "mosh"}, []string{"cf-mosh-port", "cf-mosh-lang", "cf-encoding"}, []string{"cf-tunnel", "cf-proxy"}},
		{"local", session.ConnectionConfig{Type: "local"}, []string{"cf-shell-args", "cf-cwd", "cf-encoding", "cf-post-login"}, []string{"cf-tunnel", "cf-proxy"}},
		{"serial", session.ConnectionConfig{Type: "serial"}, []string{"cf-encoding", "cf-local-echo", "cf-newline"}, []string{"cf-tunnel", "cf-proxy"}},
		{"tcp", session.ConnectionConfig{Type: "tcp"}, []string{"cf-encoding", "cf-local-echo", "cf-tunnel", "cf-proxy"}, nil},
		{"web", session.ConnectionConfig{Type: "web"}, []string{"cf-tunnel", "cf-proxy"}, nil},
		{"sftp", session.ConnectionConfig{Type: "sftp"}, []string{"cf-local-dir", "cf-remote-dir", "cf-ssh-algo-compatible", "cf-sftp-conc", "cf-tunnel", "cf-proxy"}, nil},
		{"scp", session.ConnectionConfig{Type: "scp"}, []string{"cf-local-dir", "cf-remote-dir", "cf-ssh-algo-compatible", "cf-sftp-conc", "cf-tunnel", "cf-proxy"}, nil},
		{"ftp", session.ConnectionConfig{Type: "ftp"}, []string{"cf-local-dir", "cf-ftp-enc", "cf-encoding", "cf-tunnel", "cf-proxy"}, nil},
		{"smb", session.ConnectionConfig{Type: "smb"}, []string{"cf-local-dir", "cf-remote-dir", "cf-tunnel", "cf-proxy"}, nil},
		{"s3", session.ConnectionConfig{Type: "s3"}, []string{"cf-local-dir", "cf-remote-dir", "cf-tunnel", "cf-proxy"}, nil},
		{"webdav", session.ConnectionConfig{Type: "webdav"}, []string{"cf-local-dir", "cf-remote-dir", "cf-tunnel", "cf-proxy"}, nil},
		{"local-file", session.ConnectionConfig{Type: "local-file"}, []string{"cf-local-dir", "cf-remote-dir"}, []string{"cf-tunnel", "cf-proxy"}},
		{"rdp", session.ConnectionConfig{Type: "rdp"}, []string{"cf-rdp-domain", "cf-rdp-res", "cf-rdp-admin", "cf-rdp-qual", "cf-rdp-sec", "cf-rdp-kbd", "cf-tunnel", "cf-proxy"}, nil},
		{"vnc", session.ConnectionConfig{Type: "vnc"}, []string{"cf-vnc-shared", "cf-vnc-rep", "cf-vnc-clip", "cf-tunnel", "cf-proxy"}, nil},
		{"spice", session.ConnectionConfig{Type: "spice"}, []string{"cf-tunnel", "cf-proxy"}, nil},
		{"x11-desktop", session.ConnectionConfig{Type: "x11-desktop"}, []string{"cf-x11-de", "cf-ssh-algo-compatible", "cf-tunnel", "cf-proxy"}, nil},
		{"mysql", session.ConnectionConfig{Type: "database", DBType: "mysql"}, []string{"cf-db-params", "cf-tunnel", "cf-proxy"}, nil},
		{"postgres", session.ConnectionConfig{Type: "database", DBType: "postgres"}, []string{"cf-db-params", "cf-tunnel", "cf-proxy"}, nil},
		{"sqlite", session.ConnectionConfig{Type: "database", DBType: "sqlite"}, []string{"cf-db-params"}, []string{"cf-tunnel", "cf-proxy"}},
		{"rqlite", session.ConnectionConfig{Type: "database", DBType: "rqlite"}, []string{"cf-db-params", "cf-tunnel"}, []string{"cf-proxy"}},
		{"redis", session.ConnectionConfig{Type: "redis"}, []string{"cf-redis-sep", "cf-tunnel", "cf-proxy"}, nil},
		{"mongodb", session.ConnectionConfig{Type: "mongodb"}, []string{"cf-db-params", "cf-tunnel", "cf-proxy"}, nil},
		{"elasticsearch", session.ConnectionConfig{Type: "elasticsearch"}, []string{"cf-es-prefix", "cf-tunnel", "cf-proxy"}, nil},
		{"k8s", session.ConnectionConfig{Type: "k8s"}, []string{"cf-tunnel", "cf-proxy"}, nil},
		{"docker", session.ConnectionConfig{Type: "container", ContainerRuntime: "docker"}, []string{"cf-local-dir", "cf-remote-dir"}, []string{"cf-tunnel", "cf-proxy"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.cfg
			nui.showConnectionFormDialog(&c, "")
			_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})
			if w, ok := view.UI.Lookup("cf-adv-toggle"); !ok || w == nil {
				t.Fatalf("missing cf-adv-toggle for %s", tc.name)
			} else if w.OnPointer != nil {
				w.OnPointer(fluidui.PointerEvent{Phase: fluidui.PointerRelease})
			}
			_ = view.UI.Layout(fluidui.Rect{W: 1280, H: 800})
			if _, ok := view.UI.Lookup("dlg-conn-form"); !ok {
				t.Fatalf("dlg-conn-form failed to mount after expanding advanced for %s", tc.name)
			}
			for _, id := range tc.mustHave {
				if _, ok := view.UI.Lookup(id); !ok {
					t.Fatalf("%s: expected advanced widget %q to exist", tc.name, id)
				}
			}
			for _, id := range tc.mustNot {
				if _, ok := view.UI.Lookup(id); ok {
					t.Fatalf("%s: expected widget %q NOT to exist", tc.name, id)
				}
			}
		})
	}
}
