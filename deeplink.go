package main

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ys-ll/uniterm/backend/log"
)

const (
	deepLinkScheme = "uniterm"

	// telnetConsoleScheme and gns3TelnetScheme are the console-link schemes
	// hosted by EVE-NG and the GNS3 web UI. They are handled by the same
	// launch path as uniterm:// (see TelnetConsole below), not by a second
	// protocol stack: one queue, one ready handshake, one frontend event.
	telnetConsoleScheme = "telnet"
	gns3TelnetScheme    = "gns3+telnet"

	// maxPendingDeepLinks caps the cold-start queue so a page that fires
	// hundreds of console links while the app boots cannot grow it without
	// bound. maxConsoleURLLen rejects oversized URLs before parsing, and
	// maxConsoleNameRunes caps a link-supplied tab title.
	maxPendingDeepLinks = 64
	maxConsoleURLLen    = 2048
	maxConsoleNameRunes = 64
)

// LaunchOptions holds parsed CLI flags and deep-link arguments from either
// initial startup (os.Args) or a second-instance handoff.
type LaunchOptions struct {
	StartInTray         bool
	StartMCP            bool
	ExitWhenDone        bool
	InstallProtoHandler bool
	ForceNewInstance    bool
	DeepLinkURL         string
	// TelnetURLs keeps every telnet:// / gns3+telnet:// link in argv order: a
	// GNS3 page can hand over several consoles at once, and unlike the single
	// uniterm:// action they are not mutually exclusive.
	TelnetURLs []string
	// MobaXterm-compatible CLI launch targets (issue #1831):
	//   -newtab "<command>"   open a new tab in an existing instance (or start one)
	//   -exec "<command>"     always launch a new instance and execute command
	//   -bookmark "<name>"    open a saved connection by ConnectionConfig.Name
	NewTabCommands []string
	ExecCommands   []string
	Bookmarks      []string
}

// HasLaunchAction reports whether opts requests any GUI session, deep link, or
// service action beyond one-shot CLI utilities like -installprotohandler.
func (o LaunchOptions) HasLaunchAction() bool {
	return o.StartInTray || o.StartMCP || o.DeepLinkURL != "" ||
		len(o.TelnetURLs) > 0 || len(o.NewTabCommands) > 0 ||
		len(o.ExecCommands) > 0 || len(o.Bookmarks) > 0
}

// TelnetConsole is a validated telnet:// console link. Only the endpoint and
// an optional display name (?name= / ?title=, e.g. GNS3's %d node name) are
// kept: userinfo, path and every other query key are dropped, so an external
// link can never carry credentials or anything else into the session.
type TelnetConsole struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	Name string `json:"name,omitempty"`
}

// DeepLinkConnection carries validated connection parameters decoded from
// uniterm://quick (transient session) or uniterm://new (pre-filled form).
// Plaintext secrets (password/key/userinfo) are never accepted from external
// URLs; authentication uses an existing Identity Vault entry or interactive/agent auth.
type DeepLinkConnection struct {
	Type     string `json:"type"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	User     string `json:"user,omitempty"`
	Name     string `json:"name,omitempty"`
	Identity string `json:"identity,omitempty"`
	Group    string `json:"group,omitempty"`
}

// DeepLinkAction is a validated, safe action decoded from a launch URL or
// local CLI arguments. External URLs (uniterm://) are deliberately limited to
// non-destructive UI / lifecycle operations: they never execute shell commands
// or bypass MCP approval gates. CLI-only actions ("cli-ssh", "cli-local",
// "bookmark") are only produced from local argv (-newtab / -exec / -bookmark).
type DeepLinkAction struct {
	Action       string `json:"action"` // "start" | "mcp-start" | "open" | "settings" | "telnet-open" | "quick-connect" | "new-connection" | "cli-ssh" | "cli-local" | "bookmark"
	ConnectionID string `json:"connectionId,omitempty"`
	BookmarkName string `json:"bookmarkName,omitempty"`
	Section      string `json:"section,omitempty"`
	Tray         bool   `json:"tray,omitempty"`
	ExitWhenDone bool   `json:"exitWhenDone,omitempty"`
	// Telnet carries the endpoint for "telnet-open" and is empty otherwise.
	Telnet *TelnetConsole `json:"telnet,omitempty"`
	// Connection carries validated parameters for "quick-connect" and "new-connection".
	Connection *DeepLinkConnection `json:"connection,omitempty"`
	// SSH carries the parsed native SSH target for "cli-ssh".
	SSH *CLISSHConfig `json:"ssh,omitempty"`
	// Local carries the fallback local-terminal command for "cli-local".
	Local *CLILocalCommand `json:"local,omitempty"`
}

// parseLaunchArgs extracts supported CLI flags, MobaXterm-compatible launch
// parameters, the first uniterm:// URL and every console URL from a raw
// argument slice (os.Args[1:] or SecondInstanceData.Args).
func parseLaunchArgs(args []string) LaunchOptions {
	var opts LaunchOptions
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		if arg == "" {
			continue
		}
		lower := strings.ToLower(arg)

		// Support both "-flag value" and "-flag=value" (single or double dash)
		// for value-taking MobaXterm-compatible flags.
		if name, val, ok := splitCLIValueFlag(arg); ok {
			switch name {
			case "newtab":
				if val != "" && len(opts.NewTabCommands) < maxPendingDeepLinks {
					opts.NewTabCommands = append(opts.NewTabCommands, val)
				}
				continue
			case "exec":
				if val != "" && len(opts.ExecCommands) < maxPendingDeepLinks {
					opts.ExecCommands = append(opts.ExecCommands, val)
				}
				continue
			case "bookmark":
				if val != "" && len(opts.Bookmarks) < maxPendingDeepLinks {
					opts.Bookmarks = append(opts.Bookmarks, val)
				}
				continue
			}
		}

		switch lower {
		case "--minimized", "--tray", "-hideterm", "--hideterm":
			opts.StartInTray = true
		case "--start-mcp", "--mcp":
			opts.StartMCP = true
		case "-exitwhendone", "--exitwhendone":
			opts.ExitWhenDone = true
		case "-installprotohandler", "--installprotohandler":
			opts.InstallProtoHandler = true
		case "-newtab", "--newtab":
			if i+1 < len(args) {
				i++
				if val := strings.TrimSpace(args[i]); val != "" && len(opts.NewTabCommands) < maxPendingDeepLinks {
					opts.NewTabCommands = append(opts.NewTabCommands, val)
				}
			}
		case "-exec", "--exec":
			if i+1 < len(args) {
				i++
				if val := strings.TrimSpace(args[i]); val != "" && len(opts.ExecCommands) < maxPendingDeepLinks {
					opts.ExecCommands = append(opts.ExecCommands, val)
				}
			}
		case "-bookmark", "--bookmark":
			if i+1 < len(args) {
				i++
				if val := strings.TrimSpace(args[i]); val != "" && len(opts.Bookmarks) < maxPendingDeepLinks {
					opts.Bookmarks = append(opts.Bookmarks, val)
				}
			}
		default:
			if isConsoleScheme(arg) {
				if len(opts.TelnetURLs) < maxPendingDeepLinks {
					opts.TelnetURLs = append(opts.TelnetURLs, arg)
				}
				continue
			}
			if opts.DeepLinkURL == "" && strings.HasPrefix(lower, deepLinkScheme+"://") {
				opts.DeepLinkURL = arg
			}
		}
	}
	// -exec always launches a new instance. -bookmark combined with
	// -exitwhendone also uses a dedicated instance so finishing the session
	// never closes an already-running main uniTerm window.
	opts.ForceNewInstance = len(opts.ExecCommands) > 0 || (opts.ExitWhenDone && len(opts.Bookmarks) > 0)
	return opts
}

// splitCLIValueFlag parses "-name=value" or "--name=value" for known CLI flags.
func splitCLIValueFlag(arg string) (name, val string, ok bool) {
	if !strings.HasPrefix(arg, "-") {
		return "", "", false
	}
	trimmed := strings.TrimLeft(arg, "-")
	eq := strings.IndexByte(trimmed, '=')
	if eq <= 0 {
		return "", "", false
	}
	return strings.ToLower(trimmed[:eq]), strings.TrimSpace(trimmed[eq+1:]), true
}

// isConsoleScheme reports whether raw starts with one of the console-link
// schemes. Cheaper than url.Parse and used to route an argument before any
// validation happens.
func isConsoleScheme(raw string) bool {
	i := strings.Index(raw, "://")
	if i <= 0 {
		return false
	}
	scheme := raw[:i]
	return strings.EqualFold(scheme, telnetConsoleScheme) ||
		strings.EqualFold(scheme, gns3TelnetScheme)
}

// parseTelnetConsole validates a telnet://host[:port] console link. Anything
// a browser or a page could smuggle in beyond the endpoint is either rejected
// (bad host, bad port, oversized URL) or dropped (path, userinfo, extra query
// keys).
func parseTelnetConsole(raw string) (DeepLinkAction, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DeepLinkAction{}, fmt.Errorf("empty console URL")
	}
	if len(trimmed) > maxConsoleURLLen {
		return DeepLinkAction{}, fmt.Errorf("console URL exceeds %d bytes", maxConsoleURLLen)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return DeepLinkAction{}, fmt.Errorf("invalid console URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, telnetConsoleScheme) &&
		!strings.EqualFold(u.Scheme, gns3TelnetScheme) {
		return DeepLinkAction{}, fmt.Errorf("unsupported console scheme %q", u.Scheme)
	}
	host := u.Hostname() // strips the brackets of an IPv6 literal
	if !validConsoleHost(host) {
		return DeepLinkAction{}, fmt.Errorf("invalid console host %q", host)
	}
	port := 23
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return DeepLinkAction{}, fmt.Errorf("invalid console port %q", p)
		}
		port = n
	}
	q := u.Query()
	name := q.Get("name")
	if name == "" {
		name = q.Get("title")
	}
	return DeepLinkAction{
		Action: "telnet-open",
		Telnet: &TelnetConsole{Host: host, Port: port, Name: sanitizeConsoleName(name)},
	}, nil
}

// sanitizeConsoleName drops control characters, collapses whitespace and caps
// the length of a link-supplied tab title.
func sanitizeConsoleName(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.Join(strings.Fields(s), " ") {
		if unicode.IsControl(r) || r == utf8.RuneError {
			continue
		}
		if n >= maxConsoleNameRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// validConsoleHost accepts an IP literal (IPv6 optionally zoned) or a plain
// DNS-style hostname. Names are checked label by label so path-like or
// degenerate hosts ("..", ".", "a..b") are rejected rather than turned into
// a dial target.
func validConsoleHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if strings.Contains(h, ":") {
		addr := h
		if i := strings.IndexByte(h, '%'); i >= 0 {
			addr = h[:i]
		}
		return net.ParseIP(addr) != nil
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
				r == '-', r == '_':
			default:
				return false
			}
		}
	}
	return true
}

// defaultPortForProtocol returns the standard TCP/UDP port for supported
// remote connection types, or 0 when no default applies (e.g. raw tcp).
func defaultPortForProtocol(proto string) int {
	switch proto {
	case "ssh", "sftp", "mosh":
		return 22
	case "telnet":
		return 23
	case "rdp":
		return 3389
	case "vnc", "spice":
		return 5900
	case "winrm":
		return 5985
	default:
		return 0
	}
}

func isSupportedDeepLinkConnType(proto string) bool {
	switch proto {
	case "ssh", "telnet", "mosh", "tcp", "rdp", "vnc", "spice", "sftp", "winrm":
		return true
	default:
		return false
	}
}

// sanitizeDeepLinkField trims, strips control characters, and caps length for
// non-title deep link fields (username, identity reference, group reference).
func sanitizeDeepLinkField(s string, maxRunes int) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) || r == utf8.RuneError {
			continue
		}
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

func parseDeepLinkConnection(q url.Values, requireHost bool) (*DeepLinkConnection, error) {
	proto := strings.ToLower(strings.TrimSpace(q.Get("type")))
	if proto == "" {
		proto = "ssh"
	}
	if !isSupportedDeepLinkConnType(proto) {
		return nil, fmt.Errorf("unsupported connection type %q", proto)
	}
	host := strings.TrimSpace(q.Get("host"))
	if host != "" {
		if !validConsoleHost(host) {
			return nil, fmt.Errorf("invalid host %q", host)
		}
	} else if requireHost {
		return nil, fmt.Errorf("missing host")
	}
	port := defaultPortForProtocol(proto)
	if rawPort := strings.TrimSpace(q.Get("port")); rawPort != "" {
		n, err := strconv.Atoi(rawPort)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("invalid port %q", rawPort)
		}
		port = n
	} else if requireHost && port == 0 {
		return nil, fmt.Errorf("port is required for %s connections", proto)
	}
	name := q.Get("name")
	if name == "" {
		name = q.Get("title")
	}
	identity := q.Get("identity")
	if identity == "" {
		identity = q.Get("identityId")
	}
	if identity == "" {
		identity = q.Get("identity_id")
	}
	group := q.Get("group")
	if group == "" {
		group = q.Get("groupId")
	}
	if group == "" {
		group = q.Get("group_id")
	}
	return &DeepLinkConnection{
		Type:     proto,
		Host:     host,
		Port:     port,
		User:     sanitizeDeepLinkField(q.Get("user"), 64),
		Name:     sanitizeConsoleName(name),
		Identity: sanitizeDeepLinkField(identity, 128),
		Group:    sanitizeDeepLinkField(group, 128),
	}, nil
}

// parseDeepLink validates and normalizes a uniterm:// URL into a safe action.
//
// Supported forms:
//   - uniterm:// or uniterm://start[?tray=1|minimized=1]
//   - uniterm://mcp or uniterm://mcp/start[?tray=1|minimized=1]
//   - uniterm://mcp/settings
//   - uniterm://open?id=<connId> or uniterm://open/<connId>
//   - uniterm://connect?id=<connId> or uniterm://connect/<connId>
//   - uniterm://quick?type=ssh&host=<h>[&port=22&user=<u>&identity=<id|name>&name=<n>] (alias: temp)
//   - uniterm://new?type=ssh&host=<h>[&port=22&user=<u>&identity=<id|name>&group=<g>&name=<n>]
//   - uniterm://settings[?section=<name>] or uniterm://settings/<name>
func parseDeepLink(raw string) (DeepLinkAction, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DeepLinkAction{}, fmt.Errorf("empty deep link URL")
	}
	if len(trimmed) > maxConsoleURLLen {
		return DeepLinkAction{}, fmt.Errorf("deep link URL exceeds %d bytes", maxConsoleURLLen)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return DeepLinkAction{}, fmt.Errorf("invalid deep link URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, deepLinkScheme) {
		return DeepLinkAction{}, fmt.Errorf("unsupported scheme %q", u.Scheme)
	}

	q := u.Query()
	tray := isTruthyQueryParam(q.Get("tray")) || isTruthyQueryParam(q.Get("minimized"))
	host := strings.ToLower(strings.TrimSpace(u.Host))
	path := strings.Trim(u.Path, "/")
	pathLower := strings.ToLower(path)

	switch host {
	case "", "start", "show":
		return DeepLinkAction{Action: "start", Tray: tray}, nil

	case "mcp":
		switch pathLower {
		case "", "start":
			return DeepLinkAction{Action: "mcp-start", Tray: tray}, nil
		case "settings":
			return DeepLinkAction{Action: "settings", Section: "mcp"}, nil
		default:
			return DeepLinkAction{}, fmt.Errorf("unsupported mcp deep link path %q", path)
		}

	case "open", "connect":
		id := strings.TrimSpace(q.Get("id"))
		if id == "" {
			id = strings.TrimSpace(path)
		}
		if id == "" {
			return DeepLinkAction{}, fmt.Errorf("missing connection id in %q", raw)
		}
		return DeepLinkAction{Action: "open", ConnectionID: id}, nil

	case "quick", "temp":
		conn, err := parseDeepLinkConnection(q, true)
		if err != nil {
			return DeepLinkAction{}, fmt.Errorf("invalid quick-connect deep link: %w", err)
		}
		return DeepLinkAction{Action: "quick-connect", Connection: conn}, nil

	case "new":
		conn, err := parseDeepLinkConnection(q, false)
		if err != nil {
			return DeepLinkAction{}, fmt.Errorf("invalid new-connection deep link: %w", err)
		}
		return DeepLinkAction{Action: "new-connection", Connection: conn}, nil

	case "settings":
		section := strings.TrimSpace(q.Get("section"))
		if section == "" {
			section = strings.TrimSpace(path)
		}
		return DeepLinkAction{Action: "settings", Section: section}, nil

	default:
		return DeepLinkAction{}, fmt.Errorf("unsupported deep link host %q", host)
	}
}

// parseLaunchURL routes a launch URL to the parser for its scheme. Both the
// uniterm:// actions and the console links share the queue and the
// app:deeplink event, so callers only ever deal with a DeepLinkAction.
func parseLaunchURL(raw string) (DeepLinkAction, error) {
	if isConsoleScheme(strings.TrimSpace(raw)) {
		return parseTelnetConsole(raw)
	}
	return parseDeepLink(raw)
}

func isTruthyQueryParam(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// applyLaunchOptions applies cold-start CLI flags and launch URLs to App
// before the Wails window is created and stores are initialized.
func (a *App) applyLaunchOptions(opts LaunchOptions) {
	if opts.StartInTray {
		a.startHidden = true
	}
	if opts.StartMCP {
		a.forceStartMCP = true
	}

	var queued []DeepLinkAction
	if opts.DeepLinkURL != "" {
		action, err := parseDeepLink(opts.DeepLinkURL)
		if err != nil {
			log.Writef("deeplink: ignoring launch URL %q: %v", opts.DeepLinkURL, err)
		} else {
			log.Writef("deeplink: cold-start action=%s connId=%s section=%s tray=%v",
				action.Action, action.ConnectionID, action.Section, action.Tray)
			if action.Tray {
				a.startHidden = true
			}
			switch action.Action {
			case "mcp-start":
				a.forceStartMCP = true
			case "open", "settings", "quick-connect", "new-connection":
				a.startHidden = false
				queued = append(queued, action)
			}
		}
	}
	// Console links always surface the window: the user clicked a device in
	// EVE-NG or GNS3 and expects its tab, not a tray icon.
	for _, raw := range opts.TelnetURLs {
		action, err := parseTelnetConsole(raw)
		if err != nil {
			log.Writef("deeplink: ignoring console URL: %v", err)
			continue
		}
		log.Writef("deeplink: cold-start console %s:%d name=%q",
			action.Telnet.Host, action.Telnet.Port, action.Telnet.Name)
		a.startHidden = false
		queued = append(queued, action)
	}

	// MobaXterm-compatible CLI actions (-newtab / -exec / -bookmark).
	// Note: -hideterm (StartInTray) is intentionally respected if explicitly
	// combined with CLI actions; only uniterm:// open and console clicks
	// override tray.
	exitWhenDone := opts.ExitWhenDone && opts.ForceNewInstance
	cliActions := buildCLIActions(opts, exitWhenDone)
	queued = append(queued, cliActions...)

	argvURLs := make([]string, 0, len(opts.TelnetURLs)+1)
	argvURLs = append(argvURLs, opts.DeepLinkURL)
	argvURLs = append(argvURLs, opts.TelnetURLs...)
	a.noteArgvURLs(argvURLs...)

	if len(queued) == 0 {
		return
	}
	a.deepLinkMu.Lock()
	a.pendingDeepLinks = appendDeepLink(a.pendingDeepLinks, queued...)
	a.deepLinkMu.Unlock()
}

// buildCLIActions converts -newtab, -exec, and -bookmark arguments into
// DeepLinkActions while keeping raw command strings out of logs.
func buildCLIActions(opts LaunchOptions, exitWhenDone bool) []DeepLinkAction {
	var actions []DeepLinkAction
	commands := make([]string, 0, len(opts.NewTabCommands)+len(opts.ExecCommands))
	commands = append(commands, opts.NewTabCommands...)
	commands = append(commands, opts.ExecCommands...)

	for _, cmd := range commands {
		action, err := parseCLICommand(cmd)
		if err != nil {
			log.Writef("cli: ignoring command: %v", err)
			continue
		}
		action.ExitWhenDone = exitWhenDone
		logCLIAction(action)
		actions = append(actions, action)
	}
	for _, name := range opts.Bookmarks {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			continue
		}
		action := DeepLinkAction{
			Action:       "bookmark",
			BookmarkName: trimmed,
			ExitWhenDone: exitWhenDone,
		}
		logCLIAction(action)
		actions = append(actions, action)
	}
	return actions
}

// logCLIAction logs a sanitized summary of a CLI launch action without ever
// writing raw command lines or potential secrets to the log file.
func logCLIAction(action DeepLinkAction) {
	switch action.Action {
	case "cli-ssh":
		if action.SSH != nil {
			log.Writef("cli: action=cli-ssh host=%s port=%d user=%q hasKey=%v hasRemoteCmd=%v exitWhenDone=%v",
				action.SSH.Host, action.SSH.Port, action.SSH.User,
				action.SSH.KeyPath != "", action.SSH.RemoteCommand != "", action.ExitWhenDone)
		}
	case "telnet-open":
		if action.Telnet != nil {
			log.Writef("cli: action=telnet-open host=%s port=%d exitWhenDone=%v",
				action.Telnet.Host, action.Telnet.Port, action.ExitWhenDone)
		}
	case "cli-local":
		log.Writef("cli: action=cli-local exitWhenDone=%v", action.ExitWhenDone)
	case "bookmark":
		log.Writef("cli: action=bookmark name=%q exitWhenDone=%v", action.BookmarkName, action.ExitWhenDone)
	}
}

// appendDeepLink appends actions to a queue, dropping the oldest entries once
// maxPendingDeepLinks is reached so a flood of links cannot grow it without
// bound. Callers hold deepLinkMu.
func appendDeepLink(pending []DeepLinkAction, actions ...DeepLinkAction) []DeepLinkAction {
	pending = append(pending, actions...)
	if over := len(pending) - maxPendingDeepLinks; over > 0 {
		pending = append([]DeepLinkAction(nil), pending[over:]...)
	}
	return pending
}

// noteArgvURLs remembers the launch URLs parsed from argv so the identical
// ApplicationLaunchedWithUrl that Windows and Linux deliver for a single URL
// argument (Wails emits it whenever os.Args has exactly one "://" argument)
// is recognized as an echo of the same click rather than a second one.
func (a *App) noteArgvURLs(raws ...string) {
	var urls []string
	for _, raw := range raws {
		if raw = strings.TrimSpace(raw); raw != "" {
			urls = append(urls, raw)
		}
	}
	if len(urls) == 0 {
		return
	}
	a.launchEchoMu.Lock()
	if a.launchEcho == nil {
		a.launchEcho = make(map[string]struct{}, len(urls))
	}
	for _, u := range urls {
		a.launchEcho[u] = struct{}{}
	}
	a.launchEchoMu.Unlock()
}

// isArgvEcho reports whether raw was already handled from argv during cold
// start, consuming the entry either way.
func (a *App) isArgvEcho(raw string) bool {
	a.launchEchoMu.Lock()
	defer a.launchEchoMu.Unlock()
	if _, ok := a.launchEcho[raw]; !ok {
		return false
	}
	delete(a.launchEcho, raw)
	return true
}

// handleSecondInstance routes CLI flags and launch URLs forwarded by a
// second GUI launch through Wails' SingleInstance lock.
func (a *App) handleSecondInstance(args []string) {
	opts := parseLaunchArgs(args)
	if opts.StartMCP {
		go a.ensureMCPRunningAsync()
	}
	cliActions := buildCLIActions(opts, false)
	if opts.DeepLinkURL != "" || len(opts.TelnetURLs) > 0 || len(cliActions) > 0 {
		// Each link is independent: a console link or CLI command must not
		// swallow the uniterm:// action that happened to share the same argv.
		if opts.DeepLinkURL != "" {
			a.handleDeepLinkURL(opts.DeepLinkURL)
		}
		for _, raw := range opts.TelnetURLs {
			a.handleDeepLinkURL(raw)
		}
		if len(cliActions) > 0 {
			if !opts.StartInTray {
				showMainWindow(a.window)
			}
			for _, action := range cliActions {
				a.dispatchDeepLinkToFrontend(action)
			}
		}
		return
	}
	if !opts.StartInTray {
		showMainWindow(a.window)
	}
}

// handleDeepLinkURL executes a launch URL received while the app is already
// running (via SingleInstance or ApplicationLaunchedWithUrl).
func (a *App) handleDeepLinkURL(raw string) {
	if a.isArgvEcho(strings.TrimSpace(raw)) {
		log.Writef("deeplink: ignoring argv echo of %q", raw)
		return
	}
	action, err := parseLaunchURL(raw)
	if err != nil {
		log.Writef("deeplink: ignoring URL %q: %v", raw, err)
		return
	}
	log.Writef("deeplink: handling action=%s connId=%s section=%s tray=%v",
		action.Action, action.ConnectionID, action.Section, action.Tray)

	switch action.Action {
	case "start":
		if !action.Tray {
			showMainWindow(a.window)
		}
	case "mcp-start":
		go a.ensureMCPRunningAsync()
		if !action.Tray {
			showMainWindow(a.window)
		}
	case "open", "settings", "telnet-open", "quick-connect", "new-connection":
		showMainWindow(a.window)
		a.dispatchDeepLinkToFrontend(action)
	}
}

func (a *App) ensureMCPRunningAsync() {
	if err := a.EnsureMCPRunning(); err != nil {
		log.Writef("deeplink: EnsureMCPRunning failed: %v", err)
		a.emit("app:startup-error", "MCP server: "+err.Error())
	}
}

func (a *App) dispatchDeepLinkToFrontend(action DeepLinkAction) {
	a.deepLinkMu.Lock()
	if !a.deepLinkReady {
		a.pendingDeepLinks = appendDeepLink(a.pendingDeepLinks, action)
		a.deepLinkMu.Unlock()
		return
	}
	a.deepLinkMu.Unlock()
	a.emit("app:deeplink", action)
}

// markDeepLinkReady is invoked once the frontend has mounted its app:deeplink
// listener and loaded connections, flushing any queued cold-start actions in
// arrival order.
func (a *App) markDeepLinkReady() {
	a.deepLinkMu.Lock()
	a.deepLinkReady = true
	pending := a.pendingDeepLinks
	a.pendingDeepLinks = nil
	a.deepLinkMu.Unlock()
	// Every argv URL has been turned into a queued action by now, so any echo
	// still outstanding will arrive as a duplicate: stop matching them, or a
	// link clicked later with the same endpoint would be swallowed.
	a.launchEchoMu.Lock()
	a.launchEcho = nil
	a.launchEchoMu.Unlock()
	for _, action := range pending {
		a.emit("app:deeplink", action)
	}
}
