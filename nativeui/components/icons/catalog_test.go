//go:build fluidui && !server && !android

package icons

import (
	"testing"

	uitheme "github.com/ys-ll/uniterm/nativeui/theme"
)

func TestFluidUIBrandIconsDecode(t *testing.T) {
	raw := Sources()
	if len(raw) < 100 {
		t.Fatalf("expected >=100 embedded brand SVGs, got %d", len(raw))
	}
	col := uitheme.NRGBA(0x3b82f6)
	for _, key := range []string{"centos", "kylinos", "mysql", "postgresql", "ubuntu", "debian", "docker", "kubernetes", "redis", "mongodb", "zsh", "bash"} {
		bmp := Brand(key, col)
		if bmp == nil {
			t.Fatalf("expected brand SVG %q to decode into non-nil Bitmap", key)
		}
	}
}
