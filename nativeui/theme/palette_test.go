//go:build fluidui && !server && !android

package theme

import (
	"github.com/ys-ll/uniterm/backend/store"
	"testing"
)

func TestFluidUIPalettes(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, preset := range AccentPresets {
			p := Resolve(store.AppSettings{
				Theme:            mode,
				ThemeColorPreset: preset.ID,
			}, func() bool { return false })
			th := p.FluidTheme(6)
			if err := th.Validate(); err != nil {
				t.Fatalf("theme %s/%s invalid: %v", mode, preset.ID, err)
			}
		}
	}
}
