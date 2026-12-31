//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/store"
)

func TestFluidUIHeaderPreferences(t *testing.T) {
	host := newTestHost(t)
	local := store.NewLocalStateStore(t.TempDir())
	host.LocalState = func() *store.LocalStateStore { return local }
	n := newAuditUI(t, host)
	before := n.ActiveTabID
	b := auditLayout(t, n, 1600, 900)
	spacer := b["header-drag-spacer"]
	n.UI.SecondaryPointerDown(spacer.X+4, spacer.Y+12)
	seen := map[string]fluidui.Rect{}
	for _, item := range n.UI.Inspect() {
		if item.Kind == fluidui.MenuRowKind && !item.Hidden {
			seen[item.Text] = item.Bounds
		}
	}
	for _, key := range []string{"settings.panelToggleLayout", "settings.tabCloseButton", "settings.newTabAction", "settings.showTabShortcutHints"} {
		if _, ok := seen[n.T(key)]; !ok {
			t.Fatalf("missing %s in header menu %v, spacer %v", key, seen, spacer)
		}
	}
	auditClick(t, n, seen[n.T("settings.showTabShortcutHints")])
	if n.settingsSaveDone == nil {
		t.Fatal("toggle did not save settings")
	}
	<-n.settingsSaveDone
	saved, err := host.LoadSettings()
	if err != nil || saved.ShowTabShortcutHints == nil || *saved.ShowTabShortcutHints {
		t.Fatalf("hint setting not persisted: %v", err)
	}
	if _, ok := n.UI.Lookup("tab-hint-" + before); ok || n.ActiveTabID != before {
		t.Fatal("hint or active tab incorrect")
	}
	for _, layout := range []string{"split", "right", "split"} {
		n.SetPanelToggleLayout(layout)
		b = auditLayout(t, n, 1600, 900)
		if (b["toggle-left-dock"].X < b["tab-pill-"+before].X) != (layout == "split") {
			t.Fatalf("wrong %s placement", layout)
		}
	}
	<-n.layoutSaveDone
	ls, err := local.Load()
	if err != nil || ls.PanelToggleLayout != "split" {
		t.Fatalf("layout not saved: %s %v", ls.PanelToggleLayout, err)
	}
}

func TestFluidUITabCreationAndDigitSwitch(t *testing.T) {
	n := auditUI(t)
	first := n.activeTab()
	b := auditLayout(t, n, 1600, 900)
	auditClick(t, n, b["header-new-tab"])
	last := n.activeTab()
	if last == first || last.Type != tabTypeStart {
		t.Fatal("plus did not create a new start tab")
	}
	n.activateTab(first.ID)
	if !n.handleGlobalKey(fluidui.KeyN, fluidui.Modifiers{Control: true, Shift: true}) || len(n.tabs) != 3 || n.tabs[1] != n.activeTab() || n.tabs[2] != last {
		t.Fatal("new tab should follow active tab")
	}
	n.Settings.Keyboard = map[string]store.KeyBinding{"tabSwitchModifier": {Alt: true}}
	if n.handleGlobalKey(fluidui.Key1, fluidui.Modifiers{Control: true}) || !n.handleGlobalKey(fluidui.Key3, fluidui.Modifiers{Alt: true}) || n.activeTab() != last {
		t.Fatal("custom digit modifier not respected")
	}
	n.Settings.Keyboard["tabSwitchModifier"] = store.KeyBinding{}
	n.RenderHeader()
	if _, ok := n.UI.Lookup("tab-hint-" + first.ID); ok || n.handleGlobalKey(fluidui.Key1, fluidui.Modifiers{Control: true}) {
		t.Fatal("empty modifier should disable digit switching")
	}
}

func TestFluidUITabHoverAndClose(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		t.Run(side, func(t *testing.T) {
			n := auditUI(t)
			first := n.activeTab()
			n.Settings.TabCloseButton = side
			n.createStartTab()
			other := n.activeTab()
			b := auditLayout(t, n, 1600, 900)
			r := b["tab-pill-"+first.ID]
			if r.W < 143.5 || r.H != 28 {
				t.Fatalf("unexpected tab dimensions: %v", r)
			}
			id := "tab-close-" + first.ID
			if w, ok := n.UI.Lookup(id); !ok || !w.Hidden {
				t.Fatal("close button must be hidden until hover")
			}
			n.UI.PointerMove(r.X+r.W/2, r.Y+12)
			n.UI.Update(time.Millisecond * 16)
			b = auditLayout(t, n, 1600, 900)
			w, _ := n.UI.Lookup(id)
			if w.Hidden || b[id].W != 16 || (b[id].X < b["tab-title-"+first.ID].X) != (side == "left") {
				t.Fatalf("close position %v title %v hover %s hidden %v", b[id], b["tab-title-"+first.ID], n.UI.Hovered(), w.Hidden)
			}
			auditClick(t, n, b[id])
			if !first.Closed || n.activeTab() != other {
				t.Fatal("close affected wrong tab")
			}
			other.locked = true
			n.RenderHeader()
			n.handleGlobalKey(fluidui.KeyW, fluidui.Modifiers{Control: true})
			n.requestTabClose(other.ID)
			if _, ok := n.UI.Lookup("tab-close-" + other.ID); ok || other.Closed {
				t.Fatal("locked tab could be closed")
			}
		})
	}
}

func TestFluidUITabOverflow(t *testing.T) {
	n := auditUI(t)
	first := n.activeTab()
	for i := 1; i < 12; i++ {
		n.createStartTab()
		n.activeTab().Title = fmt.Sprintf("远程会话 #%d", i)
	}
	last := n.activeTab()
	last.Title = "Long example 标题 for verifying that overflowing titles occupy only a single line in the tab strip"
	n.RenderHeader()
	layout := func(width float64) map[string]fluidui.Rect {
		b := auditLayout(t, n, width, 900)
		v := b["header-tab-viewport"]
		r := b["tab-pill-"+n.ActiveTabID]
		if r.X < v.X-.6 || r.X+r.W > v.X+v.W+.6 || b["win-close"].X+b["win-close"].W > width || b["header-new-tab"].X < v.X+v.W-.6 {
			t.Fatalf("width %v viewport %v active %v plus %v right %v", width, v, r, b["header-new-tab"], b["win-close"])
		}
		return b
	}
	b := layout(870)
	title, ok := n.UI.Lookup("tab-title-" + last.ID)
	if !ok || !title.Truncate || title.Text != last.Title || title.Bounds.W > 300.5 {
		t.Fatal("long tab title needs single-line truncation without losing its full value")
	}
	more, _ := n.UI.Lookup("header-tab-more")
	if more.Hidden {
		t.Fatal("missing tab list")
	}
	auditClick(t, n, b["header-tab-more"])
	var row fluidui.Rect
	for _, item := range n.UI.Inspect() {
		if item.Kind == fluidui.MenuRowKind && !item.Hidden && item.Text == first.Title {
			row = item.Bounds
			break
		}
	}
	auditClick(t, n, row)
	if n.activeTab() != first {
		t.Fatal("overflow menu did not activate first tab")
	}
	b = layout(870)
	v := b["header-tab-viewport"]
	n.UI.Wheel(v.X+50, v.Y+10, 150, 0)
	b = auditLayout(t, n, 870, 900)
	if b["tab-pill-"+first.ID].X >= v.X {
		t.Fatal("tab strip did not scroll horizontally")
	}
	n.activateTab(last.ID)
	layout(870)
	layout(700)
	layout(2800)
	if more, _ := n.UI.Lookup("header-tab-more"); !more.Hidden {
		t.Fatal("overflow button persisted when all tabs fit")
	}
}

func TestFluidUITabPointerReorder(t *testing.T) {
	n := auditUI(t)
	first := n.activeTab()
	n.createStartTab()
	second := n.activeTab()
	n.createStartTab()
	last := n.activeTab()
	b := auditLayout(t, n, 1400, 850)
	a, c := b["tab-pill-"+first.ID], b["tab-pill-"+last.ID]
	n.UI.PointerDown(a.X+50, a.Y+14)
	n.UI.PointerMove(c.X+c.W-30, c.Y+14)
	if drag, ok := n.UI.DragState(); !ok || drag.Data != first.ID || !drag.Accepted {
		t.Fatalf("drag failed %+v hover=%s", drag, n.UI.Hovered())
	}
	if mark, ok := n.UI.Lookup("tab-insert-marker"); !ok || mark.Hidden {
		t.Fatal("missing drop position marker")
	}
	n.UI.PointerUp(c.X+c.W-30, c.Y+14)
	if n.tabs[0] != second || n.tabs[2] != first || n.activeTab() != last {
		t.Fatal("wrong order or focus changed")
	}
	b = auditLayout(t, n, 1400, 850)
	a, c = b["tab-pill-"+first.ID], b["tab-pill-"+last.ID]
	n.UI.PointerDown(a.X+50, a.Y+14)
	n.UI.PointerMove(c.X+25, c.Y+14)
	n.UI.CancelDrag()
	n.UI.PointerUp(c.X+25, c.Y+14)
	if n.tabs[2] != first || n.activeTab() != last {
		t.Fatal("cancelled drag changed order or active tab")
	}
	auditClick(t, n, a)
	if n.activeTab() != first {
		t.Fatal("normal click failed after drag")
	}
}

func TestFluidUITabHostInput(t *testing.T) {
	n := auditUI(t)
	host, ok := any(n.UI).(interface{ UniTermMiddleButton(float64, float64, bool) })
	if !ok {
		t.Skip("requires the fluidgo host input adapter")
	}
	for i := 0; i < 7; i++ {
		n.createStartTab()
	}
	first, second := n.tabs[0], n.tabs[1]
	n.activateTab(first.ID)
	b := auditLayout(t, n, 900, 800)
	v := b["header-tab-viewport"]
	n.UI.Wheel(v.X+20, v.Y+10, 0, 60)
	if r, _ := n.UI.Bounds("tab-pill-" + first.ID); r.X >= v.X {
		t.Fatal("vertical wheel did not move tabs")
	}
	a, _ := n.UI.Bounds("tab-pill-" + second.ID)
	host.UniTermMiddleButton(a.X+32, a.Y+10, true)
	host.UniTermMiddleButton(a.X+32, a.Y+70, false)
	if second.Closed {
		t.Fatal("release outside the pressed tab closed it")
	}
	host.UniTermMiddleButton(a.X+32, a.Y+10, true)
	host.UniTermMiddleButton(a.X+32, a.Y+10, false)
	if !second.Closed || n.activeTab() != first {
		t.Fatal("middle-click did not close the correct background tab")
	}
}
