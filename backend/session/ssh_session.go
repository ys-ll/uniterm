package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"

	"github.com/ys-ll/uniterm/backend/credentials"
	"github.com/ys-ll/uniterm/backend/log"
)

const (
	// Keepalive cadence. This is pure keep-alive (no reply awaited): every
	// interval we send one global request just to keep traffic flowing so a
	// server/NAT/firewall idle timeout doesn't drop an otherwise-healthy
	// connection. Dead-connection detection is NOT done here — see readLoop
	// (EOF) and the OS-level TCP keepalive set in Connect.
	sshKeepAliveInterval = 90 * time.Second

	// Windows OpenSSH announces itself with a "for_Windows" marker in its
	// SSH identification string (e.g. "SSH-2.0-OpenSSH_for_Windows_9.5"),
	// unlike Linux/BSD OpenSSH ("SSH-2.0-OpenSSH_9.9p1"). We match on the
	// marker to detect the remote OS at handshake time with zero extra
	// round-trips.
	windowsOpenSSHMarker = "for_Windows"

	// RemoteOS value reported to the frontend when the marker matches.
	remoteOSWindowsOpenSSH = "windows-openssh"

	// RemoteOS value used when the probed remote is a macOS host (uname -s
	// reports Darwin), where the Linux /proc- and GNU-tool based collectors do
	// not apply.
	remoteOSDarwin = "darwin"
)

type SSHSession struct {
	baseSession
	// outputRouteMu makes the binary/text routing decision atomic with
	// EndZmodem. Without it, readLoop could observe binary mode, get paused,
	// then emit post-transfer shell output as binary after EndZmodem returned.
	outputRouteMu sync.Mutex
	client        *ssh.Client
	session       *ssh.Session
	stdin         io.WriteCloser
	stdinMu       sync.Mutex
	stdout        io.Reader
	stderr        io.Reader
	quit          chan struct{}
	quitOnce      sync.Once
	authAnswerCh  chan []byte
	expectOutput  *postLoginOutputBuffer
	x11Forwarder  *x11Forwarder

	// osc7 extracts OSC-7 cwd reports emitted by the remote shell or tools.
	// Only used from the readLoop goroutine.
	osc7 osc7Scanner

	// Linux cwd tracking uses auxiliary SSH channels, never terminal input.
	cwdTracking atomic.Bool
	cwdWake     chan struct{}
	cwdTarget   cwdProcess // protected by mu; fixed at attach time

	enc encoding.Encoding // input(write) codec; nil = utf-8 passthrough

	decoder        *encoding.Decoder // persistent streaming decoder for output(read)
	decodeLeftover []byte            // trailing partial multibyte bytes between reads
	decodeScratch  []byte            // reusable src buffer for decodeOutput (F-002)

	// Disconnect diagnostics (see readLoop / disconnect logs).
	lastRecv atomic.Value // []byte: tail of most recent server output (diagnostics)
	lastSent atomic.Value // []byte: most recent input sent to server (diagnostics)

	// remoteOS records the detected remote operating system ("windows-openssh"
	// for Microsoft's OpenSSH from the server identification string, ""
	// otherwise). Set once during Connect.
	remoteOS string

	// remoteDistro is the icon-oriented classification id ("windows", "macos",
	// "ubuntu", vendor ids like "cisco", ...). Set from the server
	// identification string during Connect; refined by the async
	// /etc/os-release probe in detectRemoteDistro for generic banners.
	remoteDistro string
	// onDistroDetected fires when remoteDistro becomes known after Connected
	// (os-release probe result). Single slot owned by the App layer.
	onDistroDetected func(string)

	// detectedShell is read from the bound terminal process in procfs.
	detectedShell string

	// clientRef wraps the shared *ssh.Client with reference counting so a
	// channel clone (issue #983, Xshell-style "duplicate channel") can hold
	// the authenticated connection open after the source tab closes.
	clientRef *sshClientRef

	// channelClone marks a session that reuses an existing authenticated
	// client instead of dialing — Connect skips handshake/auth and only
	// opens a new session channel.
	channelClone bool

	// connConfig is the fully materialized config this session connected
	// with (identity/proxy resolved by the App layer, tunnel rewrite
	// applied). MCP file tools use its protocol and concurrency preferences
	// when opening companion channels on this session's authenticated client.
	connConfig ConnectionConfig

	// pwPrompt watches shell output for sudo/su/doas password prompts and
	// offers (never auto-sends) the connection password. See password_prompt.go.
	pwPrompt *passwordPromptWatcher
	// passwordTypedAtLogin marks that config.Password came from the
	// interactive login prompt rather than the saved connection.
	passwordTypedAtLogin bool
	// typedOTPPassword is the password+code the user retyped at the server's
	// own prompt after the automatic one was refused (see otp_append.go).
	typedOTPPassword string
}

// ConnectionConfig returns the materialized config this session connected
// with. Zero value before Connect.
func (s *SSHSession) ConnectionConfig() ConnectionConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.connConfig
}

// acquireFileClient shares the authenticated transport, including interactive
// and multi-factor authentication, without retaining or replaying credentials.
func (s *SSHSession) acquireFileClient() (*sshClientRef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.status != StatusConnected || s.clientRef == nil {
		return nil, fmt.Errorf("source SSH session is not connected")
	}
	for refs := s.clientRef.refs.Load(); refs > 0; refs = s.clientRef.refs.Load() {
		if s.clientRef.refs.CompareAndSwap(refs, refs+1) {
			return s.clientRef, nil
		}
	}
	return nil, fmt.Errorf("source SSH connection is closed")
}

// sshClientRef owns one authenticated SSH transport. The last release closes
// the underlying client, so clones keep the connection alive independently.
type sshClientRef struct {
	client *ssh.Client
	refs   atomic.Int32
	// Serialize shell creation through PID binding, including channel clones.
	attachMu sync.Mutex
	cwd      sshCwdProbe
}

func (r *sshClientRef) acquire() {
	r.refs.Add(1)
}

// release drops one holder and closes the client when none remain.
func (r *sshClientRef) release() {
	if r.refs.Add(-1) == 0 {
		r.client.Close()
	}
}

func newSSHClientRef(client *ssh.Client) *sshClientRef {
	r := &sshClientRef{client: client}
	r.refs.Store(1)
	return r
}

func NewSSHSession(id string) *SSHSession {
	s := &SSHSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "ssh",
			status:      StatusDisconnected,
		},
		quit:    make(chan struct{}),
		cwdWake: make(chan struct{}, 1),
	}
	return s
}

// sshChallengeText renders server-supplied authentication text as plain
// terminal text, with each menu line starting at the first column.
func sshChallengeText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	return strings.ReplaceAll(text, "\n", "\r\n")
}

// keyboardInteractiveChallenge displays the server's title, instructions and
// prompts. A repeated password prompt with no server explanation keeps the
// retry feedback from #949; a new challenge is not an authentication failure.
func (s *SSHSession) keyboardInteractiveChallenge(config ConnectionConfig, autoAnswered *int32) ssh.KeyboardInteractiveChallenge {
	var previousPasswordPrompt string
	return func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		if len(questions) != len(echos) {
			return nil, fmt.Errorf("invalid SSH authentication challenge")
		}
		var passwordPrompt string
		if len(questions) == 1 && !echos[0] && !otpPrompt.MatchString(questions[0]) {
			// Any single hidden prompt counts for retry feedback: hosts that
			// disable the "password" method phrase the prompt however their
			// PAM stack pleases, and a rejected answer re-asks the same
			// question. OTP-shaped prompts are excluded — they expect a code,
			// not the password.
			passwordPrompt = questions[0]
		}
		retryingPassword := passwordPrompt != "" && passwordPrompt == previousPasswordPrompt
		previousPasswordPrompt = passwordPrompt

		for _, text := range []string{name, instruction} {
			if text = sshChallengeText(text); strings.TrimSpace(text) != "" {
				s.emitData([]byte("\r\n" + text))
			}
		}
		if (!config.TOTPEnabled || appendsOTP(config)) && !config.otpAlreadySent() && isSavedPasswordChallenge(config, questions, echos) && atomic.CompareAndSwapInt32(autoAnswered, 0, 1) {
			return []string{config.Password}, nil
		}
		if retryingPassword && strings.TrimSpace(instruction) == "" {
			s.emitData([]byte("\r\nPermission denied, please try again."))
		}
		answers := make([]string, len(questions))
		for i, q := range questions {
			s.emitData([]byte("\r\n" + sshChallengeText(q) + " "))
			var answer string
		loop:
			for {
				select {
				case data := <-s.authAnswerCh:
					for _, b := range data {
						switch b {
						case '\r', '\n':
							break loop
						case '\x03':
							s.emitData([]byte("^C\r\n"))
							return nil, fmt.Errorf("auth cancelled")
						case 127, '\b':
							if len(answer) > 0 {
								answer = answer[:len(answer)-1]
								if echos[i] {
									s.emitData([]byte("\b \b"))
								}
							}
						case '\x15': // Ctrl+U
							answer = ""
						default:
							answer += string(b)
							if echos[i] {
								s.emitData([]byte{b})
							}
						}
					}
				case <-time.After(120 * time.Second):
					s.emitData([]byte("\r\nAuth timeout\r\n"))
					return nil, fmt.Errorf("auth timeout")
				}
			}
			s.emitData([]byte("\r\n"))
			answers[i] = answer
		}
		if appendsOTP(config) && passwordPrompt != "" {
			s.typedOTPPassword = answers[0]
		}
		return answers, nil
	}
}

// NewSSHChannelSession creates a session that opens a fresh channel on the
// source session's already-authenticated client (no re-auth, no 2FA prompt —
// issue #983). The clone inherits the detected remoteOS. The source must be
// connected; the caller validates that.
func NewSSHChannelSession(id string, source *SSHSession) *SSHSession {
	source.mu.RLock()
	ref := source.clientRef
	remoteOS := source.remoteOS
	remoteDistro := source.remoteDistro
	detectedShell := source.detectedShell
	source.mu.RUnlock()
	clone := NewSSHSession(id)
	if ref != nil {
		ref.acquire()
		clone.clientRef = ref
	}
	clone.remoteOS = remoteOS
	clone.remoteDistro = remoteDistro
	// Seed shell detection from the source; cwd discovery refreshes this
	// from the clone's own process after its shell starts.
	clone.detectedShell = detectedShell
	clone.channelClone = true
	return clone
}

// IsChannelClone reports whether this session shares an authenticated client
// with another session instead of owning its own connection.
func (s *SSHSession) IsChannelClone() bool {
	return s.channelClone
}

// RemoteOS returns the detected remote operating system. For Microsoft's
// OpenSSH for Windows this is "windows-openssh"; otherwise it is empty
// (undetermined). Read-only and set once during Connect.
func (s *SSHSession) RemoteOS() string {
	return s.remoteOS
}

// RemoteDistro returns the icon-oriented distro/vendor classification id
// ("windows", "macos", "ubuntu", "cisco", ... or "" when undetermined).
func (s *SSHSession) RemoteDistro() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.remoteDistro
}

// SetOnDistroDetected registers the callback fired when the async
// /etc/os-release probe resolves the distro after Connected. Single slot,
// owned by the App layer.
func (s *SSHSession) SetOnDistroDetected(cb func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onDistroDetected = cb
}

// HasConfirmedShell requires this channel's own PTY, not a shell name
// inherited from a clone's source or an SSH server banner.
func (s *SSHSession) HasConfirmedShell() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.connConfig.SSHDiscoveryOn() || s.status != StatusConnected || s.cwdTarget.pid == 0 {
		return false
	}
	switch shellBasename(s.detectedShell) {
	case "sh", "bash", "dash", "ash", "zsh", "ksh", "mksh", "fish", "csh", "tcsh":
		return true
	}
	return false
}

// detectRemoteDistro refines the banner-based classification with an
// /etc/os-release probe on the existing connection's exec channel — no new
// handshake, never touches the interactive terminal. Runs async after attach;
// the result reaches the frontend via onDistroDetected.
func (s *SSHSession) detectRemoteDistro() {
	s.mu.RLock()
	ref, distro := s.clientRef, s.remoteDistro
	s.mu.RUnlock()
	// CLI-only appliances can drop the entire transport on exec, even with
	// a generic SSH banner or a PTY running a vendor CLI.
	if distro != "" || ref == nil || !s.HasConfirmedShell() {
		return
	}
	select {
	case <-s.quit:
		return
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), distroProbeTimeout)
	defer cancel()
	distro = probeRemoteDistro(ctx, ref.client)
	if distro == "" {
		return
	}
	s.mu.Lock()
	s.remoteDistro = distro
	cb := s.onDistroDetected
	s.mu.Unlock()
	if cb != nil {
		cb(distro)
	}
}

// ForegroundShell reports the detected login shell for command completion detection.
// Unknown shells wait for the execution deadline instead of guessing from output.
func (s *SSHSession) ForegroundShell() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shell := strings.ReplaceAll(s.detectedShell, `\`, "/")
	return strings.TrimSuffix(strings.ToLower(shellBasename(shell)), ".exe")
}

func shouldPromptForSSHPassword(config ConnectionConfig) bool {
	if config.Password != "" {
		return false
	}
	return config.AuthType == "" || config.AuthType == "password"
}

func (s *SSHSession) Connect(config ConnectionConfig) error {
	s.SetLogOnConnect(config.LogOnConnect)
	s.setStatus(StatusConnecting)
	s.mu.Lock()
	s.connConfig = config
	s.mu.Unlock()
	if config.Name != "" {
		s.title = config.Name
	} else {
		s.title = fmt.Sprintf("%s@%s", config.User, config.Host)
	}

	// Channel clone (issue #983): reuse the already-authenticated client from
	// the source session — no dial, no auth, no 2FA prompt. expectOutput is
	// still initialized so post-login automation replays on the new channel.
	if s.channelClone {
		s.mu.Lock()
		s.expectOutput = newPostLoginOutputBuffer()
		s.mu.Unlock()
		if s.clientRef == nil || s.clientRef.client == nil {
			s.setStatus(StatusError)
			return fmt.Errorf("source session is not connected")
		}
		return s.attach(s.clientRef.client, config)
	}

	// Set up keyboard-interactive auth input channel.
	s.mu.Lock()
	s.authAnswerCh = make(chan []byte, 256)
	s.expectOutput = newPostLoginOutputBuffer()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.authAnswerCh = nil
		s.mu.Unlock()
	}()

	// For password auth without a stored password, prompt in the terminal
	// before the SSH handshake. This covers servers that do not advertise
	// keyboard-interactive support (the kbCallback fallback below).
	if !appendsOTP(config) && shouldPromptForSSHPassword(config) {
		answer, err := s.promptHidden("Password: ")
		if err != nil {
			return err
		}
		config.Password = answer
		s.passwordTypedAtLogin = answer != ""
	}

	if appendsOTP(config) && config.Password == "" {
		s.passwordTypedAtLogin = true
	}
	client, config, err := withAppendedOTP(config, otpInteraction{
		prompt: s.promptHidden,
		note: func(wait time.Duration) {
			s.emitData([]byte(fmt.Sprintf("\r\nWaiting %ds for a new one-time code...\r\n", int(wait.Seconds())+1)))
		},
		typed: func() string { return s.typedOTPPassword },
		done:  s.quit,
	}, s.dialTerminal)
	if err != nil {
		s.setStatus(StatusError)
		return err
	}

	// Detect Windows OpenSSH from the server identification string exchanged
	// during the handshake. This is available before any auth/shell and needs
	// no extra round-trip; the marker "for_Windows" only appears in Microsoft's
	// OpenSSH fork.
	if strings.Contains(string(client.ServerVersion()), windowsOpenSSHMarker) {
		s.remoteOS = remoteOSWindowsOpenSSH
	}
	// Distro/vendor classification from the same identification string — free
	// and reliable for Windows and most network-device vendors. Generic
	// banners may be refined after shell discovery.
	if s.remoteOS == remoteOSWindowsOpenSSH {
		s.remoteDistro = "windows"
	} else {
		s.remoteDistro = classifySSHVendor(sshSoftwareVersion(client.ServerVersion()))
	}

	s.mu.Lock()
	s.clientRef = newSSHClientRef(client)
	s.clientRef.cwd.endpoint = cwdEndpointFor(config)
	s.mu.Unlock()
	if err := s.attach(client, config); err != nil {
		// The dial path owns the whole client: a failed attach tears it down
		// too (clones only ever release their ref via Disconnect).
		s.mu.Lock()
		s.clientRef = nil
		s.mu.Unlock()
		client.Close()
		return err
	}
	if config.SSHDiscoveryOn() {
		go s.detectRemoteDistro()
	}
	return nil
}

// promptHidden asks for one line in the terminal before the shell exists. The
// answer is not echoed.
func (s *SSHSession) promptHidden(label string) (string, error) {
	s.emitData([]byte("\r\n" + label))
	var answer string
	for {
		select {
		case data := <-s.authAnswerCh:
			for _, b := range data {
				switch b {
				case '\r', '\n':
					s.emitData([]byte("\r\n"))
					return answer, nil
				case '\x03': // Ctrl+C
					s.emitData([]byte("^C\r\n"))
					return "", fmt.Errorf("auth cancelled")
				case 127, '\b': // Backspace
					if len(answer) > 0 {
						answer = answer[:len(answer)-1]
					}
				case '\x15': // Ctrl+U
					answer = ""
				default:
					answer += string(b)
				}
			}
		case <-time.After(120 * time.Second):
			s.emitData([]byte("\r\nAuth timeout\r\n"))
			return "", fmt.Errorf("auth timeout")
		}
	}
}

// dialTerminal dials and authenticates the terminal's own SSH connection.
func (s *SSHSession) dialTerminal(config ConnectionConfig, reused bool) (*ssh.Client, error) {
	// Auto-answer keyboard-interactive challenges with the saved password on
	// the FIRST challenge. Many servers (e.g. SuSE/NetIQ) advertise only
	// keyboard-interactive (no "password" method), so the ssh.Password method
	// above is rejected and the callback gets invoked with a "Password: "
	// prompt. Without this, the user would be prompted for a password that is
	// already saved. If the saved password is wrong, the server re-challenges
	// and we fall through to interactive prompting so the user can type the
	// correct one.
	var kbAutoAnswered int32
	kbCallback := s.keyboardInteractiveChallenge(config, &kbAutoAnswered)
	if reused {
		// A remembered password+code: never stop to ask when it is refused,
		// the caller retries with a new code.
		kbCallback = savedPasswordChallenge(config)
	}

	addr := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	newConfig := func(challenge ssh.KeyboardInteractiveChallenge) sshClientConfigFactory {
		return func() (*ssh.ClientConfig, func(), error) {
			authMethods, cleanup, authCallback, err := makeSSHAuthMethodsForAttemptWithCallback(config, challenge)
			if err != nil {
				return nil, nil, err
			}
			return &ssh.ClientConfig{
				User:            config.User,
				Auth:            authMethods,
				AuthCallback:    authCallback,
				Timeout:         30 * time.Second,
				HostKeyCallback: HostKeyCallback(config.Host, strconv.Itoa(config.Port), s.id),
			}, cleanup, nil
		}
	}
	// Keyboard-interactive rides the first handshake; the fallback (for
	// servers that cold-reject it) drops it. Kerberos must report its own
	// errors instead of silently falling through to a password prompt.
	var authConfig sshClientConfigFactory
	if config.AuthType != "kerberos" {
		authConfig = newConfig(kbCallback)
	}
	fallbackConfig := newConfig(nil)
	sets, err := resolveSSHDialAlgorithms(config.SSHAlgorithms)
	if err != nil {
		return nil, err
	}

	client, err := dialSSHWithAuthRetry(addr, sets, authConfig, fallbackConfig, func() (net.Conn, error) {
		return dialFirstHop(addr, config.Proxy)
	})
	if err != nil {
		return nil, wrapSSHAlgorithmError(sshAlgoModeOf(config.SSHAlgorithms), err)
	}
	return client, nil
}

func sshTerminalModes(backspaceKey string) ssh.TerminalModes {
	modes := ssh.TerminalModes{
		ssh.TTY_OP_ISPEED: 38400,
		ssh.TTY_OP_OSPEED: 38400,
		ssh.ECHO:          1,
	}
	// Match applyBackspaceKey for canonical input (e.g. shell read).
	// VT220 sends a multi-byte sequence that VERASE cannot represent.
	switch backspaceKey {
	case "bs":
		modes[ssh.VERASE] = 0x08
	case "", "del":
		modes[ssh.VERASE] = 0x7f
	}
	return modes
}

// attach opens a session channel on an authenticated client and wires this
// SSHSession to it: PTY, pipes, shell start, read loops and post-login
// automation. Shared by the dial path (own client) and channel clones
// (issue #983). On failure the channel is closed but the client stays open —
// the dial path's own error handling closes its client, clones hold a ref.
func (s *SSHSession) attach(client *ssh.Client, config ConnectionConfig) error {
	ref := s.clientRef
	if ref != nil {
		ref.attachMu.Lock()
		defer ref.attachMu.Unlock()
	}

	session, err := client.NewSession()
	if err != nil {
		// openChannel reports a bare io.EOF both when the mux was already
		// closed and when the connection dropped while waiting for the reply.
		// The real transport error lives in client.Wait(); log it so logs can
		// distinguish a disconnect reason from a silent peer close.
		if errors.Is(err, io.EOF) {
			go func() {
				log.Writef("ssh: transport closed before opening session: %v", client.Wait())
			}()
		}
		s.setStatus(StatusError)
		return fmt.Errorf("new session: %w", err)
	}

	if config.AgentForwarding {
		if err := requestAgentForwarding(client, session); err != nil {
			// Match OpenSSH -A semantics: forwarding failure is visible but does
			// not discard an otherwise usable SSH connection. This commonly
			// happens when AllowAgentForwarding is disabled on the server.
			s.emitData([]byte("\r\n\x1b[33m[ssh agent forwarding: " + err.Error() + "]\x1b[0m\r\n"))
		}
	}

	// Start a native, echo-on login shell. Cwd discovery never writes stdin.
	modes := sshTerminalModes(config.BackspaceKey)
	cols, rows := s.getInitialSize(80, 24)

	// X11 forwarding: per RFC 4254 §6.3.1, x11-req is a *channel request*
	// sent on the session channel. Sending it via client.SendRequest
	// routes it through the global-request transport path and OpenSSH
	// servers silently return REQUEST_FAILURE. We send it BEFORE
	// RequestPty so the SSH server has $DISPLAY ready for the initial
	// shell.
	if config.X11Forwarding {
		xauthPath := os.Getenv("XAUTHORITY")
		if xauthPath == "" {
			if home, herr := os.UserHomeDir(); herr == nil {
				xauthPath = home + "/.Xauthority"
			}
		}
		resolvedDisplay := ResolveSSHX11Display()
		fwd, ferr := startX11Forward(client, session, xauthPath, resolvedDisplay)
		switch {
		case ferr == nil, errors.Is(ferr, errX11TrustedFallback):
			s.x11Forwarder = fwd
		default:
			s.emitData([]byte("\r\n\x1b[31m[x11: " + ferr.Error() + "]\x1b[0m\r\n"))
		}
		if s.x11Forwarder != nil {
			s.x11Forwarder.onError = func(msg string) {
				s.emitData([]byte("\r\n\x1b[33m" + msg + "\x1b[0m\r\n"))
			}
		}
	}

	if err := session.RequestPty(EffectiveTermType(config.TermType), rows, cols, modes); err != nil {
		session.Close()
		s.setStatus(StatusError)
		return fmt.Errorf("request pty: %w", err)
	}

	stdinPipe, err := session.StdinPipe()
	if err != nil {
		session.Close()
		s.setStatus(StatusError)
		return fmt.Errorf("stdin pipe: %w", err)
	}

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		session.Close()
		s.setStatus(StatusError)
		return fmt.Errorf("stdout pipe: %w", err)
	}

	stderrPipe, err := session.StderrPipe()
	if err != nil {
		session.Close()
		s.setStatus(StatusError)
		return fmt.Errorf("stderr pipe: %w", err)
	}

	// The terminal is the first session started on the transport, preserving
	// sshd's MOTD/PAM login messages and native profile scripts.
	if err := session.Shell(); err != nil {
		session.Close()
		s.setStatus(StatusError)
		return fmt.Errorf("shell: %w", err)
	}

	// Publish the terminal before optional, bounded cwd discovery.
	s.mu.Lock()
	s.client = client
	s.session = session
	s.stdin = stdinPipe
	s.stdout = stdoutPipe
	s.stderr = stderrPipe
	s.pwPrompt = s.buildPasswordPromptWatcher(config)
	s.mu.Unlock()
	s.setStatus(StatusConnected)

	// Apply pending terminal size if one was set before connection.
	if cols, rows := s.GetPendingSize(); cols > 0 && rows > 0 {
		_ = s.session.WindowChange(rows, cols)
	}

	go func() {
		werr := session.Wait()
		last, _ := s.lastRecv.Load().([]byte)
		sent, _ := s.lastSent.Load().([]byte)
		log.Writef("ssh disconnect: session.Wait returned (%v), %s lastRecv=%s lastSent=%s", werr, s.kaDiag(), tailHex(last, 64), tailHex(sent, 32))
		s.Disconnect()
	}()

	s.startEmitLoop()
	go s.readLoop()
	go s.readStderr()
	go s.startKeepAlive()
	if config.BBSMode == "on" && config.BBSKeepAlive {
		go runBBSKeepAlive(s.quit, func() error { return s.writeStdin(stdinPipe, []byte{0}) })
	}
	go s.runPostLoginAutomation(config)

	if !config.SSHDiscoveryOn() {
		return nil
	}

	// A probe on this authenticated transport can identify sibling PTY
	// processes. Bind before allowing another clone to start its shell.
	useExecCwd := config.FileTransferProto == "scp"
	if ref != nil && s.remoteOS != remoteOSWindowsOpenSSH && (useExecCwd || strings.Contains(string(client.ServerVersion()), "OpenSSH")) {
		r := ref.cwd.bind(client, useExecCwd)
		if r.err != nil {
			log.Writef("ssh: cwd discovery unavailable (session=%s): %v", s.id, r.err)
		} else {
			s.mu.Lock()
			s.detectedShell = r.shell
			s.cwdTarget = r.process
			s.mu.Unlock()
			recordSessionCwd(s.id, r.cwd)
			log.Writef("ssh: cwd bound (session=%s pid=%d)", s.id, r.process.pid)
			go s.trackCwd(&ref.cwd, r.process)
		}
	}
	return nil
}

// isSavedPasswordChallenge limits automatic answers to a single hidden
// prompt. A password login asks exactly one non-echoed question whatever the
// server's PAM stack calls it; OTP-shaped prompts are excluded — they expect
// a code, not the password. Key passphrases and password+OTP challenges remain
// interactive so credentials are never sent to the wrong question.
func isSavedPasswordChallenge(config ConnectionConfig, questions []string, echos []bool) bool {
	return (config.AuthType == "" || config.AuthType == "password") &&
		config.Password != "" && !credentials.IsEncrypted(config.Password) &&
		len(questions) == 1 && len(echos) == 1 && !echos[0] && !otpPrompt.MatchString(questions[0])
}

func (s *SSHSession) readStderr() {
	buf := make([]byte, 4096)
	for {
		n, err := s.stderr.Read(buf)
		if n > 0 {
			// Prefix stderr output so it can be distinguished in the UI
			// stderr is emitted raw (not decoded): it is a separate byte stream and
			// sharing the stdout decoder's leftover buffer could corrupt stdout. In
			// normal PTY shell sessions stderr is merged into the PTY (stdout) anyway.
			data := append([]byte("\r\n\x1b[31m[stderr] \x1b[0m"), buf[:n]...)
			s.emitData(data)
		}
		if err != nil {
			return
		}
	}
}

func (s *SSHSession) readLoop() {
	// 16K read buffer (F-001) reused across iterations. Each consumer either
	// copies into its own storage (lastRecv, decodeOutput, offerExpectOutput's
	// string conversion) or passes the slice to a callback that owns the data
	// lifecycle (emitData / emitBinary), so reusing the backing array is safe.
	buf := make([]byte, 16*1024)
	for {
		n, err := s.stdout.Read(buf)
		if n > 0 {
			s.RecordReadActivity()
			data := buf[:n]
			// lastRecv outlives this iteration (Disconnect logs it after
			// readLoop returns) so it must hold an independent copy. It
			// keeps the RAW server bytes (diagnostics), not the cleaned
			// stream below.
			s.lastRecv.Store(append([]byte(nil), data...))
			// OSC-7 extraction runs on the RAW byte stream, BEFORE decoding:
			// the sequence is pure ASCII while legacy codecs (GBK/Big5/...)
			// could mangle its bytes or withhold a fragment in their
			// cross-chunk multibyte leftover. The cwd itself is percent-
			// decoded UTF-8 and goes straight to the sink, never back into
			// the terminal stream. The cleaned remainder replaces the data
			// for every downstream consumer so stripped sequences never
			// render. During zmodem transfers the raw bytes are emitted
			// unchanged (binary fidelity); the scanner still runs so its
			// state cannot desync.
			cwd, cleaned, found := s.osc7.Feed(data)
			if found {
				recordSessionCwd(s.id, cwd)
				if TerminalCwdSink != nil {
					TerminalCwdSink(s.id, cwd)
				}
			}
			s.offerExpectOutput(cleaned)
			s.outputRouteMu.Lock()
			if s.IsZmodemMode() {
				s.emitBinary(data)
			} else if looksLikeZmodemHeader(data) {
				log.Writef("ssh: zmodem header detected in output, switching to binary mode (may be a false positive on vim/TUI output)")
				s.baseSession.SetZmodemMode(true)
				s.emitBinary(data)
			} else {
				decoded := s.decodeOutput(cleaned)
				s.feedPasswordPrompt(decoded)
				s.emitData(decoded)
			}
			s.outputRouteMu.Unlock()
		}
		if err != nil {
			if err != io.EOF {
				log.Writef("ssh disconnect: read error: %v, %s", err, s.kaDiag())
				s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[read error: %v]\x1b[0m\r\n", err)))
			} else {
				last, _ := s.lastRecv.Load().([]byte)
				sent, _ := s.lastSent.Load().([]byte)
				log.Writef("ssh disconnect: remote closed (EOF), %s lastRecv=%s lastSent=%s", s.kaDiag(), tailHex(last, 64), tailHex(sent, 32))
				s.emitData(disconnectNotice("Connection closed by remote host."))
			}
			s.Disconnect()
			return
		}
	}
}

// tailHex returns up to the last max bytes of b as hex, for disconnect
// diagnostics (what the server sent right before closing).
func tailHex(b []byte, max int) string {
	if len(b) > max {
		b = b[len(b)-max:]
	}
	return fmt.Sprintf("% x", b)
}

// kaDiag formats idle state for disconnect diagnostics: how long since the
// last byte from the server. Keepalive here is send-only (no reply awaited),
// so there is no failure/last-OK state to report — a disconnect is detected
// by readLoop (EOF) or the OS TCP keepalive, not by this loop.
func (s *SSHSession) kaDiag() string {
	return fmt.Sprintf("idle=%v", s.idleSince().Truncate(time.Second))
}

func (s *SSHSession) offerExpectOutput(data []byte) {
	s.mu.RLock()
	output := s.expectOutput
	s.mu.RUnlock()
	if output != nil {
		output.Append(data)
	}
}

func (s *SSHSession) runPostLoginAutomation(config ConnectionConfig) {
	if len(config.PostLoginExpectSteps) > 0 {
		s.runPostLoginExpect(config)
		return
	}
	s.runPostLoginScript(config.PostLoginScript)
}

func (s *SSHSession) runPostLoginExpect(config ConnectionConfig) {
	// Wait for shell to finish initialization so the first prompt can be matched.
	if !s.waitIdle(5*time.Second, 300*time.Millisecond) {
		return
	}
	s.mu.RLock()
	output := s.expectOutput
	s.mu.RUnlock()
	if output == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()

	err := runPostLoginExpectAutomation(ctx, postLoginExpectAutomationConfig{
		Steps: config.PostLoginExpectSteps,
		Variables: map[string]string{
			"host":     config.Host,
			"user":     config.User,
			"password": config.Password,
		},
		Output: output,
		Send: func(data []byte) error {
			if s.stdin == nil {
				return fmt.Errorf("not connected")
			}
			err := s.writeStdin(s.stdin, s.encodeInput(data))
			return err
		},
		IsConnected:    func() bool { return s.Status() == StatusConnected },
		DefaultTimeout: 10 * time.Second,
	})
	if err != nil && s.Status() == StatusConnected {
		s.emitData([]byte(fmt.Sprintf("\r\n\x1b[33m[post-login expect: %v]\x1b[0m\r\n", err)))
	}
}

func (s *SSHSession) runPostLoginScript(script string) {
	s.baseSession.RunPostLoginScript(context.Background(), script, func(data []byte) {
		if s.stdin != nil {
			s.writeStdin(s.stdin, s.encodeInput(data))
		}
	}, s.IsConnected)
}

func (s *SSHSession) startKeepAlive() {
	// Per-connection switch and cadence (issue #1696): some servers (MikroTik
	// RouterOS) drop the whole transport on any global request, so the user
	// must be able to turn the keepalive off and rely on the OS TCP keepalive.
	ka := sshKeepAliveCadence(s.ConnectionConfig())
	if ka <= 0 {
		log.Writef("ssh: keepalive disabled by connection config (session=%s)", s.id)
		return
	}
	ticker := time.NewTicker(ka)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if s.Status() != StatusConnected {
				return
			}
			// Pure keep-alive: send one global request just to keep traffic
			// flowing, and do NOT wait for a reply. wantReply=false means
			// crypto/ssh takes no lock and returns immediately, so a slow or
			// silent server can never stall this loop (an earlier wantReply=true
			// version leaked a goroutine holding mux.globalSentMu, which wedged
			// all later keepalives and let the connection idle out). Detecting a
			// dead connection is readLoop's job (EOF) plus the OS TCP keepalive.
			_, _, _ = s.client.SendRequest("keepalive@openssh.com", false, nil)

		case <-s.quit:
			return
		}
	}
}

func (s *SSHSession) writeStdin(w io.Writer, data []byte) error {
	s.stdinMu.Lock()
	defer s.stdinMu.Unlock()
	_, err := w.Write(data)
	return err
}

func (s *SSHSession) Write(data []byte) error {
	// Shell channel first: once stdin is wired, input must reach the PTY.
	// authAnswerCh stays non-nil until Connect's deferred cleanup runs, and
	// attach emits StatusConnected before its synchronous cwd discovery —
	// so a writer notified by 'connected' (e.g. batch execution) can land
	// in that window. Routing post-shell input into the buffered auth
	// channel would silently swallow it: nobody drains the buffer after
	// auth completes. The auth channel's consumers (the pre-handshake
	// password prompt and the keyboard-interactive challenge) both run
	// before Shell() wires stdin, so the stdin check is a strictly safer
	// discriminator than the channel's lifetime.
	s.mu.RLock()
	stdin := s.stdin
	ch := s.authAnswerCh
	s.mu.RUnlock()
	if stdin != nil {
		enc := s.encodeInput(data)
		s.lastSent.Store(append([]byte(nil), enc...))
		return s.writeStdin(stdin, enc)
	}
	if ch != nil {
		// During keyboard-interactive auth, route input to the auth callback.
		ch <- data
		return nil
	}
	return fmt.Errorf("not connected")
}

// Disconnect tears down the SSH session. It uses sync.Once so the entire
// teardown sequence executes exactly once, regardless of how many goroutines
// call Disconnect concurrently (session.Wait, readLoop error, keepalive
// failure, or explicit user close). The shared client is only closed when
// this was the last holder (channel clones keep it alive — issue #983).
func (s *SSHSession) Disconnect() error {
	s.quitOnce.Do(func() {
		s.SetZmodemMode(false)
		close(s.quit)
		s.mu.RLock()
		pw := s.pwPrompt
		s.mu.RUnlock()
		pw.Close()
		if s.x11Forwarder != nil {
			s.x11Forwarder.stop()
			s.x11Forwarder = nil
		}
		if s.session != nil {
			s.session.Close()
		}
		s.mu.RLock()
		ref := s.clientRef
		s.mu.RUnlock()
		if ref != nil {
			ref.release()
		}
		s.setStatus(StatusDisconnected)
	})
	return nil
}

func (s *SSHSession) Resize(cols, rows int) error {
	// Always save the desired size so it can be applied after Connect finishes.
	s.SetPendingSize(cols, rows)
	if s.session == nil {
		// The frontend fits the terminal as soon as a session is created, which
		// races Connect(). The pending size above is retained and applied once
		// Connect establishes the shell channel, so a nil channel here is a
		// no-op (the size still lands), not a failure worth surfacing — it only
		// produces spurious "session not connected" errors in the dev log.
		return nil
	}
	return s.session.WindowChange(rows, cols)
}

func (s *SSHSession) IsConnected() bool {
	return s.Status() == StatusConnected
}

// SetEncoding configures the character encoding for this session.
// name: "" / "utf-8" (passthrough) | "gbk" | "gb2312" | "gb18030" |
// "big5" | "shift-jis" | "euc-jp" | "euc-kr".
func (s *SSHSession) SetEncoding(name string) {
	s.SetTerminalEncodings(name, "")
}

// SetTerminalEncodings uses the receive codec for both directions unless overridden.
func (s *SSHSession) SetTerminalEncodings(receive, send string) {
	if send == "" {
		send = receive
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enc = encodingByName(send)
	s.decoder = nil
	if enc := encodingByName(receive); enc != nil {
		s.decoder = enc.NewDecoder()
	}
	s.decodeLeftover = nil
}

// decodeOutput converts a chunk of remote bytes to UTF-8 using the configured
// decoder. Partial trailing multibyte sequences are buffered until the next
// call. The session lock serializes normal reads with ZMODEM trailing output.
func (s *SSHSession) decodeOutput(data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decodeOutputLocked(data)
}

func (s *SSHSession) decodeOutputLocked(data []byte) []byte {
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
			continue // dst full but more src consumable; drain
		}
		break // nil or ErrShortSrc: remaining src is an incomplete trailing rune
	}
	// Buffer any incomplete trailing rune into a fresh slice so the next
	// read's append(s.decodeScratch, data...) isn't racing with decodeLeftover
	// backing storage.
	if len(src) > 0 {
		s.decodeLeftover = append(s.decodeLeftover[:0], src...)
	} else {
		s.decodeLeftover = src[:0]
	}
	return out
}

// SetZmodemMode serializes externally requested mode changes with readLoop's
// output routing decision. Internal readLoop detection already holds this lock
// and therefore calls baseSession.SetZmodemMode directly.
func (s *SSHSession) SetZmodemMode(v bool) {
	s.outputRouteMu.Lock()
	s.baseSession.SetZmodemMode(v)
	s.outputRouteMu.Unlock()
}

// EndZmodem leaves binary mode and runs bytes following the final ZMODEM
// handshake through the same streaming decoder as ordinary SSH output.
func (s *SSHSession) EndZmodem(trailing []byte) {
	s.outputRouteMu.Lock()
	defer s.outputRouteMu.Unlock()
	s.mu.Lock()
	s.setZmodemModeLocked(false)
	decoded := append([]byte(nil), s.decodeOutputLocked(trailing)...)
	w := s.outputLogWriter
	cb := s.onDataCallback
	s.mu.Unlock()
	if w != nil && len(decoded) > 0 {
		w(decoded)
	}
	if cb != nil && len(decoded) > 0 {
		cb(decoded)
	}
}

// encodeInput converts user keystrokes (UTF-8) to the configured encoding
// before writing to the remote. Each call handles a complete UTF-8 input.
func (s *SSHSession) encodeInput(data []byte) []byte {
	s.mu.RLock()
	enc := s.enc
	s.mu.RUnlock()
	return encodeTerminalInput(enc, data)
}

// encodingByName maps a connection's encoding setting to an x/text codec.
// Returns nil for UTF-8 / empty (no conversion).
func encodingByName(name string) encoding.Encoding {
	switch name {
	case "gbk", "gb2312": // GB2312 is a subset of GBK; decode with GBK
		return simplifiedchinese.GBK
	case "gb18030":
		return simplifiedchinese.GB18030
	case "big5":
		return traditionalchinese.Big5
	case "shift-jis":
		return japanese.ShiftJIS
	case "euc-jp":
		return japanese.EUCJP
	case "euc-kr":
		return korean.EUCKR
	case "latin-1":
		return charmap.ISO8859_1
	default: // "", "utf-8"
		return nil
	}
}

// Remote-distro identification for SSH sessions: the frontend renders a
// per-OS/distro/vendor brand icon from this id (see frontend
// connectionTypes.ts OS_BRAND_ICONS). Two signals, both cheap:
//
//  1. The server identification string exchanged at handshake
//     ("SSH-2.0-<software>") classifies Windows OpenSSH and most
//     network-device vendors with zero extra round-trips.
//  2. Sessions with a discovered PTY can run a one-shot /etc/os-release probe on the
//     existing connection's exec channel (runCwdExec) — no new handshake,
//     never touches the interactive terminal. Vendor banner matches skip the
//     probe entirely: it would fail and devices with AAA logging would emit
//     one log entry per connect.
//
// Vendor banner rules follow the patterns catalogued by Nmap's
// service-probe database and ssh-audit.

const distroProbeTimeout = 8 * time.Second

// sshSoftwareVersion strips the protocol prefix from the server
// identification string, leaving the software comment portion.
func sshSoftwareVersion(serverVersion []byte) string {
	s := strings.TrimSpace(string(serverVersion))
	s = strings.TrimPrefix(s, "SSH-2.0-")
	s = strings.TrimPrefix(s, "SSH-1.99-")
	return s
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// classifySSHVendor maps the SSH server identification string to a
// network-device vendor id, or "" when the banner belongs to a general-purpose
// SSH server (OpenSSH, Dropbear, JUNOS, NX-OS, EOS — all present as plain
// OpenSSH and go through the os-release probe instead).
func classifySSHVendor(software string) string {
	switch {
	case software == "":
		return ""
	case hasPrefixFold(software, "cisco"): // Cisco IOS / IOS XA / WLC ("CiscoIOS_", "CISCO_WLC")
		return "cisco"
	case strings.HasPrefix(software, "NetScreen"): // Juniper NetScreen (JUNOS itself uses OpenSSH)
		return "juniper"
	case software == "-", hasPrefixFold(software, "huawei"), strings.HasPrefix(software, "VRP-"):
		// Huawei VRP sends an empty software field ("SSH-2.0--").
		return "huawei"
	case hasPrefixFold(software, "h3c"), hasPrefixFold(software, "comware"), strings.HasPrefix(software, "3Com "):
		return "h3c"
	case strings.HasPrefix(software, "mpSSH_"): // HPE iLO
		return "hpe"
	case strings.HasPrefix(software, "ROSSSH"), strings.HasPrefix(software, "ROSSSSH"): // MikroTik RouterOS (both spellings seen in the wild)
		return "mikrotik"
	case hasPrefixFold(software, "fortissh_"): // Fortinet FortiOS
		return "fortinet"
	case hasPrefixFold(software, "paloaltonetworks_"): // PAN-OS
		return "paloalto"
	case hasPrefixFold(software, "zyxel"): // ZyXEL ZyWALL
		return "zyxel"
	case hasPrefixFold(software, "rgos_ssh"): // Ruijie RGOS
		return "ruijie"
	}
	return ""
}

// normalizeDistroID maps an /etc/os-release ID or a uname -s output to one of
// the distro ids the frontend's OS_BRAND_ICONS registry knows, or "" when
// nothing matched (no icon). IDs without a dedicated logo that are still
// Linux map to the generic "linux" id.
func normalizeDistroID(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	// The probe used to emit "ID=<id>"; accept that form too.
	v = strings.TrimSpace(strings.TrimPrefix(v, "id="))
	switch {
	case v == "":
		return ""
	case v == "darwin", v == "macos", v == "mac os", strings.Contains(v, "darwin"):
		return "macos"
	case v == "windows", v == "win32", hasPrefixFold(v, "openssh_for_windows"):
		return "windows"
	case v == "freebsd" || strings.Contains(v, "freebsd"):
		return "freebsd"
	case v == "openbsd" || strings.Contains(v, "openbsd"):
		return "openbsd"
	case v == "netbsd" || strings.Contains(v, "netbsd"):
		return "netbsd"
	case v == "dragonfly" || v == "dragonflybsd" || strings.Contains(v, "dragonfly"):
		return "dragonflybsd"
	case v == "solaris" || v == "sunos" || v == "illumos" ||
		strings.Contains(v, "solaris") || strings.Contains(v, "illumos"):
		return "solaris"
	case v == "ubuntu" || strings.Contains(v, "ubuntu"):
		return "ubuntu"
	case v == "debian" || strings.Contains(v, "debian"):
		return "debian"
	case strings.Contains(v, "opencloudos"):
		// OpenCloudOS announces ID="opencloudos".
		return "opencloudos"
	case strings.Contains(v, "tencentos") || strings.Contains(v, "tlinux"):
		// TencentOS Server / Tiny use ID="tencentos" (older releases "tlinux").
		// Must precede the generic CentOS rule: "tencentos" contains "centos".
		return "tencentos"
	case strings.Contains(v, "keyarch") || v == "kos" || strings.HasPrefix(v, "kos-") || strings.HasPrefix(v, "kos "):
		// Inspur KeyarchOS; must precede the generic Arch rule ("keyarch" contains "arch").
		return "keyarchos"
	case v == "centos" || strings.Contains(v, "centos"):
		return "centos"
	case v == "rocky" || v == "rockylinux" || strings.Contains(v, "rocky"):
		return "rocky"
	case v == "fedora" || strings.Contains(v, "fedora"):
		return "fedora"
	case strings.Contains(v, "manjaro"):
		// Manjaro has its own mark; keep it out of the generic Arch rule.
		return "manjaro"
	case v == "arch" || strings.Contains(v, "arch"):
		return "arch"
	case v == "alpine" || strings.Contains(v, "alpine"):
		return "alpine"
	case strings.Contains(v, "amzn") || strings.Contains(v, "amazon") || strings.Contains(v, "aws"):
		return "amazon"
	case strings.Contains(v, "opensuse") || strings.Contains(v, "suse") || strings.Contains(v, "sles"):
		return "opensuse"
	case strings.Contains(v, "red hat") || strings.Contains(v, "redhat") || strings.Contains(v, "rhel"):
		return "redhat"
	case strings.Contains(v, "almalinux"):
		return "almalinux"
	case v == "ol" || strings.Contains(v, "oracle"):
		// Oracle Linux announces itself as ID="ol" in /etc/os-release.
		return "oracle"
	case strings.Contains(v, "kali"):
		return "kali"
	case strings.Contains(v, "openeuler"):
		return "openeuler"
	case strings.Contains(v, "euleros"):
		// Huawei EulerOS shares the openEuler mark on the frontend.
		return "euleros"
	case v == "hce" || v == "hceos":
		// Huawei Cloud EulerOS (ID="hce") shares the openEuler mark.
		return "hce"
	case strings.Contains(v, "alinux") || strings.Contains(v, "aliyun") || strings.Contains(v, "alibaba cloud"):
		// Alibaba Cloud Linux: os-release ID is "alinux" (older branding
		// "aliyun"). Must precede the generic "linux" fallback —
		// "alinux" contains "linux".
		return "alinux"
	case strings.Contains(v, "uniontech") || strings.Contains(v, "uos"):
		// UnionTech OS announces ID="uos" — its own brand mark, distinct
		// from the Deepin family it forked from.
		return "uos"
	case strings.Contains(v, "deepin"):
		return "deepin"
	case strings.Contains(v, "neokylin"):
		// NeoKylin ships its own os-release ID and brand mark — map it before
		// the generic Kylin family rule below.
		return "neokylin"
	case strings.Contains(v, "kylinsec"):
		// KylinSec must precede the generic Kylin rule: "kylinsec" contains "kylin".
		return "kylinsec"
	case strings.Contains(v, "kylin"):
		// KylinOS / openKylin carry "kylin" in their os-release IDs — one
		// brand mark covers the family.
		return "kylin"
	case strings.Contains(v, "anolis"):
		return "anolis"
	case strings.Contains(v, "nfsdesktop") || strings.Contains(v, "nfschina"):
		// NFS China 方德 desktop/server OS announces ID="nfsdesktop"
		// (Debian-based, ID_LIKE=debian).
		return "nfsdesktop"
	case strings.Contains(v, "ctyunos") || v == "ctyun":
		// CTyunOS (China Telecom Cloud).
		return "ctyunos"
	case strings.Contains(v, "clearlinux") || strings.Contains(v, "clear-linux"):
		// Clear Linux OS announces ID="clear-linux-os". Must precede the
		// generic "linux" fallback.
		return "clearlinux"
	case strings.Contains(v, "redflag") || strings.Contains(v, "red flag") || strings.Contains(v, "asianux"):
		// Red Flag / Asianux Linux.
		return "redflag"
	case v == "newstart" || strings.Contains(v, "newstart") || v == "cgsl" || strings.Contains(v, "cgsl"):
		// NewStart CGSL.
		return "newstart"
	case v == "linx" || strings.Contains(v, "linxos") || strings.HasPrefix(v, "linx-") || strings.HasPrefix(v, "linx "):
		// LinxOS (Lingsi / 凝思).
		return "linxos"
	case strings.Contains(v, "loongnix") || strings.Contains(v, "loongos"):
		// Loongnix / LoongOS — detected for completeness; the frontend has no
		// standalone mark and falls back to the default SSH icon.
		return "loongnix"
	case strings.Contains(v, "linuxmint") || strings.Contains(v, "linux mint"):
		// Linux Mint announces ID="linuxmint" (or "linuxmint" in uname -v).
		// Must precede the generic "linux" fallback.
		return "linuxmint"
	case v == "pop" || strings.Contains(v, "popos") || strings.Contains(v, "pop!_os") || strings.Contains(v, "pop os"):
		// Pop!_OS announces ID="pop".
		return "popos"
	case strings.Contains(v, "elementary"):
		return "elementary"
	case strings.Contains(v, "gentoo"):
		return "gentoo"
	case v == "nixos" || strings.Contains(v, "nixos"):
		return "nixos"
	case v == "void" || strings.Contains(v, "voidlinux") || strings.Contains(v, "void linux"):
		return "voidlinux"
	case strings.Contains(v, "slackware"):
		return "slackware"
	case v == "photon" || strings.Contains(v, "photon"):
		return "photon"
	// Network-device vendor ids may arrive here from banner detection — keep them.
	case v == "cisco", v == "juniper", v == "huawei", v == "h3c", v == "hpe",
		v == "mikrotik", v == "fortinet", v == "paloalto", v == "zyxel", v == "ruijie":
		return v
	case v == "linux" || strings.Contains(v, "linux"):
		return "linux"
	}
	return ""
}

// probeRemoteDistro runs the /etc/os-release probe on the connection's exec
// channel and returns the normalized distro id ("" when undetermined). The
// probe runs through runCwdExec: marker-wrapped, output-bounded, timeout-safe,
// and it never touches the interactive terminal's shell or history.
func probeRemoteDistro(ctx context.Context, client *ssh.Client) string {
	// os-release covers Linux distributions; everything non-Linux answers via
	// uname -s (Darwin → macOS, FreeBSD → FreeBSD).
	out, err := runCwdExec(ctx, client,
		`. /etc/os-release 2>/dev/null && printf '%s\n' "$ID" || uname -s`)
	if err != nil {
		return ""
	}
	return normalizeDistroID(string(out))
}
