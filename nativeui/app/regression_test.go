//go:build fluidui && !server && !android

package app

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/backend/store"
	chat "github.com/ys-ll/uniterm/nativeui/components/ai"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func TestFluidUIConnectionRightClick(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	c := session.ConnectionConfig{ID: "one", Type: "ssh", Name: "server"}
	for id, e := range map[string]fluidui.Element{
		"sb-context-test-one":   n.panels.BuildConnectionRow(c, "test-", false, true),
		"start-context-all-one": n.home.CardsGrid("all", []session.ConnectionConfig{c}, nil),
	} {
		t.Run(id, func(t *testing.T) {
			ui := fluidui.NewUI()
			if err := ui.AddTree(fluidui.FlexColumn(e).ID("root").Fill()); err != nil {
				t.Fatal(err)
			}
			if err := ui.Layout(fluidui.Rect{W: 720, H: 620}); err != nil {
				t.Fatal(err)
			}
			w, ok := ui.Lookup(id)
			if !ok {
				t.Fatal("missing menu")
			}
			for _, i := range ui.Inspect() {
				if i.ID == id {
					if i.Bounds.W < 150 || i.Bounds.H < 40 {
						t.Fatalf("hit area %+v", i.Bounds)
					}
					ui.SecondaryPointerDown(i.Bounds.X+60, i.Bounds.Y+18)
				}
			}
			rows := 0
			for _, i := range ui.Inspect() {
				if i.Kind == fluidui.MenuRowKind && !i.Hidden && i.Text != "" {
					rows++
				}
			}
			if rows < 7 || len(n.tabs) != 1 || n.panels.SelectedConnID != "" {
				t.Fatalf("right-click: rows=%d options=%d tabs=%d", rows, len(w.Options), len(n.tabs))
			}
		})
	}
}

func TestFluidUIConnectionActions(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	c := session.ConnectionConfig{ID: "a", Name: "demo", Type: "ssh", Password: "test-only"}
	menu := n.panels.ConnectionMenu(c, false)
	for action, id := range map[string]string{"edit": "dlg-conn-form", "rename": "connection-rename", "delete": "native-confirm", "group": "dlg-group"} {
		menu.OnAction(action)
		if n.ActiveDialogID != id {
			t.Fatalf("%s: got %q", action, n.ActiveDialogID)
		}
		if _, ok := view.UI.Lookup(id); !ok {
			t.Fatalf("dialog not mounted: %s", id)
		}
		if action == "edit" {
			w, ok := view.UI.Lookup("cf-pass")
			if !ok || !w.Password {
				t.Fatal("unmasked password")
			}
			for _, w := range view.UI.Inspect() {
				if w.Text == c.Password {
					t.Fatal("password exposed in inspection")
				}
			}
		}
		n.CloseModal()
	}
	c.FileTransferProto = "none"
	for _, v := range n.panels.ConnectionMenu(c, false).Options {
		if v.Value == "sftp" {
			t.Fatal("disabled file transfer")
		}
	}
	c.Type = "rdp"
	for _, v := range n.panels.ConnectionMenu(c, false).Options {
		if v.Value == "workspaces" {
			t.Fatal("non-terminal workspace")
		}
	}
}

func TestFluidUIConnectionMenuRemount(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	n.Connections = []session.ConnectionConfig{{ID: "a", Name: "demo", Type: "ssh"}}
	n.panels.Favorites["a"] = true
	for i := 0; i < 10; i++ {
		n.RenderSidebar()
		n.RenderActiveTab()
		if err := view.UI.Layout(fluidui.Rect{W: 1600, H: 960}); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, w := range view.UI.Inspect() {
			if w.ID != "sb-context-fav-a" {
				continue
			}
			found = true
			view.UI.SecondaryPointerDown(w.Bounds.X+32, w.Bounds.Y+20)
			shown := false
			for _, item := range view.UI.Inspect() {
				if item.Kind == fluidui.MenuRowKind && !item.Hidden && item.Text == n.T("sidebar.edit") {
					view.UI.PointerDown(item.Bounds.X+18, item.Bounds.Y+item.Bounds.H/2)
					view.UI.PointerUp(item.Bounds.X+18, item.Bounds.Y+item.Bounds.H/2)
					shown = true
					break
				}
			}
			if !shown || n.ActiveDialogID != "dlg-conn-form" {
				t.Fatalf("pass %d: edit visible=%v dialog=%q, row=%+v", i, shown, n.ActiveDialogID, w.Bounds)
			}
			n.CloseModal()
			break
		}
		if !found {
			t.Fatal("favorites row missing")
		}
	}
}

func TestFluidUIAIRequestIsolation(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{}, false)
	a := n.aiCtrl
	a.RequestID = "new"
	a.Streaming = true
	a.Messages = []chat.Message{{Role: "assistant"}}
	a.HandleToken([]any{aiTokenEvent{RequestID: "old", Text: "old"}})
	a.Finish("old", "old", nil)
	if !a.Streaming || a.Messages[0].Content != "" {
		t.Fatal("stale response changed current chat")
	}
	a.HandleToken([]any{aiTokenEvent{RequestID: "new", Text: "a"}})
	a.HandleToken([]any{map[string]any{"requestId": "new", "text": "b"}})
	a.Finish("new", "ignored", nil)
	if a.Streaming || a.Messages[0].Content != "ab" {
		t.Fatal("stream assembly")
	}
	a.Messages = nil
	a.Finish("new", "old", nil)
}

func TestFluidUIFallback(t *testing.T) {
	for _, kind := range []string{"workspace", "future"} {
		if !needsCompatibilityWindow(kind) {
			t.Fatal(kind)
		}
	}
	for _, kind := range []string{"ssh", "local", "sftp", "k8s", "monitor", "rdp", "vnc", "spice", "x11-desktop", "local-file", "scp", "tcp", "valkey", "opensearch"} {
		if needsCompatibilityWindow(kind) {
			t.Fatal(kind)
		}
	}
}

func TestFluidUITerminalBatchAndRemount(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "en"}, false)
	v, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	start := n.ActiveTabID
	tab := &uiTab{Tab: workspace.Tab{ID: "test-term", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "local"}}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	n.terminalIDs.Store("s", &terminalBatch{})
	n.terminalBySess["s"] = tc
	if n.routeEvent("session:data", []any{map[string]any{"id": "vue", "data": "skip"}}) {
		t.Fatal("Vue output intercepted")
	}
	send := func(s string) {
		if !n.routeEvent("session:data", []any{map[string]any{"id": "s", "data": s}}) {
			t.Fatal("native event escaped")
		}
	}
	for i := 0; i < 1000; i++ {
		send("ab")
	}
	v.UI.Flush()
	if !tc.Mounted || !bytes.Equal(tc.ReplayBuf.Bytes(), bytes.Repeat([]byte("ab"), 1000)) {
		t.Fatal("lost or duplicated output")
	}
	n.activateTab(start)
	send("tail")
	v.UI.Flush()
	n.activateTab(tab.ID)
	v.UI.Flush()
	if !tc.Mounted || !bytes.HasSuffix(tc.ReplayBuf.Bytes(), []byte("abtail")) {
		t.Fatal("remount lost terminal history")
	}
	send("late")
	delete(n.terminalBySess, "s")
	tc.Tab.Closed = true
	v.UI.Flush()
	if bytes.HasSuffix(tc.ReplayBuf.Bytes(), []byte("late")) {
		t.Fatal("event delivered after close")
	}
}

func TestFluidUIFastSession(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{}, false)
	v, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	tab := &uiTab{Tab: workspace.Tab{ID: "file-tab", Status: session.StatusConnecting}}
	if !n.attachSession(tab, &session.SessionInfo{ID: "fast", Status: session.StatusConnected}) {
		t.Fatal("attach rejected")
	}
	v.UI.Flush()
	if tab.Status != session.StatusConnected || n.sessionToTab["fast"] != tab {
		t.Fatal("missing early connection status")
	}
	tab.Closed = true
	if n.attachSession(tab, &session.SessionInfo{ID: "late"}) || n.sessionToTab["late"] != nil {
		t.Fatal("late attachment")
	}
}

func TestFluidUIFullInventory(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	for i := 0; i < 9; i++ {
		id := fmt.Sprintf("folder%d", i)
		n.Groups = append(n.Groups, session.ConnectionGroup{ID: id, Name: id})
	}
	for i := 0; i < 44; i++ {
		c := session.ConnectionConfig{ID: fmt.Sprintf("c%d", i), Name: "demo", Type: "ssh"}
		if i < 34 {
			c.GroupId = &n.Groups[i%9].ID
		}
		if i == 43 {
			missing := "missing"
			c.GroupId = &missing
		}
		n.Connections = append(n.Connections, c)
	}
	n.panels.Favorites["c0"] = true
	n.panels.Recents = []string{"c1", "c1", "c2"}
	for _, panel := range []struct {
		id, last string
		body     fluidui.Element
	}{
		{"sb-conn-scroll", "sb-context-ung-c43", n.panels.BuildConnectionsPanel()},
		{"start-page-scroll", "start-context-all-c43", n.home.Build(&workspace.Tab{})},
	} {
		ui := fluidui.NewUI()
		if err := ui.AddTree(panel.body); err != nil {
			t.Fatal(err)
		}
		for _, width := range []float64{680, 1194} {
			layout := func() {
				if err := ui.Layout(fluidui.Rect{W: width, H: 520}); err != nil {
					t.Fatal(err)
				}
			}
			layout()
			count, folders := 0, 0
			for _, w := range ui.Inspect() {
				if strings.HasPrefix(w.ID, "group-context-") || strings.HasPrefix(w.ID, "start-grp-folder") {
					folders++
				}
				if strings.HasPrefix(w.ID, "sb-context-grp-") || strings.HasPrefix(w.ID, "sb-context-ung-") || strings.HasPrefix(w.ID, "start-context-all-") {
					count++
					wantHeight := 63 * n.uiScale()
					if strings.HasPrefix(w.ID, "sb-context-") {
						wantHeight = n.Metrics().Px(46)
					}
					if w.Bounds.X < 0 || w.Bounds.X+w.Bounds.W > width+1 || w.Bounds.H < wantHeight-1 || w.Bounds.H > wantHeight+1 {
						t.Fatalf("%s width %v bounds %+v", w.ID, width, w.Bounds)
					}
				}
			}
			if count != 44 || folders != 9 {
				t.Fatalf("%s: %d connections %d groups", panel.id, count, folders)
			}
			if err := ui.ScrollTo(panel.id, 0, 100000); err != nil {
				t.Fatal(err)
			}
			layout()
			for _, w := range ui.Inspect() {
				if w.ID == panel.last && (w.Bounds.Y < 0 || w.Bounds.Y+w.Bounds.H > 521) {
					t.Fatalf("%s inaccessible after scroll: %+v", w.ID, w.Bounds)
				}
			}
		}
	}
	n.panels.SidebarSearch = "folder2"
	ui := fluidui.NewUI()
	if err := ui.AddTree(n.panels.BuildConnectionsPanel()); err != nil {
		t.Fatal(err)
	}
	if _, ok := ui.Lookup("sb-context-grp-c29"); !ok {
		t.Fatal("folder search lost a member")
	}
	ui = fluidui.NewUI()
	if err := ui.AddTree(n.home.Build(&workspace.Tab{StartGroupID: "__ungrouped__"})); err != nil {
		t.Fatal(err)
	}
	if _, ok := ui.Lookup("start-context-grp-c43"); !ok {
		t.Fatal("orphan not reachable")
	}
}

func TestFluidUITabRightClick(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	tab := &uiTab{Tab: workspace.Tab{ID: "mock", Title: "Example", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "ssh"}, SessionID: "session", Status: session.StatusConnected}}
	tab.termCtrl = newUITerminalTab(n, tab)
	tab.termCtrl.SessionID = tab.SessionID
	n.tabs = append(n.tabs, tab)
	before := n.ActiveTabID
	n.RenderHeader()
	ui := view.UI
	if err = ui.Layout(fluidui.Rect{W: 1600, H: 960}); err != nil {
		t.Fatal(err)
	}
	w, ok := ui.Lookup("tab-context-mock")
	if !ok || w.Bounds.W < 80 {
		t.Fatalf("tab missing or undersized: %v", ok)
	}
	for _, i := range ui.Inspect() {
		if i.ID == w.ID {
			ui.SecondaryPointerDown(i.Bounds.X+26, i.Bounds.Y+16)
			break
		}
	}
	seen := map[string]bool{}
	for _, i := range ui.Inspect() {
		if i.Kind == fluidui.MenuRowKind && !i.Hidden {
			seen[i.Text] = true
		}
	}
	for _, key := range []string{"tab.duplicate", "tab.duplicateChannel", "tab.duplicateAndSplit", "terminal.searchText", "session.logRecordMenu", "terminal.transfer", "sidebar.connectMonitor", "tab.closeRight"} {
		if !seen[n.T(key)] {
			t.Fatalf("missing %s in %v", key, seen)
		}
	}
	if before != n.ActiveTabID || tab.Closed || len(n.tabs) != 2 {
		t.Fatal("right click mutated session")
	}
}

func TestFluidUIStartFolds(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	n.Connections = []session.ConnectionConfig{{ID: "one", Name: "demo", Type: "database", DBType: "mysql"}}
	n.panels.Recents = []string{"one"}
	view, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	ui := view.UI
	for _, id := range []string{"recent", "all", "recent", "all"} {
		if err := ui.Layout(fluidui.Rect{W: 2100, H: 1000}); err != nil {
			t.Fatal(err)
		}
		w, ok := ui.Lookup("start-fold-" + id)
		if !ok {
			t.Fatal(id)
		}
		for _, i := range ui.Inspect() {
			if i.ID == w.ID {
				x, y := i.Bounds.X+5, i.Bounds.Y+8
				ui.PointerDown(x, y)
				ui.PointerUp(x, y)
				break
			}
		}
		for _, section := range []string{"recent", "all"} {
			_, exists := ui.Lookup("start-context-" + section + "-one")
			folded := n.activeTab().FoldAll
			if section == "recent" {
				folded = n.activeTab().FoldRecent
			}
			if exists == folded {
				t.Fatalf("%s fold inconsistent", section)
			}
		}
		if id == "recent" && n.activeTab().FoldAll == n.activeTab().FoldRecent {
			t.Fatal("fold not toggled")
		}
	}
	if !sidebar.MatchesConnection(n.Connections[0], nil, "", "database:mysql") || sidebar.MatchesConnection(n.Connections[0], nil, "", "database:postgres") {
		t.Fatal("database subtype filter")
	}
	for _, id := range []string{"start-type-filter", "sb-type-filter", "header-main-menu", "ai-link-terminal", "ai-review-policy", "start-add-group"} {
		if _, ok := ui.Lookup(id); !ok {
			t.Fatal(id)
		}
	}
}

func TestFluidUITerminalReview(t *testing.T) {
	n := newNativeUI(nil, newTestHost(t), store.AppSettings{Language: "zh-CN"}, false)
	v, err := n.buildView()
	if err != nil {
		t.Fatal(err)
	}
	ai := n.aiCtrl
	tab := &uiTab{Tab: workspace.Tab{ID: "demo", Type: tabTypeTerminal, Title: "test", Conn: &session.ConnectionConfig{Type: "ssh"}, Status: session.StatusConnected, SessionID: "first"}}
	tab.termCtrl = newUITerminalTab(n, tab)
	tab.termCtrl.SessionID = "first"
	n.tabs = append(n.tabs, tab)
	ai.Linked["first"] = true
	msg := chat.Message{Role: "assistant", Content: "```bash\npwd\n```", Targets: map[string]bool{"first": true}}
	ai.Messages = []chat.Message{msg}
	n.RenderRightDock()
	if _, ok := v.UI.Lookup("ai-exec-0-0-first"); !ok {
		t.Fatal("linked terminal missing")
	}
	ai.RequestCommand("first", "pwd")
	if n.ActiveDialogID != "ai-command-review" {
		t.Fatal("missing review")
	}
	n.CloseModal()
	tab.SessionID = "second"
	tab.termCtrl.SessionID = "second"
	ai.Linked["second"] = true
	if len(ai.Actions(0, msg)) != 0 {
		t.Fatal("replayed to new session")
	}
	for _, bad := range []string{"pwd", "```bash\npwd\nls\n```", "```bash\npwd\x1b[A\n```", "```bash\npwd"} {
		if len(chat.ShellSuggestions(bad)) != 0 {
			t.Fatal("unsafe suggestion accepted")
		}
	}
}
