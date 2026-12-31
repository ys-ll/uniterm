//go:build fluidui && fluidpreview && !server && !android

package main

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ys-ll/uniterm/backend/session"
)

func TestFluidUIRetainedScrollback(t *testing.T) {
	n := auditUI(t)
	enabled := true
	n.settings.Terminal.ShowLineNumbers = &enabled
	n.settings.Terminal.MaxHistoryLines = 2500
	n.settings.Terminal.FontSize = 14
	home := n.activeTabID
	tab := &uiTab{Type: tabTypeTerminal, ID: "large", Conn: &session.ConnectionConfig{Type: "local"}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	var now time.Duration
	settle := func() {
		for range 3 {
			n.ui.Flush()
			auditLayout(t, n, 1920, 1080)
			now += 16 * time.Millisecond
			n.ui.Update(now)
		}
	}
	n.activateTab(tab.ID)
	settle()
	tc.writeOutput([]byte(strings.Repeat(strings.Repeat("x", 80)+"\r\n", 2100)))
	settle()
	original := tc.term
	root := original.Root()
	if tc.gutter.last != 2100 || root.ScrollY <= 0 {
		t.Fatal("fixture geometry", tc.gutter.last, root.ScrollY)
	}
	if err := n.ui.ScrollTo(root.ID, 0, 300); err != nil {
		t.Fatal(err)
	}
	settle()
	n.activateTab(home)
	settle()
	if n.ui.Visible(root.ID) || n.ui.Focused() == root.ID {
		t.Fatal("inactive input visible or focused")
	}
	tc.writeOutput([]byte("background\r\n"))
	n.activateTab(tab.ID)
	settle()
	t.Log("line", tc.gutter.last, "offset", tc.term.Root().ScrollY)
	if tc.gutter.last != 2101 || tc.term != original || root.ScrollY != 300 || !n.ui.Visible(root.ID) {
		t.Fatal("scrollback or viewport lost on return")
	}
	for _, on := range []bool{true, false} {
		tc.searchOpen = on
		enabled = !on
		n.renderActiveTab()
		settle()
		if n.ui.Visible("term-search-input-"+tab.ID) != on || n.ui.Visible("term-gutter-"+tab.ID) != enabled || tc.term != original || tc.gutter.last != 2101 || root.ScrollY != 300 {
			t.Fatal("search/gutter toggles", on, root.ScrollY, tc.gutter.last)
		}
	}
	t.Log("font", tc.cellFont, "height", tc.cellHeight, "rows", tc.rows)
	if os.Getenv("UNITERM_COMPACT_TEST") == "1" {
		// A trailing CRLF leaves an additional empty cursor row.
		if tc.cellHeight != 16 || root.ContentHeight != 16+16*(2101+1) {
			t.Fatal("compact geometry", tc.cellHeight, root.ContentHeight)
		}
		for _, z := range []float64{2, 0} {
			tc.zoom = z
			n.renderActiveTab()
			settle()
			if tc.term != original || tc.gutter.last != 2101 || math.Abs(root.ScrollY/tc.cellHeight-300.0/16) > 0.1 || tc.cellFont != 14+z {
				t.Fatal("zoom lost history", tc.cellFont, tc.gutter.last, root.ScrollY)
			}
		}
	}
	for _, state := range []bool{true, false} {
		tc.loggingEnabled = state
		tc.syncLogMenu()
		w, ok := n.ui.Lookup("term-ctx-" + tab.ID)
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
	tc.writeOutput([]byte("\x1b[?1049hfull screen"))
	for range 3 {
		n.activateTab(home)
		settle()
		n.activateTab(tab.ID)
		settle()
	}
	tc.writeOutput([]byte("\x1b[?1049lback"))
	if tc.gutter.last != 2102 || tc.gutter.alternate {
		t.Fatal("alternate state lost")
	}
	n.activateTab(home)
	settle()
	n.closeTab(tab.ID)
	settle()
	if _, ok := n.ui.Lookup(root.ID); ok {
		t.Fatal("terminal retained after close")
	}
}
