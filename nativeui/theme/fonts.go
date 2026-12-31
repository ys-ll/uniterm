//go:build fluidui && !server && !android

package theme

import (
	"os"
	"runtime"
)

func PlatformFonts() (uiFont, monoFont []byte) {
	switch runtime.GOOS {
	case "darwin":
		if b, err := os.ReadFile("/System/Library/Fonts/SFNS.ttf"); err == nil {
			uiFont = b
		}
		if b, err := os.ReadFile("/System/Library/Fonts/SFNSMono.ttf"); err == nil {
			monoFont = b
		}
	case "windows":
		for _, p := range []string{`C:\Windows\Fonts\segoeui.ttf`, `C:\Windows\Fonts\msyh.ttc`} {
			if b, err := os.ReadFile(p); err == nil {
				uiFont = b
				break
			}
		}
		if b, err := os.ReadFile(`C:\Windows\Fonts\consola.ttf`); err == nil {
			monoFont = b
		}
	}
	return uiFont, monoFont
}
