//go:build fluidui && !server && !android

package main

import (
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Track row metadata alongside the mounted terminal. The replay ring is only
// needed on remount. Rescanning it on every frame used to restart numbering
// once the output passed 128 KiB and lost rows still present in scrollback.
type terminalRows struct {
	parser              *ansi.Parser
	labels              []int
	cols, rows, history int
	x, y, last          int
	wrapped, alternate  bool
}

func newTerminalRows(cols, rows, history int) *terminalRows {
	g := &terminalRows{cols: max(1, cols), rows: max(1, rows), history: history, labels: []int{0}}
	// No OSC/DCS payload is needed for the gutter.
	g.parser = &ansi.Parser{}
	g.parser.SetParamsSize(32)
	g.parser.SetDataSize(16)
	g.parser.SetHandler(ansi.Handler{Print: g.print, Execute: g.control, HandleCsi: g.csi})
	return g
}

func (g *terminalRows) write(data []byte) {
	for _, b := range data {
		g.parser.Advance(b)
	}
}

func (g *terminalRows) resize(cols, rows int) {
	g.cols, g.rows = max(1, cols), max(1, rows)
	g.x = min(g.x, g.cols)
	g.trim()
}

func (g *terminalRows) trim() {
	if drop := len(g.labels) - g.rows - g.history; drop > 0 {
		g.labels = g.labels[drop:]
		g.y = max(0, g.y-drop)
	}
}

func (g *terminalRows) move(y int) {
	g.y = max(0, y)
	for len(g.labels) <= g.y {
		g.labels = append(g.labels, 0)
	}
	g.trim()
}

func (g *terminalRows) print(r rune) {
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
	}
	g.x += width
}

func (g *terminalRows) control(b byte) {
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

func (g *terminalRows) csi(cmd ansi.Cmd, params ansi.Params) {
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
			g.last = 0
			g.wrapped = false
		case 3:
			g.labels = g.labels[top:]
			g.y = max(0, g.y-top)
		case 0:
			clear(g.labels[g.y+1:])
			if g.x == 0 {
				g.labels[g.y] = 0
			}
		}
	case 'K':
		if value == 2 || value == 0 && g.x == 0 {
			g.labels[g.y] = 0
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
func (tc *uiTerminalTab) resetGutter() {
	if tc.gutter != nil {
		tc.gutter = newTerminalRows(tc.cols, tc.rows, tc.gutter.history)
	}
}
