//go:build fluidui && !server && !android

package terminal

import (
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Track row metadata alongside the mounted terminal. The replay ring is only
// needed on remount. Rescanning it on every frame used to restart numbering
// once the output passed 128 KiB and lost rows still present in scrollback.
type Rows struct {
	parser              *ansi.Parser
	labels              []int
	timestamps          []int64
	chunkTime           int64
	cols, rows, history int
	x, y, last          int
	wrapped, alternate  bool
}

func NewRows(cols, rows, history int) *Rows {
	g := &Rows{cols: max(1, cols), rows: max(1, rows), history: history, labels: []int{0}, timestamps: []int64{0}}
	// No OSC/DCS payload is needed for the gutter.
	g.parser = &ansi.Parser{}
	g.parser.SetParamsSize(32)
	g.parser.SetDataSize(16)
	g.parser.SetHandler(ansi.Handler{Print: g.print, Execute: g.control, HandleCsi: g.csi})
	return g
}

func (g *Rows) WriteChunk(data []byte) {
	g.writeAt(data, time.Now().UnixMilli())
}

// Capture arrival once per read. Store only milliseconds for the retained
// rows, and format just the visible range when the gutter is enabled.
func (g *Rows) writeAt(data []byte, ms int64) {
	g.chunkTime = ms
	for _, b := range data {
		g.parser.Advance(b)
	}
}

func (g *Rows) Resize(cols, rows int) {
	g.cols, g.rows = max(1, cols), max(1, rows)
	g.x = min(g.x, g.cols)
	g.trim()
}

func (g *Rows) trim() {
	if drop := len(g.labels) - g.rows - g.history; drop > 0 {
		g.labels = g.labels[drop:]
		g.timestamps = g.timestamps[drop:]
		g.y = max(0, g.y-drop)
	}
}

func (g *Rows) move(y int) {
	g.y = max(0, y)
	for len(g.labels) <= g.y {
		g.labels = append(g.labels, 0)
		g.timestamps = append(g.timestamps, 0)
	}
	g.trim()
}

func (g *Rows) print(r rune) {
	if g.alternate {
		return
	}
	width := 1
	if r > 127 {
		width = ansi.StringWidth(string(r))
	}
	if width == 0 {
		return
	}
	if g.x+width > g.cols {
		g.move(g.y + 1)
		g.x = 0
		g.wrapped = true
	}
	if !g.wrapped && g.labels[g.y] == 0 && !unicode.IsSpace(r) {
		g.last++
		g.labels[g.y] = g.last
		g.timestamps[g.y] = g.chunkTime
	}
	g.x += width
}

func (g *Rows) control(b byte) {
	if g.alternate {
		return
	}
	switch b {
	case '\r':
		g.x = 0
	case '\n', '\v', '\f':
		g.move(g.y + 1)
		g.x = 0
		g.wrapped = false
	case '\b':
		g.x = max(0, g.x-1)
	case '\t':
		g.x = min(g.cols-1, (g.x/8+1)*8)
	}
}

func (g *Rows) csi(cmd ansi.Cmd, params ansi.Params) {
	value, _, _ := params.Param(0, 0)
	if cmd.Prefix() == '?' && (value == 1049 || value == 1047 || value == 47) {
		switch cmd.Final() {
		case 'h':
			g.alternate = true
		case 'l':
			g.alternate = false
		}
		return
	}
	if g.alternate || cmd.Prefix() != 0 || cmd.Intermediate() != 0 {
		return
	}
	top := max(0, len(g.labels)-g.rows)
	switch cmd.Final() {
	case 'J':
		switch value {
		case 2:
			clear(g.labels[top:])
			clear(g.timestamps[top:])
			g.last = 0
			g.wrapped = false
		case 3:
			g.labels = g.labels[top:]
			g.timestamps = g.timestamps[top:]
			g.y = max(0, g.y-top)
		case 0:
			clear(g.labels[g.y+1:])
			clear(g.timestamps[g.y+1:])
			if g.x == 0 {
				g.labels[g.y], g.timestamps[g.y] = 0, 0
			}
		}
	case 'K':
		if value == 2 || value == 0 && g.x == 0 {
			g.labels[g.y], g.timestamps[g.y] = 0, 0
		}
	case 'H', 'f':
		col, _, _ := params.Param(1, 1)
		g.move(top + min(g.rows-1, max(0, value-1)))
		g.x = min(g.cols-1, max(0, col-1))
		g.wrapped = false
	case 'A':
		g.y = max(top, g.y-max(1, value))
		g.wrapped = false
	case 'B':
		g.move(min(top+g.rows-1, g.y+max(1, value)))
		g.wrapped = false
	case 'G':
		g.x = min(g.cols-1, max(0, value-1))
	}
}

func (g *Rows) History() int { return g.history }

func (g *Rows) Labels() []int { return g.labels }

func (g *Rows) Alternate() bool { return g.alternate }

func (g *Rows) Last() int { return g.last }
