//go:build fluidui && !server && !android

package header

import (
	"math"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"github.com/ys-ll/uniterm/nativeui/components"
	"github.com/ys-ll/uniterm/nativeui/composables"
)

type StripState struct {
	offset           float64
	lastClick        time.Time
	lastTab, editing string
}

const tabDragType = "uniterm-tab"

func (n *Header) tabsList(fixed float64) fluidui.Element {
	px, p := n.Metrics().Px, n.Palette
	height, gap := px(components.HeaderButton), px(2)
	items := make([]fluidui.Element, len(n.Tabs))
	options := make([]fluidui.SelectOption, len(n.Tabs))
	for i, tab := range n.Tabs {
		items[i] = n.tabItem(tab, i)
		options[i] = fluidui.SelectOption{Label: tab.Title, Value: tab.ID, Checked: tab.ID == n.ActiveTabID, Icons: fluidui.IconSlots{Leading: tabIconForType(tab.Type, tab.Conn)}}
	}

	row := fluidui.FlexRow(items...).ID("header-tab-row").Gap(gap).Height(fluidui.Px(height)).Align(fluidui.AlignCenter)
	viewport := fluidui.NewScrollArea(fluidui.ScrollAreaProps{OnScroll: func(o fluidui.ScrollOffset) { n.Strip.offset = o.X }}, row).
		ID("header-tab-viewport").Height(fluidui.Px(height)).NoShrink()
	viewport.Widget.ScrollArea = &fluidui.ScrollAreaOptions{Behavior: fluidui.ScrollInstant, Scrollbars: &fluidui.ScrollbarStyle{Mode: fluidui.ScrollbarsOverlay, Thickness: 1, HoverThickness: 2}}
	more := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{Variant: fluidui.Ghost, Options: options, OnAction: n.ActivateTab}).
		ID("header-tab-more").Size(px(24), px(24)).NoShrink().WithTooltip(n.T("tab.more"))
	more.Widget.Icons.Leading = lucide.Ellipsis
	more.Widget.PopupBounds.W = px(260)
	label := n.T("startTab.defaultName")
	if n.Settings.NewTabAction == "localTerminal" {
		label = n.T("conn.localTerminal")
	}
	if b := n.Shortcut("newConnection"); b.Key != "" {
		label += " (" + composables.ShortcutLabel(b) + ")"
	}
	add := n.Metrics().IconButton("header-new-tab", lucide.Plus, 14, 28, p.TextSecondary, n.OpenNewTab).WithTooltip(label)
	spacer := fluidui.FlexRow().ID("header-drag-spacer").Height(fluidui.Px(height)).Grow(1).WindowDrag()
	marker := fluidui.FlexRow().ID("tab-insert-marker").Width(fluidui.Px(gap)).
		Absolute(fluidui.Px(px(4)), fluidui.Length{}, fluidui.Px(px(4)), fluidui.Px(0)).
		Background(fluidui.Solid(p.Accent)).Radius(px(1))
	marker.Widget.Hidden = true
	strip := fluidui.FlexRow(viewport, more, add, spacer, marker).ID("header-tab-strip").Height(fluidui.Px(height)).Gap(gap).Align(fluidui.AlignCenter).Grow(1)

	// Measure the same scaled leaves FluidUI paints. Only repeat if the host
	// installs its font measurer after the first layout, or the header is rebuilt.
	var total, activeStart, activeEnd, previousWidth float64
	measured := false
	strip = strip.WithBeforeLayout(func(ui *fluidui.UI, w *fluidui.Widget) {
		if total == 0 || !measured && ui.MeasureWidget != nil {
			measured = ui.MeasureWidget != nil
			total = 0
			for i, item := range items {
				if i > 0 {
					total += gap
				}
				width := n.tabWidth(item.Children[0])
				item.Widget.Flex.Width = fluidui.Px(width)
				item.Children[0].Widget.Flex.Width = fluidui.Px(width)
				if n.Tabs[i].ID == n.ActiveTabID && n.Strip.editing == "" || n.Tabs[i].ID == n.Strip.editing {
					activeStart, activeEnd = total, total+width
				}
				total += width
			}
			row.Widget.Flex.Width = fluidui.Px(total)
			previousWidth = 0
		}
		available := ui.Viewport.W - fixed - height - 2*gap
		more.Widget.Hidden = total <= available
		if !more.Widget.Hidden {
			available -= px(24) + gap
		}
		width := max(4.0, min(available, total))
		if width == previousWidth {
			return
		}
		previousWidth = width
		viewport.Widget.Flex.Width = fluidui.Px(width)
		offset := max(n.Strip.offset, activeEnd-width)
		n.Strip.offset = max(0, min(offset, activeStart, total-width))
		viewport.Widget.ScrollX = n.Strip.offset
	})
	strip.Widget.DropTypes = []string{tabDragType}
	strip.Widget.OnEvent = func(e fluidui.Event) {
		d, ok := e.Value.(fluidui.DragEvent)
		if !ok || d.DataType != tabDragType {
			return
		}
		switch e.Type {
		case fluidui.DragOver:
			boundary := n.dropBoundary(d.X)
			v, _ := n.UI.Bounds("header-tab-viewport")
			current, _ := n.UI.Bounds("header-tab-row")
			x := current.X + current.W
			if boundary < len(n.Tabs) {
				b, _ := n.UI.Bounds("tab-pill-" + n.Tabs[boundary].ID)
				x = b.X
			}
			marker.Widget.Flex.Left = fluidui.Px(max(0, min(x-v.X-gap/2, v.W-gap)))
			marker.Widget.Hidden = false
		case fluidui.DragLeave:
			marker.Widget.Hidden = true
		case fluidui.Drop:
			marker.Widget.Hidden = true
			if id, ok := d.Data.(string); ok {
				n.MoveTab(id, n.dropBoundary(d.X))
			}
		}
	}
	return strip
}

func (n *Header) tabWidth(row fluidui.Element) float64 {
	px := n.Metrics().Px
	width := px(24 + 2*float64(len(row.Children)-1))
	for _, child := range row.Children {
		w := child.Widget
		if w.Kind != fluidui.TextKind {
			width += w.Flex.Width.Value
			continue
		}
		// Headless layouts run without a renderer.
		textWidth := float64(utf8.RuneCountInString(w.Text)) * w.Size * .65
		if n.UI.MeasureWidget != nil {
			textWidth, _ = n.UI.MeasureWidget(w)
		}
		width += math.Min(px(300), math.Ceil(textWidth)) + w.Flex.Padding.Left + w.Flex.Padding.Right
	}
	return math.Max(px(144), width)
}

func (n *Header) dropBoundary(x float64) int {
	for i, tab := range n.Tabs {
		if b, ok := n.UI.Bounds("tab-pill-" + tab.ID); ok && x < b.X+b.W/2 {
			return i
		}
	}
	return len(n.Tabs)
}
