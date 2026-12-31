//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/ai/mcp"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	chat "github.com/ys-ll/uniterm/nativeui/components/ai"
	"github.com/ys-ll/uniterm/nativeui/components/connection"
	"github.com/ys-ll/uniterm/nativeui/components/settings"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func auditUI(t *testing.T) *NativeUI { t.Helper(); return newAuditUI(t, newTestHost(t)) }

func auditGap(t *testing.T, s string) {
	t.Helper()
	if os.Getenv("UNITERM_PARITY_STRICT") == "1" {
		t.Error(s)
	} else {
		t.Log("GAP", s)
	}
}

func TestFluidUIAuditHome(t *testing.T) {
	n := auditUI(t)
	layout := func() map[string]fluidui.Rect { return auditLayout(t, n, 2100, 1200) }
	r := layout()
	g, b, f := r["start-add-group"], r["start-fold-recent"], r["start-context-fav-x"]
	t.Log("groups/recent/favorites", g, b, f)
	if g.W*b.W*f.W == 0 {
		t.Fatal("missing block")
	}
	if !(g.Y < b.Y && b.Y < f.Y) {
		auditGap(t, "start order ignored")
	}
	for _, k := range []string{"recent", "all"} {
		id := "start-context-" + k + "-x"
		if _, ok := r[id]; !ok {
			t.Fatal(id)
		}
		auditClick(t, n, r["start-fold-"+k])
		r = layout()
		if _, ok := r[id]; ok {
			auditGap(t, "collapse failed "+k)
		}
		auditClick(t, n, r["start-fold-"+k])
		r = layout()
		if _, ok := r[id]; !ok {
			t.Fatal("reopen", id)
		}
	}
	home := n.ActiveTabID
	on := true
	n.Settings.Terminal.ShowLineNumbers = &on
	term := &uiTab{Tab: workspace.Tab{ID: "mock", Title: "example", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "ssh"}}}
	term.termCtrl = newUITerminalTab(n, term)
	n.tabs = append(n.tabs, term)
	for _, id := range []string{home, term.ID, home} {
		n.activateTab(id)
		r = layout()
		if id == term.ID {
			t.Log("gutter", r["term-gutter-mock"])
			if r["term-gutter-mock"].W != 50 {
				t.Error("gutter")
			}
		}
		count := 0
		for k := range r {
			if strings.HasPrefix(k, "left-strip-") {
				count++
			}
		}
		t.Log("SSH", id == term.ID, "strip", count, "files", r["left-strip-files"])
		if (r["left-strip-files"].W > 0) != (id == term.ID) {
			t.Error("files visibility")
		}
	}
}

func TestFluidUIAuditSettings(t *testing.T) {
	n := auditUI(t)
	n.openSettingsTab()
	for _, wh := range [][2]float64{{1920, 1080}, {1280, 800}, {1024, 700}} {
		w, h := wh[0], wh[1]
		for _, sec := range strings.Fields("general terminal shortcuts local-data sync identities proxies tunnels jdbc-plugins ai skills commands mcp-client mcp about") {
			r := auditLayout(t, n, w, h)
			a := r["set-nav-"+sec]
			if a.Y+a.H > h {
				t.Error("below fold", w, sec)
				continue
			}
			auditClick(t, n, a)
			r = auditLayout(t, n, w, h)
			if n.activeTab().settingsCtrl.Section != sec {
				t.Error("click", w, sec)
				continue
			}
			area := r["settings-scroll"]
			if area.W <= 0 || area.H <= 0 {
				t.Error("no content", sec)
			}
			child := map[string]bool{"settings-scroll": true}
			total, over := 0, 0
			for _, v := range n.UI.Inspect() {
				if v.Parent != "" && child[v.Parent] {
					child[v.ID] = true
					total++
					b := v.Bounds
					if b.X+b.W > area.X+area.W+1 {
						over++
					}
				}
			}
			if total == 0 {
				t.Error("no descendants", sec)
			}
			if over > 0 {
				auditGap(t, "right overflow "+sec)
			}
			t.Logf("PAGE %.0f %s width=%.0f descendants=%d beyondRight=%d", w, sec, area.W, total, over)
		}
	}
}

func TestFluidUIAuditForms(t *testing.T) {
	for _, group := range []string{
		"terminal ssh telnet winrm mosh local serial tcp web",
		"file sftp scp ftp smb s3 webdav local-file",
		"remote rdp vnc spice x11-desktop",
		"sql mysql postgres oracle sqlserver sqlite clickhouse rqlite dm mariadb tidb oceanbase doris starrocks gbase8a gbase8c gbase8s greenplum kingbase opengauss cockroachdb yugabytedb greatsql goldendb highgo vastbase cloudberry",
		"nosql redis valkey mongodb elasticsearch opensearch",
		"container k8s docker podman nerdctl"} {
		list := strings.Fields(group)
		for _, kind := range list[1:] {
			t.Run(kind, func(t *testing.T) {
				n := auditUI(t)
				layout := func() map[string]fluidui.Rect { return auditLayout(t, n, 1280, 800) }
				tap := func(id string) {
					t.Helper()
					layout()
					v, ok := n.UI.Lookup(id)
					if !ok || v.OnPointer == nil {
						t.Fatal(id)
					}
					v.OnPointer(fluidui.PointerEvent{Phase: fluidui.PointerRelease})
				}
				for _, mode := range []string{"new", "edit"} {
					if mode == "new" {
						connection.Show(&n.Context, nil, "")
						tap("cf-cat-" + list[0])
						if _, ok := layout()["cf-proto-"+kind]; !ok && list[0] == "sql" {
							tap("cf-sql-more")
						}
						tap("cf-proto-" + kind)
						if list[0] == "container" && kind != "k8s" {
							tap("cf-ct-trans-local")
						}
						if _, ok := n.UI.Lookup("cf-host"); ok {
							_ = n.UI.Focus("cf-host")
							n.UI.TextInput("example.invalid")
						}
					} else {
						c := session.ConnectionConfig{ID: "demo", Type: kind, Name: "test", Host: "test.invalid"}
						if list[0] == "sql" {
							c.Type = "database"
							c.DBType = kind
						}
						if list[0] == "container" && kind != "k8s" {
							c.Type = "container"
							c.ContainerRuntime = kind
							c.ContainerTransport = "local"
						}
						if err := n.App.SaveConnections(session.ConnectionStoreData{Connections: []session.ConnectionConfig{c}}); err != nil {
							t.Fatal(err)
						}
						connection.Show(&n.Context, &c, "")
					}
					controls := func() map[string]bool {
						ids := map[string]bool{}
						for id := range layout() {
							if strings.HasPrefix(id, "cf-") {
								ids[id] = true
							}
						}
						return ids
					}
					before := controls()
					tap("cf-adv-toggle")
					after := controls()
					extra := 0
					for id := range after {
						if !before[id] {
							extra++
						}
					}
					if !after["cf-save"] || !after["cf-save-connect"] {
						t.Error("missing save")
					}
					if extra == 0 {
						auditGap(t, "empty advanced "+kind)
					}
					t.Logf("FORM %s %s %d %d", kind, mode, len(before), extra)
					btn, _ := n.UI.Lookup("cf-save")
					btn.OnEvent(fluidui.Event{Type: fluidui.Click})
					awaitForm(t, n)
					if _, still := n.UI.Lookup("dlg-conn-form"); still {
						t.Error("validation blocked", mode, kind)
						n.CloseModal()
						continue
					}
					var saved session.ConnectionConfig
					for retry := 0; retry < 200; retry++ {
						time.Sleep(time.Millisecond * 5)
						n.StoreMu.RLock()
						saved = n.Connections[len(n.Connections)-1]
						n.StoreMu.RUnlock()
						if mode == "new" && saved.ID != "x" || mode == "edit" && saved.ID == "demo" {
							break
						}
					}
					data, err := n.App.LoadConnections()
					if err != nil || len(data.Connections) != 1 || data.Connections[0].ID != saved.ID {
						t.Fatal("roundtrip failed", mode, err)
					}
					saved = data.Connections[0]
					actual := saved.Type
					if actual == "database" {
						actual = saved.DBType
					}
					if actual == "container" {
						actual = saved.ContainerRuntime
					}
					t.Log("ROUTE", kind, mode, needsCompatibilityWindow(saved.Type))
					if needsCompatibilityWindow(saved.Type) {
						t.Error("unexpected companion route", saved.Type)
					}
					if actual != kind || mode == "edit" && saved.ID != "demo" || mode == "new" && saved.ID == "x" {
						t.Errorf("%s %s saved as %s", mode, kind, actual)
					}

				}
			})
		}
	}
}

func TestFluidUIAuditSave(t *testing.T) {
	for _, mode := range []string{"blank", "edit"} {
		t.Run(mode, func(t *testing.T) {
			n := auditUI(t)
			n.App.Services.(*testServices).connections.SetPasswordStore(auditCodec{})
			gid := "g"
			c := session.ConnectionConfig{ID: "demo", Type: "ssh", GroupId: &gid, Password: "fixture", TOTPSecret: strings.Repeat("A", 16), TOTPEnabled: true, PostLoginScript: "echo demo", Remark: "demo", Host: "example.invalid", Name: "test", Port: 22, User: "demo", AuthType: "password", ProxyId: "mock", TunnelSSHConnID: "jump"}
			if mode == "blank" {
				connection.Show(&n.Context, nil, "")
			} else {
				if err := n.App.SaveConnections(session.ConnectionStoreData{Connections: []session.ConnectionConfig{c}}); err != nil {
					t.Fatal(err)
				}
				initial, err := n.App.LoadConnections()
				if err != nil {
					t.Fatal(err)
				}
				c = initial.Connections[0]
				draft := c
				connection.Show(&n.Context, &draft, "")
			}
			auditLayout(t, n, 1600, 1000)
			btn, _ := n.UI.Lookup("cf-save")
			btn.OnEvent(fluidui.Event{Type: fluidui.Click})
			awaitForm(t, n)
			if _, ok := n.UI.Lookup("dlg-conn-form"); ok {
				if mode == "edit" {
					t.Error("save failed")
				}
				return
			}
			for i := 0; i < 200; i++ {
				time.Sleep(5 * time.Millisecond)
				n.StoreMu.RLock()
				saved := n.Connections[0]
				n.StoreMu.RUnlock()
				if saved.ID == "x" {
					continue
				}
				if mode == "blank" {
					if saved.Host == "" {
						auditGap(t, "blank host saved as "+saved.Name)
					}
					return
				}
				disk, err := n.App.LoadConnections()
				if err != nil || len(disk.Connections) != 1 {
					t.Fatal("readback", err)
				}
				saved = disk.Connections[0]
				if saved.Password != "fixture" || saved.TOTPSecret != strings.Repeat("A", 16) || saved.PostLoginScript != c.PostLoginScript || saved.ProxyId != "mock" || saved.TunnelSSHConnID != "jump" || connection.GroupID(saved) != "g" {
					t.Error("lost synthetic fields")
				}
				a, b := reflect.ValueOf(c), reflect.ValueOf(saved)
				var changes []string
				for j := 0; j < a.NumField(); j++ {
					if a.Type().Field(j).IsExported() && !reflect.DeepEqual(a.Field(j).Interface(), b.Field(j).Interface()) {
						changes = append(changes, a.Type().Field(j).Name)
					}
				}
				if len(changes) > 0 {
					auditGap(t, "untouched edit changed "+strings.Join(changes, ","))
				}
				return
			}
			t.Fatal("no write observed")
		})
	}
}

func TestFluidUIAuditDock(t *testing.T) {
	n := auditUI(t)
	layout := func() map[string]fluidui.Rect { return auditLayout(t, n, 1920, 1080) }
	r := layout()
	found := false
	for id, b := range r {
		if !strings.HasPrefix(id, "sb-item-") || !strings.HasSuffix(id, "x") {
			continue
		}
		found = true
		more := strings.Replace(id, "sb-item-", "sb-more-", 1)
		for i, want := range []bool{false, true, false} {
			if want {
				n.UI.PointerMove(b.X+21, b.Y+b.H/2)
			} else {
				n.UI.PointerMove(900, 701)
			}
			n.UI.Update(time.Duration(i+1) * 16 * time.Millisecond)
			layout()
			if n.UI.Visible(more) != want {
				t.Error("hover", more, want)
			}
		}
	}
	if !found {
		t.Error("no connection row")
	}
	n.BottomPanelVisible = true
	n.renderBottomDock()
	for _, id := range []string{sidebar.PanelCommandSend, sidebar.PanelNotes, sidebar.PanelMonitor} {
		b := layout()["bottom-tab-"+id]
		auditClick(t, n, b)
		r = layout()
		if n.BottomActiveView != id {
			t.Error("switch dock", id)
		}
		t.Log("dock", id, r["bottom-dock-host"])
	}
	b := r["start-context-recent-x"]
	n.UI.SecondaryPointerDown(b.X+20, b.Y+20)
	rows := 0
	for _, i := range n.UI.Inspect() {
		if i.Kind == fluidui.MenuRowKind && !i.Hidden {
			rows++
		}
	}
	t.Log("home menu rows", rows)
	if rows == 0 {
		t.Error("no context menu")
	}
}

// Test-only reversible marker, matching the backend store test double.
func TestFluidUIAuditReview(t *testing.T) {
	for _, policy := range []string{"ai.confirmAll", "ai.confirmWrite", "ai.confirmDangerous", "ai.bypass"} {
		ai := chat.Panel{Policy: policy}
		t.Log("review", policy, ai.NeedsReview(mcp.RiskRead), ai.NeedsReview(mcp.RiskWrite), ai.NeedsReview(mcp.RiskDangerous))
		if !ai.NeedsReview(mcp.RiskDangerous) {
			auditGap(t, "dangerous command bypasses review under "+policy)
		}
	}
}

// The Vue reference blocks both before leaving the form (ConnectionForm.vue).
func TestFluidUIAuditRequired(t *testing.T) {
	for _, c := range []session.ConnectionConfig{
		{Type: "container", ContainerRuntime: "docker", ContainerTransport: "ssh"},
		{Type: "x11-desktop", X11DesktopDesktopType: "custom"},
	} {
		t.Run(c.Type, func(t *testing.T) {
			n := auditUI(t)
			connection.Show(&n.Context, &c, "")
			auditLayout(t, n, 1280, 800)
			btn, _ := n.UI.Lookup("cf-save")
			btn.OnEvent(fluidui.Event{Type: fluidui.Click})
			awaitForm(t, n)
			if _, ok := n.UI.Lookup("dlg-conn-form"); ok {
				return
			}
			for retry := 0; retry < 200; retry++ {
				time.Sleep(time.Millisecond * 5)
				n.StoreMu.RLock()
				saved := n.Connections[0]
				n.StoreMu.RUnlock()
				if saved.ID == "x" {
					continue
				}
				if saved.Type == "container" && saved.ContainerTransport == "ssh" && saved.ContainerSSHConnID == "" || saved.Type == "x11-desktop" && saved.X11DesktopDesktopType == "custom" && saved.X11DesktopCustomCmd == "" {
					auditGap(t, "required reference missing, saved "+saved.Type)
				} else {
					t.Error("unexpected form normalization", saved.Type)
				}
				return
			}
			t.Error("form closed without save")
		})
	}
}

func awaitForm(t *testing.T, n *NativeUI) {
	t.Helper()
	for i := 0; i < 600; i++ {
		n.UI.Flush()
		if n.ActiveDialogID != "dlg-conn-form" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFluidUIGroupDraft(t *testing.T) {
	n := auditUI(t)
	n.App.Services.(*testServices).connections.SetPasswordStore(auditCodec{})
	connection.Show(&n.Context, &session.ConnectionConfig{Type: "ssh", Name: "keep", Host: "demo.invalid", Port: 22, Password: "dummy"}, "")
	clock := time.Duration(0)
	click := func(id string) {
		t.Helper()
		auditLayout(t, n, 1920, 1080)
		clock += time.Second
		n.UI.Update(clock)
		r := auditLayout(t, n, 1920, 1080)[id]
		t.Log(id, n.ActiveDialogID, r)
		auditClick(t, n, r)
		n.UI.Flush()
	}
	click("cf-add-grp")
	click("grp-cancel")
	click("cf-add-grp")
	click("grp-name-input")
	n.UI.TextInput("nested")
	click("grp-save")
	for i := 0; i < 150 && n.ActiveDialogID == "dlg-group"; i++ {
		time.Sleep(5 * time.Millisecond)
		n.UI.Flush()
	}
	click("cf-save")
	awaitForm(t, n)
	d, e := n.App.LoadConnections()
	if e != nil || len(d.Groups) != 1 || len(d.Connections) != 1 {
		t.Fatal("nested save failed", e, n.ActiveDialogID)
	}
	c := d.Connections[0]
	if d.Groups[0].Name != "nested" || connection.GroupID(c) != d.Groups[0].ID || c.Name != "keep" || c.Password != "dummy" || c.Host != "demo.invalid" {
		t.Fatal("draft changed or group not selected")
	}
}

func TestFluidUIStaleEditor(t *testing.T) {
	initial := session.Proxy{ID: "a", Name: "before"}
	changed := initial
	changed.Name = "after"
	other := initial
	other.Pass = "concurrent update"
	records := []session.Proxy{other}
	if settings.ReplaceUnchanged(records, initial, changed, func(p session.Proxy) string { return p.ID }) || records[0] != other {
		t.Fatal("stale overwrite")
	}
}

type unavailableCodec struct {
	auditCodec
	attempted chan struct{}
}

func (c unavailableCodec) Decrypt(string) (string, error) {
	select {
	case c.attempted <- struct{}{}:
	default:
	}
	return "", os.ErrPermission
}

func TestFluidUIReadFailureKeepsDraft(t *testing.T) {
	n := auditUI(t)
	dir := t.TempDir()
	ids, e := store.NewIdentityStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	n.App.Services.(*testServices).ids = ids
	ids.SetPasswordStore(auditCodec{})
	if e = ids.Save(session.IdentityStoreData{Identities: []session.Identity{{ID: "one", Name: "demo", Password: "dummy", AuthType: "password"}}}); e != nil {
		t.Fatal(e)
	}
	path := dir + "/identities.json"
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	st := settings.New(&n.Context)
	st.ShowAddIdentityDialog()
	auditLayout(t, n, 1600, 1000)
	_ = n.UI.Focus("id-new-name")
	n.UI.TextInput("draft")
	attempt := make(chan struct{}, 1)
	ids.SetPasswordStore(unavailableCodec{attempted: attempt})
	btn, _ := n.UI.Lookup("record-save")
	btn.OnEvent(fluidui.Event{Type: fluidui.Click})
	select {
	case <-attempt:
	case <-time.After(3 * time.Second):
		t.Fatal("read error not exercised")
	}
	n.StoreWrite.Lock()
	n.StoreWrite.Unlock()
	n.UI.Flush()
	after, e := os.ReadFile(path)
	if e != nil || string(before) != string(after) || n.ActiveDialogID != "add-identity" {
		t.Fatal("file changed or draft lost")
	}
	ids.SetPasswordStore(auditCodec{})
	btn.OnEvent(fluidui.Event{Type: fluidui.Click})
	for i := 0; i < 500 && n.ActiveDialogID != ""; i++ {
		time.Sleep(5 * time.Millisecond)
		n.UI.Flush()
	}
	if n.ActiveDialogID != "" {
		t.Fatal("retry did not finish")
	}
	data, e := ids.Load()
	if e != nil || len(data.Identities) != 2 || data.Identities[0].Password != "dummy" || data.Identities[1].Name != "draft" {
		t.Fatal("retry did not preserve existing record and draft")
	}
}
