//go:build fluidui && fluidpreview && !server && !android

package main

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"math"
	"strings"
	"testing"
)

func TestFluidUIInterfaceScale(t *testing.T) {
	n := auditUI(t)
	renderer, err := fluidui.NewRenderer(1920, 1080, 1, n.view.Theme)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.Close()
	renderer.Font = "PingFang SC"
	n.ui.SetRendererMeasurer(renderer)
	n.openSettingsSection("general")
	for _, px := range []int{14, 18, 10, 16, 14} {
		n.settings.UiFontSize = &px
		n.renderSidebar()
		n.renderActiveTab()
		r := auditLayout(t, n, 1920, 1080)
		check := func(id string, base float64) {
			t.Helper()
			w, ok := n.ui.Lookup(id)
			if !ok || math.Abs(w.Size-base*float64(px)/14) > 0.001 || r[id].H <= 0 {
				t.Fatalf("size %d, id %s, found=%t bounds=%v", px, id, ok, r[id])
			}
		}
		check("set-label-general", 13)
		count := 0
		for id, b := range r {
			if !strings.HasPrefix(id, "sb-item-") {
				continue
			}
			key := strings.TrimPrefix(id, "sb-item-")
			check("sb-name-"+key, 14)
			check("sb-sub-"+key, 12)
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
	scaleInterfaceText([]fluidui.Element{el}, 1.2)
	if el.Widget.Size != before {
		t.Fatal("custom terminal glyphs scaled")
	}
}

func TestFluidUIStreamingGutter(t *testing.T) {
	g := newTerminalRows(12, 3, 4)
	for _, s := range []string{"\x1b[3", "2m编译中\x1b[0m\r", "\x1b[2K", "\r\n", "\x1b]0;demo\x07", "ok"} {
		g.write([]byte(s))
	}
	if len(g.labels) != 2 || g.labels[0] != 0 || g.labels[1] != 2 {
		t.Fatal("erased or hidden rows", g.labels)
	}
	g.write([]byte("\x1b[?1049h\x1b[2Jfullscreen\n\n"))
	if !g.alternate {
		t.Fatal("alternate screen")
	}
	g.write([]byte("\x1b[?1049l\r\nnext"))
	if g.alternate || len(g.labels) != 3 || g.labels[2] != 3 {
		t.Fatal("lost main screen", g.labels)
	}
	chunk := []byte("\r\n1234567890")
	for i := 0; i < 20000; i++ {
		g.write(chunk)
	}
	if len(g.labels) != 7 || g.labels[6] != 20003 {
		t.Fatal("renumbered scrollback", g.labels)
	}
	g.resize(20, 2)
	if len(g.labels) != 6 || g.labels[5] != 20003 {
		t.Fatal("trim", g.labels)
	}
	g.write([]byte("\x1b[3J\x1b[2J\x1b[H$ "))
	if g.labels[0] != 1 || g.labels[1] != 0 {
		t.Fatal("reset", g.labels)
	}
	t.Log("240000 bytes, last logical line 20003; alternate screen restored; scrollback cleared")
}

func TestFluidUINarrowSidebar(t *testing.T) {
	n := auditUI(t)
	n.sidebarWidth = 200
	px := 18
	n.settings.UiFontSize = &px
	tab := &uiTab{ID: "narrow", Type: tabTypeTerminal, Conn: &n.connections[0]}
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
	if n.sidebarVisible {
		t.Fatal("close was clipped")
	}
	t.Log("six actions and close inside", strip)
}
