//go:build fluidui && !server && !android

package fonts

import _ "embed"

// JetBrains Mono Variable v2.211, unmodified SIL OFL 1.1 (assets/fonts/OFL.txt).
//
//go:embed JetBrainsMono.ttf
var TerminalMono []byte
