//go:build fluidui && fluidpreview && !server && !android

package terminal

import (
	"testing"
	"time"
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

func TestFluidUIRowTimestamps(t *testing.T) {
	g := NewRows(4, 2, 2)
	g.writeAt([]byte("abcd"), 123)
	g.writeAt([]byte("e\r\nnext"), 456)
	if g.timestamps[0] != 123 || g.timestamps[1] != 0 || g.timestamps[2] != 456 {
		t.Fatal("wrapped output changed original timestamp", g.timestamps)
	}
	g.writeAt([]byte("\x1b[?1049htext\x1b[?1049l\r\nmore\r\nlast"), 789)
	if len(g.timestamps) != 4 || len(g.timestamps) != len(g.labels) || g.timestamps[0] != 0 || g.timestamps[1] != 456 || g.timestamps[3] != 789 {
		t.Fatal("trimmed row timestamp drifted", g.timestamps)
	}
	g.writeAt([]byte("\x1b[3J\x1b[2J\x1b[Hnew"), 900)
	if len(g.timestamps) != 2 || g.timestamps[0] != 900 || g.timestamps[1] != 0 {
		t.Fatal("clear failed", g.timestamps)
	}
	stamp := time.Date(2026, 2, 3, 4, 5, 6, 78000000, time.Local)
	for format, want := range map[string]string{"HH:mm:ss": "04:05:06", "HH:mm:ss.SSS": "04:05:06.078", "YYYY-MM-DD HH:mm:ss": "2026-02-03 04:05:06"} {
		if got := stamp.Format(timestampLayout(format)); got != want {
			t.Errorf("%s rendered %s", format, got)
		}
	}
}
