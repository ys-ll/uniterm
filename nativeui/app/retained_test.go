//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func TestFluidUIRetainedScrollback(t *testing.T) {
	n := auditUI(t)
	enabled := true
	n.Settings.Terminal.ShowLineNumbers = &enabled
	n.Settings.Terminal.MaxHistoryLines = 2500
	n.Settings.Terminal.FontSize = 14
	home := n.ActiveTabID
	tab := &uiTab{Tab: workspace.Tab{Type: tabTypeTerminal, ID: "large", Conn: &session.ConnectionConfig{Type: "local"}}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	var now time.Duration
	settle := func() {
		for range 3 {
			n.UI.Flush()
			auditLayout(t, n, 1920, 1080)
			now += 16 * time.Millisecond
			n.UI.Update(now)
		}
	}
	n.activateTab(tab.ID)
	settle()
	tc.WriteOutput([]byte(strings.Repeat(strings.Repeat("x", 80)+"\r\n", 2100)))
	settle()
	original := tc.Term
	root := original.Root()
	if tc.Gutter.Last() != 2100 || root.ScrollY <= 0 {
		t.Fatal("fixture geometry", tc.Gutter.Last(), root.ScrollY)
	}
	if err := n.UI.ScrollTo(root.ID, 0, 300); err != nil {
		t.Fatal(err)
	}
	settle()
	n.activateTab(home)
	settle()
	if n.UI.Visible(root.ID) || n.UI.Focused() == root.ID {
		t.Fatal("inactive input visible or focused")
	}
	tc.WriteOutput([]byte("background\r\n"))
	n.activateTab(tab.ID)
	settle()
	t.Log("line", tc.Gutter.Last(), "offset", tc.Term.Root().ScrollY)
	if tc.Gutter.Last() != 2101 || tc.Term != original || root.ScrollY != 300 || !n.UI.Visible(root.ID) {
		t.Fatal("scrollback or viewport lost on return")
	}
	for _, on := range []bool{true, false} {
		tc.SearchOpen = on
		enabled = !on
		n.RenderActiveTab()
		settle()
		if n.UI.Visible("term-search-input-"+tab.ID) != on || n.UI.Visible("term-gutter-"+tab.ID) != enabled || tc.Term != original || tc.Gutter.Last() != 2101 || root.ScrollY != 300 {
			t.Fatal("search/gutter toggles", on, root.ScrollY, tc.Gutter.Last())
		}
	}
	t.Log("font", tc.CellFont, "height", tc.CellHeight, "rows", tc.Rows)
	if os.Getenv("UNITERM_COMPACT_TEST") == "1" {
		// A trailing CRLF leaves an additional empty cursor row.
		if tc.CellHeight != 16 || root.ContentHeight != 16+16*(2101+1) {
			t.Fatal("compact geometry", tc.CellHeight, root.ContentHeight)
		}
		for _, z := range []float64{2, 0} {
			tc.Zoom = z
			n.RenderActiveTab()
			settle()
			if tc.Term != original || tc.Gutter.Last() != 2101 || math.Abs(root.ScrollY/tc.CellHeight-300.0/16) > 0.1 || tc.CellFont != 14+z {
				t.Fatal("zoom lost history", tc.CellFont, tc.Gutter.Last(), root.ScrollY)
			}
		}
	}
	for _, state := range []bool{true, false} {
		tc.LoggingEnabled = state
		tc.SyncLogMenu()
		w, ok := n.UI.Lookup("term-ctx-" + tab.ID)
		if !ok {
			t.Fatal("context menu missing")
		}
		found := false
		for _, item := range w.Options {
			if item.Value == "log" {
				found = item.Checked == state
			}
		}
		if !found {
			t.Fatal("stale logging checkmark")
		}
	}
	tc.WriteOutput([]byte("\x1b[?1049hfull screen"))
	for range 3 {
		n.activateTab(home)
		settle()
		n.activateTab(tab.ID)
		settle()
	}
	tc.WriteOutput([]byte("\x1b[?1049lback"))
	if tc.Gutter.Last() != 2102 || tc.Gutter.Alternate() {
		t.Fatal("alternate state lost")
	}
	n.activateTab(home)
	settle()
	n.closeTab(tab.ID)
	settle()
	if _, ok := n.UI.Lookup(root.ID); ok {
		t.Fatal("terminal retained after close")
	}
}

func TestFluidUITimestampOnlyGutter(t *testing.T) {
	n := auditUI(t)
	tab := &uiTab{Tab: workspace.Tab{Type: tabTypeTerminal, ID: "gutter", Conn: &session.ConnectionConfig{Type: "local"}}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.insertAfterActive(tab)
	tc.WriteOutput([]byte("before mounting"))
	n.activateTab(tab.ID)
	n.UI.Flush()
	auditLayout(t, n, 1400, 820)
	original := tc.Term
	on := true
	n.Settings.Terminal.ShowTimestamps = &on
	var prev float64
	for _, format := range []string{"HH:mm:ss", "HH:mm:ss.SSS", "YYYY-MM-DD HH:mm:ss"} {
		n.Settings.Terminal.TimestampFormat = format
		n.RenderActiveTab()
		r := auditLayout(t, n, 1400, 820)["term-gutter-"+tab.ID]
		if !n.UI.Visible("term-gutter-"+tab.ID) || r.W <= prev || tc.Term != original || tc.Gutter.Last() != 1 {
			t.Fatalf("timestamp-only format %s, width %v, previous %v", format, r.W, prev)
		}
		prev = r.W
	}
	n.Settings.Terminal.ShowLineNumbers = &on
	n.RenderActiveTab()
	if b := auditLayout(t, n, 1400, 820)["term-gutter-"+tab.ID]; b.W <= prev {
		t.Fatal("both columns must fit")
	}
	on = false
	n.RenderActiveTab()
	if n.UI.Visible("term-gutter-"+tab.ID) || tc.Term != original {
		t.Fatal("hiding gutter must keep terminal")
	}
}
