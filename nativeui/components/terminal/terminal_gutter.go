//go:build fluidui && !server && !android

package terminal

import (
	"image/color"
	"math"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

// buildLineNumberGutter renders a GPU-drawn line-number gutter synchronized
// with fluidui.Terminal's current cell height, 8px top
// padding, and live ScrollY / ContentHeight.
func (tc *Tab) buildLineNumberGutter(fontSize float64, bg color.Color) fluidui.Element {
	p := tc.nui.Palette

	var revision uint64
	var cols int
	ink := p.TextMuted
	if p.Dark {
		ink = uitheme.NRGBA(0xa1a1aa)
	}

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
				label := strconv.Itoa(labels[idx])
				r.Text(fluidui.Rect{X: bounds.X + bounds.W - 8 - float64(len(label))*fluidui.TerminalCellWidth(fontSize), Y: y, W: bounds.W - 10, H: lineH}, label, fontSize, 400, ink, false)
			}
		})
	}).ID("term-gutter-" + tc.Tab.ID).Width(fluidui.Px(gutterWidth(fontSize))).NoShrink()

	if gutter.Widget != nil {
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
