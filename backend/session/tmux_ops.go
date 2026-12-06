package session

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// tmux session-manager operations (issue #1775). The session manager runs
// one-shot tmux commands on top of an EXISTING terminal session — never
// touching its interactive stream: SSH sessions use a separate exec channel,
// local sessions a detached process and WSL sessions wsl.exe -e inside the
// distro. The tmux control-mode integration (native pane rendering) is a
// later phase; everything here is plain `tmux ls/new/kill/rename`.

// OneShotCommandRunner is implemented by terminal sessions that can run a
// shell command on their host without disturbing the interactive terminal.
type OneShotCommandRunner interface {
	RunOneShotCommand(command string, timeout time.Duration) (string, error)
}

// TmuxSessionInfo is one tmux server session as reported by `tmux ls`.
type TmuxSessionInfo struct {
	Name     string `json:"name"`
	Windows  int    `json:"windows"`
	Attached int    `json:"attached"`
	Created  int64  `json:"created"`
}

// TmuxSessionNameValid reports whether s is usable as a tmux session name
// for the -s/-t flags. tmux itself rejects names containing ':' or '.'.
func TmuxSessionNameValid(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	return !strings.ContainsAny(s, ":.")
}

// BuildTmuxListCommand lists all server sessions as a tab-separated table.
// The separator must be a REAL tab: tmux format strings do not expand \t
// escapes (it stays a literal backslash-t in the output). `|| true` keeps an
// idle server ("no server running") an empty success instead of an error —
// the sidebar renders that as "no sessions".
func BuildTmuxListCommand() string {
	return "tmux ls -F '#{session_name}\t#{session_windows}\t#{session_attached}\t#{session_created}' 2>/dev/null || true"
}

// BuildTmuxNewSessionCommand creates a detached session, optionally running
// startCmd as the initial window command. Empty startCmd uses the default
// shell.
func BuildTmuxNewSessionCommand(name, startCmd string) string {
	var b strings.Builder
	b.WriteString("tmux new-session -d")
	if startCmd != "" {
		b.WriteString(" -s " + shellEscape(name) + " " + shellEscape(startCmd))
	} else {
		b.WriteString(" -s " + shellEscape(name))
	}
	return b.String()
}

// BuildTmuxKillSessionCommand kills the named session.
func BuildTmuxKillSessionCommand(name string) string {
	return "tmux kill-session -t " + shellEscape(name)
}

// BuildTmuxRenameSessionCommand renames oldName to newName.
func BuildTmuxRenameSessionCommand(oldName, newName string) string {
	return "tmux rename-session -t " + shellEscape(oldName) + " " + shellEscape(newName)
}

// ParseTmuxListOutput parses the tab-separated `tmux ls -F` table produced by
// BuildTmuxListCommand. Session names may contain spaces but not tabs, so the
// first field is the whole name; malformed lines are skipped.
func ParseTmuxListOutput(out string) []TmuxSessionInfo {
	var sessions []TmuxSessionInfo
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 4)
		if len(parts) != 4 {
			continue
		}
		windows, err1 := strconv.Atoi(parts[1])
		attached, err2 := strconv.Atoi(parts[2])
		created, err3 := strconv.ParseInt(parts[3], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		sessions = append(sessions, TmuxSessionInfo{
			Name:     parts[0],
			Windows:  windows,
			Attached: attached,
			Created:  created,
		})
	}
	return sessions
}

// TmuxKeyBinding is one `tmux list-keys` row. Only the prefix table is
// fetched for the sidebar's shortcut help.
type TmuxKeyBinding struct {
	Table   string `json:"table"`
	Key     string `json:"key"`
	Command string `json:"command"`
}

// BuildTmuxListKeysCommand lists the prefix-table bindings — the ones a user
// triggers via C-b. `|| true` turns "no server running" into an empty list.
func BuildTmuxListKeysCommand() string {
	return "tmux list-keys -T prefix 2>/dev/null || true"
}

// BuildTmuxShowPrefixCommand prints the server's configured prefix key name
// (e.g. "C-b"), used to trigger bindings programmatically.
func BuildTmuxShowPrefixCommand() string {
	return "tmux show-options -gv prefix 2>/dev/null"
}

// DecodeTmuxKey converts a tmux key-table key name to the bytes a terminal
// would emit for it: C-x control characters, M-x ESC-prefixed, named special
// keys (Enter/Tab/arrows/F1-F12/…) and single printable characters. ok=false
// means the name has no terminal representation we support.
func DecodeTmuxKey(name string) ([]byte, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, false
	}
	// Modifier stack: M- prefixes ESC, C- becomes a control character.
	if n, ok := strings.CutPrefix(name, "M-"); ok {
		inner, ok := DecodeTmuxKey(n)
		if !ok {
			return nil, false
		}
		return append([]byte{0x1b}, inner...), true
	}
	if n, ok := strings.CutPrefix(name, "C-"); ok {
		return decodeControlKey(n)
	}
	switch name {
	case "Enter":
		return []byte{'\r'}, true
	case "Tab":
		return []byte{'\t'}, true
	case "BSpace":
		return []byte{0x7f}, true
	case "Escape", "Esc":
		return []byte{0x1b}, true
	case "Space":
		return []byte{' '}, true
	case "Up":
		return []byte("\x1b[A"), true
	case "Down":
		return []byte("\x1b[B"), true
	case "Right":
		return []byte("\x1b[C"), true
	case "Left":
		return []byte("\x1b[D"), true
	case "Home":
		return []byte("\x1b[H"), true
	case "End":
		return []byte("\x1b[F"), true
	case "PageUp", "PPage":
		return []byte("\x1b[5~"), true
	case "PageDown", "NPage":
		return []byte("\x1b[6~"), true
	case "Insert", "IC":
		return []byte("\x1b[2~"), true
	case "Delete", "DC":
		return []byte("\x1b[3~"), true
	case "F1":
		return []byte("\x1bOP"), true
	case "F2":
		return []byte("\x1bOQ"), true
	case "F3":
		return []byte("\x1bOR"), true
	case "F4":
		return []byte("\x1bOS"), true
	case "F5":
		return []byte("\x1b[15~"), true
	case "F6":
		return []byte("\x1b[17~"), true
	case "F7":
		return []byte("\x1b[18~"), true
	case "F8":
		return []byte("\x1b[19~"), true
	case "F9":
		return []byte("\x1b[20~"), true
	case "F10":
		return []byte("\x1b[21~"), true
	case "F11":
		return []byte("\x1b[23~"), true
	case "F12":
		return []byte("\x1b[24~"), true
	}
	// Single printable character (tmux also names these verbatim).
	if len(name) == 1 && name[0] >= 0x20 && name[0] < 0x7f {
		return []byte(name), true
	}
	return nil, false
}

// decodeControlKey maps the character after "C-" to its control byte.
func decodeControlKey(ch string) ([]byte, bool) {
	// "C-Space" is the documented spelling of C-@ (NUL).
	if ch == "Space" {
		return []byte{0x00}, true
	}
	if len(ch) != 1 {
		return nil, false
	}
	switch c := ch[0]; {
	case c >= 'a' && c <= 'z':
		return []byte{c - 'a' + 1}, true
	case c >= 'A' && c <= 'Z':
		return []byte{c - 'A' + 1}, true
	case c == ' ':
		return []byte{0x00}, true
	case c == '[':
		return []byte{0x1b}, true
	case c == '\\':
		return []byte{0x1c}, true
	case c == ']':
		return []byte{0x1d}, true
	case c == '^':
		return []byte{0x1e}, true
	case c == '_':
		return []byte{0x1f}, true
	case c == '?':
		return []byte{0x7f}, true
	}
	return nil, false
}

// ParseTmuxKeyBindings parses `tmux list-keys` output. Two formats exist:
// tmux ≥2.9 prints `bind-key [-r] [-N note…] -T table key command…`, older
// versions print `bind-key [-r] key command…` with the prefix table implied.
// Notes (rare) are skipped; malformed lines are dropped.
func ParseTmuxKeyBindings(out string) []TmuxKeyBinding {
	var keys []TmuxKeyBinding
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		tokens := strings.Fields(line)
		if len(tokens) < 3 || tokens[0] != "bind-key" {
			continue
		}
		rest := tokens[1:]
		table := ""
		for len(rest) > 0 {
			t := rest[0]
			if t == "-r" {
				rest = rest[1:]
				continue
			}
			if t == "-N" {
				// Note text runs to the next flag; skip it whole.
				rest = rest[1:]
				for len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
					rest = rest[1:]
				}
				continue
			}
			if t == "-T" && len(rest) > 1 {
				table = rest[1]
				rest = rest[2:]
				continue
			}
			break
		}
		if len(rest) < 2 {
			continue
		}
		if table == "" {
			table = "prefix"
		}
		keys = append(keys, TmuxKeyBinding{
			Table:   table,
			Key:     unescapeTmuxKey(rest[0]),
			Command: strings.Join(rest[1:], " "),
		})
	}
	return keys
}

// unescapeTmuxKey resolves the backslash escapes tmux ≥3.4 prints in
// list-keys output for special characters: '"' becomes \", '#' becomes \#,
// and so on. Backslash-escape processing is generic (\" → ", \\ → \); a
// trailing lone backslash passes through untouched.
func unescapeTmuxKey(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			c = s[i]
		}
		b.WriteByte(c)
	}
	return b.String()
}

// RunOneShotCommand runs command in a separate, non-interactive exec channel
// on the session's SSH connection and returns stdout. Requires a connected
// session; the interactive terminal stream is untouched.
func (s *SSHSession) RunOneShotCommand(command string, timeout time.Duration) (string, error) {
	ref, err := s.acquireFileClient()
	if err != nil {
		return "", err
	}
	defer ref.release()
	out, err := sshRunCommand(ref.client, command, "", timeout)
	return out, enrichOneShotError(err)
}

// enrichOneShotError appends the command's captured stderr to a failed
// one-shot run. exec.Output parks stderr on ExitError.Stderr, but its Error()
// is just "exit status N" — tmux writes the useful detail ("duplicate
// session: work", "no current client" etc.) to stderr, and the sidebar would
// otherwise show the bare status alone. The SSH path is handled inside
// sshRunCommand (the fork's ssh.ExitError carries no Stderr).
func enrichOneShotError(err error) error {
	if err == nil {
		return nil
	}
	var stderr string
	if e, ok := err.(*exec.ExitError); ok {
		stderr = strings.TrimSpace(string(e.Stderr))
	}
	if stderr == "" || strings.Contains(err.Error(), stderr) {
		return err
	}
	return fmt.Errorf("%w: %s", err, stderr)
}

// shellQuoteTmuxAttach quotes a session name for a `tmux attach -t` line
// typed into a shell (post-login script). Mirrors shellEscape: single-quote
// wrapping with POSIX escape.
func shellQuoteTmuxAttach(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "'\\''") + "'"
}

// BuildTmuxAttachScript returns the post-login script line that attaches a
// session in the terminal's own shell (plain tmux attach, not control mode).
func BuildTmuxAttachScript(name string) string {
	return fmt.Sprintf("tmux attach -t %s", shellQuoteTmuxAttach(name))
}
