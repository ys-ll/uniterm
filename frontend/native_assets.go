//go:build fluidui && !server && !android

// Package frontend makes the web assets available to native views without copies.
package frontend

import "embed"

//go:embed src/i18n/locales/*.json
var Locales embed.FS

//go:embed src/components/icons/brand/*.vue
var Brands embed.FS
