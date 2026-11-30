//go:build !windows

package netscan

import (
	"context"
	"os/exec"
)

// arpCommand returns the ARP-table command in numeric mode (-n): without it,
// macOS resolves every entry via DNS and can hang for minutes.
func arpCommand(ctx context.Context) *exec.Cmd {
	return exec.CommandContext(ctx, "arp", "-a", "-n")
}
