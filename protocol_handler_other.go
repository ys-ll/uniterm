//go:build !windows

package main

import "fmt"

// installProtocolHandler is currently supported on Windows where the installer
// registers HKCR\uniterm and portable installs can register HKCU\Software\Classes\uniterm.
func installProtocolHandler() error {
	return fmt.Errorf("-installprotohandler is only supported on Windows")
}
