//go:build fluidui && !server && !android

package app

import (
	"embed"

	"github.com/ys-ll/uniterm/nativeui/services"
)

type Host = services.Host

type aiTokenEvent = services.TokenEvent

// Shared process resources are configured once, before the first view.
var (
	assets              embed.FS
	resolveTrayLanguage = func(lang string) string { return lang }
	systemPrefersDark   = func() bool { return false }
)

func ConfigureResources(dist embed.FS, language func(string) string, dark func() bool) {
	assets, resolveTrayLanguage, systemPrefersDark = dist, language, dark
}
