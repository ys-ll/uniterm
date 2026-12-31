//go:build fluidui && !server && !android

package components

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// Metrics converts WebView CSS pixels at a 16px rem root to logical pixels.
// The renderer applies monitor DPI separately. UI text in existing views uses
// a 14-point design baseline, whereas the WebView uses 12.
type Metrics float64

func InterfaceSize(setting *int) int {
	if setting != nil && *setting >= 10 && *setting <= 18 {
		return *setting
	}
	if runtime.GOOS == "darwin" {
		return 14
	}
	return 12
}

func (m Metrics) Px(px float64) float64 { return px * float64(m) / 12 }
func (m Metrics) TextScale() float64    { return float64(m) / 14 }
func Font(px float64) float64           { return px * 14 / 12 }

const (
	ToolbarIcon   = 14
	ToolbarButton = 26
	CompactButton = 24
	HeaderButton  = 28
	HeaderHeight  = 42
)

func ScaleText(elements []fluidui.Element, scale float64) {
	for _, el := range elements {
		if w := el.Widget; w != nil {
			switch w.Kind {
			case fluidui.TextKind, fluidui.LabelKind, fluidui.ButtonKind, fluidui.DropdownKind,
				fluidui.InputKind, fluidui.TextareaKind, fluidui.SelectKind, fluidui.ComboboxKind:
				if w.Size == 0 {
					w.Size = 14
				}
				w.Size *= scale
			}
		}
		ScaleText(el.Children, scale)
	}
}
