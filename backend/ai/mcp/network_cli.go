package mcp

import (
	"regexp"
	"strings"
	"time"
)

// Match the entire rendered cursor row, never a suffix of a command or
// question. Configuration views can change both the delimiters and name.
var (
	vrpPrompt      = regexp.MustCompile(`^(<[^<>[:space:]]+>|\[[~*]?[[:alnum:]_.:-][[:alnum:]_./:-]*\])$`)
	iosPrompt      = regexp.MustCompile(`^[[:alnum:]_.:@/-]+( ?\([^()]+\))* ?[>#]$`)
	routerOSPrompt = regexp.MustCompile(`^\[[[:alnum:]_.-]+@[[:alnum:]_.-]+\] (/[[:alnum:]_ -]*)?>$`)
	confirmation   = regexp.MustCompile(`(?i)^\[(confirm|ok|yes|no|y|n|y/n|n/y|yes/no|no/yes|more|continue)\]$`)
)

type networkCLI struct {
	prompt      *regexp.Regexp
	screen      *Screen
	initialLine string
	initialRow  int
	lastOutput  time.Time
}

func newNetworkCLI(pty Pty) *networkCLI {
	remote, ok := pty.(interface{ RemoteDistro() string })
	if !ok {
		return nil
	}
	switch remote.RemoteDistro() {
	case "huawei", "h3c":
		return &networkCLI{prompt: vrpPrompt}
	case "cisco", "juniper", "fortinet", "paloalto", "zyxel", "ruijie":
		return &networkCLI{prompt: iosPrompt}
	case "mikrotik":
		return &networkCLI{prompt: routerOSPrompt}
	}
	return nil
}

func (n *networkCLI) init(screen *Screen) {
	if screen == nil {
		// Raw jobs still return the original bytes to the caller.
		screen = NewScreen(160, 4)
	}
	n.screen = screen
	n.initialLine = screen.PromptSeed().Line
	n.initialRow = screen.CursorAbs()
}

func (n *networkCLI) updated(now time.Time) {
	// A cursor or color change alone must not acknowledge the seeded prompt.
	if n.lastOutput.IsZero() && n.screen.CursorAbs() == n.initialRow && n.screen.PromptSeed().Line == n.initialLine {
		return
	}
	n.lastOutput = now
}

func (n *networkCLI) complete(now time.Time) bool {
	if n.lastOutput.IsZero() || now.Sub(n.lastOutput) < 300*time.Millisecond {
		return false
	}
	row := n.screen.PromptSeed()
	line := strings.TrimSpace(row.Line)
	return row.X >= len([]rune(row.Line)) && !confirmation.MatchString(line) && n.prompt.MatchString(line)
}
