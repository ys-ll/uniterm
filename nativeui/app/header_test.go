//go:build fluidui && fluidpreview && !server && !android

package app

import (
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
