//go:build fluidui && fluidpreview && !server && !android

package terminal

import (
	"testing"
)

func TestFluidUIStreamingGutter(t *testing.T) {
	g := NewRows(12, 3, 4)
	for _, s := range []string{"\x1b[3", "2m编译中\x1b[0m\r", "\x1b[2K", "\r\n", "\x1b]0;demo\x07", "ok"} {
		g.WriteChunk([]byte(s))
	}
	if len(g.Labels()) != 2 || g.Labels()[0] != 0 || g.Labels()[1] != 2 {
		t.Fatal("erased or hidden rows", g.Labels())
	}
	g.WriteChunk([]byte("\x1b[?1049h\x1b[2Jfullscreen\n\n"))
	if !g.Alternate() {
		t.Fatal("alternate screen")
	}
	g.WriteChunk([]byte("\x1b[?1049l\r\nnext"))
	if g.Alternate() || len(g.Labels()) != 3 || g.Labels()[2] != 3 {
		t.Fatal("lost main screen", g.Labels())
	}
	chunk := []byte("\r\n1234567890")
	for i := 0; i < 20000; i++ {
		g.WriteChunk(chunk)
	}
	if len(g.Labels()) != 7 || g.Labels()[6] != 20003 {
		t.Fatal("renumbered scrollback", g.Labels())
	}
	g.Resize(20, 2)
	if len(g.Labels()) != 6 || g.Labels()[5] != 20003 {
		t.Fatal("trim", g.Labels())
	}
	g.WriteChunk([]byte("\x1b[3J\x1b[2J\x1b[H$ "))
	if g.Labels()[0] != 1 || g.Labels()[1] != 0 {
		t.Fatal("reset", g.Labels())
	}
	t.Log("240000 bytes, last logical line 20003; alternate screen restored; scrollback cleared")
}
