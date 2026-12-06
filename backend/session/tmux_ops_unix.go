//go:build unix
// +build unix

package session

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// RunOneShotCommand runs a shell command in a detached local process and
// returns stdout. The interactive terminal session is untouched — the
// command runs in its own sh with no TTY, so tmux commands work without a
// controlling terminal.
func (s *LocalSession) RunOneShotCommand(command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	out, err := cmd.Output()
	if err != nil {
		return "", enrichOneShotError(err)
	}
	return string(out), nil
}
