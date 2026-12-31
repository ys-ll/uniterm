//go:build fluidui && !server && !android

package sidebar

import (
	"fmt"
	"strings"

	"github.com/ys-ll/uniterm/backend/session"
	"github.com/ys-ll/uniterm/nativeui/composables"
)

func ConnectionSubtitle(c session.ConnectionConfig) string {
	switch c.Type {
	case "local":
		if c.ShellPath != "" {
			return composables.ShellName(c.ShellPath)
		}
		return "Local Shell"
	case "web":
		return c.Host
	case "serial":
		if c.SerialPort != "" {
			return c.SerialPort
		}
		return "Serial"
	default:
		defaultPort := 0
		if c.Type == "ssh" || c.Type == "sftp" || c.Type == "mosh" {
			defaultPort = 22
		}
		if c.User != "" && c.Host != "" {
			if c.Port > 0 && c.Port != defaultPort {
				return fmt.Sprintf("%s@%s:%d", c.User, c.Host, c.Port)
			}
			return fmt.Sprintf("%s@%s", c.User, c.Host)
		}
		if c.Host != "" {
			if c.Port > 0 && c.Port != defaultPort {
				return fmt.Sprintf("%s:%d", c.Host, c.Port)
			}
			return c.Host
		}
		return strings.ToUpper(c.Type)
	}
}

func IsNativeTerminal(kind string) bool {
	switch kind {
	case "ssh", "local", "wsl", "telnet", "mosh", "serial", "winrm", "tcp":
		return true
	}
	return false
}
