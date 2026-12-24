package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/masterzen/winrm"
)

// WinRM runs a persistent PowerShell process inside a WS-Management shell and
// presents it as a line-oriented terminal: keystrokes are edited locally, a
// completed line is sent to the remote PowerShell process, and output streams
// back through the same emit path as other terminal sessions.
//
// The protocol has no pseudo-terminal, so there is no local echo or prompt
// from the remote side; the session owns both. A sentinel written to stdout
// after every evaluated line marks command completion and carries the current
// working directory for the local prompt.
type WinRMSession struct {
	baseSession

	mu       sync.Mutex
	client   *winrm.Client
	shell    *winrm.Shell
	cmd      *winrm.Command
	cancel   context.CancelFunc
	cleanup  func()
	quit     chan struct{}
	quitOnce sync.Once
	endOnce  sync.Once

	inputCh chan string

	// Local line-editing state.
	inMu      sync.Mutex
	line      []rune
	history   []string
	histIdx   int
	histSaved []rune
	escState  int
	escBuf    []rune
	lastWasCR bool
	executing bool
	exiting   bool

	// Output parser state; only touched by the stdout reader goroutine.
	outMu   sync.Mutex
	pending []byte

	promptMu sync.Mutex
	prompt   string

	// stderr mu: serializes CLIXML fragments across reads.
	errMu sync.Mutex
}

const (
	// winrmSentinel prefixes the marker the remote agent writes after each
	// command completes. The leading newline separates it from any output
	// that did not end with one.
	winrmSentinel = "\n__UE_DONE__:"
	// winrmExitAgent tells the remote agent loop to exit.
	winrmExitAgent = "__UE_EXIT__"
	// winrmOperationTimeout keeps the background output poll short so a
	// pending GetOutput request does not delay the next SendInput request
	// for long (the server serializes requests per shell).
	winrmOperationTimeout = "PT1S"
	// winrmEnvelopeSize matches the library default (153600).
	winrmEnvelopeSize = 153600
)

const (
	winrmEscNone = iota
	winrmEscPrefix
	winrmEscCSI
)

// winrmAgentScript is passed to powershell.exe -EncodedCommand. It reads
// UTF-8 lines from stdin, evaluates each in the same runspace (so variables,
// functions and the current location persist), and writes a sentinel line
// with the current directory after every command.
const winrmAgentScript = `$ProgressPreference = 'SilentlyContinue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false } catch {}
try { $OutputEncoding = [Console]::OutputEncoding } catch {}
$__ue_in = New-Object System.IO.StreamReader([Console]::OpenStandardInput(), (New-Object System.Text.UTF8Encoding $false))
$__ue_out = [Console]::Out
$__ue_out.Write([char]10 + "__UE_DONE__:" + (Get-Location).Path + [char]10)
$__ue_out.Flush()
while ($true) {
  $__ue_line = $__ue_in.ReadLine()
  if ($null -eq $__ue_line) { break }
  if ($__ue_line -eq '__UE_EXIT__') { break }
  try {
    Invoke-Expression $__ue_line 2>&1 | Out-Default
  } catch {
    $__ue_out.Write(($_ | Out-String) + [char]10)
    $__ue_out.Flush()
  }
  $__ue_out.Write([char]10 + "__UE_DONE__:" + (Get-Location).Path + [char]10)
  $__ue_out.Flush()
}
`

func NewWinRMSession(id string) *WinRMSession {
	return &WinRMSession{
		baseSession: baseSession{
			id:          id,
			sessionType: "winrm",
			status:      StatusDisconnected,
		},
		quit:    make(chan struct{}),
		inputCh: make(chan string, 16),
		histIdx: -1,
	}
}

func (s *WinRMSession) Connect(config ConnectionConfig) error {
	if strings.TrimSpace(config.Host) == "" {
		s.setStatus(StatusError)
		return fmt.Errorf("winrm host is required")
	}
	useHTTPS := config.WinRMUseHTTPS
	port := config.Port
	if port <= 0 {
		if useHTTPS {
			port = 5986
		} else {
			port = 5985
		}
	}

	client, cleanup, err := newWinRMClient(config, port, useHTTPS)
	if err != nil {
		s.setStatus(StatusError)
		return err
	}
	s.setStatus(StatusConnecting)
	s.title = fmt.Sprintf("%s:%d", config.Host, port)

	shell, err := client.CreateShell()
	if err != nil {
		cleanup()
		s.setStatus(StatusError)
		return fmt.Errorf("winrm open shell: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd, err := shell.ExecuteWithContext(
		ctx,
		"powershell.exe",
		"-NoLogo", "-NoProfile",
		"-EncodedCommand", encodePowerShellScript(winrmAgentScript),
	)
	if err != nil {
		cancel()
		_ = shell.Close()
		cleanup()
		s.setStatus(StatusError)
		return fmt.Errorf("winrm start powershell: %w", err)
	}

	s.mu.Lock()
	s.client = client
	s.shell = shell
	s.cmd = cmd
	s.cancel = cancel
	s.cleanup = cleanup
	s.mu.Unlock()
	s.inputCh = make(chan string, 16)

	s.startEmitLoop()
	s.setStatus(StatusConnected)

	go s.inputLoop(ctx, cmd)
	go s.readStdout(cmd)
	go s.readStderr(cmd)
	return nil
}

func encodePowerShellScript(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, u := range units {
		buf[2*i] = byte(u)
		buf[2*i+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func newWinRMClient(config ConnectionConfig, port int, useHTTPS bool) (*winrm.Client, func(), error) {
	auth, err := winrmAuthMechanism(config)
	if err != nil {
		return nil, func() {}, err
	}
	user := config.User
	domain := strings.TrimSpace(config.RdpDomain)
	if domain != "" && !strings.ContainsAny(user, "\\@") {
		user = domain + "\\" + user
	}

	endpoint := winrm.NewEndpoint(
		config.Host, port, useHTTPS, config.WinRMSkipVerify,
		nil, nil, nil, 30*time.Second,
	)
	params := winrm.NewParameters(winrmOperationTimeout, "en-US", winrmEnvelopeSize)
	cleanup := func() {}

	proxyFunc := winrmProxyFunc(config.Proxy)

	switch auth {
	case "ntlm":
		if proxyFunc != nil {
			params.TransportDecorator = func() winrm.Transporter {
				return winrm.NewClientNTLMWithProxyFunc(proxyFunc)
			}
		} else {
			params.TransportDecorator = func() winrm.Transporter { return &winrm.ClientNTLM{} }
		}
	case "basic":
		if proxyFunc != nil {
			params.TransportDecorator = func() winrm.Transporter {
				return winrm.NewClientWithProxyFunc(proxyFunc)
			}
		}
		// Nil decorator keeps the default transport, which sends HTTP Basic
		// credentials.
	case "kerberos":
		settings, kerbCleanup, err := winRMKerberosSettings(config, port, useHTTPS)
		if err != nil {
			return nil, cleanup, err
		}
		cleanup = kerbCleanup
		params.TransportDecorator = func() winrm.Transporter {
			return winrm.NewClientKerberos(settings)
		}
	}

	client, err := winrm.NewClientWithParameters(endpoint, user, config.Password, params)
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("winrm client: %w", err)
	}
	return client, cleanup, nil
}

// winrmAuthMechanism resolves the WinRM authentication mechanism. The shared
// AuthType selects the credential source: "kerberos" uses the local Kerberos
// ticket cache (kinit / KRB5CCNAME), while password/identity sources (identity
// has been materialized into password by Connect time) use the WinRM-specific
// NTLM/Basic mechanism.
func winrmAuthMechanism(config ConnectionConfig) (string, error) {
	if strings.EqualFold(strings.TrimSpace(config.AuthType), "kerberos") {
		return "kerberos", nil
	}
	switch strings.ToLower(strings.TrimSpace(config.WinRMAuthType)) {
	case "", "ntlm":
		return "ntlm", nil
	case "basic":
		return "basic", nil
	default:
		return "", fmt.Errorf("unsupported winrm auth type: %s", config.WinRMAuthType)
	}
}

func winrmProxyFunc(proxy *SocksProxy) func(*http.Request) (*url.URL, error) {
	if proxy == nil || proxy.Host == "" || proxy.Port <= 0 {
		return nil
	}
	scheme := "http"
	if strings.EqualFold(proxy.Kind, "socks5") || strings.EqualFold(proxy.Kind, "socks5h") {
		scheme = "socks5"
	}
	u := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(proxy.Host, strconv.Itoa(proxy.Port)),
	}
	if proxy.User != "" {
		u.User = url.UserPassword(proxy.User, proxy.Pass)
	}
	return http.ProxyURL(u)
}

func winRMKerberosSettings(config ConnectionConfig, port int, useHTTPS bool) (*winrm.Settings, func(), error) {
	cfgPath, err := kerberosConfigPath()
	if err != nil {
		return nil, func() {}, fmt.Errorf("winrm kerberos: %w", err)
	}
	proto := "http"
	if useHTTPS {
		proto = "https"
	}
	settings := &winrm.Settings{
		WinRMUsername: config.User,
		WinRMPassword: config.Password,
		WinRMHost:     config.Host,
		WinRMPort:     port,
		WinRMProto:    proto,
		WinRMInsecure: config.WinRMSkipVerify,
		KrbRealm:      config.KerberosRealm,
		KrbConfig:     cfgPath,
		KrbSpn:        "HTTP/" + config.Host,
	}
	cachePath, cleanup, err := kerberosCachePath()
	if err != nil {
		return nil, func() {}, fmt.Errorf("winrm kerberos: %w", err)
	}
	settings.KrbCCache = cachePath
	return settings, cleanup, nil
}

func (s *WinRMSession) inputLoop(ctx context.Context, cmd *winrm.Command) {
	for {
		select {
		case <-s.quit:
			return
		case <-ctx.Done():
			return
		case line := <-s.inputCh:
			if _, err := cmd.Stdin.Write([]byte(line + "\r\n")); err != nil {
				select {
				case <-s.quit:
					return
				default:
				}
				s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[WinRM input error: %v]\x1b[0m\r\n", err)))
				s.Disconnect()
				return
			}
		}
	}
}

func (s *WinRMSession) readStdout(cmd *winrm.Command) {
	buf := make([]byte, 8192)
	for {
		n, err := cmd.Stdout.Read(buf)
		if n > 0 {
			s.RecordReadActivity()
			s.consumeOutput(buf[:n])
		}
		if err != nil {
			s.streamEnded(err)
			return
		}
	}
}

func (s *WinRMSession) readStderr(cmd *winrm.Command) {
	buf := make([]byte, 4096)
	for {
		n, err := cmd.Stderr.Read(buf)
		if n > 0 {
			text := s.decodeStderr(buf[:n])
			if len(text) > 0 {
				s.emitData(text)
			}
		}
		if err != nil {
			return
		}
	}
}

var (
	clixmlObjRe    = regexp.MustCompile(`(?s)<Objs[^>]*>.*</Objs>`)
	clixmlStringRe = regexp.MustCompile(`(?s)<S(?:\s[^>]*)?>([^<]*)</S>`)
	clixmlEscapeRe = regexp.MustCompile(`_x([0-9A-Fa-f]{4})_`)
)

// decodeStderr unwraps the CLIXML envelope PowerShell uses for its redirected
// error stream. Non-CLIXML data passes through unchanged. Fragments that do
// not yet form a complete document are dropped by the caller's next chunk.
func (s *WinRMSession) decodeStderr(data []byte) []byte {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	raw := string(data)
	if !strings.Contains(raw, "<Objs") && !strings.Contains(raw, "CLIXML") {
		return data
	}
	doc := clixmlObjRe.FindString(raw)
	if doc == "" {
		return nil
	}
	matches := clixmlStringRe.FindAllStringSubmatch(doc, -1)
	var out strings.Builder
	for _, m := range matches {
		text := html.UnescapeString(m[1])
		text = clixmlEscapeRe.ReplaceAllStringFunc(text, func(esc string) string {
			code, err := strconv.ParseInt(esc[2:6], 16, 32)
			if err != nil {
				return esc
			}
			return string(rune(code))
		})
		out.WriteString(text)
	}
	return []byte(out.String())
}

func (s *WinRMSession) consumeOutput(chunk []byte) {
	s.outMu.Lock()
	defer s.outMu.Unlock()

	s.pending = append(s.pending, chunk...)
	for {
		buf := s.pending
		idx := bytes.Index(buf, []byte(winrmSentinel))
		if idx < 0 {
			hold := len(winrmSentinel) - 1
			if len(buf) > hold {
				s.emitData(append([]byte(nil), buf[:len(buf)-hold]...))
				s.pending = append(s.pending[:0], buf[len(buf)-hold:]...)
			}
			return
		}

		promptStart := idx + len(winrmSentinel)
		nl := bytes.IndexByte(buf[promptStart:], '\n')
		if nl < 0 {
			// The output before the marker is complete; hold the marker and
			// prompt bytes until the terminating newline arrives.
			if idx > 0 {
				s.emitData(append([]byte(nil), buf[:idx]...))
				s.pending = append(s.pending[:0], buf[idx:]...)
			}
			return
		}

		head := buf[:idx]
		path := strings.TrimRight(string(buf[promptStart:promptStart+nl]), "\r")
		tail := buf[promptStart+nl+1:]

		if len(head) > 0 {
			s.emitData(append([]byte(nil), head...))
			if head[len(head)-1] != '\n' {
				s.emitData([]byte("\r\n"))
			}
		}
		s.pending = append([]byte(nil), tail...)
		s.handlePrompt(path)
	}
}

func (s *WinRMSession) handlePrompt(cwd string) {
	s.promptMu.Lock()
	s.prompt = cwd
	s.promptMu.Unlock()

	s.inMu.Lock()
	exiting := s.exiting
	s.executing = false
	s.inMu.Unlock()
	if exiting {
		return
	}
	s.emitData([]byte(s.promptText()))
}

func (s *WinRMSession) promptText() string {
	s.promptMu.Lock()
	cwd := s.prompt
	s.promptMu.Unlock()
	if cwd == "" {
		return "\x1b[33mPS>\x1b[0m "
	}
	return "\x1b[33mPS " + cwd + ">\x1b[0m "
}

func (s *WinRMSession) Write(data []byte) error {
	s.inMu.Lock()
	defer s.inMu.Unlock()
	if s.exiting {
		return nil
	}
	for _, r := range string(data) {
		if r != '\r' && r != '\n' {
			s.lastWasCR = false
		}
		if s.escState != winrmEscNone {
			s.handleEscapeRuneLocked(r)
			continue
		}
		switch r {
		case '\x1b':
			s.escState = winrmEscPrefix
		case '\r':
			s.lastWasCR = true
			s.submitLocked()
		case '\n':
			if s.lastWasCR {
				s.lastWasCR = false
				continue
			}
			s.submitLocked()
		case 0x7f, 0x08:
			if len(s.line) > 0 {
				s.line = s.line[:len(s.line)-1]
				s.emitData([]byte("\b \b"))
			}
		case 0x03:
			s.line = s.line[:0]
			s.histIdx = -1
			if s.executing {
				s.emitData([]byte("^C\r\n\x1b[33m[WinRM cannot interrupt a running command]\x1b[0m\r\n"))
			} else {
				s.emitData([]byte("^C\r\n" + s.promptText()))
			}
		default:
			if r >= 0x20 {
				s.line = append(s.line, r)
				s.emitData([]byte(string(r)))
			}
		}
	}
	return nil
}

func (s *WinRMSession) handleEscapeRuneLocked(r rune) {
	switch s.escState {
	case winrmEscPrefix:
		if r == '[' || r == 'O' {
			s.escState = winrmEscCSI
			s.escBuf = s.escBuf[:0]
		} else {
			s.escState = winrmEscNone
		}
	case winrmEscCSI:
		s.escBuf = append(s.escBuf, r)
		if r >= 0x40 && r <= 0x7e {
			seq := string(s.escBuf)
			s.escBuf = s.escBuf[:0]
			s.escState = winrmEscNone
			switch seq {
			case "A":
				s.historyPrevLocked()
			case "B":
				s.historyNextLocked()
			}
		} else if len(s.escBuf) > 16 {
			s.escBuf = s.escBuf[:0]
			s.escState = winrmEscNone
		}
	}
}

func (s *WinRMSession) historyPrevLocked() {
	if len(s.history) == 0 {
		return
	}
	if s.histIdx == -1 {
		s.histSaved = append([]rune(nil), s.line...)
		s.histIdx = len(s.history) - 1
	} else if s.histIdx > 0 {
		s.histIdx--
	} else {
		return
	}
	s.line = append(s.line[:0], []rune(s.history[s.histIdx])...)
	s.redrawLineLocked()
}

func (s *WinRMSession) historyNextLocked() {
	if s.histIdx == -1 {
		return
	}
	if s.histIdx < len(s.history)-1 {
		s.histIdx++
		s.line = append(s.line[:0], []rune(s.history[s.histIdx])...)
	} else {
		s.histIdx = -1
		s.line = append(s.line[:0], s.histSaved...)
		s.histSaved = nil
	}
	s.redrawLineLocked()
}

func (s *WinRMSession) redrawLineLocked() {
	s.emitData([]byte("\r\x1b[K" + s.promptText() + string(s.line)))
}

func (s *WinRMSession) submitLocked() {
	line := string(s.line)
	s.line = s.line[:0]
	s.lastWasCR = false
	s.histIdx = -1
	s.histSaved = nil
	s.emitData([]byte("\r\n"))

	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		s.emitData([]byte(s.promptText()))
		return
	}
	if len(s.history) == 0 || s.history[len(s.history)-1] != line {
		s.history = append(s.history, line)
	}
	if strings.EqualFold(trimmed, "exit") || strings.EqualFold(trimmed, "quit") {
		s.exiting = true
		s.sendLineLocked(winrmExitAgent)
		return
	}
	s.executing = true
	s.sendLineLocked(line)
}

func (s *WinRMSession) sendLineLocked(line string) {
	select {
	case s.inputCh <- line:
	case <-s.quit:
	}
}

func (s *WinRMSession) streamEnded(err error) {
	select {
	case <-s.quit:
		return
	default:
	}
	s.endOnce.Do(func() {
		s.inMu.Lock()
		exiting := s.exiting
		s.inMu.Unlock()
		if exiting {
			s.emitData([]byte("\r\nSession closed.\r\n"))
		} else if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
			s.emitData([]byte(fmt.Sprintf("\r\n\x1b[31m[WinRM connection lost: %v]\x1b[0m\r\n", err)))
		} else {
			s.emitData(disconnectNotice("Connection closed by remote host."))
		}
		s.Disconnect()
	})
}

func (s *WinRMSession) Disconnect() error {
	s.quitOnce.Do(func() {
		close(s.quit)
		s.setStatus(StatusDisconnected)

		s.mu.Lock()
		cancel := s.cancel
		shell := s.shell
		cleanup := s.cleanup
		s.mu.Unlock()

		if cancel != nil {
			cancel()
		}
		go func() {
			if shell != nil {
				_ = shell.Close()
			}
			if cleanup != nil {
				cleanup()
			}
		}()
	})
	return nil
}

// Resize is a no-op for WinRM: the remote PowerShell process has no
// pseudo-terminal whose size could be negotiated.
func (s *WinRMSession) Resize(cols, rows int) error {
	s.SetPendingSize(cols, rows)
	return nil
}

func (s *WinRMSession) IsConnected() bool {
	return s.Status() == StatusConnected
}
