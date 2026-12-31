//go:build fluidui && fluidpreview && !server && !android

package app

import (
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/workspace"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

func TestFluidUIInterfaceScale(t *testing.T) {
	n := auditUI(t)
	renderer, err := fluidui.NewRenderer(1920, 1080, 1, n.view.Theme)
	if err == nil {
		defer renderer.Close()
		renderer.Font = "PingFang SC"
		if runtime.GOOS == "windows" {
			renderer.Font = "Segoe UI"
		}
		n.UI.SetRendererMeasurer(renderer)
	} else if runtime.GOOS == "windows" && strings.Contains(err.Error(), "libcairo-2.dll") {
		// The GPU desktop does not ship the optional Cairo offscreen DLL.
		// Measure the installed UI font directly for the layout assertions.
		n.UI.MeasureWidget = fontMeasurer(t, n.view.FontData)
	} else {
		t.Fatal(err)
	}
	n.openSettingsSection("general")
	for _, px := range []int{14, 18, 10, 16, 14} {
		n.Settings.UiFontSize = &px
		n.RenderSidebar()
		n.RenderActiveTab()
		r := auditLayout(t, n, 1920, 1080)
		check := func(id string, base float64) {
			t.Helper()
			w, ok := n.UI.Lookup(id)
			if !ok || math.Abs(w.Size-base*float64(px)/14) > 0.001 || r[id].H <= 0 {
				t.Fatalf("size %d, id %s, found=%t bounds=%v", px, id, ok, r[id])
			}
		}
		check("set-label-general", 14)
		count := 0
		for id, b := range r {
			if !strings.HasPrefix(id, "sb-item-") {
				continue
			}
			key := strings.TrimPrefix(id, "sb-item-")
			check("sb-name-"+key, 14)
			check("sb-sub-"+key, 14.0*11/12)
			sub := r["sb-sub-"+key]
			if sub.Y+sub.H > b.Y+b.H+1 {
				t.Fatalf("subtitle clipped at %d: %v %v", px, sub, b)
			}
			count++
		}
		if count == 0 {
			t.Fatal("no connection labels")
		}
		t.Log("font px", px, "sidebar rows", count)
	}
	el := fluidui.NewCustom(func(*fluidui.Renderer, fluidui.Rect) {})
	before := el.Widget.Size
	components.ScaleText([]fluidui.Element{el}, 1.2)
	if el.Widget.Size != before {
		t.Fatal("custom terminal glyphs scaled")
	}
}

func TestFluidUINarrowSidebar(t *testing.T) {
	n := auditUI(t)
	n.SidebarWidth = 200
	px := 18
	n.Settings.UiFontSize = &px
	tab := &uiTab{Tab: workspace.Tab{ID: "narrow", Type: tabTypeTerminal, Conn: &n.Connections[0]}}
	tab.termCtrl = newUITerminalTab(n, tab)
	n.tabs = append(n.tabs, tab)
	n.activateTab(tab.ID)
	r := auditLayout(t, n, 1600, 900)
	strip := r["left-dock-strip"]
	count := 0
	for id, b := range r {
		if id != "left-dock-collapse" && !strings.HasPrefix(id, "left-strip-") {
			continue
		}
		if b.W < 18 || b.X < strip.X || b.X+b.W > strip.X+strip.W+1 {
			t.Fatal("outside strip", id, b, strip)
		}
		count++
	}
	if count != 7 {
		t.Fatal(count)
	}
	auditClick(t, n, r["left-dock-collapse"])
	if n.SidebarVisible {
		t.Fatal("close was clipped")
	}
	t.Log("six actions and close inside", strip)
}

func fontMeasurer(t *testing.T, data []byte) func(*fluidui.Widget) (float64, float64) {
	t.Helper()
	faceData, err := opentype.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	cache := map[float64]font.Face{}
	t.Cleanup(func() {
		for _, face := range cache {
			_ = face.Close()
		}
	})
	return func(w *fluidui.Widget) (float64, float64) {
		size := w.Size
		if size == 0 {
			size = 12
		}
		face := cache[size]
		if face == nil {
			var err error
			face, err = opentype.NewFace(faceData, &opentype.FaceOptions{Size: size, DPI: 72})
			if err != nil {
				t.Fatal(err)
			}
			cache[size] = face
		}
		return float64(font.MeasureString(face, w.Text).Ceil()), float64(face.Metrics().Height.Ceil())
	}
}

// Sizes here are CSS pixels at the WebView baseline. DPI belongs to the renderer.
func TestFluidUIWebViewButtonSizes(t *testing.T) {
	n := auditUI(t)
	for _, px := range []int{12, 14, 18, 12} {
		n.Settings.UiFontSize = &px
		n.RenderHeader()
		n.RenderSidebar()
		n.RenderActiveTab()
		n.RenderRightDock()
		bounds := auditLayout(t, n, 2400, 1400)
		for id, size := range map[string]float64{
			"app-header-host": 42, "header-new-tab": 28, "toggle-left-dock": 26,
			"left-dock-collapse": 26, "ai-hdr-new": 26, "start-btn-new-conn": 34,
		} {
			want := size * float64(px) / 12
			if b, ok := bounds[id]; !ok || math.Abs(b.H-want) > 0.51 || (id != "app-header-host" && id != "start-btn-new-conn" && math.Abs(b.W-want) > 0.51) {
				t.Errorf("%dpx %s bounds %v, want %.2f", px, id, b, want)
			}
		}
		w, ok := n.UI.Lookup("start-btn-new-conn")
		if !ok || math.Abs(w.Size-13*float64(px)/12) > 0.001 {
			t.Errorf("incorrect start button text scale for %dpx", px)
		}
	}
}
