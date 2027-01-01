//go:build !windows

package platform

import "os/exec"

// RestoreCtrlC is only needed for Windows process groups.
func RestoreCtrlC() error { return nil }

// HideConsoleWindow is a no-op on non-Windows platforms: there is no console
// window to suppress when spawning child processes.
func HideConsoleWindow(cmd *exec.Cmd) {}
