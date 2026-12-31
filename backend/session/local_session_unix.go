//go:build !windows
// +build !windows

package session

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/creack/pty"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"

	"github.com/ys-ll/uniterm/backend/log"
)

// Mouse tracking escape sequences that terminal applications (e.g. opencode,
// vim, tmux) send to enable xterm mouse tracking. When an application exits
// without sending the corresponding disable sequences, the terminal is left
// in tracking mode and native text selection stops working. We detect these
// sequences in the output stream and automatically inject the reset when the
// user next presses Enter.
var (
	mouseTrackingEnableSeqs = [][]byte{
		[]byte("\x1b[?1000h"), // normal tracking
		[]byte("\x1b[?1002h"), // button-event tracking
		[]byte("\x1b[?1003h"), // any-event tracking
		[]byte("\x1b[?1004h"), // focus-event tracking
		[]byte("\x1b[?1005h"), // UTF-8 extended mode
		[]byte("\x1b[?1006h"), // SGR extended mode
		[]byte("\x1b[?1015h"), // urxvt extended mode
	}
	mouseTrackingDisableSeqs = [][]byte{
		[]byte("\x1b[?1000l"),
		[]byte("\x1b[?1002l"),
		[]byte("\x1b[?1003l"),
		[]byte("\x1b[?1004l"),
		[]byte("\x1b[?1005l"),
		[]byte("\x1b[?1006l"),
		[]byte("\x1b[?1015l"),
	}
	mouseTrackingReset = []byte("\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1004l\x1b[?1005l\x1b[?1006l\x1b[?1015l")
)

// updateMouseTrackingState scans data for mouse tracking enable/disable
// sequences and updates the session's tracking flag accordingly.
func (s *LocalSession) updateMouseTrackingState(data []byte) {
	for _, seq := range mouseTrackingEnableSeqs {
		if bytes.Contains(data, seq) {
			s.mouseTrackingEnabled.Store(true)
			return
		}
	}
	for _, seq := range mouseTrackingDisableSeqs {
		if bytes.Contains(data, seq) {
			s.mouseTrackingEnabled.Store(false)
			return
		}
	}
}

type LocalSession struct {
	baseSession
	cmd                  *exec.Cmd
	pty                  *os.File
	waitDone             chan struct{} // closed when cmd.Wait() returns
	quit                 chan struct{}
	quitOnce             sync.Once
	mouseTrackingEnabled atomic.Bool
	foregroundShell      string

	// Typed cwd-hook injection (same machinery as the Windows build). The
	// hook body is built at session start for bash/zsh/fish shells; the
	// OSC-7 scanner picks up reports either from the injected hook or from
	// the user's own prompt integration (e.g. iTerm2 shell integration).
	cwdHookShellBase string
	cwdHookBody      string
	hook             typedCwdHookState
	cwdHookRequested atomic.Bool
	osc7             osc7Scanner

	mu             sync.RWMutex
	enc            encoding.Encoding
	decoder        *encoding.Decoder
	encoder        *encoding.Encoder
	decodeLeftover []byte
	decodeScratch  []byte
	encScratch     []byte
}

func NewLocalSession(id string) *LocalSession {
	s := &LocalSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "local",
			status:      StatusDisconnected,
		},
		quit: make(chan struct{}),
		hook: newTypedCwdHookState(),
	}
	// Set a generous default size so the PTY is unlikely to scroll before
	// the frontend sends its first Resize() with the real dimensions.
	s.SetPendingSize(200, 60)
	return s
}

// ForegroundShell reports the configured shell for command completion detection.
// Unknown shells wait for the execution deadline instead of guessing from output.
func (s *LocalSession) ForegroundShell() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shell := strings.ReplaceAll(s.foregroundShell, `\`, "/")
	return strings.TrimSuffix(strings.ToLower(shellBasename(shell)), ".exe")
}

// ShellPath returns the shell executable path the session was started with.
func (s *LocalSession) ShellPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.foregroundShell
}

func (s *LocalSession) Connect(config ConnectionConfig) error {
	s.SetLogOnConnect(config.LogOnConnect)
	s.setStatus(StatusConnecting)

	shell := config.ShellPath
	if shell == "" {
		shell = defaultShell()
	}

	// Determine working directory: use config.Cwd if set, otherwise user home.
	workDir := config.Cwd
	if workDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			workDir = home
		}
	}

	s.title = shellName(shell)

	// Android/HarmonyOS fallback: if the selected shell can't be found in
	// PATH, use /system/bin/sh directly. We skip os.Stat because SELinux
	// may block stat on /system/bin even though exec is allowed (or vice
	// versa). If /system/bin/sh truly doesn't exist, pty.Start will return
	// a clear error.
	if _, err := exec.LookPath(shell); err != nil {
		shell = "/system/bin/sh"
	}

	s.cmd = exec.Command(shell, append(loginShellArgs(shell), splitShellArgs(config.ShellArgs)...)...)
	s.mu.Lock()
	s.foregroundShell = shell
	s.mu.Unlock()
	// Typed cwd hook for bash/zsh/fish shells; other shells stay passive
	// (OSC-7 from the user's own prompt integration). Optional — never fails
	// the session.
	if body, ok := buildShellCwdHookBody(shell); ok {
		s.mu.Lock()
		s.cwdHookShellBase = shellHookBase(shell)
		s.cwdHookBody = body
		s.mu.Unlock()
	}
	s.cmd.Env = ensureTerminalEnv(os.Environ(), ExplicitTermType(config.TermType))
	s.cmd.Dir = workDir

	ptyFile, err := pty.Start(s.cmd)
	if err != nil {
		s.setStatus(StatusError)
		return fmt.Errorf("start pty: %w", err)
	}
	s.mu.Lock()
	s.pty = ptyFile
	s.mu.Unlock()
	s.waitDone = make(chan struct{})

	// Run cmd.Wait in its own goroutine; the defer-close of waitDone lets
	// Disconnect join the wait. The goroutine must NOT call s.Disconnect() —
	// that would deadlock (Disconnect waits on waitDone, only closed by the
	// defer that fires AFTER Disconnect returns).
	go func() {
		defer close(s.waitDone)
		_ = s.cmd.Wait()
	}()

	s.setStatus(StatusConnected)

	if cols, rows := s.GetPendingSize(); cols > 0 && rows > 0 {
		_ = pty.Setsize(s.pty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	}

	s.startEmitLoop()
	go s.readLoop()
	go s.runPostLoginScript(config.PostLoginScript)

	return nil
}

// SetEncoding configures the character encoding for this session.
// name: "" / "utf-8" (passthrough) | "gbk" | "gb2312" | "gb18030" |
// "big5" | "shift-jis" | "euc-jp" | "euc-kr".
func (s *LocalSession) SetEncoding(name string) {
	enc := encodingByName(name)
	s.mu.Lock()
	s.enc = enc
	if enc == nil {
		s.decoder = nil
		s.encoder = nil
	} else {
		s.decoder = enc.NewDecoder()
		s.encoder = enc.NewEncoder()
	}
	s.decodeLeftover = nil
	s.mu.Unlock()
}

// decodeOutput converts a chunk of PTY bytes to UTF-8 using the configured
// decoder. Partial trailing multibyte sequences are buffered until the next
// call. Must only be called from the single readLoop goroutine.
func (s *LocalSession) decodeOutput(data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.decoder == nil {
		return data
	}
	s.decodeScratch = s.decodeScratch[:0]
	s.decodeScratch = append(s.decodeScratch, s.decodeLeftover...)
	s.decodeScratch = append(s.decodeScratch, data...)
	src := s.decodeScratch

	var out []byte
	dst := make([]byte, 8192)
	for {
		nDst, nSrc, err := s.decoder.Transform(dst, src, false)
		out = append(out, dst[:nDst]...)
		src = src[nSrc:]
		if err == transform.ErrShortDst {
			continue
		}
		break
	}
	if len(src) > 0 {
		s.decodeLeftover = append(s.decodeLeftover[:0], src...)
	} else {
		s.decodeLeftover = src[:0]
	}
	return out
}

// encodeInput converts user keystrokes (UTF-8) to the configured encoding
// before writing to the PTY. Each call handles a complete UTF-8 input.
func (s *LocalSession) encodeInput(data []byte) []byte {
	s.mu.RLock()
	encoder := s.encoder
	s.mu.RUnlock()
	if encoder == nil {
		return data
	}
	encoder.Reset()
	s.encScratch = s.encScratch[:0]
	nDst, _, err := encoder.Transform(s.encScratch, data, true)
	if err != nil && err != transform.ErrShortSrc {
		return data
	}
	return s.encScratch[:nDst]
}

func (s *LocalSession) readLoop() {
	// 16 KiB reused read buffer; emitData's callbacks copy the bytes, so
	// buf[:n] can be handed off without an extra append.
	buf := make([]byte, 16384)
	for {
		select {
		case <-s.quit:
			return
		default:
		}

		n, err := s.pty.Read(buf)
		if n > 0 {
			s.RecordReadActivity()
			data := append([]byte(nil), buf[:n]...)
			// OSC-7 extraction runs on the RAW byte stream, BEFORE decoding:
			// the sequence is pure ASCII while legacy codecs could mangle its
			// bytes. The cleaned remainder replaces the data downstream so
			// stripped sequences never render.
			cwd, cleaned, found := s.osc7.Feed(data)
			if found {
				recordSessionCwd(s.id, cwd)
				if TerminalCwdSink != nil {
					TerminalCwdSink(s.id, cwd)
				}
			}
			cleaned, armed, confirmed := s.hook.onOutput(cleaned)
			if armed {
				go s.writeCwdHookBody(s.hook.takeArmedBody())
			}
			if confirmed {
				s.hook.confirm()
				log.Writef("local: cwd hook confirmed via ready marker")
			}
			s.emitData(s.decodeOutput(cleaned))
			s.updateMouseTrackingState(cleaned)
		}
		if err != nil {
			// If the quit channel is already closed, another goroutine
			// (e.g. the Wait() goroutine) has already initiated disconnect;
			// the read error is a side-effect of the PTY being closed and
			// should be silently ignored.
			select {
			case <-s.quit:
				return
			default:
			}
			// If a terminal application enabled mouse tracking and then exited
			// without disabling it, reset tracking now that the process is gone
			// — this restores native text selection.
			if s.mouseTrackingEnabled.Load() {
				s.emitData(mouseTrackingReset)
				s.mouseTrackingEnabled.Store(false)
			}
			if err != io.EOF {
				s.emitData([]byte(fmt.Sprintf("\r\n[read error: %v]\r\n", err)))
			}
			s.Disconnect()
			return
		}
	}
}

func (s *LocalSession) Write(data []byte) error {
	if s.pty == nil {
		return fmt.Errorf("not connected")
	}
	_, err := s.pty.Write(s.encodeInput(data))
	return err
}

func (s *LocalSession) Disconnect() error {
	s.quitOnce.Do(func() {
		close(s.quit)
	})
	if s.pty != nil {
		s.pty.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
	if s.waitDone != nil {
		// Bound the wait so a hung child can't block teardown forever.
		select {
		case <-s.waitDone:
		case <-time.After(2 * time.Second):
		}
	}
	s.setStatus(StatusDisconnected)
	return nil
}

func (s *LocalSession) Resize(cols, rows int) error {
	s.SetPendingSize(cols, rows)
	s.mu.RLock()
	file := s.pty
	s.mu.RUnlock()
	if file == nil {
		return fmt.Errorf("session not connected")
	}
	return pty.Setsize(file, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (s *LocalSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

func (s *LocalSession) runPostLoginScript(script string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()

	send := func(data []byte) {
		if s.pty != nil {
			if _, err := s.pty.Write(data); err != nil {
				log.Writef("local: post-login write failed: %v", err)
			}
		}
	}
	s.baseSession.RunPostLoginScript(ctx, script, send, s.IsConnected)
}

func defaultShell() string {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("pwsh.exe"); err == nil {
			return "pwsh.exe"
		}
		if _, err := exec.LookPath("powershell.exe"); err == nil {
			return "powershell.exe"
		}
		return "cmd.exe"
	default:
		// Android/HarmonyOS: /system/bin/sh is always present.
		// Don't gate on os.Stat — SELinux may block stat but allow exec.
		// Return the absolute path so there's no PATH dependency.
		if runtime.GOOS == "android" {
			return "/system/bin/sh"
		}
		// Other Unix: check SHELL env, then look for bash/sh in PATH.
		if shell := os.Getenv("SHELL"); shell != "" {
			return shell
		}
		if path, err := exec.LookPath("bash"); err == nil {
			return path
		}
		if path, err := exec.LookPath("sh"); err == nil {
			return path
		}
		return "sh"
	}
}

func shellName(path string) string {
	base := filepath.Base(path)
	if runtime.GOOS == "windows" {
		base = strings.TrimSuffix(base, ".exe")
	}
	return base
}

// loginShellArgs returns the arguments needed to start the shell as a login
// shell on macOS.
//
// When the app is launched from the macOS Finder/Dock, the process inherits a
// minimal PATH (roughly /usr/bin:/bin:/usr/sbin:/sbin). A plain interactive
// shell does not restore it, so tools in /usr/local/bin, /opt/homebrew/bin,
// etc. are "command not found". Terminal.app and iTerm avoid this by starting
// login shells: on macOS the login shell sources /etc/zprofile (or
// /etc/profile), which runs path_helper to rebuild PATH from /etc/paths and
// /etc/paths.d, and then the user's ~/.zprofile / ~/.bash_profile.
//
// This is scoped to macOS. Linux terminal emulators conventionally launch
// non-login interactive shells and the GUI session already exports a full
// PATH, so we leave that behavior unchanged there.
//
// bash/zsh/sh accept -l; fish uses --login. csh/tcsh also accept -l. Unknown
// shells get no argument to avoid passing a flag they might reject.
func loginShellArgs(shellPath string) []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	switch shellName(shellPath) {
	case "bash", "zsh", "sh", "dash", "ksh", "mksh", "csh", "tcsh":
		return []string{"-l"}
	case "fish":
		return []string{"--login"}
	default:
		return nil
	}
}

// ensureTerminalEnv guarantees the local shell starts with a usable terminal
// environment: a UTF-8 locale, a valid TERM, and a truecolor COLORTERM.
//
// When the app is launched from the macOS Finder/Dock (rather than a terminal),
// it inherits no LANG/LC_* and no TERM. The PTY shell then runs in the C/POSIX
// locale with an unknown terminal, which breaks zsh in two ways:
//   - C locale: zsh's line editor binds every 0x80-0xFF byte to self-insert and
//     cannot compose multibyte UTF-8 — garbled CJK/IME input.
//   - missing TERM: zsh's ZLE has no terminfo to redraw the line, so backspace
//     and other editing keys leave the display out of sync and appear broken.
//
// bash/sh tolerate both; zsh's ZLE does not. We inject each variable only when
// it is not already set so we never override the user's explicit configuration
// — except termOverride, the user's explicit per-connection terminal type,
// which always wins over an inherited TERM.
func ensureTerminalEnv(env []string, termOverride string) []string {
	cleaned := make([]string, 0, len(env)+4)
	hasLocale := false
	hasTerm := false
	hasPath := false
	for _, kv := range env {
		isLocaleKey := strings.HasPrefix(kv, "LC_ALL=") ||
			strings.HasPrefix(kv, "LC_CTYPE=") ||
			strings.HasPrefix(kv, "LANG=")
		if isLocaleKey {
			idx := strings.IndexByte(kv, '=')
			if idx >= 0 && kv[idx+1:] != "" {
				hasLocale = true
			} else {
				// Drop empty locale entries so they can't shadow the value
				// we inject below (libc may honor the first duplicate key).
				continue
			}
		}
		if strings.HasPrefix(kv, "TERM=") {
			if termOverride != "" {
				// Explicit per-connection choice wins over inherited TERM.
				continue
			}
			if kv != "TERM=" {
				hasTerm = true
			} else {
				continue
			}
		}
		// Android/HarmonyOS: ensure PATH includes /system/bin so terminal
		// commands work even if the environment didn't set it up.
		if runtime.GOOS == "android" && strings.HasPrefix(kv, "PATH=") {
			hasPath = true
			if !strings.Contains(kv, "/system/bin") {
				kv = kv + ":/system/bin:/system/xbin:/vendor/bin"
			}
		}
		cleaned = append(cleaned, kv)
	}
	if !hasLocale {
		locale := preferredUTF8Locale()
		cleaned = append(cleaned, "LANG="+locale, "LC_CTYPE="+locale)
	}
	if !hasTerm {
		cleaned = append(cleaned, "TERM="+EffectiveTermType(termOverride))
	}
	if runtime.GOOS == "android" && !hasPath {
		cleaned = append(cleaned, "PATH=/system/bin:/system/xbin:/vendor/bin")
	}
	return ensureColorTermEnv(cleaned)
}

// preferredUTF8Locale returns a UTF-8 locale to use for the local shell,
// preferring the user's system language when a matching UTF-8 locale exists and
// falling back to the universally available en_US.UTF-8.
func preferredUTF8Locale() string {
	const fallback = "en_US.UTF-8"
	if runtime.GOOS != "darwin" {
		return fallback
	}
	out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return fallback
	}
	region := strings.TrimSpace(string(out))
	// AppleLocale may carry a script subtag (e.g. zh_Hans_CN); reduce to
	// language_region which is what UTF-8 locales are named after.
	parts := strings.Split(region, "_")
	if len(parts) >= 3 {
		region = parts[0] + "_" + parts[len(parts)-1]
	}
	if region == "" {
		return fallback
	}
	candidate := region + ".UTF-8"
	if localeAvailable(candidate) {
		return candidate
	}
	return fallback
}

// localeAvailable reports whether `locale -a` lists the given locale.
func localeAvailable(name string) bool {
	out, err := exec.Command("locale", "-a").Output()
	if err != nil {
		return false
	}
	target := strings.ToLower(strings.ReplaceAll(name, "-", ""))
	for _, line := range strings.Split(string(out), "\n") {
		if strings.ToLower(strings.ReplaceAll(strings.TrimSpace(line), "-", "")) == target {
			return true
		}
	}
	return false
}
