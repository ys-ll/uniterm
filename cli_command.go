package main

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// errCLIPasswordForbidden is returned when a CLI command attempts to pass a
// password on argv (e.g. user:pass@host or --password). Callers must never
// fall back to running such commands in a local shell or log the raw input.
var errCLIPasswordForbidden = errors.New("passwords must not be passed on the command line")

// CLISSHConfig holds a validated SSH target parsed from a -newtab / -exec
// command string. It intentionally has no Password field: credentials come
// from saved connections, identities, OS keychain, or interactive prompt.
type CLISSHConfig struct {
	Host          string `json:"host"`
	Port          int    `json:"port"`
	User          string `json:"user,omitempty"`
	KeyPath       string `json:"keyPath,omitempty"`
	RemoteCommand string `json:"remoteCommand,omitempty"`
	EnableX11     bool   `json:"enableX11,omitempty"`
}

// CLILocalCommand holds a fallback command to run in a local terminal tab when
// a -newtab / -exec command is not recognized as a native protocol (e.g. ssh
// or telnet). Only reachable from local CLI argv, never from uniterm:// URLs.
type CLILocalCommand struct {
	Command string `json:"command"`
}

// parseCLICommand parses a MobaXterm-style -newtab / -exec command string.
//
// Known protocols (ssh, telnet) are converted into native uniTerm sessions so
// they connect directly without spawning an external client. Unrecognized
// commands fall back to running in a local terminal tab. Commands that attempt
// to pass a password on the command line are rejected outright.
func parseCLICommand(raw string) (DeepLinkAction, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DeepLinkAction{}, fmt.Errorf("empty CLI command")
	}
	tokens := splitCLICommand(trimmed)
	if len(tokens) == 0 {
		return DeepLinkAction{}, fmt.Errorf("empty CLI command")
	}

	prog := normalizeCLIProgram(tokens[0])
	switch prog {
	case "ssh":
		action, fallback, err := parseSSHCLICommand(tokens[1:])
		if err != nil {
			return DeepLinkAction{}, err
		}
		if !fallback {
			return action, nil
		}
		return DeepLinkAction{
			Action: "cli-local",
			Local:  &CLILocalCommand{Command: trimmed},
		}, nil

	case "telnet":
		action, fallback, err := parseTelnetCLICommand(tokens[1:])
		if err != nil {
			return DeepLinkAction{}, err
		}
		if !fallback {
			return action, nil
		}
		return DeepLinkAction{
			Action: "cli-local",
			Local:  &CLILocalCommand{Command: trimmed},
		}, nil

	default:
		return DeepLinkAction{
			Action: "cli-local",
			Local:  &CLILocalCommand{Command: trimmed},
		}, nil
	}
}

// normalizeCLIProgram extracts a lowercase command name without path or .exe.
func normalizeCLIProgram(tok string) string {
	// Handle both Windows and POSIX path separators regardless of host OS.
	idx := strings.LastIndexAny(tok, `/\`)
	base := tok
	if idx >= 0 {
		base = tok[idx+1:]
	}
	base = strings.ToLower(strings.TrimSpace(base))
	base = strings.TrimSuffix(base, ".exe")
	return base
}

// splitCLICommand splits a command string into argv-style tokens while
// preserving quoted segments and Windows file paths (e.g. C:\Users\a\id_rsa).
func splitCLICommand(s string) []string {
	var tokens []string
	var cur strings.Builder
	inToken := false
	var quote byte

	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' && c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				cur.WriteByte(s[i+1])
				i++
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			cur.WriteByte(c)
			continue
		}

		switch c {
		case ' ', '\t', '\r', '\n':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
		case '"', '\'':
			quote = c
			inToken = true
		default:
			cur.WriteByte(c)
			inToken = true
		}
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// parseSSHCLICommand parses OpenSSH-style arguments into a native cli-ssh
// action. Returns (action, fallback=true, nil) when unsupported OpenSSH flags
// (such as -L/-D/-J/-o) are present so the caller can fall back to a local
// terminal tab. Returns errCLIPasswordForbidden if a password is supplied.
func parseSSHCLICommand(args []string) (DeepLinkAction, bool, error) {
	cfg := CLISSHConfig{Port: 22}
	var positional []string
	endOfFlags := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endOfFlags && arg == "--" {
			endOfFlags = true
			continue
		}

		if !endOfFlags && strings.HasPrefix(arg, "-") && len(arg) > 1 {
			lower := strings.ToLower(arg)
			if lower == "-pw" || lower == "--password" || lower == "-password" ||
				strings.HasPrefix(lower, "--password=") || strings.HasPrefix(lower, "-password=") ||
				strings.HasPrefix(lower, "-pw=") {
				return DeepLinkAction{}, false, errCLIPasswordForbidden
			}

			// Long flags are not standard OpenSSH options — fall back to local shell.
			if strings.HasPrefix(arg, "--") {
				return DeepLinkAction{}, true, nil
			}

			// Parse one or more short flags (-p 2222, -p2222, -l user, -luser, -i key, -vvv, -tX).
			flags := arg[1:]
			for j := 0; j < len(flags); j++ {
				ch := flags[j]
				switch ch {
				case 'l', 'p', 'i':
					var val string
					if j+1 < len(flags) {
						val = flags[j+1:]
						j = len(flags) // consumed rest of flag token
					} else {
						if i+1 >= len(args) {
							return DeepLinkAction{}, false, fmt.Errorf("ssh flag -%c requires a value", ch)
						}
						i++
						val = args[i]
					}
					switch ch {
					case 'l':
						if strings.Contains(val, ":") {
							return DeepLinkAction{}, false, errCLIPasswordForbidden
						}
						cfg.User = strings.TrimSpace(val)
					case 'p':
						p, err := strconv.Atoi(strings.TrimSpace(val))
						if err != nil || p < 1 || p > 65535 {
							return DeepLinkAction{}, false, fmt.Errorf("invalid ssh port")
						}
						cfg.Port = p
					case 'i':
						cfg.KeyPath = filepath.Clean(strings.TrimSpace(val))
					}
				case 'X', 'Y':
					cfg.EnableX11 = true
				case '4', '6', 'A', 'a', 'C', 'f', 'g', 'k', 'M', 'N', 'n', 'q', 's', 'T', 't', 'V', 'v', 'x', 'y':
					// Accepted standard boolean flags that don't take a value.
				default:
					// Unsupported OpenSSH flag (e.g. -L, -R, -D, -J, -o, -F):
					// still scan remaining args for forbidden password flags
					// before falling back to a local terminal tab.
					if containsForbiddenPasswordArg(args[i+1:]) {
						return DeepLinkAction{}, false, errCLIPasswordForbidden
					}
					return DeepLinkAction{}, true, nil
				}
			}
			continue
		}

		positional = append(positional, arg)
		// Once a remote command token appears after the destination host,
		// stop parsing SSH flags so remote command flags (e.g. "ls -la")
		// are preserved verbatim instead of being interpreted as ssh flags.
		if len(positional) >= 2 {
			endOfFlags = true
		}
	}

	if len(positional) == 0 {
		return DeepLinkAction{}, false, fmt.Errorf("missing ssh host")
	}

	dest := positional[0]
	host, user, port, err := parseSSHDestination(dest)
	if err != nil {
		return DeepLinkAction{}, false, err
	}
	cfg.Host = host
	if user != "" && cfg.User == "" {
		cfg.User = user
	}
	if port > 0 && cfg.Port == 22 {
		cfg.Port = port
	}
	if len(positional) > 1 {
		cfg.RemoteCommand = strings.Join(positional[1:], " ")
	}

	return DeepLinkAction{
		Action: "cli-ssh",
		SSH:    &cfg,
	}, false, nil
}

// parseSSHDestination extracts host, optional user, and optional port from
// either "user@host", "host", "[::1]", or "ssh://user@host[:port]".
// Rejects any embedded password ("user:pass@host" or "ssh://user:pass@host").
func parseSSHDestination(dest string) (host, user string, port int, err error) {
	trimmed := strings.TrimSpace(dest)
	if trimmed == "" {
		return "", "", 0, fmt.Errorf("missing ssh host")
	}

	if strings.Contains(trimmed, "://") {
		u, parseErr := url.Parse(trimmed)
		if parseErr != nil || !strings.EqualFold(u.Scheme, "ssh") {
			return "", "", 0, fmt.Errorf("invalid ssh destination")
		}
		if u.User != nil {
			if _, hasPass := u.User.Password(); hasPass {
				return "", "", 0, errCLIPasswordForbidden
			}
			user = u.User.Username()
		}
		host = u.Hostname()
		if p := u.Port(); p != "" {
			n, convErr := strconv.Atoi(p)
			if convErr != nil || n < 1 || n > 65535 {
				return "", "", 0, fmt.Errorf("invalid ssh port")
			}
			port = n
		}
		if !validConsoleHost(host) {
			return "", "", 0, fmt.Errorf("invalid ssh host")
		}
		return host, user, port, nil
	}

	if at := strings.LastIndexByte(trimmed, '@'); at >= 0 {
		userPart := trimmed[:at]
		if strings.Contains(userPart, ":") {
			return "", "", 0, errCLIPasswordForbidden
		}
		user = strings.TrimSpace(userPart)
		trimmed = trimmed[at+1:]
	}

	// Strip brackets around IPv6 literals (e.g. "[::1]").
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		trimmed = trimmed[1 : len(trimmed)-1]
	}

	if !validConsoleHost(trimmed) {
		return "", "", 0, fmt.Errorf("invalid ssh host")
	}
	return trimmed, user, 0, nil
}

func containsForbiddenPasswordArg(args []string) bool {
	for _, a := range args {
		lower := strings.ToLower(strings.TrimSpace(a))
		if lower == "-pw" || lower == "--password" || lower == "-password" ||
			strings.HasPrefix(lower, "--password=") || strings.HasPrefix(lower, "-password=") ||
			strings.HasPrefix(lower, "-pw=") {
			return true
		}
	}
	return false
}

// parseTelnetCLICommand parses "telnet [host] [port]" into a native
// telnet-open action, reusing TelnetConsole validation.
func parseTelnetCLICommand(args []string) (DeepLinkAction, bool, error) {
	var positional []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return DeepLinkAction{}, true, nil
		}
		positional = append(positional, arg)
	}
	if len(positional) == 0 || len(positional) > 2 {
		return DeepLinkAction{}, true, nil
	}
	host := strings.TrimSpace(positional[0])
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if !validConsoleHost(host) {
		return DeepLinkAction{}, false, fmt.Errorf("invalid telnet host")
	}
	port := 23
	if len(positional) == 2 {
		p, err := strconv.Atoi(strings.TrimSpace(positional[1]))
		if err != nil || p < 1 || p > 65535 {
			return DeepLinkAction{}, false, fmt.Errorf("invalid telnet port")
		}
		port = p
	}
	return DeepLinkAction{
		Action: "telnet-open",
		Telnet: &TelnetConsole{Host: host, Port: port},
	}, false, nil
}
