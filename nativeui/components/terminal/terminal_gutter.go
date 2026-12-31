//go:build fluidui && !server && !android

package terminal

import (
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

// These are the three formats exposed by the WebView settings.
func timestampLayout(format string) string {
	switch format {
	case "HH:mm:ss.SSS":
		return "15:04:05.000"
	case "YYYY-MM-DD HH:mm:ss":
		return "2006-01-02 15:04:05"
	default:
		return "15:04:05"
	}
}

func (tc *Tab) gutterColumns(font float64) (numbers bool, layout string, width float64) {
	settings := &tc.nui.Settings.Terminal
	cell := fluidui.TerminalCellWidth(font)
	numbers = settings.ShowLineNumbers != nil && *settings.ShowLineNumbers
	if numbers {
		width = math.Max(24, math.Ceil(5*cell)+8)
	}
	if settings.ShowTimestamps != nil && *settings.ShowTimestamps {
		layout = timestampLayout(settings.TimestampFormat)
		width += math.Ceil(float64(len(layout))*cell) + 10
	}
	return
}

func (tc *Tab) ApplyGutter() {
	if w, ok := tc.nui.UI.Lookup("term-gutter-" + tc.Tab.ID); ok {
		_, _, width := tc.gutterColumns(tc.CellFont)
		w.Hidden = width == 0
		w.Flex.Width = fluidui.Px(width)
	}
}

// The retained terminal scrolls in logical pixels, including 8px top padding.
func (tc *Tab) buildGutter(fontSize float64, bg color.Color) fluidui.Element {
	p := tc.nui.Palette

	var revision uint64
	var cols int
	ink := p.TextMuted
	if p.Dark {
		ink = uitheme.NRGBA(0xa1a1aa)
	}

	_, _, width := tc.gutterColumns(fontSize)
	gutter := fluidui.NewCustom(func(r *fluidui.Renderer, bounds fluidui.Rect) {
		fontSize, lineH := tc.CellFont, tc.CellHeight
		r.Fill(bounds, 0, bg)
		r.Fill(fluidui.Rect{X: bounds.X + bounds.W - 1, Y: bounds.Y, W: 1, H: bounds.H}, 0, p.BorderSubtle)
		if tc.Term == nil || tc.Term.Root() == nil || lineH <= 0 {
			return
		}
		root := tc.Term.Root()
		scrollY := root.ScrollY
		revision, cols = tc.outputRevision, tc.Cols
		if tc.Gutter == nil || tc.Gutter.Alternate() {
			return
		}
		labels := tc.Gutter.Labels()
		numbers, layout, _ := tc.gutterColumns(fontSize)
		cell := fluidui.TerminalCellWidth(fontSize)
		totalLines := int(math.Round((root.ContentHeight - 16) / lineH))
		if totalLines < tc.Rows {
			totalLines = tc.Rows
		}
		start := max(0, int(math.Floor((scrollY-8)/lineH)))
		end := min(totalLines, int(math.Ceil((scrollY+bounds.H)/lineH)))
		r.Clip(bounds, 0, func() {
			for row := start; row < end; row++ {
				y := bounds.Y + 8 + float64(row)*lineH - scrollY
				if y+lineH < bounds.Y || y > bounds.Y+bounds.H {
					continue
				}
				idx := row + max(0, len(labels)-totalLines)
				if idx >= len(labels) || labels[idx] == 0 {
					continue
				}
				right := bounds.X + bounds.W - 6
				if layout != "" {
					w := float64(len(layout)) * cell
					stamp := time.UnixMilli(tc.Gutter.timestamps[idx]).Format(layout)
					r.Text(fluidui.Rect{X: right - w, Y: y, W: w + 2, H: lineH}, stamp, fontSize, 400, ink, false)
					right -= w + 12
				}
				if numbers {
					label := strconv.Itoa(labels[idx])
					w := float64(len(label)) * cell
					r.Text(fluidui.Rect{X: right - w, Y: y, W: w + 2, H: lineH}, label, fontSize, 400, ink, false)
				}
			}
		})
	}).ID("term-gutter-" + tc.Tab.ID).Width(fluidui.Px(width)).NoShrink()

	if gutter.Widget != nil {
		gutter.Widget.Hidden = width == 0
		gutter.Widget.FontFamily = fluidui.MonospaceFont
		lastScroll := -1.0
		lastContentH := -1.0
		gutter.Widget.OnStepPending = func() bool { return false }
		gutter.Widget.OnStep = func(_ *fluidui.UI, _ *fluidui.Widget) bool {
			if tc.Term == nil || tc.Term.Root() == nil {
				return false
			}
			root := tc.Term.Root()
			if root.ScrollY == lastScroll && root.ContentHeight == lastContentH && revision == tc.outputRevision && cols == tc.Cols {
				return false
			}
			lastScroll = root.ScrollY
			lastContentH = root.ContentHeight
			return true
		}
	}
	return gutter
}
