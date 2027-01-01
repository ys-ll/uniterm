//go:build windows

package platform

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// RestoreCtrlC clears the inheritable ignore flag set by launchers using
// CREATE_NEW_PROCESS_GROUP (including the Windows installer updater). Even
// shells attached to a fresh ConPTY inherit it. A NULL handler leaves Go's
// registered console handlers in place.
func RestoreCtrlC() error {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")
	if ok, _, err := proc.Call(0, 0); ok == 0 {
		return err
	}
	return nil
}

// HideConsoleWindow sets CREATE_NO_WINDOW on cmd so spawning a
// console-subsystem executable (wsl.exe, cmd.exe, docker.exe, ...) from
// uniterm's GUI-subsystem process — which has no console of its own — does
// not make Windows allocate a visible conhost window that flashes on screen.
//
// This is the single shared entry point for every fire-and-forget child
// process in the codebase (wsl.exe one-shots, file-panel helpers, distro
// listing, ...). New exec.Command call sites for console executables must go
// through it; without it each spawn flashes a console window. Sessions that
// run inside a ConPTY are exempt: the pseudoconsole is headless and conpty
// manages its own (windowless) conhost.
func HideConsoleWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
