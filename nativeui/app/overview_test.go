//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/assets/fonts"
	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/components/sidebar"
	"github.com/ys-ll/uniterm/nativeui/components/terminal"
	"github.com/ys-ll/uniterm/nativeui/workspace"
)

func TestFluidUIOverviewDefaults(t *testing.T) {
	n := auditUI(t)
	if n.dockShown() || n.BottomActiveView != sidebar.PanelMonitor {
		t.Fatal("monitor not default")
	}
	if runtime.GOOS == "darwin" && n.view.FontSmoothing != fluidui.FontSmoothingMacOS {
		t.Fatal("mac smoothing")
	}
	if !slices.Equal(n.view.MonoFontData, fonts.TerminalMono) || len(fonts.TerminalMono) < 1024 {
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
		g := terminal.NewRows(8, 24, 5000)
		g.WriteChunk([]byte(test.s))
		if got := g.Labels(); !slices.Equal(got, test.labels) {
			t.Fatal(got, test.labels)
		}
	}
}

func TestFluidUIWheelGeometry(t *testing.T) {
	n := auditUI(t)
	tab := &uiTab{Tab: workspace.Tab{ID: "short", Type: tabTypeTerminal, Conn: &session.ConnectionConfig{Type: "ssh"}}}
	tc := newUITerminalTab(n, tab)
	tab.termCtrl = tc
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	var elapsed time.Duration
	layout := func(h float64) {
		for range 3 {
			n.UI.Flush()
			auditLayout(t, n, 1600, h)
			elapsed += time.Millisecond * 16
			n.UI.Update(elapsed)
		}
	}
	layout(1080)
	if !n.dockShown() {
		t.Fatal("missing ssh dock")
	}
	tc.WriteOutput([]byte("one\r\ntwo\r\n# "))
	for _, h := range []float64{580, 980, 650} {
		layout(h)
		w := tc.Term.Root()
		b := auditLayout(t, n, 1600, h)[w.ID]
		for _, dy := range []float64{240, -120} {
			n.UI.HandleScroll(fluidui.ScrollInput{X: b.X + b.W/2, Y: b.Y + b.H/2, DeltaY: dy, Precise: true})
			layout(h)
			if w.ContentHeight > w.Bounds.H || w.ScrollY != 0 {
				t.Fatal("blank scroll", h, w.ContentHeight, w.Bounds, w.ScrollY)
			}
		}
	}
	tc.WriteOutput([]byte(strings.Repeat("history\r\n", 120)))
	layout(650)
	w := tc.Term.Root()
	before := w.ScrollY
	n.UI.CancelScroll()
	b := auditLayout(t, n, 1600, 650)[w.ID]
	handled := n.UI.HandleScroll(fluidui.ScrollInput{X: b.X + b.W/2, Y: b.Y + b.H/2, DeltaY: -180, Precise: true})
	t.Log(handled, b, w.ScrollY)
	layout(650)
	t.Log("scrollback", before, w.ScrollY)
	if before <= 0 || w.ScrollY >= before {
		t.Fatal("history no longer scrollable")
	}
	tc.ClearBuffer()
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
