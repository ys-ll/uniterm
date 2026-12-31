//go:build fluidui && fluidpreview && !server && !android

package main

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/backend/session"
)

func TestFluidUIOverviewDefaults(t *testing.T) {
	n := auditUI(t)
	if n.dockShown() || n.bottomActiveView != panelMonitor {
		t.Fatal("monitor not default")
	}
	if runtime.GOOS == "darwin" && n.view.FontSmoothing != fluidui.FontSmoothingMacOS {
		t.Fatal("mac smoothing")
	}
	if !slices.Equal(n.view.MonoFontData, terminalMono) || len(terminalMono) < 1024 {
		t.Fatal("terminal face")
	}
	for _, test := range []struct {
		s      string
		labels []int
	}{
		{"one\r\n\x1b[33mtwo\x1b[0m\r\n\r\nthree\r\n# ", []int{1, 2, 0, 3, 4}},
		{"123456789\n \n# ", []int{1, 0, 0, 2}},
		{"old\x1b[2J\x1b[H# ", []int{1}},
	} {
		g := newTerminalRows(8, 24, 5000)
		g.write([]byte(test.s))
		if got := g.labels; !slices.Equal(got, test.labels) {
			t.Fatal(got, test.labels)
		}
	}
}

func TestFluidUIWheelGeometry(t *testing.T) {
	n := auditUI(t)
	tab := &uiTab{ID: "short", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "ssh"}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	var elapsed time.Duration
	layout := func(h float64) {
		for range 3 {
			n.ui.Flush()
			auditLayout(t, n, 1600, h)
			elapsed += time.Millisecond * 16
			n.ui.Update(elapsed)
		}
	}
	layout(1080)
	if !n.dockShown() {
		t.Fatal("missing ssh dock")
	}
	tc.writeOutput([]byte("one\r\ntwo\r\n# "))
	for _, h := range []float64{580, 980, 650} {
		layout(h)
		w := tc.term.Root()
		b := auditLayout(t, n, 1600, h)[w.ID]
		for _, dy := range []float64{240, -120} {
			n.ui.HandleScroll(fluidui.ScrollInput{X: b.X + b.W/2, Y: b.Y + b.H/2, DeltaY: dy, Precise: true})
			layout(h)
			if w.ContentHeight > w.Bounds.H || w.ScrollY != 0 {
				t.Fatal("blank scroll", h, w.ContentHeight, w.Bounds, w.ScrollY)
			}
		}
	}
	tc.writeOutput([]byte(strings.Repeat("history\r\n", 120)))
	layout(650)
	w := tc.term.Root()
	before := w.ScrollY
	n.ui.CancelScroll()
	b := auditLayout(t, n, 1600, 650)[w.ID]
	handled := n.ui.HandleScroll(fluidui.ScrollInput{X: b.X + b.W/2, Y: b.Y + b.H/2, DeltaY: -180, Precise: true})
	t.Log(handled, b, w.ScrollY)
	layout(650)
	t.Log("scrollback", before, w.ScrollY)
	if before <= 0 || w.ScrollY >= before {
		t.Fatal("history no longer scrollable")
	}
	tc.clearBuffer()
	layout(650)
	if w.ScrollY != 0 {
		t.Fatal("clear did not reset offset")
	}
	n.toggleBottomDock()
	layout(650)
	if n.dockShown() {
		t.Fatal("close failed")
	}
	n.toggleBottomDock()
	layout(650)
	if !n.dockShown() {
		t.Fatal("reopen failed")
	}
}
