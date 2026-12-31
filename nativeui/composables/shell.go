//go:build fluidui && !server && !android

package composables

import "strings"

func ShellName(shellPath string) string {
	s := strings.ReplaceAll(shellPath, "\\", "/")
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}
