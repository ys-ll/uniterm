//go:build windows
// +build windows

package session

import (
	"fmt"
	"time"
)

// RunOneShotCommand is not available for native Windows local sessions:
// tmux does not run on Windows outside WSL/MSYS, and MSYS tmux needs its own
// pty emulation that a detached process cannot provide. The tmux sidebar
// surfaces this as an unsupported-state hint.
func (s *LocalSession) RunOneShotCommand(command string, timeout time.Duration) (string, error) {
	return "", fmt.Errorf("tmux is not available on native Windows sessions")
}

// RunOneShotCommand runs the command inside the session's WSL distro via
// wsl.exe -e, reusing the same one-shot machinery as the shell integration.
func (s *WSLSession) RunOneShotCommand(command string, timeout time.Duration) (string, error) {
	distro, ok := parseWSLPath(s.shellPath)
	if !ok {
		return "", fmt.Errorf("WSL session has no wsl:// shell path")
	}
	out, err := wslRunCommand(distro, command, "", timeout)
	return out, enrichOneShotError(err)
}
